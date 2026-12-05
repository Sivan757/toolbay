import React, { useEffect, useMemo, useRef, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { ArrowRight, Bot, Plus, Search, X } from 'lucide-react';
import type { ToolItem } from '../types';

interface CommandPaletteProps {
  open: boolean;
  tools: ToolItem[];
  isAdmin: boolean;
  onClose: () => void;
  onSelectTool: (slug: string) => void;
  onOpenPublish: () => void;
  onOpenMCP: () => void;
}

export const CommandPalette: React.FC<CommandPaletteProps> = ({
  open,
  tools,
  isAdmin,
  onClose,
  onSelectTool,
  onOpenPublish,
  onOpenMCP,
}) => {
  const [query, setQuery] = useState('');
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) {
      setQuery('');
      return;
    }
    window.setTimeout(() => inputRef.current?.focus(), 20);
  }, [open]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return tools;
    return tools.filter(
      (t) =>
        t.name.toLowerCase().includes(q) ||
        t.slug.toLowerCase().includes(q) ||
        t.category.toLowerCase().includes(q)
    );
  }, [tools, query]);

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          onClick={onClose}
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
          className="fixed inset-0 z-[95] flex items-start justify-center bg-black/25 px-4 pt-[14vh] backdrop-blur-[2px]"
        >
          <motion.div
            onClick={(e) => e.stopPropagation()}
            initial={{ opacity: 0, y: -8, scale: 0.97 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: -6, scale: 0.97 }}
            transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
            className="w-full max-w-xl overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] shadow-2xl"
          >
        <div className="flex items-center gap-2.5 border-b border-[var(--border-hairline)] px-4 py-3">
          <Search className="h-4 w-4 text-[var(--ink-muted)]" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索工具名称、标识或分类..."
            className="t-body flex-1 bg-transparent text-[var(--ink-primary)] placeholder:text-[var(--ink-muted)] focus:outline-none"
          />
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="max-h-80 overflow-y-auto p-2">
          <div className="t-sm px-2.5 py-1.5 font-medium text-[var(--ink-muted)]">快捷操作</div>
          {isAdmin && (
            <button
              type="button"
              onClick={() => {
                onClose();
                onOpenPublish();
              }}
              className="flex w-full items-center justify-between rounded-xl px-3 py-2.5 text-left transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
            >
              <span className="t-body flex items-center gap-2.5 font-medium text-[var(--ink-primary)]">
                <Plus className="h-4 w-4 text-[var(--ink-secondary)]" /> 发布新的 HTML / ZIP 工具
              </span>
              <ArrowRight className="h-4 w-4 text-[var(--ink-muted)]" />
            </button>
          )}
          <button
            type="button"
            onClick={() => {
              onClose();
              onOpenMCP();
            }}
            className="flex w-full items-center justify-between rounded-xl px-3 py-2.5 text-left transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
          >
            <span className="t-body flex items-center gap-2.5 font-medium text-[var(--ink-primary)]">
              <Bot className="h-4 w-4 text-[var(--ink-secondary)]" /> 打开 AI 接入（CLI &amp; Skills）
            </span>
            <ArrowRight className="h-4 w-4 text-[var(--ink-muted)]" />
          </button>

          <div className="t-sm mt-2 px-2.5 py-1.5 font-medium text-[var(--ink-muted)]">
            微应用工具
          </div>
          {filtered.length === 0 ? (
            <div className="t-sm px-3 py-6 text-center text-[var(--ink-muted)]">
              没有找到匹配的工具
            </div>
          ) : (
            filtered.map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => {
                  onClose();
                  onSelectTool(t.slug);
                }}
                className="flex w-full items-center justify-between rounded-xl px-3 py-2.5 text-left transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
              >
                <div className="min-w-0 pr-3">
                  <div className="t-body truncate font-medium text-[var(--ink-primary)]">
                    {t.name}
                  </div>
                  <div className="t-sm truncate text-[var(--ink-muted)]">
                    {t.category} · v{t.active_version}
                  </div>
                </div>
                <ArrowRight className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
              </button>
            ))
          )}
          </div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
};
