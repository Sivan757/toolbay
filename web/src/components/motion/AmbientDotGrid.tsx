import React, { useEffect, useRef } from 'react';
import { usePrefersReducedMotion } from '../../hooks/usePrefersReducedMotion';

export const AmbientDotGrid: React.FC = () => {
  const prefersReduced = usePrefersReducedMotion();
  const glowRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (prefersReduced) return;
    const onMove = (e: MouseEvent) => {
      const el = glowRef.current;
      if (!el) return;
      const mask = `radial-gradient(240px circle at ${e.clientX}px ${e.clientY - 56}px, black, transparent 75%)`;
      el.style.maskImage = mask;
      el.style.webkitMaskImage = mask;
      el.style.opacity = '1';
    };
    window.addEventListener('mousemove', onMove, { passive: true });
    return () => window.removeEventListener('mousemove', onMove);
  }, [prefersReduced]);

  return (
    <div
      aria-hidden="true"
      className="pointer-events-none absolute inset-x-0 top-0 h-[360px] overflow-hidden"
    >
      <div
        className="absolute inset-0"
        style={{
          backgroundImage:
            'radial-gradient(circle, rgba(20, 20, 19, 0.09) 1px, transparent 1px)',
          backgroundSize: '22px 22px',
          maskImage: 'linear-gradient(to bottom, black 25%, transparent 100%)',
          WebkitMaskImage: 'linear-gradient(to bottom, black 25%, transparent 100%)',
        }}
      />
      {!prefersReduced && (
        <div
          ref={glowRef}
          className="absolute inset-0 transition-opacity duration-300"
          style={{
            opacity: 0,
            backgroundImage:
              'radial-gradient(circle, rgba(35, 71, 229, 0.24) 1.25px, transparent 1.25px)',
            backgroundSize: '22px 22px',
          }}
        />
      )}
    </div>
  );
};
