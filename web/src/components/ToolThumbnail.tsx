import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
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
  const [armed, setArmed] = useState(false);
  const [loaded, setLoaded] = useState(false);

  const previewSrc = useMemo(() => {
    if (!src) return src;
    if (src.includes('_tb_preview=')) return src;
    return `${src}${src.includes('?') ? '&' : '?'}_tb_preview=1`;
  }, [src]);

  useLayoutEffect(() => {
    if (hasPasscode) return;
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
  }, [hasPasscode]);

  // Defer live sandbox iframe hydration until after Studio first paint + load
  // and only once near/inside the viewport so cards never contend with startup.
  useEffect(() => {
    if (hasPasscode) return;
    const el = hostRef.current;
    if (!el) return;

    let cancelled = false;
    let idleHandle: number | null = null;
    let timerHandle: number | null = null;

    const runArm = () => {
      if (cancelled) return;
      const ric = (window as unknown as {
        requestIdleCallback?: (cb: () => void, opts?: { timeout?: number }) => number;
      }).requestIdleCallback;
      if (typeof ric === 'function') {
        idleHandle = ric(
          () => {
            if (!cancelled) setArmed(true);
          },
          { timeout: eager ? 120 : 400 }
        );
      } else {
        timerHandle = window.setTimeout(() => {
          if (!cancelled) setArmed(true);
        }, eager ? 30 : 120);
      }
    };

    const scheduleArm = () => {
      if (cancelled) return;
      // Never let sandbox preview iframes compete with Studio's window.load
      if (document.readyState === 'complete') {
        runArm();
      } else {
        window.addEventListener('load', runArm, { once: true });
      }
    };

    const cleanupTimers = () => {
      cancelled = true;
      window.removeEventListener('load', runArm);
      const cic = (window as unknown as { cancelIdleCallback?: (id: number) => void }).cancelIdleCallback;
      if (idleHandle !== null && typeof cic === 'function') {
        cic(idleHandle);
      }
      if (timerHandle !== null) {
        window.clearTimeout(timerHandle);
      }
    };

    if (typeof IntersectionObserver === 'undefined') {
      scheduleArm();
      return cleanupTimers;
    }

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          observer.disconnect();
          scheduleArm();
        }
      },
      { rootMargin: eager ? '320px 0px' : '160px 0px' }
    );
    observer.observe(el);

    return () => {
      observer.disconnect();
      cleanupTimers();
    };
  }, [hasPasscode, eager]);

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
      {armed && (
        <iframe
          src={previewSrc}
          title={title}
          tabIndex={-1}
          loading="lazy"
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
      )}
    </div>
  );
};
