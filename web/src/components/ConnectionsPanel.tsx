import React from 'react';
import { Building2, CheckCircle2, Edit3, Globe, Loader2, Lock, MessageSquare, Plus, RefreshCw, Send, Trash2, User, Webhook, XCircle } from 'lucide-react';
import { ConfirmDialog } from './ConfirmDialog';
import { SpringTabs } from './motion';
import { useConnectionsPanelController } from './connections/useConnectionsPanelController';
import { PROVIDER_META, SCOPE_LABELS, formatDateTime } from './connections/useConnectionsPanelController';
import type { ConnectionsPanelProps } from './connections/useConnectionsPanelController';
import { ConnectionFormModal } from './connections/ConnectionFormModal';

export const ConnectionsPanel: React.FC<ConnectionsPanelProps> = (props) => {
  const ctrl = useConnectionsPanelController(props);
  const { mode, activeWorkspace, connections, loading, error, scopeFilter, setScopeFilter, testingId, testResultMap, togglingId, deleteTarget, setDeleteTarget, deleting, workspaceNameMap, loadConnections, filteredConnections, openCreateModal, openEditModal, handleTest, handleToggleEnabled, handleDelete } = ctrl;
  return (
    <div className={mode === 'console' ? 'mt-6 space-y-6' : 'space-y-6'}>
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <MessageSquare className="h-4 w-4 text-[var(--ok)]" />
              <span>
                {mode === 'platform_admin'
                  ? `平台共享通知通道 (${filteredConnections.length})`
                  : `可复用通知通道 (${filteredConnections.length})`}
              </span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              {mode === 'platform_admin'
                ? '平台级通道由管理员统一维护，全站开发者可直接绑定到各自微应用的定时或事件通知规则，无需接触底层 Webhook 密钥。'
                : '一次配置飞书群机器人或通用 Webhook，跨多个微应用复用；支持按个人、工作空间与平台共享三级作用域隔离凭据。'}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void loadConnections()}
              disabled={loading}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
            <button
              type="button"
              onClick={() => openCreateModal('feishu_webhook')}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
            >
              <Plus className="h-4 w-4" />
              新建通知通道
            </button>
          </div>
        </div>

        {mode === 'console' && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
            <div className="max-w-full overflow-x-auto">
              <SpringTabs
                layoutId="connections-scope-filter"
                size="sm"
                value={scopeFilter}
                onChange={setScopeFilter}
                options={[
                  { value: 'all', label: `全部可见 (${connections.length})` },
                  {
                    value: 'user',
                    label: `个人 (${connections.filter((c) => c.scope === 'user').length})`,
                  },
                  {
                    value: 'workspace',
                    label: `工作空间 (${connections.filter((c) => c.scope === 'workspace').length})`,
                  },
                  {
                    value: 'platform',
                    label: `平台共享 (${connections.filter((c) => c.scope === 'platform').length})`,
                  },
                ]}
              />
            </div>

            {activeWorkspace && (
              <span className="t-sm text-[var(--ink-muted)]">
                当前空间：<strong className="font-medium text-[var(--ink-primary)]">{activeWorkspace.name}</strong>
              </span>
            )}
          </div>
        )}

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && connections.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">
            正在加载通知通道...
          </div>
        ) : filteredConnections.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-12 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">
              当前范围下还没有通知通道
            </p>
            <p className="t-sm mx-auto mt-1.5 max-w-md text-[var(--ink-secondary)]">
              添加飞书群自定义机器人或通用 Webhook 后，即可在任意微应用的「通知」页绑定定时提醒（如拼好饭点餐提醒）或数据事件推送。
            </p>
            <button
              type="button"
              onClick={() => openCreateModal('feishu_webhook')}
              className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
            >
              <Plus className="h-4 w-4" />
              添加飞书群机器人通道
            </button>
          </div>
        ) : (
          <div className="mt-5 space-y-3">
            {filteredConnections.map((conn) => {
              const meta = PROVIDER_META[conn.provider_type] || PROVIDER_META.generic_webhook;
              const preview = conn.config_preview || {};
              const maskedUrl =
                typeof preview.url_masked === 'string' ? preview.url_masked : '';
              const hasSignSecret = Boolean(preview.has_sign_secret || preview.has_secret);
              const headerKeys = Array.isArray(preview.header_keys)
                ? (preview.header_keys as string[])
                : [];
              const lastDelivery = testResultMap[conn.id];
              const wsLabel = conn.workspace_id
                ? workspaceNameMap.get(conn.workspace_id) || conn.workspace_id
                : '';

              return (
                <div
                  key={conn.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg ${meta.badgeClass}`}
                        >
                          {conn.provider_type === 'feishu_webhook' ? (
                            <MessageSquare className="h-4 w-4" />
                          ) : (
                            <Webhook className="h-4 w-4" />
                          )}
                        </span>
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {conn.name}
                        </span>
                        <span className={`t-sm rounded-md px-2 py-0.5 font-medium ${meta.badgeClass}`}>
                          {meta.shortLabel}
                        </span>
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          {conn.scope === 'platform' ? (
                            <Globe className="h-3.5 w-3.5" />
                          ) : conn.scope === 'workspace' ? (
                            <Building2 className="h-3.5 w-3.5" />
                          ) : (
                            <User className="h-3.5 w-3.5" />
                          )}
                          <span>
                            {SCOPE_LABELS[conn.scope]}
                            {conn.scope === 'workspace' && wsLabel ? ` · ${wsLabel}` : ''}
                          </span>
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            conn.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {conn.enabled ? '启用中' : '已暂停'}
                        </span>
                        {!conn.can_manage && (
                          <span className="t-sm rounded-md border border-[var(--border-hairline)] px-2 py-0.5 text-[var(--ink-muted)]">
                            只读可绑定
                          </span>
                        )}
                      </div>

                      {conn.description && (
                        <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                          {conn.description}
                        </p>
                      )}

                      <div className="t-sm mt-2.5 flex flex-wrap items-center gap-x-4 gap-y-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-secondary)]">
                        {maskedUrl && (
                          <span className="t-mono min-w-0 break-all text-[var(--ink-primary)]">
                            {maskedUrl}
                          </span>
                        )}
                        {hasSignSecret && (
                          <span className="inline-flex items-center gap-1 rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-medium text-[var(--ok)]">
                            <Lock className="h-3.5 w-3.5" />
                            已启用签名校验
                          </span>
                        )}
                        {headerKeys.length > 0 && (
                          <span className="t-mono text-[var(--ink-muted)]">
                            Headers: {headerKeys.join(', ')}
                          </span>
                        )}
                      </div>

                      <div className="t-sm t-num mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        <span>创建人：{conn.owner_name || conn.owner_id}</span>
                        {conn.last_test_status === 'ok' && (
                          <span className="inline-flex items-center gap-1 text-[var(--ok)]">
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            最近测试通过
                            {conn.last_tested_at ? ` (${formatDateTime(conn.last_tested_at)})` : ''}
                          </span>
                        )}
                        {conn.last_test_status === 'error' && (
                          <span className="inline-flex items-center gap-1 text-[var(--danger)]">
                            <XCircle className="h-3.5 w-3.5" />
                            最近测试失败{conn.last_test_error ? `：${conn.last_test_error}` : ''}
                          </span>
                        )}
                      </div>
                    </div>

                    {conn.can_manage && (
                      <div className="flex flex-wrap items-center gap-1.5">
                        <button
                          type="button"
                          disabled={testingId === conn.id}
                          onClick={() => void handleTest(conn)}
                          className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                        >
                          {testingId === conn.id ? (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" />
                          ) : (
                            <Send className="h-3.5 w-3.5 text-[var(--accent)]" />
                          )}
                          测试发送
                        </button>

                        <button
                          type="button"
                          disabled={togglingId === conn.id}
                          onClick={() => void handleToggleEnabled(conn)}
                          className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                        >
                          {togglingId === conn.id ? '处理中...' : conn.enabled ? '暂停' : '启用'}
                        </button>

                        <button
                          type="button"
                          onClick={() => openEditModal(conn)}
                          className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                        >
                          <Edit3 className="h-3.5 w-3.5" />
                          编辑
                        </button>

                        <button
                          type="button"
                          onClick={() => setDeleteTarget(conn)}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          删除
                        </button>
                      </div>
                    )}
                  </div>

                  {lastDelivery && (
                    <div
                      className={`t-sm mt-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 ${
                        lastDelivery.status === 'success'
                          ? 'border-[var(--ok)]/25 bg-[var(--mint-soft)] text-[var(--ink-primary)]'
                          : 'border-[var(--danger)]/25 bg-[var(--danger)]/5 text-[var(--danger)]'
                      }`}
                    >
                      <span>
                        {lastDelivery.status === 'success'
                          ? `测试投递成功 · HTTP ${lastDelivery.status_code || 200} · 耗时 ${lastDelivery.duration_ms}ms`
                          : `测试投递失败 · ${lastDelivery.error || `HTTP ${lastDelivery.status_code}`}`}
                      </span>
                      <span className="t-mono text-[var(--ink-muted)]">
                        {lastDelivery.delivery_id}
                      </span>
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </section>

      <ConnectionFormModal ctrl={ctrl} />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除通知通道"
        description={
          deleteTarget
            ? `确定要删除通知通道「${deleteTarget.name}」吗？若仍有微应用通知规则绑定此通道，请先解除绑定后再删除。`
            : ''
        }
        confirmLabel="确认删除"
        danger
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
};
