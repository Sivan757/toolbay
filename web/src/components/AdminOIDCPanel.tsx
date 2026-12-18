import React from 'react';
import { CheckCircle2, Copy, Edit3, KeyRound, Loader2, MessageSquare, Play, Plus, RefreshCw, ShieldCheck, Trash2, XCircle } from 'lucide-react';
import { ConfirmDialog } from './ConfirmDialog';
import { useAdminOIDCPanelController } from './admin/useAdminOIDCPanelController';
import { OIDCProviderModal } from './admin/OIDCProviderModal';

export const AdminOIDCPanel: React.FC = () => {
  const ctrl = useAdminOIDCPanelController();
  const { providers, loading, error, testingId, testResults, togglingId, deleteTarget, setDeleteTarget, deleting, loadProviders, computeCallbackURL, handleCopy, openCreateModal, openEditModal, handleToggleEnabled, handleTest, handleDelete } = ctrl;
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

      <OIDCProviderModal ctrl={ctrl} />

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
