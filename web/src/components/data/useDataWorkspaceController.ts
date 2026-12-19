import React, { useEffect, useMemo, useState } from 'react';
import { api } from '../../api';
import { useToast } from '../Toast';
import type {
  BlobListResponse,
  DataSummary,
  RowItem,
  TableACLMode,
  ToolItem,
} from '../../types';

export interface DataWorkspaceProps {
  slug: string;
  tableAcl?: Record<string, TableACLMode>;
  onToolUpdated?: (tool: ToolItem) => void;
}

export const ACL_LABELS: Record<TableACLMode, { short: string; full: string; badgeClass: string }> = {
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

export interface FieldDraft {
  key: string;
  value: string;
  kind: 'text' | 'number' | 'boolean';
}

export function useDataWorkspaceController({
  slug,
  tableAcl,
  onToolUpdated,
}: DataWorkspaceProps) {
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

  return {
    slug,
    notify,
    summary,
    blobs,
    copiedBlobKey,
    selectedTable,
    setSelectedTable,
    rows,
    setRows,
    search,
    setSearch,
    loading,
    aclSavingTable,
    ruleTableName,
    setRuleTableName,
    ruleMode,
    setRuleMode,
    ruleSaving,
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
    confirmState,
    setConfirmState,
    confirmLoading,
    setConfirmLoading,
    loadSummary,
    allTables,
    currentTableMode,
    handleChangeTableACL,
    handleCreateRule,
    columns,
    filteredRows,
    openAddRow,
    openEditRow,
    handleSaveRow,
    handleSaveKV,
    handleCopyBlobURL,
  };
}

export type DataWorkspaceController = ReturnType<typeof useDataWorkspaceController>;

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export function draftsToObj(fields: FieldDraft[]): Record<string, unknown> {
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

export function formatDisplayValue(v: unknown): string {
  if (v === null || v === undefined || v === '') return '-';
  if (typeof v === 'boolean') return v ? '是' : '否';
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v);
}
