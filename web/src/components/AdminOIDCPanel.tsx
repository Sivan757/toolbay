import React, { useCallback, useEffect, useState } from 'react';
import {
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Copy,
  Edit3,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  MessageSquare,
  Play,
  Plus,
  RefreshCw,
  ShieldCheck,
  Trash2,
  X,
  XCircle,
} from 'lucide-react';
import { api } from '../api';
import type {
  AdminOIDCProviderDTO,
  AdminOIDCProviderInput,
  AdminOIDCTestResult,
  OIDCProviderType,
} from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { useToast } from './Toast';

interface ProviderFormState {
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

const EMPTY_FORM: ProviderFormState = {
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

function parseStringList(raw: string): string[] {
  return raw
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function toFormState(item: AdminOIDCProviderDTO): ProviderFormState {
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

export const AdminOIDCPanel: React.FC = () => {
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

  return (
    <div className="space-y-6">
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-[var(--accent)]" />
              <span>OAuth2 / OIDC 统一登录源 ({providers.length})</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              配置 Logto、通用 OIDC 或飞书 OAuth2 平台登录。外部登录仅负责身份认证与姓名/头像资料同步，飞书群机器人消息请在「通知通道」中独立配置。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void loadProviders()}
              disabled={loading}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
            <button
              type="button"
              onClick={() => openCreateModal('feishu')}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
            >
              <MessageSquare className="h-3.5 w-3.5 text-[var(--ok)]" />
              添加飞书登录
            </button>
            <button
              type="button"
              onClick={() => openCreateModal('oidc')}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
            >
              <Plus className="h-4 w-4" />
              添加 OIDC 登录源
            </button>
          </div>
        </div>

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && providers.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">
            正在加载登录源配置...
          </div>
        ) : providers.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-10 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">
              尚未配置 OAuth2 / OIDC 登录源
            </p>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              添加 Logto / 通用 OIDC（自动支持 Discovery 与 ES384/RS256 JWKS）或飞书 OAuth2，用户即可一键登录 Studio 与微应用沙盒。
            </p>
          </div>
        ) : (
          <div className="mt-5 space-y-3.5">
            {providers.map((item) => {
              const callbackUrl = computeCallbackURL(item.slug, item.callback_url);
              const testRes = testResults[item.id];
              const isFeishu = item.provider_type === 'feishu';

              return (
                <div
                  key={item.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg ${
                            isFeishu
                              ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                              : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                          }`}
                        >
                          {isFeishu ? (
                            <MessageSquare className="h-4 w-4" />
                          ) : (
                            <ShieldCheck className="h-4 w-4" />
                          )}
                        </span>
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {item.name}
                        </span>
                        <span className="t-sm t-mono rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          {item.slug}
                        </span>
                        <span className="t-sm rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          {isFeishu ? '飞书 OAuth2' : '通用 OIDC'}
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            item.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {item.enabled ? '已启用' : '已停用'}
                        </span>
                        <span className="t-sm rounded-md border border-[var(--border-hairline)] px-2 py-0.5 text-[var(--ink-muted)]">
                          {item.source === 'env' ? '环境变量引导' : '控制台配置'}
                        </span>
                      </div>

                      <div className="t-sm mt-3 grid grid-cols-1 gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 sm:grid-cols-2">
                        <div className="min-w-0">
                          <span className="text-[var(--ink-muted)]">Client ID：</span>
                          <span className="t-mono break-all text-[var(--ink-primary)]">
                            {item.client_id}
                          </span>
                        </div>
                        <div className="min-w-0">
                          <span className="text-[var(--ink-muted)]">Client Secret：</span>
                          <span className="t-mono text-[var(--ink-primary)]">
                            {item.has_client_secret
                              ? item.client_secret_preview || '••••已加密存储'
                              : '未配置'}
                          </span>
                        </div>
                        {item.issuer_url && (
                          <div className="min-w-0 sm:col-span-2">
                            <span className="text-[var(--ink-muted)]">Issuer URL：</span>
                            <span className="t-mono break-all text-[var(--ink-primary)]">
                              {item.issuer_url}
                            </span>
                          </div>
                        )}
                        <div className="flex flex-wrap items-center justify-between gap-2 sm:col-span-2">
                          <div className="min-w-0 flex-1">
                            <span className="text-[var(--ink-muted)]">固定回调地址：</span>
                            <span className="t-mono break-all text-[var(--ink-primary)]">
                              {callbackUrl}
                            </span>
                          </div>
                          <button
                            type="button"
                            onClick={() => void handleCopy(callbackUrl, '回调地址')}
                            className="t-sm inline-flex shrink-0 items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                          >
                            <Copy className="h-3.5 w-3.5" />
                            复制
                          </button>
                        </div>
                      </div>

                      <div className="t-sm mt-2.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        <span>自动建号：{item.auto_register ? '开启' : '关闭'}</span>
                        <span>已验证邮箱自动关联：{item.auto_link_email ? '开启' : '关闭'}</span>
                        {item.admin_emails && item.admin_emails.length > 0 && (
                          <span>管理员邮箱：{item.admin_emails.length} 个</span>
                        )}
                        {item.admin_roles && item.admin_roles.length > 0 && (
                          <span>管理员角色 Claim：{item.admin_roles.join(', ')}</span>
                        )}
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        disabled={testingId === item.id}
                        onClick={() => void handleTest(item)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                      >
                        {testingId === item.id ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <Play className="h-3.5 w-3.5 text-[var(--accent)]" />
                        )}
                        测试连通
                      </button>

                      <button
                        type="button"
                        disabled={togglingId === item.id}
                        onClick={() => void handleToggleEnabled(item)}
                        className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                      >
                        {togglingId === item.id ? '处理中...' : item.enabled ? '停用' : '启用'}
                      </button>

                      <button
                        type="button"
                        onClick={() => openEditModal(item)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                      >
                        <Edit3 className="h-3.5 w-3.5" />
                        编辑
                      </button>

                      <button
                        type="button"
                        onClick={() => setDeleteTarget(item)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        删除
                      </button>
                    </div>
                  </div>

                  {testRes && (
                    <div
                      className={`t-sm mt-3 rounded-xl border px-3.5 py-2.5 ${
                        testRes.ok
                          ? 'border-[var(--ok)]/25 bg-[var(--mint-soft)] text-[var(--ink-primary)]'
                          : 'border-[var(--danger)]/25 bg-[var(--danger)]/5 text-[var(--danger)]'
                      }`}
                    >
                      <div className="flex items-center gap-2 font-medium">
                        {testRes.ok ? (
                          <CheckCircle2 className="h-4 w-4 shrink-0 text-[var(--ok)]" />
                        ) : (
                          <XCircle className="h-4 w-4 shrink-0 text-[var(--danger)]" />
                        )}
                        <span>
                          {testRes.ok
                            ? `连通性正常${testRes.issuer ? `（Issuer: ${testRes.issuer}）` : ''}`
                            : testRes.error || '连通性测试未通过'}
                        </span>
                      </div>
                      {testRes.ok && testRes.endpoints && Object.keys(testRes.endpoints).length > 0 && (
                        <div className="t-mono mt-2 grid grid-cols-1 gap-1 text-[var(--ink-secondary)]">
                          {Object.entries(testRes.endpoints).map(([k, v]) => (
                            <div key={k} className="break-all">
                              <span className="font-medium text-[var(--ink-primary)]">{k}:</span> {v}
                            </div>
                          ))}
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

      {/* Create / Edit Modal */}
      {modalOpen && (
        <div
          onClick={() => setModalOpen(false)}
          className="tb-animate-fade-in fixed inset-0 z-[90] flex items-center justify-center bg-black/35 p-4 backdrop-blur-[2px]"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={handleSave}
            className="tb-animate-dialog-in max-h-[92vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 shadow-2xl sm:p-6"
          >
            <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
              <div>
                <h3 className="t-heading">
                  {editing ? `编辑登录源：${editing.name}` : '新增 OAuth2 / OIDC 登录源'}
                </h3>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  凭据使用 AES-256-GCM 加密存储，编辑时留空 Client Secret 将保留原密文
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

            {!editing && (
              <div className="mt-4 flex flex-wrap items-center gap-2">
                <span className="t-sm text-[var(--ink-muted)]">快速预设：</span>
                <button
                  type="button"
                  onClick={() =>
                    setForm((prev) => ({
                      ...prev,
                      provider_type: 'oidc',
                      slug: 'logto',
                      name: '公司统一登录 (Logto)',
                      scopes: 'openid profile email',
                      icon: 'logto',
                    }))
                  }
                  className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-primary)] hover:border-[var(--accent)]"
                >
                  Logto / 通用 OIDC
                </button>
                <button
                  type="button"
                  onClick={() =>
                    setForm((prev) => ({
                      ...prev,
                      provider_type: 'feishu',
                      slug: 'feishu',
                      name: '飞书登录',
                      issuer_url: '',
                      scopes: '',
                      icon: 'feishu',
                    }))
                  }
                  className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-primary)] hover:border-[var(--ok)]"
                >
                  飞书 OAuth2
                </button>
              </div>
            )}

            <div className="mt-4 space-y-4">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    类型
                  </label>
                  <select
                    value={form.provider_type}
                    onChange={(e) =>
                      setForm((prev) => ({
                        ...prev,
                        provider_type: e.target.value as OIDCProviderType,
                      }))
                    }
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  >
                    <option value="oidc">通用 OIDC (Logto / Keycloak / Okta)</option>
                    <option value="feishu">飞书 OAuth2</option>
                  </select>
                </div>

                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    标识 Slug
                  </label>
                  <input
                    required
                    disabled={Boolean(editing)}
                    value={form.slug}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, slug: e.target.value.toLowerCase() }))
                    }
                    placeholder="logto"
                    pattern="^[a-z0-9][a-z0-9-]{1,47}$"
                    spellCheck={false}
                    className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none disabled:bg-[var(--bg-subtle)]"
                  />
                </div>

                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    按钮名称
                  </label>
                  <input
                    required
                    value={form.name}
                    onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                    placeholder="例如：公司统一登录"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5">
                <div className="t-sm flex flex-wrap items-center justify-between gap-2">
                  <span className="font-medium text-[var(--ink-secondary)]">
                    请在 IdP 后台填入此精确 Redirect URI：
                  </span>
                  <button
                    type="button"
                    onClick={() =>
                      void handleCopy(computeCallbackURL(form.slug, editing?.callback_url), '回调地址')
                    }
                    className="t-sm inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
                  >
                    <Copy className="h-3.5 w-3.5" />
                    复制地址
                  </button>
                </div>
                <p className="t-sm t-mono mt-1 break-all text-[var(--ink-primary)]">
                  {computeCallbackURL(form.slug, editing?.callback_url)}
                </p>
              </div>

              {form.provider_type === 'oidc' && (
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    Issuer URL
                  </label>
                  <input
                    value={form.issuer_url}
                    onChange={(e) => setForm((prev) => ({ ...prev, issuer_url: e.target.value }))}
                    placeholder="https://sso.example.com/oidc"
                    spellCheck={false}
                    className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                  <p className="t-sm mt-1 text-[var(--ink-muted)]">
                    自动请求 <span className="t-mono">.well-known/openid-configuration</span> 获取授权、Token、UserInfo 与 JWKS 端点
                  </p>
                </div>
              )}

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    {form.provider_type === 'feishu' ? '飞书 App ID' : 'Client ID'}
                  </label>
                  <input
                    required
                    value={form.client_id}
                    onChange={(e) => setForm((prev) => ({ ...prev, client_id: e.target.value }))}
                    spellCheck={false}
                    className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>

                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    {form.provider_type === 'feishu' ? '飞书 App Secret' : 'Client Secret'}
                  </label>
                  <div className="relative">
                    <input
                      type={showSecret ? 'text' : 'password'}
                      required={!editing}
                      value={form.client_secret}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, client_secret: e.target.value }))
                      }
                      placeholder={
                        editing?.has_client_secret
                          ? `已配置 (${editing.client_secret_preview || '••••'})，留空保持不变`
                          : '请输入密钥'
                      }
                      autoComplete="new-password"
                      className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                    />
                    <button
                      type="button"
                      onClick={() => setShowSecret((v) => !v)}
                      aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
                      className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                    >
                      {showSecret ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                    </button>
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    Scopes
                  </label>
                  <input
                    value={form.scopes}
                    onChange={(e) => setForm((prev) => ({ ...prev, scopes: e.target.value }))}
                    placeholder="openid profile email"
                    spellCheck={false}
                    className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    按钮排序权重
                  </label>
                  <input
                    type="number"
                    value={form.display_order}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, display_order: e.target.value }))
                    }
                    className="t-sm t-num w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    自动授予平台管理员的邮箱（逗号分隔）
                  </label>
                  <input
                    value={form.admin_emails}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, admin_emails: e.target.value }))
                    }
                    placeholder="admin@company.com, ops@company.com"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    自动授予平台管理员的 Roles Claim（逗号分隔）
                  </label>
                  <input
                    value={form.admin_roles}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, admin_roles: e.target.value }))
                    }
                    placeholder="platform-admin, toolbay-admin"
                    className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-x-6 gap-y-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <label className="t-sm inline-flex cursor-pointer items-center gap-2 text-[var(--ink-primary)]">
                  <input
                    type="checkbox"
                    checked={form.enabled}
                    onChange={(e) => setForm((prev) => ({ ...prev, enabled: e.target.checked }))}
                  />
                  <span>启用该登录方式</span>
                </label>
                <label className="t-sm inline-flex cursor-pointer items-center gap-2 text-[var(--ink-primary)]">
                  <input
                    type="checkbox"
                    checked={form.auto_register}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, auto_register: e.target.checked }))
                    }
                  />
                  <span>首次登录自动建号并创建个人空间</span>
                </label>
                <label className="t-sm inline-flex cursor-pointer items-center gap-2 text-[var(--ink-primary)]">
                  <input
                    type="checkbox"
                    checked={form.auto_link_email}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, auto_link_email: e.target.checked }))
                    }
                  />
                  <span>已验证邮箱自动关联存量账号</span>
                </label>
              </div>

              {/* Optional manual endpoint overrides */}
              <div className="border-t border-[var(--border-hairline)] pt-3">
                <button
                  type="button"
                  onClick={() => setShowAdvanced((v) => !v)}
                  className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                >
                  {showAdvanced ? (
                    <ChevronDown className="h-4 w-4" />
                  ) : (
                    <ChevronRight className="h-4 w-4" />
                  )}
                  高级端点覆盖（可选，留空自动从 Discovery 读取）
                </button>

                {showAdvanced && (
                  <div className="mt-3 grid grid-cols-1 gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5 sm:grid-cols-2">
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                        Authorization URL
                      </label>
                      <input
                        value={form.auth_url}
                        onChange={(e) => setForm((prev) => ({ ...prev, auth_url: e.target.value }))}
                        placeholder="留空自动发现"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                    </div>
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                        Token URL
                      </label>
                      <input
                        value={form.token_url}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, token_url: e.target.value }))
                        }
                        placeholder="留空自动发现"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                    </div>
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                        UserInfo URL
                      </label>
                      <input
                        value={form.userinfo_url}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, userinfo_url: e.target.value }))
                        }
                        placeholder="留空自动发现（如 /oidc/me）"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                    </div>
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                        JWKS URL
                      </label>
                      <input
                        value={form.jwks_url}
                        onChange={(e) => setForm((prev) => ({ ...prev, jwks_url: e.target.value }))}
                        placeholder="留空自动发现"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                    </div>
                  </div>
                )}
              </div>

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
                <span>{saving ? '保存中...' : editing ? '保存修改' : '创建登录源'}</span>
              </button>
            </div>
          </form>
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除 OIDC 登录源"
        description={
          deleteTarget
            ? `确定要删除登录源「${deleteTarget.name}」(${deleteTarget.slug}) 吗？已有用户的资料与微应用不会丢失，但将无法再通过该入口登录。`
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
