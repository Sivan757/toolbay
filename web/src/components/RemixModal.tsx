import React, { useEffect, useState } from 'react';
import { ChevronDown, ChevronRight, X } from 'lucide-react';
import { api } from '../api';
import type { ToolItem } from '../types';
import { useToast } from './Toast';

interface RemixModalProps {
  sourceSlug: string;
  onClose: () => void;
  onSuccess: (tool: ToolItem) => void;
}

const REMIX_SUFFIX_ALPHABET = 'abcdefghjkmnpqrstuvwxyz23456789';

function buildDefaultRemixSlug(sourceSlug: string): string {
  const base = sourceSlug
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '') || 'app';
  const maxBaseLen = 75;
  const trimmedBase = base.length > maxBaseLen ? base.slice(0, maxBaseLen).replace(/-+$/, '') : base;
  const bytes = new Uint8Array(4);
  if (typeof crypto !== 'undefined' && crypto.getRandomValues) {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < bytes.length; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  let suffix = '';
  for (let i = 0; i < bytes.length; i += 1) {
    suffix += REMIX_SUFFIX_ALPHABET[bytes[i] % REMIX_SUFFIX_ALPHABET.length];
  }
  return `${trimmedBase}-${suffix}`;
}

export const RemixModal: React.FC<RemixModalProps> = ({ sourceSlug, onClose, onSuccess }) => {
  const { notify } = useToast();
  const [newSlug, setNewSlug] = useState(() => buildDefaultRemixSlug(sourceSlug));
  const [name, setName] = useState('');
  const [visibility, setVisibility] = useState<'public' | 'private'>('private');
  const [showCustomSlug, setShowCustomSlug] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    setNewSlug(buildDefaultRemixSlug(sourceSlug));
    setName('');
    setVisibility('private');
    setError('');
  }, [sourceSlug]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!sourceSlug) return;
    const normalizedSlug = newSlug.trim().toLowerCase();
    if (!/^[a-z0-9][a-z0-9-]{1,79}$/.test(normalizedSlug)) {
      setError('新应用标识需以小写字母或数字开头，长度 2-80 位，仅支持小写字母、数字和连字符 -');
      return;
    }

    setSubmitting(true);
    setError('');
    try {
      const res = await api.remixTool(sourceSlug, {
        new_slug: normalizedSlug,
        ...(name.trim() ? { name: name.trim() } : {}),
        visibility,
      });
      notify(`已成功复刻「${res.tool.name}」`, 'success');
      onSuccess(res.tool);
    } catch (err) {
      setError(err instanceof Error ? err.message : '复刻微应用失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      onClick={() => !submitting && onClose()}
      className="tb-animate-fade-in fixed inset-0 z-[85] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[2px]"
    >
      <form
        onClick={(e) => e.stopPropagation()}
        onSubmit={handleSubmit}
        className="tb-animate-dialog-in w-full max-w-md space-y-4 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl"
      >
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="t-heading">复制一份到我的空间</h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              基于「<span className="font-medium text-[var(--ink-primary)]">{sourceSlug}</span>」创建属于你的独立应用（空白数据，不包含原作者收集的内容）。
            </p>
          </div>
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            aria-label="关闭窗口"
            className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div>
          <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
            应用名称（可选）
          </label>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="留空则保留原名称 + (副本)"
            className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
          />
        </div>

        <div>
          <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
            谁可以看到
          </label>
          <select
            value={visibility}
            onChange={(e) => setVisibility(e.target.value as 'public' | 'private')}
            className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
          >
            <option value="private">仅链接可见</option>
            <option value="public">公开展示在广场</option>
          </select>
        </div>

        <div className="border-t border-[var(--border-hairline)] pt-2">
          <button
            type="button"
            onClick={() => setShowCustomSlug((v) => !v)}
            className="t-sm inline-flex items-center gap-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
          >
            {showCustomSlug ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
            自定义网址（可选）
          </button>

          {showCustomSlug && (
            <div className="mt-2.5">
              <input
                required
                value={newSlug}
                onChange={(e) => {
                  setNewSlug(e.target.value.toLowerCase());
                  if (error) setError('');
                }}
                placeholder={`${sourceSlug}-copy`}
                spellCheck={false}
                autoCapitalize="none"
                className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
              />
              <p className="t-sm mt-1 text-[var(--ink-muted)]">
                仅限小写字母、数字和连字符 -，长度 2-80 位。
              </p>
            </div>
          )}
        </div>

        {error && <p className="t-sm text-[var(--danger)]">{error}</p>}

        <div className="flex items-center justify-end gap-2.5 pt-2">
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] disabled:opacity-50"
          >
            取消
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
          >
            {submitting ? '创建中...' : '创建我的副本'}
          </button>
        </div>
      </form>
    </div>
  );
};
