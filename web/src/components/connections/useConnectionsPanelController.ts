import React, { useCallback, useEffect, useMemo, useState } from 'react';

import { api } from '../../api';
import type { ConnectionDTO, ConnectionProviderType, ConnectionScope, NotifyDeliveryDTO, WorkspaceDTO } from '../../types';
import { useToast } from '../Toast';

export interface ConnectionsPanelProps {
  mode: 'console' | 'platform_admin';
  activeWorkspace?: WorkspaceDTO | null;
  workspaces?: WorkspaceDTO[];
  isAdmin?: boolean;
}

export type ScopeFilter = 'all' | ConnectionScope;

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
  custom_headers: HeaderRow[];
}

export const PROVIDER_META: Record<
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

export function useConnectionsPanelController({ mode, activeWorkspace = null, workspaces = [], isAdmin = false }: ConnectionsPanelProps) {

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
    generic_payload_mode: 'rendered',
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
      generic_payload_mode: 'rendered',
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
      generic_payload_mode:
        conn.config_preview?.payload_mode === 'raw_event' ? 'raw_event' : 'rendered',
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
        config.hmac_secret = form.generic_secret.trim();
        config.secret = form.generic_secret.trim();
      }
      config.payload_mode = form.generic_payload_mode;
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
