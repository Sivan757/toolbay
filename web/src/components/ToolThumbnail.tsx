import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { Eye, Lock, X } from 'lucide-react';
import { buildToolThumbnailURL, getPrivateThumbnailObjectURL } from '../api';

interface ToolThumbnailProps {
  slug: string;
  href: string;
  src: string;
  title: string;
  description?: string;
  category?: string;
  activeVersion?: number;
  visibility?: 'public' | 'private';
  hasPasscode?: boolean;
  thumbnailTag?: string;
  ogImageTag?: string;
  eager?: boolean;
}

const VIRTUAL_WIDTH = 1120;
const VIRTUAL_HEIGHT = 700;

function getAccentHex(category = '', slug = ''): string {
  switch (category.trim()) {
    case '官方展示':
    case '能力演示':
    case '创意':
      return '#F26430';
    case '效率工具':
    case '团队协作':
      return '#2347E5';
    case '生活':
    case '实用工具':
      return '#10B981';
    default: {
      let hash = 0;
      for (let i = 0; i < slug.length; i++) {
        hash = (hash * 31 + slug.charCodeAt(i)) | 0;
      }
      const palette = ['#2347E5', '#F26430', '#10B981', '#7C5CFF'];
      return palette[Math.abs(hash) % palette.length];
    }
  }
}

