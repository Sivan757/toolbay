import React, { useEffect, useRef, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import QRCode from 'qrcode';
import { Check, Copy, ExternalLink, QrCode, X } from 'lucide-react';
import { useToast } from './Toast';

interface SharePopoverProps {
  liveUrl: string;
  pinnedUrl?: string;
  pinnedVersion?: number;
}

export const SharePopover: React.FC<SharePopoverProps> = ({
  liveUrl,
  pinnedUrl,
  pinnedVersion,
}) => {
  const { notify } = useToast();
  const [open, setOpen] = useState(false);
  const [qrSvg, setQrSvg] = useState('');
  const [copiedKey, setCopiedKey] = useState('');
  const rootRef = useRef<HTMLDivElement>(null);

  const qrTarget = pinnedUrl || liveUrl;

  useEffect(() => {
    if (!open) return;
    QRCode.toString(qrTarget, {
      type: 'svg',
      margin: 1,
      width: 164,
      color: { dark: '#141413', light: '#FFFFFF' },
    })
      .then((svg) => setQrSvg(svg))
      .catch(() => setQrSvg(''));
  }, [open, qrTarget]);

  useEffect(() => {
    if (!open) return;
    const onDocClick = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', onDocClick);
    return () => document.removeEventListener('mousedown', onDocClick);
  }, [open]);

  const copy = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      notify('链接已复制到剪贴板', 'success');
      window.setTimeout(() => setCopiedKey(''), 1800);
    } catch {
      notify('复制失败，请手动选中链接', 'error');
    }
  };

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

      <AnimatePresence>
        {open && (
          <motion.div
            initial={{ opacity: 0, y: 6, scale: 0.97 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: 4, scale: 0.97 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className="absolute right-0 top-full z-40 mt-2 w-80 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 shadow-xl"
          >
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

            <div className="flex items-center gap-3.5 border-t border-[var(--border-hairline)] pt-3">
              <div
                className="h-24 w-24 shrink-0 overflow-hidden rounded-xl border border-[var(--border-hairline)] bg-white p-1"
                dangerouslySetInnerHTML={{ __html: qrSvg }}
              />
              <div className="space-y-2">
                <p className="t-sm text-[var(--ink-secondary)]">
                  手机扫码可直接在独立沙箱运行，同事无需登录即可体验。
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
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
};
