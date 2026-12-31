import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertCircle,
  Edit3,
  Globe,
  History,
  KeyRound,
  Link2,
  Loader2,
  Play,
  Plus,
  Radio,
  RefreshCw,
  Send,
  ShieldCheck,
  Sparkles,
  Trash2,
  Workflow,
  X,
} from 'lucide-react';
import { api } from '../api';
import type {
  ToolItem,
  WorkflowCapabilitiesDTO,
  WorkflowDTO,
} from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { ModalDialog } from './ModalDialog';
import { useToast } from './Toast';
import { extractCandidateHostsFromScript } from './functions/functionHelpers';
import {
  DEFAULT_WORKFLOW_SCRIPT,
  WORKFLOW_RUN_STATUS_META,
  WORKFLOW_STARTER_TEMPLATES,
  formatWorkflowTime,
} from './workflows/workflowHelpers';
import { WorkflowRunsModal } from './workflows/WorkflowRunsModal';

interface ToolWorkflowsPanelProps {
  slug: string;
  tool: ToolItem;
  onOpenConnections?: () => void;
}

interface SecretRow {
  key: string;
  value: string;
  existing: boolean;
}

export const ToolWorkflowsPanel: React.FC<ToolWorkflowsPanelProps> = ({
  slug,
  onOpenConnections,
}) => {
  const { notify } = useToast();
  const [workflows, setWorkflows] = useState<WorkflowDTO[]>([]);
  const [canManage, setCanManage] = useState(false);
  const [caps, setCaps] = useState<WorkflowCapabilitiesDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // Editor modal
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingWf, setEditingWf] = useState<WorkflowDTO | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [formName, setFormName] = useState('');
  const [formDesc, setFormDesc] = useState('');
  const [formEnabled, setFormEnabled] = useState(true);
  const [formHosts, setFormHosts] = useState('');
  const [formScript, setFormScript] = useState(DEFAULT_WORKFLOW_SCRIPT);
  const [formSecrets, setFormSecrets] = useState<SecretRow[]>([]);
  const [deletedSecrets, setDeletedSecrets] = useState<string[]>([]);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [showApiHelp, setShowApiHelp] = useState(false);
  const [formTimeout, setFormTimeout] = useState('');
  const [formMemory, setFormMemory] = useState('');
  const [formMaxHttp, setFormMaxHttp] = useState('');

  // Trigger modal (optional JSON input)
  const [triggerTarget, setTriggerTarget] = useState<WorkflowDTO | null>(null);
  const [triggerInputRaw, setTriggerInputRaw] = useState('{\n  "ticket_id": "T-1001",\n  "applicant": "Alice"\n}');
  const [triggering, setTriggering] = useState(false);

  // Global signal modal
  const [signalModalOpen, setSignalModalOpen] = useState(false);
  const [signalEventKey, setSignalEventKey] = useState('');
  const [signalRunId, setSignalRunId] = useState('');
  const [signalPayloadRaw, setSignalPayloadRaw] = useState('{\n  "approved": true\n}');
  const [sendingSignal, setSendingSignal] = useState(false);

  // Runs & Timeline modal
  const [runsWf, setRunsWf] = useState<WorkflowDTO | null>(null);
  const [highlightRunId, setHighlightRunId] = useState<string | undefined>(undefined);

  const [togglingId, setTogglingId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<WorkflowDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listWorkflows(slug);
      setWorkflows(res.items || []);
      setCanManage(Boolean(res.can_manage));
      setCaps(res.capabilities || null);
    } catch (e) {
      setError(e instanceof Error ? e.message : '加载轻工作流失败');
    } finally {
      setLoading(false);
    }
  }, [slug]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const openCreate = (tplId?: string) => {
    const tpl = WORKFLOW_STARTER_TEMPLATES.find((t) => t.id === tplId) || WORKFLOW_STARTER_TEMPLATES[0];
    setEditingWf(null);
    setFormName(tplId ? tpl.name : '');
    setFormDesc('');
    setFormEnabled(true);
    setFormHosts('');
    setFormScript(tpl.script);
    setFormSecrets([]);
    setDeletedSecrets([]);
    setFormTimeout('');
    setFormMemory('');
    setFormMaxHttp('');
    setShowAdvanced(false);
    setFormError('');
    setEditorOpen(true);
  };

  const openEdit = (wf: WorkflowDTO) => {
    setEditingWf(wf);
    setFormName(wf.name);
    setFormDesc(wf.description || '');
    setFormEnabled(wf.enabled);
    setFormHosts((wf.allowed_hosts || []).join(', '));
    setFormScript(wf.script);
    setFormSecrets(
      (wf.secrets_preview || []).map((k) => ({ key: k, value: '', existing: true }))
    );
    setDeletedSecrets([]);
    setFormTimeout(wf.timeout_seconds ? String(wf.timeout_seconds) : '');
    setFormMemory(wf.memory_limit_mb ? String(wf.memory_limit_mb) : '');
    setFormMaxHttp(wf.max_http_requests ? String(wf.max_http_requests) : '');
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
    setFormHosts(Array.from(new Set([...existing, ...found])).join(', '));
    notify(`已添加 ${found.length} 个候选外联域名`, 'success');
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

      if (editingWf) {
        await api.updateWorkflow(slug, editingWf.id, {
          name: formName.trim(),
          description: formDesc.trim(),
          enabled: formEnabled,
          script: formScript,
          allowed_hosts: hosts,
          ...(Object.keys(secretsPayload).length > 0 ? { secrets: secretsPayload } : {}),
          ...(deletedSecrets.length > 0 ? { delete_secrets: deletedSecrets } : {}),
          ...(timeoutNum ? { timeout_seconds: timeoutNum } : {}),
          ...(memoryNum ? { memory_limit_mb: memoryNum } : {}),
          ...(httpNum ? { max_http_requests: httpNum } : {}),
        });
        notify('工作流已更新', 'success');
      } else {
        await api.createWorkflow(slug, {
          name: formName.trim(),
          description: formDesc.trim(),
          enabled: formEnabled,
          script: formScript,
          allowed_hosts: hosts,
          ...(Object.keys(secretsPayload).length > 0 ? { secrets: secretsPayload } : {}),
          ...(timeoutNum ? { timeout_seconds: timeoutNum } : {}),
          ...(memoryNum ? { memory_limit_mb: memoryNum } : {}),
          ...(httpNum ? { max_http_requests: httpNum } : {}),
        });
        notify('工作流已创建', 'success');
      }
      setEditorOpen(false);
      await loadAll();
    } catch (err) {
      const msg = err instanceof Error ? err.message : '保存工作流失败';
      setFormError(msg);
      notify(msg, 'error');
    } finally {
      setSaving(false);
    }
  };

  const handleTrigger = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!triggerTarget) return;
    let parsedInput: unknown;
    if (triggerInputRaw.trim()) {
      try {
        parsedInput = JSON.parse(triggerInputRaw);
      } catch (err) {
        notify(
          `输入 JSON 语法错误：${err instanceof Error ? err.message : '格式错误'}`,
          'error'
        );
        return;
      }
    }
    setTriggering(true);
    try {
      const res = await api.runWorkflow(slug, triggerTarget.id, parsedInput);
      const wf = triggerTarget;
      setTriggerTarget(null);
      notify(`已触发工作流「${wf.name}」`, 'success');
      await loadAll();
      setHighlightRunId(res.run.id);
      setRunsWf(wf);
    } catch (err) {
      notify(err instanceof Error ? err.message : '触发工作流失败', 'error');
    } finally {
      setTriggering(false);
    }
  };

  const handleGlobalSignal = async (e: React.FormEvent) => {
    e.preventDefault();
    const key = signalEventKey.trim();
    if (!key) {
      notify('请填写事件键', 'error');
      return;
    }
    let payload: unknown;
    if (signalPayloadRaw.trim()) {
      try {
        payload = JSON.parse(signalPayloadRaw);
      } catch (err) {
        notify(
          `Payload JSON 解析失败：${err instanceof Error ? err.message : '格式错误'}`,
          'error'
        );
        return;
      }
    }
    setSendingSignal(true);
    try {
      const res = await api.signalWorkflowEvent(slug, {
        event_key: key,
        payload,
        ...(signalRunId.trim() ? { run_id: signalRunId.trim() } : {}),
      });
      setSignalModalOpen(false);
      notify(`信号已发送，唤醒 ${res.matched} 个等待中的工作流实例`, 'success');
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '发送事件信号失败', 'error');
    } finally {
      setSendingSignal(false);
    }
  };

  const handleToggle = async (wf: WorkflowDTO) => {
    setTogglingId(wf.id);
    try {
      await api.updateWorkflow(slug, wf.id, { enabled: !wf.enabled });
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
      await api.deleteWorkflow(slug, deleteTarget.id);
      notify('工作流已删除', 'success');
      setDeleteTarget(null);
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除工作流失败', 'error');
    } finally {
      setDeleting(false);
    }
  };

  const maxPerTool = caps?.max_per_tool ?? 5;

  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-col gap-3 border-b border-[var(--border-hairline)] pb-4 lg:flex-row lg:items-start lg:justify-between">
          <div className="min-w-0 flex-1">
            <h2 className="t-heading flex items-center gap-2">
              <Workflow className="h-4 w-4 text-[var(--violet)]" />
              <span>
                持久化轻工作流 ({workflows.length} / {maxPerTool})
              </span>
            </h2>
            <p className="t-sm mt-1 max-w-2xl text-[var(--ink-secondary)]">
              支持跨小时与跨天持久执行的步骤编排，等待休眠或事件唤醒期间自动保存进度。
            </p>
            {caps && (
              <div className="mt-2.5 flex flex-wrap items-center gap-2">
                <span className="t-sm t-num inline-flex items-center gap-1 rounded-full border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-0.5 text-[var(--ink-secondary)]">
                  <ShieldCheck className="h-3.5 w-3.5 text-[var(--ok)]" />
                  单实例 ≤ {caps.max_steps_per_run} 步 · 最长休眠 {caps.max_sleep_days} 天 · 并发 ≤{' '}
                  {caps.max_concurrent}
                </span>
                {onOpenConnections && (
                  <button
                    type="button"
                    onClick={onOpenConnections}
                    className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    <Link2 className="h-3.5 w-3.5" />
                    管理受管连接
                  </button>
                )}
              </div>
            )}
          </div>
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {canManage && (
              <button
                type="button"
                onClick={() => {
                  setSignalEventKey('');
                  setSignalRunId('');
                  setSignalModalOpen(true);
                }}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
              >
                <Radio className="h-3.5 w-3.5 text-[var(--warn)]" />
                发送事件信号
              </button>
            )}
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
                onClick={() => openCreate()}
                disabled={workflows.length >= maxPerTool || caps?.enabled === false}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-45"
              >
                <Plus className="h-4 w-4" />
                新建工作流
              </button>
            )}
          </div>
        </div>

        {!loading && caps && !caps.enabled && (
          <div className="t-sm mt-4 flex items-center gap-2 rounded-xl border border-[var(--amber)]/35 bg-[var(--amber-soft)] px-4 py-3 text-[var(--ink-primary)]">
            <AlertCircle className="h-4 w-4 shrink-0 text-[var(--warn)]" />
            <span>平台当前未启用持久化工作流功能，请联系管理员开启。</span>
          </div>
        )}

        {!loading && caps?.enabled && !canManage && (
          <div className="t-sm mt-4 flex items-center gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3 text-[var(--ink-secondary)]">
            <ShieldCheck className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
            <span>
              当前为只读视图：
              {caps.runtime_profile === 'intranet'
                ? '仅平台管理员或工作区管理员、开发者可管理与触发工作流。'
                : '当前处于公网安全模式，仅平台管理员或工作区管理员可管理与触发工作流。'}
            </span>
          </div>
        )}

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && workflows.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">正在加载工作流...</div>
        ) : workflows.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-10 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">尚未创建持久化轻工作流</p>
            <p className="t-sm mx-auto mt-1.5 max-w-lg text-[var(--ink-secondary)]">
              适用于跨小时/跨天人工审批、延迟提醒与多步补偿编排；休眠或等待事件期间自动持久化进度。
            </p>
            {canManage && (
              <div className="mt-5 flex flex-wrap items-center justify-center gap-2">
                {WORKFLOW_STARTER_TEMPLATES.map((tpl) => (
                  <button
                    key={tpl.id}
                    type="button"
                    onClick={() => openCreate(tpl.id)}
                    className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                  >
                    <Sparkles className="h-3.5 w-3.5 text-[var(--violet)]" />
                    {tpl.label}
                  </button>
                ))}
              </div>
            )}
          </div>
        ) : (
          <div className="mt-5 space-y-3.5">
            {workflows.map((wf) => {
              const statusMeta =
                WORKFLOW_RUN_STATUS_META[wf.last_status || ''] || WORKFLOW_RUN_STATUS_META[''];
              return (
                <div
                  key={wf.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {wf.name}
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            wf.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {wf.enabled ? '已启用' : '已暂停'}
                        </span>
                        <span className={`t-sm rounded-md px-2 py-0.5 font-medium ${statusMeta.cls}`}>
                          {statusMeta.label}
                        </span>
                      </div>
                      {wf.description && (
                        <p className="t-sm text-[var(--ink-secondary)]">{wf.description}</p>
                      )}
                      <div className="t-sm t-num flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        <span>超时 {wf.timeout_seconds || 30}s</span>
                        <span>内存 {wf.memory_limit_mb || 32} MB</span>
                        {wf.last_run_at && <span>最近触发：{formatWorkflowTime(wf.last_run_at)}</span>}
                      </div>
                      <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                        {wf.allowed_hosts.map((h) => (
                          <span
                            key={h}
                            className="t-sm inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-mono text-[var(--ink-secondary)]"
                          >
                            <Globe className="h-3 w-3 text-[var(--accent)]" />
                            {h}
                          </span>
                        ))}
                        {wf.secrets_preview.map((k) => (
                          <span
                            key={k}
                            className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--amber-soft)] px-2 py-0.5 font-mono text-[var(--warn)]"
                          >
                            <KeyRound className="h-3 w-3" />
                            {k}
                          </span>
                        ))}
                      </div>
                      {wf.last_error && (
                        <p className="t-sm rounded-lg bg-[var(--danger)]/5 px-2.5 py-1.5 text-[var(--danger)] break-all">
                          {wf.last_error}
                        </p>
                      )}
                    </div>

                    <div className="flex max-w-full flex-wrap items-center gap-1.5 sm:shrink-0 sm:justify-end">
                      {canManage && (
                        <button
                          type="button"
                          disabled={!wf.enabled}
                          onClick={() => {
                            setTriggerTarget(wf);
                            setTriggerInputRaw('{\n  "ticket_id": "T-1001"\n}');
                          }}
                          className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-45"
                        >
                          <Play className="h-3.5 w-3.5" />
                          触发运行
                        </button>
                      )}
                      <div className="inline-flex max-w-full flex-wrap items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-0.5">
                        <button
                          type="button"
                          onClick={() => {
                            setHighlightRunId(undefined);
                            setRunsWf(wf);
                          }}
                          className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)]"
                        >
                          <History className="h-3.5 w-3.5" />
                          时间线
                        </button>
                        {canManage && (
                          <>
                            <button
                              type="button"
                              onClick={() => openEdit(wf)}
                              className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)]"
                            >
                              <Edit3 className="h-3.5 w-3.5" />
                              编辑
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleToggle(wf)}
                              disabled={togglingId === wf.id}
                              className="t-sm rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                            >
                              {wf.enabled ? '暂停' : '启用'}
                            </button>
                            <button
                              type="button"
                              onClick={() => setDeleteTarget(wf)}
                              aria-label="删除工作流"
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

      {/* Create / Edit Workflow Modal */}
      <ModalDialog
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        lightDismiss={false}
        preventClose={saving}
        ariaLabelledBy="wf-editor-title"
        className="w-full max-w-3xl"
      >
        <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-hairline)] px-5 py-3.5 sm:px-6">
          <h3 id="wf-editor-title" className="t-heading">
            {editingWf ? `编辑轻工作流：${editingWf.name}` : '新建持久化轻工作流'}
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

        <form
          onSubmit={(e) => void handleSave(e)}
          className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4 sm:px-6"
        >
          <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3">
            <div className="t-sm mb-2 flex items-center gap-1.5 font-medium text-[var(--ink-secondary)]">
              <Sparkles className="h-3.5 w-3.5 text-[var(--violet)]" />
              <span>套用工作流模板：</span>
            </div>
            <div className="flex flex-wrap gap-2">
              {WORKFLOW_STARTER_TEMPLATES.map((tpl) => (
                <button
                  key={tpl.id}
                  type="button"
                  onClick={() => {
                    if (!editingWf) setFormName(tpl.name);
                    setFormScript(tpl.script);
                    notify(`已载入「${tpl.label}」模板`, 'info');
                  }}
                  title={tpl.summary}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1 font-medium text-[var(--ink-primary)] hover:border-[var(--violet)] hover:text-[var(--violet)]"
                >
                  {tpl.label}
                </button>
              ))}
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-primary)]">工作流名称</span>
              <input
                required
                value={formName}
                onChange={(e) => setFormName(e.target.value)}
                placeholder="例如：费用审批流"
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-primary)]">备注说明（可选）</span>
              <input
                value={formDesc}
                onChange={(e) => setFormDesc(e.target.value)}
                placeholder="描述触发方式与审批节点"
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
          </div>

          <div className="inline-flex items-center gap-2.5">
            <button
              type="button"
              role="switch"
              aria-checked={formEnabled}
              aria-label="启用此工作流"
              onClick={() => setFormEnabled((v) => !v)}
              className="tb-switch"
            >
              <span className="tb-switch-thumb" />
            </button>
            <span className="t-sm text-[var(--ink-primary)]">
              启用此工作流（允许手动或接口触发运行）
            </span>
          </div>

          {/* Allowed Hosts */}
          <div className="space-y-1.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
                <Globe className="h-3.5 w-3.5 text-[var(--accent)]" />
                允许访问的外部域名（逗号分隔）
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
              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </div>

          {/* Encrypted Secrets */}
          <div className="space-y-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            <div className="flex items-center justify-between">
              <span className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
                <KeyRound className="h-3.5 w-3.5 text-[var(--warn)]" />
                加密密钥（<code className="t-mono">ctx.secret(&apos;key&apos;)</code>）
              </span>
              <button
                type="button"
                onClick={() =>
                  setFormSecrets((prev) => [...prev, { key: '', value: '', existing: false }])
                }
                className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
              >
                <Plus className="h-3.5 w-3.5" />
                添加密钥
              </button>
            </div>
            {formSecrets.length > 0 && (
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
                      placeholder="密钥名"
                      className="t-sm t-mono min-w-[140px] flex-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[var(--ink-primary)] disabled:opacity-70"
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
                      className="t-sm t-mono min-w-[160px] flex-[1.4] rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[var(--ink-primary)]"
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
              <span className="t-sm font-medium text-[var(--ink-primary)]">JavaScript 工作流脚本</span>
              <button
                type="button"
                onClick={() => setShowApiHelp((v) => !v)}
                className="t-sm text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
              >
                {showApiHelp ? '收起 step API 速查' : '查看 step API 速查'}
              </button>
            </div>
            {showApiHelp && (
              <pre className="t-sm t-mono overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 text-[var(--ink-secondary)]">
{`step.run(key, () => result)                     -> 幂等步骤，结果自动持久化，恢复重放时直接复用
step.sleep(key, durationMs)                     -> 休眠指定毫秒，到期后自动唤醒继续执行
step.waitForEvent(key, eventKey, timeoutMs?)    -> 挂起等待事件信号，超时返回 null
ctx.input                                       -> 触发工作流时传入的 JSON 参数
ctx.kv / ctx.table / ctx.http / ctx.conn / ctx.crypto / ctx.secret / ctx.log`}
              </pre>
            )}
            <div className="overflow-hidden rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] focus-within:border-[var(--accent)]">
              <textarea
                required
                rows={13}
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
                className="t-sm t-mono block w-full resize-y bg-[var(--bg-surface)] p-3.5 leading-relaxed text-[var(--ink-primary)] focus:outline-none"
              />
              <div className="t-sm t-num flex items-center justify-between border-t border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-1.5 text-[var(--ink-muted)]">
                <span>{formScript ? formScript.split('\n').length : 0} 行 · {formScript.length} 字符</span>
                <span>Tab 插入 2 空格缩进</span>
              </div>
            </div>
          </div>

          {/* Advanced Limits */}
          <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="t-sm font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              {showAdvanced ? '▾ 收起高级配额选项' : '▸ 高级配额选项（超时 / 内存 / HTTP）'}
            </button>
            {showAdvanced && (
              <div className="mt-3 grid gap-3 sm:grid-cols-3">
                <label className="block space-y-1">
                  <span className="t-sm text-[var(--ink-secondary)]">
                    单次唤醒超时秒数 (≤ {caps?.max_timeout_seconds ?? 60})
                  </span>
                  <input
                    type="number"
                    min={5}
                    max={caps?.max_timeout_seconds ?? 60}
                    value={formTimeout}
                    onChange={(e) => setFormTimeout(e.target.value)}
                    placeholder="30"
                    className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                  />
                </label>
                <label className="block space-y-1">
                  <span className="t-sm text-[var(--ink-secondary)]">
                    内存 MB (≤ {caps?.max_memory_mb ?? 32})
                  </span>
                  <input
                    type="number"
                    min={16}
                    max={caps?.max_memory_mb ?? 32}
                    value={formMemory}
                    onChange={(e) => setFormMemory(e.target.value)}
                    placeholder={String(caps?.max_memory_mb ?? 32)}
                    className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                  />
                </label>
                <label className="block space-y-1">
                  <span className="t-sm text-[var(--ink-secondary)]">HTTP 请求上限</span>
                  <input
                    type="number"
                    min={1}
                    max={100}
                    value={formMaxHttp}
                    onChange={(e) => setFormMaxHttp(e.target.value)}
                    placeholder="25"
                    className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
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
              {editingWf ? '保存修改' : '创建工作流'}
            </button>
          </div>
        </form>
      </ModalDialog>

      {/* Manual Trigger Modal */}
      <ModalDialog
        open={Boolean(triggerTarget)}
        onClose={() => setTriggerTarget(null)}
        lightDismiss={!triggering}
        preventClose={triggering}
        ariaLabelledBy="wf-trigger-title"
        className="w-full max-w-lg"
      >
        <form onSubmit={(e) => void handleTrigger(e)} className="space-y-4 p-5 sm:p-6">
          <div className="flex items-center justify-between border-b border-[var(--border-hairline)] pb-3">
            <h3 id="wf-trigger-title" className="t-heading truncate">
              触发工作流：{triggerTarget?.name ?? ''}
            </h3>
            <button
              type="button"
              disabled={triggering}
              onClick={() => setTriggerTarget(null)}
              aria-label="关闭"
              className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
          <label className="block space-y-1.5">
            <span className="t-sm font-medium text-[var(--ink-primary)]">
              输入参数（JSON，可选）
            </span>
            <textarea
              rows={6}
              spellCheck={false}
              value={triggerInputRaw}
              onChange={(e) => setTriggerInputRaw(e.target.value)}
              className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </label>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              disabled={triggering}
              onClick={() => setTriggerTarget(null)}
              className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 text-[var(--ink-secondary)]"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={triggering}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-2 font-medium text-white hover:opacity-90 disabled:opacity-50"
            >
              {triggering ? <Loader2 className="h-4 w-4 animate-spin" /> : <Play className="h-4 w-4" />}
              立即触发
            </button>
          </div>
        </form>
      </ModalDialog>

      {/* Global Resume Signal Modal */}
      <ModalDialog
        open={signalModalOpen}
        onClose={() => setSignalModalOpen(false)}
        lightDismiss={!sendingSignal}
        preventClose={sendingSignal}
        ariaLabelledBy="wf-signal-title"
        className="w-full max-w-lg"
      >
        <form onSubmit={(e) => void handleGlobalSignal(e)} className="space-y-4 p-5 sm:p-6">
          <div className="flex items-center justify-between border-b border-[var(--border-hairline)] pb-3">
            <h3 id="wf-signal-title" className="t-heading">
              发送工作流唤醒信号
            </h3>
            <button
              type="button"
              disabled={sendingSignal}
              onClick={() => setSignalModalOpen(false)}
              aria-label="关闭"
              className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
          <label className="block space-y-1">
            <span className="t-sm font-medium text-[var(--ink-primary)]">事件键</span>
            <input
              required
              value={signalEventKey}
              onChange={(e) => setSignalEventKey(e.target.value)}
              placeholder="例如：approve:T-1001"
              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </label>
          <label className="block space-y-1">
            <span className="t-sm font-medium text-[var(--ink-primary)]">
              指定实例 Run ID（可选，留空匹配所有等待该事件的实例）
            </span>
            <input
              value={signalRunId}
              onChange={(e) => setSignalRunId(e.target.value)}
              placeholder="可选：wfr_..."
              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </label>
          <label className="block space-y-1">
            <span className="t-sm font-medium text-[var(--ink-primary)]">事件数据（JSON）</span>
            <textarea
              rows={5}
              spellCheck={false}
              value={signalPayloadRaw}
              onChange={(e) => setSignalPayloadRaw(e.target.value)}
              className="t-sm t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
          </label>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              disabled={sendingSignal}
              onClick={() => setSignalModalOpen(false)}
              className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 text-[var(--ink-secondary)]"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={sendingSignal}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90 disabled:opacity-50"
            >
              {sendingSignal ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Send className="h-4 w-4" />
              )}
              发送唤醒信号
            </button>
          </div>
        </form>
      </ModalDialog>

      <WorkflowRunsModal
        slug={slug}
        workflow={runsWf}
        highlightRunId={highlightRunId}
        canManage={canManage}
        onClose={() => setRunsWf(null)}
        onMutated={() => void loadAll()}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除持久化工作流"
        description={
          deleteTarget
            ? `确定删除工作流「${deleteTarget.name}」及其运行记录吗？此操作不可撤销。`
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
