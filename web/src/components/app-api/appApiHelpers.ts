import type { AppActionSpec, AppAPISpec } from '../../types';

export interface AppAPIPanelProps {
  slug: string;
  toolName?: string;
  onSpecUpdated?: (spec: AppAPISpec | null) => void;
  onOpenNotifications?: () => void;
}

export const WEBHOOK_EVENT_OPTIONS = [
  { value: 'row.created', label: 'row.created' },
  { value: 'row.updated', label: 'row.updated' },
  { value: 'row.deleted', label: 'row.deleted' },
  { value: 'kv.updated', label: 'kv.updated' },
  { value: 'action.executed', label: 'action.executed' },
  { value: 'feedback.created', label: 'feedback.created' },
  { value: 'job.succeeded', label: 'job.succeeded' },
  { value: 'job.failed', label: 'job.failed' },
  { value: '*', label: '*（全部事件）' },
] as const;

export const TASK_BOARD_TEMPLATE: AppAPISpec = {
  version: '1',
  title: '任务看板 API',
  description: '面向 AI Agent 与自动化流程的轻量级任务看板接口契约',
  actions: [
    {
      name: 'list_open_issues',
      title: '列出待处理任务',
      description: '查询当前处于 open 状态的任务列表',
      kind: 'list_rows',
      table: 'issues',
      fixed: { status: 'open' },
      params: [
        {
          name: 'priority',
          type: 'string',
          description: '按优先级筛选（可选）',
          enum: ['low', 'medium', 'high'],
        },
        {
          name: 'limit',
          type: 'integer',
          description: '最多返回条数',
          default: 20,
        },
      ],
    },
    {
      name: 'create_issue',
      title: '创建新任务',
      description: '向 issues 表新建一条待处理任务',
      kind: 'create_row',
      table: 'issues',
      defaults: { priority: 'medium' },
      fixed: { status: 'open' },
      params: [
        {
          name: 'title',
          type: 'string',
          description: '任务标题',
          required: true,
        },
        {
          name: 'description',
          type: 'string',
          description: '任务详情描述',
        },
        {
          name: 'priority',
          type: 'string',
          description: '优先级',
          enum: ['low', 'medium', 'high'],
          default: 'medium',
        },
      ],
    },
    {
      name: 'claim_issue',
      title: '认领任务',
      description: '仅当任务状态为 open 时认领并推进为 in_progress（并发冲突将返回 409）',
      kind: 'update_row',
      table: 'issues',
      id_param: 'id',
      expect: { status: 'open' },
      fixed: { status: 'in_progress' },
      params: [
        {
          name: 'id',
          type: 'string',
          description: '任务记录 ID',
          required: true,
        },
        {
          name: 'assignee',
          type: 'string',
          description: '认领人名称或标识',
          required: true,
        },
      ],
    },
    {
      name: 'resolve_issue',
      title: '完成任务',
      description: '将进行中的任务标记为已完成 (done)',
      kind: 'update_row',
      table: 'issues',
      id_param: 'id',
      expect: { status: 'in_progress' },
      fixed: { status: 'done' },
      params: [
        {
          name: 'id',
          type: 'string',
          description: '任务记录 ID',
          required: true,
        },
        {
          name: 'resolution',
          type: 'string',
          description: '完成说明或产出链接',
        },
      ],
    },
  ],
};

export function formatTemplateJSON(spec: AppAPISpec): string {
  return JSON.stringify(spec, null, 2);
}

export function parseAPISpecDraft(raw: string): { spec: AppAPISpec | null; error: string } {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { spec: null, error: '' };
  }
  try {
    const parsed = JSON.parse(trimmed) as Record<string, unknown>;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { spec: null, error: '接口契约根节点必须为 JSON 对象' };
    }
    if (!Array.isArray(parsed.actions)) {
      return { spec: null, error: '接口契约必须包含 actions 数组字段' };
    }
    const actions = parsed.actions.filter(
      (item): item is AppActionSpec =>
        Boolean(item && typeof item === 'object' && typeof (item as AppActionSpec).name === 'string')
    );
    return {
      spec: {
        version: typeof parsed.version === 'string' ? parsed.version : undefined,
        title: typeof parsed.title === 'string' ? parsed.title : undefined,
        description: typeof parsed.description === 'string' ? parsed.description : undefined,
        actions,
      },
      error: '',
    };
  } catch (err) {
    return {
      spec: null,
      error: err instanceof Error ? `JSON 语法错误：${err.message}` : 'JSON 解析失败',
    };
  }
}

export function buildActionDefaultParams(action: AppActionSpec): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  if (action.id_param) {
    out[action.id_param] = '';
  }
  for (const p of action.params || []) {
    if (!p?.name) continue;
    if (p.default !== undefined) {
      out[p.name] = p.default;
      continue;
    }
    if (Array.isArray(p.enum) && p.enum.length > 0) {
      out[p.name] = p.enum[0];
      continue;
    }
    switch (p.type) {
      case 'number':
      case 'integer':
        out[p.name] = 0;
        break;
      case 'boolean':
        out[p.name] = false;
        break;
      case 'object':
        out[p.name] = {};
        break;
      case 'array':
        out[p.name] = [];
        break;
      default:
        out[p.name] = '';
        break;
    }
  }
  return out;
}

export function formatTime(raw?: string): string {
  if (!raw) return '—';
  const normalized = raw.includes('T') ? raw : raw.replace(' ', 'T');
  const d = new Date(normalized);
  if (Number.isNaN(d.getTime())) return raw.slice(0, 19);
  const yyyy = d.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mi = String(d.getMinutes()).padStart(2, '0');
  const ss = String(d.getSeconds()).padStart(2, '0');
  return `${yyyy}-${mm}-${dd} ${hh}:${mi}:${ss}`;
}
