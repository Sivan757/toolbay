import React, { useState } from 'react';
import {
  Building2,
  Check,
  CheckCircle2,
  Copy,
  Cpu,
  Edit3,
  Globe,
  Link2,
  Loader2,
  Lock,
  MessageSquare,
  Plug,
  Plus,
  RefreshCw,
  Send,
  Trash2,
  User,
  Webhook,
  XCircle,
} from 'lucide-react';
import { ConfirmDialog } from './ConfirmDialog';
import { SpringTabs } from './motion';
import {
  PROVIDER_META,
  SCOPE_LABELS,
  formatDateTime,
  isRuntimeConnectorType,
  useConnectionsPanelController,
  type ConnectionsPanelProps,
} from './connections/useConnectionsPanelController';
import { ConnectionFormModal } from './connections/ConnectionFormModal';
import type { ConnectionProviderType } from '../types';

function renderProviderIcon(providerType: ConnectionProviderType) {
  switch (providerType) {
    case 'feishu_webhook':
      return <MessageSquare className="h-4 w-4" />;
    case 'llm_provider':
      return <Cpu className="h-4 w-4" />;
    case 'upstream_mcp':
      return <Plug className="h-4 w-4" />;
    case 'external_http':
      return <Globe className="h-4 w-4" />;
    default:
      return <Webhook className="h-4 w-4" />;
  }
}

