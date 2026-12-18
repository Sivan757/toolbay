import { useEffect, useMemo, useState } from 'react';
import { api, buildPreviewURL, buildToolURL } from '../../api';
import { useToast } from '../Toast';
import type { PublicConfig, StudioWorkspaceTab, ToolAnalyticsResponse, ToolItem, VersionItem } from '../../types';

export type WorkspaceTab = StudioWorkspaceTab;

export interface ToolWorkspaceProps {
  slug: string;
  config: PublicConfig | null;
  isLoggedIn: boolean;
  isAdmin?: boolean;
  initialTab?: WorkspaceTab;
  onTabChange?: (tab: WorkspaceTab) => void;
  onBack: () => void;
  onOpenPublishModal: (tool: ToolItem) => void;
  onOpenConsoleConnections?: () => void;
  onDeleted: () => void;
}

export function useToolWorkspaceController({ slug, config, isLoggedIn, isAdmin = false, initialTab = 'preview', onTabChange, onBack, onOpenPublishModal, onOpenConsoleConnections, onDeleted }: ToolWorkspaceProps) {

  const { notify } = useToast();
  const [tab, setTabState] = useState<WorkspaceTab>(initialTab);
  useEffect(() => {
    setTabState(initialTab);
  }, [initialTab]);
  const setTab = (next: WorkspaceTab) => {
    setTabState(next);
    onTabChange?.(next);
  };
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

  return {
    slug,
    config,
    isLoggedIn,
    isAdmin,
    initialTab,
    onTabChange,
    onBack,
    onOpenPublishModal,
    onOpenConsoleConnections,
    onDeleted,
    notify,
    tab,
    setTabState,
    setTab,
    tool,
    setTool,
    versions,
    setVersions,
    previewToken,
    setPreviewToken,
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
    setLoading,
    error,
    setError,
    downloadingVersion,
    setDownloadingVersion,
    analyticsDays,
    setAnalyticsDays,
    analyticsEvent,
    setAnalyticsEvent,
    analyticsGroupBy,
    setAnalyticsGroupBy,
    analytics,
    setAnalytics,
    analyticsLoading,
    setAnalyticsLoading,
    loadTool,
    canManage,
    liveUrl,
    viewingHistorical,
    pinnedUrl,
    previewUrl,
    handleActivate,
    handleDownloadVersion,
  };
}

export type ToolWorkspaceController = ReturnType<typeof useToolWorkspaceController>;
