import React, { useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  Copy,
  Database,
  Download,
  ExternalLink,
  History,
  KeyRound,
  Monitor,
  Plus,
  RefreshCw,
  RotateCcw,
  Settings,
  Shield,
  Smartphone,
  Trash2,
  Upload,
} from 'lucide-react';
import { api, buildToolURL } from '../api';
import type {
  DataSummary,
  KVEntry,
  PublicConfig,
  RowItem,
  ToolItem,
  VersionItem,
} from '../types';

interface ToolDetailProps {
  slug: string;
  config: PublicConfig | null;
  isAdmin: boolean;
  onBack: () => void;
  onOpenPublishModal: (tool: ToolItem) => void;
  onDeleted: () => void;
}

type TabKey = 'preview' | 'versions' | 'data' | 'settings';

export const ToolDetail: React.FC<ToolDetailProps> = ({
  slug,
  config,
  isAdmin,
  onBack,
  onOpenPublishModal,
  onDeleted,
}) => {
  const [tab, setTab] = useState<TabKey>('preview');
  const [tool, setTool] = useState<ToolItem | null>(null);
  const [versions, setVersions] = useState<VersionItem[]>([]);
  const [previewVersion, setPreviewVersion] = useState<number>(0);
  const [viewport, setViewport] = useState<'desktop' | 'mobile'>('desktop');
  const [iframeKey, setIframeKey] = useState(0);
  const [copied, setCopied] = useState(false);
  const [loading, setLoading] = useState(true);
  const [errMsg, setErrMsg] = useState('');

  // Data tab states
  const [dataSummary, setDataSummary] = useState<DataSummary>({ tables: [], kv: [] });
  const [selectedTable, setSelectedTable] = useState<string>('');
  const [rows, setRows] = useState<RowItem[]>([]);
  const [rowSearch, setRowSearch] = useState('');
  const [editingRow, setEditingRow] = useState<RowItem | null>(null);
  const [addingRow, setAddingRow] = useState(false);
  const [newTableName, setNewTableName] = useState('');
  const [rowJsonText, setRowJsonText] = useState('{\n  "name": "示例"\n}');
  const [kvKey, setKvKey] = useState('');
  const [kvJson, setKvJson] = useState('{\n  "enabled": true\n}');
  const [showKVEditor, setShowKVEditor] = useState(false);

  // Settings tab states
  const [editName, setEditName] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editCat, setEditCat] = useState('');
  const [editVis, setEditVis] = useState<'public' | 'private'>('public');
  const [editStrict, setEditStrict] = useState(true);
  const [editCDN, setEditCDN] = useState(false);
  const [editReadOnly, setEditReadOnly] = useState(false);
  const [savingSettings, setSavingSettings] = useState(false);

  const loadTool = async () => {
    setLoading(true);
    setErrMsg('');
    try {
      if (isAdmin) {
        const res = await api.getTool(slug);
        setTool(res.tool);
        setVersions(res.versions);
        setPreviewVersion((prev) => prev || res.tool.active_version);
        syncSettingsForm(res.tool);
      } else {
        const res = await api.listPublicTools();
        const found = res.items.find((t) => t.slug === slug);
        if (!found) throw new Error('工具不存在或未公开');
        setTool(found);
        setPreviewVersion(found.active_version);
      }
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '加载工具失败');
    } finally {
      setLoading(false);
    }
  };

  const syncSettingsForm = (t: ToolItem) => {
    setEditName(t.name);
    setEditDesc(t.description);
    setEditCat(t.category);
    setEditVis(t.visibility);
    setEditStrict(t.strict_csp);
    setEditCDN(t.allow_external_cdn);
    setEditReadOnly(t.data_readonly);
  };

  const loadDataSummary = async (keepTable?: string) => {
    if (!isAdmin) return;
    try {
      const s = await api.getDataSummary(slug);
      setDataSummary(s);
      const target = keepTable || selectedTable || s.tables[0]?.name || '';
      if (target) {
        setSelectedTable(target);
        const r = await api.listRows(slug, target);
        setRows(r.items);
      } else {
        setRows([]);
      }
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '读取数据失败');
    }
  };

  useEffect(() => {
    loadTool();
  }, [slug, isAdmin]);

  useEffect(() => {
    if (tab === 'data' && isAdmin) {
      loadDataSummary();
    }
  }, [tab, slug, isAdmin]);

  const activeSandboxURL = useMemo(() => {
    if (!tool) return '';
    const v = previewVersion && previewVersion !== tool.active_version ? previewVersion : 0;
    return buildToolURL(config, tool.slug, v);
  }, [tool, previewVersion, config]);

  const inferredCols = useMemo(() => {
    const keys = new Set<string>();
    for (const r of rows) {
      Object.keys(r.data || {}).forEach((k) => keys.add(k));
    }
    return Array.from(keys);
  }, [rows]);

  const filteredRows = useMemo(() => {
    const q = rowSearch.trim().toLowerCase();
    if (!q) return rows;
    return rows.filter((r) => JSON.stringify(r.data).toLowerCase().includes(q) || r.id.includes(q));
  }, [rows, rowSearch]);

  const handleCopyLink = () => {
    navigator.clipboard.writeText(buildToolURL(config, slug));
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };

  const handleActivateVersion = async (v: number) => {
    try {
      const res = await api.activateVersion(slug, v);
      setTool(res.tool);
      setPreviewVersion(v);
      setIframeKey((k) => k + 1);
      await loadTool();
    } catch (err) {
      alert(err instanceof Error ? err.message : '切换版本失败');
    }
  };

  const handleSaveRow = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const parsed = JSON.parse(rowJsonText);
      const targetTable = addingRow ? (newTableName.trim() || selectedTable) : selectedTable;
      if (!targetTable) throw new Error('请指定表名');
      if (editingRow) {
        await api.updateRow(slug, selectedTable, editingRow.id, parsed, true);
      } else {
        await api.addRow(slug, targetTable, parsed);
      }
      setAddingRow(false);
      setEditingRow(null);
      await loadDataSummary(targetTable);
    } catch (err) {
      alert(err instanceof Error ? err.message : 'JSON 格式或保存有误');
    }
  };

  const handleSaveKV = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const val = JSON.parse(kvJson);
      await api.setKV(slug, kvKey.trim(), val);
      setShowKVEditor(false);
      await loadDataSummary();
    } catch (err) {
      alert(err instanceof Error ? err.message : 'KV 保存失败（请确保 Value 是合法 JSON）');
    }
  };

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingSettings(true);
    try {
      const res = await api.updateTool(slug, {
        name: editName,
        description: editDesc,
        category: editCat,
        visibility: editVis,
        strict_csp: editStrict,
        allow_external_cdn: editCDN,
        data_readonly: editReadOnly,
      });
      setTool(res.tool);
      setIframeKey((k) => k + 1);
      alert('安全与配置已更新并即时生效');
    } catch (err) {
      alert(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSavingSettings(false);
    }
  };

  const handleDeleteTool = async () => {
    if (!confirm(`确定永久删除工具「${tool?.name}」及全部版本和线上数据吗？此操作不可撤销。`)) return;
    try {
      await api.deleteTool(slug);
      onDeleted();
    } catch (err) {
      alert(err instanceof Error ? err.message : '删除失败');
    }
  };

  if (loading) {
    return <div className="py-16 text-center text-sm text-slate-500">正在加载工具详情...</div>;
  }

  if (errMsg || !tool) {
    return (
      <div className="rounded-2xl border border-red-200 bg-red-50 p-6 text-center">
        <p className="text-sm text-red-700">{errMsg || '未找到工具'}</p>
        <button onClick={onBack} className="mt-3 text-sm font-medium text-slate-700 underline">
          返回工具广场
        </button>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-4 shadow-xs">
        <div className="flex items-center gap-3">
          <button
            onClick={onBack}
            className="rounded-xl border border-slate-200 p-2 text-slate-600 hover:bg-slate-50"
          >
            <ArrowLeft className="h-4 w-4" />
          </button>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-lg font-bold text-slate-900">{tool.name}</h1>
              <span className="rounded-full bg-slate-100 px-2.5 py-0.5 font-mono text-xs text-slate-600">
                /{tool.slug}
              </span>
              <span className="rounded-full bg-blue-50 px-2.5 py-0.5 text-xs font-semibold text-blue-700">
                线上 v{tool.active_version}
              </span>
              {tool.strict_csp && (
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-0.5 text-xs font-medium text-emerald-700">
                  <Shield className="h-3 w-3" /> CSP 隔离
                </span>
              )}
              {tool.external_url_count > 0 && (
                <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2 py-0.5 text-xs font-medium text-amber-700">
                  <AlertTriangle className="h-3 w-3" /> {tool.external_url_count} 个外链
                </span>
              )}
            </div>
            <p className="mt-0.5 text-xs text-slate-500">{tool.description || '暂无描述'}</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={handleCopyLink}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          >
            {copied ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
            {copied ? '已复制直链' : '复制分享链接'}
          </button>
          <a
            href={activeSandboxURL}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          >
            <ExternalLink className="h-3.5 w-3.5" /> 独立窗口打开
          </a>
          {isAdmin && (
            <button
              onClick={() => onOpenPublishModal(tool)}
              className="inline-flex items-center gap-1.5 rounded-xl bg-slate-900 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-slate-800"
            >
              <Upload className="h-3.5 w-3.5" /> 发布新版本
            </button>
          )}
        </div>
      </div>

      {/* Tabs */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex rounded-xl border border-slate-200 bg-white p-1 shadow-xs">
          <TabBtn active={tab === 'preview'} onClick={() => setTab('preview')} icon={<Monitor className="h-4 w-4" />} label="实时沙箱预览" />
          {isAdmin && (
            <>
              <TabBtn active={tab === 'versions'} onClick={() => setTab('versions')} icon={<History className="h-4 w-4" />} label={`版本管理 (${versions.length})`} />
              <TabBtn active={tab === 'data'} onClick={() => setTab('data')} icon={<Database className="h-4 w-4" />} label="在线数据管理" />
              <TabBtn active={tab === 'settings'} onClick={() => setTab('settings')} icon={<Settings className="h-4 w-4" />} label="安全与设置" />
            </>
          )}
        </div>
      </div>

      {/* Tab 1: Sandbox Preview */}
      {tab === 'preview' && (
        <div className="rounded-2xl border border-slate-200 bg-white shadow-xs overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-slate-50 px-4 py-2.5">
            <div className="flex items-center gap-2 text-xs">
              <span className="font-medium text-slate-600">预览版本：</span>
              {versions.length > 0 ? (
                <select
                  value={previewVersion}
                  onChange={(e) => {
                    setPreviewVersion(Number(e.target.value));
                    setIframeKey((k) => k + 1);
                  }}
                  className="rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs"
                >
                  {versions.map((v) => (
                    <option key={v.id} value={v.version}>
                      v{v.version} {v.is_active ? '（当前线上）' : ''}
                    </option>
                  ))}
                </select>
              ) : (
                <span className="font-mono text-slate-700">v{tool.active_version}</span>
              )}
              <span className="hidden sm:inline font-mono text-slate-400 truncate max-w-md">
                {activeSandboxURL}
              </span>
            </div>

            <div className="flex items-center gap-1.5">
              <button
                onClick={() => setIframeKey((k) => k + 1)}
                title="刷新沙箱"
                className="rounded-lg border border-slate-200 bg-white p-1.5 text-slate-600 hover:bg-slate-100"
              >
                <RefreshCw className="h-3.5 w-3.5" />
              </button>
              <button
                onClick={() => setViewport('desktop')}
                className={`rounded-lg p-1.5 ${viewport === 'desktop' ? 'bg-slate-900 text-white' : 'bg-white text-slate-600 border border-slate-200'}`}
              >
                <Monitor className="h-3.5 w-3.5" />
              </button>
              <button
                onClick={() => setViewport('mobile')}
                className={`rounded-lg p-1.5 ${viewport === 'mobile' ? 'bg-slate-900 text-white' : 'bg-white text-slate-600 border border-slate-200'}`}
              >
                <Smartphone className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>

          <div className="flex justify-center bg-slate-100 p-3">
            <iframe
              key={`${activeSandboxURL}-${iframeKey}`}
              src={activeSandboxURL}
              title={tool.name}
              sandbox="allow-scripts allow-forms allow-downloads allow-popups allow-modals"
              className={`rounded-xl border border-slate-200 bg-white shadow-sm transition-all ${
                viewport === 'mobile' ? 'h-[680px] w-[390px]' : 'h-[680px] w-full'
              }`}
            />
          </div>
        </div>
      )}

      {/* Tab 2: Versions */}
      {tab === 'versions' && isAdmin && (
        <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs space-y-3">
          <div className="flex items-center justify-between">
            <div>
              <h3 className="text-sm font-semibold text-slate-900">不可变版本历史（CAS 内容寻址存储）</h3>
              <p className="text-xs text-slate-500">切换线上版本仅修改指针，工具的在线表格与 KV 数据保持不变</p>
            </div>
            <button
              onClick={() => onOpenPublishModal(tool)}
              className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800"
            >
              <Plus className="h-3.5 w-3.5" /> 上传新版本
            </button>
          </div>

          <div className="divide-y divide-slate-100">
            {versions.map((v) => (
              <div key={v.id} className="flex flex-wrap items-center justify-between gap-3 py-3.5">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-sm font-bold text-slate-900">v{v.version}</span>
                    {v.is_active && (
                      <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-xs font-semibold text-emerald-800">
                        线上生效中
                      </span>
                    )}
                    <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[11px] uppercase text-slate-600">
                      {v.source_type}
                    </span>
                    <span className="text-xs text-slate-500">
                      {v.file_count} 文件 · {(v.total_bytes / 1024).toFixed(1)} KB
                    </span>
                    <span className="font-mono text-[11px] text-slate-400">
                      #{v.bundle_hash.slice(0, 10)}
                    </span>
                  </div>
                  <p className="text-sm text-slate-700">{v.changelog}</p>
                  {v.external_urls.length > 0 && (
                    <div className="text-xs text-amber-700">
                      检测到外链：{v.external_urls.slice(0, 3).join(', ')}
                      {v.external_urls.length > 3 ? ` 等 ${v.external_urls.length} 处` : ''}
                    </div>
                  )}
                  <div className="text-[11px] text-slate-400">{v.created}</div>
                </div>

                <div className="flex items-center gap-2">
                  <button
                    onClick={() => {
                      setPreviewVersion(v.version);
                      setTab('preview');
                      setIframeKey((k) => k + 1);
                    }}
                    className="rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                  >
                    预览 v{v.version}
                  </button>
                  {!v.is_active && (
                    <button
                      onClick={() => handleActivateVersion(v.version)}
                      className="inline-flex items-center gap-1 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-blue-700"
                    >
                      <RotateCcw className="h-3.5 w-3.5" /> 切换 / 回滚到此版
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Tab 3: Online Data Hub */}
      {tab === 'data' && isAdmin && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-4">
          <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs space-y-4">
            <div>
              <div className="flex items-center justify-between mb-2">
                <span className="text-xs font-semibold uppercase tracking-wider text-slate-500">
                  数据表 ({dataSummary.tables.length})
                </span>
                <button
                  onClick={() => {
                    setEditingRow(null);
                    setAddingRow(true);
                    setNewTableName(selectedTable || 'records');
                    setRowJsonText('{\n  "title": "新记录"\n}');
                  }}
                  className="text-xs font-medium text-blue-600 hover:underline"
                >
                  + 新增行
                </button>
              </div>
              {dataSummary.tables.length === 0 ? (
                <p className="text-xs text-slate-400">暂无数据表，工具调用 ToolBay.table() 后自动出现</p>
              ) : (
                <div className="space-y-1">
                  {dataSummary.tables.map((t) => (
                    <button
                      key={t.name}
                      onClick={async () => {
                        setSelectedTable(t.name);
                        const r = await api.listRows(slug, t.name);
                        setRows(r.items);
                      }}
                      className={`flex w-full items-center justify-between rounded-lg px-3 py-2 text-xs font-medium transition ${
                        selectedTable === t.name
                          ? 'bg-slate-900 text-white'
                          : 'text-slate-700 hover:bg-slate-100'
                      }`}
                    >
                      <span className="font-mono">{t.name}</span>
                      <span className="opacity-75">{t.row_count}</span>
                    </button>
                  ))}
                </div>
              )}
            </div>

            <div className="border-t border-slate-100 pt-3">
              <div className="flex items-center justify-between mb-2">
                <span className="text-xs font-semibold uppercase tracking-wider text-slate-500">
                  KV 配置 ({dataSummary.kv.length})
                </span>
                <button
                  onClick={() => {
                    setKvKey('');
                    setKvJson('{\n  "notice": "hello"\n}');
                    setShowKVEditor(true);
                  }}
                  className="text-xs font-medium text-blue-600 hover:underline"
                >
                  + 新增 KV
                </button>
              </div>
              <div className="space-y-1.5">
                {dataSummary.kv.map((kv: KVEntry) => (
                  <div
                    key={kv.id}
                    className="rounded-lg border border-slate-200 p-2 text-xs hover:bg-slate-50"
                  >
                    <div className="flex items-center justify-between">
                      <span className="font-mono font-semibold text-slate-800">{kv.key}</span>
                      <div className="flex gap-1">
                        <button
                          onClick={() => {
                            setKvKey(kv.key);
                            setKvJson(JSON.stringify(kv.value, null, 2));
                            setShowKVEditor(true);
                          }}
                          className="text-blue-600 hover:underline"
                        >
                          编辑
                        </button>
                        <button
                          onClick={async () => {
                            await api.deleteKV(slug, kv.key);
                            loadDataSummary();
                          }}
                          className="text-red-600 hover:underline"
                        >
                          删
                        </button>
                      </div>
                    </div>
                    <pre className="mt-1 truncate font-mono text-[11px] text-slate-500">
                      {JSON.stringify(kv.value)}
                    </pre>
                  </div>
                ))}
              </div>
            </div>
          </div>

          <div className="lg:col-span-3 rounded-2xl border border-slate-200 bg-white p-4 shadow-xs">
            {selectedTable ? (
              <>
                <div className="flex flex-wrap items-center justify-between gap-2 pb-3 border-b border-slate-100">
                  <div className="flex items-center gap-2">
                    <KeyRound className="h-4 w-4 text-slate-400" />
                    <span className="font-mono text-sm font-bold text-slate-900">{selectedTable}</span>
                    <span className="text-xs text-slate-500">({filteredRows.length} 条)</span>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <input
                      value={rowSearch}
                      onChange={(e) => setRowSearch(e.target.value)}
                      placeholder="搜索单元格内容..."
                      className="rounded-lg border border-slate-300 px-2.5 py-1 text-xs"
                    />
                    <button
                      onClick={() => api.downloadExport(slug, selectedTable, 'csv')}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50"
                    >
                      <Download className="h-3.5 w-3.5" /> CSV
                    </button>
                    <button
                      onClick={() => api.downloadExport(slug, selectedTable, 'json')}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50"
                    >
                      <Download className="h-3.5 w-3.5" /> JSON
                    </button>
                    <button
                      onClick={() => {
                        setEditingRow(null);
                        setAddingRow(true);
                        setNewTableName(selectedTable);
                        const tpl: Record<string, string> = {};
                        inferredCols.forEach((c) => (tpl[c] = ''));
                        setRowJsonText(JSON.stringify(Object.keys(tpl).length ? tpl : { note: '' }, null, 2));
                      }}
                      className="inline-flex items-center gap-1 rounded-lg bg-slate-900 px-2.5 py-1 text-xs font-medium text-white"
                    >
                      <Plus className="h-3.5 w-3.5" /> 新增行
                    </button>
                  </div>
                </div>

                <div className="mt-3 overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead>
                      <tr className="border-b border-slate-200 text-slate-500">
                        <th className="py-2 pr-3 font-medium">ID</th>
                        {inferredCols.map((c) => (
                          <th key={c} className="py-2 pr-3 font-medium font-mono">
                            {c}
                          </th>
                        ))}
                        <th className="py-2 text-right font-medium">操作</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {filteredRows.map((r) => (
                        <tr key={r.id} className="hover:bg-slate-50">
                          <td className="py-2 pr-3 font-mono text-[11px] text-slate-400">
                            {r.id.slice(0, 8)}
                          </td>
                          {inferredCols.map((c) => (
                            <td key={c} className="py-2 pr-3 max-w-[220px] truncate text-slate-800">
                              {typeof r.data[c] === 'object' && r.data[c] !== null
                                ? JSON.stringify(r.data[c])
                                : String(r.data[c] ?? '')}
                            </td>
                          ))}
                          <td className="py-2 text-right whitespace-nowrap space-x-2">
                            <button
                              onClick={() => {
                                setAddingRow(false);
                                setEditingRow(r);
                                setRowJsonText(JSON.stringify(r.data, null, 2));
                              }}
                              className="text-blue-600 hover:underline"
                            >
                              编辑
                            </button>
                            <button
                              onClick={async () => {
                                await api.deleteRow(slug, selectedTable, r.id);
                                loadDataSummary(selectedTable);
                              }}
                              className="text-red-600 hover:underline"
                            >
                              删除
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </>
            ) : (
              <div className="py-14 text-center text-xs text-slate-400">
                请选择左侧数据表，或点击“+ 新增行”创建第一条记录
              </div>
            )}
          </div>
        </div>
      )}

      {/* Tab 4: Security & Settings */}
      {tab === 'settings' && isAdmin && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          <form
            onSubmit={handleSaveSettings}
            className="lg:col-span-2 rounded-2xl border border-slate-200 bg-white p-5 shadow-xs space-y-4"
          >
            <h3 className="text-sm font-semibold text-slate-900">工具信息与内网隔离策略</h3>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-600">名称</label>
                <input
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-600">分类</label>
                <input
                  value={editCat}
                  onChange={(e) => setEditCat(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
              </div>
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">描述</label>
              <input
                value={editDesc}
                onChange={(e) => setEditDesc(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">可见性</label>
              <select
                value={editVis}
                onChange={(e) => setEditVis(e.target.value as 'public' | 'private')}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="public">公开（工具广场可见）</option>
                <option value="private">私密（隐藏广场卡片，仅直链访问）</option>
              </select>
            </div>
            <div className="space-y-2 rounded-xl bg-slate-50 p-3.5 text-xs text-slate-700">
              <label className="flex items-center gap-2">
                <input type="checkbox" checked={editStrict} onChange={(e) => setEditStrict(e.target.checked)} />
                开启严格 CSP（<code>connect-src 'self'</code> 阻止数据外泄）
              </label>
              <label className="flex items-center gap-2">
                <input type="checkbox" checked={editCDN} onChange={(e) => setEditCDN(e.target.checked)} />
                允许 HTTPS 外部 CDN 静态资源
              </label>
              <label className="flex items-center gap-2">
                <input type="checkbox" checked={editReadOnly} onChange={(e) => setEditReadOnly(e.target.checked)} />
                线上数据只读锁定（归档模式：禁止前端工具继续写入/修改数据）
              </label>
            </div>
            <button
              type="submit"
              disabled={savingSettings}
              className="rounded-lg bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800"
            >
              {savingSettings ? '保存中...' : '保存配置'}
            </button>
          </form>

          <div className="space-y-4">
            <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
              <h4 className="text-sm font-semibold text-slate-900">外链扫描报告（当前线上版）</h4>
              {tool.external_urls && tool.external_urls.length > 0 ? (
                <ul className="mt-2 space-y-1 text-xs font-mono text-amber-700 break-all">
                  {tool.external_urls.map((u) => (
                    <li key={u}>• {u}</li>
                  ))}
                </ul>
              ) : (
                <p className="mt-2 text-xs text-emerald-700">
                  零外部 URL 引用，完全适配断网/内网环境运行。
                </p>
              )}
            </div>

            <div className="rounded-2xl border border-red-200 bg-red-50/70 p-5">
              <h4 className="text-sm font-semibold text-red-900">危险操作</h4>
              <p className="mt-1 text-xs text-red-700">
                删除工具会同时清理其所有版本记录、KV 配置与线上表格行数据。
              </p>
              <button
                onClick={handleDeleteTool}
                className="mt-3 inline-flex items-center gap-1.5 rounded-lg bg-red-600 px-3.5 py-2 text-xs font-semibold text-white hover:bg-red-700"
              >
                <Trash2 className="h-3.5 w-3.5" /> 永久删除此工具
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Row Edit/Add Modal */}
      {(addingRow || editingRow) && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4">
          <form onSubmit={handleSaveRow} className="w-full max-w-lg rounded-2xl bg-white p-5 shadow-xl space-y-3">
            <h3 className="text-sm font-semibold text-slate-900">
              {editingRow ? `编辑行 (${editingRow.id})` : '新增数据行'}
            </h3>
            {addingRow && (
              <div>
                <label className="mb-1 block text-xs text-slate-600">表名</label>
                <input
                  required
                  value={newTableName}
                  onChange={(e) => setNewTableName(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-mono"
                />
              </div>
            )}
            <div>
              <label className="mb-1 block text-xs text-slate-600">JSON 数据</label>
              <textarea
                rows={8}
                value={rowJsonText}
                onChange={(e) => setRowJsonText(e.target.value)}
                className="w-full rounded-lg border border-slate-300 p-2.5 font-mono text-xs"
              />
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => {
                  setAddingRow(false);
                  setEditingRow(null);
                }}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
              >
                取消
              </button>
              <button type="submit" className="rounded-lg bg-slate-900 px-4 py-1.5 text-xs font-medium text-white">
                保存
              </button>
            </div>
          </form>
        </div>
      )}

      {/* KV Modal */}
      {showKVEditor && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4">
          <form onSubmit={handleSaveKV} className="w-full max-w-lg rounded-2xl bg-white p-5 shadow-xl space-y-3">
            <h3 className="text-sm font-semibold text-slate-900">编辑 KV 配置</h3>
            <div>
              <label className="mb-1 block text-xs text-slate-600">Key</label>
              <input
                required
                value={kvKey}
                onChange={(e) => setKvKey(e.target.value)}
                placeholder="例如：restaurant_note"
                className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-mono"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-slate-600">Value (JSON)</label>
              <textarea
                rows={7}
                value={kvJson}
                onChange={(e) => setKvJson(e.target.value)}
                className="w-full rounded-lg border border-slate-300 p-2.5 font-mono text-xs"
              />
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setShowKVEditor(false)} className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs">
                取消
              </button>
              <button type="submit" className="rounded-lg bg-slate-900 px-4 py-1.5 text-xs font-medium text-white">
                保存 KV
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
};

const TabBtn: React.FC<{
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  label: string;
}> = ({ active, onClick, icon, label }) => (
  <button
    onClick={onClick}
    className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
      active ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
    }`}
  >
    {icon}
    {label}
  </button>
);