export const ConnectionsPanel: React.FC<ConnectionsPanelProps> = (props) => {
  const ctrl = useConnectionsPanelController(props);
  const {
    mode,
    notify,
    connections,
    loading,
    error,
    scopeFilter,
    setScopeFilter,
    categoryFilter,
    setCategoryFilter,
    testingId,
    testResultMap,
    togglingId,
    deleteTarget,
    setDeleteTarget,
    deleting,
    workspaceNameMap,
    loadConnections,
    filteredConnections,
    openCreateModal,
    openEditModal,
    handleTest,
    handleToggleEnabled,
    handleDelete,
  } = ctrl;

  const [copiedConnId, setCopiedConnId] = useState('');

  const copySnippet = async (id: string, name: string) => {
    const snippet = `ctx.conn(${JSON.stringify(name)})`;
    try {
      await navigator.clipboard.writeText(snippet);
      setCopiedConnId(id);
      notify(`已复制 ${snippet}`, 'success');
      window.setTimeout(() => setCopiedConnId((cur) => (cur === id ? '' : cur)), 1600);
    } catch {
      notify('复制失败', 'error');
    }
  };

  const notifyCount = connections.filter((c) => !isRuntimeConnectorType(c.provider_type)).length;
  const runtimeCount = connections.filter((c) => isRuntimeConnectorType(c.provider_type)).length;

  return (
    <div className={mode === 'console' ? 'mt-6 space-y-6' : 'space-y-6'}>
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Link2 className="h-4 w-4 text-[var(--ok)]" />
              <span>
                {mode === 'platform_admin'
                  ? `平台连接与通知通道 (${filteredConnections.length})`
                  : `外部连接与通知通道 (${filteredConnections.length})`}
              </span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              {mode === 'platform_admin'
                ? '全站可复用的大模型网关、远程 MCP、外部 API 与通知通道，开发者通过 ctx.conn() 按权限调用且永不接触底层密钥。'
                : '集中管理大模型网关 (llm_provider)、远程 MCP (upstream_mcp)、外部 HTTP API 与飞书/Webhook 通知通道。'}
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
              onClick={() =>
                openCreateModal(categoryFilter === 'runtime' ? 'llm_provider' : 'feishu_webhook')
              }
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
            >
              <Plus className="h-4 w-4" />
              新建连接
            </button>
          </div>
        </div>

        <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
          {mode === 'console' && (
            <div className="no-scrollbar max-w-full overflow-x-auto">
              <SpringTabs
                layoutId="connections-scope-filter"
                size="sm"
                value={scopeFilter}
                onChange={setScopeFilter}
                options={[
                  { value: 'all', label: `全部范围 (${connections.length})` },
                  {
                    value: 'user',
                    label: `个人 (${connections.filter((c) => c.scope === 'user').length})`,
                  },
                  {
                    value: 'workspace',
                    label: `空间 (${connections.filter((c) => c.scope === 'workspace').length})`,
                  },
                  {
                    value: 'platform',
                    label: `平台 (${connections.filter((c) => c.scope === 'platform').length})`,
                  },
                ]}
              />
            </div>
          )}

          <div className="no-scrollbar max-w-full overflow-x-auto">
            <SpringTabs
              layoutId="connections-category-filter"
              size="sm"
              value={categoryFilter}
              onChange={setCategoryFilter}
              options={[
                { value: 'all', label: `全部类型 (${connections.length})` },
                { value: 'runtime', label: `AI 与外部服务 (${runtimeCount})` },
                { value: 'notify', label: `通知推送 (${notifyCount})` },
              ]}
            />
          </div>
        </div>

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && connections.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">正在加载连接通道...</div>
        ) : filteredConnections.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-10 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">
              当前筛选下还没有配置连接
            </p>
            <p className="t-sm mx-auto mt-1.5 max-w-lg text-[var(--ink-secondary)]">
              支持添加大模型网关、远程 Streamable HTTP MCP、外部 HTTP API（供函数通过{' '}
              <code className="t-mono">ctx.conn()</code> 零泄密调用），以及飞书群机器人与通用 Webhook。
            </p>
            <div className="mt-5 flex flex-wrap items-center justify-center gap-2">
              <button
                type="button"
                onClick={() => openCreateModal('llm_provider')}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] hover:border-[var(--border-strong)]"
              >
                <Cpu className="h-4 w-4 text-[var(--violet)]" />
                大模型网关
              </button>
              <button
                type="button"
                onClick={() => openCreateModal('upstream_mcp')}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] hover:border-[var(--border-strong)]"
              >
                <Plug className="h-4 w-4 text-[var(--coral)]" />
                远程 MCP 上游
              </button>
              <button
                type="button"
                onClick={() => openCreateModal('external_http')}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] hover:border-[var(--border-strong)]"
              >
                <Globe className="h-4 w-4 text-[var(--warn)]" />
                外部 HTTP API
              </button>
              <button
                type="button"
                onClick={() => openCreateModal('feishu_webhook')}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90"
              >
                <Plus className="h-4 w-4" />
                飞书群机器人
              </button>
            </div>
          </div>
        ) : (
          <div className="mt-5 space-y-3">
            {filteredConnections.map((conn) => {
              const meta = PROVIDER_META[conn.provider_type] || PROVIDER_META.generic_webhook;
              const isRuntime = isRuntimeConnectorType(conn.provider_type);
              const preview = conn.config_preview || {};
              const maskedUrl =
                (typeof preview.endpoint_url_masked === 'string' && preview.endpoint_url_masked) ||
                (typeof preview.base_url_masked === 'string' && preview.base_url_masked) ||
                (typeof preview.url_masked === 'string' && preview.url_masked) ||
                '';
              const hasSecret = Boolean(
                preview.has_sign_secret || preview.has_secret || preview.has_api_key
              );
              const protocol = typeof preview.protocol === 'string' ? preview.protocol : '';
              const defaultModel =
                typeof preview.default_model === 'string' ? preview.default_model : '';
              const authType = typeof preview.auth_type === 'string' ? preview.auth_type : '';
              const headerNames = Array.isArray(preview.header_names)
                ? (preview.header_names as string[])
                : Array.isArray(preview.header_keys)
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
                          {renderProviderIcon(conn.provider_type)}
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
                            只读可引用
                          </span>
                        )}
                      </div>

                      {conn.description && (
                        <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                          {conn.description}
                        </p>
                      )}

                      <div className="t-sm mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-secondary)]">
                        {maskedUrl && (
                          <span className="t-mono min-w-0 break-all text-[var(--ink-primary)]">
                            {maskedUrl}
                          </span>
                        )}
                        {protocol && (
                          <span className="t-mono rounded bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]">
                            {protocol}
                          </span>
                        )}
                        {defaultModel && (
                          <span className="t-mono rounded bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--accent)]">
                            model: {defaultModel}
                          </span>
                        )}
                        {authType && (
                          <span className="t-mono rounded bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]">
                            auth: {authType}
                          </span>
                        )}
                        {hasSecret && (
                          <span className="inline-flex items-center gap-1 rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-medium text-[var(--ok)]">
                            <Lock className="h-3.5 w-3.5" />
                            {isRuntime ? '已加密保存凭据' : '已启用签名校验'}
                          </span>
                        )}
                        {headerNames.length > 0 && (
                          <span className="t-mono text-[var(--ink-muted)]">
                            Headers: {headerNames.join(', ')}
                          </span>
                        )}
                        {isRuntime && (
                          <button
                            type="button"
                            onClick={() => void copySnippet(conn.id, conn.name)}
                            className="t-mono ml-auto inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--accent)] hover:border-[var(--accent)]"
                          >
                            {copiedConnId === conn.id ? (
                              <Check className="h-3 w-3 text-[var(--ok)]" />
                            ) : (
                              <Copy className="h-3 w-3" />
                            )}
                            ctx.conn(&apos;{conn.name}&apos;)
                          </button>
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
                          {isRuntime ? '测试连通' : '测试发送'}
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
                          ? `测试成功 · HTTP ${lastDelivery.status_code || 200} · 耗时 ${lastDelivery.duration_ms}ms`
                          : `测试失败 · ${lastDelivery.error || `HTTP ${lastDelivery.status_code}`}`}
                      </span>
                      {lastDelivery.delivery_id && (
                        <span className="t-mono text-[var(--ink-muted)]">
                          {lastDelivery.delivery_id}
                        </span>
                      )}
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
        title="删除连接"
        description={
          deleteTarget
            ? `确定要删除连接「${deleteTarget.name}」吗？若仍有微应用函数、MCP 网关或通知规则引用此连接，请先解除引用。`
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
