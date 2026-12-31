import React, { Suspense, lazy, useEffect, useMemo, useState } from 'react';
import {
  ChevronDown,
  ExternalLink,
  Monitor,
  Plus,
  RefreshCw,
  Smartphone,
} from 'lucide-react';

import { SpringTabs } from './motion';
import type { ToolLifecycleStatus } from '../types';
import { CaptureThumbnailButton } from './workspace/CaptureThumbnailButton';
import {
  ToolWorkspaceMobileDrawer,
  ToolWorkspaceSidebar,
  buildWorkspaceNavGroups,
  findActiveWorkspaceNavItem,
  isAdvancedWorkspaceNavItem,
  type WorkspaceNavItem,
  type WorkspaceNavItemId,
} from './workspace/ToolWorkspaceSidebar';
import { useToolWorkspaceController } from './workspace/useToolWorkspaceController';
import type { ToolWorkspaceProps } from './workspace/useToolWorkspaceController';

const SIDEBAR_COLLAPSE_KEY = 'toolbay_ws_sidebar_collapsed';
const SIDEBAR_ADVANCED_KEY = 'toolbay_ws_sidebar_adv_open';

const loadAppAPIPanel = () => import('./AppAPIPanel');
const loadDataWorkspace = () => import('./DataWorkspace');
const loadSharePopover = () => import('./SharePopover');
const loadToolAnalyticsPanel = () => import('./ToolAnalyticsPanel');
const loadToolFeedbackPanel = () => import('./ToolFeedbackPanel');
const loadToolNotificationsPanel = () => import('./ToolNotificationsPanel');
const loadToolJobsPanel = () => import('./ToolJobsPanel');
const loadToolFunctionsPanel = () => import('./ToolFunctionsPanel');
const loadToolWorkflowsPanel = () => import('./ToolWorkflowsPanel');
const loadToolVersionsPanel = () => import('./ToolVersionsPanel');
const loadToolSettingsPanel = () => import('./ToolSettingsPanel');
const loadLiveSplitSourceEditor = () => import('./workspace/LiveSplitSourceEditor');

const AppAPIPanel = lazy(() =>
  loadAppAPIPanel().then((m) => ({ default: m.AppAPIPanel }))
);
const DataWorkspace = lazy(() =>
  loadDataWorkspace().then((m) => ({ default: m.DataWorkspace }))
);
const SharePopover = lazy(() =>
  loadSharePopover().then((m) => ({ default: m.SharePopover }))
);
const ToolAnalyticsPanel = lazy(() =>
  loadToolAnalyticsPanel().then((m) => ({ default: m.ToolAnalyticsPanel }))
);
const ToolFeedbackPanel = lazy(() =>
  loadToolFeedbackPanel().then((m) => ({ default: m.ToolFeedbackPanel }))
);
const ToolNotificationsPanel = lazy(() =>
  loadToolNotificationsPanel().then((m) => ({ default: m.ToolNotificationsPanel }))
);
const ToolJobsPanel = lazy(() =>
  loadToolJobsPanel().then((m) => ({ default: m.ToolJobsPanel }))
);
const ToolFunctionsPanel = lazy(() =>
  loadToolFunctionsPanel().then((m) => ({ default: m.ToolFunctionsPanel }))
);
const ToolWorkflowsPanel = lazy(() =>
  loadToolWorkflowsPanel().then((m) => ({ default: m.ToolWorkflowsPanel }))
);
const ToolVersionsPanel = lazy(() =>
  loadToolVersionsPanel().then((m) => ({ default: m.ToolVersionsPanel }))
);
const ToolSettingsPanel = lazy(() =>
  loadToolSettingsPanel().then((m) => ({ default: m.ToolSettingsPanel }))
);
const LiveSplitSourceEditor = lazy(() =>
  loadLiveSplitSourceEditor().then((m) => ({ default: m.LiveSplitSourceEditor }))
);

const PanelSuspenseFallback: React.FC<{ label?: string }> = ({ label = '正在加载模块...' }) => (
  <div className="t-sm py-16 text-center text-[var(--ink-muted)]">{label}</div>
);

