import React from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import type { NotifyConditionKind } from '../../types';
import type { ToolNotificationsPanelController } from './useToolNotificationsPanelController';

export const NotifyRuleAdvancedSection: React.FC<{ ctrl: ToolNotificationsPanelController }> = ({ ctrl }) => {
  const { dataSummary, form, setForm, showAdvancedContext, setShowAdvancedContext, toggleKVKeyChip } = ctrl;
  return (
    <>
      {/* Advanced: Data Context & Skip Condition */}
              <div className="border-t border-[var(--border-hairline)] pt-3">
                <button
                  type="button"
                  onClick={() => setShowAdvancedContext((v) => !v)}
                  className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                >
                  {showAdvancedContext ? (
                    <ChevronDown className="h-4 w-4" />
                  ) : (
                    <ChevronRight className="h-4 w-4" />
                  )}
                  数据上下文与跳过条件（可选：注入 KV/表格摘要或动态判断星期）
                </button>

                {showAdvancedContext && (
                  <div className="mt-3 space-y-3.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        读取 KV 键（逗号分隔，最多 5 个，供 {'{{kv.<key>}}'} 使用）
                      </label>
                      <input
                        value={form.kv_keys}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, kv_keys: e.target.value }))
                        }
                        placeholder="例如：config, defaults"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                      {dataSummary && dataSummary.kv.length > 0 && (
                        <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                          <span className="t-sm text-[var(--ink-muted)]">已有 KV：</span>
                          {dataSummary.kv.slice(0, 8).map((item) => (
                            <button
                              key={item.key}
                              type="button"
                              onClick={() => toggleKVKeyChip(item.key)}
                              className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--accent)]"
                            >
                              {item.key}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1.5fr_0.7fr]">
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          读取数据表摘要（供 {'{{table.count}}'} / {'{{table.summary}}'}）
                        </label>
                        <input
                          value={form.summary_table}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, summary_table: e.target.value }))
                          }
                          placeholder="例如：orders"
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                        {dataSummary && dataSummary.tables.length > 0 && (
                          <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                            <span className="t-sm text-[var(--ink-muted)]">已有数据表：</span>
                            {dataSummary.tables.map((t) => (
                              <button
                                key={t.name}
                                type="button"
                                onClick={() =>
                                  setForm((prev) => ({ ...prev, summary_table: t.name }))
                                }
                                className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--accent)]"
                              >
                                {t.name} ({t.row_count})
                              </button>
                            ))}
                          </div>
                        )}
                      </div>
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          摘要条数 (1-20)
                        </label>
                        <input
                          type="number"
                          min={1}
                          max={20}
                          value={form.summary_limit}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, summary_limit: e.target.value }))
                          }
                          className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                      </div>
                    </div>

                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        数据表行过滤（可选，字段=值，逗号分隔，支持 {'{{now.date}}'} / {'{{tomorrow.date}}'}）
                      </label>
                      <input
                        value={form.summary_where}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, summary_where: e.target.value }))
                        }
                        placeholder="例如：day={{tomorrow.date}}"
                        spellCheck={false}
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                    </div>

                    <div className="border-t border-[var(--border-hairline)] pt-3">
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        触发条件（不满足时记录为 skipped 跳过发送）
                      </label>
                      <select
                        value={form.condition_kind}
                        onChange={(e) =>
                          setForm((prev) => ({
                            ...prev,
                            condition_kind: e.target.value as NotifyConditionKind,
                          }))
                        }
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)]"
                      >
                        <option value="always">始终发送 (always)</option>
                        <option value="kv_contains_today_weekday">
                          KV 数组包含当日星期 (kv_contains_today_weekday)
                        </option>
                        <option value="kv_contains_tomorrow_weekday">
                          明天星期几在 KV 列表中（提前一天提醒 · kv_contains_tomorrow_weekday）
                        </option>
                        <option value="kv_equals">KV 字段等于预期值 (kv_equals)</option>
                        <option value="row_count_gt">表格行数大于阈值 (row_count_gt)</option>
                      </select>

                      {(form.condition_kind === 'kv_contains_today_weekday' ||
                        form.condition_kind === 'kv_contains_tomorrow_weekday' ||
                        form.condition_kind === 'kv_equals') && (
                        <div className="mt-2.5 grid grid-cols-1 gap-2.5 sm:grid-cols-3">
                          <div>
                            <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                              KV Key
                            </label>
                            <input
                              value={form.condition_key}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  condition_key: e.target.value,
                                }))
                              }
                              placeholder="config"
                              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                          </div>
                          <div>
                            <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                              JSON 字段路径（可选）
                            </label>
                            <input
                              value={form.condition_path}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  condition_path: e.target.value,
                                }))
                              }
                              placeholder="days"
                              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                          </div>
                          {form.condition_kind === 'kv_equals' && (
                            <div>
                              <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                                预期值
                              </label>
                              <input
                                value={form.condition_expected}
                                onChange={(e) =>
                                  setForm((prev) => ({
                                    ...prev,
                                    condition_expected: e.target.value,
                                  }))
                                }
                                placeholder="true"
                                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                              />
                            </div>
                          )}
                        </div>
                      )}

                      {form.condition_kind === 'row_count_gt' && (
                        <div className="mt-2.5 max-w-[200px]">
                          <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                            行数阈值（大于此值才发送）
                          </label>
                          <input
                            type="number"
                            min={0}
                            value={form.condition_threshold}
                            onChange={(e) =>
                              setForm((prev) => ({
                                ...prev,
                                condition_threshold: e.target.value,
                              }))
                            }
                            className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                          />
                        </div>
                      )}
                    </div>
                  </div>
                )}
              </div>

              <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <span className="t-sm font-medium text-[var(--ink-primary)]">
                  保存后立即启用调度 / 事件监听
                </span>
                <button
                  type="button"
                  role="switch"
                  aria-checked={form.enabled}
                  aria-label="保存后立即启用调度 / 事件监听"
                  onClick={() => setForm((prev) => ({ ...prev, enabled: !prev.enabled }))}
                  className="tb-switch"
                >
                  <span className="tb-switch-thumb" />
                </button>
              </div>
    </>
  );
};
