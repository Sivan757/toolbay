import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  Building2,
  Globe,
  Loader2,
  RefreshCw,
  ShieldCheck,
  Trash2,
  User,
  UserPlus,
  Users,
} from 'lucide-react';
import { api } from '../api';
import type {
  UserActor,
  WorkspaceDTO,
  WorkspaceMemberDTO,
  WorkspacePrivateHostsResponse,
  WorkspaceRole,
} from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { useToast } from './Toast';
import { WORKSPACE_ROLE_LABELS } from './WorkspaceSwitcher';

interface WorkspaceSettingsViewProps {
  workspace: WorkspaceDTO | null;
  currentUser: UserActor | null;
  isAdmin?: boolean;
  onWorkspaceUpdated: (workspace: WorkspaceDTO) => void | Promise<void>;
  onWorkspaceDeleted: (workspaceId: string) => void | Promise<void>;
}

const ROLE_BADGE_CLASSES: Record<WorkspaceRole, string> = {
  owner: 'bg-[var(--coral-soft)] text-[var(--coral)]',
  admin: 'bg-[var(--accent-soft)] text-[var(--accent)]',
  developer: 'bg-[var(--mint-soft)] text-[var(--ok)]',
  viewer: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]',
};

export const WorkspaceSettingsView: React.FC<WorkspaceSettingsViewProps> = ({
  workspace,
  currentUser,
  isAdmin = false,
  onWorkspaceUpdated,
  onWorkspaceDeleted,
}) => {
  const { notify } = useToast();
  const [name, setName] = useState(workspace?.name || '');
  const [description, setDescription] = useState(workspace?.description || '');
  const [savingMeta, setSavingMeta] = useState(false);

  const [members, setMembers] = useState<WorkspaceMemberDTO[]>([]);
  const [loadingMembers, setLoadingMembers] = useState(false);
  const [memberError, setMemberError] = useState('');

  const [inviteIdentifier, setInviteIdentifier] = useState('');
  const [inviteRole, setInviteRole] = useState<WorkspaceRole>('developer');
  const [addingMember, setAddingMember] = useState(false);
  const [updatingUserId, setUpdatingUserId] = useState('');

  const [removeTarget, setRemoveTarget] = useState<WorkspaceMemberDTO | null>(null);
  const [removingMember, setRemovingMember] = useState(false);

  const [deleteWsConfirm, setDeleteWsConfirm] = useState(false);
  const [deletingWs, setDeletingWs] = useState(false);

  // Phase 2: Workspace Private Host Grants
  const [privateHostsInfo, setPrivateHostsInfo] =
    useState<WorkspacePrivateHostsResponse | null>(null);
  const [privateHostDraft, setPrivateHostDraft] = useState<string[]>([]);
  const [loadingPrivateHosts, setLoadingPrivateHosts] = useState(false);
  const [savingPrivateHosts, setSavingPrivateHosts] = useState(false);

  useEffect(() => {
    setName(workspace?.name || '');
    setDescription(workspace?.description || '');
  }, [workspace?.id, workspace?.name, workspace?.description]);

  const loadMembers = useCallback(async () => {
    if (!workspace?.id) return;
    setLoadingMembers(true);
    setMemberError('');
    try {
      const res = await api.listWorkspaceMembers(workspace.id);
      setMembers(res.items || []);
    } catch (err) {
      setMemberError(err instanceof Error ? err.message : '加载工作空间成员失败');
    } finally {
      setLoadingMembers(false);
    }
  }, [workspace?.id]);

  useEffect(() => {
    void loadMembers();
  }, [loadMembers]);

  const loadPrivateHosts = useCallback(async () => {
    if (!workspace?.id) return;
    setLoadingPrivateHosts(true);
    try {
      const res = await api.getWorkspacePrivateHosts(workspace.id);
      setPrivateHostsInfo(res);
      setPrivateHostDraft(res.private_hosts || []);
    } catch {
      setPrivateHostsInfo(null);
    } finally {
      setLoadingPrivateHosts(false);
    }
  }, [workspace?.id]);

  useEffect(() => {
    void loadPrivateHosts();
  }, [loadPrivateHosts]);

  const handleSavePrivateHosts = async () => {
    if (!workspace || !privateHostsInfo?.can_manage) return;
    setSavingPrivateHosts(true);
    try {
      const pool = privateHostsInfo.platform_pool || [];
      const filtered = privateHostDraft.filter((h) => pool.includes(h));
      const res = await api.updateWorkspacePrivateHosts(workspace.id, filtered);
      setPrivateHostsInfo((prev) =>
        prev
          ? {
              ...prev,
              private_hosts: res.private_hosts,
              effective_hosts: res.effective_hosts,
            }
          : prev
      );
      setPrivateHostDraft(res.private_hosts || []);
      notify('工作空间内网主机授权已更新', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新内网主机授权失败', 'error');
    } finally {
      setSavingPrivateHosts(false);
    }
  };

  const myRole = workspace?.my_role;
  const canEditWorkspace = Boolean(
    workspace && (isAdmin || myRole === 'owner' || myRole === 'admin')
  );
  const canManageMembers = Boolean(
    workspace && (isAdmin || myRole === 'owner' || myRole === 'admin')
  );
  const canAssignOwner = Boolean(isAdmin || myRole === 'owner');
  const canDeleteWorkspace = Boolean(
    workspace &&
      workspace.kind === 'team' &&
      !workspace.is_system &&
      (isAdmin || myRole === 'owner')
  );

  const ownerCount = useMemo(
    () => members.filter((m) => m.role === 'owner').length,
    [members]
  );

  const handleSaveMeta = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!workspace || !canEditWorkspace) return;
    const trimmedName = name.trim();
    if (!trimmedName) {
      notify('工作空间名称不能为空', 'error');
      return;
    }
    setSavingMeta(true);
    try {
      const res = await api.updateWorkspace(workspace.id, {
        name: trimmedName,
        description: description.trim(),
      });
      notify('工作空间信息已保存', 'success');
      await onWorkspaceUpdated(res.workspace);
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存工作空间信息失败', 'error');
    } finally {
      setSavingMeta(false);
    }
  };

  const handleAddMember = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!workspace || !canManageMembers) return;
    const raw = inviteIdentifier.trim();
    if (!raw) {
      notify('请输入成员邮箱或用户 ID', 'error');
      return;
    }

    setAddingMember(true);
    try {
      const payload = raw.includes('@')
        ? { email: raw, role: inviteRole }
        : { user_id: raw, role: inviteRole };
      const res = await api.addWorkspaceMember(workspace.id, payload);
      setMembers((prev) => {
        const exists = prev.some((m) => m.user_id === res.member.user_id);
        return exists
          ? prev.map((m) => (m.user_id === res.member.user_id ? res.member : m))
          : [...prev, res.member];
      });
      setInviteIdentifier('');
      notify(`已添加成员 ${res.member.name || res.member.email || res.member.user_id}`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '添加成员失败', 'error');
    } finally {
      setAddingMember(false);
    }
  };

  const handleChangeRole = async (member: WorkspaceMemberDTO, nextRole: WorkspaceRole) => {
    if (!workspace || member.role === nextRole) return;
    setUpdatingUserId(member.user_id);
    try {
      const res = await api.updateWorkspaceMember(workspace.id, member.user_id, nextRole);
      setMembers((prev) =>
        prev.map((m) => (m.user_id === member.user_id ? res.member : m))
      );
      notify(
        `已将 ${member.name || member.email} 调整为「${WORKSPACE_ROLE_LABELS[nextRole]}」`,
        'success'
      );
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新成员角色失败', 'error');
    } finally {
      setUpdatingUserId('');
    }
  };

  const handleRemoveMember = async () => {
    if (!workspace || !removeTarget) return;
    setRemovingMember(true);
    try {
      await api.removeWorkspaceMember(workspace.id, removeTarget.user_id);
      setMembers((prev) => prev.filter((m) => m.user_id !== removeTarget.user_id));
      notify(`已移除成员 ${removeTarget.name || removeTarget.email}`, 'success');
      setRemoveTarget(null);
    } catch (err) {
      notify(err instanceof Error ? err.message : '移除成员失败', 'error');
    } finally {
      setRemovingMember(false);
    }
  };

  const handleDeleteWorkspace = async () => {
    if (!workspace || !canDeleteWorkspace) return;
    setDeletingWs(true);
    try {
      await api.deleteWorkspace(workspace.id);
      setDeleteWsConfirm(false);
      notify(`已删除工作空间「${workspace.name}」`, 'success');
      await onWorkspaceDeleted(workspace.id);
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除工作空间失败', 'error');
    } finally {
      setDeletingWs(false);
    }
  };

  if (!workspace) {
    return (
      <div className="mt-6 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8 text-center">
        <p className="t-heading">尚未选择工作空间</p>
        <p className="t-body mt-2 text-[var(--ink-secondary)]">
          请先在上方空间切换器中选择或创建一个工作空间。
        </p>
      </div>
    );
  }

  return (
    <div className="mt-6 space-y-6">
      {/* Workspace Profile */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              {workspace.is_system ? (
                <ShieldCheck className="h-4 w-4 text-[var(--coral)]" />
              ) : workspace.kind === 'personal' ? (
                <User className="h-4 w-4 text-[var(--accent)]" />
              ) : (
                <Building2 className="h-4 w-4 text-[var(--ok)]" />
              )}
              <span className="truncate">{workspace.name}</span>
            </h2>
            <div className="t-sm mt-1.5 flex flex-wrap items-center gap-2 text-[var(--ink-secondary)]">
              <span className="t-mono rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-primary)]">
                {workspace.slug}
              </span>
              <span className="rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium">
                {workspace.is_system
                  ? '官方系统空间'
                  : workspace.kind === 'personal'
                    ? '个人空间'
                    : '团队空间'}
              </span>
              {workspace.my_role && (
                <span
                  className={`rounded-md px-2 py-0.5 font-medium ${ROLE_BADGE_CLASSES[workspace.my_role]}`}
                >
                  我的角色：{WORKSPACE_ROLE_LABELS[workspace.my_role]}
                </span>
              )}
              <span className="t-num text-[var(--ink-muted)]">
                {members.length || workspace.member_count || 1} 位成员 · {workspace.tool_count ?? 0}{' '}
                个微应用
              </span>
            </div>
          </div>
        </div>

        <form onSubmit={handleSaveMeta} className="mt-5 space-y-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                工作空间名称
              </label>
              <input
                value={name}
                disabled={!canEditWorkspace}
                onChange={(e) => setName(e.target.value)}
                className="t-body w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none disabled:opacity-65"
              />
            </div>

            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                空间标识（不可修改）
              </label>
              <input
                value={workspace.slug}
                disabled
                className="t-body t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-3 py-2 text-[var(--ink-secondary)]"
              />
            </div>
          </div>

          <div>
            <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
              空间描述
            </label>
            <textarea
              rows={2}
              value={description}
              disabled={!canEditWorkspace}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="描述此工作空间的协作用途、业务线或负责人信息"
              className="t-body w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none disabled:opacity-65"
            />
          </div>

          {canEditWorkspace && (
            <div className="flex items-center justify-end">
              <button
                type="submit"
                disabled={savingMeta}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
              >
                {savingMeta && <Loader2 className="h-4 w-4 animate-spin" />}
                <span>{savingMeta ? '保存中...' : '保存空间信息'}</span>
              </button>
            </div>
          )}
        </form>
      </section>

      {/* Members & RBAC */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Users className="h-4 w-4 text-[var(--ink-secondary)]" />
              <span>成员 ({members.length})</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              所有者管理全部 · 管理员管理成员与通道 · 开发者发布与配置 · 只读仅查看
            </p>
          </div>
          <button
            type="button"
            onClick={() => void loadMembers()}
            disabled={loadingMembers}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loadingMembers ? 'animate-spin' : ''}`} />
            刷新
          </button>
        </div>

        {canManageMembers && workspace.kind !== 'personal' && (
          <form
            onSubmit={handleAddMember}
            className="mt-5 grid grid-cols-1 gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4 sm:grid-cols-[1.5fr_0.8fr_auto] sm:items-end"
          >
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                成员邮箱或用户 ID
              </label>
              <input
                required
                value={inviteIdentifier}
                onChange={(e) => setInviteIdentifier(e.target.value)}
                placeholder="name@company.com 或 usr_..."
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </div>

            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                授予角色
              </label>
              <select
                value={inviteRole}
                onChange={(e) => setInviteRole(e.target.value as WorkspaceRole)}
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              >
                {canAssignOwner && <option value="owner">所有者</option>}
                <option value="admin">管理员</option>
                <option value="developer">开发者</option>
                <option value="viewer">只读成员</option>
              </select>
            </div>

            <button
              type="submit"
              disabled={addingMember}
              className="t-sm inline-flex items-center justify-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
            >
              {addingMember ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <UserPlus className="h-4 w-4" />
              )}
              <span>{addingMember ? '添加中...' : '添加成员'}</span>
            </button>
          </form>
        )}

        {workspace.kind === 'personal' && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3 text-[var(--ink-secondary)]">
            个人空间为你的专属默认空间，如需邀请同事协作开发与共享通知通道，可在上方空间切换器中新建「团队工作空间」。
          </div>
        )}

        {memberError && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {memberError}
          </div>
        )}

        <div className="mt-4 space-y-2.5">
          {loadingMembers && members.length === 0 ? (
            <div className="t-sm py-8 text-center text-[var(--ink-muted)]">正在加载成员列表...</div>
          ) : members.length === 0 ? (
            <div className="t-sm rounded-xl border border-dashed border-[var(--border-strong)] py-8 text-center text-[var(--ink-muted)]">
              暂无成员记录
            </div>
          ) : (
            members.map((m) => {
              const isSelf = currentUser?.id === m.user_id;
              const isTargetOwner = m.role === 'owner';
              const isLastOwner = isTargetOwner && ownerCount <= 1;
              const canEditThisMember =
                canManageMembers &&
                workspace.kind !== 'personal' &&
                (!isTargetOwner || canAssignOwner);
              const initial = (m.name || m.email || m.user_id || 'U').slice(0, 1).toUpperCase();

              return (
                <div
                  key={m.id || m.user_id}
                  className="flex flex-col gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    {m.avatar ? (
                      <img
                        src={m.avatar}
                        alt={m.name || m.email}
                        className="h-9 w-9 shrink-0 rounded-xl border border-[var(--border-hairline)] object-cover"
                      />
                    ) : (
                      <span className="t-sm flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--bg-subtle)] font-semibold text-[var(--ink-primary)]">
                        {initial}
                      </span>
                    )}
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="t-body truncate font-medium text-[var(--ink-primary)]">
                          {m.name || '未命名成员'}
                        </span>
                        {isSelf && (
                          <span className="t-sm rounded-md bg-[var(--bg-subtle)] px-1.5 py-0.2 text-[var(--ink-secondary)]">
                            本人
                          </span>
                        )}
                        {m.handle && (
                          <span className="t-sm t-mono text-[var(--ink-muted)]">@{m.handle}</span>
                        )}
                      </div>
                      <div className="t-sm truncate text-[var(--ink-muted)]">
                        {m.email || m.user_id}
                      </div>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    {canEditThisMember ? (
                      <select
                        aria-label={`调整 ${m.name || m.email} 的角色`}
                        value={m.role}
                        disabled={updatingUserId === m.user_id || isLastOwner}
                        onChange={(e) =>
                          void handleChangeRole(m, e.target.value as WorkspaceRole)
                        }
                        className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none disabled:opacity-60"
                      >
                        {canAssignOwner && <option value="owner">所有者</option>}
                        <option value="admin">管理员</option>
                        <option value="developer">开发者</option>
                        <option value="viewer">只读成员</option>
                      </select>
                    ) : (
                      <span
                        className={`t-sm rounded-lg px-2.5 py-1 font-medium ${ROLE_BADGE_CLASSES[m.role]}`}
                      >
                        {WORKSPACE_ROLE_LABELS[m.role]}
                      </span>
                    )}

                    {canEditThisMember && (
                      <button
                        type="button"
                        disabled={isLastOwner}
                        title={isLastOwner ? '不能移除最后一位所有者' : '移除成员'}
                        onClick={() => setRemoveTarget(m)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8 disabled:cursor-not-allowed disabled:opacity-40"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        <span>移除</span>
                      </button>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </section>

      {/* Workspace Private Host Grants (Phase 2) */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Globe className="h-4 w-4 text-[var(--accent)]" />
              <span>内网主机访问授权</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              本空间内的请求函数、定时脚本、工作流与受管连接仅可访问以下已授权的内网域名（需同时位于平台允许池内）
            </p>
          </div>
          <button
            type="button"
            disabled={loadingPrivateHosts}
            onClick={() => void loadPrivateHosts()}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loadingPrivateHosts ? 'animate-spin' : ''}`} />
            刷新
          </button>
        </div>

        <div className="mt-4 space-y-3">
          {loadingPrivateHosts && !privateHostsInfo ? (
            <p className="t-sm text-[var(--ink-muted)]">正在加载内网授权信息...</p>
          ) : !privateHostsInfo ? (
            <p className="t-sm text-[var(--ink-muted)]">暂无法获取当前空间的内网授权配置。</p>
          ) : privateHostsInfo.can_manage ? (
            <>
              {(!privateHostsInfo.platform_pool || privateHostsInfo.platform_pool.length === 0) ? (
                <div className="space-y-3">
                  <div className="t-sm rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-4 py-3 text-[var(--ink-secondary)]">
                    平台内网主机允许池当前为空。如需为本空间开放内网访问，请先在「管理后台 → 运维」添加允许池主机。
                  </div>
                  {privateHostsInfo.private_hosts.length > 0 && (
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="t-sm text-[var(--ink-muted)]">
                        当前存在历史授权项：{privateHostsInfo.private_hosts.join(', ')}（未在平台池中，已自动失效）
                      </span>
                      <button
                        type="button"
                        disabled={savingPrivateHosts}
                        onClick={() => void handleSavePrivateHosts()}
                        className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white hover:opacity-90 disabled:opacity-50"
                      >
                        {savingPrivateHosts && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                        清空失效授权
                      </button>
                    </div>
                  )}
                </div>
              ) : (
                <>
                  <div className="flex flex-wrap gap-2">
                    {privateHostsInfo.platform_pool.map((host) => {
                      const checked = privateHostDraft.includes(host);
                      return (
                        <button
                          key={host}
                          type="button"
                          aria-pressed={checked}
                          onClick={() =>
                            setPrivateHostDraft((prev) =>
                              prev.includes(host)
                                ? prev.filter((h) => h !== host)
                                : [...prev, host]
                            )
                          }
                          className={`t-sm t-mono inline-flex items-center gap-2 rounded-lg border px-3 py-1.5 transition-colors ${
                            checked
                              ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                              : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:border-[var(--border-strong)]'
                          }`}
                        >
                          <span
                            className={`h-2 w-2 rounded-full ${
                              checked ? 'bg-[var(--accent)]' : 'bg-[var(--border-strong)]'
                            }`}
                          />
                          <span>{host}</span>
                        </button>
                      );
                    })}
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                    <span className="t-sm text-[var(--ink-muted)]">
                      当前生效：{privateHostsInfo.effective_hosts.length > 0 ? privateHostsInfo.effective_hosts.join(', ') : '无（仅允许公网）'}
                    </span>
                    <button
                      type="button"
                      disabled={savingPrivateHosts}
                      onClick={() => void handleSavePrivateHosts()}
                      className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-1.5 font-medium text-white hover:opacity-90 disabled:opacity-50"
                    >
                      {savingPrivateHosts && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                      保存内网授权
                    </button>
                  </div>
                </>
              )}
            </>
          ) : privateHostsInfo.effective_hosts.length === 0 ? (
            <div className="t-sm rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3 text-[var(--ink-secondary)]">
              当前工作空间未授权访问内网主机（仅允许公网白名单域名）。如需申请访问内网系统，请联系平台管理员授权。
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-2">
              {privateHostsInfo.effective_hosts.map((host) => (
                <span
                  key={host}
                  className="t-sm t-mono inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 text-[var(--ink-primary)]"
                >
                  <Globe className="h-3.5 w-3.5 text-[var(--accent)]" />
                  {host}
                </span>
              ))}
            </div>
          )}
        </div>
      </section>

      {/* Danger Zone: Delete Team Workspace */}
      {canDeleteWorkspace && (
        <section className="rounded-2xl border border-[var(--danger)]/25 bg-[var(--bg-surface)] p-5 sm:p-6">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="min-w-0">
              <h2 className="t-heading flex items-center gap-2 text-[var(--danger)]">
                <AlertTriangle className="h-4 w-4" />
                <span>删除团队工作空间</span>
              </h2>
              <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                仅允许删除已清空全部微应用的非系统团队空间。删除前请先迁移或下线空间内微应用。
              </p>
            </div>
            <button
              type="button"
              onClick={() => setDeleteWsConfirm(true)}
              className="t-sm inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-[var(--danger)]/35 bg-[var(--danger)]/5 px-4 py-2 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/10"
            >
              <Trash2 className="h-4 w-4" />
              删除空间
            </button>
          </div>
        </section>
      )}

      <ConfirmDialog
        open={Boolean(removeTarget)}
        title="移除工作空间成员"
        description={
          removeTarget
            ? `确定要将「${removeTarget.name || removeTarget.email}」从工作空间「${workspace.name}」移除吗？移除后将不再拥有该空间内私有应用与通知通道权限。`
            : ''
        }
        confirmLabel="确认移除"
        danger
        loading={removingMember}
        onCancel={() => setRemoveTarget(null)}
        onConfirm={() => void handleRemoveMember()}
      />

      <ConfirmDialog
        open={deleteWsConfirm}
        title="永久删除团队工作空间"
        description={`确定要永久删除团队空间「${workspace.name}」(${workspace.slug}) 吗？此操作不可撤销。`}
        confirmLabel="确认删除"
        danger
        loading={deletingWs}
        onCancel={() => setDeleteWsConfirm(false)}
        onConfirm={() => void handleDeleteWorkspace()}
      />
    </div>
  );
};
