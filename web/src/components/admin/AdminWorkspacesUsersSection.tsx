import React, { useMemo, useState } from 'react';
import { Building2, Globe, KeyRound, Loader2, RefreshCw, ShieldCheck, Trash2, User, Users, X } from 'lucide-react';
import { api } from '../../api';
import { ConfirmDialog } from '../ConfirmDialog';
import { ModalDialog } from '../ModalDialog';
import type { WorkspaceDTO } from '../../types';
import type { AdminPanelViewController } from './useAdminPanelViewController';
import { formatDateTime } from './useAdminPanelViewController';

export const AdminWorkspacesUsersSection: React.FC<{ ctrl: AdminPanelViewController }> = ({ ctrl }) => {
  const { sectionTab, settings, notify, allWorkspaces, users, userDrafts, setUserDrafts, savingUserId, allTokens, revokeTokenTarget, setRevokeTokenTarget, revokingToken, handleRevokeAdminToken, loadAll, handleSaveUserQuota, handleUpdateWorkspacePrivateHosts } = ctrl;
  const workspaceMap = useMemo(
    () => new Map(allWorkspaces.map((ws) => [ws.id, ws])),
    [allWorkspaces]
  );
  const platformPool = useMemo(
    () =>
      settings?.platform_private_host_allowlist ??
      settings?.jobs_private_host_allowlist ??
      [],
    [settings]
  );

  const [grantTargetWs, setGrantTargetWs] = useState<WorkspaceDTO | null>(null);
  const [selectedHosts, setSelectedHosts] = useState<string[]>([]);
  const [modalPool, setModalPool] = useState<string[]>([]);
  const [loadingGrants, setLoadingGrants] = useState(false);
  const [savingGrants, setSavingGrants] = useState(false);

  const openGrantModal = async (ws: WorkspaceDTO) => {
    setGrantTargetWs(ws);
    setSelectedHosts([...(ws.private_host_allowlist || [])]);
    setModalPool(platformPool);
    setLoadingGrants(true);
    try {
      const res = await api.getWorkspacePrivateHosts(ws.id);
      setSelectedHosts(res.private_hosts || []);
      if (Array.isArray(res.platform_pool)) {
        setModalPool(res.platform_pool);
      }
    } catch {
      // fallback to locally loaded workspace/settings state
    } finally {
      setLoadingGrants(false);
    }
  };

  const toggleHost = (host: string) => {
    setSelectedHosts((prev) =>
      prev.includes(host) ? prev.filter((h) => h !== host) : [...prev, host]
    );
  };

  const effectiveModalPool = modalPool.length > 0 ? modalPool : platformPool;
  const hasStaleGrants = Boolean(
    (grantTargetWs?.private_host_allowlist?.length ?? 0) > 0 || selectedHosts.length > 0
  );

  const handleSaveGrants = async () => {
    if (!grantTargetWs) return;
    setSavingGrants(true);
    try {
      const validSelection = selectedHosts.filter((h) => effectiveModalPool.includes(h));
      await handleUpdateWorkspacePrivateHosts(grantTargetWs.id, validSelection);
      notify(`已更新工作空间「${grantTargetWs.name}」的内网主机授权`, 'success');
      setGrantTargetWs(null);
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存内网主机授权失败', 'error');
    } finally {
      setSavingGrants(false);
    }
  };
  return (
    <>
      {sectionTab === 'workspaces_users' && (
        <>
          {/* Global Workspaces Directory */}
          <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
            <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
              <div className="min-w-0">
                <h2 className="t-heading flex items-center gap-2">
                  <Building2 className="h-4 w-4 text-[var(--ink-secondary)]" />
                  <span>全平台工作空间总览 ({allWorkspaces.length})</span>
                </h2>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  展示平台内所有个人空间、团队空间与官方系统空间及其成员和应用统计
                </p>
              </div>
              <button
                type="button"
                onClick={() => void loadAll()}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
              >
                <RefreshCw className="h-3.5 w-3.5" /> 刷新
              </button>
            </div>

            {allWorkspaces.length === 0 ? (
              <div className="mt-4 rounded-xl border border-dashed border-[var(--border-strong)] px-4 py-10 text-center">
                <p className="t-body text-[var(--ink-secondary)]">暂无工作空间数据</p>
              </div>
            ) : (
              <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2">
                {allWorkspaces.map((ws) => (
                  <div
                    key={ws.id}
                    className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]/60 p-4"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        {ws.is_system ? (
                          <ShieldCheck className="h-4 w-4 shrink-0 text-[var(--coral)]" />
                        ) : ws.kind === 'personal' ? (
                          <User className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                        ) : (
                          <Building2 className="h-4 w-4 shrink-0 text-[var(--ok)]" />
                        )}
                        <span className="t-body truncate font-semibold text-[var(--ink-primary)]">
                          {ws.name}
                        </span>
                      </div>
                      <span className="t-sm rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                        {ws.is_system ? '官方系统' : ws.kind === 'personal' ? '个人空间' : '团队空间'}
                      </span>
                    </div>
                    <div className="t-sm mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[var(--ink-muted)]">
                      <span className="t-mono text-[var(--ink-secondary)]">{ws.slug}</span>
                      <span className="t-num">{ws.member_count ?? 0} 成员</span>
                      <span className="t-num">{ws.tool_count ?? 0} 应用</span>
                      <span className="t-num">创建于 {formatDateTime(ws.created)}</span>
                    </div>
                    {ws.description && (
                      <p className="t-sm mt-1.5 line-clamp-2 text-[var(--ink-secondary)]">
                        {ws.description}
                      </p>
                    )}
                    <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-hairline)] pt-2.5">
                      <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                        <Globe className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
                        {(ws.private_host_allowlist || []).length > 0 ? (
                          (ws.private_host_allowlist || []).map((host) => (
                            <span
                              key={host}
                              className="t-sm t-mono rounded bg-[var(--bg-surface)] px-1.5 py-0.5 text-[var(--ink-primary)] border border-[var(--border-hairline)]"
                            >
                              {host}
                            </span>
                          ))
                        ) : (
                          <span className="t-sm text-[var(--ink-muted)]">未授权内网主机</span>
                        )}
                      </div>
                      <button
                        type="button"
                        onClick={() => void openGrantModal(ws)}
                        className="t-sm shrink-0 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1 font-medium text-[var(--accent)] hover:border-[var(--accent)]"
                      >
                        配置内网授权
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>

      {/* Section 3: User Quota Management */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Users className="h-4 w-4 text-[var(--ink-secondary)]" />
              <span>用户配额管理 ({users.length})</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              为指定用户调整应用上限、版本保留上限与邀请权限（0 = 跟随全站默认，-1 = 不限）
            </p>
          </div>
        </div>

        {users.length === 0 ? (
          <div className="mt-4 rounded-xl border border-dashed border-[var(--border-strong)] px-4 py-10 text-center">
            <p className="t-body text-[var(--ink-secondary)]">暂无注册用户记录</p>
          </div>
        ) : (
          <div className="mt-4 space-y-3">
            {users.map((u) => {
              const draft = userDrafts[u.user_id] || {
                max_tools: String(u.max_tools),
                max_versions: String(u.max_versions),
                can_invite: u.can_invite,
              };
              const isDirty =
                draft.max_tools !== String(u.max_tools) ||
                draft.max_versions !== String(u.max_versions) ||
                draft.can_invite !== u.can_invite;

              return (
                <div
                  key={u.user_id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {u.name || '未设置昵称'}
                        </span>
                        <span className="t-sm break-all text-[var(--ink-secondary)]">{u.email}</span>
                        {u.invited_by_code && (
                          <span className="t-sm t-mono rounded-md border border-[var(--accent)]/20 bg-[var(--accent-soft)] px-2 py-0.5 text-[var(--accent)]">
                            邀请码: {u.invited_by_code}
                          </span>
                        )}
                      </div>

                      <div className="t-sm t-num mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-secondary)]">
                        <span>
                          当前应用数 / 生效上限：
                          <strong className="font-semibold text-[var(--ink-primary)]">
                            {u.tool_count} /{' '}
                            {u.effective_max_tools < 0 ? '不限' : u.effective_max_tools}
                          </strong>
                        </span>
                        <span>
                          版本上限：
                          <strong className="font-semibold text-[var(--ink-primary)]">
                            {u.effective_max_versions < 0
                              ? '不限'
                              : `${u.effective_max_versions} 版`}
                          </strong>
                        </span>
                        <span className="text-[var(--ink-muted)]">
                          加入于 {formatDateTime(u.created)}
                        </span>
                      </div>
                    </div>
                  </div>

                  <div className="mt-3.5 grid grid-cols-1 gap-3 border-t border-[var(--border-hairline)] pt-3.5 sm:grid-cols-[1fr_1fr_auto_auto] sm:items-end">
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                        应用上限（0 = 默认，-1 = 不限）
                      </label>
                      <input
                        type="number"
                        min={-1}
                        step={1}
                        value={draft.max_tools}
                        onChange={(e) =>
                          setUserDrafts((prev) => ({
                            ...prev,
                            [u.user_id]: { ...draft, max_tools: e.target.value },
                          }))
                        }
                        className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                    </div>

                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                        版本上限（0 = 默认，-1 = 不限）
                      </label>
                      <input
                        type="number"
                        min={-1}
                        step={1}
                        value={draft.max_versions}
                        onChange={(e) =>
                          setUserDrafts((prev) => ({
                            ...prev,
                            [u.user_id]: { ...draft, max_versions: e.target.value },
                          }))
                        }
                        className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                    </div>

                    <div className="t-sm flex items-center justify-between gap-2.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 text-[var(--ink-primary)]">
                      <span>允许邀请</span>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={draft.can_invite}
                        aria-label={`允许 ${u.name || u.email} 邀请新成员`}
                        onClick={() =>
                          setUserDrafts((prev) => ({
                            ...prev,
                            [u.user_id]: { ...draft, can_invite: !draft.can_invite },
                          }))
                        }
                        className="tb-switch"
                      >
                        <span className="tb-switch-thumb" />
                      </button>
                    </div>

                    <button
                      type="button"
                      disabled={!isDirty || savingUserId === u.user_id}
                      onClick={() => void handleSaveUserQuota(u)}
                      className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-40"
                    >
                      {savingUserId === u.user_id ? '保存中...' : '保存配额'}
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Section 4: Platform-Wide API Tokens Audit */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-[var(--accent)]" />
              <span>全平台 API 令牌审计 ({allTokens.length})</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              查看全站所有用户的 CLI 设备授权与 API 令牌；工作台「令牌」页仅展示当前账号自己的凭证。
            </p>
          </div>
          <button
            type="button"
            onClick={() => void loadAll()}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
          >
            <RefreshCw className="h-3.5 w-3.5" /> 刷新
          </button>
        </div>

        {allTokens.length === 0 ? (
          <div className="mt-4 rounded-xl border border-dashed border-[var(--border-strong)] px-4 py-10 text-center">
            <p className="t-body text-[var(--ink-secondary)]">暂无已授权的 API 令牌</p>
          </div>
        ) : (
          <div className="mt-4 divide-y divide-[var(--border-hairline)]">
            {allTokens.map((tok) => {
              const boundWs = tok.workspace_id ? workspaceMap.get(tok.workspace_id) : undefined;
              const ownerLabel = tok.owner_name || tok.owner_id || '系统';
              return (
                <div key={tok.id} className="flex flex-wrap items-center justify-between gap-3 py-3.5">
                  <div className="min-w-0 space-y-1.5">
                    <div className="t-sm flex flex-wrap items-center gap-2">
                      <span className="font-semibold text-[var(--ink-primary)]">{tok.name}</span>
                      <span className="t-mono rounded bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[var(--ink-muted)]">
                        {tok.token_prefix}
                      </span>
                      <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-medium text-[var(--ink-primary)]">
                        <User className="h-3.5 w-3.5 text-[var(--accent)]" />
                        {ownerLabel}
                        {tok.owner_email ? ` (${tok.owner_email})` : ''}
                      </span>
                      {tok.workspace_id && (
                        <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          <Building2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                          空间: {boundWs ? boundWs.name : tok.workspace_id}
                        </span>
                      )}
                      {tok.allowed_slugs?.map((slug) => (
                        <span
                          key={slug}
                          className="t-mono rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]"
                        >
                          应用: {slug}
                        </span>
                      ))}
                      <span className="t-num text-[var(--ink-muted)]">
                        最近使用：{tok.last_used_at ? formatDateTime(tok.last_used_at) : '尚未使用'}
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {tok.scopes && tok.scopes.length > 0 ? (
                        tok.scopes.map((scope) => (
                          <span
                            key={scope}
                            className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]"
                          >
                            {scope}
                          </span>
                        ))
                      ) : (
                        <span className="t-sm rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          全部权限
                        </span>
                      )}
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => setRevokeTokenTarget(tok)}
                    className="t-sm inline-flex shrink-0 items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors hover:bg-[var(--danger)]/8"
                  >
                    <Trash2 className="h-3.5 w-3.5" /> 吊销
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </section>

      <ConfirmDialog
        open={Boolean(revokeTokenTarget)}
        title="吊销 API 令牌"
        description={
          revokeTokenTarget
            ? `确定吊销「${revokeTokenTarget.owner_name || revokeTokenTarget.owner_id || '系统'}」的令牌「${revokeTokenTarget.name}」吗？吊销后对方对应的 CLI 或自动化脚本将立即失效。`
            : ''
        }
        confirmLabel="确认吊销"
        danger
        loading={revokingToken}
        onCancel={() => setRevokeTokenTarget(null)}
        onConfirm={() => void handleRevokeAdminToken()}
      />

      {/* Workspace Private Host Grants Modal */}
      <ModalDialog
        open={Boolean(grantTargetWs)}
        onClose={() => setGrantTargetWs(null)}
        lightDismiss={!savingGrants}
        preventClose={savingGrants}
        ariaLabelledBy="ws-private-hosts-title"
        className="w-full max-w-lg"
      >
        <div className="space-y-4 p-5 sm:p-6">
          <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-3">
            <div className="min-w-0">
              <h3 id="ws-private-hosts-title" className="t-heading truncate">
                工作空间内网主机授权：{grantTargetWs?.name ?? ''}
              </h3>
              <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                生效列表 = 工作空间授权 ∩ 平台允许池（跨空间相互隔离）
              </p>
            </div>
            <button
              type="button"
              disabled={savingGrants}
              onClick={() => setGrantTargetWs(null)}
              aria-label="关闭"
              className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          {loadingGrants ? (
            <div className="t-sm py-6 text-center text-[var(--ink-muted)]">正在读取当前授权状态...</div>
          ) : effectiveModalPool.length === 0 ? (
            <div className="t-sm rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] p-4 text-[var(--ink-secondary)]">
              平台内网主机允许池当前为空。请先前往「管理后台 → 运维 → 平台内网主机允许池」添加允许的内网域名。
            </div>
          ) : (
            <div className="space-y-2">
              {effectiveModalPool.map((host) => {
                const checked = selectedHosts.includes(host);
                return (
                  <div
                    key={host}
                    className={`flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 transition-colors ${
                      checked
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] hover:border-[var(--border-strong)]'
                    }`}
                  >
                    <span className="t-sm t-mono break-all text-[var(--ink-primary)]">{host}</span>
                    <button
                      type="button"
                      role="switch"
                      aria-checked={checked}
                      aria-label={`授权主机 ${host}`}
                      onClick={() => toggleHost(host)}
                      className="tb-switch"
                    >
                      <span className="tb-switch-thumb" />
                    </button>
                  </div>
                );
              })}
            </div>
          )}

          <div className="flex items-center justify-end gap-2 border-t border-[var(--border-hairline)] pt-3">
            <button
              type="button"
              disabled={savingGrants}
              onClick={() => setGrantTargetWs(null)}
              className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 text-[var(--ink-secondary)]"
            >
              取消
            </button>
            <button
              type="button"
              disabled={savingGrants || loadingGrants || (effectiveModalPool.length === 0 && !hasStaleGrants)}
              onClick={() => void handleSaveGrants()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90 disabled:opacity-45"
            >
              {savingGrants && <Loader2 className="h-4 w-4 animate-spin" />}
              {effectiveModalPool.length === 0 && hasStaleGrants ? '清空失效授权' : '保存授权'}
            </button>
          </div>
        </div>
      </ModalDialog>
        </>
      )}
    </>
  );
};
