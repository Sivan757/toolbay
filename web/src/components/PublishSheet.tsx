import React, { useEffect, useId, useMemo, useState } from 'react';
import {
  Building2,
  Check,
  ChevronDown,
  ChevronRight,
  ClipboardPaste,
  Copy,
  MessageSquare,
  Sparkles,
  Terminal,
  Upload,
  X,
} from 'lucide-react';
import { api } from '../api';
import { SpringTabs } from './motion';
import { DEFAULT_CATEGORY, normalizeCategory } from '../categories';
import { CategoryPicker } from './CategoryPicker';
import { ModalDialog } from './ModalDialog';
import { useToast } from './Toast';
import type { QuotaSummary, ToolItem, VersionItem, WorkspaceDTO } from '../types';

export type PublishMode = 'ai' | 'file' | 'paste';

interface PublishSheetProps {
  existingTool?: ToolItem | null;
  initialFile?: File | null;
  initialMode?: PublishMode;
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
  <title>团队共享备忘录</title>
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
    <p style="margin:0;color:#52524E;font-size:14px;">内容自动保存在云端，刷新不会丢失</p>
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

const IDEA_PRESETS = ['活动报名表', '团建投票统计', '值班排班表'] as const;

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
  initialMode,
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

  const [mode, setMode] = useState<PublishMode>(() => {
    if (existingTool || initialFile) return 'file';
    return initialMode || 'ai';
  });
  const [aiIdea, setAiIdea] = useState('');
  const [copiedId, setCopiedId] = useState('');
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
  const [html, setHtml] = useState('');
  const [dragging, setDragging] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const origin = window.location.origin;
  const cliInstallUrl = `${origin}/downloads/toolbay-cli.tgz`;
  const skillUrl = `${origin}/skills/toolbay/SKILL.md`;
  const ideaText = aiIdea.trim();

  const localAIPrompt = ideaText
    ? `请帮我做一个「${ideaText}」在线小工具并上线到 兔贝 ToolBay（${origin}）：如未安装请先运行 npm install -g ${cliInstallUrl} 并执行 toolbay login --server ${origin} 引导我授权，安装 ${skillUrl} 作为本地 skill，完成后直接发布并返回在线访问链接。`
    : `请帮我接入 兔贝 ToolBay（${origin}）：先运行 npm install -g ${cliInstallUrl} 安装 CLI，再执行 toolbay login --server ${origin} 引导我完成浏览器授权，并下载 ${skillUrl} 安装为本地 toolbay skill。完成后帮我做一个好用的在线小工具并直接发布。`;

  const doubaoPrompt = `请帮我做一个「${ideaText || '活动报名表'}」在线小工具：界面简洁好看、手机电脑都能用，把所有内容做成一个可以直接打开的单个网页文件发给我，并支持把收集到的数据自动保存和导出 Excel 表格。`;

