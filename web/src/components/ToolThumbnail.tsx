import React, { useEffect, useRef, useState } from 'react';

interface ToolThumbnailProps {
  src: string;
  title: string;
}

const VIRTUAL_WIDTH = 1120;
const VIRTUAL_HEIGHT = 700;

export const ToolThumbnail: React.FC<ToolThumbnailProps> = ({ src, title }) => {
  const hostRef = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(0.32);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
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
  }, []);

  useEffect(() => {
    setLoaded(false);
  }, [src]);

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
        src={src}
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
    </div>
  );
};
