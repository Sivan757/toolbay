import React, { useCallback, useEffect, useMemo, useState } from 'react';

import { api } from '../../api';
import type {
  ConnectionDTO,
  ConnectionProviderType,
  ConnectionScope,
  NotifyDeliveryDTO,
  WorkspaceDTO,
} from '../../types';
import { useToast } from '../Toast';

export interface ConnectionsPanelProps {
  mode: 'console' | 'platform_admin';
  activeWorkspace?: WorkspaceDTO | null;
  workspaces?: WorkspaceDTO[];
  isAdmin?: boolean;
}

export type ScopeFilter = 'all' | ConnectionScope;
export type CategoryFilter = 'all' | 'notify' | 'runtime';

export interface HeaderRow {
  key: string;
  value: string;
}

export interface ConnectionFormState {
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
  generic_payload_mode: 'rendered' | 'raw_event';
  // LLM provider
  llm_base_url: string;
  llm_api_key: string;
  llm_default_model: string;
  llm_protocol: 'openai_compatible' | 'anthropic';
  // Upstream MCP
  mcp_endpoint_url: string;
  mcp_auth_type: 'none' | 'bearer' | 'header';
  mcp_bearer_token: string;
  mcp_auth_header_name: string;
  mcp_auth_header_value: string;
  // External HTTP
  http_base_url: string;
  http_auth_type: 'none' | 'bearer' | 'header' | 'basic';
  http_bearer_token: string;
  http_auth_header_name: string;
  http_auth_header_value: string;
  http_username: string;
  http_password: string;
  // Shared
  custom_headers: HeaderRow[];
  clear_secret: boolean;
}

export const RUNTIME_CONNECTOR_TYPES = new Set<ConnectionProviderType>([
  'llm_provider',
  'upstream_mcp',
  'external_http',
]);

export function isRuntimeConnectorType(providerType: ConnectionProviderType): boolean {
  return RUNTIME_CONNECTOR_TYPES.has(providerType);
}

export const PROVIDER_META: Record<
  ConnectionProviderType,
  { label: string; shortLabel: string; badgeClass: string; category: 'notify' | 'runtime' }
> = {
  feishu_webhook: {
    label: '飞书群机器人 Webhook',
    shortLabel: '飞书群机器人',
    badgeClass: 'bg-[var(--mint-soft)] text-[var(--ok)]',
    category: 'notify',
  },
  generic_webhook: {
    label: '通用 JSON Webhook',
    shortLabel: '通用 Webhook',
    badgeClass: 'bg-[var(--accent-soft)] text-[var(--accent)]',
    category: 'notify',
  },
  feishu_app_bot: {
    label: '飞书自建应用机器人',
    shortLabel: '飞书应用机器人',
    badgeClass: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]',
    category: 'notify',
  },
  llm_provider: {
    label: '大模型网关 (LLM Provider)',
    shortLabel: 'LLM 网关',
    badgeClass: 'bg-[var(--violet-soft)] text-[var(--violet)]',
    category: 'runtime',
  },
  upstream_mcp: {
    label: '远程 MCP 上游 (Streamable HTTP)',
    shortLabel: '远程 MCP',
    badgeClass: 'bg-[var(--coral-soft)] text-[var(--coral)]',
    category: 'runtime',
  },
  external_http: {
    label: '外部 HTTP 服务 (External API)',
    shortLabel: '外部 HTTP',
    badgeClass: 'bg-[var(--amber-soft)] text-[var(--warn)]',
    category: 'runtime',
  },
};

export const SCOPE_LABELS: Record<ConnectionScope, string> = {
  user: '个人通道',
  workspace: '工作空间通道',
  platform: '平台共享通道',
};

