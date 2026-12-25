import React, { useCallback, useEffect, useState } from 'react';
import {
  Ban,
  Clock,
  Loader2,
  Radio,
  RefreshCw,
  Send,
  X,
} from 'lucide-react';
import { api } from '../../api';
import type { WorkflowDTO, WorkflowRunDTO, WorkflowStepDTO } from '../../types';
import { ModalDialog } from '../ModalDialog';
import { useToast } from '../Toast';
import {
  WORKFLOW_RUN_STATUS_META,
  WORKFLOW_STEP_KIND_META,
  WORKFLOW_STEP_STATUS_META,
  formatWorkflowTime,
  isActiveRunStatus,
} from './workflowHelpers';

interface WorkflowRunsModalProps {
  slug: string;
  workflow: WorkflowDTO | null;
  highlightRunId?: string;
  canManage: boolean;
  onClose: () => void;
  onMutated?: () => void;
}

export const WorkflowRunsModal: React.FC<WorkflowRunsModalProps> = ({
  slug,
  workflow,
  highlightRunId,
  canManage,
  onClose,
  onMutated,
}) => {
  const { notify } = useToast();
  const [runs, setRuns] = useState<WorkflowRunDTO[]>([]);
  const [runsLoading, setRunsLoading] = useState(false);
  const [selectedRunId, setSelectedRunId] = useState('');
  const [runDetail, setRunDetail] = useState<WorkflowRunDTO | null>(null);
  const [steps, setSteps] = useState<WorkflowStepDTO[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);
  const [cancelling, setCancelling] = useState(false);

  // Resume signal form
  const [signalEventKey, setSignalEventKey] = useState('');
  const [signalPayloadRaw, setSignalPayloadRaw] = useState('{\n  "approved": true,\n  "reviewer": "admin"\n}');
  const [sendingSignal, setSendingSignal] = useState(false);

  const loadRunDetail = useCallback(
    async (wfId: string, runId: string) => {
      setDetailLoading(true);
      try {
        const res = await api.getWorkflowRun(slug, wfId, runId);
        setRunDetail(res.run);
        setSteps(res.steps || []);
        if (res.run.waiting_event_key) {
          setSignalEventKey(res.run.waiting_event_key);
        }
      } catch (err) {
        notify(err instanceof Error ? err.message : '加载执行步骤失败', 'error');
      } finally {
        setDetailLoading(false);
      }
    },
    [slug, notify]
  );

  const loadRuns = useCallback(
    async (preferRunId?: string) => {
      if (!workflow) return;
      setRunsLoading(true);
      try {
        const res = await api.listWorkflowRuns(slug, workflow.id, 30);
        const list = res.items || [];
        setRuns(list);
        const targetId =
          preferRunId ||
          (selectedRunId && list.some((r) => r.id === selectedRunId)
            ? selectedRunId
            : list[0]?.id || '');
        setSelectedRunId(targetId);
        if (targetId) {
          await loadRunDetail(workflow.id, targetId);
        } else {
          setRunDetail(null);
          setSteps([]);
        }
      } catch (err) {
        notify(err instanceof Error ? err.message : '加载工作流运行记录失败', 'error');
      } finally {
        setRunsLoading(false);
      }
    },
    [slug, workflow, selectedRunId, loadRunDetail, notify]
  );

  useEffect(() => {
    if (workflow) {
      void loadRuns(highlightRunId);
    } else {
      setRuns([]);
      setSelectedRunId('');
      setRunDetail(null);
      setSteps([]);
    }
  }, [workflow, highlightRunId]);

  const handleSelectRun = (run: WorkflowRunDTO) => {
    setSelectedRunId(run.id);
    if (workflow) {
      void loadRunDetail(workflow.id, run.id);
    }
  };

  const handleCancel = async () => {
    if (!workflow || !runDetail) return;
    setCancelling(true);
    try {
      const res = await api.cancelWorkflowRun(slug, workflow.id, runDetail.id);
      setRunDetail(res.run);
      notify('已取消该工作流实例', 'success');
      onMutated?.();
      await loadRuns(runDetail.id);
    } catch (err) {
      notify(err instanceof Error ? err.message : '取消工作流失败', 'error');
    } finally {
      setCancelling(false);
    }
  };

  const handleSendSignal = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!runDetail) return;
    const eventKey = signalEventKey.trim();
    if (!eventKey) {
      notify('请填写事件键 (event_key)', 'error');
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
        event_key: eventKey,
        payload,
        run_id: runDetail.id,
      });
      notify(`唤醒信号已送达，恢复 ${res.matched} 个实例`, 'success');
      onMutated?.();
      await loadRuns(runDetail.id);
    } catch (err) {
      notify(err instanceof Error ? err.message : '发送唤醒事件失败', 'error');
    } finally {
      setSendingSignal(false);
    }
  };

  return (
    <ModalDialog
      open={Boolean(workflow)}
      onClose={onClose}
      lightDismiss
      ariaLabelledBy="wf-runs-title"
      className="w-full max-w-5xl"
    >
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--border-hairline)] px-5 py-3.5">
        <div className="min-w-0">
          <h3 id="wf-runs-title" className="t-heading truncate">
            工作流运行时间线：{workflow?.name ?? ''}
          </h3>
          <p className="t-sm text-[var(--ink-muted)]">
            查看每个实例的步骤状态（run / sleep / wait_event），并在挂起时发送事件信号恢复执行
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={runsLoading || detailLoading}
            onClick={() => void loadRuns(selectedRunId)}
            className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] px-2.5 py-1.5 text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw
              className={`h-3.5 w-3.5 ${runsLoading || detailLoading ? 'animate-spin' : ''}`}
            />
            刷新
          </button>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭"
            className="rounded-lg p-1.5 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      <div className="grid min-h-0 flex-1 grid-cols-1 overflow-y-auto md:grid-cols-12 md:overflow-hidden">
        {/* Run List */}
        <div className="max-h-64 space-y-1.5 overflow-y-auto border-b border-[var(--border-hairline)] p-3 md:col-span-4 md:max-h-none md:border-b-0 md:border-r">
          {runsLoading && runs.length === 0 ? (
            <p className="t-sm py-8 text-center text-[var(--ink-muted)]">正在加载运行记录...</p>
          ) : runs.length === 0 ? (
            <p className="t-sm py-8 text-center text-[var(--ink-muted)]">暂无运行实例</p>
          ) : (
            runs.map((r) => {
              const meta = WORKFLOW_RUN_STATUS_META[r.status] || WORKFLOW_RUN_STATUS_META.pending;
              const selected = selectedRunId === r.id;
              return (
                <button
                  key={r.id}
                  type="button"
                  onClick={() => handleSelectRun(r)}
                  className={`w-full rounded-lg border px-3 py-2.5 text-left transition-colors ${
                    selected
                      ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                      : 'border-[var(--border-hairline)] hover:border-[var(--border-strong)]'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className={`t-sm rounded px-1.5 py-0.5 font-medium ${meta.cls}`}>
                      {meta.label}
                    </span>
                    <span className="t-sm t-num text-[var(--ink-muted)]">
                      {r.steps_completed} 步
                    </span>
                  </div>
                  <div className="t-sm t-mono mt-1 truncate text-[var(--ink-primary)]">{r.id}</div>
                  {r.waiting_event_key && (
                    <div className="t-sm t-mono mt-0.5 truncate text-[var(--warn)]">
                      event: {r.waiting_event_key}
                    </div>
                  )}
                  <div className="t-sm t-num mt-1 text-[var(--ink-muted)]">
                    {formatWorkflowTime(r.created)}
                  </div>
                </button>
              );
            })
          )}
        </div>

        {/* Run Detail + Step Timeline */}
        <div className="space-y-4 p-4 md:col-span-8 md:overflow-y-auto sm:p-5">
          {detailLoading && !runDetail ? (
            <p className="t-sm py-10 text-center text-[var(--ink-muted)]">正在加载步骤时间线...</p>
          ) : !runDetail ? (
            <p className="t-sm py-10 text-center text-[var(--ink-muted)]">
              选择左侧一条工作流实例查看详细步骤
            </p>
          ) : (
            <>
              <div className="flex flex-wrap items-start justify-between gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={`t-sm rounded-md px-2 py-0.5 font-semibold ${
                        (WORKFLOW_RUN_STATUS_META[runDetail.status] || WORKFLOW_RUN_STATUS_META.pending)
                          .cls
                      }`}
                    >
                      {(WORKFLOW_RUN_STATUS_META[runDetail.status] || WORKFLOW_RUN_STATUS_META.pending)
                        .label}
                    </span>
                    <span className="t-sm t-mono break-all text-[var(--ink-primary)]">
                      {runDetail.id}
                    </span>
                  </div>
                  <div className="t-sm t-num flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-secondary)]">
                    <span>已完成步骤：{runDetail.steps_completed}</span>
                    {runDetail.triggered_by && <span>触发者：{runDetail.triggered_by}</span>}
                    {runDetail.wake_at && (
                      <span className="inline-flex items-center gap-1 text-[var(--violet)]">
                        <Clock className="h-3.5 w-3.5" />
                        计划唤醒：{formatWorkflowTime(runDetail.wake_at)}
                      </span>
                    )}
                    {runDetail.event_timeout_at && (
                      <span className="text-[var(--warn)]">
                        事件超时：{formatWorkflowTime(runDetail.event_timeout_at)}
                      </span>
                    )}
                  </div>
                </div>
                {canManage && isActiveRunStatus(runDetail.status) && (
                  <button
                    type="button"
                    disabled={cancelling}
                    onClick={() => void handleCancel()}
                    className="t-sm inline-flex shrink-0 items-center gap-1 rounded-lg border border-[var(--danger)]/35 bg-[var(--danger)]/5 px-3 py-1.5 font-medium text-[var(--danger)] hover:bg-[var(--danger)]/10 disabled:opacity-50"
                  >
                    {cancelling ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <Ban className="h-3.5 w-3.5" />
                    )}
                    取消运行
                  </button>
                )}
              </div>

              {runDetail.error && (
                <div className="t-sm rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/5 p-3 text-[var(--danger)] whitespace-pre-wrap break-all">
                  {runDetail.error}
                </div>
              )}

              {/* Resume Signal Card when waiting_event */}
              {canManage && runDetail.status === 'waiting_event' && (
                <form
                  onSubmit={(e) => void handleSendSignal(e)}
                  className="space-y-3 rounded-xl border border-[var(--amber)]/35 bg-[var(--amber-soft)] p-4"
                >
                  <div className="t-sm flex items-center gap-1.5 font-semibold text-[var(--warn)]">
                    <Radio className="h-4 w-4" />
                    <span>实例正在等待事件信号 — 发送 Resume Signal 立即唤醒</span>
                  </div>
                  <div className="grid gap-3 sm:grid-cols-2">
                    <label className="block space-y-1">
                      <span className="t-sm font-medium text-[var(--ink-primary)]">
                        事件键 (event_key)
                      </span>
                      <input
                        required
                        value={signalEventKey}
                        onChange={(e) => setSignalEventKey(e.target.value)}
                        placeholder={runDetail.waiting_event_key || 'approve:123'}
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                    </label>
                    <label className="block space-y-1">
                      <span className="t-sm font-medium text-[var(--ink-primary)]">
                        事件载荷 Payload (JSON)
                      </span>
                      <textarea
                        rows={3}
                        spellCheck={false}
                        value={signalPayloadRaw}
                        onChange={(e) => setSignalPayloadRaw(e.target.value)}
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                    </label>
                  </div>
                  <div className="flex justify-end">
                    <button
                      type="submit"
                      disabled={sendingSignal}
                      className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white hover:opacity-90 disabled:opacity-50"
                    >
                      {sendingSignal ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                      ) : (
                        <Send className="h-3.5 w-3.5" />
                      )}
                      {sendingSignal ? '发送中...' : '发送事件信号并恢复'}
                    </button>
                  </div>
                </form>
              )}

              {/* Step Timeline */}
              <div className="space-y-2">
                <h4 className="t-sm font-semibold text-[var(--ink-primary)]">
                  步骤执行时间线 ({steps.length})
                </h4>
                {steps.length === 0 ? (
                  <p className="t-sm rounded-xl border border-dashed border-[var(--border-strong)] py-6 text-center text-[var(--ink-muted)]">
                    暂无持久化步骤日志
                  </p>
                ) : (
                  <div className="space-y-2.5">
                    {steps.map((st, idx) => {
                      const stMeta =
                        WORKFLOW_STEP_STATUS_META[st.status] || WORKFLOW_STEP_STATUS_META.running;
                      const kindMeta =
                        WORKFLOW_STEP_KIND_META[st.kind] || WORKFLOW_STEP_KIND_META.run;
                      return (
                        <div
                          key={st.id}
                          className="relative flex gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3.5"
                        >
                          <div className="flex flex-col items-center pt-1">
                            <span className={`h-2.5 w-2.5 shrink-0 rounded-full ${stMeta.dotCls}`} />
                            {idx < steps.length - 1 && (
                              <span className="mt-1 w-px flex-1 bg-[var(--border-hairline)]" />
                            )}
                          </div>
                          <div className="min-w-0 flex-1 space-y-1.5">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="flex flex-wrap items-center gap-1.5">
                                <span className="t-sm t-mono font-semibold text-[var(--ink-primary)]">
                                  {st.step_key}
                                </span>
                                <span
                                  className={`t-sm t-mono rounded px-1.5 py-0.5 font-medium ${kindMeta.cls}`}
                                >
                                  {kindMeta.label}
                                </span>
                                <span
                                  className={`t-sm rounded px-1.5 py-0.5 font-medium ${stMeta.cls}`}
                                >
                                  {stMeta.label}
                                </span>
                              </div>
                              <div className="t-sm t-num flex items-center gap-3 text-[var(--ink-muted)]">
                                {st.attempts > 1 && <span>重试 {st.attempts} 次</span>}
                                <span>{st.duration_ms}ms</span>
                              </div>
                            </div>

                            {st.event_key && (
                              <div className="t-sm t-mono text-[var(--warn)]">
                                event_key: {st.event_key}
                              </div>
                            )}
                            {st.wake_at && (
                              <div className="t-sm t-num text-[var(--violet)]">
                                wake_at: {formatWorkflowTime(st.wake_at)}
                              </div>
                            )}
                            {st.error && (
                              <div className="t-sm rounded-lg bg-[var(--danger)]/5 px-2.5 py-1.5 text-[var(--danger)] break-all">
                                {st.error}
                              </div>
                            )}
                            {st.output_json !== undefined && st.output_json !== null && (
                              <pre className="t-sm t-mono max-h-36 overflow-auto rounded-lg bg-[var(--bg-canvas)] p-2.5 text-[var(--ink-primary)]">
                                {JSON.stringify(st.output_json, null, 2)}
                              </pre>
                            )}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              {/* Input & Output JSON */}
              {(runDetail.input_json !== undefined && runDetail.input_json !== null) ||
              (runDetail.output_json !== undefined && runDetail.output_json !== null) ? (
                <div className="grid gap-3 sm:grid-cols-2">
                  {runDetail.input_json !== undefined && runDetail.input_json !== null && (
                    <div className="space-y-1">
                      <div className="t-sm font-medium text-[var(--ink-secondary)]">触发输入 (input)</div>
                      <pre className="t-sm t-mono max-h-40 overflow-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-2.5 text-[var(--ink-primary)]">
                        {JSON.stringify(runDetail.input_json, null, 2)}
                      </pre>
                    </div>
                  )}
                  {runDetail.output_json !== undefined && runDetail.output_json !== null && (
                    <div className="space-y-1">
                      <div className="t-sm font-medium text-[var(--ink-secondary)]">最终输出 (output)</div>
                      <pre className="t-sm t-mono max-h-40 overflow-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-2.5 text-[var(--ink-primary)]">
                        {JSON.stringify(runDetail.output_json, null, 2)}
                      </pre>
                    </div>
                  )}
                </div>
              ) : null}
            </>
          )}
        </div>
      </div>
    </ModalDialog>
  );
};
