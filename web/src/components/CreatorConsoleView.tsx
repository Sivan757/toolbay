import React, { Suspense, lazy, useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  BarChart3,
  Bell,
  Bot,
  Building2,
  Check,
  Database,
  Eye,
  GitBranch,
  Inbox,
  Layers,
  Lock,
  MessageSquare,
  Plus,
  RefreshCw,
  Settings,
  Shield,
  Users,
} from 'lucide-react';
import { api, buildToolURL } from '../api';
import {
  buildFeedbackAIPrompt,
  FEEDBACK_KIND_META,
  formatFeedbackTime,
} from '../feedbackHelpers';
import type {
  ConsoleOverview,
  FeedbackItem,
  PublicConfig,
  StudioWorkspaceTab,
  ToolItem,
  UserActor,
  WorkspaceDTO,
} from '../types';
import { SpringTabs } from './motion';
import { useToast } from './Toast';
import { WorkspaceSwitcher } from './WorkspaceSwitcher';

const loadAdminPanelView = () => import('./AdminPanelView');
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
const SharePopover = lazy(() =>
  import('./SharePopover').then((m) => ({ default: m.SharePopover }))
);

export type ConsoleTab = 'apps' | 'connections' | 'workspace_settings' | 'admin';

interface CreatorConsoleViewProps {
  config: PublicConfig | null;
  user: UserActor | null;
  isAdmin?: boolean;
  workspaces: WorkspaceDTO[];
  activeWorkspace: WorkspaceDTO | null;
  onSelectWorkspace: (workspaceId: string) => void;
  onRefreshWorkspaces: () => Promise<WorkspaceDTO[]>;
  initialTab?: ConsoleTab;
  onTabChange?: (tab: ConsoleTab) => void;
  onOpenTool: (slug: string, tab?: StudioWorkspaceTab) => void;
  onOpenPublish: () => void;
}

type AppFilter = 'all' | 'feedback' | 'passcode';

