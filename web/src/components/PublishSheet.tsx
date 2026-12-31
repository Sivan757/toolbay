import React, { useEffect, useId, useMemo, useState } from 'react';
import { Building2, ChevronDown, ChevronRight, FileCode2, Upload, X } from 'lucide-react';
import { api } from '../api';
import { SpringTabs } from './motion';
import { DEFAULT_CATEGORY, normalizeCategory } from '../categories';
import { CategoryPicker } from './CategoryPicker';
import { ModalDialog } from './ModalDialog';
import { useToast } from './Toast';
import type { QuotaSummary, ToolItem, VersionItem, WorkspaceDTO } from '../types';

interface PublishSheetProps {
  existingTool?: ToolItem | null;
  initialFile?: File | null;
  isAdmin?: boolean;
  quota?: QuotaSummary | null;
  workspaces?: WorkspaceDTO[];
  defaultWorkspaceId?: string;
  onClose: () => void;
  onPublished: (tool: ToolItem, version: VersionItem) => void;
}

const STARTER_HTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>团队小工具</title>
  <style>
    body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif; background: #F8F8F6; color: #141413; padding: 32px 16px; }
    .box { max-width: 640px; margin: 0 auto; background: #fff; border: 1px solid #E5E5E0; border-radius: 14px; padding: 24px; }
    form { display: flex; gap: 8px; margin: 16px 0; }
    input { flex: 1; padding: 9px 12px; border: 1px solid #E5E5E0; border-radius: 8px; font-size: 14px; }
    button { padding: 9px 16px; background: #141413; color: #fff; border: none; border-radius: 8px; font-size: 14px; cursor: pointer; }
    li { padding: 8px 0; border-bottom: 1px solid #F1F1EE; font-size: 14px; }
  </style>
</head>
<body>
  <div class="box">
    <h2 style="margin:0 0 6px;">团队共享备忘录</h2>
    <p style="margin:0;color:#52524E;font-size:14px;">数据自动保存在 ToolBay 线上表格</p>
    <form id="f"><input id="txt" placeholder="输入内容..." required /><button type="submit">保存</button></form>
    <ul id="list" style="list-style:none;padding:0;margin:0;"></ul>
  </div>
  <script>
    const notes = ToolBay.table('notes');
    async function load() {
      const items = await notes.list();
      document.getElementById('list').innerHTML = items.map(i => '<li>' + String(i.data?.text || '') + '</li>').join('');
    }
    document.getElementById('f').onsubmit = async (e) => {
      e.preventDefault();
      await notes.add({ text: document.getElementById('txt').value });
      e.target.reset();
      load();
    };
    load();
  </script>
</body>
</html>`;

function slugifyFilename(filename: string): string {
  const cleaned = filename
    .replace(/\.(html?|zip)$/i, '')
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  if (cleaned.length >= 2) return cleaned.slice(0, 48);
  return 'tool-' + Math.random().toString(36).slice(2, 7);
}

export const PublishSheet: React.FC<PublishSheetProps> = ({
  existingTool,
  initialFile,
  isAdmin = false,
  quota = null,
  workspaces = [],
  defaultWorkspaceId = '',
  onClose,
  onPublished,
}) => {
  const { notify } = useToast();
  const titleId = useId();
  const isUpdateMode = Boolean(existingTool);
  const publishableWorkspaces = useMemo(
    () =>
      workspaces.filter(
        (w) =>
          isAdmin ||
          !w.my_role ||
          w.my_role === 'owner' ||
          w.my_role === 'admin' ||
          w.my_role === 'developer'
      ),
    [workspaces, isAdmin]
  );

  const nextVersionNumber = existingTool
    ? Math.max(existingTool.latest_version || 0, existingTool.active_version || 0) + 1
    : 1;

  const [mode, setMode] = useState<'file' | 'paste'>('file');
  const [workspaceId, setWorkspaceId] = useState<string>(
    () =>
      existingTool?.workspace_id ||
      defaultWorkspaceId ||
      publishableWorkspaces[0]?.id ||
      ''
  );
  const [slug, setSlug] = useState(existingTool?.slug || '');
  const [name, setName] = useState(existingTool?.name || '');
  const [description, setDescription] = useState(existingTool?.description || '');
  const [category, setCategory] = useState(
    normalizeCategory(existingTool?.category) || DEFAULT_CATEGORY
  );
  const [changelog, setChangelog] = useState('');
  const [visibility, setVisibility] = useState<'public' | 'private'>(
    existingTool?.visibility || 'public'
  );
  const [strictCSP, setStrictCSP] = useState(existingTool?.strict_csp ?? true);
  const [allowExternalCDN, setAllowExternalCDN] = useState(
    existingTool?.allow_external_cdn ?? false
  );
  const [allowRemix, setAllowRemix] = useState(existingTool?.allow_remix ?? false);
  const [allowIndex, setAllowIndex] = useState(existingTool?.allow_index ?? true);
  const [passcode, setPasscode] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [thumbFile, setThumbFile] = useState<File | null>(null);
  const [html, setHtml] = useState(STARTER_HTML);
  const [dragging, setDragging] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const handleFilePick = async (picked: File | null) => {
    if (!picked) return;
    setFile(picked);
    setMode('file');

    if (!existingTool) {
      if (!slug) setSlug(slugifyFilename(picked.name));
      const baseTitle = picked.name.replace(/\.(html?|zip)$/i, '');
      let detectedTitle = baseTitle;
      if (/\.html?$/i.test(picked.name) && picked.size < 2 * 1024 * 1024) {
        try {
          const text = await picked.slice(0, 65536).text();
          const match = text.match(/<title[^>]*>([^<]{1,80})<\/title>/i);
          if (match && match[1].trim()) detectedTitle = match[1].trim();
        } catch {
          // ignore read fallback
        }
      }
      if (!name) setName(detectedTitle);
    }
  };

  useEffect(() => {
    if (!workspaceId) {
      const fallback =
        existingTool?.workspace_id ||
        defaultWorkspaceId ||
        publishableWorkspaces[0]?.id ||
        '';
      if (fallback) setWorkspaceId(fallback);
    }
  }, [workspaceId, existingTool?.workspace_id, defaultWorkspaceId, publishableWorkspaces]);

  useEffect(() => {
    if (initialFile) void handleFilePick(initialFile);
  }, [initialFile]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      const effectiveSlug =
        slug.trim() ||
        (file ? slugifyFilename(file.name) : 'tool-' + Math.random().toString(36).slice(2, 7));
      const effectiveName = name.trim() || effectiveSlug;

      if (passcode && (passcode.length < 4 || passcode.length > 32)) {
        throw new Error('访问口令长度需为 4-32 位');
      }

      let res: { tool: ToolItem; version: VersionItem };
      if (mode === 'file' || thumbFile) {
        const form = new FormData();
        form.append('slug', effectiveSlug);
        form.append('name', effectiveName);
        form.append('description', description.trim());
        form.append('category', normalizeCategory(category) || DEFAULT_CATEGORY);
        form.append('changelog', changelog.trim());
        form.append('visibility', visibility);
        form.append('strict_csp', String(strictCSP));
        form.append('allow_external_cdn', String(allowExternalCDN));
        form.append('allow_remix', String(allowRemix));
        form.append('allow_index', String(allowIndex));
        if (workspaceId) form.append('workspace_id', workspaceId);
        if (passcode) form.append('passcode', passcode);
        if (mode === 'file') {
          if (!file) throw new Error('请拖入或选择一个 .html / .zip 文件');
          form.append('file', file);
        } else {
          if (!html.trim()) throw new Error('请粘贴 HTML 源码');
          form.append('html', html);
        }
        if (thumbFile) form.append('thumbnail', thumbFile);
        res = await api.publishForm(form);
      } else {
        if (!html.trim()) throw new Error('请粘贴 HTML 源码');
        res = await api.publishJSON({
          slug: effectiveSlug,
          name: effectiveName,
          description: description.trim(),
          category: normalizeCategory(category) || DEFAULT_CATEGORY,
          changelog: changelog.trim(),
          visibility,
          strict_csp: strictCSP,
          allow_external_cdn: allowExternalCDN,
          allow_remix: allowRemix,
          allow_index: allowIndex,
          ...(workspaceId ? { workspace_id: workspaceId } : {}),
          ...(passcode ? { passcode } : {}),
          html,
        });
      }

      notify(
        existingTool
          ? `已发布 ${res.tool.name} v${res.version.version}`
          : `${res.tool.name} 已上线`,
        'success'
      );
      onPublished(res.tool, res.version);
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <ModalDialog
      open
      onClose={onClose}
      lightDismiss={false}
      preventClose={submitting}
      ariaLabelledBy={titleId}
      className="w-full max-w-xl"
    >
      <div className="flex items-center justify-between border-b border-[var(--border-hairline)] px-6 py-4">
        <div className="flex flex-wrap items-center gap-2">
          <h2 id={titleId} className="t-heading">
            {existingTool ? `更新版本：${existingTool.name}` : '发布微应用'}
          </h2>
          {existingTool && (
            <span className="t-sm t-mono t-num rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
              v{existingTool.active_version} → v{nextVersionNumber}
            </span>
          )}
        </div>
        <button
          type="button"
          disabled={submitting}
          onClick={onClose}
          aria-label="关闭"
          className="rounded-lg p-1 text-[var(--ink-muted)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <form onSubmit={handleSubmit} className="min-h-0 flex-1 space-y-5 overflow-y-auto p-6">
          {!existingTool && quota && !quota.is_unlimited && quota.max_tools > 0 && (
            <div
              className={`t-sm t-num rounded-xl border px-3.5 py-2.5 ${
                quota.used_tools >= quota.max_tools
                  ? 'border-[var(--danger)]/30 bg-[var(--danger)]/5 text-[var(--danger)]'
                  : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)]'
              }`}
            >
              当前已使用应用配额：{quota.used_tools} / {quota.max_tools}
              {quota.used_tools >= quota.max_tools && '（已达应用数量上限，请先清理旧应用或联系管理员扩容）'}
            </div>
          )}

          {existingTool && quota && !quota.is_unlimited && quota.max_versions > 0 && (
            <div className="t-sm t-num rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5 text-[var(--ink-secondary)]">
              每应用最多保留 {quota.max_versions} 个版本，发布 v{nextVersionNumber} 后将自动清理最旧的非线上快照
            </div>
          )}

          <SpringTabs
            layoutId="publish-mode"
            value={mode}
            onChange={setMode}
            options={[
              { value: 'file', label: '上传 HTML / ZIP', icon: <Upload className="h-4 w-4" /> },
              { value: 'paste', label: '粘贴代码', icon: <FileCode2 className="h-4 w-4" /> },
            ]}
          />

          {mode === 'file' ? (
            <label
              onDragOver={(e) => {
                e.preventDefault();
                setDragging(true);
              }}
              onDragLeave={() => setDragging(false)}
              onDrop={(e) => {
                e.preventDefault();
                setDragging(false);
                void handleFilePick(e.dataTransfer.files?.[0] || null);
              }}
              className={`flex cursor-pointer flex-col items-center justify-center rounded-xl border border-dashed px-6 py-8 text-center transition-colors ease-studio ${
                dragging
                  ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                  : 'border-[var(--border-strong)] bg-[var(--bg-canvas)] hover:border-[var(--ink-secondary)]'
              }`}
            >
              <Upload className="h-6 w-6 text-[var(--ink-secondary)]" />
              <p className="t-body mt-2.5 font-medium text-[var(--ink-primary)]">
                {file
                  ? `${file.name} (${(file.size / 1024).toFixed(1)} KB)`
                  : '将 .html 或前端构建 .zip 拖到这里，或点击选择'}
              </p>
              <p className="t-sm mt-1 text-[var(--ink-muted)]">
                自动生成独立访问链接，并内置云端数据存储能力
              </p>
              <input
                type="file"
                accept=".html,.htm,.zip"
                className="hidden"
                onChange={(e) => void handleFilePick(e.target.files?.[0] || null)}
              />
            </label>
          ) : (
            <textarea
              value={html}
              onChange={(e) => setHtml(e.target.value)}
              rows={9}
              spellCheck={false}
              className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[#191918] p-3.5 text-[#F4F4F1] focus:border-[var(--accent)] focus:outline-none"
            />
          )}

          {existingTool && (
            <div className="t-sm flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5 text-[var(--ink-secondary)]">
              <span className="min-w-0 truncate">
                目标应用：<span className="font-medium text-[var(--ink-primary)]">{existingTool.name}</span>
                <span className="t-mono ml-1.5 text-[var(--ink-muted)]">/{existingTool.slug}</span>
              </span>
              <span className="t-num shrink-0 font-medium text-[var(--accent)]">
                即将发布 v{nextVersionNumber}
              </span>
            </div>
          )}

          <div className="space-y-3.5">
            {isUpdateMode ? (
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                  v{nextVersionNumber} 更新说明（可选）
                </label>
                <input
                  value={changelog}
                  onChange={(e) => setChangelog(e.target.value)}
                  placeholder="例如：优化移动端排版并新增导出功能"
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                />
              </div>
            ) : (
              <>
                {publishableWorkspaces.length > 0 && (
                  <div>
                    <label className="t-sm mb-1.5 flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
                      <Building2 className="h-4 w-4 text-[var(--ink-secondary)]" />
                      <span>发布到工作空间</span>
                    </label>
                    <select
                      value={workspaceId}
                      onChange={(e) => setWorkspaceId(e.target.value)}
                      className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    >
                      {publishableWorkspaces.map((ws) => (
                        <option key={ws.id} value={ws.id}>
                          {ws.name} ({ws.is_system ? '官方' : ws.kind === 'personal' ? '个人' : '团队'} · {ws.slug})
                        </option>
                      ))}
                    </select>
                  </div>
                )}

                <div>
                  <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                    工具名称
                  </label>
                  <input
                    required
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="例如：活动报名表"
                    className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>

                <div>
                  <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                    一句话简介（可选）
                  </label>
                  <input
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                    placeholder="简要说明这个应用的用途"
                    className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>
              </>
            )}
          </div>

          <div className="border-t border-[var(--border-hairline)] pt-3">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              {showAdvanced ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
              {isUpdateMode
                ? '更多设置（修改名称简介、访问控制与安全策略）'
                : '更多设置（访问路径、开放复刻、SEO 与安全策略）'}
            </button>

            {showAdvanced && (
              <div className="mt-4 space-y-3.5 rounded-xl bg-[var(--bg-canvas)] p-4">
                {isUpdateMode && (
                  <div className="space-y-3 border-b border-[var(--border-hairline)] pb-3.5">
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">工具名称</label>
                      <input
                        required
                        value={name}
                        onChange={(e) => setName(e.target.value)}
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                    </div>
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">一句话简介</label>
                      <input
                        value={description}
                        onChange={(e) => setDescription(e.target.value)}
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                    </div>
                  </div>
                )}
                <div className="space-y-3">
                  <div>
                    <label className="t-sm mb-1 block text-[var(--ink-secondary)]">访问路径</label>
                    <input
                      disabled={Boolean(existingTool)}
                      value={slug}
                      onChange={(e) => setSlug(e.target.value.toLowerCase())}
                      placeholder="my-app"
                      pattern="^[a-z0-9][a-z0-9-]{1,79}$"
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 disabled:bg-[var(--bg-subtle)]"
                    />
                  </div>
                  <div>
                    <label className="t-sm mb-1.5 block text-[var(--ink-secondary)]">分类</label>
                    <CategoryPicker value={category} onChange={setCategory} compact />
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="t-sm mb-1 block text-[var(--ink-secondary)]">可见范围</label>
                    <select
                      value={visibility}
                      onChange={(e) => setVisibility(e.target.value as 'public' | 'private')}
                      className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                    >
                      <option value="public">公开（展示在工具广场）</option>
                      <option value="private">仅链接访问（不在广场列出）</option>
                    </select>
                  </div>
                  <div>
                    <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                      访问口令（4-32 位，可选）
                    </label>
                    <input
                      type="text"
                      value={passcode}
                      onChange={(e) => setPasscode(e.target.value)}
                      maxLength={32}
                      placeholder={
                        existingTool?.has_passcode ? '已设置口令，留空保持不变' : '留空则无需口令'
                      }
                      className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                    />
                  </div>
                </div>

                <div className="space-y-2 pt-1">
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2">
                    <div className="min-w-0">
                      <div className="t-sm font-medium text-[var(--ink-primary)]">卡片缩略图（可选）</div>
                      <div className="t-sm truncate text-[var(--ink-muted)]">
                        {thumbFile
                          ? `${thumbFile.name} (${(thumbFile.size / 1024).toFixed(1)} KB)`
                          : 'PNG / JPG / WebP，小于等于 2 MB；留空保留默认预览'}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <label className="t-sm cursor-pointer rounded-md border border-[var(--border-hairline)] px-2.5 py-1 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]">
                        选择图片
                        <input
                          type="file"
                          accept="image/webp,image/png,image/jpeg,.webp,.png,.jpg,.jpeg"
                          className="sr-only"
                          onChange={(e) => {
                            const picked = e.target.files?.[0] || null;
                            e.target.value = '';
                            if (!picked) return;
                            const validType =
                              picked.type === 'image/png' ||
                              picked.type === 'image/jpeg' ||
                              picked.type === 'image/webp';
                            if (!validType) {
                              setError('卡片缩略图仅支持 PNG、JPG 或 WebP 格式');
                              return;
                            }
                            if (picked.size > 2 * 1024 * 1024) {
                              setError('卡片缩略图大小不能超过 2 MB');
                              return;
                            }
                            setError('');
                            setThumbFile(picked);
                          }}
                        />
                      </label>
                      {thumbFile && (
                        <button
                          type="button"
                          onClick={() => setThumbFile(null)}
                          className="t-sm text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                        >
                          清除
                        </button>
                      )}
                    </div>
                  </div>

                  <div className="divide-y divide-[var(--border-hairline)] pt-1">
                    <div className="flex items-center justify-between gap-3 py-2">
                      <span className="t-sm text-[var(--ink-primary)]">
                        允许其他用户复刻前端代码（不含私有数据）
                      </span>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={allowRemix}
                        aria-label="允许其他用户复刻前端代码"
                        onClick={() => setAllowRemix((v) => !v)}
                        className="tb-switch"
                      >
                        <span className="tb-switch-thumb" />
                      </button>
                    </div>
                    <div className="flex items-center justify-between gap-3 py-2">
                      <span className="t-sm text-[var(--ink-primary)]">允许搜索引擎收录</span>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={allowIndex}
                        aria-label="允许搜索引擎收录"
                        onClick={() => setAllowIndex((v) => !v)}
                        className="tb-switch"
                      >
                        <span className="tb-switch-thumb" />
                      </button>
                    </div>
                    <div className="flex items-center justify-between gap-3 py-2">
                      <span
                        className={`t-sm ${
                          isAdmin ? 'text-[var(--ink-primary)]' : 'text-[var(--ink-muted)]'
                        }`}
                      >
                        限制脚本访问外部接口{!isAdmin && ' · 仅管理员'}
                      </span>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={strictCSP}
                        aria-label="限制脚本访问外部接口"
                        disabled={!isAdmin}
                        onClick={() => setStrictCSP((v) => !v)}
                        className="tb-switch"
                      >
                        <span className="tb-switch-thumb" />
                      </button>
                    </div>
                    <div className="flex items-center justify-between gap-3 py-2">
                      <span className="t-sm text-[var(--ink-primary)]">允许加载外部脚本与样式</span>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={allowExternalCDN}
                        aria-label="允许加载外部脚本与样式"
                        onClick={() => setAllowExternalCDN((v) => !v)}
                        className="tb-switch"
                      >
                        <span className="tb-switch-thumb" />
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            )}
          </div>

          {error && (
            <div className="t-sm rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3 py-2 text-[var(--danger)]">
              {error}
            </div>
          )}

          <div className="flex items-center justify-end gap-2.5 pt-1">
            <button
              type="button"
              onClick={onClose}
              className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
            >
              取消
            </button>
            <button
              type="submit"
              data-spark="true"
              disabled={submitting}
              className="t-sm rounded-lg bg-[var(--ink-primary)] px-5 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
            >
              {submitting
                ? '正在发布...'
                : existingTool
                  ? `发布 v${nextVersionNumber}`
                  : '立即发布'}
            </button>
          </div>
        </form>
    </ModalDialog>
  );
};
