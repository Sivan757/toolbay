import React, { useCallback, useEffect, useState } from 'react';
import {
  Building2,
  ChevronDown,
  ChevronUp,
  Copy,
  Download,
  HardDrive,
  KeyRound,
  MessageSquare,
  Plus,
  RefreshCw,
  Shield,
  ShieldCheck,
  Sparkles,
  Trash2,
  User,
  Users,
} from 'lucide-react';
import { api } from '../api';
import type {
  AdminSettings,
  AdminUserProfile,
  InviteCodeItem,
  SystemHealthStats,
  WorkspaceDTO,
} from '../types';
import { AdminOIDCPanel } from './AdminOIDCPanel';
import { ConfirmDialog } from './ConfirmDialog';
import { ConnectionsPanel } from './ConnectionsPanel';
import { SpringTabs } from './motion';
import { useToast } from './Toast';

function formatDateTime(value?: string): string {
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

function formatBytes(bytes?: number): string {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '-';
  if (bytes === 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function formatVersion(version?: string): string {
  if (!version) return '-';
  return version.startsWith('v') ? version : `v${version}`;
}

interface UserDraft {
  max_tools: string;
  max_versions: string;
  can_invite: boolean;
}

type AdminSectionTab = 'overview' | 'oidc' | 'connections' | 'workspaces_users';

export const AdminPanelView: React.FC = () => {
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

  // Section 1: Settings
  const [settings, setSettings] = useState<AdminSettings | null>(null);
  const [requireInvite, setRequireInvite] = useState(false);
  const [defaultMaxTools, setDefaultMaxTools] = useState('10');
  const [defaultMaxVersions, setDefaultMaxVersions] = useState('10');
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
      const [settingsRes, invitesRes, usersRes, systemRes, wsRes] = await Promise.all([
        api.getAdminSettings(),
        api.listAdminInvites(),
        api.listAdminUsers(),
        api.getAdminSystem().catch(() => null),
        api.listWorkspaces(true).catch(() => ({ items: [] as WorkspaceDTO[] })),
      ]);
      setSettings(settingsRes);
      setRequireInvite(settingsRes.require_invite);
      setDefaultMaxTools(String(settingsRes.default_max_tools));
      setDefaultMaxVersions(String(settingsRes.default_max_versions));
      setInvites(invitesRes.items || []);
      const userItems = usersRes.items || [];
      setUsers(userItems);
      syncUserDrafts(userItems);
      setSystemStats(systemRes);
      setAllWorkspaces(wsRes.items || []);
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

  const handleRunGC = async () => {
    setRunningGC(true);
    try {
      const res = await api.runAdminGC();
      setGcConfirmOpen(false);
      notify(
        `清理完成：扫描 ${res.scanned ?? 0} 个对象，清理 ${res.deleted ?? 0} 个孤立对象，释放 ${formatBytes(res.reclaimed_bytes)}`,
        'success'
      );
      const next = await api.getAdminSystem().catch(() => null);
      if (next) setSystemStats(next);
    } catch (err) {
      notify(err instanceof Error ? err.message : '清理孤立存储失败', 'error');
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
      const updated = await api.updateAdminSettings({
        require_invite: requireInvite,
        default_max_tools: Math.trunc(parsedMaxTools),
        default_max_versions: Math.trunc(parsedMaxVersions),
      });
      setSettings(updated);
      setRequireInvite(updated.require_invite);
      setDefaultMaxTools(String(updated.default_max_tools));
      setDefaultMaxVersions(String(updated.default_max_versions));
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

  if (loading) {
    return (
      <div className="mt-6 space-y-6">
        {[1, 2, 3].map((n) => (
          <div
            key={n}
            className="h-44 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6"
          >
            <div className="h-5 w-44 rounded bg-[var(--bg-subtle)]" />
            <div className="mt-4 h-4 w-72 max-w-full rounded bg-[var(--bg-subtle)]" />
          </div>
        ))}
      </div>
    );
  }

  if (error) {
    return (
      <div className="mt-6 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8 text-center">
        <p className="t-heading">无法加载平台管理数据</p>
        <p className="t-body mt-2 text-[var(--ink-secondary)]">{error}</p>
        <button
          type="button"
          onClick={() => void loadAll()}
          className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
        >
          <RefreshCw className="h-4 w-4" /> 重试加载
        </button>
      </div>
    );
  }

  return (
    <div className="mt-6 space-y-6">
      {/* Platform Admin Sub-navigation */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="max-w-full overflow-x-auto">
          <SpringTabs
            layoutId="admin-section-tabs"
            size="sm"
            value={sectionTab}
            onChange={setSectionTab}
            options={[
              { value: 'overview', label: '运维与准入', icon: <HardDrive className="h-3.5 w-3.5" /> },
              { value: 'oidc', label: 'OIDC / SSO 登录', icon: <KeyRound className="h-3.5 w-3.5" /> },
              {
                value: 'connections',
                label: '平台通知通道',
                icon: <MessageSquare className="h-3.5 w-3.5" />,
              },
              {
                value: 'workspaces_users',
                label: `空间 (${allWorkspaces.length}) 与用户 (${users.length})`,
                icon: <Users className="h-3.5 w-3.5" />,
              },
            ]}
          />
        </div>
      </div>

      {sectionTab === 'oidc' && <AdminOIDCPanel />}

      {sectionTab === 'connections' && (
        <ConnectionsPanel mode="platform_admin" isAdmin />
      )}

      {sectionTab === 'overview' && (
        <>
      {/* Section 0: System Storage & Maintenance */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <HardDrive className="h-4 w-4 text-[var(--ink-secondary)]" />
              <span>系统存储与维护</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              查看平台运行状态与存储空间占用，并执行孤立资源清理或数据库备份下载
            </p>
          </div>
          <button
            type="button"
            disabled={refreshingSystem}
            onClick={() => void refreshSystemStats()}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshingSystem ? 'animate-spin' : ''}`} />
            {refreshingSystem ? '刷新中...' : '刷新状态'}
          </button>
        </div>

        {systemStats ? (
          <div className="mt-5 space-y-4">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <div className="t-sm text-[var(--ink-secondary)]">系统版本</div>
                <div className="t-body t-mono mt-1 font-semibold text-[var(--ink-primary)]">
                  {formatVersion(systemStats.version)}
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <div className="t-sm text-[var(--ink-secondary)]">数据库大小</div>
                <div className="t-body t-num mt-1 font-semibold text-[var(--ink-primary)]">
                  {formatBytes(systemStats.database_bytes)}
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <div className="t-sm text-[var(--ink-secondary)]">静态资源存储</div>
                <div className="t-body t-num mt-1 font-semibold text-[var(--ink-primary)]">
                  {systemStats.cas_blob_count ?? 0} 个 · {formatBytes(systemStats.cas_total_bytes)}
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <div className="t-sm text-[var(--ink-secondary)]">待写入访问队列</div>
                <div className="t-body t-num mt-1 font-semibold text-[var(--ink-primary)]">
                  {systemStats.pending_analytics_count ?? 0} 条
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <div className="t-sm text-[var(--ink-secondary)]">工具与版本统计</div>
                <div className="t-body t-num mt-1 font-semibold text-[var(--ink-primary)]">
                  {systemStats.tool_count ?? 0} 个应用 · {systemStats.version_count ?? 0} 个版本
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
              <div className="t-sm t-num text-[var(--ink-muted)]">
                {systemStats.last_gc?.ran_at
                  ? `最近存储清理时间：${formatDateTime(systemStats.last_gc.ran_at)}`
                  : '最近存储清理时间：暂无记录'}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={runningGC}
                  onClick={() => setGcConfirmOpen(true)}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                >
                  <Sparkles className="h-4 w-4 text-[var(--coral)]" />
                  {runningGC ? '清理中...' : '清理孤立存储'}
                </button>

                <button
                  type="button"
                  disabled={downloadingBackup}
                  onClick={() => void handleDownloadBackup()}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
                >
                  <Download className="h-4 w-4" />
                  {downloadingBackup ? '正在准备备份...' : '下载数据库备份'}
                </button>
              </div>
            </div>
          </div>
        ) : (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-dashed border-[var(--border-strong)] px-4 py-6">
            <p className="t-sm text-[var(--ink-secondary)]">暂未获取到系统存储统计信息</p>
            <button
              type="button"
              onClick={() => void refreshSystemStats()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)]"
            >
              <RefreshCw className="h-3.5 w-3.5" /> 重新获取
            </button>
          </div>
        )}
      </section>

      {/* Section 1: Access & Default Quotas */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading">准入与默认配额设置</h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              控制全站新用户注册准入策略，以及未单独覆盖用户的默认应用与版本配额
            </p>
          </div>
          {settings?.turnstile_enabled ? (
            <span className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--ok)]/25 bg-[var(--ok)]/8 px-3 py-1.5 font-medium text-[var(--ok)]">
              <ShieldCheck className="h-4 w-4 shrink-0" />
              Cloudflare Turnstile 人机验证已启用
            </span>
          ) : (
            <span className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent)]/25 bg-[var(--accent-soft)] px-3 py-1.5 font-medium text-[var(--accent)]">
              <Shield className="h-4 w-4 shrink-0" />
              自托管 PoW 防刷运行中
            </span>
          )}
        </div>

        <form onSubmit={handleSaveSettings} className="mt-5 space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3.5">
            <div className="min-w-0">
              <div className="t-body font-medium text-[var(--ink-primary)]">仅允许凭邀请码注册</div>
              <p className="t-sm text-[var(--ink-secondary)]">
                开启后，新用户必须输入有效且未耗尽次数的邀请码才能完成注册
              </p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={requireInvite}
              onClick={() => setRequireInvite((v) => !v)}
              className={`relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors ease-studio ${
                requireInvite
                  ? 'border-[var(--accent)] bg-[var(--accent)]'
                  : 'border-[var(--border-strong)] bg-[var(--bg-subtle)]'
              }`}
            >
              <span
                className={`inline-block h-4 w-4 transform rounded-full bg-white shadow-sm transition-transform ease-studio ${
                  requireInvite ? 'translate-x-6' : 'translate-x-1'
                }`}
              />
            </button>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                默认单人应用上限
              </label>
              <input
                type="number"
                min={-1}
                step={1}
                value={defaultMaxTools}
                onChange={(e) => setDefaultMaxTools(e.target.value)}
                className="t-body t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
              <p className="t-sm mt-1 text-[var(--ink-muted)]">设为 -1 表示默认不限制应用数量</p>
            </div>

            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                默认单应用保留版本数
              </label>
              <input
                type="number"
                min={-1}
                step={1}
                value={defaultMaxVersions}
                onChange={(e) => setDefaultMaxVersions(e.target.value)}
                className="t-body t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
              <p className="t-sm mt-1 text-[var(--ink-muted)]">
                超出后自动清理最旧的非线上版本（-1 表示不限）
              </p>
            </div>
          </div>

          <div className="flex items-center justify-end">
            <button
              type="submit"
              disabled={savingSettings}
              className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
            >
              {savingSettings ? '保存中...' : '保存平台设置'}
            </button>
          </div>
        </form>
      </section>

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
                  <div className="flex flex-wrap items-start justify-between gap-3">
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
      )}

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

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除邀请码"
        description={
          deleteTarget
            ? `确定要永久删除邀请码 ${deleteTarget.code} 吗？已通过该邀请码注册的用户账号不受影响。`
            : ''
        }
        confirmLabel="确认删除"
        danger
        loading={deletingInvite}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void handleDeleteInvite()}
      />

      <ConfirmDialog
        open={gcConfirmOpen}
        title="清理孤立存储"
        description="将扫描并清理不再被任何应用版本引用的静态资源对象，以释放磁盘空间。当前在线应用与历史版本文件均不受影响，是否继续？"
        confirmLabel="确认清理"
        loading={runningGC}
        onCancel={() => setGcConfirmOpen(false)}
        onConfirm={() => void handleRunGC()}
      />
    </div>
  );
};
