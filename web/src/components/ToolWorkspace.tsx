import React, { useEffect, useMemo, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import {
  AlertTriangle,
  ArrowLeft,
  Lock,
  Monitor,
  Plus,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Smartphone,
  Trash2,
} from 'lucide-react';
import { api, buildPreviewURL, buildToolURL } from '../api';
import type { WorkspaceTab } from '../feedbackHelpers';
import { ConfirmDialog } from './ConfirmDialog';
import { DataWorkspace } from './DataWorkspace';
import { SpringTabs } from './motion';
import { SharePopover } from './SharePopover';
import { useToast } from './Toast';
import { ToolAnalyticsPanel } from './ToolAnalyticsPanel';
import { ToolFeedbackPanel } from './ToolFeedbackPanel';
import type { PublicConfig, ToolItem, VersionItem } from '../types';

export type { WorkspaceTab };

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
  const [editPinned, setEditPinned] = useState(false);
  const [editPasscode, setEditPasscode] = useState('');
  const [clearPasscode, setClearPasscode] = useState(false);
  const [saving, setSaving] = useState(false);
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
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
        setEditPinned(Boolean(res.tool.pinned));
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
    void loadTool(true);
  }, [slug, isLoggedIn]);

  const canManage = Boolean(tool?.can_manage);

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

  const handleDelete = async () => {
    setDeleting(true);
    try {
      await api.deleteTool(slug);
      notify('工具已删除', 'success');
      onDeleted();
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除失败', 'error');
      setDeleting(false);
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
            <DataWorkspace slug={slug} />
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
              <h3 className="t-heading text-[var(--danger)]">删除工具</h3>
              <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                将永久删除此工具的全部历史版本、KV 配置以及在线表格数据。
              </p>
              <button
                type="button"
                onClick={() => setConfirmDeleteOpen(true)}
                className="t-sm mt-4 inline-flex items-center gap-1.5 rounded-lg border border-[var(--danger)]/40 px-3.5 py-2 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/5"
              >
                <Trash2 className="h-4 w-4" /> 永久删除工具
              </button>
            </div>
          </div>
          </motion.div>
        )}
      </AnimatePresence>

      <ConfirmDialog
        open={confirmDeleteOpen}
        title={`删除「${tool.name}」`}
        description="删除后无法恢复，包括全部历史版本与线上数据记录。确定继续吗？"
        confirmLabel="确认删除"
        danger
        loading={deleting}
        onCancel={() => setConfirmDeleteOpen(false)}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
};
