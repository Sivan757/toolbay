import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '../../api';
import { buildFeedbackAIPrompt } from '../../feedbackHelpers';
import type { ConsoleOverview, FeedbackItem, PublicConfig, StudioWorkspaceTab, ToolItem, UserActor, WorkspaceDTO } from '../../types';
import { useToast } from '../Toast';

export type ConsoleTab = 'apps' | 'connections' | 'workspace_settings' | 'admin';

export interface CreatorConsoleViewProps {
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

export type AppFilter = 'all' | 'feedback' | 'passcode';

export function useCreatorConsoleViewController({ config, user, isAdmin = false, workspaces, activeWorkspace, onSelectWorkspace, onRefreshWorkspaces, initialTab = 'apps', onTabChange, onOpenTool, onOpenPublish }: CreatorConsoleViewProps) {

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

  return {
    config,
    user,
    isAdmin,
    workspaces,
    activeWorkspace,
    onSelectWorkspace,
    onRefreshWorkspaces,
    initialTab,
    onTabChange,
    onOpenTool,
    onOpenPublish,
    notify,
    consoleTab,
    setConsoleTabState,
    overview,
    setOverview,
    workspaceTools,
    setWorkspaceTools,
    showAllWorkspacesTools,
    setShowAllWorkspacesTools,
    loading,
    setLoading,
    error,
    setError,
    filter,
    setFilter,
    resolvingId,
    setResolvingId,
    setConsoleTab,
    loadOverview,
    scopedTools,
    filteredTools,
    handleCopyPrompt,
    handleResolveFeedback,
    activeTab,
  };
}

export type CreatorConsoleViewController = ReturnType<typeof useCreatorConsoleViewController>;
