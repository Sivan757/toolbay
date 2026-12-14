import React, { useCallback, useLayoutEffect, useRef, useState } from 'react';
import { usePrefersReducedMotion } from '../../hooks/usePrefersReducedMotion';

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
  onOptionHover?: (value: T) => void;
  size?: 'sm' | 'md';
  className?: string;
}

export function SpringTabs<T extends string>({
  layoutId,
  options,
  value,
  onChange,
  onOptionHover,
  size = 'md',
  className = '',
}: SpringTabsProps<T>) {
  const prefersReduced = usePrefersReducedMotion();
  const containerRef = useRef<HTMLDivElement>(null);
  const buttonRefs = useRef<Map<T, HTMLButtonElement>>(new Map());
  const hasInitializedRef = useRef(false);
  const [animateSlide, setAnimateSlide] = useState(false);
  const [pill, setPill] = useState({ left: 0, top: 0, width: 0, height: 0, ready: false });

  const measure = useCallback(() => {
    const activeBtn = buttonRefs.current.get(value);
    if (!activeBtn) {
      setPill((prev) => (prev.ready ? { ...prev, ready: false } : prev));
      return;
    }
    const next = {
      left: activeBtn.offsetLeft,
      top: activeBtn.offsetTop,
      width: activeBtn.offsetWidth,
      height: activeBtn.offsetHeight,
      ready: activeBtn.offsetWidth > 0 && activeBtn.offsetHeight > 0,
    };
    setPill((prev) => {
      if (
        prev.left === next.left &&
        prev.top === next.top &&
        prev.width === next.width &&
        prev.height === next.height &&
        prev.ready === next.ready
      ) {
        return prev;
      }
      return next;
    });
    if (next.ready && !hasInitializedRef.current) {
      hasInitializedRef.current = true;
    }
  }, [value]);

  useLayoutEffect(() => {
    if (hasInitializedRef.current && !prefersReduced) {
      setAnimateSlide(true);
    }
    measure();

    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(measure);
    if (containerRef.current) ro.observe(containerRef.current);
    const activeBtn = buttonRefs.current.get(value);
    if (activeBtn) ro.observe(activeBtn);
    return () => ro.disconnect();
  }, [measure, options, size, value, prefersReduced]);

  return (
    <div
      ref={containerRef}
      role="tablist"
      data-layout-id={layoutId}
      className={`relative inline-flex items-center rounded-xl bg-[var(--bg-subtle)] p-1 ${className}`}
    >
      {pill.ready && (
        <span
          aria-hidden="true"
          style={{
            width: `${pill.width}px`,
            height: `${pill.height}px`,
            transform: `translate3d(${pill.left}px, ${pill.top}px, 0)`,
            transition:
              prefersReduced || !animateSlide
                ? 'none'
                : 'transform 220ms cubic-bezier(0.22, 1, 0.36, 1), width 220ms cubic-bezier(0.22, 1, 0.36, 1), height 220ms cubic-bezier(0.22, 1, 0.36, 1)',
          }}
          className="pointer-events-none absolute left-0 top-0 rounded-lg bg-[var(--bg-surface)] shadow-[0_1px_2px_rgba(20,20,19,0.06)]"
        />
      )}

      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            ref={(el) => {
              if (el) {
                buttonRefs.current.set(opt.value, el);
              } else {
                buttonRefs.current.delete(opt.value);
              }
            }}
            role="tab"
            type="button"
            aria-selected={active}
            aria-label={opt.ariaLabel || opt.label}
            onClick={() => onChange(opt.value)}
            onMouseEnter={onOptionHover ? () => onOptionHover(opt.value) : undefined}
            onFocus={onOptionHover ? () => onOptionHover(opt.value) : undefined}
            className={`t-sm t-num relative inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg font-medium transition-colors ease-studio ${
              size === 'sm' ? 'px-2.5 py-1' : 'px-3 py-1.5'
            } ${
              active
                ? 'text-[var(--ink-primary)]'
                : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'
            }`}
          >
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
