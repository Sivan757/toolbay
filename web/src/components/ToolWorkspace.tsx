import React, { Suspense, lazy, useEffect, useMemo, useState } from 'react';
import {
  ArrowLeft,
  Building2,
  Monitor,
  Plus,
  RefreshCw,
  SlidersHorizontal,
  Smartphone,
} from 'lucide-react';
import { api, buildPreviewURL, buildToolURL } from '../api';
import { SpringTabs } from './motion';
import { useToast } from './Toast';
import type {
  PublicConfig,
  StudioWorkspaceTab,
  ToolAnalyticsResponse,
  ToolItem,
  ToolLifecycleStatus,
  VersionItem,
} from '../types';

const loadAppAPIPanel = () => import('./AppAPIPanel');
const loadDataWorkspace = () => import('./DataWorkspace');
const loadSharePopover = () => import('./SharePopover');
const loadToolAnalyticsPanel = () => import('./ToolAnalyticsPanel');
const loadToolFeedbackPanel = () => import('./ToolFeedbackPanel');
const loadToolNotificationsPanel = () => import('./ToolNotificationsPanel');
const loadToolVersionsPanel = () => import('./ToolVersionsPanel');
const loadToolSettingsPanel = () => import('./ToolSettingsPanel');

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
const ToolVersionsPanel = lazy(() =>
  loadToolVersionsPanel().then((m) => ({ default: m.ToolVersionsPanel }))
);
const ToolSettingsPanel = lazy(() =>
  loadToolSettingsPanel().then((m) => ({ default: m.ToolSettingsPanel }))
);

const PanelSuspenseFallback: React.FC<{ label?: string }> = ({ label = '正在加载模块...' }) => (
  <div className="t-sm py-16 text-center text-[var(--ink-muted)]">{label}</div>
);

export type WorkspaceTab = StudioWorkspaceTab;

interface ToolWorkspaceProps {
  slug: string;
  config: PublicConfig | null;
  isLoggedIn: boolean;
  isAdmin?: boolean;
  initialTab?: WorkspaceTab;
  onBack: () => void;
  onOpenPublishModal: (tool: ToolItem) => void;
  onOpenConsoleConnections?: () => void;
  onDeleted: () => void;
}

