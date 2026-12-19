import React from 'react';
import { ChevronDown, ChevronRight, Eye, EyeOff, HelpCircle, Loader2, Plus, X } from 'lucide-react';
import type { ConnectionProviderType, ConnectionScope } from '../../types';
import type { ConnectionsPanelController } from './useConnectionsPanelController';

export const ConnectionFormModal: React.FC<{ ctrl: ConnectionsPanelController }> = ({ ctrl }) => {
  const { mode, isAdmin, modalOpen, setModalOpen, editing, form, setForm, showSecret, setShowSecret, feishuHelpOpen, setFeishuHelpOpen, saving, formError, manageableWorkspaces, handleSubmit } = ctrl;
  return (
    <>
      {/* Create / Edit Connection Modal */}
      {modalOpen && (
        <div
          onClick={() => setModalOpen(false)}
          className="tb-animate-fade-in fixed inset-0 z-[90] flex items-center justify-center bg-black/35 p-4 backdrop-blur-[2px]"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={handleSubmit}
            className="tb-animate-dialog-in max-h-[92vh] w-full max-w-xl overflow-y-auto rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 shadow-2xl sm:p-6"
          >
            <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
              <div>
                <h3 className="t-heading">
                  {editing ? `编辑通知通道：${editing.name}` : '新建通知通道'}
                </h3>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  敏感 Webhook 地址与签名密钥经 AES-256-GCM 加密存储，列表仅展示脱敏摘要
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
              {!editing && (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      通道类型
                    </label>
                    <select
                      value={form.provider_type}
                      onChange={(e) => {
                        const next = e.target.value as ConnectionProviderType;
                        setForm((prev) => ({ ...prev, provider_type: next }));
                        if (next === 'feishu_webhook') setFeishuHelpOpen(true);
                      }}
                      className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                    >
                      <option value="feishu_webhook">飞书群自定义机器人 (Webhook)</option>
                      <option value="generic_webhook">通用 Webhook (JSON + HMAC)</option>
                      <option value="feishu_app_bot" disabled>
                        飞书自建应用机器人（即将支持）
                      </option>
                    </select>
                  </div>

                  {mode === 'console' ? (
                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        共享作用域
                      </label>
                      <select
                        value={form.scope}
                        onChange={(e) =>
                          setForm((prev) => ({
                            ...prev,
                            scope: e.target.value as ConnectionScope,
                          }))
                        }
                        className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                      >
                        <option value="user">个人通道（仅本人可用）</option>
                        {manageableWorkspaces.length > 0 && (
                          <option value="workspace">工作空间通道（空间内开发者共用）</option>
                        )}
                        {isAdmin && <option value="platform">平台共享通道（全站可用）</option>}
                      </select>
                    </div>
                  ) : (
                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        作用域
                      </label>
                      <input
                        disabled
                        value="平台共享通道 (platform)"
                        className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-3 py-2 text-[var(--ink-secondary)]"
                      />
                    </div>
                  )}
                </div>
              )}

              {!editing && mode === 'console' && form.scope === 'workspace' && (
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    所属工作空间
                  </label>
                  <select
                    required
                    value={form.workspace_id}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, workspace_id: e.target.value }))
                    }
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  >
                    {manageableWorkspaces.map((ws) => (
                      <option key={ws.id} value={ws.id}>
                        {ws.name} ({ws.slug})
                      </option>
                    ))}
                  </select>
                </div>
              )}

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    通道名称
                  </label>
                  <input
                    required
                    value={form.name}
                    onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                    placeholder="例如：拼好饭飞书群机器人"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    用途备注（可选）
                  </label>
                  <input
                    value={form.description}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, description: e.target.value }))
                    }
                    placeholder="例如：午饭点餐群定时提醒"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
              </div>

              {form.provider_type === 'feishu_webhook' && (
                <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      飞书机器人 Webhook 地址
                    </label>
                    <input
                      required={!editing}
                      value={form.webhook_url}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, webhook_url: e.target.value }))
                      }
                      placeholder={
                        editing
                          ? '留空保留原 Webhook 地址，填写新地址将覆盖'
                          : 'https://open.feishu.cn/open-apis/bot/v2/hook/...'
                      }
                      spellCheck={false}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      签名校验密钥（可选，推荐开启）
                    </label>
                    <div className="relative">
                      <input
                        type={showSecret ? 'text' : 'password'}
                        value={form.sign_secret}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, sign_secret: e.target.value }))
                        }
                        placeholder={
                          editing
                            ? '留空保持原签名密钥不变'
                            : '在飞书群机器人安全设置中开启「签名校验」后复制'
                        }
                        autoComplete="new-password"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setShowSecret((v) => !v)}
                        aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                      >
                        {showSecret ? (
                          <EyeOff className="h-4 w-4" />
                        ) : (
                          <Eye className="h-4 w-4" />
                        )}
                      </button>
                    </div>
                  </div>

                  {/* Feishu Helper */}
                  <div className="border-t border-[var(--border-hairline)] pt-2.5">
                    <button
                      type="button"
                      onClick={() => setFeishuHelpOpen((v) => !v)}
                      className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--accent)]"
                    >
                      <HelpCircle className="h-4 w-4" />
                      <span>如何获取飞书群机器人 Webhook？</span>
                      {feishuHelpOpen ? (
                        <ChevronDown className="h-3.5 w-3.5" />
                      ) : (
                        <ChevronRight className="h-3.5 w-3.5" />
                      )}
                    </button>
                    {feishuHelpOpen && (
                      <ol className="t-sm mt-2 list-decimal space-y-1 pl-5 text-[var(--ink-secondary)]">
                        <li>打开目标飞书群 → 右上角「设置」→「群机器人」→「添加机器人」→ 选择「自定义机器人」。</li>
                        <li>复制生成的 <span className="t-mono">https://open.feishu.cn/open-apis/bot/v2/hook/...</span> 地址粘贴到上方。</li>
                        <li>（推荐）在机器人安全设置中勾选「签名校验」并复制密钥填入，ToolBay 将自动完成飞书 v2 HMAC-SHA256 签名并支持交互卡片、直达按钮与 @所有人。</li>
                      </ol>
                    )}
                  </div>
                </div>
              )}

              {form.provider_type === 'generic_webhook' && (
                <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      目标 Webhook URL
                    </label>
                    <input
                      required={!editing}
                      value={form.generic_url}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, generic_url: e.target.value }))
                      }
                      placeholder={
                        editing
                          ? '留空保留原目标地址'
                          : 'https://hooks.example.com/toolbay-notify'
                      }
                      spellCheck={false}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                    <p className="t-sm mt-1 text-[var(--ink-muted)]">
                      受默认 SSRF 防护保护（默认禁止内网/环回地址及 3xx 重定向）
                    </p>
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      HMAC 签名密钥（可选）
                    </label>
                    <div className="relative">
                      <input
                        type={showSecret ? 'text' : 'password'}
                        value={form.generic_secret}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, generic_secret: e.target.value }))
                        }
                        placeholder={
                          editing
                            ? '留空保持原签名密钥不变'
                            : '填写后将附带 X-ToolBay-Signature: sha256=... 请求头'
                        }
                        autoComplete="new-password"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setShowSecret((v) => !v)}
                        aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                      >
                        {showSecret ? (
                          <EyeOff className="h-4 w-4" />
                        ) : (
                          <Eye className="h-4 w-4" />
                        )}
                      </button>
                    </div>
                  </div>

                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      载荷模式（Payload Mode）
                    </label>
                    <select
                      value={form.generic_payload_mode}
                      onChange={(e) =>
                        setForm((prev) => ({
                          ...prev,
                          generic_payload_mode: e.target.value as 'rendered' | 'raw_event',
                        }))
                      }
                      className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    >
                      <option value="rendered">rendered — 渲染后的标题与正文 JSON</option>
                      <option value="raw_event">raw_event — 原始领域事件 JSON 直通（兼容旧版 Webhook 验签）</option>
                    </select>
                  </div>

                  <div>
                    <div className="mb-1.5 flex items-center justify-between">
                      <label className="t-sm font-medium text-[var(--ink-primary)]">
                        自定义请求头（可选）
                      </label>
                      <button
                        type="button"
                        onClick={() =>
                          setForm((prev) => ({
                            ...prev,
                            custom_headers: [...prev.custom_headers, { key: '', value: '' }],
                          }))
                        }
                        className="t-sm inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
                      >
                        <Plus className="h-3.5 w-3.5" />
                        添加请求头
                      </button>
                    </div>
                    {form.custom_headers.length > 0 && (
                      <div className="space-y-2">
                        {form.custom_headers.map((row, idx) => (
                          <div key={idx} className="grid grid-cols-[1fr_1fr_auto] gap-2">
                            <input
                              value={row.key}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  custom_headers: prev.custom_headers.map((r, i) =>
                                    i === idx ? { ...r, key: e.target.value } : r
                                  ),
                                }))
                              }
                              placeholder="Header 名"
                              className="t-sm t-mono rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                            <input
                              value={row.value}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  custom_headers: prev.custom_headers.map((r, i) =>
                                    i === idx ? { ...r, value: e.target.value } : r
                                  ),
                                }))
                              }
                              placeholder="Header 值"
                              className="t-sm t-mono rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                            <button
                              type="button"
                              onClick={() =>
                                setForm((prev) => ({
                                  ...prev,
                                  custom_headers: prev.custom_headers.filter((_, i) => i !== idx),
                                }))
                              }
                              aria-label="移除请求头"
                              className="rounded-lg px-2 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--danger)]"
                            >
                              <X className="h-4 w-4" />
                            </button>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              )}

              <label className="t-sm inline-flex cursor-pointer items-center gap-2 text-[var(--ink-primary)]">
                <input
                  type="checkbox"
                  checked={form.enabled}
                  onChange={(e) => setForm((prev) => ({ ...prev, enabled: e.target.checked }))}
                />
                <span>创建/保存后立即启用此通知通道</span>
              </label>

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
                <span>{saving ? '保存中...' : editing ? '保存修改' : '创建通道'}</span>
              </button>
            </div>
          </form>
        </div>
      )}
    </>
  );
};
