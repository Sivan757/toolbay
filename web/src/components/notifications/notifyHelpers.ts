import type { NotifyConditionKind, NotifyDeliveryDTO, NotifyRuleDTO, NotifyTemplateFormat, NotifyTriggerType, PublicConfig, ToolItem } from '../../types';

export interface ToolNotificationsPanelProps {
  slug: string;
  tool: ToolItem;
  config: PublicConfig | null;
  onOpenConnections?: () => void;
}

export const CRON_PRESETS = [
  { label: '每天 17:00', expr: '0 17 * * *' },
  { label: '周一/二/四 10:30', expr: '30 10 * * 1,2,4' },
  { label: '工作日 10:30', expr: '30 10 * * 1-5' },
  { label: '每天 09:00', expr: '0 9 * * *' },
  { label: '每周一 09:30', expr: '30 9 * * 1' },
] as const;

export const COMMON_TIMEZONES = [
  'Asia/Shanghai',
  'Asia/Hong_Kong',
  'Asia/Singapore',
  'Asia/Tokyo',
  'UTC',
  'America/Los_Angeles',
  'America/New_York',
  'Europe/London',
] as const;

export const EVENT_OPTIONS = [
  { value: 'row.created', label: '新增数据行 (row.created)' },
  { value: 'row.updated', label: '更新数据行 (row.updated)' },
  { value: 'row.deleted', label: '删除数据行 (row.deleted)' },
  { value: 'kv.updated', label: '更新 KV 配置 (kv.updated)' },
  { value: 'action.executed', label: '执行应用动作 (action.executed)' },
  { value: 'feedback.created', label: '收到新反馈 (feedback.created)' },
  { value: 'tool.published', label: '发布新版本 (tool.published)' },
  { value: 'job.succeeded', label: '定时脚本成功 (job.succeeded)' },
  { value: 'job.failed', label: '定时脚本失败 (job.failed)' },
  { value: '*', label: '全部事件 (*)' },
] as const;

export const TEMPLATE_VARS = [
  '{{app.name}}',
  '{{app.url}}',
  '{{now.date}}',
  '{{now.time}}',
  '{{now.weekday}}',
  '{{tomorrow.date}}',
  '{{tomorrow.weekday}}',
  '{{table.count}}',
  '{{table.summary}}',
  '{{kv.config}}',
] as const;

export const SCOPE_SHORT: Record<string, string> = {
  user: '个人',
  workspace: '空间',
  platform: '平台',
};

export const FORMAT_LABELS: Record<NotifyTemplateFormat, string> = {
  card: '交互卡片',
  markdown: 'Markdown 富文本',
  text: '纯文本',
};

export const TRIGGER_SOURCE_LABELS: Record<NotifyDeliveryDTO['trigger_source'], string> = {
  cron: '定时触发',
  event: '事件触发',
  manual_test: '规则测试',
  connection_test: '通道测试',
};

export interface RuleFormState {
  name: string;
  description: string;
  connection_id: string;
  enabled: boolean;
  trigger_type: NotifyTriggerType;
  cron_expr: string;
  timezone: string;
  events: string[];
  filter_table_name: string;
  filter_key: string;
  format: NotifyTemplateFormat;
  title: string;
  body: string;
  link_url: string;
  link_text: string;
  mention_all: boolean;
  kv_keys: string;
  summary_table: string;
  summary_where: string;
  summary_limit: string;
  condition_kind: NotifyConditionKind;
  condition_key: string;
  condition_path: string;
  condition_expected: string;
  condition_threshold: string;
}

export function formatDateTime(raw?: string): string {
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

export function formatWhereInput(where?: Record<string, string>): string {
  if (!where) return '';
  return Object.entries(where)
    .map(([k, v]) => `${k}=${v}`)
    .join(', ');
}

export function createInitialForm(
  tool: ToolItem,
  liveUrl: string,
  defaultConnectionId: string
): RuleFormState {
  return {
    name: `${tool.name} 定时提醒`,
    description: '',
    connection_id: defaultConnectionId,
    enabled: true,
    trigger_type: 'cron',
    cron_expr: '30 10 * * 1,2,4',
    timezone: 'Asia/Shanghai',
    events: ['row.created'],
    filter_table_name: '',
    filter_key: '',
    format: 'card',
    title: `${tool.name} 提醒 · {{now.weekday}}`,
    body: '今天（{{now.date}}）请及时查看并处理最新内容。',
    link_url: liveUrl,
    link_text: `立即打开 ${tool.name}`,
    mention_all: false,
    kv_keys: '',
    summary_table: '',
    summary_where: '',
    summary_limit: '5',
    condition_kind: 'always',
    condition_key: '',
    condition_path: '',
    condition_expected: '',
    condition_threshold: '0',
  };
}

export function ruleToForm(rule: NotifyRuleDTO, liveUrl: string): RuleFormState {
  return {
    name: rule.name,
    description: rule.description || '',
    connection_id: rule.connection_id,
    enabled: rule.enabled,
    trigger_type: rule.trigger_type,
    cron_expr: rule.cron_expr || '30 10 * * 1-5',
    timezone: rule.timezone || 'Asia/Shanghai',
    events: rule.events && rule.events.length > 0 ? rule.events : ['row.created'],
    filter_table_name: rule.event_filter?.table_name || '',
    filter_key: rule.event_filter?.key || '',
    format: rule.template?.format || 'card',
    title: rule.template?.title || '',
    body: rule.template?.body || '',
    link_url: rule.template?.link_url ?? liveUrl,
    link_text: rule.template?.link_text || '立即打开',
    mention_all: Boolean(rule.template?.mention_all),
    kv_keys: (rule.data_context?.kv_keys || []).join(', '),
    summary_table: rule.data_context?.table_summary?.table || '',
    summary_where: formatWhereInput(rule.data_context?.table_summary?.where),
    summary_limit: String(rule.data_context?.table_summary?.limit || 5),
    condition_kind: rule.condition?.kind || 'always',
    condition_key: rule.condition?.key || '',
    condition_path: rule.condition?.path || '',
    condition_expected:
      rule.condition?.expected !== undefined && rule.condition?.expected !== null
        ? String(rule.condition.expected)
        : '',
    condition_threshold: String(rule.condition?.threshold ?? 0),
  };
}
