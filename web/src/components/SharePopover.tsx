import React, { useEffect, useRef, useState } from 'react';
import { Check, Copy, ExternalLink, MessageSquareShare, QrCode, X } from 'lucide-react';
import { useToast } from './Toast';

interface SharePopoverProps {
  liveUrl: string;
  pinnedUrl?: string;
  pinnedVersion?: number;
  toolName?: string;
  description?: string;
  hasPasscode?: boolean;
}

export const SharePopover: React.FC<SharePopoverProps> = ({
  liveUrl,
  pinnedUrl,
  pinnedVersion,
  toolName,
  description,
  hasPasscode = false,
}) => {
  const { notify } = useToast();
  const [open, setOpen] = useState(false);
  const [qrDataUrl, setQrDataUrl] = useState('');
  const [copiedKey, setCopiedKey] = useState('');
  const rootRef = useRef<HTMLDivElement>(null);

  const qrTarget = pinnedUrl || liveUrl;

  useEffect(() => {
    if (!open) return;
    let active = true;
    setQrDataUrl('');
    import('qrcode')
      .then(({ default: QRCode }) =>
        QRCode.toDataURL(qrTarget, {
          width: 320,
          margin: 2,
          errorCorrectionLevel: 'M',
          color: { dark: '#171615', light: '#FFFFFF' },
        })
      )
      .then((url) => {
        if (active) setQrDataUrl(url);
      })
      .catch(() => {
        if (active) setQrDataUrl('');
      });
    return () => {
      active = false;
    };
  }, [open, qrTarget]);

  useEffect(() => {
    if (!open) return;
    const onDocClick = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', onDocClick);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onDocClick);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const copy = async (key: string, text: string, msg = '链接已复制到剪贴板') => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      notify(msg, 'success');
      window.setTimeout(() => setCopiedKey(''), 1800);
    } catch {
      notify('复制失败，请手动选中链接', 'error');
    }
  };

  const shareMessage = [
    toolName ? `推荐一个微应用：「${toolName}」` : '分享一个 ToolBay 微应用',
    ...(description ? [description] : []),
    `在线打开：${qrTarget}`,
    ...(hasPasscode ? ['提示：该应用已开启口令保护，访问时请输入口令'] : []),
  ].join('\n');

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
      >
        <QrCode className="h-4 w-4 text-[var(--ink-secondary)]" />
        分享
      </button>

      {open && (
        <div className="tb-animate-slide-up absolute right-0 top-full z-40 mt-2 w-[min(20rem,calc(100vw-2rem))] rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 shadow-xl">
          <div className="flex items-center justify-between">
            <span className="t-heading">分享与扫码打开</span>
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          <div className="mt-3 space-y-3">
            <div>
              <div className="t-sm mb-1 text-[var(--ink-secondary)]">线上稳定地址</div>
              <div className="flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5">
                <span className="t-sm t-mono flex-1 truncate text-[var(--ink-primary)]">
                  {liveUrl}
                </span>
                <button
                  type="button"
                  onClick={() => copy('live', liveUrl)}
                  className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 font-medium text-[var(--accent)] transition-colors ease-studio hover:bg-[var(--accent-soft)]"
                >
                  {copiedKey === 'live' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  {copiedKey === 'live' ? '已复制' : '复制'}
                </button>
              </div>
            </div>

            {pinnedUrl && pinnedVersion && (
              <div>
                <div className="t-sm mb-1 text-[var(--ink-secondary)]">
                  固定版本链接 (v{pinnedVersion})
                </div>
                <div className="flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5">
                  <span className="t-sm t-mono flex-1 truncate text-[var(--ink-primary)]">
                    {pinnedUrl}
                  </span>
                  <button
                    type="button"
                    onClick={() => copy('pinned', pinnedUrl)}
                    className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 font-medium text-[var(--accent)] transition-colors ease-studio hover:bg-[var(--accent-soft)]"
                  >
                    {copiedKey === 'pinned' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                    复制
                  </button>
                </div>
              </div>
            )}

            <button
              type="button"
              onClick={() => copy('group', shareMessage, '群分享文案已复制到剪贴板')}
              className="t-sm flex w-full items-center justify-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
            >
              {copiedKey === 'group' ? (
                <>
                  <Check className="h-4 w-4 text-[var(--ok)]" /> 已复制群分享文案
                </>
              ) : (
                <>
                  <MessageSquareShare className="h-4 w-4 text-[var(--accent)]" /> 复制群分享文案
                </>
              )}
            </button>

            <div className="flex items-center gap-3.5 border-t border-[var(--border-hairline)] pt-3">
              <div className="flex h-28 w-28 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-[var(--border-hairline)] bg-white p-1">
                {qrDataUrl ? (
                  <img
                    src={qrDataUrl}
                    alt="扫码打开应用"
                    width={112}
                    height={112}
                    className="block h-full w-full object-contain"
                  />
                ) : (
                  <div className="h-full w-full animate-pulse rounded-lg bg-[var(--bg-subtle)]" />
                )}
              </div>
              <div className="space-y-2">
                <p className="t-sm text-[var(--ink-secondary)]">
                  {hasPasscode
                    ? '手机扫码打开，输入口令即可使用。'
                    : '手机扫码即可直接打开使用，无需登录。'}
                </p>
                <a
                  href={qrTarget}
                  target="_blank"
                  rel="noreferrer"
                  className="t-sm inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
                >
                  新窗口打开 <ExternalLink className="h-3.5 w-3.5" />
                </a>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
