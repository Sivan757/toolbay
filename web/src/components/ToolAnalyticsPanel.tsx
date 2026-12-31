import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  BarChart3,
  Check,
  ChevronRight,
  Copy,
  Database,
  Eye,
  RefreshCw,
  SlidersHorizontal,
  Sparkles,
  Users,
} from 'lucide-react';
import { api } from '../api';
import type { ToolAnalytics } from '../types';
import { SpringTabs } from './motion';
import { useToast } from './Toast';

interface ToolAnalyticsPanelProps {
  slug: string;
  onSelectVersionFeedback?: (version: number) => void;
}

const SDK_SNIPPET = `ToolBay.track('submit_order', { channel: "web", count: 1 })`;

export const ToolAnalyticsPanel: React.FC<ToolAnalyticsPanelProps> = ({
  slug,
  onSelectVersionFeedback,
}) => {
  const { notify } = useToast();
  const [days, setDays] = useState<'7' | '30'>('7');
  const [eventFilter, setEventFilter] = useState('');
  const [groupBy, setGroupBy] = useState<string[]>([]);
  const [data, setData] = useState<ToolAnalytics | null>(null);
  const [loading, setLoading] = useState(true);
  const [breakdownLoading, setBreakdownLoading] = useState(false);
  const [error, setError] = useState('');
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const [copiedSnippet, setCopiedSnippet] = useState(false);
  const hasLoadedOnceRef = useRef(false);

  useEffect(() => {
    hasLoadedOnceRef.current = false;
    setEventFilter('');
    setGroupBy([]);
    setData(null);
  }, [slug]);

  const fetchAnalytics = async (
    d: 7 | 30,
    ev: string,
    groups: string[],
    fullSkeleton: boolean
  ) => {
    if (fullSkeleton) {
      setLoading(true);
      setHoverIdx(null);
    } else {
      setBreakdownLoading(true);
    }
    setError('');
    try {
      const res = await api.getToolAnalytics(slug, d, {
        event: ev || undefined,
        groupBy: groups.length > 0 ? groups : undefined,
      });
      setData(res);
      hasLoadedOnceRef.current = true;
    } catch (err) {
      if (fullSkeleton) {
        setError(err instanceof Error ? err.message : '加载访问统计失败');
      }
    } finally {
      setLoading(false);
      setBreakdownLoading(false);
    }
  };

  useEffect(() => {
    const fullSkeleton = !hasLoadedOnceRef.current;
    void fetchAnalytics(Number(days) as 7 | 30, eventFilter, groupBy, fullSkeleton);
  }, [slug, days, eventFilter, groupBy]);

  const maxDailyValue = useMemo(() => {
    if (!data?.daily.length) return 1;
    let max = 1;
    for (const d of data.daily) {
      if (d.views > max) max = d.views;
      if (d.interactions > max) max = d.interactions;
    }
    return max;
  }, [data]);

  const maxEventCount = useMemo(() => {
    if (!data?.events.length) return 1;
    return Math.max(1, ...data.events.map((e) => e.count));
  }, [data]);

  const defaultHighlightIdx = useMemo(() => {
    if (!data?.daily.length) return null;
    for (let i = data.daily.length - 1; i >= 0; i -= 1) {
      const d = data.daily[i];
      if (d.views > 0 || d.interactions > 0) return i;
    }
    return data.daily.length - 1;
  }, [data]);

  const handleCopySnippet = async () => {
    try {
      await navigator.clipboard.writeText(SDK_SNIPPET);
      setCopiedSnippet(true);
      notify('已复制埋点示例代码', 'success');
      window.setTimeout(() => setCopiedSnippet(false), 1800);
    } catch {
      notify('复制失败，请检查剪贴板权限', 'error');
    }
  };

  if (loading) {
    return (
      <div className="mx-auto max-w-5xl space-y-5 px-4 py-6 sm:px-6 sm:py-8">
        <div className="h-9 w-40 rounded-lg bg-[var(--bg-subtle)]" />
        <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
          {[1, 2, 3, 4].map((n) => (
            <div
              key={n}
              className="h-28 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]"
            />
          ))}
        </div>
        <div className="h-64 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]" />
      </div>
    );
  }

  if (error || !data) {
    return (
      <div className="mx-auto max-w-5xl px-4 py-12 sm:px-6">
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8 text-center">
          <p className="t-heading">无法获取分析数据</p>
          <p className="t-body mt-2 text-[var(--ink-secondary)]">{error || '请稍后重试'}</p>
          <button
            type="button"
            onClick={() => void fetchAnalytics(Number(days) as 7 | 30, eventFilter, groupBy, true)}
            className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
          >
            <RefreshCw className="h-4 w-4" /> 重试
          </button>
        </div>
      </div>
    );
  }

  const daily = data.daily;
  const svgW = 720;
  const svgH = 228;
  const padL = 40;
  const padR = 14;
  const padT = 16;
  const padB = 30;
  const plotW = svgW - padL - padR;
  const plotH = svgH - padT - padB;
  const slotW = daily.length > 0 ? plotW / daily.length : plotW;
  const barW = Math.max(3, Math.min(20, slotW * 0.32));
  const activeIdx = hoverIdx !== null ? hoverIdx : defaultHighlightIdx;
  const activeDay = activeIdx !== null ? daily[activeIdx] : null;
  const propKeys = data.available_prop_keys || [];

  const kpiCards = [
    {
      label: '页面浏览',
      hint: `近 ${days} 天总打开次数`,
      value: data.totals.views.toLocaleString(),
      icon: Eye,
      iconClass: 'bg-[var(--accent-soft)] text-[var(--accent)]',
    },
    {
      label: '访问人数',
      hint: '去重后的独立访客数',
      value: data.totals.uv.toLocaleString(),
      icon: Users,
      iconClass: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]',
    },
    {
      label: '操作次数',
      hint: '提交数据与按钮点击合计',
      value: data.totals.interactions.toLocaleString(),
      icon: Activity,
      iconClass: 'bg-[var(--mint-soft)] text-[var(--ok)]',
    },
    {
      label: '数据提交 / 按钮统计',
      hint: '提交表格 · 自定义统计',
      value: (
        <>
          {data.totals.data_writes.toLocaleString()}{' '}
          <span className="font-normal text-[var(--ink-muted)]">/</span>{' '}
          {data.totals.custom_events.toLocaleString()}
        </>
      ),
      icon: Database,
      iconClass: 'bg-[var(--coral-soft)] text-[var(--coral)]',
    },
  ];

  return (
    <div className="mx-auto max-w-5xl space-y-5 px-4 py-6 sm:space-y-6 sm:px-6 sm:py-8">
      {/* Unified Header & Period toggle */}
      <div className="flex flex-wrap items-start justify-between gap-3 sm:items-center">
        <div className="min-w-0">
          <h2 className="t-heading">访问统计</h2>
          <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
            查看近期的浏览次数、访问人数和互动情况
          </p>
        </div>
        <SpringTabs
          layoutId="analytics-period"
          size="sm"
          value={days}
          onChange={(next) => {
            setHoverIdx(null);
            setDays(next);
          }}
          options={[
            { value: '7', label: '近 7 天' },
            { value: '30', label: '近 30 天' },
          ]}
        />
      </div>

      {/* 4 KPI cards */}
      <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
        {kpiCards.map((card) => {
          const Icon = card.icon;
          return (
            <div
              key={card.label}
              className="flex flex-col justify-between rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3.5 transition-colors ease-studio hover:border-[var(--border-strong)] sm:p-5"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="t-sm font-medium text-[var(--ink-secondary)]">{card.label}</span>
                <span
                  className={`inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg ${card.iconClass}`}
                >
                  <Icon className="h-3.5 w-3.5" />
                </span>
              </div>
              <div className="t-display t-num mt-2.5 leading-none">{card.value}</div>
              <p className="t-sm mt-2 truncate text-[var(--ink-muted)]">{card.hint}</p>
            </div>
          );
        })}
      </div>

      {/* Pure-SVG responsive daily bar chart */}
      <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5">
            <h3 className="t-heading inline-flex items-center gap-2">
              <BarChart3 className="h-4 w-4 text-[var(--accent)]" />
              每日趋势
            </h3>
            <div className="t-sm flex items-center gap-3 text-[var(--ink-secondary)]">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2.5 w-2.5 rounded-sm bg-[var(--accent)]" /> 浏览次数
              </span>
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2.5 w-2.5 rounded-sm bg-[var(--ok)]" /> 操作次数
              </span>
            </div>
          </div>

          {activeDay && (
            <div className="t-sm t-num inline-flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5">
              <span className="font-semibold text-[var(--ink-primary)]">{activeDay.day}</span>
              <span className="inline-flex items-center gap-1 text-[var(--ink-secondary)]">
                <span className="h-2 w-2 rounded-full bg-[var(--accent)]" />
                浏览 <strong className="text-[var(--ink-primary)]">{activeDay.views}</strong>
              </span>
              <span className="text-[var(--ink-secondary)]">
                访客 <strong className="text-[var(--ink-primary)]">{activeDay.uv}</strong>
              </span>
              <span className="inline-flex items-center gap-1 text-[var(--ink-secondary)]">
                <span className="h-2 w-2 rounded-full bg-[var(--ok)]" />
                操作 <strong className="text-[var(--ink-primary)]">{activeDay.interactions}</strong>
              </span>
            </div>
          )}
        </div>

        {daily.length === 0 ? (
          <div className="t-body py-12 text-center text-[var(--ink-muted)]">暂无趋势数据</div>
        ) : (
          <div className="mt-4 w-full">
            <svg
              viewBox={`0 0 ${svgW} ${svgH}`}
              className="h-48 w-full select-none overflow-visible sm:h-56"
              role="img"
              aria-label="每日浏览与交互趋势柱状图"
              onMouseLeave={() => setHoverIdx(null)}
            >
              {[0, 0.5, 1].map((ratio) => {
                const y = padT + plotH - ratio * plotH;
                const val = Math.round(maxDailyValue * ratio);
                return (
                  <g key={ratio}>
                    <line
                      x1={padL}
                      y1={y}
                      x2={svgW - padR}
                      y2={y}
                      stroke={ratio === 0 ? 'var(--border-strong)' : 'var(--border-hairline)'}
                      strokeDasharray={ratio === 0 ? undefined : '4 4'}
                    />
                    <text
                      x={padL - 8}
                      y={y + 4}
                      textAnchor="end"
                      fill="var(--ink-muted)"
                      fontSize="12"
                      style={{ fontVariantNumeric: 'tabular-nums' }}
                    >
                      {val}
                    </text>
                  </g>
                );
              })}

              {daily.map((d, idx) => {
                const cx = padL + idx * slotW + slotW / 2;
                const vH = (d.views / maxDailyValue) * plotH;
                const iH = (d.interactions / maxDailyValue) * plotH;
                const isActive = activeIdx === idx;
                const showLabel =
                  daily.length <= 10 ||
                  idx === 0 ||
                  idx === daily.length - 1 ||
                  idx % Math.ceil(daily.length / 6) === 0;

                return (
                  <g
                    key={d.day}
                    onMouseEnter={() => setHoverIdx(idx)}
                    onClick={() => setHoverIdx(idx)}
                    className="cursor-pointer"
                  >
                    <rect
                      x={padL + idx * slotW + 2}
                      y={padT - 4}
                      width={Math.max(4, slotW - 4)}
                      height={plotH + 6}
                      fill={isActive ? 'var(--bg-subtle)' : 'transparent'}
                      opacity={isActive ? 0.75 : 0}
                      rx="6"
                    />
                    <rect
                      x={cx - barW - 1}
                      y={padT + plotH - Math.max(vH, d.views > 0 ? 3 : 0)}
                      width={barW}
                      height={Math.max(vH, d.views > 0 ? 3 : 0)}
                      rx="3"
                      fill="var(--accent)"
                      opacity={isActive ? 1 : hoverIdx === null ? 0.85 : 0.35}
                    />
                    <rect
                      x={cx + 1}
                      y={padT + plotH - Math.max(iH, d.interactions > 0 ? 3 : 0)}
                      width={barW}
                      height={Math.max(iH, d.interactions > 0 ? 3 : 0)}
                      rx="3"
                      fill="var(--ok)"
                      opacity={isActive ? 1 : hoverIdx === null ? 0.85 : 0.35}
                    />
                    {showLabel && (
                      <text
                        x={cx}
                        y={svgH - 6}
                        textAnchor="middle"
                        fill={isActive ? 'var(--ink-primary)' : 'var(--ink-muted)'}
                        fontWeight={isActive ? 600 : 400}
                        fontSize="12"
                        style={{ fontVariantNumeric: 'tabular-nums' }}
                      >
                        {d.day.slice(5)}
                      </text>
                    )}
                  </g>
                );
              })}
            </svg>
            <p className="t-sm mt-2 text-[var(--ink-muted)] sm:hidden">
              点击任意日期柱状条即可切换上方单日明细
            </p>
          </div>
        )}
      </div>

      {/* Bottom grid: Versions table + Events breakdown */}
      <div className="grid grid-cols-1 gap-5 sm:gap-6 lg:grid-cols-[1.45fr_1fr]">
        <div className="min-w-0 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="t-heading">分版本表现</h3>
              <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
                点击任意版本行可快速跳转查看对应版本的用户反馈
              </p>
            </div>
            <span className="t-sm t-num rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
              共 {data.versions.length} 个版本
            </span>
          </div>

          <div className="tb-scroll-fade-x mt-4">
            <table className="w-full border-collapse text-left">
              <thead>
                <tr className="t-sm border-b border-[var(--border-hairline)] text-[var(--ink-muted)]">
                  <th className="py-2 pr-2 font-medium sm:pr-3">版本</th>
                  <th className="py-2 px-1.5 font-medium sm:px-2.5">浏览</th>
                  <th className="py-2 px-1.5 font-medium sm:px-2.5">访客</th>
                  <th className="py-2 px-1.5 font-medium sm:px-2.5">操作</th>
                  <th className="py-2 pl-1.5 text-right font-medium sm:pl-2.5">反馈</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-hairline)]">
                {data.versions.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="t-sm py-8 text-center text-[var(--ink-muted)]">
                      暂无分版本统计
                    </td>
                  </tr>
                ) : (
                  data.versions.map((v) => (
                    <tr
                      key={v.version}
                      onClick={() => onSelectVersionFeedback?.(v.version)}
                      className="t-sm t-num group cursor-pointer transition-colors ease-studio hover:bg-[var(--bg-canvas)]"
                    >
                      <td className="py-3 pr-2 sm:pr-3">
                        <span className="t-mono inline-flex items-center rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-semibold text-[var(--ink-primary)]">
                          v{v.version}
                        </span>
                      </td>
                      <td className="py-3 px-1.5 font-medium text-[var(--ink-primary)] sm:px-2.5">
                        {v.views.toLocaleString()}
                      </td>
                      <td className="py-3 px-1.5 text-[var(--ink-secondary)] sm:px-2.5">
                        {v.uv.toLocaleString()}
                      </td>
                      <td className="py-3 px-1.5 text-[var(--ink-secondary)] sm:px-2.5">
                        {v.interactions.toLocaleString()}
                      </td>
                      <td className="py-3 pl-1.5 text-right sm:pl-2.5">
                        <span className="inline-flex items-center justify-end gap-1 whitespace-nowrap sm:gap-1.5">
                          <span className="text-[var(--ink-primary)]">{v.feedback_count}</span>
                          {v.open_feedback_count > 0 && (
                            <span className="rounded-md bg-[var(--warn)]/12 px-1.5 py-0.5 font-medium text-[var(--warn)]">
                              {v.open_feedback_count} 待处理
                            </span>
                          )}
                          <ChevronRight className="h-3.5 w-3.5 text-[var(--ink-muted)] transition-transform ease-studio group-hover:translate-x-0.5 group-hover:text-[var(--ink-primary)]" />
                        </span>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>

        <div className="min-w-0 flex flex-col justify-between rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
          <div>
            <div className="flex items-center justify-between gap-2">
              <h3 className="t-heading">热门自定义事件</h3>
              {data.events.length > 0 && (
                <span className="t-sm t-num rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                  {data.events.length} 项
                </span>
              )}
            </div>

            {data.events.length === 0 ? (
              <div className="mt-4 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)]/70 px-4 py-6 text-center">
                <p className="t-sm font-medium text-[var(--ink-primary)]">暂未收到自定义统计事件</p>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  想知道大家最常点哪个按钮？只需跟 AI 说「帮我统计每个按钮的点击次数」即可自动接入。
                </p>
              </div>
            ) : (
              <div className="mt-4 space-y-3.5">
                {data.events.map((ev) => {
                  const pct = Math.max(4, Math.round((ev.count / maxEventCount) * 100));
                  const active = eventFilter === ev.event_name;
                  return (
                    <button
                      key={ev.event_name}
                      type="button"
                      onClick={() => {
                        if (propKeys.length > 0) {
                          setEventFilter((cur) => (cur === ev.event_name ? '' : ev.event_name));
                        }
                      }}
                      className={`block w-full rounded-xl p-2 -mx-2 text-left transition-colors ease-studio ${
                        active
                          ? 'bg-[var(--accent-soft)]'
                          : propKeys.length > 0
                            ? 'hover:bg-[var(--bg-canvas)]'
                            : 'cursor-default'
                      }`}
                    >
                      <div className="t-sm flex items-center justify-between gap-2">
                        <span className="t-mono truncate font-medium text-[var(--ink-primary)]">
                          {ev.event_name}
                        </span>
                        <span className="t-num shrink-0 font-semibold text-[var(--ink-secondary)]">
                          {ev.count.toLocaleString()}
                        </span>
                      </div>
                      <div className="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                        <div
                          className="h-full rounded-full bg-[var(--accent)] transition-all duration-300"
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          <details className="mt-5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            <summary className="t-sm flex cursor-pointer items-center justify-between gap-2 font-medium text-[var(--ink-secondary)] select-none hover:text-[var(--ink-primary)]">
              <span className="inline-flex items-center gap-1.5">
                <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" /> 开发者参考代码
              </span>
              <span className="t-sm text-[var(--ink-muted)]">展开查看</span>
            </summary>
            <div className="mt-2.5 flex items-center justify-end">
              <button
                type="button"
                onClick={() => void handleCopySnippet()}
                className="t-sm inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:text-[var(--ink-primary)]"
              >
                {copiedSnippet ? (
                  <>
                    <Check className="h-3.5 w-3.5 text-[var(--ok)]" /> 已复制
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" /> 复制
                  </>
                )}
              </button>
            </div>
            <p className="t-sm t-mono mt-2 break-words rounded-lg bg-[var(--bg-surface)] px-2.5 py-2 text-[var(--ink-secondary)]">
              {SDK_SNIPPET}
            </p>
          </details>
        </div>
      </div>

      {/* Custom Event Property Breakdown (sharing the single period state) */}
      {propKeys.length > 0 && (
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 className="t-heading flex items-center gap-2">
                <SlidersHorizontal className="h-4 w-4 text-[var(--accent)]" />
                事件属性维度拆解
              </h3>
              <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
                复用上方近 {days} 天统计窗口，按埋点事件与属性键值拆解分布明细
              </p>
            </div>

            <select
              aria-label="筛选自定义事件"
              value={eventFilter}
              onChange={(e) => setEventFilter(e.target.value)}
              className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            >
              <option value="">全部事件</option>
              {data.events.map((ev) => (
                <option key={ev.event_name} value={ev.event_name}>
                  {ev.event_name} ({ev.count})
                </option>
              ))}
            </select>
          </div>

          <div className="mt-4 flex flex-wrap items-center gap-2">
            <span className="t-sm text-[var(--ink-muted)]">分组维度：</span>
            {propKeys.map((key) => {
              const active = groupBy.includes(key);
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() =>
                    setGroupBy((prev) =>
                      prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]
                    )
                  }
                  className={`t-sm t-mono rounded-full border px-3 py-1 font-medium transition-colors ease-studio ${
                    active
                      ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                  }`}
                >
                  {key}
                </button>
              );
            })}
            {groupBy.length > 0 && (
              <button
                type="button"
                onClick={() => setGroupBy([])}
                className="t-sm px-2 py-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
              >
                清空
              </button>
            )}
          </div>

          <div className="tb-scroll-fade-x mt-4">
            {breakdownLoading ? (
              <div className="t-sm py-8 text-center text-[var(--ink-muted)]">
                正在汇总维度数据...
              </div>
            ) : data.breakdown && data.breakdown.length > 0 ? (
              <table className="w-full min-w-[420px] border-collapse text-left">
                <thead>
                  <tr className="t-sm border-b border-[var(--border-hairline)] text-[var(--ink-muted)]">
                    <th className="py-2 pr-3 font-medium">事件名</th>
                    <th className="py-2 px-3 font-medium">维度值</th>
                    <th className="py-2 pl-3 text-right font-medium">次数</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-hairline)]">
                  {data.breakdown.map((row, idx) => {
                    const entries = Object.entries(row.dimensions || {});
                    return (
                      <tr key={`${row.event_name}-${idx}`} className="t-sm">
                        <td className="t-mono py-2.5 pr-3 font-medium text-[var(--ink-primary)]">
                          {row.event_name}
                        </td>
                        <td className="py-2.5 px-3">
                          {entries.length > 0 ? (
                            <div className="flex flex-wrap gap-1.5">
                              {entries.map(([k, v]) => (
                                <span
                                  key={k}
                                  className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]"
                                >
                                  {k}={v || '-'}
                                </span>
                              ))}
                            </div>
                          ) : (
                            <span className="text-[var(--ink-muted)]">-</span>
                          )}
                        </td>
                        <td className="t-num py-2.5 pl-3 text-right font-semibold text-[var(--ink-primary)]">
                          {row.count.toLocaleString()}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            ) : (
              <div className="t-sm rounded-xl border border-dashed border-[var(--border-hairline)] bg-[var(--bg-canvas)]/60 py-8 text-center text-[var(--ink-muted)]">
                {groupBy.length === 0
                  ? '点击上方属性维度标签，即可按维度拆解查看事件统计'
                  : '当前筛选条件下暂无拆解数据'}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
