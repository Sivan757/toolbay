import React, { useEffect, useState } from 'react';
import { normalizeCategory } from '../../categories';
import { ApiError, api, getPrivateThumbnailObjectURL } from '../../api';
import { useToast } from '../Toast';
import type { ToolItem, ToolLifecycleStatus } from '../../types';

export interface ToolSettingsPanelProps {
  slug: string;
  tool: ToolItem;
  isAdmin?: boolean;
  onToolUpdated: (tool: ToolItem, refreshPreview?: boolean) => void;
  onOpenPreview?: () => void;
  onDeleted: () => void;
}

export function useToolSettingsPanelController({ slug, tool, isAdmin = false, onToolUpdated, onOpenPreview, onDeleted }: ToolSettingsPanelProps) {

  const { notify } = useToast();

  const [editName, setEditName] = useState(tool.name);
  const [editSlug, setEditSlug] = useState(tool.slug);
  const [renamingSlug, setRenamingSlug] = useState(false);
  const [editDesc, setEditDesc] = useState(tool.description);
  const [editCat, setEditCat] = useState(normalizeCategory(tool.category));
  const [editVis, setEditVis] = useState<'public' | 'private'>(tool.visibility);
  const [editStrict, setEditStrict] = useState(tool.strict_csp);
  const [editCDN, setEditCDN] = useState(tool.allow_external_cdn);
  const [editCrossOriginIsolated, setEditCrossOriginIsolated] = useState(
    Boolean(tool.cross_origin_isolated)
  );
  const [editAllowMicrophone, setEditAllowMicrophone] = useState(
    Boolean(tool.allow_microphone)
  );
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
    setEditSlug(tool.slug);
    setEditDesc(tool.description);
    setEditCat(normalizeCategory(tool.category));
    setEditVis(tool.visibility);
    setEditStrict(tool.strict_csp);
    setEditCDN(tool.allow_external_cdn);
    setEditCrossOriginIsolated(Boolean(tool.cross_origin_isolated));
    setEditAllowMicrophone(Boolean(tool.allow_microphone));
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

  const handleRenameSlug = async () => {
    const nextSlug = editSlug.trim().toLowerCase();
    if (!nextSlug || nextSlug === tool.slug) return;
    setRenamingSlug(true);
    try {
      const res = await api.renameTool(slug, nextSlug);
      onToolUpdated(res.tool, true);
      notify(`已将访问路径更改为 ${res.new_slug}，旧链接会自动跳转到新地址`, 'success');
      if (typeof window !== 'undefined') {
        window.location.assign(`/apps/${encodeURIComponent(res.new_slug)}/settings`);
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '修改访问路径失败', 'error');
    } finally {
      setRenamingSlug(false);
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
        category: normalizeCategory(editCat),
        visibility: editVis,
        allow_external_cdn: editCDN,
        cross_origin_isolated: editCrossOriginIsolated,
        allow_microphone: editAllowMicrophone,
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
      notify(`已开启 ${clampedDays} 天下线过渡期，访客将看到下线公告与数据导出入口`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '开启计划下线失败', 'error');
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
        notify('该应用已有业务数据，请先开启计划下线并通知用户导出备份', 'info');
      } else {
        notify(err instanceof Error ? err.message : '删除失败', 'error');
      }
    }
  };

  return {
    slug,
    tool,
    isAdmin,
    onToolUpdated,
    onOpenPreview,
    onDeleted,
    notify,
    editName,
    setEditName,
    editSlug,
    setEditSlug,
    renamingSlug,
    handleRenameSlug,
    editDesc,
    setEditDesc,
    editCat,
    setEditCat,
    editVis,
    setEditVis,
    editStrict,
    setEditStrict,
    editCDN,
    setEditCDN,
    editCrossOriginIsolated,
    setEditCrossOriginIsolated,
    editAllowMicrophone,
    setEditAllowMicrophone,
    editReadOnly,
    setEditReadOnly,
    editKVReadOnly,
    setEditKVReadOnly,
    editAllowRemix,
    setEditAllowRemix,
    editAllowIndex,
    setEditAllowIndex,
    editProxyAllowGitHub,
    setEditProxyAllowGitHub,
    editPinned,
    setEditPinned,
    editPasscode,
    setEditPasscode,
    clearPasscode,
    setClearPasscode,
    saving,
    setSaving,
    thumbUploading,
    setThumbUploading,
    thumbDeleting,
    setThumbDeleting,
    privateThumbPreview,
    setPrivateThumbPreview,
    ogUploading,
    setOgUploading,
    ogDeleting,
    setOgDeleting,
    lifecycleSaving,
    setLifecycleSaving,
    sunsetPanelOpen,
    setSunsetPanelOpen,
    graceDays,
    setGraceDays,
    sunsetNotice,
    setSunsetNotice,
    redirectUrl,
    setRedirectUrl,
    sunsetAllowRemix,
    setSunsetAllowRemix,
    confirmDeleteOpen,
    setConfirmDeleteOpen,
    deleteForce,
    setDeleteForce,
    deleting,
    setDeleting,
    lifecycleStatus,
    sunsetDate,
    handleSaveSettings,
    handleSetLifecycle,
    handleStartSunset,
    effectiveThumbTag,
    handleUploadThumbnail,
    handleDeleteThumbnail,
    handleUploadOGImage,
    handleDeleteOGImage,
    handleDelete,
  };
}

export type ToolSettingsPanelController = ReturnType<typeof useToolSettingsPanelController>;
