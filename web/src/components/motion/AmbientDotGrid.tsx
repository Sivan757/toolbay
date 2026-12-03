import React, { useEffect, useState } from 'react';
import { useReducedMotion } from 'motion/react';

export const AmbientDotGrid: React.FC = () => {
  const prefersReduced = useReducedMotion();
  const [pointer, setPointer] = useState({ x: 50, y: 20, active: false });

  useEffect(() => {
    if (prefersReduced) return;
    const onMove = (e: MouseEvent) => {
      setPointer({ x: e.clientX, y: e.clientY, active: true });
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
      {!prefersReduced && pointer.active && (
        <div
          className="absolute inset-0 transition-opacity duration-300"
          style={{
            backgroundImage:
              'radial-gradient(circle, rgba(35, 71, 229, 0.24) 1.25px, transparent 1.25px)',
            backgroundSize: '22px 22px',
            maskImage: `radial-gradient(240px circle at ${pointer.x}px ${pointer.y - 56}px, black, transparent 75%)`,
            WebkitMaskImage: `radial-gradient(240px circle at ${pointer.x}px ${pointer.y - 56}px, black, transparent 75%)`,
          }}
        />
      )}
    </div>
  );
};
