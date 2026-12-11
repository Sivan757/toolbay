import React, { useEffect, useMemo, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import {
  AlertTriangle,
  Archive,
  ArrowLeft,
  Clock,
  Image as ImageIcon,
  Lock,
  Monitor,
  Plus,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  SlidersHorizontal,
  Smartphone,
  Trash2,
  Upload,
} from 'lucide-react';
import { ApiError, api, buildPreviewURL, buildToolURL } from '../api';
import type { WorkspaceTab as BaseWorkspaceTab } from '../feedbackHelpers';
import { AppAPIPanel } from './AppAPIPanel';
import { ConfirmDialog } from './ConfirmDialog';
import { DataWorkspace } from './DataWorkspace';
import { SpringTabs } from './motion';
import { SharePopover } from './SharePopover';
import { useToast } from './Toast';
import { ToolAnalyticsPanel } from './ToolAnalyticsPanel';
import { ToolFeedbackPanel } from './ToolFeedbackPanel';
import type {
  PublicConfig,
  ToolAnalyticsResponse,
  ToolItem,
  ToolLifecycleStatus,
  VersionItem,
} from '../types';

export type WorkspaceTab = BaseWorkspaceTab | 'api';

interface ToolWorkspaceProps {
  slug: string;
  config: PublicConfig | null;
  isLoggedIn: boolean;
  isAdmin?: boolean;
  initialTab?: WorkspaceTab;
  onBack: () => void;
  onOpenPublishModal: (tool: ToolItem) => void;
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

  // Settings state
  const [editName, setEditName] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editCat, setEditCat] = useState('');
  const [editVis, setEditVis] = useState<'public' | 'private'>('public');
  const [editStrict, setEditStrict] = useState(true);
  const [editCDN, setEditCDN] = useState(false);
  const [editReadOnly, setEditReadOnly] = useState(false);
  const [editKVReadOnly, setEditKVReadOnly] = useState(false);
  const [editAllowRemix, setEditAllowRemix] = useState(false);
  const [editProxyAllowGitHub, setEditProxyAllowGitHub] = useState(false);
  const [ogUploading, setOgUploading] = useState(false);
  const [ogDeleting, setOgDeleting] = useState(false);

  // Analytics breakdown state
  const [analyticsDays, setAnalyticsDays] = useState<7 | 30>(7);
  const [analyticsEvent, setAnalyticsEvent] = useState('');
  const [analyticsGroupBy, setAnalyticsGroupBy] = useState<string[]>([]);
  const [analytics, setAnalytics] = useState<ToolAnalyticsResponse | null>(null);
  const [analyticsLoading, setAnalyticsLoading] = useState(false);
  const [editAllowIndex, setEditAllowIndex] = useState(true);
  const [editPinned, setEditPinned] = useState(false);
  const [editPasscode, setEditPasscode] = useState('');
  const [clearPasscode, setClearPasscode] = useState(false);
  const [saving, setSaving] = useState(false);
  const [lifecycleSaving, setLifecycleSaving] = useState(false);
  const [sunsetPanelOpen, setSunsetPanelOpen] = useState(false);
  const [graceDays, setGraceDays] = useState(7);
  const [sunsetNotice, setSunsetNotice] = useState('');
  const [redirectUrl, setRedirectUrl] = useState('');
  const [sunsetAllowRemix, setSunsetAllowRemix] = useState(false);
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const [deleteForce, setDeleteForce] = useState(false);
  const [deleting, setDeleting] = useState(false);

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
        setEditName(res.tool.name);
        setEditDesc(res.tool.description);
        setEditCat(res.tool.category);
        setEditVis(res.tool.visibility);
        setEditStrict(res.tool.strict_csp);
        setEditCDN(res.tool.allow_external_cdn);
        setEditReadOnly(res.tool.data_readonly);
        setEditKVReadOnly(Boolean(res.tool.kv_readonly));
        setEditAllowRemix(Boolean(res.tool.allow_remix));
        setEditAllowIndex(res.tool.allow_index ?? true);
        setEditProxyAllowGitHub((res.tool.proxy_allow || []).includes('api.github.com/repos/*'));
        setEditPinned(Boolean(res.tool.pinned));
        setSunsetNotice(res.tool.sunset_notice || '');
        setRedirectUrl(res.tool.redirect_url || '');
        setSunsetAllowRemix(Boolean(res.tool.allow_remix));
        setEditPasscode('');
        setClearPasscode(false);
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

  const liveUrl = useMemo(() => buildToolURL(config, slug), [config, slug]);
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

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!clearPasscode && editPasscode && (editPasscode.length < 4 || editPasscode.length > 32)) {
      notify('访问口令长度需为 4-32 位', 'error');
      return;
    }

    setSaving(true);
    try {
      const patch: Parameters<typeof api.updateTool>[1] = {
        name: editName,
        description: editDesc,
        category: editCat,
        visibility: editVis,
        allow_external_cdn: editCDN,
        data_readonly: editReadOnly,
        kv_readonly: editKVReadOnly,
        allow_remix: editAllowRemix,
        allow_index: editAllowIndex,
        proxy_allow: editProxyAllowGitHub ? ['api.github.com/repos/*'] : [],
      };
      if (isAdmin) {
        patch.strict_csp = editStrict;
        patch.pinned = editPinned;
      }
      if (clearPasscode) {
        patch.passcode = '';
      } else if (editPasscode) {
        patch.passcode = editPasscode;
      }

      const res = await api.updateTool(slug, patch);
      setTool(res.tool);
      setEditPasscode('');
      setClearPasscode(false);
      setIframeKey((k) => k + 1);
      notify('设置已保存并生效', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存设置失败', 'error');
    } finally {
      setSaving(false);
    }
  };

  const syncToolLifecycleFields = (nextTool: ToolItem) => {
    setTool(nextTool);
    setEditReadOnly(nextTool.data_readonly);
    setEditKVReadOnly(Boolean(nextTool.kv_readonly));
    setEditAllowRemix(Boolean(nextTool.allow_remix));
    setEditAllowIndex(nextTool.allow_index ?? true);
    setSunsetNotice(nextTool.sunset_notice || '');
    setRedirectUrl(nextTool.redirect_url || '');
    setSunsetAllowRemix(Boolean(nextTool.allow_remix));
    setIframeKey((k) => k + 1);
  };

  const handleSetLifecycle = async (status: 'active' | 'archived') => {
    setLifecycleSaving(true);
    try {
      const res = await api.setLifecycle(slug, { status });
      syncToolLifecycleFields(res.tool);
      if (status === 'archived') {
        setSunsetPanelOpen(false);
        notify('已转为只读归档模式，线上数据写入已锁定，仍可正常浏览与导出备份', 'success');
      } else {
        setSunsetPanelOpen(false);
        notify('已恢复正常运行状态', 'success');
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新生命周期状态失败', 'error');
    } finally {
      setLifecycleSaving(false);
    }
  };

  const handleStartSunset = async (e: React.FormEvent) => {
    e.preventDefault();
    const clampedDays = Math.min(30, Math.max(1, Math.round(Number(graceDays) || 7)));
    setLifecycleSaving(true);
    try {
      const res = await api.setLifecycle(slug, {
        status: 'sunsetting',
        grace_days: clampedDays,
        sunset_notice: sunsetNotice.trim() || undefined,
        redirect_url: redirectUrl.trim() || undefined,
        allow_remix: sunsetAllowRemix,
      });
      syncToolLifecycleFields(res.tool);
      setSunsetPanelOpen(false);
      notify(`已开启 ${clampedDays} 天下线冷静期，访客将在访问时看到退场与导出提示`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '开启下线冷静期失败', 'error');
    } finally {
      setLifecycleSaving(false);
    }
  };

  const handleUploadOGImage = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    const validType = file.type === 'image/png' || file.type === 'image/jpeg';
    if (!validType) {
      notify('仅支持 PNG 或 JPG 格式的图片', 'error');
      return;
    }
    if (file.size > 2 * 1024 * 1024) {
      notify('封面图片大小不能超过 2 MB', 'error');
      return;
    }
    setOgUploading(true);
    try {
      const res = await api.uploadToolOGImage(slug, file);
      setTool(res.tool);
      notify('社交分享封面图已更新', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '上传封面图失败', 'error');
    } finally {
      setOgUploading(false);
    }
  };

  const handleDeleteOGImage = async () => {
    setOgDeleting(true);
    try {
      const res = await api.deleteToolOGImage(slug);
      setTool(res.tool);
      notify('已恢复默认社交分享封面图', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '重置封面图失败', 'error');
    } finally {
      setOgDeleting(false);
    }
  };

  const handleDelete = async () => {
    setDeleting(true);
    try {
      await api.deleteTool(slug, deleteForce);
      notify('工具已删除', 'success');
      onDeleted();
    } catch (err) {
      setDeleting(false);
      if (err instanceof ApiError && (err.requiresSunset || err.status === 409)) {
        setConfirmDeleteOpen(false);
        setDeleteForce(false);
        setSunsetPanelOpen(true);
        notify('该应用已有使用数据，请先开启 7 天下线冷静期通知用户迁移导出', 'info');
      } else {
        notify(err instanceof Error ? err.message : '删除失败', 'error');
      }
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

            {tool.owner_name && (
              <span className="t-sm hidden sm:inline text-[var(--ink-muted)]">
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

            <SharePopover
              liveUrl={liveUrl}
              pinnedUrl={pinnedUrl}
              pinnedVersion={viewingHistorical ? previewVersion : undefined}
              toolName={tool.name}
              description={tool.description}
              hasPasscode={tool.has_passcode}
            />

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

      <AnimatePresence mode="wait">
        {tab === 'preview' && (
          <motion.div
            key="tab-preview"
            initial={{ opacity: 0, y: 4 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className={
              viewport === 'mobile'
                ? 'flex justify-center bg-[var(--bg-subtle)] px-4 py-8'
                : 'bg-[var(--bg-surface)]'
            }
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
          </motion.div>
        )}

        {tab === 'analytics' && canManage && (
          <motion.div
            key="tab-analytics"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
          >
            <ToolAnalyticsPanel
              slug={slug}
              onSelectVersionFeedback={(ver) => {
                setFeedbackVersionFilter(ver);
                setTab('feedback');
              }}
            />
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
          </motion.div>
        )}

        {tab === 'feedback' && canManage && (
          <motion.div
            key="tab-feedback"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
          >
            <ToolFeedbackPanel
              slug={slug}
              toolName={tool.name}
              versions={versions}
              initialVersion={feedbackVersionFilter}
              onOpenCountChange={setOpenFeedbackCount}
            />
          </motion.div>
        )}

        {tab === 'data' && canManage && (
          <motion.div
            key="tab-data"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
          >
            <DataWorkspace
              slug={slug}
              tableAcl={tool.table_acl}
              onToolUpdated={(nextTool) => setTool(nextTool)}
            />
          </motion.div>
        )}

        {tab === 'api' && canManage && (
          <motion.div
            key="tab-api"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
          >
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
          </motion.div>
        )}

        {tab === 'versions' && canManage && (
          <motion.div
            key="tab-versions"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className="mx-auto max-w-4xl px-4 py-8 sm:px-6"
          >
            <div className="flex flex-wrap items-end justify-between gap-3 pb-4">
              <div>
                <h2 className="t-heading">版本历史</h2>
                <p className="t-body mt-1 text-[var(--ink-secondary)]">
                  每次发布都会生成不可变快照。回滚或切换版本时，工具的在线表格数据会完整保留。
                </p>
              </div>
              <button
                type="button"
                onClick={() => onOpenPublishModal(tool)}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-2 font-medium text-white"
              >
                <Plus className="h-4 w-4" /> 发布新版本
              </button>
            </div>

            <div className="divide-y divide-[var(--border-hairline)] rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
              {versions.map((v, idx) => (
                <motion.div
                  key={v.id}
                  initial={{ opacity: 0, y: 6 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ duration: 0.2, delay: Math.min(idx * 0.04, 0.2), ease: [0.22, 1, 0.36, 1] }}
                  className="flex flex-wrap items-center justify-between gap-4 px-5 py-4"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2.5">
                      <span className="t-heading t-num">v{v.version}</span>
                      {v.is_active && (
                        <span className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--ok)]">
                          <span className="h-2 w-2 rounded-full bg-[var(--ok)]" />
                          当前线上
                        </span>
                      )}
                      <span className="t-sm t-num text-[var(--ink-muted)]">
                        {v.file_count} 个文件 · {(v.total_bytes / 1024).toFixed(1)} KB · #{v.bundle_hash.slice(0, 8)}
                        {v.views_total !== undefined && ` · 浏览 ${v.views_total}`}
                      </span>
                      {(v.open_feedback_count || 0) > 0 && (
                        <button
                          type="button"
                          onClick={() => {
                            setFeedbackVersionFilter(v.version);
                            setTab('feedback');
                          }}
                          className="t-sm t-num rounded-md bg-[var(--warn)]/12 px-2 py-0.5 font-medium text-[var(--warn)] hover:bg-[var(--warn)]/18"
                        >
                          {v.open_feedback_count} 条待处理反馈
                        </button>
                      )}
                    </div>
                    <p className="t-body text-[var(--ink-secondary)]">{v.changelog}</p>
                    {v.external_urls.length > 0 && (
                      <p className="t-sm text-[var(--warn)]">
                        检测到 {v.external_urls.length} 处外部链接：{v.external_urls.slice(0, 2).join(', ')}
                      </p>
                    )}
                    {v.security_warnings && v.security_warnings.length > 0 && (
                      <p className="t-sm inline-flex flex-wrap items-center gap-1 text-[var(--danger)]">
                        <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
                        <span>
                          检测到 {v.security_warnings.length} 项安全提示：
                          {v.security_warnings[0].message}
                        </span>
                      </p>
                    )}
                    <div className="t-sm t-num text-[var(--ink-muted)]">{v.created}</div>
                  </div>

                  <div className="flex shrink-0 items-center gap-2">
                    <button
                      type="button"
                      onClick={() => {
                        setPreviewVersion(v.version);
                        setTab('preview');
                        setIframeKey((k) => k + 1);
                      }}
                      className="t-sm rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                    >
                      预览
                    </button>
                    {!v.is_active && (
                      <button
                        type="button"
                        onClick={() => void handleActivate(v.version)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                      >
                        <RotateCcw className="h-3.5 w-3.5" /> 设为线上
                      </button>
                    )}
                  </div>
                </motion.div>
              ))}
            </div>
          </motion.div>
        )}

        {tab === 'settings' && canManage && (
          <motion.div
            key="tab-settings"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className="mx-auto grid max-w-5xl grid-cols-1 gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[1.6fr_1fr]"
          >
          <form
            onSubmit={handleSaveSettings}
            className="space-y-5 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6"
          >
            <h2 className="t-heading">基本设置与内网安全</h2>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  工具名称
                </label>
                <input
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
                />
              </div>
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  分类
                </label>
                <input
                  value={editCat}
                  onChange={(e) => setEditCat(e.target.value)}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
                />
              </div>
            </div>

            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                工具简介
              </label>
              <input
                value={editDesc}
                onChange={(e) => setEditDesc(e.target.value)}
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
              />
            </div>

            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                可见范围
              </label>
              <select
                value={editVis}
                onChange={(e) => setEditVis(e.target.value as 'public' | 'private')}
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2"
              >
                <option value="public">公开（展示在工具广场）</option>
                <option value="private">私密（仅直链可访问）</option>
              </select>
            </div>

            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <Lock className="h-4 w-4 text-[var(--ink-secondary)]" />
                  <span className="t-sm font-medium text-[var(--ink-primary)]">访问口令保护</span>
                </div>
                <span
                  className={`t-sm font-medium ${
                    tool.has_passcode ? 'text-[var(--accent)]' : 'text-[var(--ink-muted)]'
                  }`}
                >
                  {tool.has_passcode ? '已开启口令保护' : '未设置口令'}
                </span>
              </div>

              <div className="mt-3 flex flex-wrap items-center gap-2.5">
                <input
                  type="text"
                  disabled={clearPasscode}
                  maxLength={32}
                  value={clearPasscode ? '' : editPasscode}
                  onChange={(e) => setEditPasscode(e.target.value)}
                  placeholder={
                    clearPasscode
                      ? '保存后将清除现有口令'
                      : tool.has_passcode
                        ? '输入 4-32 位新口令（留空保持不变）'
                        : '输入 4-32 位口令（可选）'
                  }
                  className="t-body min-w-[220px] flex-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 disabled:bg-[var(--bg-subtle)]"
                />
                {tool.has_passcode && (
                  <button
                    type="button"
                    onClick={() => {
                      setClearPasscode((v) => !v);
                      setEditPasscode('');
                    }}
                    className={`t-sm rounded-lg border px-3 py-2 font-medium transition-colors ease-studio ${
                      clearPasscode
                        ? 'border-[var(--danger)]/40 bg-[var(--danger)]/8 text-[var(--danger)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                    }`}
                  >
                    {clearPasscode ? '已标记清除（点击撤销）' : '清除口令'}
                  </button>
                )}
              </div>
              <p className="t-sm mt-2 text-[var(--ink-muted)]">
                设置口令后，访问者需输入正确口令才可进入；广场缩略图也会自动隐藏界面细节。
              </p>
            </div>

            <div className="space-y-3 border-t border-[var(--border-hairline)] pt-4">
              <label
                className={`t-body flex items-center justify-between gap-4 ${
                  isAdmin ? '' : 'text-[var(--ink-muted)]'
                }`}
              >
                <span>
                  严格 CSP 防外泄（阻止脚本访问外部接口）
                  {!isAdmin && (
                    <span className="t-sm ml-1.5 text-[var(--ink-muted)]">· 仅管理员可修改</span>
                  )}
                </span>
                <input
                  type="checkbox"
                  checked={editStrict}
                  disabled={!isAdmin}
                  onChange={(e) => setEditStrict(e.target.checked)}
                />
              </label>
              <label className="t-body flex items-center justify-between gap-4">
                <span>允许加载 HTTPS 外部静态脚本与样式</span>
                <input
                  type="checkbox"
                  checked={editCDN}
                  onChange={(e) => setEditCDN(e.target.checked)}
                />
              </label>
              <label className="t-body flex items-center justify-between gap-4">
                <span>只读归档模式（锁定线上数据禁止写入）</span>
                <input
                  type="checkbox"
                  checked={editReadOnly}
                  onChange={(e) => setEditReadOnly(e.target.checked)}
                />
              </label>
              <label className="t-body flex items-center justify-between gap-4">
                <span>公开访问时 KV 设为只读（访客只读，仅作者管理台或授权令牌可更新）</span>
                <input
                  type="checkbox"
                  checked={editKVReadOnly}
                  onChange={(e) => setEditKVReadOnly(e.target.checked)}
                />
              </label>
              <label className="t-body flex items-center justify-between gap-4">
                <span>允许其他用户复刻此应用源码（默认关闭，仅公开或退场阶段可复刻）</span>
                <input
                  type="checkbox"
                  checked={editAllowRemix}
                  onChange={(e) => setEditAllowRemix(e.target.checked)}
                />
              </label>
              <label className="t-body flex items-center justify-between gap-4">
                <span>允许搜索引擎收录（仅对公开、无访问密码且正常运行中的应用生效）</span>
                <input
                  type="checkbox"
                  checked={editAllowIndex}
                  onChange={(e) => setEditAllowIndex(e.target.checked)}
                />
              </label>
              <label className="t-body flex items-center justify-between gap-4">
                <span>允许 GitHub 公开仓库元数据缓存代理（仅放行 api.github.com/repos/* 只读查询）</span>
                <input
                  type="checkbox"
                  checked={editProxyAllowGitHub}
                  onChange={(e) => setEditProxyAllowGitHub(e.target.checked)}
                />
              </label>
              {isAdmin && (
                <label className="t-body flex items-center justify-between gap-4">
                  <span>置顶到微应用广场首位（管理员）</span>
                  <input
                    type="checkbox"
                    checked={editPinned}
                    onChange={(e) => setEditPinned(e.target.checked)}
                  />
                </label>
              )}
            </div>

            <button
              type="submit"
              disabled={saving}
              className="t-sm rounded-lg bg-[var(--ink-primary)] px-5 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
            >
              {saving ? '保存中...' : '保存设置'}
            </button>
          </form>

          <div className="space-y-4">
            <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="t-heading flex items-center gap-2">
                  <ImageIcon className="h-4 w-4 text-[var(--accent)]" />
                  社交分享封面图
                </h3>
                <span
                  className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                    tool.has_custom_og_image
                      ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                      : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                  }`}
                >
                  {tool.has_custom_og_image ? '已自定义封面' : '默认自动封面'}
                </span>
              </div>
              <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                用于微信、飞书、Slack 等链接分享卡片预览（支持 PNG / JPG，大小不超过 2 MB）。
              </p>
              {tool.has_custom_og_image && tool.og_image_tag && (
                <p className="t-sm t-mono mt-1.5 text-[var(--ink-muted)]">
                  封面标识：{tool.og_image_tag}
                </p>
              )}
              <div className="mt-4 flex flex-wrap items-center gap-2">
                <label className="t-sm inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]">
                  <Upload className="h-4 w-4 text-[var(--ink-secondary)]" />
                  {ogUploading ? '上传中...' : tool.has_custom_og_image ? '更换封面图' : '上传封面图'}
                  <input
                    type="file"
                    accept="image/png,image/jpeg,.png,.jpg,.jpeg"
                    disabled={ogUploading || ogDeleting}
                    onChange={(e) => void handleUploadOGImage(e)}
                    className="sr-only"
                  />
                </label>
                {tool.has_custom_og_image && (
                  <button
                    type="button"
                    disabled={ogUploading || ogDeleting}
                    onClick={() => void handleDeleteOGImage()}
                    className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                  >
                    {ogDeleting ? '重置中...' : '恢复默认'}
                  </button>
                )}
              </div>
            </div>

            <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
              <h3 className="t-heading">内网外链检查</h3>
              {tool.external_urls && tool.external_urls.length > 0 ? (
                <ul className="t-sm t-mono mt-3 space-y-1.5 break-all text-[var(--warn)]">
                  {tool.external_urls.map((u) => (
                    <li key={u}>{u}</li>
                  ))}
                </ul>
              ) : (
                <p className="t-body mt-2 text-[var(--ok)]">
                  零外部链接依赖，完全支持内网离线运行。
                </p>
              )}
            </div>

            <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
              <h3 className="t-heading">静态安全扫描</h3>
              {tool.security_warnings && tool.security_warnings.length > 0 ? (
                <ul className="mt-3 space-y-2.5">
                  {tool.security_warnings.map((w, idx) => (
                    <li
                      key={`${w.code}-${idx}`}
                      className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3"
                    >
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className={`t-sm rounded px-1.5 py-0.5 font-medium ${
                            w.severity === 'high'
                              ? 'bg-[var(--danger)]/10 text-[var(--danger)]'
                              : 'bg-[var(--warn)]/12 text-[var(--warn)]'
                          }`}
                        >
                          {w.severity === 'high' ? '高风险' : '中风险'}
                        </span>
                        <span className="t-sm t-mono text-[var(--ink-secondary)]">{w.code}</span>
                        {w.file && (
                          <span className="t-sm t-mono text-[var(--ink-muted)]">{w.file}</span>
                        )}
                      </div>
                      <p className="t-sm mt-1.5 text-[var(--ink-primary)]">{w.message}</p>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="t-body mt-2 inline-flex items-center gap-1.5 text-[var(--ok)]">
                  <ShieldCheck className="h-4 w-4 shrink-0" />
                  安全扫描通过，未发现高风险脚本特征。
                </p>
              )}
            </div>

            <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="t-heading">生命周期与优雅退场</h3>
                <span
                  className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                    lifecycleStatus === 'active'
                      ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                      : lifecycleStatus === 'archived'
                        ? 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                        : lifecycleStatus === 'sunsetting'
                          ? 'bg-[var(--warn)]/12 text-[var(--warn)]'
                          : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                  }`}
                >
                  {lifecycleStatus === 'active'
                    ? '正常运行'
                    : lifecycleStatus === 'archived'
                      ? '只读归档'
                      : lifecycleStatus === 'sunsetting'
                        ? `计划下线中${sunsetDate ? `（${sunsetDate}）` : ''}`
                        : '已下线 410'}
                </span>
              </div>

              <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                当应用不再维护时，可转为只读归档或开启下线冷静期，保障用户导出备份与平滑迁移。
              </p>

              <div className="mt-4 flex flex-wrap items-center gap-2">
                {lifecycleStatus === 'active' ? (
                  <button
                    type="button"
                    disabled={lifecycleSaving}
                    onClick={() => void handleSetLifecycle('archived')}
                    className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                  >
                    <Archive className="h-4 w-4 text-[var(--ink-secondary)]" />
                    转为只读归档
                  </button>
                ) : (
                  <button
                    type="button"
                    disabled={lifecycleSaving}
                    onClick={() => void handleSetLifecycle('active')}
                    className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
                  >
                    <RotateCcw className="h-4 w-4" />
                    恢复正常运行
                  </button>
                )}

                <button
                  type="button"
                  disabled={lifecycleSaving}
                  onClick={() => setSunsetPanelOpen((v) => !v)}
                  className={`t-sm inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 font-medium transition-colors ease-studio disabled:opacity-50 ${
                    sunsetPanelOpen
                      ? 'border-[var(--warn)]/40 bg-[var(--warn)]/10 text-[var(--warn)]'
                      : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]'
                  }`}
                >
                  <Clock className="h-4 w-4" />
                  {sunsetPanelOpen ? '收起下线向导' : '7 天冷静期下线向导'}
                </button>
              </div>

              {sunsetPanelOpen && (
                <form
                  onSubmit={handleStartSunset}
                  className="mt-4 space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4"
                >
                  <div className="t-sm font-semibold text-[var(--ink-primary)]">
                    7 天冷静期下线向导
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                      冷静期天数（1-30 天）
                    </label>
                    <input
                      type="number"
                      min={1}
                      max={30}
                      required
                      value={graceDays}
                      onChange={(e) => setGraceDays(Number(e.target.value))}
                      className="t-body t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                      下线公告（展示给访客）
                    </label>
                    <textarea
                      rows={3}
                      value={sunsetNotice}
                      onChange={(e) => setSunsetNotice(e.target.value)}
                      placeholder="例如：已迁移至新版本，请各位用户于下线前导出数据备份"
                      className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                      迁移跳转链接（可选）
                    </label>
                    <input
                      type="url"
                      value={redirectUrl}
                      onChange={(e) => setRedirectUrl(e.target.value)}
                      placeholder="https://..."
                      className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>

                  <label className="t-sm flex cursor-pointer items-center gap-2 font-medium text-[var(--ink-primary)]">
                    <input
                      type="checkbox"
                      checked={sunsetAllowRemix}
                      onChange={(e) => setSunsetAllowRemix(e.target.checked)}
                    />
                    <span>允许访客在下线前一键复刻（默认关闭）</span>
                  </label>

                  <div className="flex items-center justify-end gap-2 pt-1">
                    <button
                      type="button"
                      disabled={lifecycleSaving}
                      onClick={() => setSunsetPanelOpen(false)}
                      className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
                    >
                      取消
                    </button>
                    <button
                      type="submit"
                      disabled={lifecycleSaving}
                      className="t-sm rounded-lg bg-[var(--warn)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
                    >
                      {lifecycleSaving ? '提交中...' : '开启下线冷静期'}
                    </button>
                  </div>
                </form>
              )}
            </div>

            <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
              <h3 className="t-heading text-[var(--danger)]">删除工具</h3>
              <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                将永久删除此工具的全部历史版本、KV 配置以及在线表格数据。
              </p>
              <div className="mt-4 flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => {
                    setDeleteForce(false);
                    setConfirmDeleteOpen(true);
                  }}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--danger)]/40 px-3.5 py-2 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/5"
                >
                  <Trash2 className="h-4 w-4" /> 永久删除工具
                </button>
                {isAdmin && (
                  <button
                    type="button"
                    onClick={() => {
                      setDeleteForce(true);
                      setConfirmDeleteOpen(true);
                    }}
                    className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--danger)]/10 px-3 py-2 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/15"
                  >
                    强制立即删除（管理员）
                  </button>
                )}
              </div>
            </div>
          </div>
          </motion.div>
        )}
      </AnimatePresence>

      <ConfirmDialog
        open={confirmDeleteOpen}
        title={deleteForce ? `强制删除「${tool.name}」` : `删除「${tool.name}」`}
        description={
          deleteForce
            ? '管理员强制删除将跳过下线冷静期并立即永久删除全部历史版本与线上数据记录。确定继续吗？'
            : '删除后无法恢复，包括全部历史版本与线上数据记录。确定继续吗？'
        }
        confirmLabel={deleteForce ? '确认强制删除' : '确认删除'}
        danger
        loading={deleting}
        onCancel={() => {
          setConfirmDeleteOpen(false);
          setDeleteForce(false);
        }}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
};
