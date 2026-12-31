import React, { Suspense, lazy } from 'react';
import { Activity, Bell, Eye, HardDrive, Inbox, KeyRound, Layers, Plus, RefreshCw, Shield, Users } from 'lucide-react';
import { SpringTabs } from './motion';
import { WorkspaceSwitcher } from './WorkspaceSwitcher';
import { useCreatorConsoleViewController } from './console/useCreatorConsoleViewController';
import type { ConsoleTab, CreatorConsoleViewProps } from './console/useCreatorConsoleViewController';
export type { ConsoleTab };
import { ConsoleAppsAndInboxSection } from './console/ConsoleAppsAndInboxSection';

const loadAdminPanelView = () => import('./AdminPanelView');
const loadWorkspaceStoragePanel = () => import('./WorkspaceStoragePanel');
const loadTokensPanel = () => import('./TokensPanel');
const TokensPanel = lazy(() =>
  loadTokensPanel().then((m) => ({ default: m.TokensPanel }))
);
const WorkspaceStoragePanel = lazy(() =>
  loadWorkspaceStoragePanel().then((m) => ({ default: m.WorkspaceStoragePanel }))
);
const loadConnectionsPanel = () => import('./ConnectionsPanel');
const loadWorkspaceSettingsView = () => import('./WorkspaceSettingsView');
const AdminPanelView = lazy(() =>
  loadAdminPanelView().then((m) => ({ default: m.AdminPanelView }))
);
const ConnectionsPanel = lazy(() =>
  loadConnectionsPanel().then((m) => ({ default: m.ConnectionsPanel }))
);
const WorkspaceSettingsView = lazy(() =>
  loadWorkspaceSettingsView().then((m) => ({ default: m.WorkspaceSettingsView }))
);

