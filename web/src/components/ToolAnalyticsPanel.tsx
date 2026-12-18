import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Activity, Database, Eye, RefreshCw, SlidersHorizontal, Sparkles, Users } from 'lucide-react';
import { api } from '../api';
import type { ToolAnalytics } from '../types';
import { SpringTabs } from './motion';

interface ToolAnalyticsPanelProps {
  slug: string;
  onSelectVersionFeedback?: (version: number) => void;
}

export const ToolAnalyticsPanel: React.FC<ToolAnalyticsPanelProps> = ({
  slug,
  onSelectVersionFeedback,
}) => {
  const [days, setDays] = useState<'7' | '30'>('7');
  const [eventFilter, setEventFilter] = useState('');
  const [groupBy, setGroupBy] = useState<string[]>([]);
  const [data, setData] = useState<ToolAnalytics | null>(null);
  const [loading, setLoading] = useState(true);
  const [breakdownLoading, setBreakdownLoading] = useState(false);
  const [error, setError] = useState('');
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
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

  if (loading) {
    return (
      <div className="mx-auto max-w-5xl space-y-5 px-4 py-8 sm:px-6">
        <div className="h-9 w-40 rounded-lg bg-[var(--bg-subtle)]" />
        <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
          {[1, 2, 3, 4].map((n) => (
            <div
              key={n}
              className="h-24 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]"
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
  const svgH = 220;
  const padL = 36;
  const padR = 12;
  const padT = 16;
  const padB = 28;
  const plotW = svgW - padL - padR;
  const plotH = svgH - padT - padB;
  const slotW = daily.length > 0 ? plotW / daily.length : plotW;
  const barW = Math.max(3, Math.min(18, slotW * 0.34));
  const hoveredDay = hoverIdx !== null ? daily[hoverIdx] : null;
  const propKeys = data.available_prop_keys || [];

  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      {/* Unified Header & Period toggle */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="t-heading">访问与交互分析</h2>
          <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
            自动汇总独立访客、页面浏览、在线数据写入与自定义埋点维度拆解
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
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">浏览 PV</span>
            <Eye className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="t-display t-num mt-2">{data.totals.views.toLocaleString()}</div>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">访客 UV</span>
            <Users className="h-4 w-4 text-[var(--ink-muted)]" />
          </div>
          <div className="t-display t-num mt-2">{data.totals.uv.toLocaleString()}</div>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">总交互</span>
            <Activity className="h-4 w-4 text-[var(--ok)]" />
          </div>
          <div className="t-display t-num mt-2">{data.totals.interactions.toLocaleString()}</div>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 sm:p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">数据写入 / 自定义事件</span>
            <Database className="h-4 w-4 text-[var(--ink-muted)]" />
          </div>
          <div className="t-display t-num mt-2">
            {data.totals.data_writes} <span className="text-[var(--ink-muted)]">/</span>{' '}
            {data.totals.custom_events}
          </div>
        </div>
      </div>

      {/* Pure-SVG responsive daily bar chart */}
      <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-4">
            <h3 className="t-heading">每日趋势</h3>
            <div className="t-sm flex items-center gap-3 text-[var(--ink-secondary)]">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2.5 w-2.5 rounded-sm bg-[var(--accent)]" /> 浏览 PV
              </span>
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2.5 w-2.5 rounded-sm bg-[var(--ok)]" /> 交互次数
              </span>
            </div>
          </div>

          <div className="t-sm t-num min-h-[20px] text-[var(--ink-secondary)]">
            {hoveredDay ? (
              <span>
                <strong className="text-[var(--ink-primary)]">{hoveredDay.day}</strong> · 浏览{' '}
                {hoveredDay.views} · UV {hoveredDay.uv} · 交互 {hoveredDay.interactions}
              </span>
            ) : (
              <span className="text-[var(--ink-muted)]">悬停柱状图查看单日明细</span>
            )}
          </div>
        </div>

        {daily.length === 0 ? (
          <div className="t-body py-12 text-center text-[var(--ink-muted)]">暂无趋势数据</div>
        ) : (
          <div className="mt-4 w-full">
            <svg
              viewBox={`0 0 ${svgW} ${svgH}`}
              className="h-52 w-full select-none overflow-visible"
              role="img"
              aria-label="每日浏览与交互趋势柱状图"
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
                      stroke="#E5E5E0"
                      strokeDasharray={ratio === 0 ? undefined : '3 3'}
                    />
                    <text
                      x={padL - 6}
                      y={y + 4}
                      textAnchor="end"
                      fill="#6E6E68"
                      fontSize="11"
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
                const isHovered = hoverIdx === idx;
                const showLabel =
                  daily.length <= 10 ||
                  idx === 0 ||
                  idx === daily.length - 1 ||
                  idx % Math.ceil(daily.length / 6) === 0;

                return (
                  <g
                    key={d.day}
                    onMouseEnter={() => setHoverIdx(idx)}
                    onMouseLeave={() => setHoverIdx((cur) => (cur === idx ? null : cur))}
                    onClick={() => setHoverIdx(idx)}
                    className="cursor-pointer"
                  >
                    <rect
                      x={padL + idx * slotW}
                      y={padT}
                      width={slotW}
                      height={plotH}
                      fill={isHovered ? '#F1F1EE' : 'transparent'}
                      rx="4"
                    />
                    <rect
                      x={cx - barW - 1}
                      y={padT + plotH - Math.max(vH, d.views > 0 ? 2 : 0)}
                      width={barW}
                      height={Math.max(vH, d.views > 0 ? 2 : 0)}
                      rx="2"
                      fill="#2347E5"
                      opacity={isHovered || hoverIdx === null ? 0.92 : 0.45}
                    />
                    <rect
                      x={cx + 1}
                      y={padT + plotH - Math.max(iH, d.interactions > 0 ? 2 : 0)}
                      width={barW}
                      height={Math.max(iH, d.interactions > 0 ? 2 : 0)}
                      rx="2"
                      fill="#0F766E"
                      opacity={isHovered || hoverIdx === null ? 0.9 : 0.45}
                    />
                    {showLabel && (
                      <text
                        x={cx}
                        y={svgH - 6}
                        textAnchor="middle"
                        fill={isHovered ? '#141413' : '#6E6E68'}
                        fontSize="11"
                        style={{ fontVariantNumeric: 'tabular-nums' }}
                      >
                        {d.day.slice(5)}
                      </text>
                    )}
                  </g>
                );
              })}
            </svg>
          </div>
        )}
      </div>

      {/* Bottom grid: Versions table + Events breakdown */}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1.45fr_1fr]">
        <div className="min-w-0 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <h3 className="t-heading">分版本表现</h3>
          <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
            点击任意版本行可快速跳转查看对应版本的用户反馈
          </p>
          <div className="mt-4 overflow-x-auto">
            <table className="w-full border-collapse text-left">
              <thead>
                <tr className="t-sm border-b border-[var(--border-hairline)] text-[var(--ink-muted)]">
                  <th className="py-2 pr-3 font-medium">版本</th>
                  <th className="py-2 px-3 font-medium">浏览</th>
                  <th className="py-2 px-3 font-medium">UV</th>
                  <th className="py-2 px-3 font-medium">交互</th>
                  <th className="py-2 pl-3 font-medium">反馈</th>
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
                      className="t-sm t-num cursor-pointer transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                    >
                      <td className="t-mono py-2.5 pr-3 font-semibold text-[var(--ink-primary)]">
                        v{v.version}
                      </td>
                      <td className="py-2.5 px-3 text-[var(--ink-primary)]">{v.views}</td>
                      <td className="py-2.5 px-3 text-[var(--ink-secondary)]">{v.uv}</td>
                      <td className="py-2.5 px-3 text-[var(--ink-secondary)]">{v.interactions}</td>
                      <td className="py-2.5 pl-3">
                        <span className="text-[var(--ink-primary)]">{v.feedback_count}</span>
                        {v.open_feedback_count > 0 && (
                          <span className="ml-1.5 rounded-full bg-[var(--warn)]/12 px-1.5 py-0.5 text-[var(--warn)]">
                            {v.open_feedback_count} 待处理
                          </span>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>

        <div className="min-w-0 flex flex-col justify-between rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div>
            <h3 className="t-heading">热门自定义事件</h3>
            {data.events.length === 0 ? (
              <p className="t-sm mt-4 text-[var(--ink-muted)]">
                暂未收到自定义埋点事件。在微应用代码中调用下方 SDK 即可上报关键交互。
              </p>
            ) : (
              <div className="mt-4 space-y-3">
                {data.events.map((ev) => {
                  const pct = Math.max(4, Math.round((ev.count / maxEventCount) * 100));
                  return (
                    <div key={ev.event_name}>
                      <div className="t-sm flex items-center justify-between gap-2">
                        <span className="t-mono truncate text-[var(--ink-primary)]">
                          {ev.event_name}
                        </span>
                        <span className="t-num shrink-0 font-medium text-[var(--ink-secondary)]">
                          {ev.count}
                        </span>
                      </div>
                      <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                        <div
                          className="h-full rounded-full bg-[var(--accent)]"
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          <div className="mt-6 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            <div className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
              <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" /> SDK 埋点提示
            </div>
            <p className="t-sm t-mono mt-1.5 break-all text-[var(--ink-secondary)]">
              ToolBay.track(&apos;submit_order&apos;, {'{ channel: "web", count: 1 }'})
            </p>
          </div>
        </div>
      </div>

      {/* Custom Event Property Breakdown (sharing the single period state) */}
      {propKeys.length > 0 && (
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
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
              className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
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

          <div className="mt-4 overflow-x-auto">
            {breakdownLoading ? (
              <div className="t-sm py-8 text-center text-[var(--ink-muted)]">
                正在汇总维度数据...
              </div>
            ) : data.breakdown && data.breakdown.length > 0 ? (
              <table className="w-full border-collapse text-left">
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
                                  className="t-sm t-mono rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]"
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
              <div className="t-sm py-8 text-center text-[var(--ink-muted)]">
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
