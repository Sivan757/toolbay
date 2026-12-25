import React from 'react';
import { ArrowUpRight, Download, HardDrive, KeyRound, MessageSquare, RefreshCw, Shield, ShieldCheck, Sparkles, Users } from 'lucide-react';
import { AdminOIDCPanel } from './AdminOIDCPanel';
import { ConfirmDialog } from './ConfirmDialog';
import { ConnectionsPanel } from './ConnectionsPanel';
import { SpringTabs } from './motion';
import { useAdminPanelViewController } from './admin/useAdminPanelViewController';
import { formatBytes, formatDateTime, formatVersion } from './admin/useAdminPanelViewController';
import { AdminInviteCodesSection } from './admin/AdminInviteCodesSection';
import { AdminRuntimeTelemetrySection } from './admin/AdminRuntimeTelemetrySection';
import { AdminWorkspacesUsersSection } from './admin/AdminWorkspacesUsersSection';

export const AdminPanelView: React.FC = () => {
  const ctrl = useAdminPanelViewController();
  const { sectionTab, setSectionTab, loading, error, systemStats, refreshingSystem, gcConfirmOpen, setGcConfirmOpen, runningGC, downloadingBackup, settings, requireInvite, setRequireInvite, defaultMaxTools, setDefaultMaxTools, defaultMaxVersions, setDefaultMaxVersions, jobsPrivateHosts, setJobsPrivateHosts, savingSettings, deleteTarget, setDeleteTarget, deletingInvite, allWorkspaces, users, loadAll, refreshSystemStats, handleRunGC, handleDownloadBackup, handleSaveSettings, handleDeleteInvite } = ctrl;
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
              { value: 'overview', label: '运维', icon: <HardDrive className="h-3.5 w-3.5" /> },
              { value: 'oidc', label: '登录', icon: <KeyRound className="h-3.5 w-3.5" /> },
              {
                value: 'connections',
                label: '连接与通知',
                icon: <MessageSquare className="h-3.5 w-3.5" />,
              },
              {
                value: 'workspaces_users',
                label: `空间与用户 (${allWorkspaces.length}/${users.length})`,
                icon: <Users className="h-3.5 w-3.5" />,
              },
            ]}
          />
        </div>
        <a
          href="/_/"
          target="_blank"
          rel="noreferrer"
          className="t-sm inline-flex shrink-0 items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
        >
          高级数据 <ArrowUpRight className="h-3.5 w-3.5" />
        </a>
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
              查看平台运行状态与存储空间占用，并执行冗余文件清理或数据库备份下载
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
                  {runningGC ? '清理中...' : '清理冗余文件'}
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

      {/* Section 0.5: Runtime Profile & Telemetry (Phase 2) */}
      <AdminRuntimeTelemetrySection ctrl={ctrl} />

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
              内置人机验证运行中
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

          <div>
            <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
              <label className="t-sm block font-medium text-[var(--ink-primary)]">
                平台内网主机允许池（Platform Private Host Allowlist Pool）
              </label>
              <span
                className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                  (settings?.runtime_profile || 'strict') === 'intranet'
                    ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                    : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                }`}
              >
                当前运行策略：{settings?.runtime_profile || 'strict'}
              </span>
            </div>
            <input
              type="text"
              value={jobsPrivateHosts}
              onChange={(e) => setJobsPrivateHosts(e.target.value)}
              placeholder="例如：gitlab.internal, jira.corp.local, llm.internal（逗号分隔）"
              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
            <p className="t-sm mt-1 text-[var(--ink-muted)]">
              此列表作为平台级可授权内网主机池；具体工作空间需在「空间与用户」中勾选授权子集后方可访问（云元数据 169.254.0.0/16 与本机回环永远硬封禁）。
            </p>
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

      <AdminInviteCodesSection ctrl={ctrl} />

        </>
      )}

      <AdminWorkspacesUsersSection ctrl={ctrl} />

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
        title="清理冗余文件"
        description="将扫描并清理不再被任何应用版本引用的历史文件，以释放磁盘空间。当前在线应用与历史版本均不受影响，是否继续？"
        confirmLabel="确认清理"
        loading={runningGC}
        onCancel={() => setGcConfirmOpen(false)}
        onConfirm={() => void handleRunGC()}
      />
    </div>
  );
};
