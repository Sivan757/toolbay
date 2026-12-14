import React from 'react';
import { usePrefersReducedMotion } from '../../hooks/usePrefersReducedMotion';

interface BlurTextProps {
  text: string;
  as?: 'h1' | 'h2' | 'p' | 'span';
  className?: string;
  delayStep?: number;
}

export const BlurText: React.FC<BlurTextProps> = ({
  text,
  as = 'h1',
  className = '',
  delayStep = 0.032,
}) => {
  const prefersReduced = usePrefersReducedMotion();
  const Tag = as;

  if (prefersReduced) {
    return <Tag className={className}>{text}</Tag>;
  }

  const chars = Array.from(text);

  return (
    <Tag className={className} aria-label={text}>
      {chars.map((char, idx) => (
        <span
          key={`${char}-${idx}`}
          aria-hidden="true"
          style={{ '--tb-char-delay': `${(idx * delayStep).toFixed(3)}s` } as React.CSSProperties}
          className="tb-blur-char"
        >
          {char === ' ' ? '\u00A0' : char}
        </span>
      ))}
    </Tag>
  );
};
