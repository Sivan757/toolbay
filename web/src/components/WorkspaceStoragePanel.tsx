import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertCircle,
  ArrowUpRight,
  Bell,
  Box,
  Check,
  Copy,
  Database,
  HardDrive,
  Image as ImageIcon,
  KeyRound,
  Layers,
  Lock,
  Plus,
  RefreshCw,
  Terminal,
} from 'lucide-react';
import { api } from '../api';
import type { StudioWorkspaceTab, WorkspaceDTO, WorkspaceStorageResponse } from '../types';
import type { ConsoleTab } from './console/useCreatorConsoleViewController';
import { useToast } from './Toast';

interface WorkspaceStoragePanelProps {
  activeWorkspace: WorkspaceDTO | null;
  onOpenTool: (slug: string, tab?: StudioWorkspaceTab) => void;
  onSwitchConsoleTab: (tab: ConsoleTab) => void;
  onOpenPublish: () => void;
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  const kb = bytes / 1024;
  if (kb < 1024) return `${kb < 10 ? kb.toFixed(1) : Math.round(kb)} KB`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb < 10 ? mb.toFixed(2) : mb.toFixed(1)} MB`;
  return `${(mb / 1024).toFixed(2)} GB`;
}

const SCOPE_LABELS: Record<string, string> = {
  deploy: '发布',
  read: '读取',
  'data:read': '读数据',
  'data:write': '写数据',
  'analytics:read': '统计',
};

function formatTokenScopes(scopes: string[]): string {
  if (!scopes || scopes.length === 0) return '全部权限';
  return scopes.map((s) => SCOPE_LABELS[s] || s).join(' · ');
}

function percentOf(used: number, max: number): number {
  if (max <= 0) return 0;
  return Math.min(100, Math.round((used / max) * 100));
}

export const WorkspaceStoragePanel: React.FC<WorkspaceStoragePanelProps> = ({
  activeWorkspace,
  onOpenTool,
  onSwitchConsoleTab,
  onOpenPublish,
}) => {
  const { notify } = useToast();
  const [data, setData] = useState<WorkspaceStorageResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [copiedKey, setCopiedKey] = useState('');

  const workspaceTarget = activeWorkspace?.id || activeWorkspace?.slug || '';

  const loadStorage = useCallback(async () => {
    if (!workspaceTarget) {
      setData(null);
      setLoading(false);
      return;
    }
    setLoading(true);
    setError('');
    try {
      const res = await api.getWorkspaceStorage(workspaceTarget);
      setData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : '无法加载空间存储数据');
    } finally {
      setLoading(false);
    }
  }, [workspaceTarget]);

  useEffect(() => {
    void loadStorage();
  }, [loadStorage]);

  const copySnippet = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      notify('已复制到剪贴板', 'success');
      window.setTimeout(() => setCopiedKey(''), 1800);
    } catch {
      notify('复制失败，请手动选中复制', 'error');
    }
  };

  if (!activeWorkspace) {
    return (
      <div className="mt-6 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-10 text-center">
        <p className="t-heading">尚未选择空间</p>
        <p className="t-body mt-2 text-[var(--ink-secondary)]">请先在顶部切换器中选择工作空间。</p>
      </div>
    );
  }

  if (loading && !data) {
    return (
      <div className="mt-6 space-y-6">
        <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
          {[1, 2, 3, 4].map((n) => (
            <div
              key={n}
              className="h-28 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5"
            >
              <div className="h-4 w-20 rounded bg-[var(--bg-subtle)]" />
              <div className="mt-4 h-7 w-24 rounded bg-[var(--bg-subtle)]" />
            </div>
          ))}
        </div>
        <div className="grid grid-cols-1 gap-6 xl:grid-cols-[1.65fr_1fr]">
          <div className="h-72 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]" />
          <div className="h-72 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]" />
        </div>
      </div>
    );
  }

  if (error || !data) {
    return (
      <div className="mx-auto mt-8 max-w-md rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8 text-center">
        <AlertCircle className="mx-auto h-6 w-6 text-[var(--warn)]" />
        <p className="t-heading mt-3">无法加载存储概览</p>
        <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
          {error || '请稍后重试或刷新页面'}
        </p>
        <button
          type="button"
          onClick={() => void loadStorage()}
          className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
        >
          <RefreshCw className="h-4 w-4" /> 重试
        </button>
      </div>
    );
  }

  const { totals, quotas, apps, bindings } = data;
  const dataBytes = totals.kv_bytes + totals.rows_bytes;
  const mediaBytes = totals.blob_bytes + totals.thumbnail_bytes;
  const maxTools = quotas.max_tools > 0 ? quotas.max_tools : 0;
  const toolsUnlimited = quotas.is_unlimited || maxTools <= 0;
  const toolRatio = toolsUnlimited ? 0 : percentOf(totals.tool_count, maxTools);
  const maxVersions = quotas.max_versions > 0 ? quotas.max_versions : 0;
  const highestVersionCount = apps.reduce((m, app) => Math.max(m, app.version_count), 0);
  const versionRatio = maxVersions > 0 ? percentOf(highestVersionCount, maxVersions) : 0;
  const cliSnippet = `toolbay ls --workspace ${data.workspace_slug}`;
  const sdkSnippet = `await ToolBay.kv.set('config', { ready: true });`;
  const hasBindings = bindings.api_tokens.length > 0 || bindings.notify_rules.length > 0;

  return (
    <div className="mt-6 space-y-6">
      {/* Compact quick actions bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="t-sm text-[var(--ink-secondary)]">
            空间 <strong className="font-medium text-[var(--ink-primary)]">{data.workspace_name}</strong>
          </span>
          <span className="t-sm t-mono rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-muted)]">
            {data.workspace_slug}
          </span>
          {quotas.write_pause_hint && (
            <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--amber-soft)] px-2 py-0.5 font-medium text-[var(--warn)]">
              <Lock className="h-3.5 w-3.5" />
              {quotas.tools_limit_reached ? '已达应用上限' : `${quotas.readonly_app_count} 个应用只读`}
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={loading}
            onClick={() => void loadStorage()}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </button>
          <button
            type="button"
            onClick={() => onSwitchConsoleTab('apps')}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
          >
            <Layers className="h-3.5 w-3.5" /> 应用列表
          </button>
          <button
            type="button"
            onClick={() => onSwitchConsoleTab('tokens')}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
          >
            <KeyRound className="h-3.5 w-3.5" /> 管理令牌
          </button>
        </div>
      </div>

      {/* 4-KPI Summary Strip */}
      <section className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">总占用</span>
            <HardDrive className="h-4 w-4 text-[var(--ink-muted)]" />
          </div>
          <div className="t-display t-num mt-2">{formatBytes(totals.total_bytes)}</div>
          <p className="t-sm t-num mt-2 text-[var(--ink-muted)]">
            {totals.tool_count} 个应用 · {totals.version_count} 个版本
          </p>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">应用包</span>
            <Box className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="t-display t-num mt-2">{formatBytes(totals.cas_bytes)}</div>
          <p className="t-sm mt-2 text-[var(--ink-muted)]">相同文件自动共享</p>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">应用数据</span>
            <Database className="h-4 w-4 text-[var(--mint)]" />
          </div>
          <div className="t-display t-num mt-2">{formatBytes(dataBytes)}</div>
          <p className="t-sm t-num mt-2 text-[var(--ink-muted)]">
            {totals.row_count.toLocaleString()} 条记录 · {totals.kv_count} 项配置
          </p>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="flex items-center justify-between text-[var(--ink-secondary)]">
            <span className="t-sm font-medium">附件与预览图</span>
            <ImageIcon className="h-4 w-4 text-[var(--coral)]" />
          </div>
          <div className="t-display t-num mt-2">{formatBytes(mediaBytes)}</div>
          <p className="t-sm t-num mt-2 text-[var(--ink-muted)]">
            {totals.blob_count} 个附件 · 预览图 {formatBytes(totals.thumbnail_bytes)}
          </p>
        </div>
      </section>

      {/* Main 2-column layout (Altare Console inspired) */}
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-[1.65fr_1fr]">
        {/* Left Column */}
        <div className="min-w-0 space-y-6">
          {/* Quotas & Soft Write-Pause Note */}
          <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="t-heading">配额</h2>
              <span className="t-sm text-[var(--ink-muted)]">达到上限时仅暂停新增写入，浏览与读取不受影响</span>
            </div>
            <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-3">
              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
                <div className="t-sm flex items-center justify-between text-[var(--ink-secondary)]">
                  <span>应用数</span>
                  <span className="t-num font-medium text-[var(--ink-primary)]">
                    {toolsUnlimited ? `${totals.tool_count} / 不限` : `${totals.tool_count} / ${maxTools}`}
                  </span>
                </div>
                <div className="mt-2.5 h-2 w-full overflow-hidden rounded-full bg-[var(--border-hairline)]">
                  {!toolsUnlimited && (
                    <div
                      className={`h-full rounded-full transition-all ${quotas.tools_limit_reached ? 'bg-[var(--coral)]' : 'bg-[var(--accent)]'}`}
                      style={{ width: `${toolRatio > 0 ? Math.max(4, toolRatio) : 0}%` }}
                    />
                  )}
                </div>
              </div>
              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
                <div className="t-sm flex items-center justify-between text-[var(--ink-secondary)]">
                  <span>版本上限</span>
                  <span className="t-num font-medium text-[var(--ink-primary)]">
                    {maxVersions > 0 ? `${maxVersions} 版 / 应用` : '不限'}
                  </span>
                </div>
                <div className="mt-2.5 h-2 w-full overflow-hidden rounded-full bg-[var(--border-hairline)]">
                  {maxVersions > 0 && apps.length > 0 && (
                    <div
                      className={`h-full rounded-full transition-all ${versionRatio >= 100 ? 'bg-[var(--coral)]' : 'bg-[var(--mint)]'}`}
                      style={{ width: `${versionRatio > 0 ? Math.max(4, versionRatio) : 0}%` }}
                    />
                  )}
                </div>
              </div>
              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
                <div className="t-sm flex items-center justify-between text-[var(--ink-secondary)]">
                  <span>单个附件上限</span>
                  <span className="t-num font-medium text-[var(--ink-primary)]">
                    {quotas.max_blob_bytes > 0 ? formatBytes(quotas.max_blob_bytes) : '不限'}
                  </span>
                </div>
                <div className="mt-2.5 h-2 w-full rounded-full bg-[var(--border-hairline)]" />
              </div>
            </div>
          </section>

          {/* Per-app storage breakdown table */}
          <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
            <div className="flex flex-wrap items-center justify-between gap-2 pb-4">
              <h2 className="t-heading">应用明细 ({apps.length})</h2>
              <span className="t-sm text-[var(--ink-muted)]">按总占用降序</span>
            </div>

            {apps.length === 0 ? (
              <div className="rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-12 text-center">
                <p className="t-body font-medium text-[var(--ink-primary)]">空间内暂无应用</p>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  发布首个微应用后，这里会自动统计应用包、数据与附件预览图占用。
                </p>
                <button
                  type="button"
                  onClick={onOpenPublish}
                  className="t-sm mt-4 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90"
                >
                  <Plus className="h-4 w-4" /> 发布工具
                </button>
              </div>
            ) : (
              <div className="-mx-5 overflow-x-auto px-5 sm:mx-0 sm:px-0">
                <table className="w-full min-w-[580px] border-collapse text-left">
                  <thead>
                    <tr className="t-sm border-b border-[var(--border-hairline)] text-[var(--ink-muted)]">
                      <th className="py-2.5 pr-3 font-medium">应用</th>
                      <th className="py-2.5 px-2 font-medium">版本</th>
                      <th className="py-2.5 px-2 text-right font-medium">应用包</th>
                      <th className="py-2.5 px-2 text-right font-medium">应用数据</th>
                      <th className="py-2.5 px-2 text-right font-medium">附件与预览图</th>
                      <th className="py-2.5 pl-2 text-right font-medium">总计</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--border-hairline)]">
                    {apps.map((app) => {
                      const share =
                        totals.total_bytes > 0
                          ? Math.round((app.total_bytes / totals.total_bytes) * 100)
                          : 0;
                      const appDataBytes = app.kv_bytes + app.rows_bytes;
                      const appMediaBytes = app.blob_bytes + app.thumbnail_bytes;

                      return (
                        <tr
                          key={app.tool_id}
                          onClick={() => onOpenTool(app.slug, 'data')}
                          className="t-sm cursor-pointer transition-colors ease-studio hover:bg-[var(--bg-canvas)]"
                        >
                          <td className="py-3 pr-3">
                            <div className="flex items-center gap-2">
                              <span className="truncate font-medium text-[var(--ink-primary)]">
                                {app.name}
                              </span>
                              {app.data_readonly && (
                                <span className="shrink-0 rounded bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[13px] text-[var(--ink-secondary)]">
                                  只读
                                </span>
                              )}
                              {!app.has_current_thumbnail && (
                                <span className="shrink-0 rounded bg-[var(--amber-soft)] px-1.5 py-0.5 text-[13px] text-[var(--warn)]">
                                  缺预览图
                                </span>
                              )}
                            </div>
                            <div className="t-mono mt-0.5 text-[var(--ink-muted)]">/{app.slug}</div>
                          </td>
                          <td className="t-num t-mono py-3 px-2 text-[var(--ink-secondary)]">
                            v{app.active_version}
                            <span className="ml-1 text-[var(--ink-muted)]">({app.version_count})</span>
                          </td>
                          <td className="t-num py-3 px-2 text-right text-[var(--ink-secondary)]">
                            {formatBytes(app.cas_bytes)}
                          </td>
                          <td className="t-num py-3 px-2 text-right text-[var(--ink-secondary)]">
                            {formatBytes(appDataBytes)}
                          </td>
                          <td className="t-num py-3 px-2 text-right text-[var(--ink-secondary)]">
                            {formatBytes(appMediaBytes)}
                          </td>
                          <td className="t-num py-3 pl-2 text-right">
                            <div className="font-semibold text-[var(--ink-primary)]">
                              {formatBytes(app.total_bytes)}
                            </div>
                            <div className="mt-1 ml-auto h-1 w-14 overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                              <div
                                className="h-full rounded-full bg-[var(--accent)]"
                                style={{ width: `${app.total_bytes > 0 ? Math.max(2, share) : 0}%` }}
                              />
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          {/* Resource Bindings / Connected Apps */}
          <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
            <div className="flex flex-wrap items-center justify-between gap-2 pb-4">
              <h2 className="t-heading">已连接的应用</h2>
              <span className="t-sm text-[var(--ink-muted)]">
                {bindings.api_tokens.length} 令牌 · {bindings.notify_rules.length} 通知
              </span>
            </div>

            {!hasBindings ? (
              <div className="t-sm rounded-xl border border-dashed border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-8 text-center text-[var(--ink-muted)]">
                当前空间还没有关联的访问令牌或通知规则。
              </div>
            ) : (
              <div className="space-y-4">
                {bindings.api_tokens.length > 0 && (
                  <div className="space-y-2">
                    <div className="t-sm flex items-center justify-between text-[var(--ink-secondary)]">
                      <span className="inline-flex items-center gap-1.5 font-medium">
                        <KeyRound className="h-3.5 w-3.5 text-[var(--accent)]" /> 访问令牌
                      </span>
                      <button
                        type="button"
                        onClick={() => onSwitchConsoleTab('tokens')}
                        className="inline-flex items-center gap-0.5 text-[var(--accent)] hover:underline"
                      >
                        管理 <ArrowUpRight className="h-3.5 w-3.5" />
                      </button>
                    </div>
                    {bindings.api_tokens.map((tok) => (
                      <div
                        key={tok.id}
                        className="t-sm flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5"
                      >
                        <div className="flex min-w-0 flex-wrap items-center gap-2">
                          <span className="font-medium text-[var(--ink-primary)]">{tok.name}</span>
                          <span className="t-mono rounded bg-[var(--bg-surface)] px-1.5 py-0.5 text-[var(--ink-muted)]">
                            {tok.token_prefix}
                          </span>
                          {tok.allowed_slugs.length > 0 && (
                            <span className="t-mono rounded bg-[var(--accent-soft)] px-1.5 py-0.5 text-[var(--accent)]">
                              {tok.allowed_slugs.join(', ')}
                            </span>
                          )}
                        </div>
                        <span className="t-num text-[var(--ink-muted)]">
                          {formatTokenScopes(tok.scopes)}
                        </span>
                      </div>
                    ))}
                  </div>
                )}

                {bindings.notify_rules.length > 0 && (
                  <div className="space-y-2">
                    <div className="t-sm flex items-center justify-between text-[var(--ink-secondary)]">
                      <span className="inline-flex items-center gap-1.5 font-medium">
                        <Bell className="h-3.5 w-3.5 text-[var(--mint)]" /> 通知规则
                      </span>
                      <button
                        type="button"
                        onClick={() => onSwitchConsoleTab('connections')}
                        className="inline-flex items-center gap-0.5 text-[var(--accent)] hover:underline"
                      >
                        管理通道 <ArrowUpRight className="h-3.5 w-3.5" />
                      </button>
                    </div>
                    {bindings.notify_rules.map((rule) => (
                      <button
                        key={rule.id}
                        type="button"
                        onClick={() => onOpenTool(rule.tool_slug, 'notifications')}
                        className="t-sm flex w-full flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5 text-left transition-colors ease-studio hover:border-[var(--border-strong)]"
                      >
                        <div className="flex min-w-0 flex-wrap items-center gap-2">
                          <span className="font-medium text-[var(--ink-primary)]">{rule.name}</span>
                          <span className="t-mono text-[var(--ink-muted)]">/{rule.tool_slug}</span>
                          {rule.connection_name && (
                            <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 text-[var(--ink-secondary)]">
                              {rule.connection_name}
                            </span>
                          )}
                        </div>
                        <span
                          className={`rounded px-1.5 py-0.5 font-medium ${
                            !rule.enabled
                              ? 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                              : rule.last_status === 'error'
                                ? 'bg-[var(--danger)]/10 text-[var(--danger)]'
                                : 'bg-[var(--mint-soft)] text-[var(--ok)]'
                          }`}
                        >
                          {!rule.enabled ? '已暂停' : rule.last_status === 'error' ? '异常' : '正常'}
                        </span>
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}
          </section>
        </div>

        {/* Right Column: Altare-inspired "How it works" + Quick snippets */}
        <aside className="space-y-4">
          <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
            <h2 className="t-heading">它是如何运作的</h2>
            <ol className="mt-4 space-y-4">
              <li className="flex items-start gap-3">
                <span className="t-sm t-num flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[var(--accent-soft)] font-semibold text-[var(--accent)]">1</span>
                <div>
                  <p className="t-sm font-medium text-[var(--ink-primary)]">相同文件自动共享</p>
                  <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">多个版本间相同的资源只会保存一份，更新版本不会重复占空间。</p>
                </div>
              </li>
              <li className="flex items-start gap-3">
                <span className="t-sm t-num flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[var(--mint-soft)] font-semibold text-[var(--ok)]">2</span>
                <div>
                  <p className="t-sm font-medium text-[var(--ink-primary)]">每个应用独立存放数据</p>
                  <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">应用的数据记录与配置互不干扰，点击左侧应用即可查看或管理。</p>
                </div>
              </li>
              <li className="flex items-start gap-3">
                <span className="t-sm t-num flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[var(--coral-soft)] font-semibold text-[var(--coral)]">3</span>
                <div>
                  <p className="t-sm font-medium text-[var(--ink-primary)]">自动更新预览与平稳保护</p>
                  <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">作者打开新版应用时会自动刷新封面图；达到上限时仅暂停写入，浏览不受影响。</p>
                </div>
              </li>
            </ol>
          </section>

          <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
            <div className="flex items-center gap-2">
              <Terminal className="h-4 w-4 text-[var(--ink-secondary)]" />
              <h2 className="t-heading">开发者快捷指令</h2>
            </div>

            <div className="mt-4 space-y-3">
              <div>
                <div className="t-sm mb-1.5 flex items-center justify-between text-[var(--ink-secondary)]">
                  <span>命令行工具</span>
                  <button
                    type="button"
                    onClick={() => void copySnippet('cli', cliSnippet)}
                    className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    {copiedKey === 'cli' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                    {copiedKey === 'cli' ? '已复制' : '复制'}
                  </button>
                </div>
                <pre className="t-sm t-mono overflow-x-auto rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2.5 text-[var(--ink-primary)]">
                  {cliSnippet}
                </pre>
              </div>

              <div>
                <div className="t-sm mb-1.5 flex items-center justify-between text-[var(--ink-secondary)]">
                  <span>应用内存储</span>
                  <button
                    type="button"
                    onClick={() => void copySnippet('sdk', sdkSnippet)}
                    className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    {copiedKey === 'sdk' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                    {copiedKey === 'sdk' ? '已复制' : '复制'}
                  </button>
                </div>
                <pre className="t-sm t-mono overflow-x-auto rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2.5 text-[var(--ink-primary)]">
                  {sdkSnippet}
                </pre>
              </div>
            </div>
          </section>
        </aside>
      </div>
    </div>
  );
};
