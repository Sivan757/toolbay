import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Building2,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Edit3,
  Eye,
  EyeOff,
  Globe,
  HelpCircle,
  Loader2,
  Lock,
  MessageSquare,
  Plus,
  RefreshCw,
  Send,
  Trash2,
  User,
  Webhook,
  X,
  XCircle,
} from 'lucide-react';
import { api } from '../api';
import type {
  ConnectionDTO,
  ConnectionProviderType,
  ConnectionScope,
  NotifyDeliveryDTO,
  WorkspaceDTO,
} from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { SpringTabs } from './motion';
import { useToast } from './Toast';

interface ConnectionsPanelProps {
  mode: 'console' | 'platform_admin';
  activeWorkspace?: WorkspaceDTO | null;
  workspaces?: WorkspaceDTO[];
  isAdmin?: boolean;
}

type ScopeFilter = 'all' | ConnectionScope;

interface HeaderRow {
  key: string;
  value: string;
}

interface ConnectionFormState {
  name: string;
  description: string;
  scope: ConnectionScope;
  workspace_id: string;
  provider_type: ConnectionProviderType;
  enabled: boolean;
  // Feishu webhook
  webhook_url: string;
  sign_secret: string;
  // Generic webhook
  generic_url: string;
  generic_secret: string;
  custom_headers: HeaderRow[];
}

const PROVIDER_META: Record<
  ConnectionProviderType,
  { label: string; shortLabel: string; badgeClass: string }
> = {
  feishu_webhook: {
    label: '飞书群机器人 Webhook',
    shortLabel: '飞书群机器人',
    badgeClass: 'bg-[var(--mint-soft)] text-[var(--ok)]',
  },
  generic_webhook: {
    label: '通用 JSON Webhook',
    shortLabel: '通用 Webhook',
    badgeClass: 'bg-[var(--accent-soft)] text-[var(--accent)]',
  },
  feishu_app_bot: {
    label: '飞书自建应用机器人',
    shortLabel: '飞书应用机器人',
    badgeClass: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]',
  },
};

const SCOPE_LABELS: Record<ConnectionScope, string> = {
  user: '个人通道',
  workspace: '工作空间通道',
  platform: '平台共享通道',
};

