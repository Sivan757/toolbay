import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api, buildPreviewURL, buildToolURL } from '../../api';
import { useAutoThumbnailCapture } from '../useAutoThumbnailCapture';
import { useToast } from '../Toast';
import type { PublicConfig, StudioWorkspaceTab, ToolItem, VersionItem } from '../../types';

export type WorkspaceTab = StudioWorkspaceTab;
export type WorkspacePillar = 'delivery' | 'data' | 'insights' | 'automation' | 'settings';

export function tabToPillar(tab: WorkspaceTab): WorkspacePillar {
  switch (tab) {
    case 'preview':
    case 'versions':
      return 'delivery';
    case 'data':
      return 'data';
    case 'analytics':
    case 'feedback':
      return 'insights';
    case 'api':
    case 'functions':
    case 'workflows':
    case 'notifications':
    case 'jobs':
      return 'automation';
    case 'settings':
      return 'settings';
  }
}

export interface ToolWorkspaceProps {
  slug: string;
  config: PublicConfig | null;
  isLoggedIn: boolean;
  isAdmin?: boolean;
  initialTab?: WorkspaceTab;
  onTabChange?: (tab: WorkspaceTab) => void;
  onBack: () => void;
  onOpenPublishModal: (tool: ToolItem) => void;
  onToolLoaded?: (tool: ToolItem) => void;
  onOpenConsoleConnections?: () => void;
  onDeleted: () => void;
}

export function useToolWorkspaceController({
  slug,
  config,
  isLoggedIn,
  isAdmin = false,
  initialTab = 'preview',
  onTabChange,
  onBack,
  onOpenPublishModal,
  onToolLoaded,
  onOpenConsoleConnections,
  onDeleted,
}: ToolWorkspaceProps) {
  const { notify } = useToast();
  const [tab, setTabState] = useState<WorkspaceTab>(initialTab);

  useEffect(() => {
    setTabState(initialTab);
  }, [initialTab]);

  const setTab = (next: WorkspaceTab) => {
    setTabState(next);
    onTabChange?.(next);
  };

  const activePillar = useMemo(() => tabToPillar(tab), [tab]);

  const selectPillar = (pillar: WorkspacePillar) => {
    if (pillar === activePillar) return;
    switch (pillar) {
      case 'delivery':
        setTab('preview');
        break;
      case 'data':
        setTab('data');
        break;
      case 'insights':
        setTab('analytics');
        break;
      case 'automation':
        setTab('api');
        break;
      case 'settings':
        setTab('settings');
        break;
    }
  };

  const [tool, setTool] = useState<ToolItem | null>(null);
  const [versions, setVersions] = useState<VersionItem[]>([]);
  const [previewToken, setPreviewToken] = useState('');
  const [previewVersion, setPreviewVersion] = useState<number>(0);
  const [feedbackVersionFilter, setFeedbackVersionFilter] = useState<number>(0);
  const [openFeedbackCount, setOpenFeedbackCount] = useState<number>(0);
  const [viewport, setViewport] = useState<'desktop' | 'mobile'>('desktop');
  const [iframeKey, setIframeKey] = useState(0);
  const previewIframeRef = useRef<HTMLIFrameElement | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [downloadingVersion, setDownloadingVersion] = useState<number | null>(null);

  const loadTool = async (resetSelection = false) => {
    setLoading(true);
    setError('');
    try {
      if (isLoggedIn) {
        const res = await api.getTool(slug);
        setTool(res.tool);
        setVersions(res.versions);
        setPreviewToken(res.preview_token || '');
        setOpenFeedbackCount(res.tool.open_feedback_count || 0);
        setPreviewVersion((prev) =>
          resetSelection || !prev ? res.tool.active_version : prev
        );
      } else {
        const res = await api.listPublicTools();
        const found = res.items.find((t) => t.slug === slug);
        if (!found) throw new Error('工具不存在或未公开');
        setTool(found);
        setVersions([]);
        setPreviewToken('');
        setOpenFeedbackCount(found.open_feedback_count || 0);
        setPreviewVersion(found.active_version);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载工具失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    setTabState(initialTab);
  }, [slug, initialTab]);

  useEffect(() => {
    setFeedbackVersionFilter(0);
    void loadTool(true);
  }, [slug, isLoggedIn]);

  useEffect(() => {
    if (tool) {
      onToolLoaded?.(tool);
    }
  }, [tool, onToolLoaded]);

  const canManage = Boolean(tool?.can_manage);

  const liveUrl = useMemo(() => buildToolURL(config, tool ?? slug), [config, tool, slug]);
  const viewingHistorical = Boolean(
    tool && previewVersion > 0 && previewVersion !== tool.active_version
  );
  const pinnedUrl = useMemo(() => {
    if (!tool || !viewingHistorical) return undefined;
    return buildToolURL(config, tool.slug, previewVersion);
  }, [tool, viewingHistorical, config, previewVersion]);

  const previewUrl = useMemo(() => {
    if (!tool) return buildPreviewURL(config, slug, undefined, previewToken);
    return buildPreviewURL(
      config,
      tool.slug,
      viewingHistorical ? previewVersion : undefined,
      previewToken
    );
  }, [tool, previewVersion, viewingHistorical, config, slug, previewToken]);

  const handleManualCaptureResult = useCallback(
    (ok: boolean, message: string) => {
      notify(message, ok ? 'success' : 'error');
    },
    [notify]
  );

  const thumbCapture = useAutoThumbnailCapture({
    iframeRef: previewIframeRef,
    tool,
    previewUrl,
    isLoggedIn,
    canManage,
    enabled: tab === 'preview' && !viewingHistorical,
    onCaptured: (nextTool) => setTool(nextTool),
    onManualResult: handleManualCaptureResult,
  });

  const handleActivate = async (v: number) => {
    try {
      const res = await api.activateVersion(slug, v);
      setTool(res.tool);
      setPreviewVersion(v);
      setIframeKey((k) => k + 1);
      notify(`已将线上版本切换为 v${v}`, 'success');
      await loadTool();
    } catch (err) {
      notify(err instanceof Error ? err.message : '切换版本失败', 'error');
    }
  };

  const handleDownloadVersion = async (v: number) => {
    setDownloadingVersion(v);
    try {
      const { blob, filename } = await api.downloadToolBundle(slug, v);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      notify(`已下载 v${v} 源码（${filename}）`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '下载源码失败', 'error');
    } finally {
      setDownloadingVersion(null);
    }
  };

  return {
    slug,
    config,
    isLoggedIn,
    isAdmin,
    initialTab,
    onTabChange,
    onBack,
    onOpenPublishModal,
    onOpenConsoleConnections,
    onDeleted,
    notify,
    tab,
    setTab,
    activePillar,
    selectPillar,
    tool,
    setTool,
    versions,
    previewVersion,
    setPreviewVersion,
    feedbackVersionFilter,
    setFeedbackVersionFilter,
    openFeedbackCount,
    setOpenFeedbackCount,
    viewport,
    setViewport,
    iframeKey,
    setIframeKey,
    loading,
    error,
    downloadingVersion,
    loadTool,
    canManage,
    liveUrl,
    viewingHistorical,
    pinnedUrl,
    previewUrl,
    previewIframeRef,
    thumbCapture,
    handleActivate,
    handleDownloadVersion,
  };
}

export type ToolWorkspaceController = ReturnType<typeof useToolWorkspaceController>;
