import React from 'react';
import { Clock, Loader2, X, Zap } from 'lucide-react';
import { ModalDialog } from '../ModalDialog';
import { SpringTabs } from '../motion';
import type { ToolNotificationsPanelController } from './useToolNotificationsPanelController';
import { NotifyRuleAdvancedSection } from './NotifyRuleAdvancedSection';
import { COMMON_TIMEZONES, CRON_PRESETS, EVENT_OPTIONS, SCOPE_SHORT, TEMPLATE_VARS } from './notifyHelpers';

export const NotifyRuleModal: React.FC<{ ctrl: ToolNotificationsPanelController }> = ({ ctrl }) => {
  const { tool, liveUrl, modalOpen, setModalOpen, editingRule, form, setForm, saving, formError, usableConnections, toggleEventSelection, handleSaveRule, appendTemplateVar } = ctrl;
  return (
    <>
      {/* Create / Edit Rule Modal */}
      <ModalDialog
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        lightDismiss={false}
        preventClose={saving}
        ariaLabelledBy="notify-rule-modal-title"
        className="w-full max-w-2xl"
      >
        <form
          onSubmit={handleSaveRule}
          className="flex min-h-0 flex-1 flex-col overflow-y-auto p-5 sm:p-6"
        >
          <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
            <div>
              <h3 id="notify-rule-modal-title" className="t-heading">
                {editingRule ? `编辑通知规则：${editingRule.name}` : '新建通知规则'}
              </h3>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  为微应用「{tool.name}」配置定时或事件推送规则，支持安全变量模板与数据摘要
                </p>
              </div>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                aria-label="关闭"
                className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 space-y-4">
              {/* Name & Channel */}
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    规则名称
                  </label>
                  <input
                    required
                    value={form.name}
                    onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                    placeholder="例如：每日任务提醒"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    绑定通知通道
                  </label>
                  <select
                    required
                    value={form.connection_id}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, connection_id: e.target.value }))
                    }
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  >
                    <option value="">请选择通知通道...</option>
                    {usableConnections.map((c) => (
                      <option key={c.id} value={c.id}>
                        [{SCOPE_SHORT[c.scope] || c.scope}] {c.name}
                        {!c.enabled ? ' (已暂停)' : ''}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              {/* Trigger Mode */}
              <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="t-sm font-semibold text-[var(--ink-primary)]">触发方式</span>
                  <SpringTabs
                    layoutId="notify-trigger-type"
                    size="sm"
                    value={form.trigger_type}
                    onChange={(v) => setForm((prev) => ({ ...prev, trigger_type: v }))}
                    options={[
                      { value: 'cron', label: '定时计划 (Cron)', icon: <Clock className="h-3.5 w-3.5" /> },
                      { value: 'event', label: '数据事件 (Event)', icon: <Zap className="h-3.5 w-3.5" /> },
                    ]}
                  />
                </div>

                {form.trigger_type === 'cron' ? (
                  <div className="space-y-3">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="t-sm text-[var(--ink-muted)]">常用预设：</span>
                      {CRON_PRESETS.map((preset) => (
                        <button
                          key={preset.expr}
                          type="button"
                          onClick={() =>
                            setForm((prev) => ({ ...prev, cron_expr: preset.expr }))
                          }
                          className={`t-sm rounded-lg border px-2 py-0.5 transition-colors ${
                            form.cron_expr === preset.expr
                              ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                              : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'
                          }`}
                        >
                          {preset.label}
                        </button>
                      ))}
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          Cron 表达式（分 时 日 月 周）
                        </label>
                        <input
                          required
                          value={form.cron_expr}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, cron_expr: e.target.value }))
                          }
                          placeholder="30 10 * * 1,2,4"
                          spellCheck={false}
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                        />
                      </div>
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          时区
                        </label>
                        <input
                          required
                          list="tb-common-timezones"
                          value={form.timezone}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, timezone: e.target.value }))
                          }
                          placeholder="Asia/Shanghai"
                          spellCheck={false}
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                        />
                        <datalist id="tb-common-timezones">
                          {COMMON_TIMEZONES.map((tz) => (
                            <option key={tz} value={tz} />
                          ))}
                        </datalist>
                      </div>
                    </div>
                  </div>
                ) : (
                  <div className="space-y-3">
                    <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                      {EVENT_OPTIONS.map((opt) => {
                        const selected = form.events.includes(opt.value);
                        return (
                          <button
                            key={opt.value}
                            type="button"
                            aria-pressed={selected}
                            onClick={() => toggleEventSelection(opt.value)}
                            className={`t-sm flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left transition-colors ${
                              selected
                                ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                                : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:border-[var(--border-strong)]'
                            }`}
                          >
                            <span className="truncate">{opt.label}</span>
                            <span
                              className={`h-2.5 w-2.5 shrink-0 rounded-full ${
                                selected ? 'bg-[var(--accent)]' : 'bg-[var(--border-strong)]'
                              }`}
                            />
                          </button>
                        );
                      })}
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <div>
                        <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                          按表名过滤（可选）
                        </label>
                        <input
                          value={form.filter_table_name}
                          onChange={(e) =>
                            setForm((prev) => ({
                              ...prev,
                              filter_table_name: e.target.value,
                            }))
                          }
                          placeholder="例如：orders"
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                      </div>
                      <div>
                        <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                          按 KV Key 过滤（可选）
                        </label>
                        <input
                          value={form.filter_key}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, filter_key: e.target.value }))
                          }
                          placeholder="例如：config"
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                      </div>
                    </div>
                  </div>
                )}
              </div>

              {/* Message Template */}
              <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="t-sm font-semibold text-[var(--ink-primary)]">消息模板</span>
                  <SpringTabs
                    layoutId="notify-template-format"
                    size="sm"
                    value={form.format}
                    onChange={(v) => setForm((prev) => ({ ...prev, format: v }))}
                    options={[
                      { value: 'card', label: '交互卡片' },
                      { value: 'markdown', label: 'Markdown' },
                      { value: 'text', label: '纯文本' },
                    ]}
                  />
                </div>

                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    消息标题
                  </label>
                  <input
                    value={form.title}
                    onChange={(e) => setForm((prev) => ({ ...prev, title: e.target.value }))}
                    placeholder="例如：每日提醒 · {{now.weekday}}"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>

                <div>
                  <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
                    <label className="t-sm font-medium text-[var(--ink-primary)]">消息正文</label>
                    <span className="t-sm text-[var(--ink-muted)]">点击下方变量插入</span>
                  </div>
                  <textarea
                    rows={4}
                    value={form.body}
                    onChange={(e) => setForm((prev) => ({ ...prev, body: e.target.value }))}
                    placeholder="今天（{{now.date}}）记得及时登记，当前已登记：{{table.count}} 条"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                  <div className="mt-1.5 flex flex-wrap gap-1.5">
                    {TEMPLATE_VARS.map((v) => (
                      <button
                        key={v}
                        type="button"
                        onClick={() => appendTemplateVar(v)}
                        className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
                      >
                        {v}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1.5fr_1fr]">
                  <div>
                    <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                      跳转链接（卡片按钮 / 正文链接）
                    </label>
                    <input
                      value={form.link_url}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, link_url: e.target.value }))
                      }
                      placeholder={liveUrl}
                      spellCheck={false}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                    />
                  </div>
                  <div>
                    <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                      按钮文案
                    </label>
                    <input
                      value={form.link_text}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, link_text: e.target.value }))
                      }
                      placeholder="立即打开"
                      className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                    />
                  </div>
                </div>

                <div className="flex items-center justify-between gap-3 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2.5">
                  <span className="t-sm text-[var(--ink-primary)]">
                    发送时 @所有人（适用于飞书群机器人卡片/文本消息）
                  </span>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={form.mention_all}
                    aria-label="发送时 @所有人"
                    onClick={() =>
                      setForm((prev) => ({ ...prev, mention_all: !prev.mention_all }))
                    }
                    className="tb-switch"
                  >
                    <span className="tb-switch-thumb" />
                  </button>
                </div>
              </div>

              <NotifyRuleAdvancedSection ctrl={ctrl} />

            {formError && (
                <div className="t-sm rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
                  {formError}
                </div>
              )}
            </div>

            <div className="mt-6 flex items-center justify-end gap-2.5 border-t border-[var(--border-hairline)] pt-4">
              <button
                type="button"
                disabled={saving}
                onClick={() => setModalOpen(false)}
                className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={saving}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
              >
                {saving && <Loader2 className="h-4 w-4 animate-spin" />}
                <span>{saving ? '保存中...' : editingRule ? '保存规则' : '创建规则'}</span>
              </button>
            </div>
          </form>
      </ModalDialog>
    </>
  );
};