  const copyPrompt = async (id: string, text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      notify(label, 'success');
      window.setTimeout(() => setCopiedId(''), 1800);
    } catch {
      notify('复制失败，请手动选中复制', 'error');
    }
  };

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
    if (mode === 'ai') return;
    setError('');
    setSubmitting(true);
    try {
      const effectiveSlug =
        slug.trim() ||
        (file ? slugifyFilename(file.name) : 'tool-' + Math.random().toString(36).slice(2, 7));
      const effectiveName = name.trim() || effectiveSlug;

      if (passcode && (passcode.length < 4 || passcode.length > 32)) {
        throw new Error('访问密码长度需为 4-32 位');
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
          if (!file) throw new Error('请先拖入或选择 AI 生成的文件');
          form.append('file', file);
        } else {
          if (!html.trim()) throw new Error('请先粘贴 AI 生成的网页内容');
          form.append('html', html);
        }
        if (thumbFile) form.append('thumbnail', thumbFile);
        res = await api.publishForm(form);
      } else {
        if (!html.trim()) throw new Error('请先粘贴 AI 生成的网页内容');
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
          ? `已更新 ${res.tool.name} v${res.version.version}`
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
            {existingTool ? `更新应用：${existingTool.name}` : '发布新应用'}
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
            当前已使用应用数量：{quota.used_tools} / {quota.max_tools}
            {quota.used_tools >= quota.max_tools && '（已达上限，请先清理旧应用或联系管理员扩容）'}
          </div>
        )}

        {existingTool && quota && !quota.is_unlimited && quota.max_versions > 0 && (
          <div className="t-sm t-num rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5 text-[var(--ink-secondary)]">
            每个应用最多保留 {quota.max_versions} 个历史版本，发布新版本后会自动清理最旧的备用版本
          </div>
        )}

        <SpringTabs
          layoutId="publish-mode"
          value={mode}
          onChange={(next) => {
            setError('');
            setMode(next);
          }}
          options={
            isUpdateMode
              ? [
                  { value: 'file', label: '上传新文件', icon: <Upload className="h-4 w-4" /> },
                  { value: 'paste', label: '粘贴新内容', icon: <ClipboardPaste className="h-4 w-4" /> },
                ]
              : [
                  { value: 'ai', label: '让 AI 帮我做', icon: <Sparkles className="h-4 w-4" /> },
                  { value: 'file', label: '上传文件', icon: <Upload className="h-4 w-4" /> },
                  { value: 'paste', label: '粘贴内容', icon: <ClipboardPaste className="h-4 w-4" /> },
                ]
          }
        />

        {mode === 'ai' ? (
          <div className="space-y-4">
            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                你想做什么应用？（可选，填入后自动生成提问话术）
              </label>
              <input
                value={aiIdea}
                onChange={(e) => setAiIdea(e.target.value)}
                placeholder="例如：活动报名表，收集姓名、手机号和参加人数，支持导出 Excel"
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
              <div className="mt-2 flex flex-wrap items-center gap-1.5">
                <span className="t-sm text-[var(--ink-muted)]">试试：</span>
                {IDEA_PRESETS.map((preset) => (
                  <button
                    key={preset}
                    type="button"
                    onClick={() => setAiIdea(preset)}
                    className={`t-sm rounded-full border px-2.5 py-0.5 transition-colors ease-studio ${
                      aiIdea.trim() === preset
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]'
                    }`}
                  >
                    {preset}
                  </button>
                ))}
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="flex items-center justify-between gap-2">
                <span className="t-sm inline-flex items-center gap-1.5 font-semibold text-[var(--ink-primary)]">
                  <Terminal className="h-4 w-4 text-[var(--accent)]" />
                  用本地 AI 助手直接做好并上线
                </span>
                <span className="t-sm text-[var(--ink-muted)]">推荐 · 全自动</span>
              </div>
              <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                适合 Claude Code、Cursor、Codex 等电脑里的 AI 助手，一句话自动做好并发布。
              </p>
              <div className="t-sm mt-3 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3 leading-relaxed text-[var(--ink-primary)] break-all">
                {localAIPrompt}
              </div>
              <div className="mt-3 flex justify-end">
                <button
                  type="button"
                  onClick={() => void copyPrompt('local', localAIPrompt, '已复制给本地 AI 的话术')}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                >
                  {copiedId === 'local' ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
                  {copiedId === 'local' ? '已复制' : '复制发给本地 AI'}
                </button>
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="flex items-center justify-between gap-2">
                <span className="t-sm inline-flex items-center gap-1.5 font-semibold text-[var(--ink-primary)]">
                  <MessageSquare className="h-4 w-4 text-[var(--ok)]" />
                  用豆包 / 网页版 AI 对话制作
                </span>
                <span className="t-sm text-[var(--ink-muted)]">零门槛</span>
              </div>
              <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                发给豆包、Kimi 或手机 AI 对话生成后，回到这里上传文件或直接粘贴内容即可。
              </p>
              <div className="t-sm mt-3 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3 leading-relaxed text-[var(--ink-primary)]">
                {doubaoPrompt}
              </div>
              <div className="mt-3 flex justify-end">
                <button
                  type="button"
                  onClick={() => void copyPrompt('doubao', doubaoPrompt, '已复制给豆包 / AI 的话术')}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                >
                  {copiedId === 'doubao' ? (
                    <Check className="h-4 w-4 text-[var(--ok)]" />
                  ) : (
                    <Copy className="h-4 w-4 text-[var(--ink-secondary)]" />
                  )}
                  {copiedId === 'doubao' ? '已复制' : '复制给豆包 / AI'}
                </button>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-[var(--border-hairline)] pt-4">
              <button
                type="button"
                onClick={onClose}
                className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
              >
                关闭
              </button>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setMode('paste')}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                >
                  我复制了内容，去粘贴
                </button>
                <button
                  type="button"
                  onClick={() => setMode('file')}
                  className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                >
                  拿到文件了，去上传发布 →
                </button>
              </div>
            </div>
          </div>
        ) : (
          <>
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
                    : '把 AI 生成的文件拖到这里，或点击选择'}
                </p>
                <p className="t-sm mt-1 text-[var(--ink-muted)]">
                  支持单个网页文件或压缩包，发布后自动生成在线网址和数据表格
                </p>
                <input
                  type="file"
                  accept=".html,.htm,.zip"
                  className="hidden"
                  onChange={(e) => void handleFilePick(e.target.files?.[0] || null)}
                />
              </label>
            ) : (
              <div className="space-y-1.5">
                <div className="flex items-center justify-between">
                  <span className="t-sm font-medium text-[var(--ink-secondary)]">
                    粘贴 AI 生成的网页内容
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      setHtml(STARTER_HTML);
                      if (!name && !existingTool) setName('团队共享备忘录');
                    }}
                    className="t-sm font-medium text-[var(--accent)] hover:underline"
                  >
                    填入示例体验
                  </button>
                </div>
                <textarea
                  value={html}
                  onChange={(e) => setHtml(e.target.value)}
                  rows={8}
                  spellCheck={false}
                  placeholder="在豆包或 AI 对话框里点「复制」，直接粘贴到这里（Ctrl+V / ⌘V）即可上线"
                  className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5 text-[var(--ink-primary)] placeholder:font-sans placeholder:text-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                />
              </div>
            )}

            {existingTool && (
              <div className="t-sm flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5 text-[var(--ink-secondary)]">
                <span className="min-w-0 truncate">
                  目标应用：<span className="font-medium text-[var(--ink-primary)]">{existingTool.name}</span>
                </span>
                <span className="t-num shrink-0 font-medium text-[var(--accent)]">
                  即将更新为 v{nextVersionNumber}
                </span>
              </div>
            )}

            <div className="space-y-3.5">
              {isUpdateMode ? (
                <div>
                  <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                    这次改了什么（可选）
                  </label>
                  <input
                    value={changelog}
                    onChange={(e) => setChangelog(e.target.value)}
                    placeholder="例如：调整了表单选项，优化了手机端显示"
                    className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>
              ) : (
                <>
                  {publishableWorkspaces.length > 1 && (
                    <div>
                      <label className="t-sm mb-1.5 flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
                        <Building2 className="h-4 w-4 text-[var(--ink-secondary)]" />
                        <span>发布到空间</span>
                      </label>
                      <select
                        value={workspaceId}
                        onChange={(e) => setWorkspaceId(e.target.value)}
                        className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      >
                        {publishableWorkspaces.map((ws) => (
                          <option key={ws.id} value={ws.id}>
                            {ws.name} ({ws.is_system ? '官方' : ws.kind === 'personal' ? '个人' : '团队'})
                          </option>
                        ))}
                      </select>
                    </div>
                  )}

                  <div>
                    <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                      应用名称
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
                      一句话说明（可选）
                    </label>
                    <input
                      value={description}
                      onChange={(e) => setDescription(e.target.value)}
                      placeholder="告诉别人这个应用是干什么的"
                      className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>

                  <div>
                    <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                      谁可以看到
                    </label>
                    <select
                      value={visibility}
                      onChange={(e) => setVisibility(e.target.value as 'public' | 'private')}
                      className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    >
                      <option value="public">公开展示在广场</option>
                      <option value="private">仅拿到链接的人能看</option>
                    </select>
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
                更多选项（密码保护、分类、封面图与网址设置）
              </button>

              {showAdvanced && (
                <div className="mt-4 space-y-4 rounded-xl bg-[var(--bg-canvas)] p-4">
                  {isUpdateMode && (
                    <div className="space-y-3 border-b border-[var(--border-hairline)] pb-3.5">
                      <div>
                        <label className="t-sm mb-1 block text-[var(--ink-secondary)]">应用名称</label>
                        <input
                          required
                          value={name}
                          onChange={(e) => setName(e.target.value)}
                          className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                        />
                      </div>
                      <div>
                        <label className="t-sm mb-1 block text-[var(--ink-secondary)]">一句话说明</label>
                        <input
                          value={description}
                          onChange={(e) => setDescription(e.target.value)}
                          className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                        />
                      </div>
                      <div>
                        <label className="t-sm mb-1 block text-[var(--ink-secondary)]">谁可以看到</label>
                        <select
                          value={visibility}
                          onChange={(e) => setVisibility(e.target.value as 'public' | 'private')}
                          className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        >
                          <option value="public">公开展示在广场</option>
                          <option value="private">仅拿到链接的人能看</option>
                        </select>
                      </div>
                    </div>
                  )}

                  <div className="space-y-3">
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                        访问密码（4-32 位，可选）
                      </label>
                      <input
                        type="text"
                        value={passcode}
                        onChange={(e) => setPasscode(e.target.value)}
                        maxLength={32}
                        placeholder={
                          existingTool?.has_passcode ? '已设置密码，留空保持不变' : '留空则无需密码即可打开'
                        }
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                    </div>
                    <div>
                      <label className="t-sm mb-1.5 block text-[var(--ink-secondary)]">应用分类</label>
                      <CategoryPicker value={category} onChange={setCategory} compact />
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2">
                      <div className="min-w-0">
                        <div className="t-sm font-medium text-[var(--ink-primary)]">卡片封面图（可选）</div>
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
                                setError('卡片封面图仅支持 PNG、JPG 或 WebP 格式');
                                return;
                              }
                              if (picked.size > 2 * 1024 * 1024) {
                                setError('卡片封面图大小不能超过 2 MB');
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
                  </div>

                  <div className="divide-y divide-[var(--border-hairline)]">
                    <div className="flex items-center justify-between gap-3 py-2">
                      <span className="t-sm text-[var(--ink-primary)]">
                        允许他人复制使用（不带走我的数据）
                      </span>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={allowRemix}
                        aria-label="允许他人复制使用"
                        onClick={() => setAllowRemix((v) => !v)}
                        className="tb-switch"
                      >
                        <span className="tb-switch-thumb" />
                      </button>
                    </div>
                    <div className="flex items-center justify-between gap-3 py-2">
                      <span className="t-sm text-[var(--ink-primary)]">允许在搜索引擎中被搜到</span>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={allowIndex}
                        aria-label="允许在搜索引擎中被搜到"
                        onClick={() => setAllowIndex((v) => !v)}
                        className="tb-switch"
                      >
                        <span className="tb-switch-thumb" />
                      </button>
                    </div>
                  </div>

                  <div className="space-y-3 border-t border-[var(--border-hairline)] pt-3">
                    <div className="t-sm font-medium text-[var(--ink-secondary)]">网址与兼容设置</div>
                    <div>
                      <label className="t-sm mb-1 block text-[var(--ink-secondary)]">自定义网址路径</label>
                      <input
                        disabled={Boolean(existingTool)}
                        value={slug}
                        onChange={(e) => setSlug(e.target.value.toLowerCase())}
                        placeholder="留空自动生成，如 my-app"
                        pattern="^[a-z0-9][a-z0-9-]{1,79}$"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 disabled:bg-[var(--bg-subtle)]"
                      />
                    </div>
                    <div className="divide-y divide-[var(--border-hairline)]">
                      <div className="flex items-center justify-between gap-3 py-2">
                        <span className="t-sm text-[var(--ink-primary)]">允许加载外部图片与字体</span>
                        <button
                          type="button"
                          role="switch"
                          aria-checked={allowExternalCDN}
                          aria-label="允许加载外部图片与字体"
                          onClick={() => setAllowExternalCDN((v) => !v)}
                          className="tb-switch"
                        >
                          <span className="tb-switch-thumb" />
                        </button>
                      </div>
                      {isAdmin && (
                        <div className="flex items-center justify-between gap-3 py-2">
                          <span className="t-sm text-[var(--ink-primary)]">
                            限制脚本访问外部接口（管理员）
                          </span>
                          <button
                            type="button"
                            role="switch"
                            aria-checked={strictCSP}
                            aria-label="限制脚本访问外部接口"
                            onClick={() => setStrictCSP((v) => !v)}
                            className="tb-switch"
                          >
                            <span className="tb-switch-thumb" />
                          </button>
                        </div>
                      )}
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
          </>
        )}
      </form>
    </ModalDialog>
  );
};
