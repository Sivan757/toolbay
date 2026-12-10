import React, { useEffect, useMemo, useState } from 'react';
import { Check, Copy, Download, Package, Plus, Search, Shield, Table2, Trash2, X } from 'lucide-react';
import { api } from '../api';
import { ConfirmDialog } from './ConfirmDialog';
import { SpringTabs } from './motion';
import { useToast } from './Toast';
import type {
  BlobListResponse,
  DataSummary,
  KVEntry,
  RowItem,
  TableACLMode,
  ToolItem,
} from '../types';

interface DataWorkspaceProps {
  slug: string;
  tableAcl?: Record<string, TableACLMode>;
  onToolUpdated?: (tool: ToolItem) => void;
}

const ACL_LABELS: Record<TableACLMode, { short: string; full: string; badgeClass: string }> = {
  read_write: {
    short: '公开读写',
    full: '公开读写',
    badgeClass: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]',
  },
  append_only: {
    short: '仅追加',
    full: '仅追加 (append_only)',
    badgeClass: 'bg-[var(--accent-soft)] text-[var(--accent)]',
  },
  read_only: {
    short: '公开只读',
    full: '公开只读 (read_only)',
    badgeClass: 'bg-[var(--amber-soft)] text-[var(--warn)]',
  },
};

interface FieldDraft {
  key: string;
  value: string;
  kind: 'text' | 'number' | 'boolean';
}

