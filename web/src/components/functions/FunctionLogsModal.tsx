import React, { useCallback, useEffect, useState } from 'react';
import { Radio, RefreshCw, X } from 'lucide-react';
import { api } from '../../api';
import type { FunctionDTO, FunctionLogDTO, FunctionStatus } from '../../types';
import { ModalDialog } from '../ModalDialog';
import { useToast } from '../Toast';
import {
  FUNCTION_STATUS_META,
  METHOD_BADGE_CLASSES,
  formatFnTime,
  formatMemoryMB,
} from './functionHelpers';

interface FunctionLogsModalProps {
  slug: string;
  open: boolean;
  targetFn: FunctionDTO | null; // null => tool-wide logs
  onClose: () => void;
}

const STATUS_FILTER_OPTIONS: { value: '' | FunctionStatus; label: string }[] = [
  { value: '', label: '全部状态' },
  { value: 'error', label: '错误' },
  { value: 'timeout', label: '超时' },
  { value: 'oom', label: '超出内存' },
  { value: 'streamed', label: '流式响应' },
  { value: 'ok', label: '成功' },
];

export const FunctionLogsModal: React.FC<FunctionLogsModalProps> = ({
  slug,
  open,
  targetFn,
  onClose,
}) => {
  const { notify } = useToast();
  const [logs, setLogs] = useState<FunctionLogDTO[]>([]);
  const [loading, setLoading] = useState(false);
  const [statusFilter, setStatusFilter] = useState<'' | FunctionStatus>('');
  const [activeLog, setActiveLog] = useState<FunctionLogDTO | null>(null);

  const loadLogs = useCallback(async () => {
    if (!open) return;
    setLoading(true);
    try {
      const res = targetFn && !statusFilter
        ? await api.listFunctionLogs(slug, targetFn.id, 50)
        : await api.listToolFunctionLogs(slug, {
            limit: 50,
            ...(targetFn ? { function_id: targetFn.id } : {}),
            ...(statusFilter ? { status: statusFilter } : {}),
          });
      const list = res.items || [];
      setLogs(list);
      setActiveLog((prev) =>
        prev && list.some((item) => item.id === prev.id) ? prev : list[0] || null
      );
    } catch (err) {
      notify(err instanceof Error ? err.message : '加载函数日志失败', 'error');
    } finally {
      setLoading(false);
    }
  }, [open, slug, targetFn, statusFilter, notify]);

  useEffect(() => {
    if (open) {
      void loadLogs();
    }
  }, [open, loadLogs]);

  return (
    <ModalDialog
      open={open}
      onClose={onClose}
      lightDismiss
      ariaLabelledBy="fn-logs-title"
      className="w-full max-w-4xl"
    >
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--border-hairline)] px-5 py-3.5">
        <div className="min-w-0">
          <h3 id="fn-logs-title" className="t-heading truncate">
            {targetFn ? `函数执行日志：${targetFn.name}` : '最近函数执行与错误日志'}
          </h3>
          <p className="t-sm text-[var(--ink-muted)]">
            默认记录错误、慢请求及开启调试日志的调用（异步批量落盘，单应用保留最近 200 条）
          </p>
        </div>
        <div className="flex items-center gap-2">
          <select
            aria-label="按状态筛选日志"
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value as '' | FunctionStatus)}
            className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
          >
            {STATUS_FILTER_OPTIONS.map((opt) => (
              <option key={opt.value || 'all'} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
          <button
            type="button"
            disabled={loading}
            onClick={() => void loadLogs()}
            className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] px-2.5 py-1.5 text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </button>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭"
            className="rounded-lg p-1.5 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      <div className="grid min-h-0 flex-1 grid-cols-1 overflow-y-auto md:grid-cols-5 md:overflow-hidden">
        <div className="max-h-64 space-y-1.5 overflow-y-auto border-b border-[var(--border-hairline)] p-3 md:col-span-2 md:max-h-none md:border-b-0 md:border-r">
          {loading && logs.length === 0 ? (
            <p className="t-sm py-8 text-center text-[var(--ink-muted)]">正在加载日志...</p>
          ) : logs.length === 0 ? (
            <p className="t-sm py-8 text-center text-[var(--ink-muted)]">暂无匹配的调用日志</p>
          ) : (
            logs.map((item) => {
              const meta = FUNCTION_STATUS_META[item.status] || FUNCTION_STATUS_META.error;
              const selected = activeLog?.id === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setActiveLog(item)}
                  className={`w-full rounded-lg border px-3 py-2 text-left transition-colors ${
                    selected
                      ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                      : 'border-[var(--border-hairline)] hover:border-[var(--border-strong)]'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-1.5">
                      <span className={`t-sm rounded px-1.5 py-0.5 font-medium ${meta.cls}`}>
                        {meta.label}
                      </span>
                      <span
                        className={`t-sm t-mono rounded px-1.5 py-0.5 font-medium ${
                          METHOD_BADGE_CLASSES[item.method] || 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                        }`}
                      >
                        {item.method}
                      </span>
                    </div>
                    <span className="t-sm t-mono t-num text-[var(--ink-secondary)]">
                      {item.http_status || '-'}
                    </span>
                  </div>
                  <div className="t-sm t-mono mt-1 truncate text-[var(--ink-primary)]">
                    {item.route}
                    {!targetFn && item.function_name ? ` · ${item.function_name}` : ''}
                  </div>
                  <div className="t-sm t-num mt-1 flex items-center justify-between text-[var(--ink-muted)]">
                    <span>{formatFnTime(item.created)}</span>
                    <span>{item.duration_ms}ms</span>
                  </div>
                </button>
              );
            })
          )}
        </div>

        <div className="space-y-3 p-4 md:col-span-3 md:overflow-y-auto">
          {!activeLog ? (
            <p className="t-sm py-10 text-center text-[var(--ink-muted)]">
              选择左侧一条日志记录查看详情
            </p>
          ) : (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <span
                  className={`t-sm rounded px-2 py-0.5 font-medium ${
                    (FUNCTION_STATUS_META[activeLog.status] || FUNCTION_STATUS_META.error).cls
                  }`}
                >
                  {(FUNCTION_STATUS_META[activeLog.status] || FUNCTION_STATUS_META.error).label}
                </span>
                <span className="t-sm t-mono rounded bg-[var(--bg-canvas)] border border-[var(--border-hairline)] px-2 py-0.5 text-[var(--ink-primary)]">
                  {activeLog.method} {activeLog.route}
                </span>
                <span className="t-sm t-mono t-num text-[var(--ink-secondary)]">
                  HTTP {activeLog.http_status}
                </span>
                {activeLog.streamed && (
                  <span className="t-sm inline-flex items-center gap-1 rounded bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                    <Radio className="h-3.5 w-3.5" />
                    流式响应
                  </span>
                )}
              </div>

              <div className="t-sm t-num flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-secondary)]">
                <span>耗时：<strong>{activeLog.duration_ms} ms</strong></span>
                <span>内存峰值：<strong>{formatMemoryMB(activeLog.memory_peak_kb)}</strong></span>
                <span>HTTP 出站：<strong>{activeLog.http_requests}</strong></span>
                {activeLog.triggered_by && <span>调用者：{activeLog.triggered_by}</span>}
              </div>

              {activeLog.error && (
                <div className="t-sm rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/5 p-3 text-[var(--danger)] whitespace-pre-wrap break-all">
                  {activeLog.error}
                </div>
              )}

              <div className="space-y-1">
                <div className="t-sm font-medium text-[var(--ink-primary)]">运行日志</div>
                <pre className="t-sm t-mono min-h-[140px] overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 text-[var(--ink-secondary)] whitespace-pre-wrap break-all">
                  {activeLog.logs || '（无日志输出）'}
                </pre>
              </div>
            </>
          )}
        </div>
      </div>
    </ModalDialog>
  );
};
