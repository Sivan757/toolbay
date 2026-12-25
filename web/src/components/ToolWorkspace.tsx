import React, { Suspense, lazy, useState } from 'react';
import { BarChart3, Bell, Bot, Code2, Eye, GitBranch, MessageSquare, Monitor, Plus, RefreshCw, Smartphone, Terminal, Workflow, Zap } from 'lucide-react';

import { SpringTabs } from './motion';
import type { ToolLifecycleStatus } from '../types';
import { CaptureThumbnailButton } from './workspace/CaptureThumbnailButton';
import { useToolWorkspaceController } from './workspace/useToolWorkspaceController';
import type { ToolWorkspaceProps, WorkspacePillar } from './workspace/useToolWorkspaceController';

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
    activePillar,
    selectPillar,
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

  const prefetchPillar = (pillar: WorkspacePillar) => {
    if (pillar === 'delivery') void loadToolVersionsPanel();
    else if (pillar === 'data') void loadDataWorkspace();
    else if (pillar === 'insights') {
      void loadToolAnalyticsPanel();
      void loadToolFeedbackPanel();
    } else if (pillar === 'automation') {
      void loadAppAPIPanel();
      void loadToolFunctionsPanel();
      void loadToolWorkflowsPanel();
      void loadToolNotificationsPanel();
      void loadToolJobsPanel();
    } else if (pillar === 'settings') {
      void loadToolSettingsPanel();
    }
  };

  return (
    <div className="min-h-[calc(100vh-56px)] bg-[var(--bg-canvas)]">
      {/* Top 5-Pillar Studio Bar */}
      <div className="border-b border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-2.5 px-4 py-2 sm:px-6">
          <div className="flex min-w-0 items-center gap-2.5">
            {canManage ? (
              <div className="no-scrollbar max-w-full overflow-x-auto">
                <SpringTabs
                  layoutId="workspace-pillar"
                  size="sm"
                  value={activePillar}
                  onChange={selectPillar}
                  onOptionHover={prefetchPillar}
                  options={[
                    { value: 'delivery', label: `预览与版本 (${versions.length || 1})` },
                    { value: 'data', label: '数据与存储' },
                    {
                      value: 'insights',
                      label:
                        openFeedbackCount > 0
                          ? `运营与反馈 (${openFeedbackCount})`
                          : '运营与反馈',
                    },
                    {
                      value: 'automation',
                      label: tool.api_action_count
                        ? `接口与自动化 (${tool.api_action_count})`
                        : '接口与自动化',
                    },
                    { value: 'settings', label: '应用设置' },
                  ]}
                />
              </div>
            ) : (
              <span className="t-sm t-num rounded-md bg-[var(--bg-canvas)] border border-[var(--border-hairline)] px-2 py-0.5 text-[var(--ink-secondary)]">
                v{tool.active_version}
              </span>
            )}

            {canManage && versions.length > 0 && tab === 'preview' && (
              <select
                aria-label="选择预览版本"
                value={previewVersion}
                onChange={(e) => {
                  setPreviewVersion(Number(e.target.value));
                  setIframeKey((k) => k + 1);
                }}
                className="t-sm t-num rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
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

          <div className="flex items-center gap-2">
            {tab === 'preview' && (
              <>
                <SpringTabs
                  layoutId="viewport-tab"
                  size="sm"
                  value={viewport}
                  onChange={setViewport}
                  className="hidden sm:inline-flex"
                  options={[
                    { value: 'desktop', label: '', icon: <Monitor className="h-4 w-4" />, ariaLabel: '桌面视图' },
                    { value: 'mobile', label: '', icon: <Smartphone className="h-4 w-4" />, ariaLabel: '手机视图' },
                  ]}
                />
                <button
                  type="button"
                  onClick={() => setIframeKey((k) => k + 1)}
                  aria-label="刷新预览"
                  className="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-1.5 text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                >
                  <RefreshCw className="h-4 w-4" />
                </button>
                {canManage && !viewingHistorical && !sourceSplitMode && !tool.has_passcode && (
                  <CaptureThumbnailButton
                    status={thumbCapture.status}
                    onClick={thumbCapture.captureNow}
                  />
                )}
              </>
            )}

            <Suspense
              fallback={
                <span className="t-sm inline-flex items-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-muted)]">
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
                onClick={() => onOpenPublishModal(tool)}
                className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
              >
                <Plus className="h-4 w-4" /> 更新版本
              </button>
            )}
          </div>
        </div>

        {/* Contextual Secondary Sub-Navigation for Multi-Facet Pillars */}
        {canManage && (activePillar === 'delivery' || activePillar === 'insights' || activePillar === 'automation') && (
          <div className="border-t border-[var(--border-hairline)] bg-[var(--bg-canvas)]/75 px-4 py-1.5 sm:px-6">
            <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-2">
              {activePillar === 'delivery' && (
                <>
                  <SpringTabs
                    layoutId="sub-delivery"
                    size="sm"
                    value={tab === 'versions' ? 'versions' : sourceSplitMode ? 'source' : 'preview'}
                    onChange={(v) => {
                      if (v === 'source') {
                        void loadLiveSplitSourceEditor();
                        setTab('preview');
                        setSourceSplitMode(true);
                      } else {
                        setSourceSplitMode(false);
                        setTab(v);
                      }
                    }}
                    options={[
                      { value: 'preview', label: '实时沙箱预览', icon: <Eye className="h-3.5 w-3.5" /> },
                      { value: 'source', label: '在线源码热改', icon: <Code2 className="h-3.5 w-3.5" /> },
                      {
                        value: 'versions',
                        label: `版本快照与回滚 (${versions.length})`,
                        icon: <GitBranch className="h-3.5 w-3.5" />,
                      },
                    ]}
                  />
                  <span className="t-sm hidden lg:inline truncate text-[var(--ink-muted)]">
                    当前线上版本 v{tool.active_version}
                  </span>
                </>
              )}

              {activePillar === 'insights' && (
                <>
                  <SpringTabs
                    layoutId="sub-insights"
                    size="sm"
                    value={tab === 'feedback' ? 'feedback' : 'analytics'}
                    onChange={(v) => setTab(v)}
                    options={[
                      { value: 'analytics', label: '访问与埋点分析', icon: <BarChart3 className="h-3.5 w-3.5" /> },
                      {
                        value: 'feedback',
                        label:
                          openFeedbackCount > 0
                            ? `用户反馈收件箱 (${openFeedbackCount} 待处理)`
                            : '用户反馈收件箱',
                        icon: <MessageSquare className="h-3.5 w-3.5" />,
                      },
                    ]}
                  />
                  <span className="t-sm hidden lg:inline truncate text-[var(--ink-muted)]">
                    点击版本行可筛选对应反馈
                  </span>
                </>
              )}

              {activePillar === 'automation' && (
                <>
                  <div className="no-scrollbar max-w-full overflow-x-auto">
                    <SpringTabs
                      layoutId="sub-automation"
                      size="sm"
                      value={
                        tab === 'functions' ||
                        tab === 'workflows' ||
                        tab === 'notifications' ||
                        tab === 'jobs'
                          ? tab
                          : 'api'
                      }
                      onChange={(v) => setTab(v)}
                      options={[
                        {
                          value: 'api',
                          label: tool.api_action_count
                            ? `AI 接口契约 (${tool.api_action_count})`
                            : 'AI 接口契约',
                          icon: <Bot className="h-3.5 w-3.5" />,
                        },
                        {
                          value: 'functions',
                          label: '请求函数',
                          icon: <Zap className="h-3.5 w-3.5" />,
                        },
                        {
                          value: 'workflows',
                          label: '轻工作流',
                          icon: <Workflow className="h-3.5 w-3.5" />,
                        },
                        {
                          value: 'notifications',
                          label: '消息推送',
                          icon: <Bell className="h-3.5 w-3.5" />,
                        },
                        {
                          value: 'jobs',
                          label: '定时脚本',
                          icon: <Terminal className="h-3.5 w-3.5" />,
                        },
                      ]}
                    />
                  </div>
                  <span className="t-sm hidden xl:inline truncate text-[var(--ink-muted)]">
                    管理 AI 接口、请求函数、轻工作流、推送与定时脚本
                  </span>
                </>
              )}
            </div>
          </div>
        )}

        {tab === 'preview' && viewingHistorical && (
          <div className="border-t border-[var(--border-hairline)] bg-[var(--accent-soft)] px-4 py-2 sm:px-6">
            <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-2">
              <span className="t-sm text-[var(--ink-primary)]">
                当前正在预览历史版本 v{previewVersion}，同事打开直链默认访问的是线上 v{tool.active_version}。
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
          <div className="border-t border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-2 sm:px-6">
            <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-2">
              <span className="t-sm text-[var(--ink-secondary)]">
                {lifecycleStatus === 'archived'
                  ? '当前应用已转为只读归档模式：线上数据写入已锁定，仍可正常浏览与导出备份。'
                  : lifecycleStatus === 'sunsetting'
                    ? `当前应用处于下线冷静期${sunsetDate ? `（预计 ${sunsetDate} 下线）` : ''}：访客可在页面查看迁移通知并导出数据。`
                    : '当前应用已下线（410 Gone）：访客将无法正常访问此应用。'}
              </span>
              {canManage && tab !== 'settings' && (
                <button
                  type="button"
                  onClick={() => setTab('settings')}
                  className="t-sm font-medium text-[var(--accent)] hover:underline"
                >
                  前往生命周期设置
                </button>
              )}
            </div>
          </div>
        )}
      </div>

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
                : 'h-[calc(100vh-152px)] w-full border-0 bg-white'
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
          <Suspense fallback={<PanelSuspenseFallback label="正在加载接口契约..." />}>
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
                setTab('preview');
              }}
              onDeleted={onDeleted}
            />
          </Suspense>
        </div>
      )}
    </div>
  );
};
