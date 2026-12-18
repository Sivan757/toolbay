import React from 'react';
import { Building2, RefreshCw, ShieldCheck, User, Users } from 'lucide-react';
import type { AdminPanelViewController } from './useAdminPanelViewController';
import { formatDateTime } from './useAdminPanelViewController';

export const AdminWorkspacesUsersSection: React.FC<{ ctrl: AdminPanelViewController }> = ({ ctrl }) => {
  const { sectionTab, allWorkspaces, users, userDrafts, setUserDrafts, savingUserId, loadAll, handleSaveUserQuota } = ctrl;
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

                    <label className="t-sm inline-flex items-center gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 text-[var(--ink-primary)]">
                      <input
                        type="checkbox"
                        checked={draft.can_invite}
                        onChange={(e) =>
                          setUserDrafts((prev) => ({
                            ...prev,
                            [u.user_id]: { ...draft, can_invite: e.target.checked },
                          }))
                        }
                      />
                      <span>允许邀请</span>
                    </label>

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
        </>
      )}
    </>
  );
};
