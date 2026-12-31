import React from 'react';
import { Check, ChevronDown, ChevronRight, Copy, Package, Trash2, X } from 'lucide-react';
import { api } from '../../api';
import { ModalDialog } from '../ModalDialog';
import { SpringTabs } from '../motion';
import { draftsToObj, formatBytes } from './useDataWorkspaceController';
import type { DataWorkspaceController } from './useDataWorkspaceController';

export const DataModalsAndBlobsSection: React.FC<{ ctrl: DataWorkspaceController }> = ({ ctrl }) => {
  const {
    slug,
    notify,
    blobs,
    copiedBlobKey,
    selectedTable,
    loading,
    rowModalOpen,
    setRowModalOpen,
    editingRow,
    targetTableInput,
    setTargetTableInput,
    editorMode,
    setEditorMode,
    fields,
    setFields,
    newColName,
    setNewColName,
    rawJson,
    setRawJson,
    kvModalOpen,
    setKvModalOpen,
    kvKey,
    setKvKey,
    kvText,
    setKvText,
    setConfirmState,
    loadSummary,
    handleSaveRow,
    handleSaveKV,
    handleCopyBlobURL,
  } = ctrl;

  const [blobsExpanded, setBlobsExpanded] = React.useState(false);
  const showBlobsBody = blobsExpanded || blobs.items.length > 0;

  return (
    <>
      {/* Versioned Blobs Hosting Section (collapsed single-row bar when empty) */}
      <section className="mt-6 overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        {!loading && blobs.items.length === 0 ? (
          <button
            type="button"
            onClick={() => setBlobsExpanded((v) => !v)}
            aria-expanded={showBlobsBody}
            className="flex w-full items-center justify-between gap-3 px-5 py-3.5 text-left transition-colors ease-studio hover:bg-[var(--bg-canvas)]"
          >
            <span className="t-sm inline-flex items-center gap-2 font-medium text-[var(--ink-secondary)]">
              {showBlobsBody ? (
                <ChevronDown className="h-4 w-4 text-[var(--ink-muted)]" />
              ) : (
                <ChevronRight className="h-4 w-4 text-[var(--ink-muted)]" />
              )}
              <Package className="h-4 w-4 text-[var(--ink-muted)]" />
              <span>附件与文件包（暂无）</span>
            </span>
            <span className="t-sm text-[var(--ink-muted)]">{showBlobsBody ? '收起' : '展开'}</span>
          </button>
        ) : (
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-5 py-4">
            <div className="min-w-0">
              <h3 className="t-heading flex items-center gap-2">
                <Package className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                <span>附件与文件包</span>
              </h3>
              <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
                查看与管理应用附带的下载文件包及版本链接
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="t-sm t-num rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1 font-medium text-[var(--ink-primary)]">
                总存储：{formatBytes(blobs.total_bytes)}
              </span>
              <span className="t-sm t-num rounded-lg bg-[var(--bg-subtle)] px-2.5 py-1 text-[var(--ink-secondary)]">
                {blobs.items.length} 个包
              </span>
            </div>
          </div>
        )}

        {loading && blobs.items.length === 0 ? (
          <div className="t-body py-12 text-center text-[var(--ink-muted)]">正在加载文件包列表...</div>
        ) : blobs.items.length === 0 ? (
          showBlobsBody && (
            <div className="border-t border-[var(--border-hairline)] px-6 py-10 text-center">
              <p className="t-body font-medium text-[var(--ink-primary)]">暂无托管附件或文件包</p>
              <p className="t-sm mx-auto mt-1.5 max-w-md text-[var(--ink-secondary)]">
                应用附带的可下载文件会集中展示在这里，方便查看大小并复制下载链接。
              </p>
            </div>
          )
        ) : (
          <div className="divide-y divide-[var(--border-hairline)]">
            {blobs.items.map((pkg) => (
              <div key={pkg.package_id} className="p-5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="t-heading t-mono break-all text-[var(--ink-primary)]">
                        {pkg.package_id}
                      </span>
                      {pkg.latest && (
                        <span className="t-sm t-mono rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                          latest: {pkg.latest}
                        </span>
                      )}
                    </div>
                    {pkg.description && (
                      <p className="t-body text-[var(--ink-secondary)]">{pkg.description}</p>
                    )}
                    <div className="t-sm t-num flex flex-wrap items-center gap-x-3 gap-y-1 text-[var(--ink-muted)]">
                      <span>作者：{pkg.owner_name || pkg.owner_id || '-'}</span>
                      <span>{pkg.release_count} 个版本</span>
                      <span>合计 {formatBytes(pkg.total_bytes)}</span>
                      {pkg.updated && <span>更新于 {pkg.updated.slice(0, 10)}</span>}
                    </div>
                  </div>
                </div>

                {pkg.versions && pkg.versions.length > 0 && (
                  <div className="mt-4 divide-y divide-[var(--border-hairline)] rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
                    {pkg.versions.map((ver) => {
                      const blobKey = `${pkg.package_id}@${ver.version}`;
                      const copyTarget =
                        ver.url || (ver.version === pkg.latest ? pkg.latest_url : '') || '';
                      const isCopied = copiedBlobKey === blobKey;
                      const shortSha = ver.sha256 ? ver.sha256.slice(0, 12) : '-';

                      return (
                        <div
                          key={blobKey}
                          className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
                        >
                          <div className="min-w-0 flex-1 space-y-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="t-sm t-mono rounded bg-[var(--bg-surface)] px-2 py-0.5 font-semibold text-[var(--ink-primary)]">
                                {ver.version}
                              </span>
                              {ver.version === pkg.latest && (
                                <span className="t-sm rounded bg-[var(--mint-soft)] px-2 py-0.5 font-medium text-[var(--ok)]">
                                  最新
                                </span>
                              )}
                              <span className="t-sm t-mono truncate text-[var(--ink-primary)]">
                                {ver.filename}
                              </span>
                            </div>
                            <div className="t-sm t-num flex flex-wrap items-center gap-x-3 gap-y-1 text-[var(--ink-muted)]">
                              <span>{formatBytes(ver.size)}</span>
                              <span className="t-mono" title={ver.sha256}>
                                校验码 {shortSha}
                              </span>
                              {ver.released_at && <span>{ver.released_at.slice(0, 10)}</span>}
                              {ver.changelog && (
                                <span className="text-[var(--ink-secondary)]">{ver.changelog}</span>
                              )}
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-2">
                            {copyTarget && (
                              <button
                                type="button"
                                onClick={() => void handleCopyBlobURL(blobKey, copyTarget)}
                                className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                              >
                                {isCopied ? (
                                  <>
                                    <Check className="h-3.5 w-3.5 text-[var(--ok)]" />
                                    已复制
                                  </>
                                ) : (
                                  <>
                                    <Copy className="h-3.5 w-3.5 text-[var(--ink-secondary)]" />
                                    复制链接
                                  </>
                                )}
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() =>
                                setConfirmState({
                                  title: `删除压缩包版本 ${pkg.package_id} (${ver.version})`,
                                  description: `确定要删除 ${ver.filename}（${ver.version}）吗？删除后该版本链接将失效且无法恢复。`,
                                  onConfirm: async () => {
                                    await api.deleteToolBlob(slug, pkg.package_id, ver.version);
                                    notify(`已删除 ${pkg.package_id} ${ver.version}`, 'success');
                                    setConfirmState(null);
                                    await loadSummary(selectedTable || undefined);
                                  },
                                })
                              }
                              className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--danger)]/35 bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/5"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                              删除
                            </button>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Visual Row Editor Modal */}
      <ModalDialog
        open={rowModalOpen}
        onClose={() => setRowModalOpen(false)}
        lightDismiss={false}
        ariaLabelledBy="data-row-modal-title"
        className="w-full max-w-lg"
      >
        <form
          onSubmit={handleSaveRow}
          className="min-h-0 flex-1 overflow-y-auto p-6"
        >
          <div className="flex items-center justify-between">
            <h3 id="data-row-modal-title" className="t-heading">
              {editingRow ? '编辑记录' : '新增记录'}
            </h3>
              <div className="flex items-center gap-2">
                <SpringTabs
                  layoutId="row-editor-mode"
                  size="sm"
                  value={editorMode}
                  onChange={(m) => {
                    if (m === 'json') {
                      setRawJson(JSON.stringify(draftsToObj(fields), null, 2));
                    }
                    setEditorMode(m);
                  }}
                  options={[
                    { value: 'form', label: '表单编辑' },
                    { value: 'json', label: '代码编辑' },
                  ]}
                />
                <button
                  type="button"
                  onClick={() => setRowModalOpen(false)}
                  className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>

            {!editingRow && (
              <div className="mt-4">
                <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                  目标数据表
                </label>
                <input
                  required
                  value={targetTableInput}
                  onChange={(e) => setTargetTableInput(e.target.value)}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
                />
              </div>
            )}

            {editorMode === 'form' ? (
              <div className="mt-4 space-y-3">
                {fields.map((f, idx) => (
                  <div key={f.key} className="space-y-1">
                    <div className="flex items-center justify-between">
                      <label className="t-sm font-medium text-[var(--ink-primary)]">{f.key}</label>
                      {fields.length > 1 && (
                        <button
                          type="button"
                          onClick={() =>
                            setFields((prev) => prev.filter((_, i) => i !== idx))
                          }
                          aria-label={`移除字段 ${f.key}`}
                          className="text-[var(--ink-muted)] hover:text-[var(--danger)]"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      )}
                    </div>
                    {f.kind === 'boolean' ? (
                      <select
                        value={f.value}
                        onChange={(e) =>
                          setFields((prev) =>
                            prev.map((item, i) =>
                              i === idx ? { ...item, value: e.target.value } : item
                            )
                          )
                        }
                        className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2"
                      >
                        <option value="true">是</option>
                        <option value="false">否</option>
                      </select>
                    ) : (
                      <input
                        type={f.kind === 'number' ? 'number' : 'text'}
                        step="any"
                        value={f.value}
                        onChange={(e) =>
                          setFields((prev) =>
                            prev.map((item, i) =>
                              i === idx ? { ...item, value: e.target.value } : item
                            )
                          )
                        }
                        className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2"
                      />
                    )}
                  </div>
                ))}

                <div className="flex items-center gap-2 border-t border-[var(--border-hairline)] pt-3">
                  <input
                    value={newColName}
                    onChange={(e) => setNewColName(e.target.value)}
                    placeholder="添加新字段名..."
                    className="t-sm flex-1 rounded-lg border border-[var(--border-hairline)] px-3 py-1.5"
                  />
                  <button
                    type="button"
                    onClick={() => {
                      const k = newColName.trim();
                      if (!k || fields.some((x) => x.key === k)) return;
                      setFields((prev) => [...prev, { key: k, value: '', kind: 'text' }]);
                      setNewColName('');
                    }}
                    className="t-sm rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
                  >
                    + 添加字段
                  </button>
                </div>
              </div>
            ) : (
              <textarea
                rows={9}
                value={rawJson}
                onChange={(e) => setRawJson(e.target.value)}
                className="t-sm t-mono mt-4 w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3"
              />
            )}

            <div className="mt-6 flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setRowModalOpen(false)}
                className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)]"
              >
                取消
              </button>
              <button
                type="submit"
                className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
              >
                保存记录
              </button>
            </div>
        </form>
      </ModalDialog>

      {/* KV Editor Modal */}
      <ModalDialog
        open={kvModalOpen}
        onClose={() => setKvModalOpen(false)}
        lightDismiss={false}
        ariaLabelledBy="data-kv-modal-title"
        className="w-full max-w-lg"
      >
        <form
          onSubmit={handleSaveKV}
          className="min-h-0 flex-1 overflow-y-auto p-6 space-y-4"
        >
          <div className="flex items-center justify-between">
            <h3 id="data-kv-modal-title" className="t-heading">编辑应用参数</h3>
              <button
                type="button"
                onClick={() => setKvModalOpen(false)}
                className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                参数名称
              </label>
              <input
                required
                value={kvKey}
                onChange={(e) => setKvKey(e.target.value)}
                placeholder="例如：notice_text"
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
              />
            </div>
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                参数内容
              </label>
              <textarea
                rows={7}
                value={kvText}
                onChange={(e) => setKvText(e.target.value)}
                className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3"
              />
            </div>
            <div className="flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setKvModalOpen(false)}
                className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)]"
              >
                取消
              </button>
              <button
                type="submit"
                className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
              >
                保存配置
              </button>
            </div>
        </form>
      </ModalDialog>
    </>
  );
};