export function formatDateTime(raw?: string): string {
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

function createEmptyForm(
  scope: ConnectionScope,
  workspaceId: string,
  providerType: ConnectionProviderType
): ConnectionFormState {
  return {
    name: '',
    description: '',
    scope,
    workspace_id: workspaceId,
    provider_type: providerType,
    enabled: true,
    webhook_url: '',
    sign_secret: '',
    generic_url: '',
    generic_secret: '',
    generic_payload_mode: 'rendered',
    llm_base_url: '',
    llm_api_key: '',
    llm_default_model: '',
    llm_protocol: 'openai_compatible',
    mcp_endpoint_url: '',
    mcp_auth_type: 'bearer',
    mcp_bearer_token: '',
    mcp_auth_header_name: 'X-API-Key',
    mcp_auth_header_value: '',
    http_base_url: '',
    http_auth_type: 'bearer',
    http_bearer_token: '',
    http_auth_header_name: 'X-API-Key',
    http_auth_header_value: '',
    http_username: '',
    http_password: '',
    custom_headers: [],
    clear_secret: false,
  };
}

export function useConnectionsPanelController({
  mode,
  activeWorkspace = null,
  workspaces = [],
  isAdmin = false,
}: ConnectionsPanelProps) {
  const { notify } = useToast();
  const [connections, setConnections] = useState<ConnectionDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [scopeFilter, setScopeFilter] = useState<ScopeFilter>(
    mode === 'platform_admin' ? 'platform' : 'all'
  );
  const [categoryFilter, setCategoryFilter] = useState<CategoryFilter>('all');

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<ConnectionDTO | null>(null);
  const [form, setForm] = useState<ConnectionFormState>(() =>
    createEmptyForm(
      mode === 'platform_admin' ? 'platform' : 'user',
      activeWorkspace?.id || '',
      'feishu_webhook'
    )
  );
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
      workspaces.filter((w) => isAdmin || w.my_role === 'owner' || w.my_role === 'admin'),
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
      setError(err instanceof Error ? err.message : '加载连接通道失败');
    } finally {
      setLoading(false);
    }
  }, [mode, activeWorkspace?.id]);

  useEffect(() => {
    void loadConnections();
  }, [loadConnections]);

  const filteredConnections = useMemo(() => {
    let list =
      mode === 'platform_admin'
        ? connections.filter((c) => c.scope === 'platform')
        : scopeFilter === 'all'
          ? connections
          : connections.filter((c) => c.scope === scopeFilter);

    if (categoryFilter === 'notify') {
      list = list.filter((c) => !isRuntimeConnectorType(c.provider_type));
    } else if (categoryFilter === 'runtime') {
      list = list.filter((c) => isRuntimeConnectorType(c.provider_type));
    }
    return list;
  }, [connections, mode, scopeFilter, categoryFilter]);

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
    setForm(createEmptyForm(defaultScope, defaultWsId, initialProvider));
    setModalOpen(true);
  };

  const openEditModal = (conn: ConnectionDTO) => {
    const preview = conn.config_preview || {};
    const base = createEmptyForm(
      conn.scope,
      conn.workspace_id || activeWorkspace?.id || '',
      conn.provider_type
    );
    setEditing(conn);
    setFormError('');
    setShowSecret(false);
    setFeishuHelpOpen(false);
    setForm({
      ...base,
      name: conn.name,
      description: conn.description || '',
      enabled: conn.enabled,
      generic_payload_mode:
        preview.payload_mode === 'raw_event' ? 'raw_event' : 'rendered',
      llm_default_model:
        typeof preview.default_model === 'string' ? preview.default_model : '',
      llm_protocol: preview.protocol === 'anthropic' ? 'anthropic' : 'openai_compatible',
      mcp_auth_type:
        preview.auth_type === 'none' || preview.auth_type === 'header'
          ? preview.auth_type
          : 'bearer',
      mcp_auth_header_name: '',
      http_auth_type:
        preview.auth_type === 'none' ||
        preview.auth_type === 'header' ||
        preview.auth_type === 'basic'
          ? preview.auth_type
          : 'bearer',
      http_auth_header_name: '',
    });
    setModalOpen(true);
  };

  const buildHeadersMap = (): Record<string, string> => {
    const headers: Record<string, string> = {};
    for (const row of form.custom_headers) {
      const k = row.key.trim();
      const v = row.value.trim();
      if (k && v) headers[k] = v;
    }
    return headers;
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
    const headersMap = buildHeadersMap();

    if (form.provider_type === 'feishu_webhook') {
      const url = form.webhook_url.trim();
      if (!editing && !url) {
        setFormError('请填写飞书群机器人 Webhook URL');
        return;
      }
      if (url) {
        if (!/^https:\/\/(open\.feishu\.cn|open\.larksuite\.com)\//i.test(url)) {
          setFormError(
            '飞书群机器人 Webhook 需以 https://open.feishu.cn/ 或 https://open.larksuite.com/ 开头'
          );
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
        config.hmac_secret = form.generic_secret.trim();
        config.secret = form.generic_secret.trim();
      }
      config.payload_mode = form.generic_payload_mode;
      if (Object.keys(headersMap).length > 0) {
        config.custom_headers = headersMap;
      }
    } else if (form.provider_type === 'llm_provider') {
      const baseUrl = form.llm_base_url.trim();
      if (!editing && !baseUrl) {
        setFormError('请填写大模型网关 Base URL（例如 https://api.openai.com/v1）');
        return;
      }
      if (baseUrl) {
        if (!/^https?:\/\//i.test(baseUrl)) {
          setFormError('Base URL 需以 http:// 或 https:// 开头');
          return;
        }
        config.base_url = baseUrl;
      }
      if (!editing && !form.llm_api_key.trim()) {
        setFormError('请填写 API Key');
        return;
      }
      if (form.llm_api_key.trim()) {
        config.api_key = form.llm_api_key.trim();
      }
      if (form.llm_default_model.trim()) {
        config.default_model = form.llm_default_model.trim();
      }
      config.protocol = form.llm_protocol;
      if (Object.keys(headersMap).length > 0) {
        config.headers = headersMap;
      }
      if (editing && form.clear_secret) {
        config.clear_secret = true;
      }
    } else if (form.provider_type === 'upstream_mcp') {
      const endpointUrl = form.mcp_endpoint_url.trim();
      if (!editing && !endpointUrl) {
        setFormError('请填写远程 Streamable HTTP MCP Endpoint URL');
        return;
      }
      if (endpointUrl) {
        if (!/^https?:\/\//i.test(endpointUrl)) {
          setFormError('Endpoint URL 需以 http:// 或 https:// 开头');
          return;
        }
        config.endpoint_url = endpointUrl;
      }
      config.auth_type = form.mcp_auth_type;
      if (form.mcp_auth_type === 'bearer' && form.mcp_bearer_token.trim()) {
        config.bearer_token = form.mcp_bearer_token.trim();
      } else if (form.mcp_auth_type === 'header') {
        if (form.mcp_auth_header_name.trim()) {
          config.auth_header_name = form.mcp_auth_header_name.trim();
        }
        if (form.mcp_auth_header_value.trim()) {
          config.auth_header_value = form.mcp_auth_header_value.trim();
        }
      }
      if (Object.keys(headersMap).length > 0) {
        config.headers = headersMap;
      }
      if (editing && form.clear_secret) {
        config.clear_secret = true;
      }
    } else if (form.provider_type === 'external_http') {
      const baseUrl = form.http_base_url.trim();
      if (!editing && !baseUrl) {
        setFormError('请填写外部 HTTP 服务 Base URL');
        return;
      }
      if (baseUrl) {
        if (!/^https?:\/\//i.test(baseUrl)) {
          setFormError('Base URL 需以 http:// 或 https:// 开头');
          return;
        }
        config.base_url = baseUrl;
      }
      config.auth_type = form.http_auth_type;
      if (form.http_auth_type === 'bearer' && form.http_bearer_token.trim()) {
        config.bearer_token = form.http_bearer_token.trim();
      } else if (form.http_auth_type === 'header') {
        if (form.http_auth_header_name.trim()) {
          config.auth_header_name = form.http_auth_header_name.trim();
        }
        if (form.http_auth_header_value.trim()) {
          config.auth_header_value = form.http_auth_header_value.trim();
        }
      } else if (form.http_auth_type === 'basic') {
        if (form.http_username.trim()) config.username = form.http_username.trim();
        if (form.http_password.trim()) config.password = form.http_password.trim();
      }
      if (Object.keys(headersMap).length > 0) {
        config.headers = headersMap;
      }
      if (editing && form.clear_secret) {
        config.clear_secret = true;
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
        notify(`已更新连接「${res.connection.name}」`, 'success');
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
        notify(`已创建连接「${res.connection.name}」，建议点击测试验证连通性`, 'success');
      }
      setModalOpen(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存连接失败');
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async (conn: ConnectionDTO) => {
    setTestingId(conn.id);
    try {
      const res = await api.testConnection(conn.id);
      const delivery = res.delivery;
      if (delivery) {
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
          notify(`连通性测试成功：「${conn.name}」（${delivery.duration_ms}ms）`, 'success');
        } else {
          notify(delivery.error || `测试失败（HTTP ${delivery.status_code}）`, 'error');
        }
      } else {
        notify(`测试请求已完成：「${conn.name}」`, 'success');
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '测试连接失败', 'error');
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
        res.connection.enabled ? `已启用连接「${conn.name}」` : `已暂停连接「${conn.name}」`,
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
      notify(`已删除连接「${deleteTarget.name}」`, 'success');
      setDeleteTarget(null);
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除失败，请检查是否仍有规则绑定此连接', 'error');
    } finally {
      setDeleting(false);
    }
  };

  return {
    mode,
    activeWorkspace,
    workspaces,
    isAdmin,
    notify,
    connections,
    setConnections,
    loading,
    setLoading,
    error,
    setError,
    scopeFilter,
    setScopeFilter,
    categoryFilter,
    setCategoryFilter,
    modalOpen,
    setModalOpen,
    editing,
    setEditing,
    form,
    setForm,
    showSecret,
    setShowSecret,
    feishuHelpOpen,
    setFeishuHelpOpen,
    saving,
    setSaving,
    formError,
    setFormError,
    testingId,
    setTestingId,
    testResultMap,
    setTestResultMap,
    togglingId,
    setTogglingId,
    deleteTarget,
    setDeleteTarget,
    deleting,
    setDeleting,
    manageableWorkspaces,
    workspaceNameMap,
    loadConnections,
    filteredConnections,
    openCreateModal,
    openEditModal,
    handleSubmit,
    handleTest,
    handleToggleEnabled,
    handleDelete,
  };
}

export type ConnectionsPanelController = ReturnType<typeof useConnectionsPanelController>;
