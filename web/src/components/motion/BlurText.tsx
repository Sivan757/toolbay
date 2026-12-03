import React from 'react';
import { motion, useReducedMotion } from 'motion/react';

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
  const prefersReduced = useReducedMotion();
  const Tag = as;

  if (prefersReduced) {
    return <Tag className={className}>{text}</Tag>;
  }

  const chars = Array.from(text);

  return (
    <Tag className={className} aria-label={text}>
      {chars.map((char, idx) => (
        <motion.span
          key={`${char}-${idx}`}
          aria-hidden="true"
          initial={{ opacity: 0.01, filter: 'blur(7px)', y: 8 }}
          animate={{ opacity: 1, filter: 'blur(0px)', y: 0 }}
          transition={{
            duration: 0.42,
            delay: idx * delayStep,
            ease: [0.22, 1, 0.36, 1],
          }}
          className="inline-block"
        >
          {char === ' ' ? '\u00A0' : char}
        </motion.span>
      ))}
    </Tag>
  );
};
