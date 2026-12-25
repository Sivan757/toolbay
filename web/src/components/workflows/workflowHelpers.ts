import type {
  WorkflowRunStatus,
  WorkflowStepKind,
  WorkflowStepStatus,
} from '../../types';

export const WORKFLOW_RUN_STATUS_META: Record<
  WorkflowRunStatus | '',
  { label: string; cls: string }
> = {
  '': { label: '尚未运行', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]' },
  pending: { label: '排队中', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]' },
  running: { label: '运行中', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  sleeping: { label: '休眠等待中', cls: 'bg-[var(--violet-soft)] text-[var(--violet)]' },
  waiting_event: { label: '等待事件唤醒', cls: 'bg-[var(--amber-soft)] text-[var(--warn)]' },
  succeeded: { label: '已完成', cls: 'bg-[var(--ok)]/10 text-[var(--ok)]' },
  failed: { label: '执行失败', cls: 'bg-[var(--danger)]/10 text-[var(--danger)]' },
  cancelled: { label: '已取消', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]' },
};

export const WORKFLOW_STEP_STATUS_META: Record<
  WorkflowStepStatus,
  { label: string; cls: string; dotCls: string }
> = {
  running: {
    label: '运行中',
    cls: 'bg-[var(--accent-soft)] text-[var(--accent)]',
    dotCls: 'bg-[var(--accent)]',
  },
  sleeping: {
    label: '休眠中 (0 RAM)',
    cls: 'bg-[var(--violet-soft)] text-[var(--violet)]',
    dotCls: 'bg-[var(--violet)]',
  },
  waiting_event: {
    label: '等待事件信号',
    cls: 'bg-[var(--amber-soft)] text-[var(--warn)]',
    dotCls: 'bg-[var(--amber)]',
  },
  succeeded: {
    label: '已完成',
    cls: 'bg-[var(--ok)]/10 text-[var(--ok)]',
    dotCls: 'bg-[var(--ok)]',
  },
  failed: {
    label: '失败',
    cls: 'bg-[var(--danger)]/10 text-[var(--danger)]',
    dotCls: 'bg-[var(--danger)]',
  },
  timed_out: {
    label: '等待超时',
    cls: 'bg-[var(--amber-soft)] text-[var(--warn)]',
    dotCls: 'bg-[var(--warn)]',
  },
};

export const WORKFLOW_STEP_KIND_META: Record<
  WorkflowStepKind,
  { label: string; cls: string }
> = {
  run: { label: 'step.run', cls: 'bg-[var(--bg-subtle)] text-[var(--ink-primary)]' },
  sleep: { label: 'step.sleep', cls: 'bg-[var(--violet-soft)] text-[var(--violet)]' },
  wait_event: { label: 'step.waitForEvent', cls: 'bg-[var(--amber-soft)] text-[var(--warn)]' },
};

export interface WorkflowStarterTemplate {
  id: string;
  label: string;
  summary: string;
  name: string;
  script: string;
}

export const WORKFLOW_STARTER_TEMPLATES: WorkflowStarterTemplate[] = [
  {
    id: 'approval_flow',
    label: '人工审批编排',
    summary: '创建工单 -> 挂起等待审批事件（0 内存休眠）-> 按审批结果落库收尾',
    name: '异步审批工作流',
    script: `// 持久化轻工作流示例：等待人工审批事件（休眠期销毁 Wasm，占 0 内存）
const input = ctx.input || {};
const ticketId = String(input.ticket_id || ctx.crypto.randomUUID().slice(0, 8));

const ticket = step.run('create-ticket', () => {
  return ctx.table('approvals').add({
    ticket_id: ticketId,
    applicant: input.applicant || '匿名',
    summary: input.summary || '审批申请',
    status: 'pending',
    created_at: ctx.time.nowISO(),
  });
});

// 暂停并持久化到 SQLite，等待外部或控制台发送 event_key = "approve:" + ticketId 的唤醒信号（超时 24 小时）
const decision = step.waitForEvent('wait-approval', 'approve:' + ticketId, 24 * 60 * 60 * 1000);

const finalStatus = decision && decision.approved ? 'approved' : decision ? 'rejected' : 'timed_out';

step.run('finalize', () => {
  ctx.table('approvals').update(ticket.id, {
    status: finalStatus,
    reviewer: (decision && decision.reviewer) || 'system',
    comment: (decision && decision.comment) || '',
    finished_at: ctx.time.nowISO(),
  });
  return { ticketId, finalStatus };
});

return { ticketId, status: finalStatus, decision };
`,
  },
  {
    id: 'delayed_followup',
    label: '延时跟进与补偿',
    summary: '执行初始化步骤 -> 休眠等待指定时长 -> 自动触发二次检查与记录',
    name: '延时巡检跟进流',
    script: `// 延时休眠工作流示例：step.sleep 落库 wake_at 后释放 Wasm，到期自动唤醒继续执行
const input = ctx.input || {};
const target = String(input.target || 'daily-check');
const waitMs = Number(input.wait_ms || 60000);

const first = step.run('initial-check', () => {
  const at = ctx.time.nowISO();
  ctx.kv.set('wf:' + target + ':start', { at, status: 'started' });
  return { target, started_at: at };
});

step.sleep('cooldown', waitMs);

const done = step.run('followup', () => {
  const at = ctx.time.nowISO();
  const result = { target, started_at: first.started_at, completed_at: at, status: 'done' };
  ctx.kv.set('wf:' + target + ':done', result);
  return result;
});

return done;
`,
  },
];

export const DEFAULT_WORKFLOW_SCRIPT = WORKFLOW_STARTER_TEMPLATES[0].script;

export function formatWorkflowTime(raw?: string): string {
  if (!raw) return '-';
  const d = new Date(raw.replace(' ', 'T'));
  if (Number.isNaN(d.getTime())) return raw.slice(0, 19);
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

export function isActiveRunStatus(status: WorkflowRunStatus): boolean {
  return (
    status === 'pending' ||
    status === 'running' ||
    status === 'sleeping' ||
    status === 'waiting_event'
  );
}