export const ToolWorkspace: React.FC<ToolWorkspaceProps> = ({
  slug,
  config,
  isLoggedIn,
  isAdmin = false,
  initialTab = 'preview',
  onBack,
  onOpenPublishModal,
  onOpenConsoleConnections,
  onDeleted,
}) => {
  const { notify } = useToast();
  const [tab, setTab] = useState<WorkspaceTab>(initialTab);
  const [tool, setTool] = useState<ToolItem | null>(null);
  const [versions, setVersions] = useState<VersionItem[]>([]);
  const [previewToken, setPreviewToken] = useState('');
  const [previewVersion, setPreviewVersion] = useState<number>(0);
  const [feedbackVersionFilter, setFeedbackVersionFilter] = useState<number>(0);
  const [openFeedbackCount, setOpenFeedbackCount] = useState<number>(0);
  const [viewport, setViewport] = useState<'desktop' | 'mobile'>('desktop');
  const [iframeKey, setIframeKey] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [downloadingVersion, setDownloadingVersion] = useState<number | null>(null);

  // Analytics breakdown state
  const [analyticsDays, setAnalyticsDays] = useState<7 | 30>(7);
  const [analyticsEvent, setAnalyticsEvent] = useState('');
  const [analyticsGroupBy, setAnalyticsGroupBy] = useState<string[]>([]);
  const [analytics, setAnalytics] = useState<ToolAnalyticsResponse | null>(null);
  const [analyticsLoading, setAnalyticsLoading] = useState(false);

  const loadTool = async (resetSelection = false) => {
    setLoading(true);
    setError('');
    try {
      if (isLoggedIn) {
        const res = await api.getTool(slug);
        setTool(res.tool);
        setVersions(res.versions);
        setPreviewToken(res.preview_token || '');
        setOpenFeedbackCount(res.tool.open_feedback_count || 0);
        setPreviewVersion((prev) =>
          resetSelection || !prev ? res.tool.active_version : prev
        );
      } else {
        const res = await api.listPublicTools();
        const found = res.items.find((t) => t.slug === slug);
        if (!found) throw new Error('工具不存在或未公开');
        setTool(found);
        setVersions([]);
        setPreviewToken('');
        setOpenFeedbackCount(found.open_feedback_count || 0);
        setPreviewVersion(found.active_version);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载工具失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    setTab(initialTab);
  }, [slug, initialTab]);

  useEffect(() => {
    setFeedbackVersionFilter(0);
    setAnalyticsEvent('');
    setAnalyticsGroupBy([]);
    setAnalytics(null);
    void loadTool(true);
  }, [slug, isLoggedIn]);

  const canManage = Boolean(tool?.can_manage);

  useEffect(() => {
    if (tab !== 'analytics' || !canManage) return;
    let active = true;
    setAnalyticsLoading(true);
    api
      .getToolAnalytics(slug, analyticsDays, {
        event: analyticsEvent || undefined,
        groupBy: analyticsGroupBy.length > 0 ? analyticsGroupBy : undefined,
      })
      .then((res) => {
        if (active) setAnalytics(res);
      })
      .catch(() => {
        if (active) setAnalytics(null);
      })
      .finally(() => {
        if (active) setAnalyticsLoading(false);
      });
    return () => {
      active = false;
    };
  }, [slug, tab, canManage, analyticsDays, analyticsEvent, analyticsGroupBy]);

  const liveUrl = useMemo(() => buildToolURL(config, tool ?? slug), [config, tool, slug]);
  const viewingHistorical = Boolean(
    tool && previewVersion > 0 && previewVersion !== tool.active_version
  );
  const pinnedUrl = useMemo(() => {
    if (!tool || !viewingHistorical) return undefined;
    return buildToolURL(config, tool.slug, previewVersion);
  }, [tool, viewingHistorical, config, previewVersion]);

  const previewUrl = useMemo(() => {
    if (!tool) return buildPreviewURL(config, slug, undefined, previewToken);
    return buildPreviewURL(
      config,
      tool.slug,
      viewingHistorical ? previewVersion : undefined,
      previewToken
    );
  }, [tool, previewVersion, viewingHistorical, config, slug, previewToken]);

  const handleActivate = async (v: number) => {
    try {
      const res = await api.activateVersion(slug, v);
      setTool(res.tool);
      setPreviewVersion(v);
      setIframeKey((k) => k + 1);
      notify(`已将线上版本切换为 v${v}`, 'success');
      await loadTool();
    } catch (err) {
      notify(err instanceof Error ? err.message : '切换版本失败', 'error');
    }
  };

  const handleDownloadVersion = async (v: number) => {
    setDownloadingVersion(v);
    try {
      const { blob, filename } = await api.downloadToolBundle(slug, v);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      notify(`已下载 v${v} 源码（${filename}）`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '下载源码失败', 'error');
    } finally {
      setDownloadingVersion(null);
    }
  };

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

  return (
    <div className="min-h-[calc(100vh-56px)] bg-[var(--bg-canvas)]">
      {/* Slim workspace bar */}
      <div className="border-b border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-3 px-4 py-2.5 sm:px-6">
          <div className="flex min-w-0 items-center gap-3">
            <button
              type="button"
              onClick={onBack}
              aria-label="返回工具广场"
              className="rounded-lg p-1.5 text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
            >
              <ArrowLeft className="h-4 w-4" />
            </button>
            <h1 className="t-heading truncate">{tool.name}</h1>

            {lifecycleStatus !== 'active' && (
              <span
                className={`t-sm shrink-0 rounded-md px-2 py-0.5 font-medium ${
                  lifecycleStatus === 'archived'
                    ? 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                    : lifecycleStatus === 'sunsetting'
                      ? 'bg-[var(--warn)]/12 text-[var(--warn)]'
                      : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                }`}
              >
                {lifecycleStatus === 'archived'
                  ? '只读归档'
                  : lifecycleStatus === 'sunsetting'
                    ? `计划下线${sunsetDate ? `（${sunsetDate}）` : ''}`
                    : '已下线 410'}
              </span>
            )}

            {tool.workspace_name && (
              <span className="t-sm hidden sm:inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                <Building2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                {tool.workspace_name}
              </span>
            )}

            {tool.owner_name && (
              <span className="t-sm hidden md:inline text-[var(--ink-muted)]">
                作者：{tool.owner_name}
              </span>
            )}

            {canManage && versions.length > 0 && (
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

          {canManage && (
            <div className="max-w-full overflow-x-auto">
              <SpringTabs
                layoutId="workspace-tab"
                size="sm"
                value={tab}
                onChange={setTab}
                onOptionHover={(nextTab) => {
                  if (nextTab === 'analytics') void loadToolAnalyticsPanel();
                  else if (nextTab === 'feedback') void loadToolFeedbackPanel();
                  else if (nextTab === 'data') void loadDataWorkspace();
                  else if (nextTab === 'api') void loadAppAPIPanel();
                  else if (nextTab === 'notifications') void loadToolNotificationsPanel();
                  else if (nextTab === 'versions') void loadToolVersionsPanel();
                  else if (nextTab === 'settings') void loadToolSettingsPanel();
                }}
                options={[
                  { value: 'preview', label: '预览' },
                  { value: 'analytics', label: '分析' },
                  {
                    value: 'feedback',
                    label: openFeedbackCount > 0 ? `反馈 (${openFeedbackCount})` : '反馈',
                  },
                  { value: 'data', label: '数据' },
                  {
                    value: 'api',
                    label: tool.api_action_count
                      ? `接口与自动化 (${tool.api_action_count})`
                      : '接口与自动化',
                  },
                  { value: 'notifications', label: '通知' },
                  { value: 'versions', label: `版本 (${versions.length})` },
                  { value: 'settings', label: '设置' },
                ]}
              />
            </div>
          )}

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

      {tab === 'preview' && (
        <div
          key="tab-preview"
          className={`tb-animate-slide-up ${
            viewport === 'mobile'
              ? 'flex justify-center bg-[var(--bg-subtle)] px-4 py-8'
              : 'bg-[var(--bg-surface)]'
          }`}
        >
          <iframe
            key={`${previewUrl}-${iframeKey}`}
            src={previewUrl}
            title={tool.name}
            sandbox="allow-scripts allow-forms allow-downloads allow-popups allow-modals"
            className={
              viewport === 'mobile'
                ? 'h-[720px] w-[390px] rounded-2xl border border-[var(--border-hairline)] bg-white shadow-xl'
                : 'h-[calc(100vh-114px)] w-full border-0 bg-white'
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
          {analytics?.available_prop_keys && analytics.available_prop_keys.length > 0 && (
            <div className="mx-auto max-w-5xl px-4 pb-10 sm:px-6">
              <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <h3 className="t-heading flex items-center gap-2">
                      <SlidersHorizontal className="h-4 w-4 text-[var(--accent)]" />
                      事件属性维度拆解
                    </h3>
                    <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
                      选择要分组统计的属性维度与事件类型，查看自定义埋点的明细分布
                    </p>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <select
                      aria-label="筛选自定义事件"
                      value={analyticsEvent}
                      onChange={(e) => setAnalyticsEvent(e.target.value)}
                      className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    >
                      <option value="">全部事件</option>
                      {(analytics.events || []).map((ev) => (
                        <option key={ev.event_name} value={ev.event_name}>
                          {ev.event_name} ({ev.count})
                        </option>
                      ))}
                    </select>

                    <SpringTabs
                      layoutId="analytics-breakdown-period"
                      size="sm"
                      value={String(analyticsDays)}
                      onChange={(v) => setAnalyticsDays(Number(v) as 7 | 30)}
                      options={[
                        { value: '7', label: '近 7 天' },
                        { value: '30', label: '近 30 天' },
                      ]}
                    />
                  </div>
                </div>

                <div className="mt-4 flex flex-wrap items-center gap-2">
                  <span className="t-sm text-[var(--ink-muted)]">分组维度：</span>
                  {analytics.available_prop_keys.map((key) => {
                    const active = analyticsGroupBy.includes(key);
                    return (
                      <button
                        key={key}
                        type="button"
                        onClick={() =>
                          setAnalyticsGroupBy((prev) =>
                            prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]
                          )
                        }
                        className={`t-sm t-mono rounded-full border px-3 py-1 font-medium transition-colors ease-studio ${
                          active
                            ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                            : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                        }`}
                      >
                        {key}
                      </button>
                    );
                  })}
                  {analyticsGroupBy.length > 0 && (
                    <button
                      type="button"
                      onClick={() => setAnalyticsGroupBy([])}
                      className="t-sm px-2 py-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                    >
                      清空
                    </button>
                  )}
                </div>

                <div className="mt-4 overflow-x-auto">
                  {analyticsLoading ? (
                    <div className="t-sm py-8 text-center text-[var(--ink-muted)]">
                      正在汇总维度数据...
                    </div>
                  ) : analytics.breakdown && analytics.breakdown.length > 0 ? (
                    <table className="w-full border-collapse text-left">
                      <thead>
                        <tr className="t-sm border-b border-[var(--border-hairline)] text-[var(--ink-muted)]">
                          <th className="py-2 pr-3 font-medium">事件名</th>
                          <th className="py-2 px-3 font-medium">维度值</th>
                          <th className="py-2 pl-3 text-right font-medium">次数</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-[var(--border-hairline)]">
                        {analytics.breakdown.map((row, idx) => {
                          const entries = Object.entries(row.dimensions || {});
                          return (
                            <tr key={`${row.event_name}-${idx}`} className="t-sm">
                              <td className="t-mono py-2.5 pr-3 font-medium text-[var(--ink-primary)]">
                                {row.event_name}
                              </td>
                              <td className="py-2.5 px-3">
                                {entries.length > 0 ? (
                                  <div className="flex flex-wrap gap-1.5">
                                    {entries.map(([k, v]) => (
                                      <span
                                        key={k}
                                        className="t-sm t-mono rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]"
                                      >
                                        {k}={v || '-'}
                                      </span>
                                    ))}
                                  </div>
                                ) : (
                                  <span className="text-[var(--ink-muted)]">-</span>
                                )}
                              </td>
                              <td className="t-num py-2.5 pl-3 text-right font-semibold text-[var(--ink-primary)]">
                                {row.count.toLocaleString()}
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  ) : (
                    <div className="t-sm py-8 text-center text-[var(--ink-muted)]">
                      {analyticsGroupBy.length === 0
                        ? '点击上方属性维度标签，即可按维度拆解查看事件统计'
                        : '当前筛选条件下暂无拆解数据'}
                    </div>
                  )}
                </div>
              </div>
            </div>
          )}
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
          <Suspense fallback={<PanelSuspenseFallback label="正在加载接口与自动化..." />}>
            <AppAPIPanel
              slug={slug}
              toolName={tool.name}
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
              onDeleted={onDeleted}
            />
          </Suspense>
        </div>
      )}
    </div>
  );
};
