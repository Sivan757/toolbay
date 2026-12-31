import React, { useEffect, useMemo, useState } from 'react';
import {
  Bot,
  Check,
  MessageSquareText,
  RotateCcw,
  Search,
  Sparkles,
  Star,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api';
import {
  buildBulkFeedbackAIPrompt,
  buildFeedbackAIPrompt,
  FEEDBACK_KIND_META,
  formatFeedbackTime,
  formatRelativeFeedbackTime,
} from '../feedbackHelpers';
import type { FeedbackCounts, FeedbackItem, VersionItem } from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { SpringTabs } from './motion';
import { useToast } from './Toast';

interface ToolFeedbackPanelProps {
  slug: string;
  toolName?: string;
  versions: VersionItem[];
  initialVersion?: number;
  onOpenCountChange?: (openCount: number) => void;
}

type StatusFilter = 'open' | 'resolved' | 'all';
type KindFilter = 'all' | FeedbackItem['kind'];

const KIND_FILTER_OPTIONS: { value: KindFilter; label: string }[] = [
  { value: 'all', label: '全部类型' },
  { value: 'bug', label: '问题反馈' },
  { value: 'idea', label: '功能建议' },
  { value: 'praise', label: '点赞好评' },
  { value: 'other', label: '其他反馈' },
];

export const ToolFeedbackPanel: React.FC<ToolFeedbackPanelProps> = ({
  slug,
  toolName,
  versions,
  initialVersion = 0,
  onOpenCountChange,
}) => {
  const { notify } = useToast();
  const [versionFilter, setVersionFilter] = useState<number>(initialVersion);
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('open');
  const [kindFilter, setKindFilter] = useState<KindFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [items, setItems] = useState<FeedbackItem[]>([]);
  const [counts, setCounts] = useState<FeedbackCounts>({ total: 0, open: 0, resolved: 0 });
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<FeedbackItem | null>(null);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    setVersionFilter(initialVersion);
  }, [initialVersion]);

  const loadFeedback = async (ver: number, status: StatusFilter) => {
    setLoading(true);
    try {
      const res = await api.listFeedback(slug, { version: ver, status });
      setItems(res.items);
      setCounts(res.counts);
      if (ver === 0) {
        onOpenCountChange?.(res.counts.open);
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '加载反馈失败', 'error');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadFeedback(versionFilter, statusFilter);
  }, [slug, versionFilter, statusFilter]);

  const filteredItems = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return items.filter((item) => {
      if (kindFilter !== 'all' && item.kind !== kindFilter) return false;
      if (!q) return true;
      return (
        item.content.toLowerCase().includes(q) ||
        (item.contact || '').toLowerCase().includes(q) ||
        `v${item.version}`.includes(q) ||
        item.id.toLowerCase().includes(q)
      );
    });
  }, [items, kindFilter, searchQuery]);

  const hasClientFilter = kindFilter !== 'all' || searchQuery.trim().length > 0;

  const handleCopyOne = async (item: FeedbackItem) => {
    try {
      await navigator.clipboard.writeText(buildFeedbackAIPrompt(item, toolName));
      notify('已复制单条修复提示词给 AI', 'success');
    } catch {
      notify('复制失败，请检查剪贴板权限', 'error');
    }
  };

  const handleCopyBulkOpen = async () => {
    try {
      let openItems = items.filter((i) => i.status === 'open');
      if (statusFilter === 'resolved' || openItems.length === 0) {
        const res = await api.listFeedback(slug, { version: versionFilter, status: 'open' });
        openItems = res.items;
      }
      if (openItems.length === 0) {
        notify('当前没有待处理的反馈', 'info');
        return;
      }
      await navigator.clipboard.writeText(
        buildBulkFeedbackAIPrompt(slug, toolName || slug, openItems)
      );
      notify(`已复制 ${openItems.length} 条待处理反馈给 AI`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '复制失败', 'error');
    }
  };

  const handleToggleStatus = async (item: FeedbackItem) => {
    const nextStatus: 'open' | 'resolved' = item.status === 'open' ? 'resolved' : 'open';
    setBusyId(item.id);
    try {
      await api.updateFeedbackStatus(slug, item.id, nextStatus);
      notify(nextStatus === 'resolved' ? '已标记为已解决' : '已重新打开反馈', 'success');
      await loadFeedback(versionFilter, statusFilter);
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新状态失败', 'error');
    } finally {
      setBusyId('');
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteFeedback(slug, deleteTarget.id);
      setDeleteTarget(null);
      notify('反馈已删除', 'success');
      await loadFeedback(versionFilter, statusFilter);
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除失败', 'error');
    } finally {
      setDeleting(false);
    }
  };

  return (
    <div className="mx-auto max-w-4xl space-y-5 px-4 py-6 sm:px-6 sm:py-8">
      {/* Header + Primary AI Loop CTA */}
      <div className="flex flex-wrap items-start justify-between gap-3 sm:items-center">
        <div className="min-w-0">
          <h2 className="t-heading">用户反馈与 AI 修复闭环</h2>
          <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
            一键打包用户意见发送给 AI 编程助手，修复发布后即可标记解决
          </p>
        </div>

        <button
          type="button"
          disabled={counts.open === 0}
          onClick={() => void handleCopyBulkOpen()}
          className={`t-sm inline-flex items-center gap-1.5 rounded-xl px-4 py-2 font-medium transition-all ease-studio ${
            counts.open > 0
              ? 'bg-[var(--accent)] text-white shadow-sm hover:opacity-92'
              : 'cursor-not-allowed border border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-muted)] opacity-70'
          }`}
        >
          <Bot className="h-4 w-4 shrink-0" />
          <span>
            {counts.open > 0
              ? `复制 ${counts.open} 条待处理反馈给 AI`
              : '复制待处理反馈给 AI'}
          </span>
        </button>
      </div>

      {/* Filter Card */}
      <div className="space-y-3 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3.5 sm:p-4">
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex flex-wrap items-center gap-2.5">
            <SpringTabs
              layoutId="feedback-status-tab"
              size="sm"
              value={statusFilter}
              onChange={setStatusFilter}
              options={[
                { value: 'open', label: `待处理 (${counts.open})` },
                { value: 'resolved', label: `已解决 (${counts.resolved})` },
                { value: 'all', label: `全部 (${counts.total})` },
              ]}
            />

            <select
              aria-label="按版本筛选反馈"
              value={versionFilter}
              onChange={(e) => setVersionFilter(Number(e.target.value))}
              className="t-sm t-num rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            >
              <option value={0}>全部版本</option>
              {versions.map((v) => (
                <option key={v.id} value={v.version}>
                  v{v.version}
                  {v.is_active ? ' (线上)' : ''}
                </option>
              ))}
            </select>
          </div>

          <div className="relative w-full sm:w-64">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ink-muted)]" />
            <input
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="搜索内容、联系方式或版本…"
              aria-label="搜索反馈"
              className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-1.5 pl-9 pr-8 text-[var(--ink-primary)] placeholder:text-[var(--ink-muted)] focus:border-[var(--accent)] focus:outline-none"
            />
            {searchQuery && (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={() => setSearchQuery('')}
                className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        </div>

        {/* Kind Filter Chips */}
        <div className="flex flex-wrap items-center gap-2">
          {KIND_FILTER_OPTIONS.map((opt) => {
            const active = kindFilter === opt.value;
            return (
              <button
                key={opt.value}
                type="button"
                onClick={() => setKindFilter(opt.value)}
                className={`t-sm shrink-0 rounded-full border px-3 py-1 font-medium transition-colors ease-studio ${
                  active
                    ? 'border-[var(--ink-primary)] bg-[var(--ink-primary)] text-white'
                    : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]'
                }`}
              >
                {opt.label}
              </button>
            );
          })}
          {hasClientFilter && (
            <button
              type="button"
              onClick={() => {
                setKindFilter('all');
                setSearchQuery('');
              }}
              className="t-sm shrink-0 px-2 py-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
            >
              重置筛选
            </button>
          )}
        </div>
      </div>

      {/* Feedback list */}
      {loading ? (
        <div className="space-y-3">
          {[1, 2].map((n) => (
            <div
              key={n}
              className="h-36 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]"
            />
          ))}
        </div>
      ) : filteredItems.length === 0 ? (
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-6 py-14 text-center sm:py-16">
          <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-2xl bg-[var(--accent-soft)] text-[var(--accent)]">
            {hasClientFilter ? (
              <Search className="h-5 w-5" />
            ) : (
              <MessageSquareText className="h-5 w-5" />
            )}
          </div>
          <p className="t-heading">
            {hasClientFilter
              ? '没有找到匹配的反馈'
              : statusFilter === 'open'
                ? '暂无待处理反馈'
                : '暂无符合条件的反馈'}
          </p>
          <p className="t-body mx-auto mt-1.5 max-w-md text-[var(--ink-secondary)]">
            {hasClientFilter
              ? '试试更换关键词或切换反馈类型筛选条件。'
              : '微应用运行页右下角的反馈入口会将用户意见自动归档到这里，方便一键打包给 AI 修复。'}
          </p>

          <div className="mt-5 flex flex-wrap items-center justify-center gap-2.5">
            {hasClientFilter && (
              <button
                type="button"
                onClick={() => {
                  setKindFilter('all');
                  setSearchQuery('');
                }}
                className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90"
              >
                清除筛选条件
              </button>
            )}
            {statusFilter === 'open' && counts.total > 0 && (
              <button
                type="button"
                onClick={() => setStatusFilter('all')}
                className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-2 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
              >
                查看全部 {counts.total} 条历史反馈
              </button>
            )}
          </div>

          {!hasClientFilter && counts.total === 0 && (
            <div className="t-sm mx-auto mt-6 inline-flex items-center gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2 text-[var(--ink-secondary)]">
              <Sparkles className="h-4 w-4 shrink-0 text-[var(--accent)]" />
              <span>收到反馈后，点击「复制给 AI 修复」即可生成完整修复提示词</span>
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-3">
          {filteredItems.map((item) => {
            const kindMeta = FEEDBACK_KIND_META[item.kind] || FEEDBACK_KIND_META.other;
            const isOpen = item.status === 'open';
            const leftAccentClass = !isOpen
              ? 'border-l-[var(--border-strong)]'
              : item.kind === 'bug'
                ? 'border-l-[var(--danger)]'
                : item.kind === 'idea'
                  ? 'border-l-[var(--accent)]'
                  : item.kind === 'praise'
                    ? 'border-l-[var(--ok)]'
                    : 'border-l-[var(--warn)]';

            return (
              <article
                key={item.id}
                className={`rounded-2xl border border-[var(--border-hairline)] border-l-4 ${leftAccentClass} bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)] sm:p-5`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={`t-sm rounded-md border px-2 py-0.5 font-medium ${kindMeta.className}`}
                    >
                      {kindMeta.label}
                    </span>
                    <span className="t-sm t-mono t-num rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                      v{item.version}
                    </span>
                    <span
                      className={`t-sm inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium ${
                        isOpen
                          ? 'bg-[var(--warn)]/12 text-[var(--warn)]'
                          : 'bg-[var(--ok)]/10 text-[var(--ok)]'
                      }`}
                    >
                      <span
                        className={`h-1.5 w-1.5 rounded-full ${
                          isOpen ? 'bg-[var(--warn)]' : 'bg-[var(--ok)]'
                        }`}
                      />
                      {isOpen ? '待处理' : '已解决'}
                    </span>
                    {item.rating > 0 && (
                      <span className="t-sm t-num inline-flex items-center gap-1 text-[var(--ink-secondary)]">
                        <Star className="h-3.5 w-3.5 fill-[var(--amber)] text-[var(--amber)]" />
                        {item.rating}/5
                      </span>
                    )}
                  </div>
                  <time
                    dateTime={item.created}
                    title={formatFeedbackTime(item.created)}
                    className="t-sm t-num text-[var(--ink-muted)]"
                  >
                    {formatRelativeFeedbackTime(item.created)}
                  </time>
                </div>

                <p className="t-body mt-3 whitespace-pre-wrap break-words text-[var(--ink-primary)]">
                  {item.content}
                </p>

                {item.contact && (
                  <p className="t-sm mt-2.5 inline-flex max-w-full items-center gap-1.5 rounded-lg bg-[var(--bg-canvas)] px-2.5 py-1 text-[var(--ink-secondary)]">
                    <span className="shrink-0 text-[var(--ink-muted)]">联系方式</span>
                    <span className="truncate font-medium">{item.contact}</span>
                  </p>
                )}

                <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-hairline)] pt-3">
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      onClick={() => void handleCopyOne(item)}
                      className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent)]/25 bg-[var(--accent-soft)] px-3 py-1.5 font-medium text-[var(--accent)] transition-opacity ease-studio hover:opacity-85"
                    >
                      <Bot className="h-3.5 w-3.5" /> 复制给 AI 修复
                    </button>

                    <button
                      type="button"
                      disabled={busyId === item.id}
                      onClick={() => void handleToggleStatus(item)}
                      className={`t-sm inline-flex items-center gap-1 rounded-lg px-3 py-1.5 font-medium transition-colors ease-studio disabled:opacity-50 ${
                        isOpen
                          ? 'bg-[var(--ok)]/10 text-[var(--ok)] hover:bg-[var(--ok)]/16'
                          : 'border border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                      }`}
                    >
                      {isOpen ? (
                        <>
                          <Check className="h-3.5 w-3.5" /> 标记已解决
                        </>
                      ) : (
                        <>
                          <RotateCcw className="h-3.5 w-3.5" /> 重新打开
                        </>
                      )}
                    </button>
                  </div>

                  <button
                    type="button"
                    onClick={() => setDeleteTarget(item)}
                    className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                  >
                    <Trash2 className="h-3.5 w-3.5" /> 删除
                  </button>
                </div>
              </article>
            );
          })}
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除这条反馈"
        description="删除后无法恢复。如果问题已修复，建议优先使用「标记已解决」保留记录。"
        confirmLabel="确认删除"
        danger
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void handleConfirmDelete()}
      />
    </div>
  );
};