function formatDateTime(raw?: string): string {
  if (!raw) return '';
  const d = new Date(raw.replace(' ', 'T'));
  if (Number.isNaN(d.getTime())) return raw.slice(0, 16);
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export const ConnectionsPanel: React.FC<ConnectionsPanelProps> = ({
  mode,
  activeWorkspace = null,
  workspaces = [],
  isAdmin = false,
}) => {
  const { notify } = useToast();
  const [connections, setConnections] = useState<ConnectionDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [scopeFilter, setScopeFilter] = useState<ScopeFilter>(
    mode === 'platform_admin' ? 'platform' : 'all'
  );

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<ConnectionDTO | null>(null);
  const [form, setForm] = useState<ConnectionFormState>({
    name: '',
    description: '',
    scope: mode === 'platform_admin' ? 'platform' : 'user',
    workspace_id: activeWorkspace?.id || '',
    provider_type: 'feishu_webhook',
    enabled: true,
    webhook_url: '',
    sign_secret: '',
    generic_url: '',
    generic_secret: '',
    custom_headers: [],
  });
  const [showSecret, setShowSecret] = useState(false);
  const [feishuHelpOpen, setFeishuHelpOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const [testingId, setTestingId] = useState('');
  const [testResultMap, setTestResultMap] = useState<Record<string, NotifyDeliveryDTO>>({});
  const [togglingId, setTogglingId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<ConnectionDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  const manageableWorkspaces = useMemo(
    () =>
      workspaces.filter(
        (w) => isAdmin || w.my_role === 'owner' || w.my_role === 'admin'
      ),
    [workspaces, isAdmin]
  );

  const workspaceNameMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const ws of workspaces) {
      map.set(ws.id, ws.name);
    }
    if (activeWorkspace) {
      map.set(activeWorkspace.id, activeWorkspace.name);
    }
    return map;
  }, [workspaces, activeWorkspace]);

  const loadConnections = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res =
        mode === 'platform_admin'
          ? await api.listConnections({ scope: 'platform' })
          : await api.listConnections(
              activeWorkspace?.id ? { workspace_id: activeWorkspace.id } : undefined
            );
      setConnections(res.items || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通知通道失败');
    } finally {
      setLoading(false);
    }
  }, [mode, activeWorkspace?.id]);

  useEffect(() => {
    void loadConnections();
  }, [loadConnections]);

  const filteredConnections = useMemo(() => {
    if (mode === 'platform_admin') {
      return connections.filter((c) => c.scope === 'platform');
    }
    if (scopeFilter === 'all') return connections;
    return connections.filter((c) => c.scope === scopeFilter);
  }, [connections, mode, scopeFilter]);

  const openCreateModal = (initialProvider: ConnectionProviderType = 'feishu_webhook') => {
    const defaultWsId =
      activeWorkspace &&
      (isAdmin || activeWorkspace.my_role === 'owner' || activeWorkspace.my_role === 'admin')
        ? activeWorkspace.id
        : manageableWorkspaces[0]?.id || '';

    const defaultScope: ConnectionScope =
      mode === 'platform_admin'
        ? 'platform'
        : scopeFilter === 'workspace' && defaultWsId
          ? 'workspace'
          : scopeFilter === 'platform' && isAdmin
            ? 'platform'
            : defaultWsId && activeWorkspace?.kind === 'team'
              ? 'workspace'
              : 'user';

    setEditing(null);
    setFormError('');
    setShowSecret(false);
    setFeishuHelpOpen(initialProvider === 'feishu_webhook');
    setForm({
      name: '',
      description: '',
      scope: defaultScope,
      workspace_id: defaultWsId,
      provider_type: initialProvider,
      enabled: true,
      webhook_url: '',
      sign_secret: '',
      generic_url: '',
      generic_secret: '',
      custom_headers: [],
    });
    setModalOpen(true);
  };

  const openEditModal = (conn: ConnectionDTO) => {
    setEditing(conn);
    setFormError('');
    setShowSecret(false);
    setFeishuHelpOpen(false);
    setForm({
      name: conn.name,
      description: conn.description || '',
      scope: conn.scope,
      workspace_id: conn.workspace_id || activeWorkspace?.id || '',
      provider_type: conn.provider_type,
      enabled: conn.enabled,
      webhook_url: '',
      sign_secret: '',
      generic_url: '',
      generic_secret: '',
      custom_headers: [],
    });
    setModalOpen(true);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');

    const trimmedName = form.name.trim();
    if (!trimmedName) {
      setFormError('请填写通道名称');
      return;
    }

    if (form.provider_type === 'feishu_app_bot') {
      setFormError('飞书自建应用机器人正在规划中，当前请使用「飞书群机器人 Webhook」');
      return;
    }

    const config: Record<string, unknown> = {};
    if (form.provider_type === 'feishu_webhook') {
      const url = form.webhook_url.trim();
      if (!editing && !url) {
        setFormError('请填写飞书群机器人 Webhook URL');
        return;
      }
      if (url) {
        if (!/^https:\/\/(open\.feishu\.cn|open\.larksuite\.com)\//i.test(url)) {
          setFormError('飞书群机器人 Webhook 需以 https://open.feishu.cn/ 或 https://open.larksuite.com/ 开头');
          return;
        }
        config.webhook_url = url;
      }
      if (form.sign_secret.trim()) {
        config.sign_secret = form.sign_secret.trim();
      }
    } else if (form.provider_type === 'generic_webhook') {
      const url = form.generic_url.trim();
      if (!editing && !url) {
        setFormError('请填写目标 Webhook URL');
        return;
      }
      if (url) {
        if (!/^https?:\/\//i.test(url)) {
          setFormError('Webhook URL 需以 http:// 或 https:// 开头');
          return;
        }
        config.url = url;
      }
      if (form.generic_secret.trim()) {
        config.secret = form.generic_secret.trim();
      }
      const headers: Record<string, string> = {};
      for (const row of form.custom_headers) {
        const k = row.key.trim();
        const v = row.value.trim();
        if (k && v) headers[k] = v;
      }
      if (Object.keys(headers).length > 0) {
        config.custom_headers = headers;
      }
    }

    if (!editing && form.scope === 'workspace' && !form.workspace_id) {
      setFormError('请选择所属工作空间');
      return;
    }

    setSaving(true);
    try {
      if (editing) {
        const res = await api.updateConnection(editing.id, {
          name: trimmedName,
          description: form.description.trim(),
          enabled: form.enabled,
          ...(Object.keys(config).length > 0 ? { config } : {}),
        });
        setConnections((prev) =>
          prev.map((c) => (c.id === editing.id ? res.connection : c))
        );
        notify(`已更新通知通道「${res.connection.name}」`, 'success');
      } else {
        const res = await api.createConnection({
          name: trimmedName,
          description: form.description.trim(),
          scope: mode === 'platform_admin' ? 'platform' : form.scope,
          ...(form.scope === 'workspace' && mode !== 'platform_admin'
            ? { workspace_id: form.workspace_id }
            : {}),
          provider_type: form.provider_type,
          config,
          enabled: form.enabled,
        });
        setConnections((prev) => [res.connection, ...prev]);
        notify(`已创建通知通道「${res.connection.name}」，建议点击测试发送验证连通性`, 'success');
      }
      setModalOpen(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存通知通道失败');
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async (conn: ConnectionDTO) => {
    setTestingId(conn.id);
    try {
      const res = await api.testConnection(conn.id);
      const delivery = res.delivery;
      setTestResultMap((prev) => ({ ...prev, [conn.id]: delivery }));
      setConnections((prev) =>
        prev.map((c) =>
          c.id === conn.id
            ? {
                ...c,
                last_test_status: delivery.status === 'success' ? 'ok' : 'error',
                last_test_error: delivery.error || '',
                last_tested_at: delivery.created || new Date().toISOString(),
              }
            : c
        )
      );
      if (delivery.status === 'success') {
        notify(`测试消息已发送至「${conn.name}」（${delivery.duration_ms}ms）`, 'success');
      } else {
        notify(delivery.error || `测试发送失败（HTTP ${delivery.status_code}）`, 'error');
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '测试发送失败', 'error');
    } finally {
      setTestingId('');
    }
  };

  const handleToggleEnabled = async (conn: ConnectionDTO) => {
    setTogglingId(conn.id);
    try {
      const res = await api.updateConnection(conn.id, { enabled: !conn.enabled });
      setConnections((prev) =>
        prev.map((c) => (c.id === conn.id ? res.connection : c))
      );
      notify(
        res.connection.enabled ? `已启用通道「${conn.name}」` : `已暂停通道「${conn.name}」`,
        'success'
      );
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新状态失败', 'error');
    } finally {
      setTogglingId('');
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteConnection(deleteTarget.id);
      setConnections((prev) => prev.filter((c) => c.id !== deleteTarget.id));
      notify(`已删除通知通道「${deleteTarget.name}」`, 'success');
      setDeleteTarget(null);
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除失败，请检查是否仍有应用规则绑定此通道', 'error');
    } finally {
      setDeleting(false);
    }
  };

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

      {/* Create / Edit Connection Modal */}
      {modalOpen && (
        <div
          onClick={() => setModalOpen(false)}
          className="tb-animate-fade-in fixed inset-0 z-[90] flex items-center justify-center bg-black/35 p-4 backdrop-blur-[2px]"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={handleSubmit}
            className="tb-animate-dialog-in max-h-[92vh] w-full max-w-xl overflow-y-auto rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 shadow-2xl sm:p-6"
          >
            <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
              <div>
                <h3 className="t-heading">
                  {editing ? `编辑通知通道：${editing.name}` : '新建通知通道'}
                </h3>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  敏感 Webhook 地址与签名密钥经 AES-256-GCM 加密存储，列表仅展示脱敏摘要
                </p>
              </div>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                aria-label="关闭"
                className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 space-y-4">
              {!editing && (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      通道类型
                    </label>
                    <select
                      value={form.provider_type}
                      onChange={(e) => {
                        const next = e.target.value as ConnectionProviderType;
                        setForm((prev) => ({ ...prev, provider_type: next }));
                        if (next === 'feishu_webhook') setFeishuHelpOpen(true);
                      }}
                      className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                    >
                      <option value="feishu_webhook">飞书群自定义机器人 (Webhook)</option>
                      <option value="generic_webhook">通用 Webhook (JSON + HMAC)</option>
                      <option value="feishu_app_bot" disabled>
                        飞书自建应用机器人（即将支持）
                      </option>
                    </select>
                  </div>

                  {mode === 'console' ? (
                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        共享作用域
                      </label>
                      <select
                        value={form.scope}
                        onChange={(e) =>
                          setForm((prev) => ({
                            ...prev,
                            scope: e.target.value as ConnectionScope,
                          }))
                        }
                        className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                      >
                        <option value="user">个人通道（仅本人可用）</option>
                        {manageableWorkspaces.length > 0 && (
                          <option value="workspace">工作空间通道（空间内开发者共用）</option>
                        )}
                        {isAdmin && <option value="platform">平台共享通道（全站可用）</option>}
                      </select>
                    </div>
                  ) : (
                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        作用域
                      </label>
                      <input
                        disabled
                        value="平台共享通道 (platform)"
                        className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-3 py-2 text-[var(--ink-secondary)]"
                      />
                    </div>
                  )}
                </div>
              )}

              {!editing && mode === 'console' && form.scope === 'workspace' && (
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    所属工作空间
                  </label>
                  <select
                    required
                    value={form.workspace_id}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, workspace_id: e.target.value }))
                    }
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  >
                    {manageableWorkspaces.map((ws) => (
                      <option key={ws.id} value={ws.id}>
                        {ws.name} ({ws.slug})
                      </option>
                    ))}
                  </select>
                </div>
              )}

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    通道名称
                  </label>
                  <input
                    required
                    value={form.name}
                    onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                    placeholder="例如：拼好饭飞书群机器人"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    用途备注（可选）
                  </label>
                  <input
                    value={form.description}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, description: e.target.value }))
                    }
                    placeholder="例如：午饭点餐群定时提醒"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
              </div>

              {form.provider_type === 'feishu_webhook' && (
                <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      飞书机器人 Webhook 地址
                    </label>
                    <input
                      required={!editing}
                      value={form.webhook_url}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, webhook_url: e.target.value }))
                      }
                      placeholder={
                        editing
                          ? '留空保留原 Webhook 地址，填写新地址将覆盖'
                          : 'https://open.feishu.cn/open-apis/bot/v2/hook/...'
                      }
                      spellCheck={false}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      签名校验密钥（可选，推荐开启）
                    </label>
                    <div className="relative">
                      <input
                        type={showSecret ? 'text' : 'password'}
                        value={form.sign_secret}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, sign_secret: e.target.value }))
                        }
                        placeholder={
                          editing
                            ? '留空保持原签名密钥不变'
                            : '在飞书群机器人安全设置中开启「签名校验」后复制'
                        }
                        autoComplete="new-password"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setShowSecret((v) => !v)}
                        aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                      >
                        {showSecret ? (
                          <EyeOff className="h-4 w-4" />
                        ) : (
                          <Eye className="h-4 w-4" />
                        )}
                      </button>
                    </div>
                  </div>

                  {/* Feishu Helper */}
                  <div className="border-t border-[var(--border-hairline)] pt-2.5">
                    <button
                      type="button"
                      onClick={() => setFeishuHelpOpen((v) => !v)}
                      className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--accent)]"
                    >
                      <HelpCircle className="h-4 w-4" />
                      <span>如何获取飞书群机器人 Webhook？</span>
                      {feishuHelpOpen ? (
                        <ChevronDown className="h-3.5 w-3.5" />
                      ) : (
                        <ChevronRight className="h-3.5 w-3.5" />
                      )}
                    </button>
                    {feishuHelpOpen && (
                      <ol className="t-sm mt-2 list-decimal space-y-1 pl-5 text-[var(--ink-secondary)]">
                        <li>打开目标飞书群 → 右上角「设置」→「群机器人」→「添加机器人」→ 选择「自定义机器人」。</li>
                        <li>复制生成的 <span className="t-mono">https://open.feishu.cn/open-apis/bot/v2/hook/...</span> 地址粘贴到上方。</li>
                        <li>（推荐）在机器人安全设置中勾选「签名校验」并复制密钥填入，ToolBay 将自动完成飞书 v2 HMAC-SHA256 签名并支持交互卡片、直达按钮与 @所有人。</li>
                      </ol>
                    )}
                  </div>
                </div>
              )}

              {form.provider_type === 'generic_webhook' && (
                <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      目标 Webhook URL
                    </label>
                    <input
                      required={!editing}
                      value={form.generic_url}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, generic_url: e.target.value }))
                      }
                      placeholder={
                        editing
                          ? '留空保留原目标地址'
                          : 'https://hooks.example.com/toolbay-notify'
                      }
                      spellCheck={false}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                    <p className="t-sm mt-1 text-[var(--ink-muted)]">
                      受默认 SSRF 防护保护（默认禁止内网/环回地址及 3xx 重定向）
                    </p>
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      HMAC 签名密钥（可选）
                    </label>
                    <div className="relative">
                      <input
                        type={showSecret ? 'text' : 'password'}
                        value={form.generic_secret}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, generic_secret: e.target.value }))
                        }
                        placeholder={
                          editing
                            ? '留空保持原签名密钥不变'
                            : '填写后将附带 X-ToolBay-Signature: sha256=... 请求头'
                        }
                        autoComplete="new-password"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setShowSecret((v) => !v)}
                        aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                      >
                        {showSecret ? (
                          <EyeOff className="h-4 w-4" />
                        ) : (
                          <Eye className="h-4 w-4" />
                        )}
                      </button>
                    </div>
                  </div>

                  <div>
                    <div className="mb-1.5 flex items-center justify-between">
                      <label className="t-sm font-medium text-[var(--ink-primary)]">
                        自定义请求头（可选）
                      </label>
                      <button
                        type="button"
                        onClick={() =>
                          setForm((prev) => ({
                            ...prev,
                            custom_headers: [...prev.custom_headers, { key: '', value: '' }],
                          }))
                        }
                        className="t-sm inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
                      >
                        <Plus className="h-3.5 w-3.5" />
                        添加请求头
                      </button>
                    </div>
                    {form.custom_headers.length > 0 && (
                      <div className="space-y-2">
                        {form.custom_headers.map((row, idx) => (
                          <div key={idx} className="grid grid-cols-[1fr_1fr_auto] gap-2">
                            <input
                              value={row.key}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  custom_headers: prev.custom_headers.map((r, i) =>
                                    i === idx ? { ...r, key: e.target.value } : r
                                  ),
                                }))
                              }
                              placeholder="Header 名"
                              className="t-sm t-mono rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                            <input
                              value={row.value}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  custom_headers: prev.custom_headers.map((r, i) =>
                                    i === idx ? { ...r, value: e.target.value } : r
                                  ),
                                }))
                              }
                              placeholder="Header 值"
                              className="t-sm t-mono rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                            <button
                              type="button"
                              onClick={() =>
                                setForm((prev) => ({
                                  ...prev,
                                  custom_headers: prev.custom_headers.filter((_, i) => i !== idx),
                                }))
                              }
                              aria-label="移除请求头"
                              className="rounded-lg px-2 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--danger)]"
                            >
                              <X className="h-4 w-4" />
                            </button>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              )}

              <label className="t-sm inline-flex cursor-pointer items-center gap-2 text-[var(--ink-primary)]">
                <input
                  type="checkbox"
                  checked={form.enabled}
                  onChange={(e) => setForm((prev) => ({ ...prev, enabled: e.target.checked }))}
                />
                <span>创建/保存后立即启用此通知通道</span>
              </label>

              {formError && (
                <div className="t-sm rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
                  {formError}
                </div>
              )}
            </div>

            <div className="mt-6 flex items-center justify-end gap-2.5 border-t border-[var(--border-hairline)] pt-4">
              <button
                type="button"
                disabled={saving}
                onClick={() => setModalOpen(false)}
                className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={saving}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
              >
                {saving && <Loader2 className="h-4 w-4 animate-spin" />}
                <span>{saving ? '保存中...' : editing ? '保存修改' : '创建通道'}</span>
              </button>
            </div>
          </form>
        </div>
      )}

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
