import React from 'react';
import { ChevronDown, ChevronUp, Copy, KeyRound, Plus, RefreshCw, Trash2 } from 'lucide-react';
import type { AdminPanelViewController } from './useAdminPanelViewController';
import { formatDateTime } from './useAdminPanelViewController';

export const AdminInviteCodesSection: React.FC<{ ctrl: AdminPanelViewController }> = ({ ctrl }) => {
  const { invites, newCode, setNewCode, newNote, setNewNote, newMaxUses, setNewMaxUses, creatingInvite, togglingInviteId, expandedInviteIds, setExpandedInviteIds, setDeleteTarget, loadAll, handleCreateInvite, handleCopyInviteLink, handleToggleInvite } = ctrl;
  return (
    <>
      {/* Section 2: Invite Codes & Attribution */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-[var(--ink-secondary)]" />
              <span>邀请码管理与注册归因 ({invites.length})</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              生成、分发与停用邀请码，并追踪每个邀请码名下的注册用户明细
            </p>
          </div>
          <button
            type="button"
            onClick={() => void loadAll()}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
          >
            <RefreshCw className="h-3.5 w-3.5" /> 刷新
          </button>
        </div>

        <form
          onSubmit={handleCreateInvite}
          className="mt-5 grid grid-cols-1 gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4 sm:grid-cols-[1fr_1.4fr_0.8fr_auto] sm:items-end"
        >
          <div>
            <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
              自定义邀请码（可选）
            </label>
            <input
              value={newCode}
              onChange={(e) => setNewCode(e.target.value.toUpperCase())}
              placeholder="留空自动生成"
              autoCapitalize="characters"
              spellCheck={false}
              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 uppercase text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </div>

          <div>
            <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
              用途备注
            </label>
            <input
              value={newNote}
              onChange={(e) => setNewNote(e.target.value)}
              placeholder="例如：产品团队内测"
              className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </div>

          <div>
            <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
              可用次数
            </label>
            <input
              type="number"
              min={0}
              step={1}
              value={newMaxUses}
              onChange={(e) => setNewMaxUses(e.target.value)}
              placeholder="0 表示不限"
              className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </div>

          <button
            type="submit"
            disabled={creatingInvite}
            className="t-sm inline-flex items-center justify-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
          >
            <Plus className="h-4 w-4" />
            {creatingInvite ? '生成中...' : '生成邀请码'}
          </button>
        </form>

        {invites.length === 0 ? (
          <div className="mt-4 rounded-xl border border-dashed border-[var(--border-strong)] px-4 py-10 text-center">
            <p className="t-body text-[var(--ink-secondary)]">还没有创建任何邀请码</p>
          </div>
        ) : (
          <div className="mt-4 space-y-3">
            {invites.map((item) => {
              const userList = item.users || [];
              const expanded = Boolean(expandedInviteIds[item.id]);
              return (
                <div
                  key={item.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="t-body t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-0.5 font-semibold text-[var(--ink-primary)]">
                          {item.code}
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            item.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {item.enabled ? '启用中' : '已停用'}
                        </span>
                        <span className="t-sm t-num rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          已用 {item.used_count} / {item.max_uses > 0 ? item.max_uses : '∞'}
                        </span>
                      </div>

                      <div className="t-sm mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-secondary)]">
                        <span>{item.note || '无备注'}</span>
                        <span className="t-num text-[var(--ink-muted)]">
                          创建于 {formatDateTime(item.created)}
                        </span>
                        {item.expires_at && (
                          <span className="t-num text-[var(--ink-muted)]">
                            有效期至 {formatDateTime(item.expires_at)}
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => void handleCopyInviteLink(item.code)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                      >
                        <Copy className="h-3.5 w-3.5" /> 复制邀请链接
                      </button>

                      <button
                        type="button"
                        disabled={togglingInviteId === item.id}
                        onClick={() => void handleToggleInvite(item)}
                        className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                      >
                        {togglingInviteId === item.id
                          ? '处理中...'
                          : item.enabled
                            ? '停用'
                            : '启用'}
                      </button>

                      <button
                        type="button"
                        onClick={() =>
                          setExpandedInviteIds((prev) => ({
                            ...prev,
                            [item.id]: !prev[item.id],
                          }))
                        }
                        className="t-sm t-num inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                      >
                        注册明细 ({userList.length})
                        {expanded ? (
                          <ChevronUp className="h-3.5 w-3.5" />
                        ) : (
                          <ChevronDown className="h-3.5 w-3.5" />
                        )}
                      </button>

                      <button
                        type="button"
                        onClick={() => setDeleteTarget(item)}
                        aria-label={`删除邀请码 ${item.code}`}
                        className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                      >
                        <Trash2 className="h-3.5 w-3.5" /> 删除
                      </button>
                    </div>
                  </div>

                  {expanded && (
                    <div className="mt-3 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3">
                      {userList.length === 0 ? (
                        <p className="t-sm text-[var(--ink-muted)]">暂无通过该邀请码注册的用户</p>
                      ) : (
                        <div className="divide-y divide-[var(--border-hairline)]">
                          {userList.map((u) => (
                            <div
                              key={u.user_id}
                              className="flex flex-wrap items-center justify-between gap-2 py-2 first:pt-0 last:pb-0"
                            >
                              <div className="min-w-0">
                                <span className="t-sm font-medium text-[var(--ink-primary)]">
                                  {u.name || '未设置昵称'}
                                </span>
                                <span className="t-sm ml-2 break-all text-[var(--ink-secondary)]">
                                  {u.email}
                                </span>
                              </div>
                              <span className="t-sm t-num text-[var(--ink-muted)]">
                                {formatDateTime(u.created)}
                              </span>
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
    </>
  );
};
