import React, { useCallback, useEffect, useState } from 'react';

import { api } from '../../api';
import type { AdminRuntimeStatsResponse, AdminSettings, AdminUserProfile, APITokenItem, InviteCodeItem, SystemHealthStats, WorkspaceDTO } from '../../types';
import { useToast } from '../Toast';

export function formatDateTime(value?: string): string {
  if (!value) return '-';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatBytes(bytes?: number): string {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '-';
  if (bytes === 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export function formatVersion(version?: string): string {
  if (!version) return '-';
  return version.startsWith('v') ? version : `v${version}`;
}

export interface UserDraft {
  max_tools: string;
  max_versions: string;
  can_invite: boolean;
}

export type AdminSectionTab = 'overview' | 'oidc' | 'connections' | 'workspaces_users';

export function useAdminPanelViewController() {

  const { notify } = useToast();
  const [sectionTab, setSectionTab] = useState<AdminSectionTab>('overview');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // Section 0: System Health & Maintenance
  const [systemStats, setSystemStats] = useState<SystemHealthStats | null>(null);
  const [refreshingSystem, setRefreshingSystem] = useState(false);
  const [gcConfirmOpen, setGcConfirmOpen] = useState(false);
  const [runningGC, setRunningGC] = useState(false);
  const [downloadingBackup, setDownloadingBackup] = useState(false);

  // Section 0.5: Runtime Telemetry (Phase 2)
  const [runtimeStats, setRuntimeStats] = useState<AdminRuntimeStatsResponse | null>(null);
  const [telemetryHours, setTelemetryHours] = useState(24);
  const [refreshingTelemetry, setRefreshingTelemetry] = useState(false);

  // Section 1: Settings
  const [settings, setSettings] = useState<AdminSettings | null>(null);
  const [requireInvite, setRequireInvite] = useState(false);
  const [defaultMaxTools, setDefaultMaxTools] = useState('10');
  const [defaultMaxVersions, setDefaultMaxVersions] = useState('10');
  const [jobsPrivateHosts, setJobsPrivateHosts] = useState('');
  const [savingSettings, setSavingSettings] = useState(false);

  // Section 2: Invites
  const [invites, setInvites] = useState<InviteCodeItem[]>([]);
  const [newCode, setNewCode] = useState('');
  const [newNote, setNewNote] = useState('');
  const [newMaxUses, setNewMaxUses] = useState('0');
  const [creatingInvite, setCreatingInvite] = useState(false);
  const [togglingInviteId, setTogglingInviteId] = useState('');
  const [expandedInviteIds, setExpandedInviteIds] = useState<Record<string, boolean>>({});
  const [deleteTarget, setDeleteTarget] = useState<InviteCodeItem | null>(null);
  const [deletingInvite, setDeletingInvite] = useState(false);

  // Section 3: Global Workspaces & Users
  const [allWorkspaces, setAllWorkspaces] = useState<WorkspaceDTO[]>([]);
  const [users, setUsers] = useState<AdminUserProfile[]>([]);
  const [userDrafts, setUserDrafts] = useState<Record<string, UserDraft>>({});
  const [savingUserId, setSavingUserId] = useState('');

  // Section 4: Global API Tokens Audit
  const [allTokens, setAllTokens] = useState<APITokenItem[]>([]);
  const [revokeTokenTarget, setRevokeTokenTarget] = useState<APITokenItem | null>(null);
  const [revokingToken, setRevokingToken] = useState(false);

  const syncUserDrafts = (list: AdminUserProfile[]) => {
    const next: Record<string, UserDraft> = {};
    for (const u of list) {
      next[u.user_id] = {
        max_tools: String(u.max_tools),
        max_versions: String(u.max_versions),
        can_invite: u.can_invite,
      };
    }
    setUserDrafts(next);
  };

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [settingsRes, invitesRes, usersRes, systemRes, wsRes, tokensRes, telemetryRes] = await Promise.all([
        api.getAdminSettings(),
        api.listAdminInvites(),
        api.listAdminUsers(),
        api.getAdminSystem().catch(() => null),
        api.listWorkspaces(true).catch(() => ({ items: [] as WorkspaceDTO[] })),
        api.listTokens(true).catch(() => ({ items: [] as APITokenItem[] })),
        api.getAdminRuntimeStats(24).catch(() => null),
      ]);
      setSettings(settingsRes);
      setRequireInvite(settingsRes.require_invite);
      setDefaultMaxTools(String(settingsRes.default_max_tools));
      setDefaultMaxVersions(String(settingsRes.default_max_versions));
      const pool =
        settingsRes.platform_private_host_allowlist ??
        settingsRes.jobs_private_host_allowlist ??
        [];
      setJobsPrivateHosts(pool.join(', '));
      setInvites(invitesRes.items || []);
      const userItems = usersRes.items || [];
      setUsers(userItems);
      syncUserDrafts(userItems);
      setSystemStats(systemRes);
      setAllWorkspaces(wsRes.items || []);
      setAllTokens(tokensRes.items || []);
      setRuntimeStats(telemetryRes);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载管理面板失败');
    } finally {
      setLoading(false);
    }
  }, []);

  const refreshSystemStats = useCallback(async () => {
    setRefreshingSystem(true);
    try {
      const next = await api.getAdminSystem();
      setSystemStats(next);
    } catch (err) {
      notify(err instanceof Error ? err.message : '获取系统存储状态失败', 'error');
    } finally {
      setRefreshingSystem(false);
    }
  }, [notify]);

  const refreshRuntimeTelemetry = useCallback(
    async (hours = telemetryHours) => {
      setRefreshingTelemetry(true);
      try {
        const next = await api.getAdminRuntimeStats(hours);
        setRuntimeStats(next);
      } catch (err) {
        notify(err instanceof Error ? err.message : '获取运行时遥测失败', 'error');
      } finally {
        setRefreshingTelemetry(false);
      }
    },
    [telemetryHours, notify]
  );

  const handleUpdateWorkspacePrivateHosts = useCallback(
    async (workspaceId: string, privateHosts: string[]) => {
      const res = await api.updateWorkspacePrivateHosts(workspaceId, privateHosts);
      setAllWorkspaces((prev) =>
        prev.map((ws) =>
          ws.id === workspaceId ? { ...ws, private_host_allowlist: res.private_hosts } : ws
        )
      );
      return res;
    },
    []
  );

  const handleRunGC = async () => {
    setRunningGC(true);
    try {
      const res = await api.runAdminGC();
      setGcConfirmOpen(false);
      notify(
        `清理完成：扫描 ${res.scanned ?? 0} 个文件，清理 ${res.deleted ?? 0} 个未使用文件，释放 ${formatBytes(res.reclaimed_bytes)}`,
        'success'
      );
      const next = await api.getAdminSystem().catch(() => null);
      if (next) setSystemStats(next);
    } catch (err) {
      notify(err instanceof Error ? err.message : '清理冗余文件失败', 'error');
    } finally {
      setRunningGC(false);
    }
  };

  const handleDownloadBackup = async () => {
    setDownloadingBackup(true);
    try {
      const { blob, filename } = await api.downloadAdminBackup();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      notify(`已开始下载数据库备份（${filename}）`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '下载数据库备份失败', 'error');
    } finally {
      setDownloadingBackup(false);
    }
  };

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    const parsedMaxTools = Number(defaultMaxTools);
    const parsedMaxVersions = Number(defaultMaxVersions);
    if (!Number.isFinite(parsedMaxTools) || !Number.isFinite(parsedMaxVersions)) {
      notify('请输入有效的整数配额值', 'error');
      return;
    }

    setSavingSettings(true);
    try {
      const parsedPrivateHosts = jobsPrivateHosts
        .split(/[,\n]+/)
        .map((s) => s.trim())
        .filter(Boolean);
      const updated = await api.updateAdminSettings({
        require_invite: requireInvite,
        default_max_tools: Math.trunc(parsedMaxTools),
        default_max_versions: Math.trunc(parsedMaxVersions),
        jobs_private_host_allowlist: parsedPrivateHosts,
        platform_private_host_allowlist: parsedPrivateHosts,
      });
      setSettings(updated);
      setRequireInvite(updated.require_invite);
      setDefaultMaxTools(String(updated.default_max_tools));
      setDefaultMaxVersions(String(updated.default_max_versions));
      const updatedPool =
        updated.platform_private_host_allowlist ??
        updated.jobs_private_host_allowlist ??
        [];
      setJobsPrivateHosts(updatedPool.join(', '));
      // Refresh user effective limits after global default changes
      const usersRes = await api.listAdminUsers();
      const userItems = usersRes.items || [];
      setUsers(userItems);
      syncUserDrafts(userItems);
      notify('平台准入与默认配额已更新', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存设置失败', 'error');
    } finally {
      setSavingSettings(false);
    }
  };

  const handleCreateInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    const parsedMaxUses = newMaxUses.trim() === '' ? 0 : Math.trunc(Number(newMaxUses));
    if (!Number.isFinite(parsedMaxUses) || parsedMaxUses < 0) {
      notify('最大使用次数需为大于等于 0 的整数（0 表示不限）', 'error');
      return;
    }

    setCreatingInvite(true);
    try {
      const res = await api.createAdminInvite({
        ...(newCode.trim() ? { code: newCode.trim().toUpperCase() } : {}),
        ...(newNote.trim() ? { note: newNote.trim() } : {}),
        max_uses: parsedMaxUses,
      });
      setInvites((prev) => [res.item, ...prev]);
      setNewCode('');
      setNewNote('');
      setNewMaxUses('0');
      notify(`已生成邀请码 ${res.item.code}`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '生成邀请码失败', 'error');
    } finally {
      setCreatingInvite(false);
    }
  };

  const handleCopyInviteLink = async (code: string) => {
    const url = `${window.location.origin}/?invite=${encodeURIComponent(code)}`;
    try {
      await navigator.clipboard.writeText(url);
      notify(`已复制邀请链接（${code}）`, 'success');
    } catch {
      notify('复制失败，请检查剪贴板权限', 'error');
    }
  };

  const handleToggleInvite = async (item: InviteCodeItem) => {
    setTogglingInviteId(item.id);
    try {
      const res = await api.updateAdminInvite(item.id, { enabled: !item.enabled });
      setInvites((prev) => prev.map((it) => (it.id === item.id ? res.item : it)));
      notify(res.item.enabled ? `已启用邀请码 ${res.item.code}` : `已停用邀请码 ${res.item.code}`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新邀请码状态失败', 'error');
    } finally {
      setTogglingInviteId('');
    }
  };

  const handleDeleteInvite = async () => {
    if (!deleteTarget) return;
    setDeletingInvite(true);
    try {
      await api.deleteAdminInvite(deleteTarget.id);
      setInvites((prev) => prev.filter((it) => it.id !== deleteTarget.id));
      notify(`已删除邀请码 ${deleteTarget.code}`, 'success');
      setDeleteTarget(null);
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除邀请码失败', 'error');
    } finally {
      setDeletingInvite(false);
    }
  };

  const handleSaveUserQuota = async (user: AdminUserProfile) => {
    const draft = userDrafts[user.user_id];
    if (!draft) return;
    const maxTools = Math.trunc(Number(draft.max_tools));
    const maxVersions = Math.trunc(Number(draft.max_versions));
    if (!Number.isFinite(maxTools) || maxTools < -1 || !Number.isFinite(maxVersions) || maxVersions < -1) {
      notify('配额须为 >= -1 的整数（0 = 跟随默认，-1 = 不限）', 'error');
      return;
    }

    setSavingUserId(user.user_id);
    try {
      const res = await api.updateAdminUser(user.user_id, {
        max_tools: maxTools,
        max_versions: maxVersions,
        can_invite: draft.can_invite,
      });
      setUsers((prev) => prev.map((u) => (u.user_id === user.user_id ? res.item : u)));
      setUserDrafts((prev) => ({
        ...prev,
        [user.user_id]: {
          max_tools: String(res.item.max_tools),
          max_versions: String(res.item.max_versions),
          can_invite: res.item.can_invite,
        },
      }));
      notify(`已更新 ${res.item.name || res.item.email} 的配额设置`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新用户配额失败', 'error');
    } finally {
      setSavingUserId('');
    }
  };

  const handleRevokeAdminToken = async () => {
    if (!revokeTokenTarget) return;
    setRevokingToken(true);
    try {
      await api.deleteToken(revokeTokenTarget.id);
      setAllTokens((prev) => prev.filter((t) => t.id !== revokeTokenTarget.id));
      setRevokeTokenTarget(null);
      notify('已吊销该 API 令牌', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '吊销令牌失败', 'error');
    } finally {
      setRevokingToken(false);
    }
  };

  return {
    notify,
    sectionTab,
    setSectionTab,
    loading,
    setLoading,
    error,
    setError,
    systemStats,
    setSystemStats,
    refreshingSystem,
    setRefreshingSystem,
    runtimeStats,
    telemetryHours,
    setTelemetryHours,
    refreshingTelemetry,
    refreshRuntimeTelemetry,
    handleUpdateWorkspacePrivateHosts,
    gcConfirmOpen,
    setGcConfirmOpen,
    runningGC,
    setRunningGC,
    downloadingBackup,
    setDownloadingBackup,
    settings,
    setSettings,
    requireInvite,
    setRequireInvite,
    defaultMaxTools,
    setDefaultMaxTools,
    defaultMaxVersions,
    setDefaultMaxVersions,
    jobsPrivateHosts,
    setJobsPrivateHosts,
    savingSettings,
    setSavingSettings,
    invites,
    setInvites,
    newCode,
    setNewCode,
    newNote,
    setNewNote,
    newMaxUses,
    setNewMaxUses,
    creatingInvite,
    setCreatingInvite,
    togglingInviteId,
    setTogglingInviteId,
    expandedInviteIds,
    setExpandedInviteIds,
    deleteTarget,
    setDeleteTarget,
    deletingInvite,
    setDeletingInvite,
    allWorkspaces,
    setAllWorkspaces,
    users,
    setUsers,
    userDrafts,
    setUserDrafts,
    savingUserId,
    setSavingUserId,
    allTokens,
    revokeTokenTarget,
    setRevokeTokenTarget,
    revokingToken,
    handleRevokeAdminToken,
    syncUserDrafts,
    loadAll,
    refreshSystemStats,
    handleRunGC,
    handleDownloadBackup,
    handleSaveSettings,
    handleCreateInvite,
    handleCopyInviteLink,
    handleToggleInvite,
    handleDeleteInvite,
    handleSaveUserQuota,
  };
}

export type AdminPanelViewController = ReturnType<typeof useAdminPanelViewController>;
