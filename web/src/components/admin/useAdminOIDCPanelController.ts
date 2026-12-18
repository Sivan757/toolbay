import React, { useCallback, useEffect, useState } from 'react';
import { api } from '../../api';
import type { AdminOIDCProviderDTO, AdminOIDCProviderInput, AdminOIDCTestResult, OIDCProviderType } from '../../types';
import { useToast } from '../Toast';

export interface ProviderFormState {
  slug: string;
  name: string;
  provider_type: OIDCProviderType;
  enabled: boolean;
  issuer_url: string;
  client_id: string;
  client_secret: string;
  scopes: string;
  auth_url: string;
  token_url: string;
  userinfo_url: string;
  jwks_url: string;
  auto_register: boolean;
  auto_link_email: boolean;
  admin_emails: string;
  admin_roles: string;
  icon: string;
  display_order: string;
}

export const EMPTY_FORM: ProviderFormState = {
  slug: 'logto',
  name: '统一单点登录 (Logto)',
  provider_type: 'oidc',
  enabled: true,
  issuer_url: '',
  client_id: '',
  client_secret: '',
  scopes: 'openid profile email',
  auth_url: '',
  token_url: '',
  userinfo_url: '',
  jwks_url: '',
  auto_register: true,
  auto_link_email: true,
  admin_emails: '',
  admin_roles: '',
  icon: 'logto',
  display_order: '10',
};

