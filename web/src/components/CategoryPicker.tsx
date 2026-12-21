import React from 'react';
import {
  CANONICAL_CATEGORIES,
  isCanonicalCategory,
  normalizeCategory,
} from '../categories';

interface CategoryPickerProps {
  value: string;
  onChange: (value: string) => void;
  compact?: boolean;
}

export const CategoryPicker: React.FC<CategoryPickerProps> = ({
  value,
  onChange,
  compact = false,
}) => {
  const normalized = normalizeCategory(value);
  const isCustom = Boolean(normalized) && !isCanonicalCategory(normalized);

  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="选择分类">
        {CANONICAL_CATEGORIES.map((cat) => {
          const active = normalized === cat;
          return (
            <button
              key={cat}
              type="button"
              aria-pressed={active}
              onClick={() => onChange(cat)}
              className={`t-sm rounded-lg border font-medium whitespace-nowrap transition-colors ease-studio ${
                compact ? 'px-2.5 py-1' : 'px-3 py-1.5'
              } ${
                active
                  ? 'border-[var(--ink-primary)] bg-[var(--ink-primary)] text-white'
                  : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]'
              }`}
            >
              {cat}
            </button>
          );
        })}
      </div>
      {isCustom && (
        <p className="t-sm text-[var(--ink-muted)]">
          当前保留自定义分类「{normalized}」，点击上方标签可归入标准分类。
        </p>
      )}
    </div>
  );
};
