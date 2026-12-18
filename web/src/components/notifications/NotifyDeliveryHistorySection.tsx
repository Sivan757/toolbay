import React from 'react';
import { CheckCircle2, ChevronDown, ChevronRight, History, RefreshCw, SkipForward, XCircle } from 'lucide-react';
import type { ToolNotificationsPanelController } from './useToolNotificationsPanelController';
import { TRIGGER_SOURCE_LABELS, formatDateTime } from './notifyHelpers';

export const NotifyDeliveryHistorySection: React.FC<{ ctrl: ToolNotificationsPanelController }> = ({ ctrl }) => {
  const { rules, deliveryRuleFilter, setDeliveryRuleFilter, loadingDeliveries, expandedDeliveryIds, setExpandedDeliveryIds, refreshDeliveries, ruleNameMap, visibleDeliveries } = ctrl;
  return (
    <>
      {/* Delivery History */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h3 className="t-heading flex items-center gap-2">
              <History className="h-4 w-4 text-[var(--ink-secondary)]" />
              <span>投递历史记录 ({visibleDeliveries.length})</span>
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              保留最近 100 条通知投递与跳过审计日志，点击可展开渲染摘要与远端响应
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <select
              aria-label="按规则筛选投递历史"
              value={deliveryRuleFilter}
              onChange={(e) => {
                const next = e.target.value;
                setDeliveryRuleFilter(next);
                void refreshDeliveries(next);
              }}
              className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            >
              <option value="">全部规则</option>
              {rules.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
            <button
              type="button"
              disabled={loadingDeliveries}
              onClick={() => void refreshDeliveries()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loadingDeliveries ? 'animate-spin' : ''}`} />
              刷新日志
            </button>
          </div>
        </div>

        {visibleDeliveries.length === 0 ? (
          <div className="t-sm mt-4 rounded-xl border border-dashed border-[var(--border-strong)] py-10 text-center text-[var(--ink-muted)]">
            暂无投递记录，点击上方规则的「测试发送」可立即验证飞书群或 Webhook 投递
          </div>
        ) : (
          <div className="mt-4 space-y-2.5">
            {visibleDeliveries.map((d) => {
              const expanded = Boolean(expandedDeliveryIds[d.id]);
              const ruleLabel = d.rule_id ? ruleNameMap.get(d.rule_id) || d.rule_id : '通道测试';
              return (
                <div
                  key={d.id || d.delivery_id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]/50 px-4 py-3"
                >
                  <button
                    type="button"
                    onClick={() =>
                      setExpandedDeliveryIds((prev) => ({ ...prev, [d.id]: !prev[d.id] }))
                    }
                    className="flex w-full flex-wrap items-center justify-between gap-2 text-left"
                  >
                    <div className="flex min-w-0 flex-wrap items-center gap-2">
                      {d.status === 'success' ? (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--mint-soft)] px-2 py-0.5 font-medium text-[var(--ok)]">
                          <CheckCircle2 className="h-3.5 w-3.5" /> 成功
                        </span>
                      ) : d.status === 'skipped' ? (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          <SkipForward className="h-3.5 w-3.5" /> 已跳过
                        </span>
                      ) : (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--danger)]/10 px-2 py-0.5 font-medium text-[var(--danger)]">
                          <XCircle className="h-3.5 w-3.5" /> 失败
                        </span>
                      )}
                      <span className="t-sm font-medium text-[var(--ink-primary)]">
                        {ruleLabel}
                      </span>
                      <span className="t-sm rounded-md bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]">
                        {TRIGGER_SOURCE_LABELS[d.trigger_source] || d.trigger_source}
                        {d.event_name ? ` · ${d.event_name}` : ''}
                      </span>
                      {d.rendered_title && (
                        <span className="t-sm truncate text-[var(--ink-secondary)]">
                          {d.rendered_title}
                        </span>
                      )}
                    </div>

                    <div className="t-sm t-num flex shrink-0 items-center gap-3 text-[var(--ink-muted)]">
                      {d.status_code > 0 && <span className="t-mono">HTTP {d.status_code}</span>}
                      <span>{d.duration_ms}ms</span>
                      <span>{formatDateTime(d.created)}</span>
                      {expanded ? (
                        <ChevronDown className="h-4 w-4" />
                      ) : (
                        <ChevronRight className="h-4 w-4" />
                      )}
                    </div>
                  </button>

                  {expanded && (
                    <div className="t-sm mt-3 space-y-2 border-t border-[var(--border-hairline)] pt-3">
                      <div className="flex flex-wrap gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        <span className="t-mono">Delivery ID: {d.delivery_id}</span>
                        <span className="t-num">尝试次数: {d.attempts || 1}</span>
                      </div>
                      {d.error && (
                        <div className="rounded-lg border border-[var(--danger)]/25 bg-[var(--danger)]/5 px-3 py-2 text-[var(--danger)]">
                          {d.error}
                        </div>
                      )}
                      {d.rendered_excerpt && (
                        <div>
                          <div className="mb-1 font-medium text-[var(--ink-secondary)]">
                            渲染内容摘要
                          </div>
                          <pre className="t-mono max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-primary)]">
                            {d.rendered_excerpt}
                          </pre>
                        </div>
                      )}
                      {d.response_excerpt && (
                        <div>
                          <div className="mb-1 font-medium text-[var(--ink-secondary)]">
                            远端响应摘要
                          </div>
                          <pre className="t-mono max-h-32 overflow-auto whitespace-pre-wrap break-words rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-secondary)]">
                            {d.response_excerpt}
                          </pre>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </section>
    </>
  );
};
