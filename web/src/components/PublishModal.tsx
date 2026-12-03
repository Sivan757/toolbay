import React, { useState } from 'react';
import { FileCode2, Upload, X, ShieldCheck, AlertCircle } from 'lucide-react';
import { api } from '../api';
import type { ToolItem, VersionItem } from '../types';

interface PublishModalProps {
  existingTool?: ToolItem | null;
  onClose: () => void;
  onPublished: (tool: ToolItem, version: VersionItem) => void;
}

const SAMPLE_HTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>我的在线小工具</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 640px; margin: 40px auto; padding: 0 16px; color: #0f172a; }
    input, button { padding: 8px 12px; border-radius: 8px; border: 1px solid #cbd5e1; }
    button { background: #0f172a; color: #fff; border: none; cursor: pointer; }
  </style>
</head>
<body>
  <h2>在线记事本（ToolBay SDK 示例）</h2>
  <form id="f" style="display:flex;gap:8px;margin:16px 0;">
    <input id="txt" placeholder="写一条记录..." required style="flex:1;" />
    <button type="submit">保存</button>
  </form>
  <ul id="list"></ul>
  <script>
    const notes = ToolBay.table('notes');
    async function load() {
      const items = await notes.list();
      document.getElementById('list').innerHTML = items.map(i => '<li>' + (i.data?.text || '') + '</li>').join('');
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

export const PublishModal: React.FC<PublishModalProps> = ({
  existingTool,
  onClose,
  onPublished,
}) => {
  const [mode, setMode] = useState<'file' | 'paste'>('file');
  const [slug, setSlug] = useState(existingTool?.slug || '');
  const [name, setName] = useState(existingTool?.name || '');
  const [description, setDescription] = useState(existingTool?.description || '');
  const [category, setCategory] = useState(existingTool?.category || '效率工具');
  const [changelog, setChangelog] = useState('');
  const [visibility, setVisibility] = useState<'public' | 'private'>(
    existingTool?.visibility || 'public'
  );
  const [strictCSP, setStrictCSP] = useState(existingTool?.strict_csp ?? true);
  const [allowExternalCDN, setAllowExternalCDN] = useState(
    existingTool?.allow_external_cdn ?? false
  );
  const [file, setFile] = useState<File | null>(null);
  const [html, setHtml] = useState(SAMPLE_HTML);
  const [dragging, setDragging] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const handleFilePick = (picked: File | null) => {
    if (!picked) return;
    setFile(picked);
    if (!existingTool && !slug) {
      const base = picked.name
        .replace(/\.(html?|zip)$/i, '')
        .toLowerCase()
        .replace(/[^a-z0-9-]+/g, '-')
        .replace(/^-+|-+$/g, '');
      if (base.length >= 2) setSlug(base);
    }
    if (!existingTool && !name) {
      setName(picked.name.replace(/\.(html?|zip)$/i, ''));
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      let res: { tool: ToolItem; version: VersionItem };
      if (mode === 'file') {
        if (!file) {
          throw new Error('请先选择或拖入 .html / .zip 文件');
        }
        const form = new FormData();
        form.append('slug', slug.trim());
        form.append('name', name.trim());
        form.append('description', description.trim());
        form.append('category', category.trim());
        form.append('changelog', changelog.trim());
        form.append('visibility', visibility);
        form.append('strict_csp', String(strictCSP));
        form.append('allow_external_cdn', String(allowExternalCDN));
        form.append('file', file);
        res = await api.publishForm(form);
      } else {
        if (!html.trim()) {
          throw new Error('请粘贴 HTML 内容');
        }
        res = await api.publishJSON({
          slug: slug.trim(),
          name: name.trim(),
          description: description.trim(),
          category: category.trim(),
          changelog: changelog.trim(),
          visibility,
          strict_csp: strictCSP,
          allow_external_cdn: allowExternalCDN,
          html,
        });
      }
      onPublished(res.tool, res.version);
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-2xl overflow-y-auto rounded-2xl bg-white shadow-2xl border border-slate-200">
        <div className="flex items-center justify-between border-b border-slate-200 px-6 py-4">
          <div>
            <h2 className="text-lg font-semibold text-slate-900">
              {existingTool ? `发布新版本 · ${existingTool.name}` : '发布微应用 / 单 HTML 工具'}
            </h2>
            <p className="text-xs text-slate-500 mt-0.5">
              自动生成不可变版本并注入 window.ToolBay 在线数据 SDK
            </p>
          </div>
          <button
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4 p-6">
          <div className="inline-flex rounded-xl bg-slate-100 p-1">
            <button
              type="button"
              onClick={() => setMode('file')}
              className={`flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-sm font-medium transition ${
                mode === 'file' ? 'bg-white text-slate-900 shadow-xs' : 'text-slate-600'
              }`}
            >
              <Upload className="h-4 w-4" /> 上传 HTML / ZIP 包
            </button>
            <button
              type="button"
              onClick={() => setMode('paste')}
              className={`flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-sm font-medium transition ${
                mode === 'paste' ? 'bg-white text-slate-900 shadow-xs' : 'text-slate-600'
              }`}
            >
              <FileCode2 className="h-4 w-4" /> 直接粘贴 HTML 代码
            </button>
          </div>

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
                handleFilePick(e.dataTransfer.files?.[0] || null);
              }}
              className={`flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed p-6 text-center transition ${
                dragging
                  ? 'border-blue-500 bg-blue-50'
                  : 'border-slate-300 bg-slate-50/70 hover:border-slate-400'
              }`}
            >
              <Upload className="h-8 w-8 text-slate-400" />
              <p className="mt-2 text-sm font-medium text-slate-700">
                {file ? `已选择：${file.name} (${(file.size / 1024).toFixed(1)} KB)` : '拖拽单个 .html 或前端构建 .zip 到这里，或点击选择'}
              </p>
              <p className="mt-1 text-xs text-slate-500">
                ZIP 支持自动剥离单层 dist/ 目录，校验防路径穿越与大小限制 (20MB)
              </p>
              <input
                type="file"
                accept=".html,.htm,.zip"
                className="hidden"
                onChange={(e) => handleFilePick(e.target.files?.[0] || null)}
              />
            </label>
          ) : (
            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-600">
                HTML 源码（将保存为 index.html）
              </label>
              <textarea
                value={html}
                onChange={(e) => setHtml(e.target.value)}
                rows={9}
                className="w-full rounded-xl border border-slate-300 bg-slate-950 p-3 font-mono text-xs text-slate-100 focus:border-blue-500 focus:outline-none"
              />
            </div>
          )}

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">
                唯一标识 Slug *
              </label>
              <input
                required
                disabled={Boolean(existingTool)}
                value={slug}
                onChange={(e) => setSlug(e.target.value.toLowerCase())}
                placeholder="例如：team-lunch"
                pattern="^[a-z0-9][a-z0-9-]{1,79}$"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm disabled:bg-slate-100"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">
                工具名称 *
              </label>
              <input
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="例如：团队午餐拼单助手"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">分类标签</label>
              <input
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                placeholder="团队协作 / 研发效能 / 数据看板"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">可见性</label>
              <select
                value={visibility}
                onChange={(e) => setVisibility(e.target.value as 'public' | 'private')}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="public">公开（工具广场可见）</option>
                <option value="private">仅管理员可见（仍可通过直链分享）</option>
              </select>
            </div>
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-slate-600">工具简介</label>
            <input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="一句话说明工具用途..."
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-slate-600">版本更新说明</label>
            <input
              value={changelog}
              onChange={(e) => setChangelog(e.target.value)}
              placeholder="例如：v2 新增 CSV 导出与图表统计"
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>

          <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 space-y-2">
            <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-700">
              <ShieldCheck className="h-4 w-4 text-emerald-600" /> 内网安全策略
            </div>
            <label className="flex items-center gap-2 text-xs text-slate-700">
              <input
                type="checkbox"
                checked={strictCSP}
                onChange={(e) => setStrictCSP(e.target.checked)}
                className="rounded border-slate-300"
              />
              开启严格 CSP（强制 <code className="rounded bg-white px-1">connect-src 'self'</code>，阻止恶意脚本把数据外发到公网）
            </label>
            <label className="flex items-center gap-2 text-xs text-slate-700">
              <input
                type="checkbox"
                checked={allowExternalCDN}
                onChange={(e) => setAllowExternalCDN(e.target.checked)}
                className="rounded border-slate-300"
              />
              允许加载 HTTPS 外部静态 CDN（脚本/样式/字体，仍保持数据接口不外泄）
            </label>
          </div>

          {error && (
            <div className="flex items-center gap-2 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">
              <AlertCircle className="h-4 w-4 shrink-0" />
              <span>{error}</span>
            </div>
          )}

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="rounded-lg bg-slate-900 px-5 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50"
            >
              {submitting ? '正在校验并发布...' : '立即发布上线'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
