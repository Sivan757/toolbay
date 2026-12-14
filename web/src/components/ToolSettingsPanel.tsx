import React, { useEffect, useState } from 'react';
import { Archive, Clock, Image as ImageIcon, Lock, RotateCcw, ShieldCheck, Trash2, Upload } from 'lucide-react';
import { ApiError, api, buildToolThumbnailURL, getPrivateThumbnailObjectURL } from '../api';
import { ConfirmDialog } from './ConfirmDialog';
import { useToast } from './Toast';
import type { ToolItem, ToolLifecycleStatus } from '../types';

interface ToolSettingsPanelProps {
  slug: string;
  tool: ToolItem;
  isAdmin?: boolean;
  onToolUpdated: (tool: ToolItem, refreshPreview?: boolean) => void;
  onDeleted: () => void;
}

export const ToolSettingsPanel: React.FC<ToolSettingsPanelProps> = ({
  slug,
  tool,
  isAdmin = false,
  onToolUpdated,
  onDeleted,
}) => {
  const { notify } = useToast();

  const [editName, setEditName] = useState(tool.name);
  const [editDesc, setEditDesc] = useState(tool.description);
  const [editCat, setEditCat] = useState(tool.category);
  const [editVis, setEditVis] = useState<'public' | 'private'>(tool.visibility);
  const [editStrict, setEditStrict] = useState(tool.strict_csp);
  const [editCDN, setEditCDN] = useState(tool.allow_external_cdn);
  const [editReadOnly, setEditReadOnly] = useState(tool.data_readonly);
  const [editKVReadOnly, setEditKVReadOnly] = useState(Boolean(tool.kv_readonly));
  const [editAllowRemix, setEditAllowRemix] = useState(Boolean(tool.allow_remix));
  const [editAllowIndex, setEditAllowIndex] = useState(tool.allow_index ?? true);
  const [editProxyAllowGitHub, setEditProxyAllowGitHub] = useState(
    (tool.proxy_allow || []).includes('api.github.com/repos/*')
  );
  const [editPinned, setEditPinned] = useState(Boolean(tool.pinned));
  const [editPasscode, setEditPasscode] = useState('');
  const [clearPasscode, setClearPasscode] = useState(false);
  const [saving, setSaving] = useState(false);

  const [thumbUploading, setThumbUploading] = useState(false);
  const [thumbDeleting, setThumbDeleting] = useState(false);
  const [privateThumbPreview, setPrivateThumbPreview] = useState('');
  const [ogUploading, setOgUploading] = useState(false);
  const [ogDeleting, setOgDeleting] = useState(false);

  const [lifecycleSaving, setLifecycleSaving] = useState(false);
  const [sunsetPanelOpen, setSunsetPanelOpen] = useState(false);
  const [graceDays, setGraceDays] = useState(7);
  const [sunsetNotice, setSunsetNotice] = useState(tool.sunset_notice || '');
  const [redirectUrl, setRedirectUrl] = useState(tool.redirect_url || '');
  const [sunsetAllowRemix, setSunsetAllowRemix] = useState(Boolean(tool.allow_remix));

  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const [deleteForce, setDeleteForce] = useState(false);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    setEditName(tool.name);
    setEditDesc(tool.description);
    setEditCat(tool.category);
    setEditVis(tool.visibility);
    setEditStrict(tool.strict_csp);
    setEditCDN(tool.allow_external_cdn);
    setEditReadOnly(tool.data_readonly);
    setEditKVReadOnly(Boolean(tool.kv_readonly));
    setEditAllowRemix(Boolean(tool.allow_remix));
    setEditAllowIndex(tool.allow_index ?? true);
    setEditProxyAllowGitHub((tool.proxy_allow || []).includes('api.github.com/repos/*'));
    setEditPinned(Boolean(tool.pinned));
    setSunsetNotice(tool.sunset_notice || '');
    setRedirectUrl(tool.redirect_url || '');
    setSunsetAllowRemix(Boolean(tool.allow_remix));
    setEditPasscode('');
    setClearPasscode(false);
  }, [tool]);

  const lifecycleStatus: ToolLifecycleStatus = tool.lifecycle_status || 'active';
  const sunsetDate = tool.sunset_at ? tool.sunset_at.slice(0, 10) : '';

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
      setEditPasscode('');
      setClearPasscode(false);
      onToolUpdated(res.tool, true);
      notify('设置已保存并生效', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存设置失败', 'error');
    } finally {
      setSaving(false);
    }
  };

  const handleSetLifecycle = async (status: 'active' | 'archived') => {
    setLifecycleSaving(true);
    try {
      const res = await api.setLifecycle(slug, { status });
      onToolUpdated(res.tool, true);
      setSunsetPanelOpen(false);
      notify(
        status === 'archived'
          ? '已转为只读归档模式，线上数据写入已锁定，仍可正常浏览与导出备份'
          : '已恢复正常运行状态',
        'success'
      );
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
      onToolUpdated(res.tool, true);
      setSunsetPanelOpen(false);
      notify(`已开启 ${clampedDays} 天下线冷静期，访客将在访问时看到退场与导出提示`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '开启下线冷静期失败', 'error');
    } finally {
      setLifecycleSaving(false);
    }
  };

  const effectiveThumbTag = tool.thumbnail_tag || tool.og_image_tag || '';
  useEffect(() => {
    if (tool.visibility !== 'private' || !effectiveThumbTag) {
      setPrivateThumbPreview('');
      return;
    }
    let cancelled = false;
    getPrivateThumbnailObjectURL(slug, effectiveThumbTag)
      .then((u) => {
        if (!cancelled) setPrivateThumbPreview(u);
      })
      .catch(() => {
        if (!cancelled) setPrivateThumbPreview('');
      });
    return () => {
      cancelled = true;
    };
  }, [slug, tool.visibility, effectiveThumbTag]);

  const handleUploadThumbnail = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    const validType =
      file.type === 'image/png' || file.type === 'image/jpeg' || file.type === 'image/webp';
    if (!validType) {
      notify('仅支持 PNG、JPG 或 WebP 格式的图片', 'error');
      return;
    }
    if (file.size > 2 * 1024 * 1024) {
      notify('卡片缩略图大小不能超过 2 MB', 'error');
      return;
    }
    setThumbUploading(true);
    try {
      const res = await api.uploadToolThumbnail(slug, file);
      onToolUpdated(res.tool, false);
      notify('广场卡片缩略图已更新并缓存', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '上传卡片缩略图失败', 'error');
    } finally {
      setThumbUploading(false);
    }
  };

  const handleDeleteThumbnail = async () => {
    setThumbDeleting(true);
    try {
      const res = await api.deleteToolThumbnail(slug);
      onToolUpdated(res.tool, false);
      notify('已恢复默认广场卡片缩略图', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '清除卡片缩略图失败', 'error');
    } finally {
      setThumbDeleting(false);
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
      onToolUpdated(res.tool, false);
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
      onToolUpdated(res.tool, false);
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

  return (
    <div className="tb-animate-slide-up mx-auto grid max-w-5xl grid-cols-1 gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[1.6fr_1fr]">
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
              广场卡片缩略图
            </h3>
            <span
              className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                tool.has_custom_thumbnail
                  ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                  : tool.has_custom_og_image
                    ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
              }`}
            >
              {tool.has_custom_thumbnail
                ? '已缓存缩略图'
                : tool.has_custom_og_image
                  ? '复用分享封面'
                  : '默认静态预览'}
            </span>
          </div>
          <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
            支持 PNG / JPG / WebP（≤ 2 MB），发布新版本或使用 CLI{' '}
            <code className="t-mono">toolbay thumbnail capture</code> 可随时刷新。
          </p>
          {effectiveThumbTag && (tool.visibility !== 'private' || privateThumbPreview) && (
            <div className="mt-3 aspect-[16/10] w-full overflow-hidden rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
              <img
                src={
                  tool.visibility === 'private'
                    ? privateThumbPreview
                    : buildToolThumbnailURL(slug, effectiveThumbTag)
                }
                alt={`${tool.name} 卡片缩略图`}
                className="block h-full w-full object-cover object-top"
              />
            </div>
          )}
          {tool.has_custom_thumbnail && tool.thumbnail_tag && (
            <p className="t-sm t-mono mt-1.5 text-[var(--ink-muted)]">
              缩略图标识：{tool.thumbnail_tag}
            </p>
          )}
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <label className="t-sm inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]">
              <Upload className="h-4 w-4 text-[var(--ink-secondary)]" />
              {thumbUploading ? '上传中...' : tool.has_custom_thumbnail ? '更换缩略图' : '上传缩略图'}
              <input
                type="file"
                accept="image/webp,image/png,image/jpeg,.webp,.png,.jpg,.jpeg"
                disabled={thumbUploading || thumbDeleting}
                onChange={(e) => void handleUploadThumbnail(e)}
                className="sr-only"
              />
            </label>
            {tool.has_custom_thumbnail && (
              <button
                type="button"
                disabled={thumbUploading || thumbDeleting}
                onClick={() => void handleDeleteThumbnail()}
                className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
              >
                {thumbDeleting ? '恢复中...' : '恢复默认'}
              </button>
            )}
          </div>
        </div>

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
