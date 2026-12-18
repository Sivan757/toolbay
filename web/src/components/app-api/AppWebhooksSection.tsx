import React, { useState } from 'react';
import { Bell, Check, ChevronDown, ChevronRight, Copy, Plus, RefreshCw, Send, Trash2, Webhook } from 'lucide-react';
import type { AppAPIPanelController } from './useAppAPIPanelController';
import { WEBHOOK_EVENT_OPTIONS, formatTime } from './appApiHelpers';

export const AppWebhooksSection: React.FC<{
  ctrl: AppAPIPanelController;
  onOpenNotifications?: () => void;
}> = ({ ctrl, onOpenNotifications }) => {
  const { copiedId, webhooksLoading, webhooks, deliveries, webhookUrl, setWebhookUrl, webhookDesc, setWebhookDesc, webhookEvents, creatingWebhook, createdSecret, setCreatedSecret, busyWebhookId, testingWebhookId, setDeleteWebhookTarget, expandedDeliveryId, setExpandedDeliveryId, copyText, loadWebhooks, toggleWebhookEvent, handleCreateWebhook, handleToggleWebhookEnabled, handleTestWebhook } = ctrl;
  const [manualExpand, setManualExpand] = useState(false);
  const isExpanded = manualExpand || webhooks.length > 0 || Boolean(createdSecret);

  return (
    <>
      {/* Section C: Raw Outbound Webhooks (HMAC-SHA256) with Notification Rules convergence guide */}
      <section className="space-y-5 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 className="t-heading flex items-center gap-2">
              <Webhook className="h-4 w-4 text-[var(--accent)]" />
              底层事件直连 Webhook（HMAC-SHA256 原始载荷）
              {webhooks.length > 0 && (
                <span className="t-sm t-num rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                  已启用 {webhooks.length} 条
                </span>
              )}
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              面向自建后端网关，推送带 <span className="t-mono">X-ToolBay-Signature</span> 签名的原始 JSON 事件流；若需飞书群消息卡片、定时汇总或工作空间共享通道，请优先使用「消息推送与定时任务」。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {onOpenNotifications && (
              <button
                type="button"
                onClick={onOpenNotifications}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent-soft)] px-3 py-1.5 font-medium text-[var(--accent)] transition-opacity hover:opacity-90"
              >
                <Bell className="h-3.5 w-3.5" />
                前往消息推送与定时任务
              </button>
            )}
            {webhooks.length === 0 && (
              <button
                type="button"
                onClick={() => setManualExpand((v) => !v)}
                className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
              >
                {isExpanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                {isExpanded ? '收起高级配置' : '展开配置原始 Webhook'}
              </button>
            )}
            {isExpanded && (
              <button
                type="button"
                disabled={webhooksLoading}
                onClick={() => void loadWebhooks()}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${webhooksLoading ? 'animate-spin' : ''}`} />
                刷新状态
              </button>
            )}
          </div>
        </div>

        {isExpanded && (
          <>

        {/* Create Webhook Form */}
        <form
          onSubmit={handleCreateWebhook}
          className="space-y-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4"
        >
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                目标回调 URL
              </label>
              <input
                type="url"
                required
                value={webhookUrl}
                onChange={(e) => setWebhookUrl(e.target.value)}
                placeholder="https://hooks.example.com/toolbay"
                className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
              />
            </div>
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                备注说明（可选）
              </label>
              <input
                type="text"
                value={webhookDesc}
                onChange={(e) => setWebhookDesc(e.target.value)}
                placeholder="例如：同步工单系统 / 飞书自动化通知"
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
              />
            </div>
          </div>

          <div>
            <div className="t-sm mb-1.5 font-medium text-[var(--ink-secondary)]">订阅事件</div>
            <div className="flex flex-wrap gap-2">
              {WEBHOOK_EVENT_OPTIONS.map((opt) => {
                const checked = webhookEvents.includes(opt.value);
                return (
                  <label
                    key={opt.value}
                    className={`t-sm inline-flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-1.5 transition-colors ease-studio ${
                      checked
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                    }`}
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => toggleWebhookEvent(opt.value)}
                    />
                    <span className="t-mono">{opt.label}</span>
                  </label>
                );
              })}
            </div>
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={creatingWebhook || !webhookUrl.trim() || webhookEvents.length === 0}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
            >
              <Plus className="h-4 w-4" />
              {creatingWebhook ? '添加中...' : '添加 Webhook'}
            </button>
          </div>
        </form>

        {/* One-time Signing Secret Banner */}
        {createdSecret && (
          <div className="rounded-xl border border-[var(--accent)]/35 bg-[var(--accent-soft)] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="t-sm font-semibold text-[var(--ink-primary)]">
                Webhook 签名密钥已生成（仅展示一次，请立即复制保存）
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => void copyText('wh-secret', createdSecret, '已复制签名密钥')}
                  className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 font-medium text-white"
                >
                  {copiedId === 'wh-secret' ? (
                    <Check className="h-3.5 w-3.5" />
                  ) : (
                    <Copy className="h-3.5 w-3.5" />
                  )}
                  复制密钥
                </button>
                <button
                  type="button"
                  onClick={() => setCreatedSecret('')}
                  className="t-sm text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                >
                  我已保存，收起
                </button>
              </div>
            </div>
            <p className="t-sm t-mono mt-2 break-all rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)]">
              {createdSecret}
            </p>
            <p className="t-sm mt-2 text-[var(--ink-secondary)]">
              服务端将在每次请求头附带 <span className="t-mono">X-ToolBay-Signature: sha256=...</span>
              ，请使用该密钥验证 HMAC-SHA256 签名。
            </p>
          </div>
        )}

        {/* Webhook List */}
        <div>
          <h4 className="t-sm mb-2.5 font-semibold text-[var(--ink-primary)]">
            已配置的 Webhook（{webhooks.length}）
          </h4>
          {webhooksLoading && webhooks.length === 0 ? (
            <div className="t-sm rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-8 text-center text-[var(--ink-muted)]">
              正在加载 Webhook 列表...
            </div>
          ) : webhooks.length === 0 ? (
            <div className="t-sm rounded-xl border border-dashed border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-8 text-center text-[var(--ink-muted)]">
              暂未配置 Webhook，可在上方表单添加订阅端点。
            </div>
          ) : (
            <div className="divide-y divide-[var(--border-hairline)] rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
              {webhooks.map((wh) => (
                <div
                  key={wh.id}
                  className="flex flex-wrap items-start justify-between gap-4 p-4"
                >
                  <div className="min-w-0 flex-1 space-y-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <span
                        className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                          wh.enabled
                            ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                            : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                        }`}
                      >
                        {wh.enabled ? '已启用' : '已停用'}
                      </span>
                      <span className="t-sm t-mono break-all font-medium text-[var(--ink-primary)]">
                        {wh.url}
                      </span>
                      {wh.secret_preview && (
                        <span className="t-sm t-mono rounded bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-muted)]">
                          {wh.secret_preview}
                        </span>
                      )}
                    </div>

                    {wh.description && (
                      <p className="t-sm text-[var(--ink-secondary)]">{wh.description}</p>
                    )}

                    <div className="flex flex-wrap items-center gap-1.5">
                      {(wh.events || []).map((ev) => (
                        <span
                          key={ev}
                          className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]"
                        >
                          {ev}
                        </span>
                      ))}
                      {typeof wh.last_status === 'number' && wh.last_status > 0 && (
                        <span
                          className={`t-sm t-num rounded-md px-2 py-0.5 font-medium ${
                            wh.last_status >= 200 && wh.last_status < 300
                              ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                              : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                          }`}
                        >
                          最近状态: HTTP {wh.last_status}
                        </span>
                      )}
                      {wh.last_delivered_at && (
                        <span className="t-sm t-num text-[var(--ink-muted)]">
                          最近投递：{formatTime(wh.last_delivered_at)}
                        </span>
                      )}
                    </div>

                    {wh.last_error && (
                      <p className="t-sm text-[var(--danger)]">最近错误：{wh.last_error}</p>
                    )}
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={busyWebhookId === wh.id}
                      onClick={() => void handleToggleWebhookEnabled(wh)}
                      className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                    >
                      {busyWebhookId === wh.id ? '处理中...' : wh.enabled ? '停用' : '启用'}
                    </button>
                    <button
                      type="button"
                      disabled={testingWebhookId === wh.id}
                      onClick={() => void handleTestWebhook(wh)}
                      className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--accent)] transition-colors ease-studio hover:bg-[var(--accent-soft)] disabled:opacity-50"
                    >
                      <Send className="h-3.5 w-3.5" />
                      {testingWebhookId === wh.id ? '发送中...' : '发送测试 (webhook.test)'}
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeleteWebhookTarget(wh)}
                      className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--danger)]/30 bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                      删除
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Recent Delivery Logs */}
        <div>
          <h4 className="t-sm mb-2.5 font-semibold text-[var(--ink-primary)]">
            近期投递日志（tb_webhook_deliveries · {deliveries.length}）
          </h4>
          {deliveries.length === 0 ? (
            <div className="t-sm rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-7 text-center text-[var(--ink-muted)]">
              暂无投递记录，可点击上方「发送测试 (webhook.test)」触发一次签名推送测试。
            </div>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="t-sm border-b border-[var(--border-hairline)] text-[var(--ink-muted)]">
                    <th className="px-3.5 py-2.5 font-medium">状态</th>
                    <th className="px-3.5 py-2.5 font-medium">事件</th>
                    <th className="px-3.5 py-2.5 font-medium">Delivery ID</th>
                    <th className="px-3.5 py-2.5 font-medium">耗时</th>
                    <th className="px-3.5 py-2.5 font-medium">时间</th>
                    <th className="px-3.5 py-2.5 text-right font-medium">详情</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-hairline)]">
                  {deliveries.map((d) => {
                    const expanded = expandedDeliveryId === d.id;
                    const hasDetail = Boolean(
                      d.error || d.request_excerpt || d.response_excerpt || d.url
                    );
                    return (
                      <React.Fragment key={d.id}>
                        <tr className="t-sm bg-[var(--bg-surface)]">
                          <td className="px-3.5 py-2.5">
                            <span
                              className={`t-num inline-flex items-center gap-1 rounded px-2 py-0.5 font-medium ${
                                d.success
                                  ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                                  : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                              }`}
                            >
                              {d.success ? '成功' : '失败'}
                              {d.status_code > 0 ? ` · ${d.status_code}` : ''}
                            </span>
                          </td>
                          <td className="t-mono px-3.5 py-2.5 font-medium text-[var(--ink-primary)]">
                            {d.event}
                          </td>
                          <td className="t-mono px-3.5 py-2.5 text-[var(--ink-secondary)]">
                            {d.delivery_id}
                          </td>
                          <td className="t-num px-3.5 py-2.5 text-[var(--ink-secondary)]">
                            {d.duration_ms} ms
                          </td>
                          <td className="t-num px-3.5 py-2.5 text-[var(--ink-muted)]">
                            {formatTime(d.created)}
                          </td>
                          <td className="px-3.5 py-2.5 text-right">
                            {hasDetail && (
                              <button
                                type="button"
                                onClick={() =>
                                  setExpandedDeliveryId((cur) => (cur === d.id ? '' : d.id))
                                }
                                className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                              >
                                {expanded ? (
                                  <>
                                    收起 <ChevronDown className="h-3.5 w-3.5" />
                                  </>
                                ) : (
                                  <>
                                    查看 <ChevronRight className="h-3.5 w-3.5" />
                                  </>
                                )}
                              </button>
                            )}
                          </td>
                        </tr>
                        {expanded && (
                          <tr className="bg-[var(--bg-canvas)]">
                            <td colSpan={6} className="space-y-2 px-4 py-3">
                              <div className="t-sm t-mono break-all text-[var(--ink-secondary)]">
                                URL: {d.url}
                              </div>
                              {d.error && (
                                <div className="t-sm text-[var(--danger)]">错误：{d.error}</div>
                              )}
                              {d.request_excerpt && (
                                <div>
                                  <div className="t-sm mb-1 font-medium text-[var(--ink-secondary)]">
                                    请求摘要
                                  </div>
                                  <pre className="t-sm t-mono overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-primary)]">
                                    {d.request_excerpt}
                                  </pre>
                                </div>
                              )}
                              {d.response_excerpt && (
                                <div>
                                  <div className="t-sm mb-1 font-medium text-[var(--ink-secondary)]">
                                    响应摘要
                                  </div>
                                  <pre className="t-sm t-mono overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-primary)]">
                                    {d.response_excerpt}
                                  </pre>
                                </div>
                              )}
                            </td>
                          </tr>
                        )}
                      </React.Fragment>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
          </>
        )}
      </section>
    </>
  );
};