export const CreatorConsoleView: React.FC<CreatorConsoleViewProps> = ({
  config,
  user,
  isAdmin = false,
  workspaces,
  activeWorkspace,
  onSelectWorkspace,
  onRefreshWorkspaces,
  initialTab = 'apps',
  onTabChange,
  onOpenTool,
  onOpenPublish,
}) => {
  const { notify } = useToast();
  const [consoleTab, setConsoleTabState] = useState<ConsoleTab>(initialTab);
  const [overview, setOverview] = useState<ConsoleOverview | null>(null);
  const [workspaceTools, setWorkspaceTools] = useState<ToolItem[] | null>(null);
  const [showAllWorkspacesTools, setShowAllWorkspacesTools] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [filter, setFilter] = useState<AppFilter>('all');
  const [resolvingId, setResolvingId] = useState('');

  useEffect(() => {
    setConsoleTabState(initialTab);
  }, [initialTab]);

  const setConsoleTab = useCallback(
    (next: ConsoleTab) => {
      setConsoleTabState(next);
      onTabChange?.(next);
    },
    [onTabChange]
  );

  const loadOverview = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [data, wsToolsRes] = await Promise.all([
        api.getConsoleOverview(7),
        activeWorkspace?.id
          ? api
              .listTools('all', activeWorkspace.id)
              .then((r) => r.items || [])
              .catch(() => null)
          : Promise.resolve(null),
      ]);
      setOverview(data);
      setWorkspaceTools(wsToolsRes);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载工作台失败');
    } finally {
      setLoading(false);
    }
  }, [activeWorkspace?.id]);

  useEffect(() => {
    void loadOverview();
  }, [loadOverview]);

  useEffect(() => {
    if (!isAdmin && consoleTab === 'admin') {
      setConsoleTab('apps');
    }
  }, [isAdmin, consoleTab, setConsoleTab]);

  const scopedTools = useMemo(() => {
    const overviewTools = overview?.tools || [];
    if (showAllWorkspacesTools || !activeWorkspace) {
      return overviewTools;
    }
    const overviewById = new Map(overviewTools.map((t) => [t.id, t]));
    if (workspaceTools) {
      return workspaceTools.map((t) => {
        const stats = overviewById.get(t.id);
        return stats ? { ...t, ...stats, workspace_id: t.workspace_id || stats.workspace_id, workspace_name: t.workspace_name || stats.workspace_name } : t;
      });
    }
    return overviewTools.filter(
      (t) => !t.workspace_id || t.workspace_id === activeWorkspace.id
    );
  }, [overview, workspaceTools, showAllWorkspacesTools, activeWorkspace]);

  const filteredTools = useMemo(() => {
    if (filter === 'feedback') {
      return scopedTools.filter((t) => (t.open_feedback_count || 0) > 0);
    }
    if (filter === 'passcode') {
      return scopedTools.filter((t) => t.has_passcode);
    }
    return scopedTools;
  }, [scopedTools, filter]);

  const handleCopyPrompt = async (item: FeedbackItem) => {
    try {
      await navigator.clipboard.writeText(buildFeedbackAIPrompt(item));
      notify('已复制结构化修复提示词，可直接粘贴给 AI 编程助手', 'success');
    } catch {
      notify('复制失败，请检查剪贴板权限', 'error');
    }
  };

  const handleResolveFeedback = async (item: FeedbackItem) => {
    setResolvingId(item.id);
    try {
      await api.updateFeedbackStatus(item.tool_slug, item.id, 'resolved');
      setOverview((prev) => {
        if (!prev) return prev;
        return {
          ...prev,
          totals: {
            ...prev.totals,
            open_feedback: Math.max(0, prev.totals.open_feedback - 1),
          },
          tools: prev.tools.map((t) =>
            t.slug === item.tool_slug
              ? {
                  ...t,
                  open_feedback_count: Math.max(0, (t.open_feedback_count || 0) - 1),
                }
              : t
          ),
          recent_feedback: prev.recent_feedback.filter((f) => f.id !== item.id),
        };
      });
      notify('反馈已标记为已解决', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新状态失败', 'error');
    } finally {
      setResolvingId('');
    }
  };

  const activeTab: ConsoleTab = !isAdmin && consoleTab === 'admin' ? 'apps' : consoleTab;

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

    const { totals, recent_feedback: recentFeedback, quota } = overview;

    if (scopedTools.length === 0 && (overview.tools || []).length === 0) {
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
        <section className="mt-6 grid grid-cols-2 gap-4 lg:grid-cols-4">
          <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
            <div className="flex items-center justify-between text-[var(--ink-secondary)]">
              <span className="t-sm font-medium">我的应用</span>
              <Layers className="h-4 w-4 text-[var(--ink-muted)]" />
            </div>
            <div className="t-display t-num mt-2">
              {quota
                ? quota.is_unlimited || quota.max_tools < 0
                  ? `${quota.used_tools} / 不限`
                  : `${quota.used_tools} / ${quota.max_tools}`
                : totals.tool_count}
            </div>
            <p className="t-sm t-num mt-2 text-[var(--ink-muted)]">
              {totals.public_count} 公开 · {totals.private_count} 仅直链 · {totals.passcode_count} 口令
            </p>
            {quota && quota.max_versions > 0 && (
              <p className="t-sm t-num mt-1 text-[var(--ink-muted)]">
                每应用保留最新 {quota.max_versions} 版
              </p>
            )}
          </div>

          <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
            <div className="flex items-center justify-between text-[var(--ink-secondary)]">
              <span className="t-sm font-medium">近 {overview.days} 日浏览</span>
              <Eye className="h-4 w-4 text-[var(--accent)]" />
            </div>
            <div className="t-display t-num mt-2">{totals.views.toLocaleString()}</div>
            <p className="t-sm t-num mt-2 text-[var(--ink-muted)]">
              独立访客 {totals.uv.toLocaleString()} UV
            </p>
          </div>

          <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
            <div className="flex items-center justify-between text-[var(--ink-secondary)]">
              <span className="t-sm font-medium">近 {overview.days} 日交互</span>
              <Activity className="h-4 w-4 text-[var(--ok)]" />
            </div>
            <div className="t-display t-num mt-2">{totals.interactions.toLocaleString()}</div>
            <p className="t-sm mt-2 text-[var(--ink-muted)]">数据写入与埋点事件</p>
          </div>

          <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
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
              {totals.open_feedback > 0 ? '建议及时响应或交给 AI 修复' : '全部反馈已处理完毕'}
            </p>
          </div>
        </section>

        {/* Main split: My Apps & Feedback Inbox */}
        <div className="mt-8 grid grid-cols-1 gap-8 xl:grid-cols-[1.55fr_1fr]">
          {/* My Apps */}
          <section className="min-w-0 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2.5">
                <h2 className="t-heading">
                  {showAllWorkspacesTools || !activeWorkspace
                    ? `全部可管理微应用 (${filteredTools.length})`
                    : `${activeWorkspace.name} · 微应用 (${filteredTools.length})`}
                </h2>
                {activeWorkspace && workspaces.length > 1 && (
                  <button
                    type="button"
                    onClick={() => setShowAllWorkspacesTools((v) => !v)}
                    className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1 font-medium text-[var(--ink-secondary)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                  >
                    {showAllWorkspacesTools ? '仅看当前空间' : '查看全部空间'}
                  </button>
                )}
              </div>
              <SpringTabs
                layoutId="console-app-filter"
                size="sm"
                value={filter}
                onChange={setFilter}
                options={[
                  { value: 'all', label: '全部' },
                  { value: 'feedback', label: '有待处理反馈' },
                  { value: 'passcode', label: '口令保护' },
                ]}
              />
            </div>

            {filteredTools.length === 0 ? (
              <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-6 py-12 text-center">
                <p className="t-body text-[var(--ink-secondary)]">
                  {scopedTools.length === 0 && activeWorkspace && !showAllWorkspacesTools
                    ? `工作空间「${activeWorkspace.name}」内暂无微应用`
                    : '当前筛选条件下没有匹配的应用'}
                </p>
                {scopedTools.length === 0 && activeWorkspace && !showAllWorkspacesTools && (
                  <button
                    type="button"
                    onClick={onOpenPublish}
                    className="t-sm mt-4 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90"
                  >
                    <Plus className="h-4 w-4" /> 发布到此空间
                  </button>
                )}
              </div>
            ) : (
              <div className="space-y-3">
                {filteredTools.map((tool) => {
                  const liveUrl = buildToolURL(config, tool.slug);
                  const openFeedback = tool.open_feedback_count || 0;
                  const warningCount = tool.security_warning_count || 0;

                  return (
                    <div
                      key={tool.id}
                      className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)] sm:p-5"
                    >
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <button
                              type="button"
                              onClick={() => onOpenTool(tool.slug, 'preview')}
                              className="t-heading truncate text-left transition-colors ease-studio hover:text-[var(--accent)]"
                            >
                              {tool.name}
                            </button>
                            <span className="t-sm t-mono t-num rounded-md bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[var(--ink-secondary)]">
                              v{tool.active_version}
                            </span>
                            {tool.workspace_name && (
                              <span className="t-sm inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                                <Building2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                                {tool.workspace_name}
                              </span>
                            )}
                            <span
                              className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                                tool.visibility === 'public'
                                  ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                                  : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                              }`}
                            >
                              {tool.visibility === 'public' ? '公开' : '仅直链'}
                            </span>
                            {tool.has_passcode && (
                              <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                                <Lock className="h-3.5 w-3.5" /> 口令
                              </span>
                            )}
                            {tool.lifecycle_status === 'archived' && (
                              <span className="t-sm rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                                只读归档
                              </span>
                            )}
                            {tool.lifecycle_status === 'sunsetting' && (
                              <span className="t-sm rounded-md bg-[var(--warn)]/12 px-2 py-0.5 font-medium text-[var(--warn)]">
                                下线冷静期
                              </span>
                            )}
                            {tool.lifecycle_status === 'offline' && (
                              <span className="t-sm rounded-md bg-[var(--danger)]/10 px-2 py-0.5 font-medium text-[var(--danger)]">
                                已下线
                              </span>
                            )}
                            {tool.allow_remix && (
                              <span className="t-sm rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                                可复刻
                              </span>
                            )}
                            {warningCount > 0 && (
                              <button
                                type="button"
                                onClick={() => onOpenTool(tool.slug, 'settings')}
                                className="t-sm t-num inline-flex items-center gap-1 rounded-md bg-[var(--warn)]/10 px-2 py-0.5 font-medium text-[var(--warn)] hover:bg-[var(--warn)]/15"
                              >
                                <AlertTriangle className="h-3.5 w-3.5" /> {warningCount} 项风险提示
                              </button>
                            )}
                          </div>

                          <p className="t-sm mt-1 truncate text-[var(--ink-secondary)]">
                            {tool.description || `/${tool.slug}`}
                          </p>

                          <div className="t-sm t-num mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                            <span>7日浏览 {tool.views_7d ?? 0}</span>
                            <span>UV {tool.uv_7d ?? 0}</span>
                            <span>交互 {tool.interactions_7d ?? 0}</span>
                            <span
                              className={
                                openFeedback > 0 ? 'font-medium text-[var(--warn)]' : undefined
                              }
                            >
                              待处理反馈 {openFeedback}
                            </span>
                          </div>
                        </div>

                        <div className="shrink-0">
                          <Suspense
                            fallback={
                              <span className="t-sm inline-flex items-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-muted)]">
                                分享
                              </span>
                            }
                          >
                            <SharePopover
                              liveUrl={liveUrl}
                              toolName={tool.name}
                              description={tool.description}
                              hasPasscode={tool.has_passcode}
                            />
                          </Suspense>
                        </div>
                      </div>

                      <div className="mt-4 flex flex-wrap items-center gap-1.5 border-t border-[var(--border-hairline)] pt-3">
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'analytics')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <BarChart3 className="h-3.5 w-3.5" /> 分析
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'data')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <Database className="h-3.5 w-3.5" /> 数据
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'feedback')}
                          className="t-sm t-num inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <MessageSquare className="h-3.5 w-3.5" /> 反馈
                          {openFeedback > 0 && (
                            <span className="rounded-full bg-[var(--warn)]/15 px-1.5 py-0.2 text-[var(--warn)]">
                              {openFeedback}
                            </span>
                          )}
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'notifications')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <Bell className="h-3.5 w-3.5" /> 通知
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'versions')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <GitBranch className="h-3.5 w-3.5" /> 版本
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'settings')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <Settings className="h-3.5 w-3.5" /> 设置
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          {/* Recent Open Feedback Inbox */}
          <section className="min-w-0 space-y-4">
            <div className="flex items-center justify-between gap-3">
              <h2 className="t-heading">最新待处理反馈 ({recentFeedback.length})</h2>
            </div>

            {recentFeedback.length === 0 ? (
              <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-5 py-12 text-center">
                <p className="t-body font-medium text-[var(--ink-primary)]">暂无待处理反馈</p>
                <p className="t-sm mt-1 text-[var(--ink-muted)]">
                  同事在微应用内提交的 Bug 或功能建议会实时出现在这里。
                </p>
              </div>
            ) : (
              <div className="space-y-3">
                {recentFeedback.map((item) => {
                  const kindMeta = FEEDBACK_KIND_META[item.kind] || FEEDBACK_KIND_META.other;
                  return (
                    <div
                      key={item.id}
                      className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex min-w-0 flex-wrap items-center gap-2">
                          <button
                            type="button"
                            onClick={() => onOpenTool(item.tool_slug, 'feedback')}
                            className="t-body truncate font-semibold text-[var(--ink-primary)] hover:text-[var(--accent)]"
                          >
                            {item.tool_name || item.tool_slug}
                          </button>
                          <span className="t-sm t-mono t-num rounded bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[var(--ink-secondary)]">
                            v{item.version}
                          </span>
                          <span
                            className={`t-sm rounded-md border px-2 py-0.5 font-medium ${kindMeta.className}`}
                          >
                            {kindMeta.label}
                          </span>
                        </div>
                        <span className="t-sm t-num text-[var(--ink-muted)]">
                          {formatFeedbackTime(item.created)}
                        </span>
                      </div>

                      <p className="t-body mt-2.5 whitespace-pre-wrap break-words text-[var(--ink-primary)]">
                        {item.content}
                      </p>

                      {item.contact && (
                        <p className="t-sm mt-2 text-[var(--ink-muted)]">联系方式：{item.contact}</p>
                      )}

                      <div className="mt-3.5 flex flex-wrap items-center gap-2 border-t border-[var(--border-hairline)] pt-3">
                        <button
                          type="button"
                          onClick={() => void handleCopyPrompt(item)}
                          className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                        >
                          <Bot className="h-3.5 w-3.5 text-[var(--accent)]" /> 复制给 AI 修复
                        </button>
                        <button
                          type="button"
                          disabled={resolvingId === item.id}
                          onClick={() => void handleResolveFeedback(item)}
                          className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--ok)]/10 px-3 py-1.5 font-medium text-[var(--ok)] transition-colors ease-studio hover:bg-[var(--ok)]/15 disabled:opacity-50"
                        >
                          <Check className="h-3.5 w-3.5" />
                          {resolvingId === item.id ? '处理中...' : '标记已解决'}
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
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
              {activeTab === 'admin' ? '平台管理中心' : '开发者工作台'}
            </h1>
            {activeTab !== 'admin' && (
              <WorkspaceSwitcher
                workspaces={workspaces}
                activeWorkspace={activeWorkspace}
                onSelect={onSelectWorkspace}
                onCreated={async () => {
                  await onRefreshWorkspaces();
                }}
                onOpenSettings={() => setConsoleTab('workspace_settings')}
              />
            )}
          </div>
          <p className="t-body mt-2 text-[var(--ink-secondary)]">
            {activeTab === 'admin'
              ? '管理全平台 OIDC/飞书统一登录、平台共享通知通道、系统存储运维、工作空间与用户配额'
              : activeTab === 'connections'
                ? '管理个人、工作空间与平台级可复用通知通道（飞书群机器人与通用 Webhook）'
                : activeTab === 'workspace_settings'
                  ? '维护当前工作空间信息与团队成员角色权限（Owner / Admin / Developer / Viewer）'
                  : `集中管理当前工作空间微应用、近 ${overview?.days ?? 7} 日流量数据、定时提醒与用户反馈`}
          </p>
        </div>
        <div className="flex max-w-full flex-wrap items-center gap-2.5">
          {activeTab === 'apps' && (
            <button
              type="button"
              onClick={() => void loadOverview()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
            >
              <RefreshCw className="h-4 w-4" /> 刷新
            </button>
          )}
          <button
            type="button"
            onClick={onOpenPublish}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
          >
            <Plus className="h-4 w-4" /> 发布工具
          </button>
        </div>
      </div>

      {/* Console Top Navigation Tabs */}
      <div className="mt-5 flex max-w-full items-center justify-between gap-3 overflow-x-auto pb-1">
        <SpringTabs
          layoutId="console-main-tab"
          size="sm"
          value={activeTab}
          onChange={setConsoleTab}
          onOptionHover={(v) => {
            if (v === 'admin') void loadAdminPanelView();
            else if (v === 'connections') void loadConnectionsPanel();
            else if (v === 'workspace_settings') void loadWorkspaceSettingsView();
          }}
          options={[
            { value: 'apps', label: '应用与数据', icon: <Layers className="h-3.5 w-3.5" /> },
            { value: 'connections', label: '通知通道', icon: <Bell className="h-3.5 w-3.5" /> },
            {
              value: 'workspace_settings',
              label: '空间与成员',
              icon: <Users className="h-3.5 w-3.5" />,
            },
            ...(isAdmin
              ? [
                  {
                    value: 'admin' as const,
                    label: '平台管理',
                    icon: <Shield className="h-3.5 w-3.5" />,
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
              正在加载平台管理面板...
            </div>
          }
        >
          <AdminPanelView />
        </Suspense>
      ) : activeTab === 'connections' ? (
        <Suspense
          fallback={
            <div className="t-sm py-16 text-center text-[var(--ink-muted)]">
              正在加载通知通道管理...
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
              正在加载工作空间与成员...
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