export const CreatorConsoleView: React.FC<CreatorConsoleViewProps> = (props) => {
  const ctrl = useCreatorConsoleViewController(props);
  const { user, isAdmin, workspaces, activeWorkspace, handleSelectWorkspace, onRefreshWorkspaces, onOpenPublish, overview, loading, error, setConsoleTab, loadOverview, scopedTools, activeTab } = ctrl;
  const renderWorkspaceBody = () => {
    if (loading) {
      return (
        <div className="mt-6 space-y-6">
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {[1, 2, 3, 4].map((n) => (
              <div
                key={n}
                className="h-28 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5"
              >
                <div className="h-4 w-20 rounded bg-[var(--bg-subtle)]" />
                <div className="mt-4 h-7 w-16 rounded bg-[var(--bg-subtle)]" />
              </div>
            ))}
          </div>
          <div className="h-64 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]" />
        </div>
      );
    }

    if (error || !overview) {
      return (
        <div className="mx-auto mt-8 max-w-md rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8 text-center">
          <p className="t-heading">无法加载兔贝工作台</p>
          <p className="t-body mt-2 text-[var(--ink-secondary)]">{error || '请稍后重试'}</p>
          <button
            type="button"
            onClick={() => void loadOverview()}
            className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
          >
            <RefreshCw className="h-4 w-4" /> 重新加载
          </button>
        </div>
      );
    }

    const { totals } = overview;

    if (scopedTools.length === 0 && !activeWorkspace) {
      return (
        <div className="mt-6 rounded-2xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-surface)] px-6 py-20 text-center">
          <p className="t-heading">还没有发布过微应用</p>
          <p className="t-body mt-2 text-[var(--ink-secondary)]">
            上传单个 HTML 文件或前端构建压缩包到 兔贝 ToolBay，即可获得在线数据表、访问统计、口令保护与定时通知。
          </p>
          <button
            type="button"
            onClick={onOpenPublish}
            className="t-sm mt-6 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
          >
            <Plus className="h-4 w-4" /> 发布第一个工具
          </button>
        </div>
      );
    }

    return (
      <>
        {/* 4-Card KPI Grid */}
        <section className="mt-6 grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
          <button
            type="button"
            onClick={() => ctrl.setFilter('all')}
            className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3.5 text-left transition-colors ease-studio hover:border-[var(--border-strong)] sm:p-5"
          >
            <div className="flex items-center justify-between text-[var(--ink-secondary)]">
              <span className="t-sm font-medium">
                {!ctrl.showAllWorkspacesTools && activeWorkspace ? '当前空间应用' : '可管理应用'}
              </span>
              <Layers className="h-4 w-4 text-[var(--ink-muted)]" />
            </div>
            <div className="t-display t-num mt-2">{totals.tool_count}</div>
            <div className="t-sm t-num mt-2 flex flex-wrap items-center justify-between gap-2 text-[var(--ink-muted)]">
              <span>{totals.public_count} 公开 · {totals.private_count} 直链</span>
              <span
                role="button"
                tabIndex={0}
                onClick={(e) => {
                  e.stopPropagation();
                  setConsoleTab('storage');
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    e.stopPropagation();
                    setConsoleTab('storage');
                  }
                }}
                className="font-medium text-[var(--accent)] hover:underline"
              >
                存储概览
              </span>
            </div>
          </button>

          <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3.5 sm:p-5">
            <div className="flex items-center justify-between text-[var(--ink-secondary)]">
              <span className="t-sm font-medium">近 {overview.days} 日浏览</span>
              <Eye className="h-4 w-4 text-[var(--accent)]" />
            </div>
            <div className="t-display t-num mt-2">{totals.views.toLocaleString()}</div>
            <p className="t-sm t-num mt-2 text-[var(--ink-muted)]">
              独立访客 {totals.uv.toLocaleString()} UV
            </p>
          </div>

          <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3.5 sm:p-5">
            <div className="flex items-center justify-between text-[var(--ink-secondary)]">
              <span className="t-sm font-medium">近 {overview.days} 日交互</span>
              <Activity className="h-4 w-4 text-[var(--ok)]" />
            </div>
            <div className="t-display t-num mt-2">{totals.interactions.toLocaleString()}</div>
            <p className="t-sm mt-2 text-[var(--ink-muted)]">数据写入与埋点事件</p>
          </div>

          <button
            type="button"
            disabled={totals.open_feedback <= 0}
            onClick={() => ctrl.setFilter('feedback')}
            className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3.5 text-left transition-colors ease-studio enabled:hover:border-[var(--border-strong)] disabled:cursor-default sm:p-5"
          >
            <div className="flex items-center justify-between text-[var(--ink-secondary)]">
              <span className="t-sm font-medium">待处理反馈</span>
              <Inbox
                className={`h-4 w-4 ${
                  totals.open_feedback > 0 ? 'text-[var(--warn)]' : 'text-[var(--ok)]'
                }`}
              />
            </div>
            <div className="t-display t-num mt-2">{totals.open_feedback}</div>
            <p className="t-sm mt-2 text-[var(--ink-muted)]">
              {totals.open_feedback > 0 ? '点击筛选待处理应用' : '全部反馈已处理完毕'}
            </p>
          </button>
        </section>

        <ConsoleAppsAndInboxSection ctrl={ctrl} />

      </>
    );
  };

  return (
    <main className="mx-auto max-w-[1400px] px-4 py-8 sm:px-6 sm:py-10">
      {/* Header */}
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[var(--border-hairline)] pb-6">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="t-display">
              {activeTab === 'admin' ? '管理后台' : '工作台'}
            </h1>
            {activeTab !== 'admin' && (
              <WorkspaceSwitcher
                workspaces={workspaces}
                activeWorkspace={activeWorkspace}
                onSelect={handleSelectWorkspace}
                onCreated={async () => {
                  await onRefreshWorkspaces();
                }}
                onOpenSettings={() => setConsoleTab('workspace_settings')}
              />
            )}
          </div>
          <p className="t-body mt-2 text-[var(--ink-secondary)]">
            {activeTab === 'admin'
              ? '平台登录、全局通道、配额与系统运维'
              : activeTab === 'storage'
                ? '查看空间存储占用、配额与关联资源'
                : activeTab === 'tokens'
                  ? '管理已授权设备与访问令牌'
                  : activeTab === 'connections'
                    ? '配置可复用的大模型网关、远程 MCP、外部 API 与通知通道'
                    : activeTab === 'workspace_settings'
                      ? '维护空间信息与成员角色权限'
                      : `管理空间应用、近 ${overview?.days ?? 7} 日流量与反馈`}
          </p>
        </div>
        {activeTab === 'apps' && (
          <div className="flex max-w-full flex-wrap items-center gap-2.5">
            <button
              type="button"
              onClick={() => void loadOverview()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
            >
              <RefreshCw className="h-4 w-4" /> 刷新
            </button>
          </div>
        )}
      </div>

      {/* Console Top Navigation Tabs */}
      <div className="tb-scroll-fade-x no-scrollbar mt-5 flex max-w-full items-center justify-between gap-3 pb-1">
        <SpringTabs
          layoutId="console-main-tab"
          size="sm"
          value={activeTab}
          onChange={setConsoleTab}
          onOptionHover={(v) => {
            if (v === 'admin') void loadAdminPanelView();
            else if (v === 'storage') void loadWorkspaceStoragePanel();
            else if (v === 'tokens') void loadTokensPanel();
            else if (v === 'connections') void loadConnectionsPanel();
            else if (v === 'workspace_settings') void loadWorkspaceSettingsView();
          }}
          options={[
            { value: 'apps', label: '应用', icon: <Layers className="hidden h-3.5 w-3.5 sm:block" /> },
            { value: 'storage', label: '存储', icon: <HardDrive className="hidden h-3.5 w-3.5 sm:block" /> },
            { value: 'tokens', label: '令牌', icon: <KeyRound className="hidden h-3.5 w-3.5 sm:block" /> },
            { value: 'connections', label: '连接与通知', icon: <Bell className="hidden h-3.5 w-3.5 sm:block" /> },
            {
              value: 'workspace_settings',
              label: '成员',
              icon: <Users className="hidden h-3.5 w-3.5 sm:block" />,
            },
            ...(isAdmin
              ? [
                  {
                    value: 'admin' as const,
                    label: '管理',
                    icon: <Shield className="hidden h-3.5 w-3.5 sm:block" />,
                  },
                ]
              : []),
          ]}
        />
      </div>

      {activeTab === 'admin' && isAdmin ? (
        <Suspense
          fallback={
            <div className="t-sm py-16 text-center text-[var(--ink-muted)]">
              正在加载管理后台...
            </div>
          }
        >
          <AdminPanelView />
        </Suspense>
      ) : activeTab === 'storage' ? (
        <Suspense
          fallback={
            <div className="t-sm py-16 text-center text-[var(--ink-muted)]">
              正在加载存储概览...
            </div>
          }
        >
          <WorkspaceStoragePanel
            activeWorkspace={activeWorkspace}
            onOpenTool={props.onOpenTool}
            onSwitchConsoleTab={setConsoleTab}
            onOpenPublish={onOpenPublish}
          />
        </Suspense>
      ) : activeTab === 'tokens' ? (
        <Suspense
          fallback={
            <div className="t-sm py-16 text-center text-[var(--ink-muted)]">
              正在加载令牌...
            </div>
          }
        >
          <TokensPanel activeWorkspace={activeWorkspace} workspaces={workspaces} />
        </Suspense>
      ) : activeTab === 'connections' ? (
        <Suspense
          fallback={
            <div className="t-sm py-16 text-center text-[var(--ink-muted)]">
              正在加载通知...
            </div>
          }
        >
          <ConnectionsPanel
            mode="console"
            activeWorkspace={activeWorkspace}
            workspaces={workspaces}
            isAdmin={isAdmin}
          />
        </Suspense>
      ) : activeTab === 'workspace_settings' ? (
        <Suspense
          fallback={
            <div className="t-sm py-16 text-center text-[var(--ink-muted)]">
              正在加载成员...
            </div>
          }
        >
          <WorkspaceSettingsView
            workspace={activeWorkspace}
            currentUser={user}
            isAdmin={isAdmin}
            onWorkspaceUpdated={async () => {
              await onRefreshWorkspaces();
            }}
            onWorkspaceDeleted={async () => {
              await onRefreshWorkspaces();
              setConsoleTab('apps');
            }}
          />
        </Suspense>
      ) : (
        renderWorkspaceBody()
      )}
    </main>
  );
};
