import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Lock } from 'lucide-react';

interface ToolThumbnailProps {
  src: string;
  title: string;
  hasPasscode?: boolean;
  eager?: boolean;
}

const VIRTUAL_WIDTH = 1120;
const VIRTUAL_HEIGHT = 700;

export const ToolThumbnail: React.FC<ToolThumbnailProps> = ({
  src,
  title,
  hasPasscode = false,
  eager = false,
}) => {
  const hostRef = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(0.32);
  const [loaded, setLoaded] = useState(false);

  const previewSrc = useMemo(() => {
    if (!src) return src;
    if (src.includes('_tb_preview=')) return src;
    return `${src}${src.includes('?') ? '&' : '?'}_tb_preview=1`;
  }, [src]);

  useEffect(() => {
    if (hasPasscode) return;
    const el = hostRef.current;
    if (!el) return;
    const update = () => {
      const width = el.clientWidth;
      if (width > 0) {
        setScale(width / VIRTUAL_WIDTH);
      }
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [hasPasscode]);

  useEffect(() => {
    setLoaded(false);
  }, [previewSrc]);

  if (hasPasscode) {
    return (
      <div className="relative flex aspect-[16/10] w-full flex-col items-center justify-center overflow-hidden border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 text-center">
        <div className="flex h-11 w-11 items-center justify-center rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] shadow-xs">
          <Lock className="h-5 w-5 text-[var(--accent)]" />
        </div>
        <p className="t-sm mt-3 font-semibold text-[var(--ink-primary)]">已开启口令保护</p>
        <p className="t-sm mt-0.5 text-[var(--ink-muted)]">输入访问口令后即可使用</p>
      </div>
    );
  }

  return (
    <div
      ref={hostRef}
      className="relative aspect-[16/10] w-full overflow-hidden border-b border-[var(--border-hairline)] bg-[var(--bg-surface)]"
    >
      {!loaded && (
        <div className="absolute inset-0 flex items-center justify-center bg-[var(--bg-subtle)]">
          <div className="h-5 w-28 rounded bg-[var(--border-hairline)] opacity-70" />
        </div>
      )}
      <iframe
        src={previewSrc}
        title={title}
        tabIndex={-1}
        loading={eager ? 'eager' : 'lazy'}
        onLoad={() => setLoaded(true)}
        sandbox="allow-scripts"
        style={{
          width: `${VIRTUAL_WIDTH}px`,
          height: `${VIRTUAL_HEIGHT}px`,
          transform: `scale(${scale})`,
          transformOrigin: 'top left',
        }}
        className={`pointer-events-none block border-0 bg-white transition-opacity ease-studio ${
          loaded ? 'opacity-100' : 'opacity-0'
        }`}
      />
    </div>
  );
};
