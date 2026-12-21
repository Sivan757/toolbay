import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../api';
import type { ToolItem } from '../types';

const CAPTURE_SETTLE_MS = 1200;
const CAPTURE_TIMEOUT_MS = 8000;
const MAX_DATA_URL_LENGTH = 300_000;

interface CaptureThumbnailResponse {
  type: 'toolbay:capture-thumbnail-result';
  requestId: string;
  ok: boolean;
  mime?: 'image/webp' | 'image/jpeg';
  width?: number;
  height?: number;
  dataUrl?: string;
  reason?: 'tainted' | 'empty' | 'unsupported' | 'error';
}

// Session-level memory so failing/WebGL apps are never spammed for the same version.
const attemptedCaptureKeys = new Set<string>();

function resolveOrigin(url: string): string | null {
  try {
    const parsed = new URL(url, window.location.origin);
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null;
    return parsed.origin;
  } catch {
    return null;
  }
}

function dataUrlToFile(dataUrl: string, fallbackMime: string, filename: string): File | null {
  if (!dataUrl || dataUrl.length > MAX_DATA_URL_LENGTH || !dataUrl.startsWith('data:image/')) {
    return null;
  }
  const commaIdx = dataUrl.indexOf(',');
  if (commaIdx < 0) return null;
  const header = dataUrl.slice(5, commaIdx);
  const b64 = dataUrl.slice(commaIdx + 1);
  if (!header.includes(';base64') || !b64) return null;
  const mime = header.split(';')[0] || fallbackMime || 'image/webp';
  try {
    const binary = window.atob(b64);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) {
      bytes[i] = binary.charCodeAt(i);
    }
    const blob = new Blob([bytes], { type: mime });
    return new File([blob], filename, { type: mime });
  } catch {
    return null;
  }
}

export interface UseAutoThumbnailCaptureOptions {
  iframeRef: React.RefObject<HTMLIFrameElement | null>;
  tool: ToolItem | null;
  previewUrl: string;
  isLoggedIn: boolean;
  canManage: boolean;
  enabled: boolean;
  onCaptured: (nextTool: ToolItem) => void;
  onManualResult?: (ok: boolean, message: string) => void;
}

