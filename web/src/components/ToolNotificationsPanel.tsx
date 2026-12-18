import React from 'react';
import { AlertCircle, Bell, CheckCircle2, Clock, Edit3, ExternalLink, Loader2, MessageSquare, Plus, RefreshCw, Send, SkipForward, Trash2, Webhook, XCircle, Zap } from 'lucide-react';
import { ConfirmDialog } from './ConfirmDialog';
import { useToolNotificationsPanelController } from './notifications/useToolNotificationsPanelController';
import { FORMAT_LABELS, formatDateTime } from './notifications/notifyHelpers';
import type { ToolNotificationsPanelProps } from './notifications/notifyHelpers';
import { NotifyDeliveryHistorySection } from './notifications/NotifyDeliveryHistorySection';
import { NotifyRuleModal } from './notifications/NotifyRuleModal';

export const ToolNotificationsPanel: React.FC<ToolNotificationsPanelProps> = (props) => {
  const ctrl = useToolNotificationsPanelController(props);
  const { onOpenConnections, rules, connections, loading, error, testingRuleId, togglingRuleId, deleteTarget, setDeleteTarget, deleting, loadAll, usableConnections, openCreateModal, openEditModal, handleToggleRule, handleTestRule, handleDeleteRule } = ctrl;
  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      {/* Header & Actions */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Bell className="h-4 w-4 text-[var(--coral)]" />
              <span>定时提醒与事件通知 ({rules.length} / 10)</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              绑定个人、工作空间或平台共享通知通道（如飞书群机器人），按 Cron 时区计划或数据事件自动推送卡片与链接。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void loadAll()}
              disabled={loading}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
            <button
              type="button"
              onClick={openCreateModal}
              disabled={rules.length >= 10}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
            >
              <Plus className="h-4 w-4" />
              新建通知规则
            </button>
          </div>
        </div>

        {!loading && usableConnections.length === 0 && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--amber)]/35 bg-[var(--amber-soft)] px-4 py-3">
            <div className="flex items-start gap-2.5">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-[var(--warn)]" />
              <div className="t-sm text-[var(--ink-primary)]">
                <strong>尚未发现可用的通知通道。</strong>
                请先在「创作者工作台 → 通知通道」添加飞书群机器人或通用 Webhook，随后即可在此绑定规则。
              </div>
            </div>
            {onOpenConnections && (
              <button
                type="button"
                onClick={onOpenConnections}
                className="t-sm inline-flex shrink-0 items-center gap-1 rounded-lg bg-[var(--ink-primary)] px-3 py-1.5 font-medium text-white hover:opacity-90"
              >
                前往配置通道 <ExternalLink className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        )}

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && rules.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">
            正在加载通知规则...
          </div>
        ) : rules.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-12 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">
              当前微应用尚未配置通知规则
            </p>
            <p className="t-sm mx-auto mt-1.5 max-w-md text-[var(--ink-secondary)]">
              你可以设置定时 Cron 提醒（支持 IANA 时区与 KV 动态星期过滤）或数据变更事件推送，并附带直达微应用的跳转按钮。
            </p>
            <button
              type="button"
              onClick={openCreateModal}
              className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
            >
              <Plus className="h-4 w-4" />
              创建第一条通知规则
            </button>
          </div>
        ) : (
          <div className="mt-5 space-y-3.5">
            {rules.map((rule) => {
              const boundConn = connections.find((c) => c.id === rule.connection_id);
              const connName = rule.connection_name || boundConn?.name || rule.connection_id;
              const providerType = rule.provider_type || boundConn?.provider_type;
              const isCron = rule.trigger_type === 'cron';

              return (
                <div
                  key={rule.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {rule.name}
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            rule.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {rule.enabled ? '运行中' : '已暂停'}
                        </span>
                        <span
                          className={`t-sm inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium ${
                            isCron
                              ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                              : 'bg-[var(--violet-soft)] text-[var(--violet)]'
                          }`}
                        >
                          {isCron ? (
                            <>
                              <Clock className="h-3.5 w-3.5" />
                              <span className="t-mono">{rule.cron_expr}</span>
                              <span>· {rule.timezone || 'Asia/Shanghai'}</span>
                            </>
                          ) : (
                            <>
                              <Zap className="h-3.5 w-3.5" />
                              <span>事件：{(rule.events || []).join(', ')}</span>
                            </>
                          )}
                        </span>
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          {providerType === 'feishu_webhook' ? (
                            <MessageSquare className="h-3.5 w-3.5 text-[var(--ok)]" />
                          ) : (
                            <Webhook className="h-3.5 w-3.5 text-[var(--accent)]" />
                          )}
                          <span className="truncate">{connName}</span>
                        </span>
                        <span className="t-sm rounded-md border border-[var(--border-hairline)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          {FORMAT_LABELS[rule.template?.format || 'card']}
                        </span>
                        {rule.template?.mention_all && (
                          <span className="t-sm rounded-md bg-[var(--coral-soft)] px-2 py-0.5 font-medium text-[var(--coral)]">
                            @所有人
                          </span>
                        )}
                      </div>

                      {rule.description && (
                        <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                          {rule.description}
                        </p>
                      )}

                      <div className="t-sm mt-2.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2">
                        {rule.template?.title && (
                          <div className="font-medium text-[var(--ink-primary)]">
                            {rule.template.title}
                          </div>
                        )}
                        {rule.template?.body && (
                          <p className="mt-0.5 line-clamp-2 whitespace-pre-wrap text-[var(--ink-secondary)]">
                            {rule.template.body}
                          </p>
                        )}
                      </div>

                      <div className="t-sm t-num mt-2.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        {isCron && rule.enabled && rule.next_run_at && (
                          <span>
                            下次计划：
                            <strong className="font-medium text-[var(--ink-primary)]">
                              {formatDateTime(rule.next_run_at)}
                            </strong>
                          </span>
                        )}
                        {rule.last_run_at && (
                          <span>上次执行：{formatDateTime(rule.last_run_at)}</span>
                        )}
                        {rule.last_status === 'ok' && (
                          <span className="inline-flex items-center gap-1 text-[var(--ok)]">
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            上次成功
                          </span>
                        )}
                        {rule.last_status === 'skipped' && (
                          <span className="inline-flex items-center gap-1 text-[var(--ink-secondary)]">
                            <SkipForward className="h-3.5 w-3.5" />
                            上次跳过
                          </span>
                        )}
                        {rule.last_status === 'error' && (
                          <span className="inline-flex items-center gap-1 text-[var(--danger)]">
                            <XCircle className="h-3.5 w-3.5" />
                            上次失败{rule.last_error ? `：${rule.last_error}` : ''}
                          </span>
                        )}
                        {rule.condition && rule.condition.kind !== 'always' && (
                          <span className="rounded bg-[var(--bg-subtle)] px-1.5 py-0.2 text-[var(--ink-secondary)]">
                            条件：{rule.condition.kind}
                            {rule.condition.key
                              ? ` (${rule.condition.key}${rule.condition.path ? `.${rule.condition.path}` : ''})`
                              : ''}
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        disabled={testingRuleId === rule.id}
                        onClick={() => void handleTestRule(rule)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                      >
                        {testingRuleId === rule.id ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <Send className="h-3.5 w-3.5 text-[var(--accent)]" />
                        )}
                        测试发送
                      </button>

                      <button
                        type="button"
                        disabled={togglingRuleId === rule.id}
                        onClick={() => void handleToggleRule(rule)}
                        className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                      >
                        {togglingRuleId === rule.id
                          ? '处理中...'
                          : rule.enabled
                            ? '暂停'
                            : '启用'}
                      </button>

                      <button
                        type="button"
                        onClick={() => openEditModal(rule)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                      >
                        <Edit3 className="h-3.5 w-3.5" />
                        编辑
                      </button>

                      <button
                        type="button"
                        onClick={() => setDeleteTarget(rule)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        删除
                      </button>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      <NotifyDeliveryHistorySection ctrl={ctrl} />

      <NotifyRuleModal ctrl={ctrl} />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除通知规则"
        description={
          deleteTarget
            ? `确定要删除通知规则「${deleteTarget.name}」吗？删除后将立即停止定时调度或事件触发。`
            : ''
        }
        confirmLabel="确认删除"
        danger
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void handleDeleteRule()}
      />
    </div>
  );
};