export function parseStringList(raw: string): string[] {
  return raw
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export function toFormState(item: AdminOIDCProviderDTO): ProviderFormState {
  return {
    slug: item.slug,
    name: item.name,
    provider_type: item.provider_type,
    enabled: item.enabled,
    issuer_url: item.issuer_url || '',
    client_id: item.client_id || '',
    client_secret: '',
    scopes: item.scopes || (item.provider_type === 'oidc' ? 'openid profile email' : ''),
    auth_url: item.auth_url || '',
    token_url: item.token_url || '',
    userinfo_url: item.userinfo_url || '',
    jwks_url: item.jwks_url || '',
    auto_register: item.auto_register,
    auto_link_email: item.auto_link_email,
    admin_emails: (item.admin_emails || []).join(', '),
    admin_roles: (item.admin_roles || []).join(', '),
    icon: item.icon || '',
    display_order: String(item.display_order ?? 0),
  };
}

export function useAdminOIDCPanelController() {

  const { notify } = useToast();
  const [providers, setProviders] = useState<AdminOIDCProviderDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AdminOIDCProviderDTO | null>(null);
  const [form, setForm] = useState<ProviderFormState>(EMPTY_FORM);
  const [showSecret, setShowSecret] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const [testingId, setTestingId] = useState('');
  const [testResults, setTestResults] = useState<Record<string, AdminOIDCTestResult>>({});
  const [togglingId, setTogglingId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<AdminOIDCProviderDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  const loadProviders = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listAdminOIDCProviders();
      setProviders(res.items || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载 OIDC 登录源失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadProviders();
  }, [loadProviders]);

  const computeCallbackURL = (slug: string, explicit?: string) => {
    if (explicit) return explicit;
    const clean = (slug || 'oidc').trim().toLowerCase() || 'oidc';
    return `${window.location.origin}/api/toolbay/auth/oidc/${encodeURIComponent(clean)}/callback`;
  };

  const handleCopy = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      notify(`已复制${label}`, 'success');
    } catch {
      notify('复制失败，请检查剪贴板权限', 'error');
    }
  };

  const openCreateModal = (preset: 'oidc' | 'feishu' = 'oidc') => {
    setEditing(null);
    setFormError('');
    setShowSecret(false);
    setShowAdvanced(false);
    if (preset === 'feishu') {
      setForm({
        ...EMPTY_FORM,
        slug: 'feishu',
        name: '飞书登录',
        provider_type: 'feishu',
        issuer_url: '',
        scopes: '',
        icon: 'feishu',
        display_order: '20',
      });
    } else {
      setForm({ ...EMPTY_FORM });
    }
    setModalOpen(true);
  };

  const openEditModal = (item: AdminOIDCProviderDTO) => {
    setEditing(item);
    setForm(toFormState(item));
    setFormError('');
    setShowSecret(false);
    setShowAdvanced(
      Boolean(item.auth_url || item.token_url || item.userinfo_url || item.jwks_url)
    );
    setModalOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');

    const slug = form.slug.trim().toLowerCase();
    const name = form.name.trim();
    const clientId = form.client_id.trim();
    const issuerUrl = form.issuer_url.trim();

    if (!editing && !/^[a-z0-9][a-z0-9-]{1,47}$/.test(slug)) {
      setFormError('标识 Slug 需为 2-48 位小写字母、数字或连字符');
      return;
    }
    if (!name) {
      setFormError('请填写展示名称');
      return;
    }
    if (!clientId) {
      setFormError('请填写 Client ID / App ID');
      return;
    }
    if (form.provider_type === 'oidc' && !issuerUrl && !form.auth_url.trim()) {
      setFormError('通用 OIDC 需填写 Issuer URL（或展开高级端点手工配置）');
      return;
    }
    if (!editing && !form.client_secret.trim()) {
      setFormError('新建登录源时请填写 Client Secret / App Secret');
      return;
    }

    const payload: AdminOIDCProviderInput = {
      name,
      provider_type: form.provider_type,
      enabled: form.enabled,
      issuer_url: issuerUrl,
      client_id: clientId,
      scopes: form.scopes.trim(),
      auth_url: form.auth_url.trim(),
      token_url: form.token_url.trim(),
      userinfo_url: form.userinfo_url.trim(),
      jwks_url: form.jwks_url.trim(),
      auto_register: form.auto_register,
      auto_link_email: form.auto_link_email,
      admin_emails: parseStringList(form.admin_emails),
      admin_roles: parseStringList(form.admin_roles),
      icon: form.icon.trim(),
      display_order: Math.trunc(Number(form.display_order) || 0),
    };
    if (!editing) {
      payload.slug = slug;
    }
    if (form.client_secret.trim()) {
      payload.client_secret = form.client_secret.trim();
    }

    setSaving(true);
    try {
      if (editing) {
        const res = await api.updateAdminOIDCProvider(editing.id, payload);
        setProviders((prev) => prev.map((p) => (p.id === editing.id ? res.item : p)));
        notify(`已更新登录源「${res.item.name}」`, 'success');
      } else {
        const res = await api.createAdminOIDCProvider(payload);
        setProviders((prev) => [...prev, res.item]);
        notify(`已添加登录源「${res.item.name}」`, 'success');
      }
      setModalOpen(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存 OIDC 登录源失败');
    } finally {
      setSaving(false);
    }
  };

  const handleToggleEnabled = async (item: AdminOIDCProviderDTO) => {
    setTogglingId(item.id);
    try {
      const res = await api.updateAdminOIDCProvider(item.id, { enabled: !item.enabled });
      setProviders((prev) => prev.map((p) => (p.id === item.id ? res.item : p)));
      notify(
        res.item.enabled ? `已启用「${res.item.name}」` : `已停用「${res.item.name}」`,
        'success'
      );
    } catch (err) {
      notify(err instanceof Error ? err.message : '切换状态失败', 'error');
    } finally {
      setTogglingId('');
    }
  };

  const handleTest = async (item: AdminOIDCProviderDTO) => {
    setTestingId(item.id);
    try {
      const result = await api.testAdminOIDCProvider(item.id);
      setTestResults((prev) => ({ ...prev, [item.id]: result }));
      if (result.ok) {
        notify(`「${item.name}」Discovery 与端点连通性校验通过`, 'success');
      } else {
        notify(result.error || `「${item.name}」连通性校验失败`, 'error');
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : '连通性测试失败';
      setTestResults((prev) => ({ ...prev, [item.id]: { ok: false, error: message } }));
      notify(message, 'error');
    } finally {
      setTestingId('');
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteAdminOIDCProvider(deleteTarget.id);
      setProviders((prev) => prev.filter((p) => p.id !== deleteTarget.id));
      notify(`已删除登录源「${deleteTarget.name}」`, 'success');
      setDeleteTarget(null);
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除登录源失败', 'error');
    } finally {
      setDeleting(false);
    }
  };

  return {
    notify,
    providers,
    setProviders,
    loading,
    setLoading,
    error,
    setError,
    modalOpen,
    setModalOpen,
    editing,
    setEditing,
    form,
    setForm,
    showSecret,
    setShowSecret,
    showAdvanced,
    setShowAdvanced,
    saving,
    setSaving,
    formError,
    setFormError,
    testingId,
    setTestingId,
    testResults,
    setTestResults,
    togglingId,
    setTogglingId,
    deleteTarget,
    setDeleteTarget,
    deleting,
    setDeleting,
    loadProviders,
    computeCallbackURL,
    handleCopy,
    openCreateModal,
    openEditModal,
    handleSave,
    handleToggleEnabled,
    handleTest,
    handleDelete,
  };
}

export type AdminOIDCPanelController = ReturnType<typeof useAdminOIDCPanelController>;