export function useAutoThumbnailCapture({
  iframeRef,
  tool,
  previewUrl,
  isLoggedIn,
  canManage,
  enabled,
  onCaptured,
  onManualResult,
}: UseAutoThumbnailCaptureOptions) {
  const [capturing, setCapturing] = useState(false);
  const pendingRef = useRef<{
    requestId: string;
    expectedOrigin: string;
    manual: boolean;
    version: number;
    slug: string;
    timer: number;
    cleanupListener: () => void;
  } | null>(null);
  const settleTimerRef = useRef<number | null>(null);

  const cancelPending = useCallback(() => {
    if (settleTimerRef.current !== null) {
      window.clearTimeout(settleTimerRef.current);
      settleTimerRef.current = null;
    }
    if (pendingRef.current) {
      window.clearTimeout(pendingRef.current.timer);
      pendingRef.current.cleanupListener();
      pendingRef.current = null;
    }
    setCapturing(false);
  }, []);

  useEffect(() => {
    return () => cancelPending();
  }, [cancelPending, previewUrl, tool?.slug, tool?.active_version]);

  const needsAutoCapture = Boolean(
    isLoggedIn &&
      canManage &&
      enabled &&
      tool &&
      !tool.has_passcode &&
      tool.lifecycle_status !== 'offline' &&
      (tool.has_current_thumbnail === false ||
        (tool.has_current_thumbnail === undefined && !tool.has_custom_thumbnail))
  );

  const triggerCapture = useCallback(
    (manual: boolean) => {
      if (!tool || !isLoggedIn || !canManage || !enabled) return;
      const iframe = iframeRef.current;
      const targetWindow = iframe?.contentWindow;
      const targetOrigin = resolveOrigin(previewUrl);
      if (!iframe || !targetWindow || !targetOrigin) {
        if (manual) onManualResult?.(false, '预览未就绪，请稍后再试');
        return;
      }

      const captureKey = `${tool.slug}:${tool.active_version}`;
      if (!manual && attemptedCaptureKeys.has(captureKey)) {
        return;
      }
      if (!manual) {
        attemptedCaptureKeys.add(captureKey);
      }

      cancelPending();

      const requestId = `tb-cap-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
      const slug = tool.slug;
      const version = tool.active_version;

      if (manual) setCapturing(true);

      const handleCaptureResult = async (data: CaptureThumbnailResponse | null) => {
        if (
          !data ||
          typeof data !== 'object' ||
          data.type !== 'toolbay:capture-thumbnail-result' ||
          data.requestId !== requestId
        ) {
          return;
        }

        const current = pendingRef.current;
        if (!current || current.requestId !== requestId) return;
        window.clearTimeout(current.timer);
        current.cleanupListener();
        pendingRef.current = null;

        if (!data.ok || !data.dataUrl) {
          setCapturing(false);
          if (manual) {
            onManualResult?.(false, '无法自动截取，请改用设置页手动上传');
          }
          return;
        }

        const mime = data.mime === 'image/jpeg' ? 'image/jpeg' : 'image/webp';
        const ext = mime === 'image/jpeg' ? 'jpg' : 'webp';
        const file = dataUrlToFile(data.dataUrl, mime, `${slug}-v${version}.${ext}`);
        if (!file) {
          setCapturing(false);
          if (manual) {
            onManualResult?.(false, '截图数据无效，请改用手动上传');
          }
          return;
        }

        try {
          const res = await api.uploadToolThumbnail(slug, file, version);
          attemptedCaptureKeys.add(captureKey);
          onCaptured(res.tool);
          if (manual) onManualResult?.(true, '预览图已更新');
        } catch {
          if (manual) onManualResult?.(false, '上传预览图失败，请稍后重试');
        } finally {
          setCapturing(false);
        }
      };

      const channel = typeof MessageChannel === 'function' ? new MessageChannel() : null;
      const handleMessage = (event: MessageEvent) => {
        if (event.origin !== targetOrigin) return;
        if (event.source !== targetWindow) return;
        void handleCaptureResult(event.data as CaptureThumbnailResponse | null);
      };

      const cleanupListener = () => {
        window.removeEventListener('message', handleMessage);
        if (channel) {
          channel.port1.onmessage = null;
          try {
            channel.port1.close();
          } catch {
            // ignore port close failure
          }
        }
      };

      if (channel) {
        channel.port1.onmessage = (event: MessageEvent) => {
          void handleCaptureResult(event.data as CaptureThumbnailResponse | null);
        };
      }
      window.addEventListener('message', handleMessage);

      const timer = window.setTimeout(() => {
        const current = pendingRef.current;
        if (!current || current.requestId !== requestId) return;
        current.cleanupListener();
        pendingRef.current = null;
        setCapturing(false);
        if (manual) {
          onManualResult?.(false, '截取超时，请稍后重试或手动上传');
        }
      }, CAPTURE_TIMEOUT_MS);

      pendingRef.current = {
        requestId,
        expectedOrigin: targetOrigin,
        manual,
        version,
        slug,
        timer,
        cleanupListener,
      };

      try {
        const payload = {
          type: 'toolbay:capture-thumbnail',
          requestId,
          maxWidth: 960,
          maxHeight: 600,
          quality: 0.82,
        };
        if (channel) {
          // Preview iframe runs with an opaque origin (no allow-same-origin), so deliver a one-shot
          // MessagePort directly to iframe.contentWindow; sdk.js still checks event.origin & event.source.
          targetWindow.postMessage(payload, '*', [channel.port2]);
        } else {
          targetWindow.postMessage(payload, targetOrigin);
        }
      } catch {
        window.clearTimeout(timer);
        cleanupListener();
        pendingRef.current = null;
        setCapturing(false);
        if (manual) {
          onManualResult?.(false, '无法向预览窗口发送截图请求');
        }
      }
    },
    [cancelPending, canManage, enabled, iframeRef, isLoggedIn, onCaptured, onManualResult, previewUrl, tool]
  );

  const handleIframeLoad = useCallback(() => {
    if (!needsAutoCapture || !tool) return;
    const captureKey = `${tool.slug}:${tool.active_version}`;
    if (attemptedCaptureKeys.has(captureKey)) return;
    if (settleTimerRef.current !== null) {
      window.clearTimeout(settleTimerRef.current);
    }
    settleTimerRef.current = window.setTimeout(() => {
      settleTimerRef.current = null;
      triggerCapture(false);
    }, CAPTURE_SETTLE_MS);
  }, [needsAutoCapture, tool, triggerCapture]);

  const captureNow = useCallback(() => {
    triggerCapture(true);
  }, [triggerCapture]);

  return {
    capturing,
    handleIframeLoad,
    captureNow,
  };
}
