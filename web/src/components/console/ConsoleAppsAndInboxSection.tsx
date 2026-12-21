import React, { Suspense } from 'react';
import { AlertTriangle, BarChart3, Bell, Bot, Building2, Check, Database, GitBranch, Lock, MessageSquare, Plus, Settings, Terminal } from 'lucide-react';
import { buildToolURL } from '../../api';
import { FEEDBACK_KIND_META, formatFeedbackTime } from '../../feedbackHelpers';
import { SpringTabs } from '../motion';
import type { CreatorConsoleViewController } from './useCreatorConsoleViewController';

const SharePopover = React.lazy(() =>
  import('../SharePopover').then((m) => ({ default: m.SharePopover }))
);

export const ConsoleAppsAndInboxSection: React.FC<{ ctrl: CreatorConsoleViewController }> = ({ ctrl }) => {
  const { config, workspaces, activeWorkspace, onOpenTool, onOpenPublish, showAllWorkspacesTools, setShowAllWorkspacesTools, filter, setFilter, resolvingId, scopedTools, filteredTools, handleCopyPrompt, handleResolveFeedback } = ctrl;
  const recentFeedback = ctrl.openFeedbackItems;
  return (
    <>
      {/* Main split: My Apps & Feedback Inbox */}
        <div className="mt-8 grid grid-cols-1 gap-8 xl:grid-cols-[1.55fr_1fr]">
          {/* My Apps */}
          <section className="min-w-0 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2.5">
                <h2 className="t-heading">
                  {showAllWorkspacesTools || !activeWorkspace
                    ? `全部应用 (${filteredTools.length})`
                    : `应用 (${filteredTools.length})`}
                </h2>
                {activeWorkspace && workspaces.length > 1 && (
                  <button
                    type="button"
                    onClick={() => setShowAllWorkspacesTools((v) => !v)}
                    className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1 font-medium text-[var(--ink-secondary)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                  >
                    {showAllWorkspacesTools ? '仅当前空间' : '全部空间'}
                  </button>
                )}
              </div>
              <SpringTabs
                layoutId="console-app-filter"
                size="sm"
                value={filter}
                onChange={setFilter}
                options={[
                  { value: 'all', label: '全部' },
                  { value: 'feedback', label: '待反馈' },
                  { value: 'passcode', label: '口令' },
                ]}
              />
            </div>

            {filteredTools.length === 0 ? (
              <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-6 py-12 text-center">
                <p className="t-body text-[var(--ink-secondary)]">
                  {scopedTools.length === 0 && activeWorkspace && !showAllWorkspacesTools
                    ? `工作空间「${activeWorkspace.name}」内暂无微应用`
                    : '当前筛选条件下没有匹配的应用'}
                </p>
                {scopedTools.length === 0 && activeWorkspace && !showAllWorkspacesTools && (
                  <button
                    type="button"
                    onClick={onOpenPublish}
                    className="t-sm mt-4 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90"
                  >
                    <Plus className="h-4 w-4" /> 发布到此空间
                  </button>
                )}
              </div>
            ) : (
              <div className="space-y-3">
                {filteredTools.map((tool) => {
                  const liveUrl = buildToolURL(config, tool);
                  const openFeedback = tool.open_feedback_count || 0;
                  const warningCount = tool.security_warning_count || 0;

                  return (
                    <div
                      key={tool.id}
                      className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)] sm:p-5"
                    >
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <button
                              type="button"
                              onClick={() => onOpenTool(tool.slug, 'preview')}
                              className="t-heading truncate text-left transition-colors ease-studio hover:text-[var(--accent)]"
                            >
                              {tool.name}
                            </button>
                            <span className="t-sm t-mono t-num rounded-md bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[var(--ink-secondary)]">
                              v{tool.active_version}
                            </span>
                            {(showAllWorkspacesTools || !activeWorkspace) && tool.workspace_name && (
                              <span className="t-sm inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                                <Building2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                                {tool.workspace_name}
                              </span>
                            )}
                            <span
                              className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                                tool.visibility === 'public'
                                  ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                                  : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                              }`}
                            >
                              {tool.visibility === 'public' ? '公开' : '仅直链'}
                            </span>
                            {tool.has_passcode && (
                              <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                                <Lock className="h-3.5 w-3.5" /> 口令
                              </span>
                            )}
                            {tool.lifecycle_status === 'archived' && (
                              <span className="t-sm rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                                只读归档
                              </span>
                            )}
                            {tool.lifecycle_status === 'sunsetting' && (
                              <span className="t-sm rounded-md bg-[var(--warn)]/12 px-2 py-0.5 font-medium text-[var(--warn)]">
                                下线冷静期
                              </span>
                            )}
                            {tool.lifecycle_status === 'offline' && (
                              <span className="t-sm rounded-md bg-[var(--danger)]/10 px-2 py-0.5 font-medium text-[var(--danger)]">
                                已下线
                              </span>
                            )}
                            {tool.allow_remix && (
                              <span className="t-sm rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                                可复刻
                              </span>
                            )}
                            {warningCount > 0 && (
                              <button
                                type="button"
                                onClick={() => onOpenTool(tool.slug, 'settings')}
                                className="t-sm t-num inline-flex items-center gap-1 rounded-md bg-[var(--warn)]/10 px-2 py-0.5 font-medium text-[var(--warn)] hover:bg-[var(--warn)]/15"
                              >
                                <AlertTriangle className="h-3.5 w-3.5" /> {warningCount} 项风险提示
                              </button>
                            )}
                          </div>

                          <p className="t-sm mt-1 truncate text-[var(--ink-secondary)]">
                            {tool.description || `/${tool.slug}`}
                          </p>

                          <div className="t-sm t-num mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                            <span>7日浏览 {tool.views_7d ?? 0}</span>
                            <span>UV {tool.uv_7d ?? 0}</span>
                            <span>交互 {tool.interactions_7d ?? 0}</span>
                            <span
                              className={
                                openFeedback > 0 ? 'font-medium text-[var(--warn)]' : undefined
                              }
                            >
                              待处理反馈 {openFeedback}
                            </span>
                          </div>
                        </div>

                        <div className="shrink-0">
                          <Suspense
                            fallback={
                              <span className="t-sm inline-flex items-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-muted)]">
                                分享
                              </span>
                            }
                          >
                            <SharePopover
                              liveUrl={liveUrl}
                              toolName={tool.name}
                              description={tool.description}
                              hasPasscode={tool.has_passcode}
                            />
                          </Suspense>
                        </div>
                      </div>

                      <div className="mt-4 flex flex-wrap items-center gap-1.5 border-t border-[var(--border-hairline)] pt-3">
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'analytics')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <BarChart3 className="h-3.5 w-3.5" /> 分析
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'data')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <Database className="h-3.5 w-3.5" /> 数据
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'feedback')}
                          className="t-sm t-num inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <MessageSquare className="h-3.5 w-3.5" /> 反馈
                          {openFeedback > 0 && (
                            <span className="rounded-full bg-[var(--warn)]/15 px-1.5 py-0.2 text-[var(--warn)]">
                              {openFeedback}
                            </span>
                          )}
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'notifications')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <Bell className="h-3.5 w-3.5" /> 通知
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'jobs')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <Terminal className="h-3.5 w-3.5" /> 定时
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'versions')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <GitBranch className="h-3.5 w-3.5" /> 版本
                        </button>
                        <button
                          type="button"
                          onClick={() => onOpenTool(tool.slug, 'settings')}
                          className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                        >
                          <Settings className="h-3.5 w-3.5" /> 设置
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          {/* Recent Open Feedback Inbox */}
          <section className="min-w-0 space-y-4">
            <div className="flex items-center justify-between gap-3">
              <h2 className="t-heading">待处理反馈 ({recentFeedback.length})</h2>
            </div>

            {recentFeedback.length === 0 ? (
              <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-5 py-12 text-center">
                <p className="t-body font-medium text-[var(--ink-primary)]">暂无待处理反馈</p>
                <p className="t-sm mt-1 text-[var(--ink-muted)]">
                  同事在微应用内提交的 Bug 或功能建议会实时出现在这里。
                </p>
              </div>
            ) : (
              <div className="space-y-3">
                {recentFeedback.map((item) => {
                  const kindMeta = FEEDBACK_KIND_META[item.kind] || FEEDBACK_KIND_META.other;
                  return (
                    <div
                      key={item.id}
                      className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex min-w-0 flex-wrap items-center gap-2">
                          <button
                            type="button"
                            onClick={() => onOpenTool(item.tool_slug, 'feedback')}
                            className="t-body truncate font-semibold text-[var(--ink-primary)] hover:text-[var(--accent)]"
                          >
                            {item.tool_name || item.tool_slug}
                          </button>
                          <span className="t-sm t-mono t-num rounded bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[var(--ink-secondary)]">
                            v{item.version}
                          </span>
                          <span
                            className={`t-sm rounded-md border px-2 py-0.5 font-medium ${kindMeta.className}`}
                          >
                            {kindMeta.label}
                          </span>
                        </div>
                        <span className="t-sm t-num text-[var(--ink-muted)]">
                          {formatFeedbackTime(item.created)}
                        </span>
                      </div>

                      <p className="t-body mt-2.5 whitespace-pre-wrap break-words text-[var(--ink-primary)]">
                        {item.content}
                      </p>

                      {item.contact && (
                        <p className="t-sm mt-2 text-[var(--ink-muted)]">联系方式：{item.contact}</p>
                      )}

                      <div className="mt-3.5 flex flex-wrap items-center gap-2 border-t border-[var(--border-hairline)] pt-3">
                        <button
                          type="button"
                          onClick={() => void handleCopyPrompt(item)}
                          className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                        >
                          <Bot className="h-3.5 w-3.5 text-[var(--accent)]" /> 复制给 AI 修复
                        </button>
                        <button
                          type="button"
                          disabled={resolvingId === item.id}
                          onClick={() => void handleResolveFeedback(item)}
                          className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--ok)]/10 px-3 py-1.5 font-medium text-[var(--ok)] transition-colors ease-studio hover:bg-[var(--ok)]/15 disabled:opacity-50"
                        >
                          <Check className="h-3.5 w-3.5" />
                          {resolvingId === item.id ? '处理中...' : '标记已解决'}
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
    </>
  );
};
