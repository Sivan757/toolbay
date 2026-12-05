import React from 'react';
import { motion, useReducedMotion } from 'motion/react';

export interface SpringTabOption<T extends string> {
  value: T;
  label: string;
  icon?: React.ReactNode;
  ariaLabel?: string;
}

interface SpringTabsProps<T extends string> {
  layoutId: string;
  options: SpringTabOption<T>[];
  value: T;
  onChange: (value: T) => void;
  size?: 'sm' | 'md';
  className?: string;
}

export function SpringTabs<T extends string>({
  layoutId,
  options,
  value,
  onChange,
  size = 'md',
  className = '',
}: SpringTabsProps<T>) {
  const prefersReduced = useReducedMotion();

  return (
    <div
      role="tablist"
      className={`inline-flex items-center rounded-xl bg-[var(--bg-subtle)] p-1 ${className}`}
    >
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            role="tab"
            type="button"
            aria-selected={active}
            aria-label={opt.ariaLabel || opt.label}
            onClick={() => onChange(opt.value)}
            className={`t-sm t-num relative inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-lg font-medium transition-colors ease-studio ${
              size === 'sm' ? 'px-2.5 py-1' : 'px-3 py-1.5'
            } ${
              active
                ? 'text-[var(--ink-primary)]'
                : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'
            }`}
          >
            {active && (
              <motion.span
                layoutId={layoutId}
                transition={
                  prefersReduced
                    ? { duration: 0.01 }
                    : { type: 'spring', stiffness: 440, damping: 34, mass: 0.8 }
                }
                className="absolute inset-0 rounded-lg bg-[var(--bg-surface)] shadow-[0_1px_2px_rgba(20,20,19,0.06)]"
              />
            )}
            <span className="relative z-10 inline-flex items-center gap-1.5">
              {opt.icon}
              {opt.label && <span>{opt.label}</span>}
            </span>
          </button>
        );
      })}
    </div>
  );
}