export const ToolWorkspace: React.FC<ToolWorkspaceProps> = (props) => {
  const ctrl = useToolWorkspaceController(props);
  const [sourceSplitMode, setSourceSplitMode] = useState(false);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => {
    try {
      return window.localStorage.getItem(SIDEBAR_COLLAPSE_KEY) === '1';
    } catch {
      return false;
    }
  });
  const [advancedOpen, setAdvancedOpen] = useState<boolean>(() => {
    try {
      const saved = window.localStorage.getItem(SIDEBAR_ADVANCED_KEY);
      if (saved === '1') return true;
      if (saved === '0') return false;
    } catch {
      // ignore storage errors
    }
    return Boolean(props.isAdmin);
  });

  useEffect(() => {
    try {
      window.localStorage.setItem(SIDEBAR_COLLAPSE_KEY, sidebarCollapsed ? '1' : '0');
    } catch {
      // ignore storage errors
    }
  }, [sidebarCollapsed]);

  const toggleAdvanced = () => {
    setAdvancedOpen((prev) => {
      const next = !prev;
      try {
        window.localStorage.setItem(SIDEBAR_ADVANCED_KEY, next ? '1' : '0');
      } catch {
        // ignore storage errors
      }
      return next;
    });
  };

  const {
    slug,
    config,
    isAdmin,
    onBack,
    onOpenPublishModal,
    onOpenConsoleConnections,
    onDeleted,
    tab,
    setTab,
    tool,
    setTool,
    versions,
    previewVersion,
    setPreviewVersion,
    feedbackVersionFilter,
    setFeedbackVersionFilter,
    openFeedbackCount,
    setOpenFeedbackCount,
    viewport,
    setViewport,
    iframeKey,
    setIframeKey,
    loading,
    error,
    downloadingVersion,
    canManage,
    liveUrl,
    viewingHistorical,
    pinnedUrl,
    previewUrl,
    previewIframeRef,
    thumbCapture,
    handleActivate,
    handleDownloadVersion,
  } = ctrl;

  const activeNavIdEarly: WorkspaceNavItemId =
    tab === 'preview' ? (sourceSplitMode ? 'source' : 'preview') : tab;

  useEffect(() => {
    if (isAdvancedWorkspaceNavItem(activeNavIdEarly)) {
      setAdvancedOpen(true);
    }
  }, [activeNavIdEarly]);

  const navGroups = useMemo(() => {
    if (!tool) return [];
    return buildWorkspaceNavGroups({
      versionsCount: versions.length,
      openFeedbackCount,
      tool,
    });
  }, [tool, versions.length, openFeedbackCount]);

  if (loading) {
    return (
      <div className="t-body py-24 text-center text-[var(--ink-muted)]">正在打开工作台...</div>
    );
  }

  if (error || !tool) {
    return (
      <div className="mx-auto my-16 max-w-md rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8 text-center">
        <p className="t-heading">无法打开此工具</p>
        <p className="t-body mt-2 text-[var(--ink-secondary)]">{error || '未找到记录'}</p>
        <button
          type="button"
          onClick={onBack}
          className="t-sm mt-5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
        >
          返回工具广场
        </button>
      </div>
    );
  }

  const lifecycleStatus: ToolLifecycleStatus = tool.lifecycle_status || 'active';
  const sunsetDate = tool.sunset_at ? tool.sunset_at.slice(0, 10) : '';
  const activeNavId: WorkspaceNavItemId = activeNavIdEarly;
  const activeNavItem = findActiveWorkspaceNavItem(navGroups, activeNavId);

  const handleSelectNav = (item: WorkspaceNavItem) => {
    if (item.id === 'source') {
      void loadLiveSplitSourceEditor();
      setTab('preview');
      setSourceSplitMode(true);
    } else {
      setSourceSplitMode(false);
      setTab(item.tab);
    }
  };

  const handleHoverNav = (itemId: WorkspaceNavItemId) => {
    if (itemId === 'source') void loadLiveSplitSourceEditor();
    else if (itemId === 'versions') void loadToolVersionsPanel();
    else if (itemId === 'data') void loadDataWorkspace();
    else if (itemId === 'analytics') void loadToolAnalyticsPanel();
    else if (itemId === 'feedback') void loadToolFeedbackPanel();
    else if (itemId === 'api') void loadAppAPIPanel();
    else if (itemId === 'functions') void loadToolFunctionsPanel();
    else if (itemId === 'workflows') void loadToolWorkflowsPanel();
    else if (itemId === 'notifications') void loadToolNotificationsPanel();
    else if (itemId === 'jobs') void loadToolJobsPanel();
    else if (itemId === 'settings') void loadToolSettingsPanel();
  };

  const showPreviewControls = tab === 'preview' && !sourceSplitMode;

  return (
    <div className="flex min-h-[calc(100vh-56px)] bg-[var(--bg-canvas)]">
      {canManage && (
        <ToolWorkspaceSidebar
          groups={navGroups}
          activeId={activeNavId}
          collapsed={sidebarCollapsed}
          advancedOpen={advancedOpen}
          onToggleAdvanced={toggleAdvanced}
          onToggleCollapse={() => setSidebarCollapsed((v) => !v)}
          onSelect={handleSelectNav}
          onHoverItem={handleHoverNav}
        />
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Single Compact Context Bar (48px) */}
        <div className="sticky top-14 z-20 border-b border-[var(--border-hairline)] bg-[var(--bg-surface)]">
          <div className="flex h-12 items-center justify-between gap-2 px-3 sm:px-5">
            <div className="flex min-w-0 items-center gap-2">
              {canManage ? (
                <>
                  <button
                    type="button"
                    onClick={() => setMobileNavOpen(true)}
                    aria-label="切换工作台模块"
                    className="t-sm inline-flex min-w-0 items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] lg:hidden"
                  >
                    {activeNavItem.icon}
                    <span className="max-w-[116px] truncate">{activeNavItem.label}</span>
                    <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[var(--ink-muted)]" />
                  </button>

                  <span className="t-sm hidden shrink-0 items-center gap-1.5 font-semibold text-[var(--ink-primary)] lg:inline-flex">
                    {activeNavItem.icon}
                    <span>{activeNavItem.label}</span>
                  </span>

                  <span className="t-sm t-num hidden shrink-0 rounded-md bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[var(--ink-secondary)] sm:inline-flex">
                    v{tool.active_version}
                  </span>
                </>
              ) : (
                <span className="t-sm t-num rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                  v{tool.active_version}
                </span>
              )}

              {canManage && versions.length > 1 && showPreviewControls && (
                <select
                  aria-label="选择预览版本"
                  value={previewVersion}
                  onChange={(e) => {
                    setPreviewVersion(Number(e.target.value));
                    setIframeKey((k) => k + 1);
                  }}
                  className="t-sm t-num hidden rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-1 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none sm:inline-flex"
                >
                  {versions.map((v) => (
                    <option key={v.id} value={v.version}>
                      v{v.version}
                      {v.is_active ? ' (线上)' : ''}
                    </option>
                  ))}
                </select>
              )}
            </div>

            <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
              {showPreviewControls && (
                <>
                  <div className="hidden sm:block">
                    <SpringTabs
                      layoutId="viewport-tab"
                      size="sm"
                      value={viewport}
                      onChange={setViewport}
                      options={[
                        { value: 'desktop', label: '', icon: <Monitor className="h-4 w-4" />, ariaLabel: '桌面视图' },
                        { value: 'mobile', label: '', icon: <Smartphone className="h-4 w-4" />, ariaLabel: '手机视图' },
                      ]}
                    />
                  </div>
                  <button
                    type="button"
                    onClick={() => setIframeKey((k) => k + 1)}
                    aria-label="刷新预览"
                    title="刷新预览"
                    className="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-1.5 text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                  >
                    <RefreshCw className="h-4 w-4" />
                  </button>
                  <a
                    href={liveUrl}
                    target="_blank"
                    rel="noreferrer"
                    aria-label="在新窗口打开应用"
                    title="在新窗口打开应用"
                    className="hidden rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-1.5 text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] sm:inline-flex"
                  >
                    <ExternalLink className="h-4 w-4" />
                  </a>
                  {canManage && !viewingHistorical && !tool.has_passcode && (
                    <span className="hidden md:inline-flex">
                      <CaptureThumbnailButton
                        status={thumbCapture.status}
                        onClick={thumbCapture.captureNow}
                      />
                    </span>
                  )}
                </>
              )}

              <Suspense
                fallback={
                  <span className="t-sm inline-flex items-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-muted)]">
                    分享
                  </span>
                }
              >
                <SharePopover
                  liveUrl={liveUrl}
                  pinnedUrl={pinnedUrl}
                  pinnedVersion={viewingHistorical ? previewVersion : undefined}
                  toolName={tool.name}
                  description={tool.description}
                  hasPasscode={tool.has_passcode}
                />
              </Suspense>

              {canManage && (
                <button
                  type="button"
                  data-spark="true"
                  onClick={() => onOpenPublishModal(tool)}
                  className="t-sm inline-flex items-center gap-1 whitespace-nowrap rounded-lg bg-[var(--ink-primary)] px-2.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 sm:px-3.5"
                >
                  <Plus className="h-4 w-4" />
                  <span className="hidden sm:inline">更新版本</span>
                  <span className="sm:hidden">更新</span>
                </button>
              )}
            </div>
          </div>

          {tab === 'preview' && viewingHistorical && (
            <div className="border-t border-[var(--border-hairline)] bg-[var(--accent-soft)] px-4 py-2 sm:px-5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="t-sm text-[var(--ink-primary)]">
                  当前正在预览历史版本 v{previewVersion}，访客打开链接默认看到的是当前线上版本 v{tool.active_version}。
                </span>
                {canManage && (
                  <button
                    type="button"
                    onClick={() => void handleActivate(previewVersion)}
                    className="t-sm font-medium text-[var(--accent)] hover:underline"
                  >
                    将 v{previewVersion} 设为线上版本
                  </button>
                )}
              </div>
            </div>
          )}

          {lifecycleStatus !== 'active' && (
            <div className="border-t border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-2 sm:px-5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="t-sm text-[var(--ink-secondary)]">
                  {lifecycleStatus === 'archived'
                    ? '当前应用已转为只读归档模式：线上数据写入已锁定，仍可正常浏览与导出备份。'
                    : lifecycleStatus === 'sunsetting'
                      ? `当前应用已计划下线${sunsetDate ? `（预计 ${sunsetDate} 停用）` : ''}：访客可查看公告并导出数据。`
                      : '当前应用已下线，访客将无法继续访问。'}
                </span>
                {canManage && tab !== 'settings' && (
                  <button
                    type="button"
                    onClick={() => {
                      setSourceSplitMode(false);
                      setTab('settings');
                    }}
                    className="t-sm font-medium text-[var(--accent)] hover:underline"
                  >
                    前往状态设置
                  </button>
                )}
              </div>
            </div>
          )}
        </div>

        {/* Main Content Canvas */}
        <div className="min-w-0 flex-1">
          {tab === 'preview' && sourceSplitMode && canManage && (
            <Suspense fallback={<PanelSuspenseFallback label="正在加载在线源码分屏编辑器..." />}>
              <LiveSplitSourceEditor
                slug={slug}
                tool={tool}
                baseVersion={previewVersion || tool.active_version}
                previewUrl={previewUrl}
                iframeKey={iframeKey}
                onRefreshPreview={() => setIframeKey((k) => k + 1)}
                onPublished={(nextTool) => {
                  setTool(nextTool);
                  setPreviewVersion(nextTool.active_version);
                  setIframeKey((k) => k + 1);
                  void ctrl.loadTool();
                }}
              />
            </Suspense>
          )}

          {tab === 'preview' && (!sourceSplitMode || !canManage) && (
            <div
              key="tab-preview"
              className={`tb-animate-slide-up ${
                viewport === 'mobile'
                  ? 'flex justify-center bg-[var(--bg-subtle)] px-4 py-8'
                  : 'bg-[var(--bg-surface)]'
              }`}
            >
              <iframe
                ref={previewIframeRef}
                key={`${previewUrl}-${iframeKey}`}
                src={previewUrl}
                title={tool.name}
                onLoad={thumbCapture.handleIframeLoad}
                sandbox="allow-scripts allow-forms allow-downloads allow-popups allow-modals"
                className={
                  viewport === 'mobile'
                    ? 'h-[720px] w-[390px] rounded-2xl border border-[var(--border-hairline)] bg-white shadow-xl'
                    : 'h-[calc(100vh-104px)] w-full border-0 bg-white'
                }
              />
            </div>
          )}

          {tab === 'analytics' && canManage && (
            <div key="tab-analytics" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载统计分析..." />}>
                <ToolAnalyticsPanel
                  slug={slug}
                  onSelectVersionFeedback={(ver) => {
                    setFeedbackVersionFilter(ver);
                    setTab('feedback');
                  }}
                />
              </Suspense>
            </div>
          )}

          {tab === 'feedback' && canManage && (
            <div key="tab-feedback" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载反馈面板..." />}>
                <ToolFeedbackPanel
                  slug={slug}
                  toolName={tool.name}
                  versions={versions}
                  initialVersion={feedbackVersionFilter}
                  onOpenCountChange={setOpenFeedbackCount}
                />
              </Suspense>
            </div>
          )}

          {tab === 'data' && canManage && (
            <div key="tab-data" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载在线数据表..." />}>
                <DataWorkspace
                  slug={slug}
                  tableAcl={tool.table_acl}
                  onToolUpdated={(nextTool) => setTool(nextTool)}
                />
              </Suspense>
            </div>
          )}

          {tab === 'api' && canManage && (
            <div key="tab-api" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载 AI 与接口..." />}>
                <AppAPIPanel
                  slug={slug}
                  toolName={tool.name}
                  onOpenFunctions={() => setTab('functions')}
                  onOpenNotifications={() => setTab('notifications')}
                  onSpecUpdated={(spec) =>
                    setTool((prev) =>
                      prev
                        ? {
                            ...prev,
                            has_api_spec: Boolean(spec && spec.actions?.length > 0),
                            api_action_count: spec?.actions?.length || 0,
                          }
                        : prev
                    )
                  }
                />
              </Suspense>
            </div>
          )}

          {tab === 'functions' && canManage && (
            <div key="tab-functions" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载请求函数..." />}>
                <ToolFunctionsPanel
                  slug={slug}
                  tool={tool}
                  config={config}
                  onOpenConnections={onOpenConsoleConnections}
                />
              </Suspense>
            </div>
          )}

          {tab === 'workflows' && canManage && (
            <div key="tab-workflows" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载轻工作流..." />}>
                <ToolWorkflowsPanel
                  slug={slug}
                  tool={tool}
                  onOpenConnections={onOpenConsoleConnections}
                />
              </Suspense>
            </div>
          )}

          {tab === 'notifications' && canManage && (
            <div key="tab-notifications" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载通知与定时规则..." />}>
                <ToolNotificationsPanel
                  slug={slug}
                  tool={tool}
                  config={config}
                  onOpenConnections={onOpenConsoleConnections}
                />
              </Suspense>
            </div>
          )}

          {tab === 'jobs' && canManage && (
            <div key="tab-jobs" className="tb-animate-slide-up">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载定时脚本..." />}>
                <ToolJobsPanel
                  slug={slug}
                  tool={tool}
                  onOpenNotifications={() => setTab('notifications')}
                />
              </Suspense>
            </div>
          )}

          {tab === 'versions' && canManage && (
            <div key="tab-versions">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载版本历史..." />}>
                <ToolVersionsPanel
                  versions={versions}
                  onPublishNewVersion={() => onOpenPublishModal(tool)}
                  onPreviewVersion={(ver) => {
                    setPreviewVersion(ver);
                    setSourceSplitMode(false);
                    setTab('preview');
                    setIframeKey((k) => k + 1);
                  }}
                  onActivateVersion={(ver) => void handleActivate(ver)}
                  onOpenFeedbackForVersion={(ver) => {
                    setFeedbackVersionFilter(ver);
                    setTab('feedback');
                  }}
                  onDownloadVersion={(ver) => void handleDownloadVersion(ver)}
                  downloadingVersion={downloadingVersion}
                />
              </Suspense>
            </div>
          )}

          {tab === 'settings' && canManage && (
            <div key="tab-settings">
              <Suspense fallback={<PanelSuspenseFallback label="正在加载应用设置..." />}>
                <ToolSettingsPanel
                  slug={slug}
                  tool={tool}
                  isAdmin={isAdmin}
                  onToolUpdated={(nextTool, refreshPreview) => {
                    setTool(nextTool);
                    if (refreshPreview) {
                      setIframeKey((k) => k + 1);
                    }
                  }}
                  onOpenPreview={() => {
                    setPreviewVersion(tool.active_version);
                    setSourceSplitMode(false);
                    setTab('preview');
                  }}
                  onDeleted={onDeleted}
                />
              </Suspense>
            </div>
          )}
        </div>
      </div>

      {canManage && (
        <ToolWorkspaceMobileDrawer
          open={mobileNavOpen}
          onClose={() => setMobileNavOpen(false)}
          toolName={tool.name}
          groups={navGroups}
          activeId={activeNavId}
          advancedOpen={advancedOpen}
          onToggleAdvanced={toggleAdvanced}
          onSelect={handleSelectNav}
        />
      )}
    </div>
  );
};
