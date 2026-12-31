import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertCircle,
  Bell,
  Clock,
  Edit3,
  Globe,
  History,
  KeyRound,
  Loader2,
  Play,
  Plus,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Terminal,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api';
import type { JobCapabilities, JobDTO, JobRunDTO, ToolItem } from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { ModalDialog } from './ModalDialog';
import { useToast } from './Toast';
import {
  DEFAULT_JOB_TEMPLATE,
  JOB_CRON_PRESETS,
  JOB_LAST_STATUS_META,
  JOB_RUN_STATUS_META,
  JOB_TIMEZONES,
  EXTERNAL_SYNC_TEMPLATE,
  extractCandidateHostsFromScript,
  formatJobTime,
  formatMemoryMB,
} from './jobs/jobHelpers';

interface ToolJobsPanelProps {
  slug: string;
  tool: ToolItem;
  onOpenNotifications?: () => void;
}

interface SecretRow {
  key: string;
  value: string;
  existing: boolean;
}

export const ToolJobsPanel: React.FC<ToolJobsPanelProps> = ({
  slug,
  tool,
  onOpenNotifications,
}) => {
  const { notify } = useToast();
  const [jobs, setJobs] = useState<JobDTO[]>([]);
  const [canManage, setCanManage] = useState(false);
  const [caps, setCaps] = useState<JobCapabilities | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [editorOpen, setEditorOpen] = useState(false);
  const [editingJob, setEditingJob] = useState<JobDTO | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [formName, setFormName] = useState('');
  const [formDesc, setFormDesc] = useState('');
  const [formEnabled, setFormEnabled] = useState(true);
  const [formCron, setFormCron] = useState('0 9 * * *');
  const [formTz, setFormTz] = useState('Asia/Shanghai');
  const [formHosts, setFormHosts] = useState('');
  const [formScript, setFormScript] = useState(DEFAULT_JOB_TEMPLATE);
  const [formSecrets, setFormSecrets] = useState<SecretRow[]>([]);
  const [deletedSecrets, setDeletedSecrets] = useState<string[]>([]);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [showApiHelp, setShowApiHelp] = useState(false);
  const [formTimeout, setFormTimeout] = useState('');
  const [formMemory, setFormMemory] = useState('');
  const [formMaxHttp, setFormMaxHttp] = useState('');

  const [runsJob, setRunsJob] = useState<JobDTO | null>(null);
  const [runs, setRuns] = useState<JobRunDTO[]>([]);
  const [runsLoading, setRunsLoading] = useState(false);
  const [activeRun, setActiveRun] = useState<JobRunDTO | null>(null);
  const [runningKey, setRunningKey] = useState('');
  const [togglingId, setTogglingId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<JobDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listJobs(slug);
      setJobs(res.items || []);
      setCanManage(Boolean(res.can_manage));
      setCaps(res.capabilities || null);
    } catch (e) {
      setError(e instanceof Error ? e.message : '加载定时脚本失败');
    } finally {
      setLoading(false);
    }
  }, [slug]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const openCreate = () => {
    setEditingJob(null);
    setFormName(`${tool.name} 定时任务`);
    setFormDesc('');
    setFormEnabled(true);
    setFormCron('0 9 * * *');
    setFormTz('Asia/Shanghai');
    setFormHosts('');
    setFormScript(DEFAULT_JOB_TEMPLATE);
    setFormSecrets([]);
    setDeletedSecrets([]);
    setFormTimeout('');
    setFormMemory('');
    setFormMaxHttp('');
    setShowAdvanced(false);
    setFormError('');
    setEditorOpen(true);
  };

  const openEdit = (job: JobDTO) => {
    setEditingJob(job);
    setFormName(job.name);
    setFormDesc(job.description || '');
    setFormEnabled(job.enabled);
    setFormCron(job.cron_expr);
    setFormTz(job.timezone || 'Asia/Shanghai');
    setFormHosts((job.allowed_hosts || []).join(', '));
    setFormScript(job.script);
    setFormSecrets(
      (job.secrets_preview || []).map((k) => ({ key: k, value: '', existing: true }))
    );
    setDeletedSecrets([]);
    setFormTimeout(job.timeout_seconds ? String(job.timeout_seconds) : '');
    setFormMemory(job.memory_limit_mb ? String(job.memory_limit_mb) : '');
    setFormMaxHttp(job.max_http_requests ? String(job.max_http_requests) : '');
    setShowAdvanced(false);
    setFormError('');
    setEditorOpen(true);
  };

  const handleExtractHosts = () => {
    const found = extractCandidateHostsFromScript(formScript);
    if (found.length === 0) {
      notify('脚本中未检测到 http:// 或 https:// 域名', 'info');
      return;
    }
    const existing = formHosts
      .split(/[,\n]+/)
      .map((s) => s.trim().toLowerCase())
      .filter(Boolean);
    const merged = Array.from(new Set([...existing, ...found]));
    setFormHosts(merged.join(', '));
    notify(`已添加 ${found.length} 个域名`, 'success');
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setFormError('');
    try {
      const hosts = formHosts
        .split(/[,\n]+/)
        .map((s) => s.trim())
        .filter(Boolean);
      const secretsPayload: Record<string, string> = {};
      for (const row of formSecrets) {
        const k = row.key.trim();
        if (!k) continue;
        if (row.value.trim() !== '') {
          secretsPayload[k] = row.value;
        }
      }
      const timeoutNum = formTimeout.trim() ? Number(formTimeout.trim()) : undefined;
      const memoryNum = formMemory.trim() ? Number(formMemory.trim()) : undefined;
      const httpNum = formMaxHttp.trim() ? Number(formMaxHttp.trim()) : undefined;

      if (editingJob) {
        await api.updateJob(slug, editingJob.id, {
          name: formName.trim(),
          description: formDesc.trim(),
          enabled: formEnabled,
          cron_expr: formCron.trim(),
          timezone: formTz,
          script: formScript,
          allowed_hosts: hosts,
          ...(Object.keys(secretsPayload).length > 0 ? { secrets: secretsPayload } : {}),
          ...(deletedSecrets.length > 0 ? { delete_secrets: deletedSecrets } : {}),
          ...(timeoutNum ? { timeout_seconds: timeoutNum } : {}),
          ...(memoryNum ? { memory_limit_mb: memoryNum } : {}),
          ...(httpNum ? { max_http_requests: httpNum } : {}),
        });
        notify('定时脚本已更新', 'success');
      } else {
        await api.createJob(slug, {
          name: formName.trim(),
          description: formDesc.trim(),
          enabled: formEnabled,
          cron_expr: formCron.trim(),
          timezone: formTz,
          script: formScript,
          allowed_hosts: hosts,
          ...(Object.keys(secretsPayload).length > 0 ? { secrets: secretsPayload } : {}),
          ...(timeoutNum ? { timeout_seconds: timeoutNum } : {}),
          ...(memoryNum ? { memory_limit_mb: memoryNum } : {}),
          ...(httpNum ? { max_http_requests: httpNum } : {}),
        });
        notify('定时脚本已创建', 'success');
      }
      setEditorOpen(false);
      await loadAll();
    } catch (err) {
      const msg = err instanceof Error ? err.message : '保存失败';
      setFormError(msg);
      notify(msg, 'error');
    } finally {
      setSaving(false);
    }
  };

  const openRunsModal = async (job: JobDTO, highlight?: JobRunDTO) => {
    setRunsJob(job);
    setActiveRun(highlight || null);
    setRunsLoading(true);
    try {
      const res = await api.listJobRuns(slug, job.id, 30);
      const list = res.items || [];
      setRuns(list);
      if (!highlight && list.length > 0) setActiveRun(list[0]);
    } catch (err) {
      notify(err instanceof Error ? err.message : '加载运行日志失败', 'error');
    } finally {
      setRunsLoading(false);
    }
  };

  const handleRun = async (job: JobDTO, dryRun: boolean) => {
    const key = `${job.id}:${dryRun ? 'dry' : 'real'}`;
    setRunningKey(key);
    try {
      const res = await api.runJob(slug, job.id, dryRun);
      const run = res.run;
      notify(
        run.status === 'success'
          ? dryRun
            ? '试跑完成'
            : '执行成功'
          : `执行结束: ${JOB_RUN_STATUS_META[run.status]?.label || run.status}`,
        run.status === 'success' ? 'success' : 'error'
      );
      await loadAll();
      await openRunsModal(job, run);
    } catch (err) {
      notify(err instanceof Error ? err.message : '触发失败', 'error');
    } finally {
      setRunningKey('');
    }
  };

  const handleToggle = async (job: JobDTO) => {
    setTogglingId(job.id);
    try {
      await api.updateJob(slug, job.id, { enabled: !job.enabled });
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '切换状态失败', 'error');
    } finally {
      setTogglingId('');
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteJob(slug, deleteTarget.id);
      notify('定时脚本已删除', 'success');
      setDeleteTarget(null);
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除失败', 'error');
    } finally {
      setDeleting(false);
    }
  };

  const maxPerTool = caps?.max_per_tool ?? 3;

  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Terminal className="h-4 w-4 text-[var(--accent)]" />
              <span>定时脚本 ({jobs.length} / {maxPerTool})</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              按计划自动运行 JS 脚本，用于读写当前应用数据或调用已声明的外部接口。
            </p>
            {caps && (
              <div className="mt-2.5 flex flex-wrap items-center gap-2">
                {caps.runtime_profile && (
                  <span
                    className={`t-sm inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 font-medium ${
                      caps.runtime_profile === 'intranet'
                        ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                        : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                    }`}
                  >
                    {caps.runtime_profile === 'intranet'
                      ? '内网协作模式'
                      : '公网安全模式'}
                  </span>
                )}
                <span className="t-sm inline-flex items-center gap-1 rounded-full bg-[var(--bg-canvas)] px-2.5 py-0.5 text-[var(--ink-secondary)] border border-[var(--border-hairline)]">
                  <ShieldCheck className="h-3.5 w-3.5 text-[var(--ok)]" />
                  单次 ≤ {caps.max_memory_mb} MB · 并发 ≤ {caps.max_concurrent} · 间隔 ≥ {caps.min_interval_minutes} 分钟
                </span>
                {onOpenNotifications && (
                  <button
                    type="button"
                    onClick={onOpenNotifications}
                    className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    <Bell className="h-3.5 w-3.5" />
                    配置运行结果通知
                  </button>
                )}
              </div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void loadAll()}
              disabled={loading}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
            {canManage && (
              <button
                type="button"
                onClick={openCreate}
                disabled={jobs.length >= maxPerTool}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-45"
              >
                <Plus className="h-4 w-4" />
                新建定时脚本
              </button>
            )}
          </div>
        </div>

        {!loading && caps && !caps.enabled && (
          <div className="mt-4 flex items-center gap-2 rounded-xl border border-[var(--amber)]/35 bg-[var(--amber-soft)] px-4 py-3 text-[var(--ink-primary)] t-sm">
            <AlertCircle className="h-4 w-4 shrink-0 text-[var(--warn)]" />
            <span>平台当前未启用定时脚本功能。</span>
          </div>
        )}

        {!loading && caps?.enabled && !canManage && (
          <div className="mt-4 flex items-center gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3 text-[var(--ink-secondary)] t-sm">
            <ShieldCheck className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
            <span>
              当前为只读视图：
              {caps.runtime_profile === 'intranet'
                ? '仅平台管理员或工作区管理员、开发者可创建、修改或触发定时脚本。'
                : '当前处于公网安全模式，仅平台管理员或工作区管理员可创建、修改或触发定时脚本。'}
            </span>
          </div>
        )}

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && jobs.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">正在加载定时脚本...</div>
        ) : jobs.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-12 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">尚未创建定时脚本</p>
            <p className="t-sm mx-auto mt-1.5 max-w-md text-[var(--ink-secondary)]">
              支持定时汇总应用数据、调用外部接口或更新运行状态。
            </p>
            {canManage && (
              <button
                type="button"
                onClick={openCreate}
                className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90"
              >
                <Plus className="h-4 w-4" />
                创建第一个定时脚本
              </button>
            )}
          </div>
        ) : (
          <div className="mt-5 space-y-3.5">
            {jobs.map((job) => {
              const statusMeta = JOB_LAST_STATUS_META[job.last_status || ''];
              return (
                <div
                  key={job.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {job.name}
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            job.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {job.enabled ? '已启用' : '已暂停'}
                        </span>
                        <span className={`t-sm rounded-md px-2 py-0.5 font-medium ${statusMeta.cls}`}>
                          {statusMeta.label}
                        </span>
                      </div>
                      {job.description && (
                        <p className="t-sm text-[var(--ink-secondary)]">{job.description}</p>
                      )}
                      <div className="t-sm flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-secondary)]">
                        <span className="inline-flex items-center gap-1 font-mono">
                          <Clock className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                          {job.cron_expr} ({job.timezone})
                        </span>
                        {job.enabled && job.next_run_at && (
                          <span>下次：{formatJobTime(job.next_run_at)}</span>
                        )}
                        {job.last_run_at && (
                          <span>
                            上次：{formatJobTime(job.last_run_at)}
                            {job.last_duration_ms > 0 ? ` · ${job.last_duration_ms}ms` : ''}
                          </span>
                        )}
                      </div>
                      <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                        {job.allowed_hosts.length === 0 ? (
                          <span className="t-sm rounded-md bg-[var(--bg-canvas)] border border-[var(--border-hairline)] px-2 py-0.5 text-[var(--ink-muted)]">
                            纯本地数据（不访问外部网络）
                          </span>
                        ) : (
                          job.allowed_hosts.map((h) => (
                            <span
                              key={h}
                              className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--bg-canvas)] border border-[var(--border-hairline)] px-2 py-0.5 font-mono text-[var(--ink-secondary)]"
                            >
                              <Globe className="h-3 w-3 text-[var(--accent)]" />
                              {h}
                            </span>
                          ))
                        )}
                        {job.secrets_preview.map((k) => (
                          <span
                            key={k}
                            className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--amber-soft)] px-2 py-0.5 font-mono text-[var(--warn)]"
                          >
                            <KeyRound className="h-3 w-3" />
                            {k}
                          </span>
                        ))}
                      </div>
                      {job.last_error && (
                        <p className="t-sm rounded-lg bg-[var(--danger)]/5 px-2.5 py-1.5 text-[var(--danger)] break-all">
                          {job.last_error}
                        </p>
                      )}
                    </div>

                    <div className="flex max-w-full flex-wrap items-center gap-1.5 sm:shrink-0 sm:justify-end">
                      {canManage && (
                        <button
                          type="button"
                          onClick={() => void handleRun(job, false)}
                          disabled={runningKey !== ''}
                          className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
                        >
                          {runningKey === `${job.id}:real` ? (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" />
                          ) : (
                            <Play className="h-3.5 w-3.5" />
                          )}
                          运行
                        </button>
                      )}
                      <div className="inline-flex max-w-full flex-wrap items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-0.5">
                        {canManage && (
                          <button
                            type="button"
                            onClick={() => void handleRun(job, true)}
                            disabled={runningKey !== ''}
                            className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                          >
                            {runningKey === `${job.id}:dry` ? (
                              <Loader2 className="h-3.5 w-3.5 animate-spin" />
                            ) : (
                              <Play className="h-3.5 w-3.5" />
                            )}
                            试跑
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => void openRunsModal(job)}
                          className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)]"
                        >
                          <History className="h-3.5 w-3.5" />
                          日志
                        </button>
                        {canManage && (
                          <>
                            <button
                              type="button"
                              onClick={() => openEdit(job)}
                              className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)]"
                            >
                              <Edit3 className="h-3.5 w-3.5" />
                              编辑
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleToggle(job)}
                              disabled={togglingId === job.id}
                              className="t-sm rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                            >
                              {job.enabled ? '暂停' : '启用'}
                            </button>
                            <button
                              type="button"
                              onClick={() => setDeleteTarget(job)}
                              aria-label="删除任务"
                              className="t-sm rounded-md p-1.5 text-[var(--danger)] transition-colors hover:bg-[var(--danger)]/10"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          </>
                        )}
                      </div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Editor Modal */}
      <ModalDialog
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        lightDismiss={false}
        preventClose={saving}
        ariaLabelledBy="job-editor-title"
        className="w-full max-w-3xl"
      >
        <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-hairline)] px-5 py-3.5 sm:px-6">
          <h3 id="job-editor-title" className="t-heading">
            {editingJob ? `编辑定时脚本：${editingJob.name}` : '新建定时脚本'}
          </h3>
          <button
            type="button"
            disabled={saving}
            onClick={() => setEditorOpen(false)}
            aria-label="关闭"
            className="rounded-lg p-1.5 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={(e) => void handleSave(e)} className="min-h-0 flex-1 overflow-y-auto px-5 py-4 space-y-4 sm:px-6">
              <div className="grid gap-3 sm:grid-cols-2">
                <label className="block space-y-1">
                  <span className="t-sm font-medium text-[var(--ink-primary)]">任务名称</span>
                  <input
                    required
                    value={formName}
                    onChange={(e) => setFormName(e.target.value)}
                    placeholder="例如：每日数据同步"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </label>
                <label className="block space-y-1">
                  <span className="t-sm font-medium text-[var(--ink-primary)]">备注说明（可选）</span>
                  <input
                    value={formDesc}
                    onChange={(e) => setFormDesc(e.target.value)}
                    placeholder="简述同步对象与预期效果"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </label>
              </div>

              <div className="grid gap-3 sm:grid-cols-3">
                <label className="block space-y-1 sm:col-span-2">
                  <span className="t-sm font-medium text-[var(--ink-primary)]">
                    Cron 表达式（最小间隔 ≥ {caps?.min_interval_minutes ?? 15} 分钟）
                  </span>
                  <input
                    required
                    value={formCron}
                    onChange={(e) => setFormCron(e.target.value)}
                    placeholder="0 9 * * *"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-mono text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </label>
                <label className="block space-y-1">
                  <span className="t-sm font-medium text-[var(--ink-primary)]">时区</span>
                  <select
                    value={formTz}
                    onChange={(e) => setFormTz(e.target.value)}
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  >
                    {JOB_TIMEZONES.map((tz) => (
                      <option key={tz} value={tz}>
                        {tz}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                {JOB_CRON_PRESETS.map((p) => (
                  <button
                    key={p.expr}
                    type="button"
                    onClick={() => setFormCron(p.expr)}
                    className="t-sm rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                  >
                    {p.label}
                  </button>
                ))}
                <div className="ml-auto inline-flex items-center gap-2">
                  <button
                    type="button"
                    role="switch"
                    aria-checked={formEnabled}
                    aria-label="启用定时调度"
                    onClick={() => setFormEnabled((v) => !v)}
                    className="tb-switch"
                  >
                    <span className="tb-switch-thumb" />
                  </button>
                  <span className="t-sm text-[var(--ink-primary)]">启用定时调度</span>
                </div>
              </div>

              {/* Network Permissions */}
              <div className="space-y-1.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="t-sm font-medium text-[var(--ink-primary)] flex items-center gap-1.5">
                    <Globe className="h-3.5 w-3.5 text-[var(--accent)]" />
                    允许访问的外部域名（逗号分隔，留空则仅读写本应用数据）
                  </span>
                  <button
                    type="button"
                    onClick={handleExtractHosts}
                    className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    <Sparkles className="h-3.5 w-3.5" />
                    从脚本提取域名
                  </button>
                </div>
                <input
                  value={formHosts}
                  onChange={(e) => setFormHosts(e.target.value)}
                  placeholder="例如：api.example.com"
                  className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-mono text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                />
                <p className="t-sm text-[var(--ink-muted)]">
                  默认仅支持公网域名；如需访问内网地址，需在平台允许池添加并授权给当前工作空间。
                  {((caps?.workspace_private_hosts && caps.workspace_private_hosts.length > 0) ||
                    (caps?.private_host_allowlist && caps.private_host_allowlist.length > 0)) && (
                    <span>
                      {' '}
                      当前已放行：
                      {(caps.workspace_private_hosts && caps.workspace_private_hosts.length > 0
                        ? caps.workspace_private_hosts
                        : caps.private_host_allowlist || []
                      ).join(', ')}
                    </span>
                  )}
                </p>
              </div>

              {/* Encrypted Secrets */}
              <div className="space-y-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
                <div className="flex items-center justify-between">
                  <span className="t-sm font-medium text-[var(--ink-primary)] flex items-center gap-1.5">
                    <KeyRound className="h-3.5 w-3.5 text-[var(--warn)]" />
                    加密密钥（通过 <code className="font-mono">ctx.secret(&apos;key&apos;)</code> 读取，日志自动隐藏）
                  </span>
                  <button
                    type="button"
                    onClick={() =>
                      setFormSecrets((prev) => [...prev, { key: '', value: '', existing: false }])
                    }
                    disabled={formSecrets.length >= (caps?.max_secrets_per_job ?? 10)}
                    className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline disabled:opacity-45"
                  >
                    <Plus className="h-3.5 w-3.5" />
                    添加密钥
                  </button>
                </div>
                {formSecrets.length === 0 ? (
                  <p className="t-sm text-[var(--ink-muted)]">暂无密钥。请将口令或 API Key 填写在此处，不要直接写入脚本。</p>
                ) : (
                  <div className="space-y-2">
                    {formSecrets.map((row, idx) => (
                      <div key={`${idx}-${row.existing}`} className="flex flex-wrap gap-2">
                        <input
                          value={row.key}
                          disabled={row.existing}
                          onChange={(e) =>
                            setFormSecrets((prev) =>
                              prev.map((r, i) => (i === idx ? { ...r, key: e.target.value } : r))
                            )
                          }
                          placeholder="密钥名，如 api_token"
                          className="t-sm flex-1 min-w-[140px] rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-mono text-[var(--ink-primary)] disabled:opacity-70"
                        />
                        <input
                          type="password"
                          value={row.value}
                          onChange={(e) =>
                            setFormSecrets((prev) =>
                              prev.map((r, i) => (i === idx ? { ...r, value: e.target.value } : r))
                            )
                          }
                          placeholder={row.existing ? '已加密保存（留空保持不变）' : '密钥明文'}
                          className="t-sm flex-[1.4] min-w-[160px] rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-mono text-[var(--ink-primary)]"
                        />
                        <button
                          type="button"
                          onClick={() => {
                            if (row.existing && row.key) {
                              setDeletedSecrets((prev) => [...prev, row.key]);
                            }
                            setFormSecrets((prev) => prev.filter((_, i) => i !== idx));
                          }}
                          className="t-sm rounded-lg border border-[var(--border-hairline)] px-2 py-1.5 text-[var(--danger)] hover:bg-[var(--danger)]/10"
                        >
                          移除
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* Script Editor */}
              <div className="space-y-1.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="t-sm font-medium text-[var(--ink-primary)]">JavaScript 脚本</span>
                  <div className="flex flex-wrap items-center gap-2.5">
                    <button
                      type="button"
                      onClick={() => setFormScript(EXTERNAL_SYNC_TEMPLATE)}
                      className="t-sm text-[var(--accent)] hover:underline"
                    >
                      填入外部同步模板
                    </button>
                    <button
                      type="button"
                      onClick={() => setShowApiHelp((v) => !v)}
                      className="t-sm text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                    >
                      {showApiHelp ? '收起 ctx API 速查' : '查看 ctx API 速查'}
                    </button>
                  </div>
                </div>
                {showApiHelp && (
                  <pre className="t-sm overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 font-mono text-[var(--ink-secondary)]">
{`ctx.job       -> { id, name, slug, trigger, scheduledAt, dryRun, timezone }
ctx.time      -> nowISO() / today(offsetDays) / weekday(offsetDays)
ctx.kv        -> get(key) / set(key, value) / del(key)
ctx.table(t)  -> query({ where, q, sort, limit<=100, offset }) / add / update / remove
ctx.http      -> get(url, opts) / post(url, { form | json | body, headers, query })
ctx.secret(k) -> 读取加密密钥    ctx.sleep(ms) -> 限速等待(<=5000ms)
ctx.log       -> info(...) / warn(...) / error(...)`}
                  </pre>
                )}
                <div className="overflow-hidden rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] focus-within:border-[var(--accent)]">
                  <textarea
                    required
                    rows={12}
                    value={formScript}
                    onChange={(e) => setFormScript(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Tab') {
                        e.preventDefault();
                        const el = e.currentTarget;
                        const start = el.selectionStart;
                        const end = el.selectionEnd;
                        const next = formScript.slice(0, start) + '  ' + formScript.slice(end);
                        setFormScript(next);
                        window.requestAnimationFrame(() => {
                          el.selectionStart = el.selectionEnd = start + 2;
                        });
                      }
                    }}
                    spellCheck={false}
                    className="t-sm block w-full resize-y bg-[var(--bg-surface)] p-3.5 font-mono leading-relaxed text-[var(--ink-primary)] focus:outline-none"
                  />
                  <div className="t-sm t-num flex items-center justify-between border-t border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-1.5 text-[var(--ink-muted)]">
                    <span>{formScript ? formScript.split('\n').length : 0} 行 · {formScript.length} 字符</span>
                    <span>Tab 插入 2 空格缩进</span>
                  </div>
                </div>
              </div>

              {/* Optional Collapsed Advanced Limits */}
              <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5">
                <button
                  type="button"
                  onClick={() => setShowAdvanced((v) => !v)}
                  className="t-sm font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                >
                  {showAdvanced ? '▾ 收起高级选项' : '▸ 高级选项（可选）'}
                </button>
                {showAdvanced && (
                  <div className="mt-3 grid gap-3 sm:grid-cols-3">
                    <label className="block space-y-1">
                      <span className="t-sm text-[var(--ink-secondary)]">
                        超时秒数 (≤ {caps?.max_timeout_seconds ?? 120})
                      </span>
                      <input
                        type="number"
                        min={5}
                        max={caps?.max_timeout_seconds ?? 120}
                        value={formTimeout}
                        onChange={(e) => setFormTimeout(e.target.value)}
                        placeholder={String(caps?.default_timeout_seconds ?? 60)}
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                      />
                    </label>
                    <label className="block space-y-1">
                      <span className="t-sm text-[var(--ink-secondary)]">
                        内存上限 MB (≤ {caps?.max_memory_mb ?? 32})
                      </span>
                      <input
                        type="number"
                        min={16}
                        max={caps?.max_memory_mb ?? 32}
                        value={formMemory}
                        onChange={(e) => setFormMemory(e.target.value)}
                        placeholder={String(caps?.max_memory_mb ?? 32)}
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                      />
                    </label>
                    <label className="block space-y-1">
                      <span className="t-sm text-[var(--ink-secondary)]">
                        HTTP 次数上限 (≤ {caps?.max_http_requests ?? 100})
                      </span>
                      <input
                        type="number"
                        min={1}
                        max={caps?.max_http_requests ?? 100}
                        value={formMaxHttp}
                        onChange={(e) => setFormMaxHttp(e.target.value)}
                        placeholder={String(caps?.max_http_requests ?? 100)}
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                      />
                    </label>
                  </div>
                )}
              </div>

              {formError && (
                <div className="t-sm rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
                  {formError}
                </div>
              )}

              <div className="flex justify-end gap-2 border-t border-[var(--border-hairline)] pt-4">
                <button
                  type="button"
                  disabled={saving}
                  onClick={() => setEditorOpen(false)}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 text-[var(--ink-secondary)] hover:border-[var(--border-strong)] disabled:opacity-50"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90 disabled:opacity-50"
                >
                  {saving && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                  {editingJob ? '保存修改' : '创建任务'}
                </button>
              </div>
        </form>
      </ModalDialog>

      {/* Run Logs Modal */}
      <ModalDialog
        open={Boolean(runsJob)}
        onClose={() => setRunsJob(null)}
        lightDismiss
        ariaLabelledBy="job-runs-title"
        className="w-full max-w-4xl"
      >
        <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-hairline)] px-5 py-3.5">
          <h3 id="job-runs-title" className="t-heading truncate">
            执行日志：{runsJob?.name ?? ''}
          </h3>
          <button
            type="button"
            onClick={() => setRunsJob(null)}
            aria-label="关闭"
            className="rounded-lg p-1.5 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="grid min-h-0 flex-1 grid-cols-1 overflow-y-auto md:grid-cols-5 md:overflow-hidden">
          <div className="space-y-1.5 border-b border-[var(--border-hairline)] p-3 max-h-64 overflow-y-auto md:col-span-2 md:max-h-none md:border-b-0 md:border-r">
            {runsLoading ? (
              <p className="t-sm py-8 text-center text-[var(--ink-muted)]">加载中...</p>
            ) : runs.length === 0 ? (
              <p className="t-sm py-8 text-center text-[var(--ink-muted)]">暂无运行记录</p>
            ) : (
              runs.map((r) => {
                const meta = JOB_RUN_STATUS_META[r.status];
                const selected = activeRun?.id === r.id;
                return (
                  <button
                    key={r.id}
                    type="button"
                    onClick={() => setActiveRun(r)}
                    className={`w-full rounded-lg border px-3 py-2 text-left transition-colors ${
                      selected
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                        : 'border-[var(--border-hairline)] hover:border-[var(--border-strong)]'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className={`t-sm rounded px-1.5 py-0.5 font-medium ${meta.cls}`}>
                        {meta.label}
                        {r.dry_run ? ' · 试跑' : ''}
                      </span>
                      <span className="t-sm text-[var(--ink-muted)]">
                        {r.trigger_source === 'cron' ? '定时' : '手动'}
                      </span>
                    </div>
                    <div className="t-sm mt-1 flex items-center justify-between text-[var(--ink-secondary)]">
                      <span>{formatJobTime(r.created)}</span>
                      <span>{r.duration_ms}ms</span>
                    </div>
                  </button>
                );
              })
            )}
          </div>
          <div className="space-y-3 p-4 md:col-span-3 md:overflow-y-auto">
            {!activeRun ? (
              <p className="t-sm py-10 text-center text-[var(--ink-muted)]">选择左侧一条记录查看详情</p>
            ) : (
              <>
                <div className="t-sm flex flex-wrap items-center gap-3 text-[var(--ink-secondary)]">
                  <span>耗时：<strong>{activeRun.duration_ms} ms</strong></span>
                  <span>内存峰值：<strong>{formatMemoryMB(activeRun.memory_peak_kb)}</strong></span>
                  <span>HTTP 请求：<strong>{activeRun.http_requests}</strong></span>
                  {activeRun.triggered_by && <span>触发者：{activeRun.triggered_by}</span>}
                </div>
                {activeRun.error && (
                  <div className="t-sm rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/5 p-3 text-[var(--danger)] whitespace-pre-wrap break-all">
                    {activeRun.error}
                  </div>
                )}
                {activeRun.result_json !== undefined && activeRun.result_json !== null && (
                  <div className="space-y-1">
                    <div className="t-sm font-medium text-[var(--ink-primary)]">返回值 JSON</div>
                    <pre className="t-sm overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 font-mono text-[var(--ink-primary)]">
                      {JSON.stringify(activeRun.result_json, null, 2)}
                    </pre>
                  </div>
                )}
                <div className="space-y-1">
                  <div className="t-sm font-medium text-[var(--ink-primary)]">运行日志</div>
                  <pre className="t-sm min-h-[120px] overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 font-mono text-[var(--ink-secondary)] whitespace-pre-wrap break-all">
                    {activeRun.logs || '（无日志输出）'}
                  </pre>
                </div>
              </>
            )}
          </div>
        </div>
      </ModalDialog>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除定时脚本"
        description={
          deleteTarget
            ? `确定删除「${deleteTarget.name}」及其全部执行日志吗？此操作不可撤销。`
            : ''
        }
        confirmLabel="确认删除"
        danger
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
};
