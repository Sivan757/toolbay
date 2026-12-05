import React, { useEffect, useState } from 'react';
import { Bot, Check, RotateCcw, Star, Trash2 } from 'lucide-react';
import { api } from '../api';
import {
  buildBulkFeedbackAIPrompt,
  buildFeedbackAIPrompt,
  FEEDBACK_KIND_META,
  formatFeedbackTime,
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
    <div className="mx-auto max-w-4xl space-y-5 px-4 py-8 sm:px-6">
      {/* Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <select
            aria-label="按版本筛选反馈"
            value={versionFilter}
            onChange={(e) => setVersionFilter(Number(e.target.value))}
            className="t-sm t-num rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
          >
            <option value={0}>全部版本</option>
            {versions.map((v) => (
              <option key={v.id} value={v.version}>
                v{v.version}
                {v.is_active ? ' (线上)' : ''}
              </option>
            ))}
          </select>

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
        </div>

        <button
          type="button"
          disabled={counts.open === 0}
          onClick={() => void handleCopyBulkOpen()}
          className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:cursor-not-allowed disabled:opacity-45"
        >
          <Bot className="h-4 w-4 text-[var(--accent)]" /> 复制待处理反馈给 AI
        </button>
      </div>

      {/* Feedback list */}
      {loading ? (
        <div className="space-y-3">
          {[1, 2].map((n) => (
            <div
              key={n}
              className="h-32 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]"
            />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-6 py-16 text-center">
          <p className="t-heading">
            {statusFilter === 'open' ? '暂无待处理反馈' : '暂无符合条件的反馈'}
          </p>
          <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
            微应用运行页右下角的反馈入口会将用户意见自动归档到此页面。
          </p>
          {statusFilter === 'open' && counts.total > 0 && (
            <button
              type="button"
              onClick={() => setStatusFilter('all')}
              className="t-sm mt-4 rounded-lg border border-[var(--border-hairline)] px-3.5 py-1.5 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
            >
              查看全部 {counts.total} 条历史反馈
            </button>
          )}
        </div>
      ) : (
        <div className="space-y-3">
          {items.map((item) => {
            const kindMeta = FEEDBACK_KIND_META[item.kind] || FEEDBACK_KIND_META.other;
            const isOpen = item.status === 'open';
            return (
              <div
                key={item.id}
                className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={`t-sm rounded-md border px-2 py-0.5 font-medium ${kindMeta.className}`}
                    >
                      {kindMeta.label}
                    </span>
                    <span className="t-sm t-mono t-num rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-secondary)]">
                      v{item.version}
                    </span>
                    <span
                      className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                        isOpen
                          ? 'bg-[var(--warn)]/12 text-[var(--warn)]'
                          : 'bg-[var(--ok)]/10 text-[var(--ok)]'
                      }`}
                    >
                      {isOpen ? '待处理' : '已解决'}
                    </span>
                    {item.rating > 0 && (
                      <span className="t-sm t-num inline-flex items-center gap-1 text-[var(--ink-secondary)]">
                        <Star className="h-3.5 w-3.5 fill-[var(--warn)] text-[var(--warn)]" />
                        {item.rating}/5
                      </span>
                    )}
                  </div>
                  <span className="t-sm t-num text-[var(--ink-muted)]">
                    {formatFeedbackTime(item.created)}
                  </span>
                </div>

                <p className="t-body mt-3 whitespace-pre-wrap break-words text-[var(--ink-primary)]">
                  {item.content}
                </p>

                {item.contact && (
                  <p className="t-sm mt-2 text-[var(--ink-muted)]">联系方式：{item.contact}</p>
                )}

                <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-hairline)] pt-3">
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      onClick={() => void handleCopyOne(item)}
                      className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                    >
                      <Bot className="h-3.5 w-3.5 text-[var(--accent)]" /> 复制给 AI 修复
                    </button>

                    <button
                      type="button"
                      disabled={busyId === item.id}
                      onClick={() => void handleToggleStatus(item)}
                      className={`t-sm inline-flex items-center gap-1 rounded-lg px-3 py-1.5 font-medium transition-colors ease-studio disabled:opacity-50 ${
                        isOpen
                          ? 'bg-[var(--ok)]/10 text-[var(--ok)] hover:bg-[var(--ok)]/15'
                          : 'border border-[var(--border-hairline)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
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
              </div>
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
