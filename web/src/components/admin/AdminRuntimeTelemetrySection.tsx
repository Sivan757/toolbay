import React from 'react';
import {
  Activity,
  AlertTriangle,
  RefreshCw,
  Shield,
  Terminal,
  Workflow,
  Zap,
} from 'lucide-react';
import type { AdminPanelViewController } from './useAdminPanelViewController';
import { formatDateTime } from './useAdminPanelViewController';

function formatPercent(rate?: number): string {
  if (typeof rate !== 'number' || !Number.isFinite(rate)) return '0.0%';
  return `${(rate * 100).toFixed(1)}%`;
}

export const AdminRuntimeTelemetrySection: React.FC<{ ctrl: AdminPanelViewController }> = ({
  ctrl,
}) => {
  const {
    runtimeStats,
    telemetryHours,
    setTelemetryHours,
    refreshingTelemetry,
    refreshRuntimeTelemetry,
  } = ctrl;

  const profile = runtimeStats?.runtime_profile || ctrl.settings?.runtime_profile || 'strict';

  return (
    <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="t-heading flex items-center gap-2">
              <Activity className="h-4 w-4 text-[var(--accent)]" />
              <span>运行时健康与异常遥测</span>
            </h2>
            <span
              className={`t-sm inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 font-medium ${
                profile === 'intranet'
                  ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                  : 'bg-[var(--accent-soft)] text-[var(--accent)]'
              }`}
            >
              <Shield className="h-3.5 w-3.5" />
              {profile === 'intranet' ? '内网模式 (intranet)' : '严格公网模式 (strict)'}
            </span>
          </div>
          <p className="t-sm mt-1 text-[var(--ink-secondary)]">
            全局监控请求函数、定时脚本与工作流的调用量、错误率及 Top 失败 / 超时 / OOM 排行
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <select
            aria-label="统计时间窗口"
            value={telemetryHours}
            onChange={(e) => {
              const nextHours = Number(e.target.value);
              setTelemetryHours(nextHours);
              void refreshRuntimeTelemetry(nextHours);
            }}
            className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
          >
            <option value={24}>最近 24 小时</option>
            <option value={72}>最近 72 小时</option>
            <option value={168}>最近 7 天</option>
          </select>
          <button
            type="button"
            disabled={refreshingTelemetry}
            onClick={() => void refreshRuntimeTelemetry(telemetryHours)}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshingTelemetry ? 'animate-spin' : ''}`} />
            {refreshingTelemetry ? '刷新中...' : '刷新遥测'}
          </button>
        </div>
      </div>

      {!runtimeStats ? (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-dashed border-[var(--border-strong)] px-4 py-6">
          <p className="t-sm text-[var(--ink-secondary)]">暂未获取到运行时遥测数据</p>
          <button
            type="button"
            onClick={() => void refreshRuntimeTelemetry(telemetryHours)}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] hover:border-[var(--border-strong)]"
          >
            <RefreshCw className="h-3.5 w-3.5" /> 重新获取
          </button>
        </div>
      ) : (
        <div className="mt-5 space-y-5">
          {/* 3 Summary KPI Cards */}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="flex items-center justify-between">
                <span className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-secondary)]">
                  <Zap className="h-4 w-4 text-[var(--accent)]" />
                  请求函数 (/_fn)
                </span>
                <span
                  className={`t-sm t-num rounded-md px-2 py-0.5 font-semibold ${
                    runtimeStats.functions.error_rate > 0.05
                      ? 'bg-[var(--danger)]/10 text-[var(--danger)]'
                      : 'bg-[var(--mint-soft)] text-[var(--ok)]'
                  }`}
                >
                  异常率 {formatPercent(runtimeStats.functions.error_rate)}
                </span>
              </div>
              <div className="t-heading t-num mt-2 text-[var(--ink-primary)]">
                {runtimeStats.functions.total_logs} 条记录
              </div>
              <div className="t-sm t-num mt-1.5 flex flex-wrap gap-x-3 gap-y-0.5 text-[var(--ink-muted)]">
                <span>正常 {runtimeStats.functions.ok_count}</span>
                <span>流式 {runtimeStats.functions.streamed_count}</span>
                <span className="text-[var(--danger)]">错 {runtimeStats.functions.error_count}</span>
                <span className="text-[var(--warn)]">超时 {runtimeStats.functions.timeout_count}</span>
                <span className="text-[var(--danger)]">OOM {runtimeStats.functions.oom_count}</span>
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="flex items-center justify-between">
                <span className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-secondary)]">
                  <Terminal className="h-4 w-4 text-[var(--coral)]" />
                  定时脚本 (Jobs)
                </span>
                <span
                  className={`t-sm t-num rounded-md px-2 py-0.5 font-semibold ${
                    runtimeStats.jobs.error_rate > 0.05
                      ? 'bg-[var(--danger)]/10 text-[var(--danger)]'
                      : 'bg-[var(--mint-soft)] text-[var(--ok)]'
                  }`}
                >
                  异常率 {formatPercent(runtimeStats.jobs.error_rate)}
                </span>
              </div>
              <div className="t-heading t-num mt-2 text-[var(--ink-primary)]">
                {runtimeStats.jobs.total_runs} 次执行
              </div>
              <div className="t-sm t-num mt-1.5 flex flex-wrap gap-x-3 gap-y-0.5 text-[var(--ink-muted)]">
                <span>成功 {runtimeStats.jobs.success_runs}</span>
                <span className="text-[var(--danger)]">失败 {runtimeStats.jobs.failed_runs}</span>
                <span className="text-[var(--warn)]">超时 {runtimeStats.jobs.timeout_runs}</span>
                <span className="text-[var(--danger)]">OOM {runtimeStats.jobs.oom_runs}</span>
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="flex items-center justify-between">
                <span className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-secondary)]">
                  <Workflow className="h-4 w-4 text-[var(--violet)]" />
                  持久化工作流
                </span>
                <span className="t-sm t-num rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                  活跃 {runtimeStats.workflows.running_runs + runtimeStats.workflows.sleeping_runs + runtimeStats.workflows.waiting_event_runs}
                </span>
              </div>
              <div className="t-heading t-num mt-2 text-[var(--ink-primary)]">
                {runtimeStats.workflows.total_runs} 个实例
              </div>
              <div className="t-sm t-num mt-1.5 flex flex-wrap gap-x-3 gap-y-0.5 text-[var(--ink-muted)]">
                <span>休眠 {runtimeStats.workflows.sleeping_runs}</span>
                <span>等事件 {runtimeStats.workflows.waiting_event_runs}</span>
                <span className="text-[var(--ok)]">完成 {runtimeStats.workflows.succeeded_runs}</span>
                <span className="text-[var(--danger)]">失败 {runtimeStats.workflows.failed_runs}</span>
              </div>
            </div>
          </div>

          {/* Top Failing Functions & Jobs */}
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {/* Top Failing Functions */}
            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]/70 p-4">
              <h3 className="t-sm flex items-center gap-1.5 font-semibold text-[var(--ink-primary)]">
                <AlertTriangle className="h-4 w-4 text-[var(--coral)]" />
                异常函数排行（失败 / 超时 / OOM）
              </h3>
              {!runtimeStats.functions.top_failing ||
              runtimeStats.functions.top_failing.length === 0 ? (
                <p className="t-sm mt-3 text-[var(--ink-muted)]">
                  最近 {runtimeStats.window_hours} 小时内暂无异常函数。
                </p>
              ) : (
                <div className="mt-3 space-y-2">
                  {runtimeStats.functions.top_failing.map((item) => (
                    <div
                      key={item.function_id}
                      className="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="min-w-0">
                          <span className="t-sm font-semibold text-[var(--ink-primary)]">
                            {item.name}
                          </span>
                          <span className="t-sm t-mono ml-2 text-[var(--ink-muted)]">
                            /{item.tool_slug}
                            {item.route}
                          </span>
                        </div>
                        <div className="t-sm t-num flex flex-wrap items-center gap-1.5">
                          {item.error_count > 0 && (
                            <span className="rounded bg-[var(--danger)]/10 px-1.5 py-0.5 font-medium text-[var(--danger)]">
                              错 {item.error_count}
                            </span>
                          )}
                          {item.timeout_count > 0 && (
                            <span className="rounded bg-[var(--amber-soft)] px-1.5 py-0.5 font-medium text-[var(--warn)]">
                              超时 {item.timeout_count}
                            </span>
                          )}
                          {item.oom_count > 0 && (
                            <span className="rounded bg-[var(--danger)]/10 px-1.5 py-0.5 font-medium text-[var(--danger)]">
                              OOM {item.oom_count}
                            </span>
                          )}
                          <span className="text-[var(--ink-muted)]">
                            均 {Math.round(item.avg_duration_ms)}ms
                          </span>
                        </div>
                      </div>
                      {item.last_error && (
                        <p className="t-sm mt-1.5 line-clamp-2 break-all text-[var(--danger)]">
                          {item.last_error}
                        </p>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Top Failing Jobs */}
            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]/70 p-4">
              <h3 className="t-sm flex items-center gap-1.5 font-semibold text-[var(--ink-primary)]">
                <AlertTriangle className="h-4 w-4 text-[var(--warn)]" />
                异常定时脚本排行（失败 / 超时 / OOM）
              </h3>
              {!runtimeStats.jobs.top_failing || runtimeStats.jobs.top_failing.length === 0 ? (
                <p className="t-sm mt-3 text-[var(--ink-muted)]">
                  最近 {runtimeStats.window_hours} 小时内暂无异常定时脚本。
                </p>
              ) : (
                <div className="mt-3 space-y-2">
                  {runtimeStats.jobs.top_failing.map((item) => (
                    <div
                      key={item.job_id}
                      className="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="min-w-0">
                          <span className="t-sm font-semibold text-[var(--ink-primary)]">
                            {item.name}
                          </span>
                          <span className="t-sm t-mono ml-2 text-[var(--ink-muted)]">
                            /{item.tool_slug}
                          </span>
                        </div>
                        <div className="t-sm t-num flex flex-wrap items-center gap-1.5">
                          {item.error_runs > 0 && (
                            <span className="rounded bg-[var(--danger)]/10 px-1.5 py-0.5 font-medium text-[var(--danger)]">
                              败 {item.error_runs}
                            </span>
                          )}
                          {item.timeout_runs > 0 && (
                            <span className="rounded bg-[var(--amber-soft)] px-1.5 py-0.5 font-medium text-[var(--warn)]">
                              超时 {item.timeout_runs}
                            </span>
                          )}
                          {item.oom_runs > 0 && (
                            <span className="rounded bg-[var(--danger)]/10 px-1.5 py-0.5 font-medium text-[var(--danger)]">
                              OOM {item.oom_runs}
                            </span>
                          )}
                          <span className="text-[var(--ink-muted)]">
                            均 {Math.round(item.avg_duration_ms)}ms
                          </span>
                        </div>
                      </div>
                      {item.last_error && (
                        <p className="t-sm mt-1.5 line-clamp-2 break-all text-[var(--danger)]">
                          {item.last_error}
                        </p>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="t-sm t-num text-right text-[var(--ink-muted)]">
            遥测生成时间：{formatDateTime(runtimeStats.generated_at)}
          </div>
        </div>
      )}
    </section>
  );
};