export const ToolThumbnail: React.FC<ToolThumbnailProps> = ({
  slug,
  href,
  src,
  title,
  description = '',
  category = '',
  activeVersion = 1,
  visibility = 'public',
  hasPasscode = false,
  thumbnailTag = '',
  ogImageTag = '',
  eager = false,
}) => {
  const hostRef = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(0.32);
  const [livePreview, setLivePreview] = useState(false);
  const [iframeLoaded, setIframeLoaded] = useState(false);
  const [imgError, setImgError] = useState(false);
  const [privateThumbSrc, setPrivateThumbSrc] = useState('');

  const effectiveTag = thumbnailTag || ogImageTag;

  const previewSrc = useMemo(() => {
    if (!src) return src;
    if (src.includes('_tb_preview=')) return src;
    return `${src}${src.includes('?') ? '&' : '?'}_tb_preview=1`;
  }, [src]);

  useEffect(() => {
    setImgError(false);
    setLivePreview(false);
    setIframeLoaded(false);
  }, [slug, effectiveTag]);

  useEffect(() => {
    if (hasPasscode || visibility !== 'private' || !effectiveTag) {
      setPrivateThumbSrc('');
      return;
    }
    let cancelled = false;
    getPrivateThumbnailObjectURL(slug, effectiveTag)
      .then((objURL) => {
        if (!cancelled) {
          setPrivateThumbSrc(objURL);
          setImgError(false);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setPrivateThumbSrc('');
          setImgError(true);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [hasPasscode, visibility, slug, effectiveTag]);

  useLayoutEffect(() => {
    if (!livePreview || hasPasscode) return;
    const el = hostRef.current;
    if (!el) return;
    const update = () => {
      const width = el.clientWidth;
      if (width > 0) {
        const next = width / VIRTUAL_WIDTH;
        setScale((prev) => (Math.abs(prev - next) < 0.002 ? prev : next));
      }
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [livePreview, hasPasscode]);

  if (hasPasscode) {
    return (
      <a
        href={href}
        target="_blank"
        rel="noreferrer"
        aria-label={`打开 ${title}`}
        className="relative flex aspect-[16/10] w-full flex-col items-center justify-center overflow-hidden border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 text-center focus:outline-none"
      >
        <div className="flex h-11 w-11 items-center justify-center rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] shadow-xs">
          <Lock className="h-5 w-5 text-[var(--accent)]" />
        </div>
        <p className="t-sm mt-3 font-semibold text-[var(--ink-primary)]">已开启口令保护</p>
        <p className="t-sm mt-0.5 text-[var(--ink-muted)]">输入访问口令后即可使用</p>
      </a>
    );
  }

  const imageSrc =
    !imgError && effectiveTag
      ? visibility === 'private'
        ? privateThumbSrc
        : buildToolThumbnailURL(slug, effectiveTag)
      : '';

  const accentHex = getAccentHex(category, slug);

  return (
    <div
      ref={hostRef}
      className="group/thumb relative aspect-[16/10] w-full overflow-hidden border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)]"
    >
      <a
        href={href}
        target="_blank"
        rel="noreferrer"
        aria-label={`打开 ${title}`}
        className="block h-full w-full focus:outline-none"
      >
        {livePreview ? (
          <>
            {!iframeLoaded && (
              <div className="absolute inset-0 flex items-center justify-center bg-[var(--bg-subtle)]">
                <div className="h-5 w-28 rounded bg-[var(--border-hairline)] opacity-70" />
              </div>
            )}
            <iframe
              src={previewSrc}
              title={title}
              tabIndex={-1}
              onLoad={() => setIframeLoaded(true)}
              sandbox="allow-scripts"
              style={{
                width: `${VIRTUAL_WIDTH}px`,
                height: `${VIRTUAL_HEIGHT}px`,
                transform: `scale(${scale})`,
                transformOrigin: 'top left',
              }}
              className={`pointer-events-none block border-0 bg-white transition-opacity ease-studio ${
                iframeLoaded ? 'opacity-100' : 'opacity-0'
              }`}
            />
          </>
        ) : imageSrc ? (
          <img
            src={imageSrc}
            alt={`${title} 预览图`}
            loading={eager ? 'eager' : 'lazy'}
            decoding="async"
            onError={() => setImgError(true)}
            className="block h-full w-full bg-white object-cover object-top"
          />
        ) : (
          <div
            className="relative flex h-full w-full flex-col justify-between p-4"
            style={{
              backgroundColor: '#FAF8F5',
              backgroundImage: 'radial-gradient(#E4DFD5 1px, transparent 1px)',
              backgroundSize: '18px 18px',
            }}
          >
            <div
              className="absolute inset-x-0 top-0 h-[3px]"
              style={{ backgroundColor: accentHex }}
            />
            <div className="flex h-full flex-col justify-between rounded-xl border border-[#E8E4DC] bg-white px-4 py-3.5 shadow-[0_2px_8px_rgba(23,22,21,0.03)]">
              <div className="flex items-center justify-between gap-2 border-b border-[#F1EDE5] pb-2">
                <div className="flex min-w-0 items-center gap-2">
                  <span className="flex shrink-0 items-center gap-1" aria-hidden="true">
                    <span className="h-2 w-2 rounded-full bg-[#E8E4DC]" />
                    <span className="h-2 w-2 rounded-full bg-[#E8E4DC]" />
                    <span className="h-2 w-2 rounded-full bg-[#E8E4DC]" />
                  </span>
                  <span className="t-sm t-mono truncate text-[var(--ink-muted)]">{slug}</span>
                </div>
                <span className="t-sm t-num shrink-0 rounded bg-[#F5F2EC] px-1.5 py-0.5 font-medium text-[var(--ink-secondary)]">
                  v{activeVersion || 1}
                </span>
              </div>

              <div className="my-auto pt-2">
                <div className="truncate text-[15px] font-semibold leading-snug text-[var(--ink-primary)]">
                  {title}
                </div>
                <p className="t-sm mt-1 line-clamp-2 leading-relaxed text-[var(--ink-secondary)]">
                  {description || '点击打开安全沙箱中的单页微应用'}
                </p>
              </div>
            </div>
          </div>
        )}
      </a>

      {livePreview ? (
        <button
          type="button"
          onClick={() => {
            setLivePreview(false);
            setIframeLoaded(false);
          }}
          className="t-sm absolute right-2.5 top-2.5 z-10 inline-flex items-center gap-1 rounded-full border border-[var(--border-hairline)] bg-white/95 px-2.5 py-1 font-medium text-[var(--ink-primary)] shadow-sm backdrop-blur-xs transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
        >
          <X className="h-3.5 w-3.5" />
          关闭预览
        </button>
      ) : (
        <button
          type="button"
          onClick={() => {
            setIframeLoaded(false);
            setLivePreview(true);
          }}
          aria-label={`实时预览 ${title}`}
          className="t-sm absolute bottom-2.5 right-2.5 z-10 inline-flex items-center gap-1 rounded-full border border-[var(--border-hairline)] bg-white/92 px-2.5 py-1 font-medium text-[var(--ink-secondary)] shadow-xs backdrop-blur-xs transition-opacity ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] sm:opacity-0 sm:group-hover/thumb:opacity-100 sm:group-focus-within/thumb:opacity-100"
        >
          <Eye className="h-3.5 w-3.5" />
          实时预览
        </button>
      )}
    </div>
  );
};
