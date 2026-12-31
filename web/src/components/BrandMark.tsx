import React from 'react';

interface BrandMarkProps {
  size?: number;
  showWordmark?: boolean;
  hideWordmarkOnMobile?: boolean;
  className?: string;
}

export const BrandMark: React.FC<BrandMarkProps> = ({
  size = 28,
  showWordmark = false,
  hideWordmarkOnMobile = false,
  className = '',
}) => {
  return (
    <span className={`inline-flex shrink-0 items-center gap-2 whitespace-nowrap ${className}`.trim()}>
      <picture className="shrink-0">
        <source srcSet="/brand-logo.webp" type="image/webp" />
        <img
          src="/brand-logo.png"
          alt="兔贝 ToolBay"
          width={size}
          height={size}
          decoding="async"
          className="tubei-logo-img shrink-0 select-none object-contain"
        />
      </picture>

      {showWordmark && (
        <span
          className={`${
            hideWordmarkOnMobile ? 'hidden sm:inline-flex' : 'inline-flex'
          } items-center gap-1.5 whitespace-nowrap`}
        >
          <span className="text-[18px] font-bold tracking-[-0.03em] text-[var(--ink-primary)]">
            兔贝
          </span>
          <span className="hidden sm:inline-flex items-center rounded-md bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[11px] font-semibold tracking-tight text-[var(--ink-secondary)]">
            ToolBay
          </span>
        </span>
      )}
    </span>
  );
};
