import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Check, Code2, FileCode, Plus, RefreshCw, Save } from 'lucide-react';

import { api } from '../../api';
import type { ToolItem, VersionFileItem, VersionItem } from '../../types';
import { useToast } from '../Toast';

export interface LiveSplitSourceEditorProps {
  slug: string;
  tool: ToolItem;
  baseVersion: number;
  previewUrl: string;
  iframeKey: number;
  onPublished: (nextTool: ToolItem, nextVersion: VersionItem) => void;
  onRefreshPreview: () => void;
}

export const LiveSplitSourceEditor: React.FC<LiveSplitSourceEditorProps> = ({
  slug,
  tool,
  baseVersion,
  previewUrl,
  iframeKey,
  onPublished,
  onRefreshPreview,
}) => {
  const { notify } = useToast();
  const [files, setFiles] = useState<VersionFileItem[]>([]);
  const [activeVersion, setActiveVersion] = useState<number>(baseVersion || tool.active_version);
  const [loadingTree, setLoadingTree] = useState(true);
  const [selectedPath, setSelectedPath] = useState('');
  const [loadingFile, setLoadingFile] = useState(false);
  const [originals, setOriginals] = useState<Record<string, string>>({});
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [newFilePath, setNewFilePath] = useState('');
  const [addingFile, setAddingFile] = useState(false);
  const [changelog, setChangelog] = useState('');
  const [saving, setSaving] = useState(false);

  const loadFileContent = useCallback(
    async (ver: number, relPath: string) => {
      setSelectedPath(relPath);
      if (drafts[relPath] !== undefined) return;
      setLoadingFile(true);
      try {
        const res = await api.readVersionFile(slug, ver, relPath);
        setOriginals((prev) => ({ ...prev, [relPath]: res.content }));
        setDrafts((prev) => ({ ...prev, [relPath]: res.content }));
      } catch (err) {
        notify(err instanceof Error ? err.message : `读取 ${relPath} 失败`, 'error');
      } finally {
        setLoadingFile(false);
      }
    },
    [slug, drafts, notify]
  );

  const loadTree = useCallback(
    async (ver: number) => {
      setLoadingTree(true);
      try {
        const res = await api.listVersionFiles(slug, ver);
        setFiles(res.files || []);
        setActiveVersion(res.version);
        setOriginals({});
        setDrafts({});
        const firstEditable =
          res.files.find((f) => f.path === res.entry_file && f.editable) ||
          res.files.find((f) => f.editable);
        if (firstEditable) {
          setSelectedPath(firstEditable.path);
          setLoadingFile(true);
          try {
            const contentRes = await api.readVersionFile(slug, res.version, firstEditable.path);
            setOriginals({ [firstEditable.path]: contentRes.content });
            setDrafts({ [firstEditable.path]: contentRes.content });
          } finally {
            setLoadingFile(false);
          }
        } else {
          setSelectedPath('');
        }
      } catch (err) {
        notify(err instanceof Error ? err.message : '加载源码文件树失败', 'error');
      } finally {
        setLoadingTree(false);
      }
    },
    [slug, notify]
  );

  useEffect(() => {
    void loadTree(baseVersion || tool.active_version || 0);
  }, [slug, baseVersion, tool.active_version, loadTree]);

  const dirtyPaths = useMemo(() => {
    return Object.keys(drafts).filter((p) => drafts[p] !== originals[p]);
  }, [drafts, originals]);

  const handlePublishHotEdit = useCallback(async () => {
    if (saving || dirtyPaths.length === 0) return;
    setSaving(true);
    try {
      const changedFiles: Record<string, string> = {};
      for (const p of dirtyPaths) {
        changedFiles[p] = drafts[p];
      }
      const res = await api.hotEditVersion(slug, activeVersion, {
        files: changedFiles,
        changelog: changelog.trim() || undefined,
        activate: true,
      });
      setOriginals((prev) => ({ ...prev, ...changedFiles }));
      setChangelog('');
      setActiveVersion(res.version.version);
      onPublished(res.tool, res.version);
      notify(`已发布并上线 v${res.version.version}，右侧沙箱已同步刷新`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '在线热改发版失败', 'error');
    } finally {
      setSaving(false);
    }
  }, [saving, dirtyPaths, drafts, slug, activeVersion, changelog, onPublished, notify]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
        e.preventDefault();
        void handlePublishHotEdit();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [handlePublishHotEdit]);

  const handleAddNewFile = (e: React.FormEvent) => {
    e.preventDefault();
    const clean = newFilePath.trim().replace(/^\/+/, '');
    if (!clean) return;
    if (!files.some((f) => f.path === clean)) {
      setFiles((prev) => [
        ...prev,
        { path: clean, size: 0, hash: '', mime: 'text/plain', editable: true },
      ]);
    }
    setDrafts((prev) => ({ ...prev, [clean]: prev[clean] ?? '' }));
    setSelectedPath(clean);
    setNewFilePath('');
    setAddingFile(false);
  };

  const currentCode = selectedPath ? (drafts[selectedPath] ?? '') : '';

  return (
    <div className="tb-animate-slide-up mx-auto max-w-[1440px] px-4 py-4 sm:px-6">
      {/* Editor toolbar */}
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <span className="t-sm inline-flex items-center gap-1.5 font-semibold text-[var(--ink-primary)]">
            <Code2 className="h-4 w-4 text-[var(--accent)]" />
            Live Split Studio
          </span>
          <span className="t-sm t-num rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-secondary)]">
            基线 v{activeVersion} → 保存为 v{tool.latest_version + 1}
          </span>
          {dirtyPaths.length > 0 ? (
            <span className="t-sm rounded-md bg-[var(--amber-soft)] px-2 py-0.5 font-medium text-[var(--warn)]">
              {dirtyPaths.length} 个文件待发布
            </span>
          ) : (
            <span className="t-sm inline-flex items-center gap-1 text-[var(--ok)]">
              <Check className="h-3.5 w-3.5" /> 与线上一致
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            value={changelog}
            onChange={(e) => setChangelog(e.target.value)}
            placeholder="可选：本次热改说明..."
            className="t-sm w-48 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none sm:w-56"
          />
          <button
            type="button"
            onClick={onRefreshPreview}
            className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
          >
            <RefreshCw className="h-3.5 w-3.5" /> 刷新预览
          </button>
          <button
            type="button"
            disabled={saving || dirtyPaths.length === 0}
            onClick={() => void handlePublishHotEdit()}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-1.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-45"
          >
            <Save className="h-3.5 w-3.5" />
            {saving ? '发布中...' : '保存并发布 (⌘S)'}
          </button>
        </div>
      </div>

      {/* Split panes: Left source editor + Right live sandbox preview */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="flex min-h-[640px] flex-col overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
          {/* File tabs & add file */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2">
            <div className="flex flex-wrap items-center gap-1.5">
              {loadingTree ? (
                <span className="t-sm text-[var(--ink-muted)]">加载文件列表...</span>
              ) : (
                files.map((f) => {
                  const isDirty = drafts[f.path] !== undefined && drafts[f.path] !== originals[f.path];
                  const isActive = selectedPath === f.path;
                  return (
                    <button
                      key={f.path}
                      type="button"
                      disabled={!f.editable}
                      onClick={() => void loadFileContent(activeVersion, f.path)}
                      className={`t-sm t-mono inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 transition-colors ${
                        isActive
                          ? 'bg-[var(--bg-surface)] font-semibold text-[var(--ink-primary)] shadow-xs'
                          : 'text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                      } disabled:cursor-not-allowed disabled:opacity-45`}
                    >
                      <FileCode className="h-3.5 w-3.5 shrink-0 text-[var(--ink-muted)]" />
                      <span>{f.path}</span>
                      {isDirty && <span className="h-1.5 w-1.5 rounded-full bg-[var(--warn)]" />}
                    </button>
                  );
                })
              )}
            </div>

            {addingFile ? (
              <form onSubmit={handleAddNewFile} className="flex items-center gap-1.5">
                <input
                  autoFocus
                  value={newFilePath}
                  onChange={(e) => setNewFilePath(e.target.value)}
                  placeholder="如 app.js / style.css"
                  className="t-sm t-mono w-36 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-1"
                />
                <button
                  type="submit"
                  className="t-sm rounded-lg bg-[var(--ink-primary)] px-2.5 py-1 font-medium text-white"
                >
                  确定
                </button>
              </form>
            ) : (
              <button
                type="button"
                onClick={() => setAddingFile(true)}
                className="t-sm inline-flex items-center gap-1 rounded-lg px-2 py-1 font-medium text-[var(--accent)] hover:bg-[var(--accent-soft)]"
              >
                <Plus className="h-3.5 w-3.5" /> 新建文件
              </button>
            )}
          </div>

          {/* Code editing surface */}
          {loadingFile ? (
            <div className="t-sm flex flex-1 items-center justify-center text-[var(--ink-muted)]">
              正在读取 CAS 源码...
            </div>
          ) : selectedPath ? (
            <textarea
              value={currentCode}
              onChange={(e) =>
                setDrafts((prev) => ({
                  ...prev,
                  [selectedPath]: e.target.value,
                }))
              }
              onKeyDown={(e) => {
                if (e.key === 'Tab') {
                  e.preventDefault();
                  const el = e.currentTarget;
                  const start = el.selectionStart;
                  const end = el.selectionEnd;
                  const next = currentCode.slice(0, start) + '  ' + currentCode.slice(end);
                  setDrafts((prev) => ({ ...prev, [selectedPath]: next }));
                  window.requestAnimationFrame(() => {
                    el.selectionStart = el.selectionEnd = start + 2;
                  });
                }
              }}
              spellCheck={false}
              aria-label={`编辑源码 ${selectedPath}`}
              className="t-sm t-mono flex-1 resize-none bg-[var(--bg-surface)] p-4 leading-relaxed text-[var(--ink-primary)] focus:outline-none"
            />
          ) : (
            <div className="t-sm flex flex-1 items-center justify-center text-[var(--ink-muted)]">
              当前版本无可在线编辑的文本源码文件
            </div>
          )}
        </div>

        {/* Live Sandbox Preview */}
        <div className="flex min-h-[640px] flex-col overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
          <div className="flex items-center justify-between border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-2">
            <span className="t-sm font-medium text-[var(--ink-secondary)]">实时沙箱预览（v{tool.active_version}）</span>
            <span className="t-sm t-mono truncate max-w-[260px] text-[var(--ink-muted)]">{previewUrl}</span>
          </div>
          <iframe
            key={`split-${previewUrl}-${iframeKey}`}
            src={previewUrl}
            title={`${tool.name} 分屏实时预览`}
            sandbox="allow-scripts allow-forms allow-downloads allow-popups allow-modals"
            className="w-full flex-1 border-0 bg-white"
          />
        </div>
      </div>
    </div>
  );
};
