import React from 'react';
import { ChevronDown, ChevronRight, Copy, Eye, EyeOff, Loader2, X } from 'lucide-react';
import { ModalDialog } from '../ModalDialog';
import type { OIDCProviderType } from '../../types';
import type { AdminOIDCPanelController } from './useAdminOIDCPanelController';

export const OIDCProviderModal: React.FC<{ ctrl: AdminOIDCPanelController }> = ({ ctrl }) => {
  const { modalOpen, setModalOpen, editing, form, setForm, showSecret, setShowSecret, showAdvanced, setShowAdvanced, saving, formError, computeCallbackURL, handleCopy, handleSave } = ctrl;
  return (
    <>
      {/* Create / Edit Modal */}
      <ModalDialog
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        lightDismiss={false}
        preventClose={saving}
        ariaLabelledBy="oidc-provider-modal-title"
        className="w-full max-w-2xl"
      >
        <form
          onSubmit={handleSave}
          className="min-h-0 flex-1 overflow-y-auto p-5 sm:p-6"
        >
          <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
            <div>
              <h3 id="oidc-provider-modal-title" className="t-heading">
                {editing ? `编辑登录源：${editing.name}` : '新增统一登录源'}
              </h3>
              <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                凭据加密保存，编辑时留空密钥将保持不变
              </p>
            </div>
            <button
              type="button"
              disabled={saving}
              onClick={() => setModalOpen(false)}
              aria-label="关闭"
              className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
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

              <div className="space-y-2.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3.5">
                <div className="flex items-center justify-between gap-3">
                  <span className="t-sm font-medium text-[var(--ink-primary)]">启用该登录方式</span>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={form.enabled}
                    aria-label="启用该登录方式"
                    onClick={() => setForm((prev) => ({ ...prev, enabled: !prev.enabled }))}
                    className="tb-switch"
                  >
                    <span className="tb-switch-thumb" />
                  </button>
                </div>
                <div className="flex items-center justify-between gap-3 border-t border-[var(--border-hairline)] pt-2.5">
                  <span className="t-sm text-[var(--ink-primary)]">首次登录自动建号并创建个人空间</span>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={form.auto_register}
                    aria-label="首次登录自动建号并创建个人空间"
                    onClick={() =>
                      setForm((prev) => ({ ...prev, auto_register: !prev.auto_register }))
                    }
                    className="tb-switch"
                  >
                    <span className="tb-switch-thumb" />
                  </button>
                </div>
                <div className="flex items-center justify-between gap-3 border-t border-[var(--border-hairline)] pt-2.5">
                  <span className="t-sm text-[var(--ink-primary)]">已验证邮箱自动关联存量账号</span>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={form.auto_link_email}
                    aria-label="已验证邮箱自动关联存量账号"
                    onClick={() =>
                      setForm((prev) => ({ ...prev, auto_link_email: !prev.auto_link_email }))
                    }
                    className="tb-switch"
                  >
                    <span className="tb-switch-thumb" />
                  </button>
                </div>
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
      </ModalDialog>
    </>
  );
};
