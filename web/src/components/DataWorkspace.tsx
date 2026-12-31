import React from 'react';
import { ChevronDown, ChevronRight, Download, Plus, Search, Shield, Table2 } from 'lucide-react';
import { api } from '../api';
import { ConfirmDialog } from './ConfirmDialog';
import type { KVEntry, TableACLMode } from '../types';
import { useDataWorkspaceController } from './data/useDataWorkspaceController';
import { ACL_LABELS, formatDisplayValue } from './data/useDataWorkspaceController';
import type { DataWorkspaceProps } from './data/useDataWorkspaceController';
import { DataModalsAndBlobsSection } from './data/DataModalsAndBlobsSection';

export const DataWorkspace: React.FC<DataWorkspaceProps> = (props) => {
  const ctrl = useDataWorkspaceController(props);
  const { slug, notify, summary, selectedTable, setSelectedTable, setRows, search, setSearch, loading, aclSavingTable, ruleTableName, setRuleTableName, ruleMode, setRuleMode, ruleSaving, setKvModalOpen, setKvKey, setKvText, confirmState, setConfirmState, confirmLoading, setConfirmLoading, loadSummary, allTables, currentTableMode, handleChangeTableACL, handleCreateRule, columns, filteredRows, openAddRow, openEditRow } = ctrl;
  const activeTableReqRef = React.useRef<string>('');
  const [ruleFormOpen, setRuleFormOpen] = React.useState(false);
  const [paramsOpen, setParamsOpen] = React.useState(false);
  const showParams = paramsOpen || summary.kv.length > 0;
  return (
    <div className="mx-auto max-w-[1360px] px-4 py-6 sm:px-6">
      <div className="overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        <div className="grid grid-cols-1 lg:grid-cols-[260px_1fr]">
          {/* Left sidebar */}
          <aside className="border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4 lg:border-b-0 lg:border-r">
            <div className="flex items-center justify-between">
              <span className="t-sm font-semibold text-[var(--ink-primary)]">收集的数据表</span>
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
                        activeTableReqRef.current = t.name;
                        setSelectedTable(t.name);
                        try {
                          const r = await api.listRows(slug, t.name);
                          if (activeTableReqRef.current !== t.name) return;
                          setRows(r.items);
                        } catch (err) {
                          if (activeTableReqRef.current !== t.name) return;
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

            {/* Pre-configure table ACL rule before rows exist (collapsed by default) */}
            <div className="mt-4">
              <button
                type="button"
                onClick={() => setRuleFormOpen((v) => !v)}
                className="t-sm inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-dashed border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors hover:text-[var(--ink-primary)]"
              >
                <Shield className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>{ruleFormOpen ? '收起权限设置' : '高级：提前设置表格权限'}</span>
              </button>

              {ruleFormOpen && (
                <form
                  onSubmit={handleCreateRule}
                  className="mt-2 space-y-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3"
                >
                  <input
                    value={ruleTableName}
                    onChange={(e) => setRuleTableName(e.target.value)}
                    placeholder="输入表名，如 报名表"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                  <div className="flex items-center gap-1.5">
                    <select
                      aria-label="预置权限模式"
                      value={ruleMode}
                      onChange={(e) => setRuleMode(e.target.value as TableACLMode)}
                      className="t-sm min-w-0 flex-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-1.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    >
                      <option value="read_write">所有人可填写和修改</option>
                      <option value="append_only">仅允许提交，不可改他人数据</option>
                      <option value="read_only">仅查看，不可修改</option>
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
              )}
            </div>

            <div className="mt-6 border-t border-[var(--border-hairline)] pt-4">
              <div className="flex items-center justify-between gap-2">
                <button
                  type="button"
                  onClick={() => setParamsOpen((v) => !v)}
                  aria-expanded={showParams}
                  className="t-sm inline-flex items-center gap-1 font-semibold text-[var(--ink-primary)] hover:text-[var(--accent)]"
                >
                  {showParams ? (
                    <ChevronDown className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                  ) : (
                    <ChevronRight className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                  )}
                  <span>应用参数设置（{summary.kv.length}）</span>
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setParamsOpen(true);
                    setKvKey('');
                    setKvText('{\n  "notice": "欢迎使用"\n}');
                    setKvModalOpen(true);
                  }}
                  className="t-sm font-medium text-[var(--accent)] hover:underline"
                >
                  + 新增
                </button>
              </div>
              {showParams && (
              <div className="mt-2.5 space-y-2">
                {summary.kv.length === 0 ? (
                  <p className="t-sm py-2 text-[var(--ink-muted)]">暂无应用参数</p>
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
                                title: `删除参数 ${kv.key}`,
                                description: '删除后应用将无法再读取该参数，确认继续吗？',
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
              )}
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
                      <option value="read_write">所有人可填写和修改</option>
                      <option value="append_only">仅允许提交，不可改他人数据</option>
                      <option value="read_only">仅查看，不可修改</option>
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
                      title="导出 CSV 文件，可用 Excel 或 WPS 直接打开"
                      onClick={() => api.downloadExport(slug, selectedTable, 'csv')}
                      className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                    >
                      <Download className="h-3.5 w-3.5" /> 导出 Excel 表格
                    </button>
                    <button
                      type="button"
                      onClick={() => api.downloadExport(slug, selectedTable, 'json')}
                      className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 text-[var(--ink-muted)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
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
                <p className="t-heading">还没有收集到数据</p>
                <p className="t-body mt-1.5 max-w-md text-[var(--ink-secondary)]">
                  当有人在你的应用中提交信息后，数据会自动汇总到这里，像 Excel 一样查看和导出；你也可以先手动添加一条。
                </p>
                <button
                  type="button"
                  onClick={openAddRow}
                  className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
                >
                  <Plus className="h-4 w-4" /> 添加第一条数据
                </button>
              </div>
            )}
          </div>
        </div>
      </div>

      <DataModalsAndBlobsSection ctrl={ctrl} />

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