export const DataWorkspace: React.FC<DataWorkspaceProps> = ({
  slug,
  tableAcl,
  onToolUpdated,
}) => {
  const { notify } = useToast();
  const [summary, setSummary] = useState<DataSummary>({ tables: [], kv: [] });
  const [blobs, setBlobs] = useState<BlobListResponse>({ items: [], total_bytes: 0 });
  const [copiedBlobKey, setCopiedBlobKey] = useState('');
  const [aclMap, setAclMap] = useState<Record<string, TableACLMode>>(tableAcl || {});
  const [selectedTable, setSelectedTable] = useState('');
  const [rows, setRows] = useState<RowItem[]>([]);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);
  const [aclSavingTable, setAclSavingTable] = useState('');
  const [ruleTableName, setRuleTableName] = useState('');
  const [ruleMode, setRuleMode] = useState<TableACLMode>('append_only');
  const [ruleSaving, setRuleSaving] = useState(false);

  // Visual row drawer/modal
  const [rowModalOpen, setRowModalOpen] = useState(false);
  const [editingRow, setEditingRow] = useState<RowItem | null>(null);
  const [targetTableInput, setTargetTableInput] = useState('');
  const [editorMode, setEditorMode] = useState<'form' | 'json'>('form');
  const [fields, setFields] = useState<FieldDraft[]>([]);
  const [newColName, setNewColName] = useState('');
  const [rawJson, setRawJson] = useState('{}');

  // KV modal
  const [kvModalOpen, setKvModalOpen] = useState(false);
  const [kvKey, setKvKey] = useState('');
  const [kvText, setKvText] = useState('');

  // Confirm delete
  const [confirmState, setConfirmState] = useState<{
    title: string;
    description: string;
    onConfirm: () => Promise<void>;
  } | null>(null);
  const [confirmLoading, setConfirmLoading] = useState(false);

  useEffect(() => {
    if (tableAcl !== undefined) {
      setAclMap(tableAcl);
    }
  }, [tableAcl]);

  const loadSummary = async (keepTable?: string) => {
    setLoading(true);
    try {
      const [s, blobRes, toolRes] = await Promise.all([
        api.getDataSummary(slug),
        api.listToolBlobs(slug).catch((): BlobListResponse => ({ items: [], total_bytes: 0 })),
        tableAcl === undefined ? api.getTool(slug).catch(() => null) : Promise.resolve(null),
      ]);
      setSummary(s);
      setBlobs({
        items: Array.isArray(blobRes?.items) ? blobRes.items : [],
        total_bytes: typeof blobRes?.total_bytes === 'number' ? blobRes.total_bytes : 0,
      });
      const latestAcl = toolRes ? toolRes.tool.table_acl || {} : aclMap;
      if (toolRes) {
        setAclMap(latestAcl);
      }
      const nextTable =
        keepTable || selectedTable || s.tables[0]?.name || Object.keys(latestAcl)[0] || '';
      if (nextTable) {
        setSelectedTable(nextTable);
        const r = await api.listRows(slug, nextTable);
        setRows(r.items);
      } else {
        setSelectedTable('');
        setRows([]);
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '加载数据失败', 'error');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadSummary();
  }, [slug]);

  const allTables = useMemo(() => {
    const map = new Map<string, { name: string; row_count: number; mode: TableACLMode }>();
    for (const t of summary.tables) {
      map.set(t.name, {
        name: t.name,
        row_count: t.row_count,
        mode: aclMap[t.name] || 'read_write',
      });
    }
    for (const [name, mode] of Object.entries(aclMap)) {
      if (!map.has(name)) {
        map.set(name, { name, row_count: 0, mode });
      }
    }
    return Array.from(map.values());
  }, [summary.tables, aclMap]);

  const currentTableMode: TableACLMode = selectedTable
    ? aclMap[selectedTable] || 'read_write'
    : 'read_write';

  const handleChangeTableACL = async (tableName: string, mode: TableACLMode) => {
    const clean = tableName.trim();
    if (!clean) return;
    setAclSavingTable(clean);
    try {
      const res = await api.setTableACL(slug, clean, mode);
      setAclMap(res.tool.table_acl || {});
      onToolUpdated?.(res.tool);
      notify(`已将 ${clean} 设为${ACL_LABELS[mode].full}`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '设置表权限失败', 'error');
    } finally {
      setAclSavingTable('');
    }
  };

  const handleCreateRule = async (e: React.FormEvent) => {
    e.preventDefault();
    const clean = ruleTableName.trim();
    if (!clean) return;
    setRuleSaving(true);
    try {
      const res = await api.setTableACL(slug, clean, ruleMode);
      setAclMap(res.tool.table_acl || {});
      onToolUpdated?.(res.tool);
      setRuleTableName('');
      notify(`已配置 ${clean} 的权限规则：${ACL_LABELS[ruleMode].full}`, 'success');
      if (!selectedTable) {
        setSelectedTable(clean);
        const r = await api.listRows(slug, clean);
        setRows(r.items);
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '设置表权限失败', 'error');
    } finally {
      setRuleSaving(false);
    }
  };

  const columns = useMemo(() => {
    const keys = new Set<string>();
    for (const r of rows) {
      Object.keys(r.data || {}).forEach((k) => keys.add(k));
    }
    return Array.from(keys);
  }, [rows]);

  const filteredRows = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return rows;
    return rows.filter(
      (r) => JSON.stringify(r.data).toLowerCase().includes(q) || r.id.toLowerCase().includes(q)
    );
  }, [rows, search]);

  const openAddRow = () => {
    setEditingRow(null);
    setTargetTableInput(selectedTable || 'records');
    setEditorMode('form');
    const drafts: FieldDraft[] =
      columns.length > 0
        ? columns.map((c) => {
            const sample = rows.find((r) => r.data[c] !== undefined)?.data[c];
            const kind =
              typeof sample === 'number'
                ? 'number'
                : typeof sample === 'boolean'
                  ? 'boolean'
                  : 'text';
            return { key: c, value: kind === 'boolean' ? 'false' : '', kind };
          })
        : [{ key: 'title', value: '', kind: 'text' }];
    setFields(drafts);
    setRawJson(JSON.stringify(draftsToObj(drafts), null, 2));
    setRowModalOpen(true);
  };

  const openEditRow = (r: RowItem) => {
    setEditingRow(r);
    setTargetTableInput(selectedTable);
    setEditorMode('form');
    const keys = Array.from(new Set([...columns, ...Object.keys(r.data || {})]));
    const drafts: FieldDraft[] = keys.map((k) => {
      const val = r.data?.[k];
      if (typeof val === 'number') return { key: k, value: String(val), kind: 'number' };
      if (typeof val === 'boolean') return { key: k, value: String(val), kind: 'boolean' };
      if (typeof val === 'object' && val !== null) {
        return { key: k, value: JSON.stringify(val), kind: 'text' };
      }
      return { key: k, value: val === undefined || val === null ? '' : String(val), kind: 'text' };
    });
    setFields(drafts);
    setRawJson(JSON.stringify(r.data || {}, null, 2));
    setRowModalOpen(true);
  };

  const handleSaveRow = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const payload = editorMode === 'json' ? JSON.parse(rawJson) : draftsToObj(fields);
      const tbl = editingRow ? selectedTable : targetTableInput.trim() || 'records';
      if (editingRow) {
        await api.updateRow(slug, selectedTable, editingRow.id, payload, true);
        notify('记录已更新', 'success');
      } else {
        await api.addRow(slug, tbl, payload);
        notify('已新增记录', 'success');
      }
      setRowModalOpen(false);
      await loadSummary(tbl);
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存失败，请检查输入格式', 'error');
    }
  };

  const handleSaveKV = async (e: React.FormEvent) => {
    e.preventDefault();
    const k = kvKey.trim();
    if (!k) return;
    let parsed: unknown = kvText;
    const trimmed = kvText.trim();
    if (
      trimmed.startsWith('{') ||
      trimmed.startsWith('[') ||
      trimmed === 'true' ||
      trimmed === 'false' ||
      trimmed === 'null' ||
      (/^-?\d+(\.\d+)?$/.test(trimmed) && trimmed !== '')
    ) {
      try {
        parsed = JSON.parse(trimmed);
      } catch {
        parsed = kvText;
      }
    }
    try {
      await api.setKV(slug, k, parsed);
      notify(`配置项 ${k} 已保存`, 'success');
      setKvModalOpen(false);
      await loadSummary();
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存失败', 'error');
    }
  };

  const handleCopyBlobURL = async (key: string, url: string) => {
    if (!url) return;
    try {
      await navigator.clipboard.writeText(url);
      setCopiedBlobKey(key);
      notify('已复制压缩包链接', 'success');
      window.setTimeout(() => {
        setCopiedBlobKey((cur) => (cur === key ? '' : cur));
      }, 1800);
    } catch {
      notify('复制失败，请检查剪贴板权限', 'error');
    }
  };

  return (
    <div className="mx-auto max-w-[1360px] px-4 py-6 sm:px-6">
      <div className="overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        <div className="grid grid-cols-1 lg:grid-cols-[260px_1fr]">
          {/* Left sidebar */}
          <aside className="border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4 lg:border-b-0 lg:border-r">
            <div className="flex items-center justify-between">
              <span className="t-sm font-semibold text-[var(--ink-primary)]">数据表</span>
              <button
                type="button"
                onClick={openAddRow}
                className="t-sm font-medium text-[var(--accent)] hover:underline"
              >
                + 新建
              </button>
            </div>

            <div className="mt-2.5 space-y-1">
              {allTables.length === 0 ? (
                <p className="t-sm py-3 text-[var(--ink-muted)]">
                  尚无数据表
                </p>
              ) : (
                allTables.map((t) => {
                  const aclMeta = ACL_LABELS[t.mode];
                  return (
                    <button
                      key={t.name}
                      type="button"
                      onClick={async () => {
                        setSelectedTable(t.name);
                        try {
                          const r = await api.listRows(slug, t.name);
                          setRows(r.items);
                        } catch (err) {
                          notify(err instanceof Error ? err.message : '加载表记录失败', 'error');
                        }
                      }}
                      className={`flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2 text-left transition-colors ease-studio ${
                        selectedTable === t.name
                          ? 'bg-[var(--bg-surface)] font-medium text-[var(--ink-primary)] shadow-xs'
                          : 'text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                      }`}
                    >
                      <span className="t-sm flex min-w-0 items-center gap-2 truncate">
                        <Table2 className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
                        <span className="truncate">{t.name}</span>
                      </span>
                      <span className="flex shrink-0 items-center gap-1.5">
                        <span className={`t-sm rounded px-1.5 py-0.5 font-medium ${aclMeta.badgeClass}`}>
                          {aclMeta.short}
                        </span>
                        <span className="t-sm t-num text-[var(--ink-muted)]">{t.row_count}</span>
                      </span>
                    </button>
                  );
                })
              )}
            </div>

            {/* Pre-configure table ACL rule before rows exist */}
            <form
              onSubmit={handleCreateRule}
              className="mt-4 space-y-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3"
            >
              <div className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
                <Shield className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>预置表权限规则</span>
              </div>
              <input
                value={ruleTableName}
                onChange={(e) => setRuleTableName(e.target.value)}
                placeholder="输入表名，如 submissions"
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
              />
              <div className="flex items-center gap-1.5">
                <select
                  aria-label="预置权限模式"
                  value={ruleMode}
                  onChange={(e) => setRuleMode(e.target.value as TableACLMode)}
                  className="t-sm min-w-0 flex-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                >
                  <option value="read_write">公开读写</option>
                  <option value="append_only">仅追加 (append_only)</option>
                  <option value="read_only">公开只读 (read_only)</option>
                </select>
                <button
                  type="submit"
                  disabled={ruleSaving || !ruleTableName.trim()}
                  className="t-sm shrink-0 rounded-lg bg-[var(--ink-primary)] px-2.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
                >
                  {ruleSaving ? '保存中' : '设置'}
                </button>
              </div>
            </form>

            <div className="mt-6 border-t border-[var(--border-hairline)] pt-4">
              <div className="flex items-center justify-between">
                <span className="t-sm font-semibold text-[var(--ink-primary)]">配置项 (KV)</span>
                <button
                  type="button"
                  onClick={() => {
                    setKvKey('');
                    setKvText('{\n  "notice": "欢迎使用"\n}');
                    setKvModalOpen(true);
                  }}
                  className="t-sm font-medium text-[var(--accent)] hover:underline"
                >
                  + 新增
                </button>
              </div>
              <div className="mt-2.5 space-y-2">
                {summary.kv.length === 0 ? (
                  <p className="t-sm py-2 text-[var(--ink-muted)]">暂无配置项</p>
                ) : (
                  summary.kv.map((kv: KVEntry) => (
                    <div
                      key={kv.id}
                      className="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="t-sm truncate font-medium text-[var(--ink-primary)]">
                          {kv.key}
                        </span>
                        <div className="flex shrink-0 items-center gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              setKvKey(kv.key);
                              setKvText(
                                typeof kv.value === 'string'
                                  ? kv.value
                                  : JSON.stringify(kv.value, null, 2)
                              );
                              setKvModalOpen(true);
                            }}
                            className="t-sm text-[var(--accent)] hover:underline"
                          >
                            编辑
                          </button>
                          <button
                            type="button"
                            onClick={() =>
                              setConfirmState({
                                title: `删除配置项 ${kv.key}`,
                                description: '删除后工具将无法再读取该配置值，确认继续吗？',
                                onConfirm: async () => {
                                  await api.deleteKV(slug, kv.key);
                                  notify(`已删除 ${kv.key}`, 'success');
                                  setConfirmState(null);
                                  await loadSummary();
                                },
                              })
                            }
                            className="t-sm text-[var(--danger)] hover:underline"
                          >
                            删除
                          </button>
                        </div>
                      </div>
                      <div className="t-sm mt-1 truncate text-[var(--ink-muted)]">
                        {typeof kv.value === 'string' ? kv.value : JSON.stringify(kv.value)}
                      </div>
                    </div>
                  ))
                )}
              </div>
            </div>
          </aside>

          {/* Right spreadsheet area */}
          <div className="min-w-0">
            {selectedTable ? (
              <>
                <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] px-5 py-3.5">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <h3 className="t-heading">{selectedTable}</h3>
                    <span className="t-sm t-num text-[var(--ink-muted)]">
                      {filteredRows.length} 条记录
                    </span>
                    <span
                      className={`t-sm rounded-md px-2 py-0.5 font-medium ${ACL_LABELS[currentTableMode].badgeClass}`}
                    >
                      {ACL_LABELS[currentTableMode].full}
                    </span>
                    <select
                      aria-label="数据表公开权限"
                      disabled={aclSavingTable === selectedTable}
                      value={currentTableMode}
                      onChange={(e) =>
                        void handleChangeTableACL(selectedTable, e.target.value as TableACLMode)
                      }
                      className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none disabled:opacity-60"
                    >
                      <option value="read_write">公开读写</option>
                      <option value="append_only">仅追加 (append_only)</option>
                      <option value="read_only">公开只读 (read_only)</option>
                    </select>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <div className="relative">
                      <Search className="absolute left-2.5 top-2.5 h-3.5 w-3.5 text-[var(--ink-muted)]" />
                      <input
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                        placeholder="搜索内容..."
                        className="t-sm w-44 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-1.5 pl-8 pr-2.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                      />
                    </div>
                    <button
                      type="button"
                      onClick={() => api.downloadExport(slug, selectedTable, 'csv')}
                      className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                    >
                      <Download className="h-3.5 w-3.5" /> 导出 CSV
                    </button>
                    <button
                      type="button"
                      onClick={() => api.downloadExport(slug, selectedTable, 'json')}
                      className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                    >
                      <Download className="h-3.5 w-3.5" /> JSON
                    </button>
                    <button
                      type="button"
                      onClick={openAddRow}
                      className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                    >
                      <Plus className="h-3.5 w-3.5" /> 新增记录
                    </button>
                  </div>
                </div>

                {loading ? (
                  <div className="t-body py-16 text-center text-[var(--ink-muted)]">加载中...</div>
                ) : filteredRows.length === 0 ? (
                  <div className="py-16 text-center">
                    <p className="t-body text-[var(--ink-muted)]">当前没有匹配的记录</p>
                  </div>
                ) : (
                  <div className="overflow-x-auto">
                    <table className="w-full border-collapse text-left">
                      <thead>
                        <tr className="border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
                          {columns.map((c) => (
                            <th
                              key={c}
                              className="t-sm whitespace-nowrap px-4 py-2.5 font-medium text-[var(--ink-secondary)]"
                            >
                              {c}
                            </th>
                          ))}
                          <th className="t-sm whitespace-nowrap px-4 py-2.5 text-right font-medium text-[var(--ink-secondary)]">
                            操作
                          </th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-[var(--border-hairline)]">
                        {filteredRows.map((r) => (
                          <tr
                            key={r.id}
                            className="transition-colors ease-studio hover:bg-[var(--bg-canvas)]"
                          >
                            {columns.map((c) => (
                              <td
                                key={c}
                                className="t-sm t-num max-w-[260px] truncate px-4 py-3 text-[var(--ink-primary)]"
                              >
                                {formatDisplayValue(r.data?.[c])}
                              </td>
                            ))}
                            <td className="t-sm whitespace-nowrap px-4 py-3 text-right">
                              <button
                                type="button"
                                onClick={() => openEditRow(r)}
                                className="font-medium text-[var(--accent)] hover:underline"
                              >
                                编辑
                              </button>
                              <button
                                type="button"
                                onClick={() =>
                                  setConfirmState({
                                    title: '删除此条记录',
                                    description: '删除后无法恢复，确定要继续吗？',
                                    onConfirm: async () => {
                                      await api.deleteRow(slug, selectedTable, r.id);
                                      notify('已删除记录', 'success');
                                      setConfirmState(null);
                                      await loadSummary(selectedTable);
                                    },
                                  })
                                }
                                className="ml-3 font-medium text-[var(--danger)] hover:underline"
                              >
                                删除
                              </button>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </>
            ) : (
              <div className="flex flex-col items-center justify-center px-6 py-24 text-center">
                <p className="t-heading">暂无线上数据</p>
                <p className="t-body mt-1.5 max-w-md text-[var(--ink-secondary)]">
                  工具调用 ToolBay.table() 写入数据时会自动创建表结构，你也可以现在手动新增第一条记录。
                </p>
                <button
                  type="button"
                  onClick={openAddRow}
                  className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
                >
                  <Plus className="h-4 w-4" /> 新增第一条记录
                </button>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Versioned Blobs Hosting Section */}
      <section className="mt-6 overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-5 py-4">
          <div className="min-w-0">
            <h3 className="t-heading flex items-center gap-2">
              <Package className="h-4 w-4 shrink-0 text-[var(--accent)]" />
              <span>版本化压缩包托管（Blobs）</span>
            </h3>
            <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
              查看与管理微应用关联的版本化压缩包、校验摘要与下载链接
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

        {loading && blobs.items.length === 0 ? (
          <div className="t-body py-12 text-center text-[var(--ink-muted)]">正在加载压缩包列表...</div>
        ) : blobs.items.length === 0 ? (
          <div className="px-6 py-12 text-center">
            <p className="t-heading">暂无托管压缩包</p>
            <p className="t-body mx-auto mt-1.5 max-w-md text-[var(--ink-secondary)]">
              通过 CLI 或运行时上传版本化压缩包后，可在此查看包版本、文件大小、SHA-256 摘要并管理发布内容。
            </p>
          </div>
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
                                SHA-256: {shortSha}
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
      {rowModalOpen && (
        <div
          onClick={() => setRowModalOpen(false)}
          className="fixed inset-0 z-[85] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[2px]"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={handleSaveRow}
            className="max-h-[88vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl"
          >
            <div className="flex items-center justify-between">
              <h3 className="t-heading">{editingRow ? '编辑记录' : '新增记录'}</h3>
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
                    { value: 'form', label: '表单模式' },
                    { value: 'json', label: 'JSON 模式' },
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
                        <option value="true">是 (true)</option>
                        <option value="false">否 (false)</option>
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
        </div>
      )}

      {/* KV Editor Modal */}
      {kvModalOpen && (
        <div
          onClick={() => setKvModalOpen(false)}
          className="fixed inset-0 z-[85] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[2px]"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={handleSaveKV}
            className="w-full max-w-lg rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl space-y-4"
          >
            <div className="flex items-center justify-between">
              <h3 className="t-heading">编辑配置项</h3>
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
                配置键名
              </label>
              <input
                required
                value={kvKey}
                onChange={(e) => setKvKey(e.target.value)}
                placeholder="例如：restaurant_note"
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
              />
            </div>
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                配置内容（支持文本或 JSON）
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
        </div>
      )}

      <ConfirmDialog
        open={Boolean(confirmState)}
        title={confirmState?.title || ''}
        description={confirmState?.description || ''}
        confirmLabel="确认删除"
        danger
        loading={confirmLoading}
        onCancel={() => {
          if (!confirmLoading) setConfirmState(null);
        }}
        onConfirm={async () => {
          if (!confirmState) return;
          setConfirmLoading(true);
          try {
            await confirmState.onConfirm();
          } catch (err) {
            notify(err instanceof Error ? err.message : '操作失败', 'error');
          } finally {
            setConfirmLoading(false);
          }
        }}
      />
    </div>
  );
};

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function draftsToObj(fields: FieldDraft[]): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of fields) {
    const k = f.key.trim();
    if (!k) continue;
    if (f.kind === 'number') {
      out[k] = f.value === '' ? 0 : Number(f.value);
    } else if (f.kind === 'boolean') {
      out[k] = f.value === 'true';
    } else {
      out[k] = f.value;
    }
  }
  return out;
}

function formatDisplayValue(v: unknown): string {
  if (v === null || v === undefined || v === '') return '-';
  if (typeof v === 'boolean') return v ? '是' : '否';
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v);
}
