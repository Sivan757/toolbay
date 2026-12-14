import React, { useRef } from 'react';
import { usePrefersReducedMotion } from '../../hooks/usePrefersReducedMotion';

interface SpotlightCardProps {
  children: React.ReactNode;
  className?: string;
  index?: number;
}

export const SpotlightCard: React.FC<SpotlightCardProps> = ({
  children,
  className = '',
  index = 0,
}) => {
  const cardRef = useRef<HTMLElement>(null);
  const spotRef = useRef<HTMLDivElement>(null);
  const prefersReduced = usePrefersReducedMotion();

  const handleMove = (e: React.MouseEvent<HTMLElement>) => {
    if (prefersReduced || !cardRef.current || !spotRef.current) return;
    const rect = cardRef.current.getBoundingClientRect();
    spotRef.current.style.setProperty('--spot-x', `${e.clientX - rect.left}px`);
    spotRef.current.style.setProperty('--spot-y', `${e.clientY - rect.top}px`);
    spotRef.current.style.opacity = '1';
  };

  const handleLeave = () => {
    if (spotRef.current) {
      spotRef.current.style.opacity = '0';
    }
  };

  return (
    <article
      ref={cardRef}
      onMouseMove={handleMove}
      onMouseLeave={handleLeave}
      style={
        prefersReduced
          ? undefined
          : ({ '--tb-card-delay': `${Math.min(index * 55, 300)}ms` } as React.CSSProperties)
      }
      className={`group relative flex h-full flex-col overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] shadow-[0_1px_2px_rgba(20,20,19,0.03)] hover:border-[var(--border-strong)] hover:shadow-[0_12px_30px_-14px_rgba(20,20,19,0.14)] ${
        prefersReduced ? 'transition-[border-color,box-shadow] ease-studio' : 'tb-card-enter'
      } ${className}`}
    >
      {!prefersReduced && (
        <div
          ref={spotRef}
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 z-10 transition-opacity duration-200"
          style={{
            opacity: 0,
            background:
              'radial-gradient(400px circle at var(--spot-x, 0px) var(--spot-y, 0px), rgba(35, 71, 229, 0.065), transparent 65%)',
          }}
        />
      )}
      <div className="relative z-0 flex h-full flex-col">{children}</div>
    </article>
  );
};
