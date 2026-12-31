import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '../../api';
import { buildFeedbackAIPrompt } from '../../feedbackHelpers';
import type { ConsoleOverview, FeedbackItem, PublicConfig, StudioWorkspaceTab, UserActor, WorkspaceDTO } from '../../types';
import { useToast } from '../Toast';

export type ConsoleTab =
  | 'apps'
  | 'storage'
  | 'tokens'
  | 'connections'
  | 'workspace_settings'
  | 'admin';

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

export function useCreatorConsoleViewController({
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
}: CreatorConsoleViewProps) {
  const { notify } = useToast();
  const [consoleTab, setConsoleTabState] = useState<ConsoleTab>(initialTab);
  const [overview, setOverview] = useState<ConsoleOverview | null>(null);
  const [showAllWorkspacesTools, setShowAllWorkspacesTools] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [filter, setFilter] = useState<AppFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');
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

  const handleSelectWorkspace = useCallback(
    (workspaceId: string) => {
      setShowAllWorkspacesTools(false);
      onSelectWorkspace(workspaceId);
    },
    [onSelectWorkspace]
  );

  const targetWorkspaceId = !showAllWorkspacesTools && activeWorkspace?.id ? activeWorkspace.id : undefined;

  const loadOverview = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const data = await api.getConsoleOverview(7, targetWorkspaceId);
      setOverview(data);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载工作台失败');
    } finally {
      setLoading(false);
    }
  }, [targetWorkspaceId]);

  useEffect(() => {
    void loadOverview();
  }, [loadOverview]);

  useEffect(() => {
    if (!isAdmin && consoleTab === 'admin') {
      setConsoleTab('apps');
    }
  }, [isAdmin, consoleTab, setConsoleTab]);

  const scopedTools = useMemo(() => overview?.tools || [], [overview]);

  const filteredTools = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return scopedTools.filter((t) => {
      if (filter === 'feedback' && (t.open_feedback_count || 0) <= 0) return false;
      if (filter === 'passcode' && !t.has_passcode) return false;
      if (!q) return true;
      return (
        t.name.toLowerCase().includes(q) ||
        t.slug.toLowerCase().includes(q) ||
        (t.description || '').toLowerCase().includes(q) ||
        (t.workspace_name || '').toLowerCase().includes(q)
      );
    });
  }, [scopedTools, filter, searchQuery]);

  const openFeedbackItems = useMemo(
    () => (overview?.recent_feedback || []).filter((item) => item.status === 'open'),
    [overview]
  );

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
    handleSelectWorkspace,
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
    showAllWorkspacesTools,
    setShowAllWorkspacesTools,
    loading,
    setLoading,
    error,
    setError,
    filter,
    setFilter,
    searchQuery,
    setSearchQuery,
    resolvingId,
    setResolvingId,
    setConsoleTab,
    loadOverview,
    scopedTools,
    filteredTools,
    openFeedbackItems,
    handleCopyPrompt,
    handleResolveFeedback,
    activeTab,
  };
}

export type CreatorConsoleViewController = ReturnType<typeof useCreatorConsoleViewController>;
