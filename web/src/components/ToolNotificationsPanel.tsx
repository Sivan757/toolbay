import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertCircle,
  Bell,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  Edit3,
  ExternalLink,
  History,
  Loader2,
  MessageSquare,
  Plus,
  RefreshCw,
  Send,
  SkipForward,
  Trash2,
  Webhook,
  X,
  XCircle,
  Zap,
} from 'lucide-react';
import { api, buildToolURL } from '../api';
import type {
  ConnectionDTO,
  DataSummary,
  NotifyCondition,
  NotifyConditionKind,
  NotifyDataContext,
  NotifyDeliveryDTO,
  NotifyRuleDTO,
  NotifyRuleInput,
  NotifyTemplateFormat,
  NotifyTriggerType,
  PublicConfig,
  ToolItem,
} from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { SpringTabs } from './motion';
import { useToast } from './Toast';

interface ToolNotificationsPanelProps {
  slug: string;
  tool: ToolItem;
  config: PublicConfig | null;
  onOpenConnections?: () => void;
}

const CRON_PRESETS = [
  { label: '每天 17:00', expr: '0 17 * * *' },
  { label: '周一/二/四 10:30', expr: '30 10 * * 1,2,4' },
  { label: '工作日 10:30', expr: '30 10 * * 1-5' },
  { label: '每天 09:00', expr: '0 9 * * *' },
  { label: '每周一 09:30', expr: '30 9 * * 1' },
] as const;

const COMMON_TIMEZONES = [
  'Asia/Shanghai',
  'Asia/Hong_Kong',
  'Asia/Singapore',
  'Asia/Tokyo',
  'UTC',
  'America/Los_Angeles',
  'America/New_York',
  'Europe/London',
] as const;

const EVENT_OPTIONS = [
  { value: 'row.created', label: '新增数据行 (row.created)' },
  { value: 'row.updated', label: '更新数据行 (row.updated)' },
  { value: 'row.deleted', label: '删除数据行 (row.deleted)' },
  { value: 'kv.updated', label: '更新 KV 配置 (kv.updated)' },
  { value: 'action.executed', label: '执行应用动作 (action.executed)' },
  { value: 'feedback.created', label: '收到新反馈 (feedback.created)' },
  { value: 'tool.published', label: '发布新版本 (tool.published)' },
  { value: '*', label: '全部事件 (*)' },
] as const;

const TEMPLATE_VARS = [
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

const SCOPE_SHORT: Record<string, string> = {
  user: '个人',
  workspace: '空间',
  platform: '平台',
};

const FORMAT_LABELS: Record<NotifyTemplateFormat, string> = {
  card: '交互卡片',
  markdown: 'Markdown 富文本',
  text: '纯文本',
};

const TRIGGER_SOURCE_LABELS: Record<NotifyDeliveryDTO['trigger_source'], string> = {
  cron: '定时触发',
  event: '事件触发',
  manual_test: '规则测试',
  connection_test: '通道测试',
};

interface RuleFormState {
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

function formatDateTime(raw?: string): string {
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

function formatWhereInput(where?: Record<string, string>): string {
  if (!where) return '';
  return Object.entries(where)
    .map(([k, v]) => `${k}=${v}`)
    .join(', ');
}

function createInitialForm(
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

function ruleToForm(rule: NotifyRuleDTO, liveUrl: string): RuleFormState {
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

export const ToolNotificationsPanel: React.FC<ToolNotificationsPanelProps> = ({
  slug,
  tool,
  config,
  onOpenConnections,
}) => {
  const { notify } = useToast();
  const liveUrl = useMemo(() => buildToolURL(config, slug), [config, slug]);

  const [rules, setRules] = useState<NotifyRuleDTO[]>([]);
  const [deliveries, setDeliveries] = useState<NotifyDeliveryDTO[]>([]);
  const [connections, setConnections] = useState<ConnectionDTO[]>([]);
  const [dataSummary, setDataSummary] = useState<DataSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [deliveryRuleFilter, setDeliveryRuleFilter] = useState('');
  const [loadingDeliveries, setLoadingDeliveries] = useState(false);
  const [expandedDeliveryIds, setExpandedDeliveryIds] = useState<Record<string, boolean>>({});

  const [modalOpen, setModalOpen] = useState(false);
  const [editingRule, setEditingRule] = useState<NotifyRuleDTO | null>(null);
  const [form, setForm] = useState<RuleFormState>(() =>
    createInitialForm(tool, liveUrl, '')
  );
  const [showAdvancedContext, setShowAdvancedContext] = useState(false);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const [testingRuleId, setTestingRuleId] = useState('');
  const [togglingRuleId, setTogglingRuleId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<NotifyRuleDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [rulesRes, connRes, dataRes] = await Promise.all([
        api.listToolNotificationRules(slug),
        api
          .listConnections(
            tool.workspace_id ? { workspace_id: tool.workspace_id } : undefined
          )
          .catch(() => ({ items: [] as ConnectionDTO[] })),
        api.getDataSummary(slug).catch(() => null),
      ]);
      setRules(rulesRes.rules || []);
      setDeliveries(rulesRes.deliveries || []);
      setConnections(connRes.items || []);
      setDataSummary(dataRes);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通知规则失败');
    } finally {
      setLoading(false);
    }
  }, [slug, tool.workspace_id]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const refreshDeliveries = useCallback(
    async (ruleId = deliveryRuleFilter) => {
      setLoadingDeliveries(true);
      try {
        const res = await api.listToolNotificationDeliveries(slug, {
          ...(ruleId ? { rule_id: ruleId } : {}),
          limit: 50,
        });
        setDeliveries(res.items || []);
      } catch (err) {
        notify(err instanceof Error ? err.message : '刷新投递日志失败', 'error');
      } finally {
        setLoadingDeliveries(false);
      }
    },
    [slug, deliveryRuleFilter, notify]
  );

  const usableConnections = useMemo(
    () => connections.filter((c) => c.provider_type !== 'feishu_app_bot'),
    [connections]
  );

  const ruleNameMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const r of rules) map.set(r.id, r.name);
    return map;
  }, [rules]);

  const openCreateModal = () => {
    const defaultConn =
      usableConnections.find((c) => c.enabled)?.id || usableConnections[0]?.id || '';
    setEditingRule(null);
    setForm(createInitialForm(tool, liveUrl, defaultConn));
    setFormError('');
    setShowAdvancedContext(false);
    setModalOpen(true);
  };

  const openEditModal = (rule: NotifyRuleDTO) => {
    setEditingRule(rule);
    setForm(ruleToForm(rule, liveUrl));
    setFormError('');
    setShowAdvancedContext(
      Boolean(
        (rule.data_context?.kv_keys && rule.data_context.kv_keys.length > 0) ||
          rule.data_context?.table_summary?.table ||
          (rule.condition && rule.condition.kind !== 'always')
      )
    );
    setModalOpen(true);
  };

  const toggleEventSelection = (ev: string) => {
    setForm((prev) => {
      if (ev === '*') {
        return { ...prev, events: prev.events.includes('*') ? [] : ['*'] };
      }
      const withoutWildcard = prev.events.filter((x) => x !== '*');
      const exists = withoutWildcard.includes(ev);
      return {
        ...prev,
        events: exists
          ? withoutWildcard.filter((x) => x !== ev)
          : [...withoutWildcard, ev],
      };
    });
  };

  const handleSaveRule = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');

    const name = form.name.trim();
    if (!name) {
      setFormError('请填写规则名称');
      return;
    }
    if (!form.connection_id) {
      setFormError('请选择一个已配置的通知通道');
      return;
    }
    if (form.trigger_type === 'cron') {
      const fields = form.cron_expr.trim().split(/\s+/).filter(Boolean);
      if (fields.length !== 5) {
        setFormError('Cron 表达式需为标准 5 段格式（分 时 日 月 周），例如：30 10 * * 1,2,4');
        return;
      }
      if (!form.timezone.trim()) {
        setFormError('请填写有效 IANA 时区，例如 Asia/Shanghai');
        return;
      }
    } else if (form.events.length === 0) {
      setFormError('请至少选择一个订阅事件');
      return;
    }

    if (!form.title.trim() && !form.body.trim()) {
      setFormError('消息标题与正文不能同时为空');
      return;
    }

    const kvKeys = form.kv_keys
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean)
      .slice(0, 5);
    const summaryTable = form.summary_table.trim();
    const summaryLimit = Math.min(20, Math.max(1, Math.trunc(Number(form.summary_limit) || 5)));
    const summaryWhere: Record<string, string> = {};
    const rawWhereEntries = form.summary_where
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (rawWhereEntries.length > 0 && !summaryTable) {
      setFormError('填写表格筛选条件时必须先指定数据表名');
      return;
    }
    for (const entry of rawWhereEntries) {
      const eqIdx = entry.indexOf('=');
      const sepIdx = eqIdx > 0 ? eqIdx : entry.indexOf(':');
      if (sepIdx <= 0 || sepIdx === entry.length - 1) {
        setFormError(`表格筛选条件格式错误：「${entry}」，请使用 字段=值，例如 day={{tomorrow.date}}`);
        return;
      }
      const k = entry.slice(0, sepIdx).trim();
      const v = entry.slice(sepIdx + 1).trim();
      if (!k || !v) {
        setFormError(`表格筛选条件格式错误：「${entry}」，请使用 字段=值，例如 day={{tomorrow.date}}`);
        return;
      }
      summaryWhere[k] = v;
    }

    let dataContext: NotifyDataContext | undefined;
    if (kvKeys.length > 0 || summaryTable) {
      dataContext = {
        ...(kvKeys.length > 0 ? { kv_keys: kvKeys } : {}),
        ...(summaryTable
          ? {
              table_summary: {
                table: summaryTable,
                ...(Object.keys(summaryWhere).length > 0 ? { where: summaryWhere } : {}),
                limit: summaryLimit,
              },
            }
          : {}),
      };
    }

    let condition: NotifyCondition | undefined;
    if (form.condition_kind !== 'always') {
      condition = { kind: form.condition_kind };
      if (
        form.condition_kind === 'kv_equals' ||
        form.condition_kind === 'kv_contains_today_weekday' ||
        form.condition_kind === 'kv_contains_tomorrow_weekday'
      ) {
        if (!form.condition_key.trim()) {
          setFormError('所选跳过条件需要填写 KV Key（例如 config）');
          return;
        }
        condition.key = form.condition_key.trim();
        if (form.condition_path.trim()) {
          condition.path = form.condition_path.trim();
        }
        if (form.condition_kind === 'kv_equals') {
          const rawExpected = form.condition_expected.trim();
          if (rawExpected === 'true') condition.expected = true;
          else if (rawExpected === 'false') condition.expected = false;
          else if (rawExpected !== '' && !Number.isNaN(Number(rawExpected))) {
            condition.expected = Number(rawExpected);
          } else {
            condition.expected = rawExpected;
          }
        }
      } else if (form.condition_kind === 'row_count_gt') {
        condition.threshold = Math.max(0, Math.trunc(Number(form.condition_threshold) || 0));
      }
    } else {
      condition = { kind: 'always' };
    }

    const eventFilter: Record<string, string> = {};
    if (form.filter_table_name.trim()) eventFilter.table_name = form.filter_table_name.trim();
    if (form.filter_key.trim()) eventFilter.key = form.filter_key.trim();

    const payload: NotifyRuleInput = {
      name,
      description: form.description.trim(),
      connection_id: form.connection_id,
      enabled: form.enabled,
      trigger_type: form.trigger_type,
      ...(form.trigger_type === 'cron'
        ? {
            cron_expr: form.cron_expr.trim(),
            timezone: form.timezone.trim(),
          }
        : {
            events: form.events,
            ...(Object.keys(eventFilter).length > 0 ? { event_filter: eventFilter } : {}),
          }),
      ...(dataContext ? { data_context: dataContext } : { data_context: null }),
      condition,
      template: {
        format: form.format,
        title: form.title.trim(),
        body: form.body,
        ...(form.link_url.trim() ? { link_url: form.link_url.trim() } : {}),
        ...(form.link_text.trim() ? { link_text: form.link_text.trim() } : {}),
        mention_all: form.mention_all,
      },
    };

    setSaving(true);
    try {
      if (editingRule) {
        const res = await api.updateToolNotificationRule(slug, editingRule.id, payload);
        setRules((prev) => prev.map((r) => (r.id === editingRule.id ? res.rule : r)));
        notify(`已更新通知规则「${res.rule.name}」`, 'success');
      } else {
        const res = await api.createToolNotificationRule(slug, payload);
        setRules((prev) => [res.rule, ...prev]);
        notify(`已创建通知规则「${res.rule.name}」`, 'success');
      }
      setModalOpen(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存通知规则失败');
    } finally {
      setSaving(false);
    }
  };

  const handleToggleRule = async (rule: NotifyRuleDTO) => {
    setTogglingRuleId(rule.id);
    try {
      const res = await api.updateToolNotificationRule(slug, rule.id, {
        enabled: !rule.enabled,
      });
      setRules((prev) => prev.map((r) => (r.id === rule.id ? res.rule : r)));
      notify(
        res.rule.enabled ? `已启用规则「${rule.name}」` : `已暂停规则「${rule.name}」`,
        'success'
      );
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新状态失败', 'error');
    } finally {
      setTogglingRuleId('');
    }
  };

  const handleTestRule = async (rule: NotifyRuleDTO) => {
    setTestingRuleId(rule.id);
    try {
      const res = await api.testToolNotificationRule(slug, rule.id);
      const delivery = res.delivery;
      setDeliveries((prev) => [delivery, ...prev]);
      setRules((prev) =>
        prev.map((r) =>
          r.id === rule.id
            ? {
                ...r,
                last_run_at: delivery.created || new Date().toISOString(),
                last_status:
                  delivery.status === 'success'
                    ? 'ok'
                    : delivery.status === 'skipped'
                      ? 'skipped'
                      : 'error',
                last_error: delivery.error || '',
              }
            : r
        )
      );
      if (delivery.status === 'success') {
        notify(`测试通知已发出（HTTP ${delivery.status_code || 200} · ${delivery.duration_ms}ms）`, 'success');
      } else if (delivery.status === 'skipped') {
        notify(`规则条件未满足，本次已跳过：${delivery.error || '条件未命中'}`, 'info');
      } else {
        notify(delivery.error || `测试投递失败（HTTP ${delivery.status_code}）`, 'error');
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '测试发送失败', 'error');
    } finally {
      setTestingRuleId('');
    }
  };

  const handleDeleteRule = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteToolNotificationRule(slug, deleteTarget.id);
      setRules((prev) => prev.filter((r) => r.id !== deleteTarget.id));
      notify(`已删除通知规则「${deleteTarget.name}」`, 'success');
      setDeleteTarget(null);
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除通知规则失败', 'error');
    } finally {
      setDeleting(false);
    }
  };

  const appendTemplateVar = (token: string) => {
    setForm((prev) => ({
      ...prev,
      body: prev.body ? `${prev.body}${prev.body.endsWith(' ') || prev.body.endsWith('\n') ? '' : ' '}${token}` : token,
    }));
  };

  const toggleKVKeyChip = (key: string) => {
    const current = form.kv_keys
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const exists = current.includes(key);
    const next = exists ? current.filter((k) => k !== key) : [...current, key].slice(0, 5);
    setForm((prev) => ({ ...prev, kv_keys: next.join(', ') }));
  };

  const visibleDeliveries = useMemo(() => {
    if (!deliveryRuleFilter) return deliveries;
    return deliveries.filter((d) => d.rule_id === deliveryRuleFilter);
  }, [deliveries, deliveryRuleFilter]);

  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      {/* Header & Actions */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Bell className="h-4 w-4 text-[var(--coral)]" />
              <span>定时提醒与事件通知 ({rules.length} / 10)</span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              绑定个人、工作空间或平台共享通知通道（如飞书群机器人），按 Cron 时区计划或数据事件自动推送卡片与链接。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void loadAll()}
              disabled={loading}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
            <button
              type="button"
              onClick={openCreateModal}
              disabled={rules.length >= 10}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
            >
              <Plus className="h-4 w-4" />
              新建通知规则
            </button>
          </div>
        </div>

        {!loading && usableConnections.length === 0 && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--amber)]/35 bg-[var(--amber-soft)] px-4 py-3">
            <div className="flex items-start gap-2.5">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-[var(--warn)]" />
              <div className="t-sm text-[var(--ink-primary)]">
                <strong>尚未发现可用的通知通道。</strong>
                请先在「创作者工作台 → 通知通道」添加飞书群机器人或通用 Webhook，随后即可在此绑定规则。
              </div>
            </div>
            {onOpenConnections && (
              <button
                type="button"
                onClick={onOpenConnections}
                className="t-sm inline-flex shrink-0 items-center gap-1 rounded-lg bg-[var(--ink-primary)] px-3 py-1.5 font-medium text-white hover:opacity-90"
              >
                前往配置通道 <ExternalLink className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        )}

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && rules.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">
            正在加载通知规则...
          </div>
        ) : rules.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-12 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">
              当前微应用尚未配置通知规则
            </p>
            <p className="t-sm mx-auto mt-1.5 max-w-md text-[var(--ink-secondary)]">
              你可以设置定时 Cron 提醒（支持 IANA 时区与 KV 动态星期过滤）或数据变更事件推送，并附带直达微应用的跳转按钮。
            </p>
            <button
              type="button"
              onClick={openCreateModal}
              className="t-sm mt-5 inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
            >
              <Plus className="h-4 w-4" />
              创建第一条通知规则
            </button>
          </div>
        ) : (
          <div className="mt-5 space-y-3.5">
            {rules.map((rule) => {
              const boundConn = connections.find((c) => c.id === rule.connection_id);
              const connName = rule.connection_name || boundConn?.name || rule.connection_id;
              const providerType = rule.provider_type || boundConn?.provider_type;
              const isCron = rule.trigger_type === 'cron';

              return (
                <div
                  key={rule.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors ease-studio hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {rule.name}
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            rule.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {rule.enabled ? '运行中' : '已暂停'}
                        </span>
                        <span
                          className={`t-sm inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium ${
                            isCron
                              ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                              : 'bg-[var(--violet-soft)] text-[var(--violet)]'
                          }`}
                        >
                          {isCron ? (
                            <>
                              <Clock className="h-3.5 w-3.5" />
                              <span className="t-mono">{rule.cron_expr}</span>
                              <span>· {rule.timezone || 'Asia/Shanghai'}</span>
                            </>
                          ) : (
                            <>
                              <Zap className="h-3.5 w-3.5" />
                              <span>事件：{(rule.events || []).join(', ')}</span>
                            </>
                          )}
                        </span>
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          {providerType === 'feishu_webhook' ? (
                            <MessageSquare className="h-3.5 w-3.5 text-[var(--ok)]" />
                          ) : (
                            <Webhook className="h-3.5 w-3.5 text-[var(--accent)]" />
                          )}
                          <span className="truncate">{connName}</span>
                        </span>
                        <span className="t-sm rounded-md border border-[var(--border-hairline)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          {FORMAT_LABELS[rule.template?.format || 'card']}
                        </span>
                        {rule.template?.mention_all && (
                          <span className="t-sm rounded-md bg-[var(--coral-soft)] px-2 py-0.5 font-medium text-[var(--coral)]">
                            @所有人
                          </span>
                        )}
                      </div>

                      {rule.description && (
                        <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
                          {rule.description}
                        </p>
                      )}

                      <div className="t-sm mt-2.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2">
                        {rule.template?.title && (
                          <div className="font-medium text-[var(--ink-primary)]">
                            {rule.template.title}
                          </div>
                        )}
                        {rule.template?.body && (
                          <p className="mt-0.5 line-clamp-2 whitespace-pre-wrap text-[var(--ink-secondary)]">
                            {rule.template.body}
                          </p>
                        )}
                      </div>

                      <div className="t-sm t-num mt-2.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        {isCron && rule.enabled && rule.next_run_at && (
                          <span>
                            下次计划：
                            <strong className="font-medium text-[var(--ink-primary)]">
                              {formatDateTime(rule.next_run_at)}
                            </strong>
                          </span>
                        )}
                        {rule.last_run_at && (
                          <span>上次执行：{formatDateTime(rule.last_run_at)}</span>
                        )}
                        {rule.last_status === 'ok' && (
                          <span className="inline-flex items-center gap-1 text-[var(--ok)]">
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            上次成功
                          </span>
                        )}
                        {rule.last_status === 'skipped' && (
                          <span className="inline-flex items-center gap-1 text-[var(--ink-secondary)]">
                            <SkipForward className="h-3.5 w-3.5" />
                            上次跳过
                          </span>
                        )}
                        {rule.last_status === 'error' && (
                          <span className="inline-flex items-center gap-1 text-[var(--danger)]">
                            <XCircle className="h-3.5 w-3.5" />
                            上次失败{rule.last_error ? `：${rule.last_error}` : ''}
                          </span>
                        )}
                        {rule.condition && rule.condition.kind !== 'always' && (
                          <span className="rounded bg-[var(--bg-subtle)] px-1.5 py-0.2 text-[var(--ink-secondary)]">
                            条件：{rule.condition.kind}
                            {rule.condition.key
                              ? ` (${rule.condition.key}${rule.condition.path ? `.${rule.condition.path}` : ''})`
                              : ''}
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        disabled={testingRuleId === rule.id}
                        onClick={() => void handleTestRule(rule)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                      >
                        {testingRuleId === rule.id ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <Send className="h-3.5 w-3.5 text-[var(--accent)]" />
                        )}
                        测试发送
                      </button>

                      <button
                        type="button"
                        disabled={togglingRuleId === rule.id}
                        onClick={() => void handleToggleRule(rule)}
                        className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                      >
                        {togglingRuleId === rule.id
                          ? '处理中...'
                          : rule.enabled
                            ? '暂停'
                            : '启用'}
                      </button>

                      <button
                        type="button"
                        onClick={() => openEditModal(rule)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                      >
                        <Edit3 className="h-3.5 w-3.5" />
                        编辑
                      </button>

                      <button
                        type="button"
                        onClick={() => setDeleteTarget(rule)}
                        className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        删除
                      </button>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Delivery History */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h3 className="t-heading flex items-center gap-2">
              <History className="h-4 w-4 text-[var(--ink-secondary)]" />
              <span>投递历史记录 ({visibleDeliveries.length})</span>
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              保留最近 100 条通知投递与跳过审计日志，点击可展开渲染摘要与远端响应
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <select
              aria-label="按规则筛选投递历史"
              value={deliveryRuleFilter}
              onChange={(e) => {
                const next = e.target.value;
                setDeliveryRuleFilter(next);
                void refreshDeliveries(next);
              }}
              className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            >
              <option value="">全部规则</option>
              {rules.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
            <button
              type="button"
              disabled={loadingDeliveries}
              onClick={() => void refreshDeliveries()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loadingDeliveries ? 'animate-spin' : ''}`} />
              刷新日志
            </button>
          </div>
        </div>

        {visibleDeliveries.length === 0 ? (
          <div className="t-sm mt-4 rounded-xl border border-dashed border-[var(--border-strong)] py-10 text-center text-[var(--ink-muted)]">
            暂无投递记录，点击上方规则的「测试发送」可立即验证飞书群或 Webhook 投递
          </div>
        ) : (
          <div className="mt-4 space-y-2.5">
            {visibleDeliveries.map((d) => {
              const expanded = Boolean(expandedDeliveryIds[d.id]);
              const ruleLabel = d.rule_id ? ruleNameMap.get(d.rule_id) || d.rule_id : '通道测试';
              return (
                <div
                  key={d.id || d.delivery_id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]/50 px-4 py-3"
                >
                  <button
                    type="button"
                    onClick={() =>
                      setExpandedDeliveryIds((prev) => ({ ...prev, [d.id]: !prev[d.id] }))
                    }
                    className="flex w-full flex-wrap items-center justify-between gap-2 text-left"
                  >
                    <div className="flex min-w-0 flex-wrap items-center gap-2">
                      {d.status === 'success' ? (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--mint-soft)] px-2 py-0.5 font-medium text-[var(--ok)]">
                          <CheckCircle2 className="h-3.5 w-3.5" /> 成功
                        </span>
                      ) : d.status === 'skipped' ? (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          <SkipForward className="h-3.5 w-3.5" /> 已跳过
                        </span>
                      ) : (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--danger)]/10 px-2 py-0.5 font-medium text-[var(--danger)]">
                          <XCircle className="h-3.5 w-3.5" /> 失败
                        </span>
                      )}
                      <span className="t-sm font-medium text-[var(--ink-primary)]">
                        {ruleLabel}
                      </span>
                      <span className="t-sm rounded-md bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]">
                        {TRIGGER_SOURCE_LABELS[d.trigger_source] || d.trigger_source}
                        {d.event_name ? ` · ${d.event_name}` : ''}
                      </span>
                      {d.rendered_title && (
                        <span className="t-sm truncate text-[var(--ink-secondary)]">
                          {d.rendered_title}
                        </span>
                      )}
                    </div>

                    <div className="t-sm t-num flex shrink-0 items-center gap-3 text-[var(--ink-muted)]">
                      {d.status_code > 0 && <span className="t-mono">HTTP {d.status_code}</span>}
                      <span>{d.duration_ms}ms</span>
                      <span>{formatDateTime(d.created)}</span>
                      {expanded ? (
                        <ChevronDown className="h-4 w-4" />
                      ) : (
                        <ChevronRight className="h-4 w-4" />
                      )}
                    </div>
                  </button>

                  {expanded && (
                    <div className="t-sm mt-3 space-y-2 border-t border-[var(--border-hairline)] pt-3">
                      <div className="flex flex-wrap gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        <span className="t-mono">Delivery ID: {d.delivery_id}</span>
                        <span className="t-num">尝试次数: {d.attempts || 1}</span>
                      </div>
                      {d.error && (
                        <div className="rounded-lg border border-[var(--danger)]/25 bg-[var(--danger)]/5 px-3 py-2 text-[var(--danger)]">
                          {d.error}
                        </div>
                      )}
                      {d.rendered_excerpt && (
                        <div>
                          <div className="mb-1 font-medium text-[var(--ink-secondary)]">
                            渲染内容摘要
                          </div>
                          <pre className="t-mono max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-primary)]">
                            {d.rendered_excerpt}
                          </pre>
                        </div>
                      )}
                      {d.response_excerpt && (
                        <div>
                          <div className="mb-1 font-medium text-[var(--ink-secondary)]">
                            远端响应摘要
                          </div>
                          <pre className="t-mono max-h-32 overflow-auto whitespace-pre-wrap break-words rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-secondary)]">
                            {d.response_excerpt}
                          </pre>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Create / Edit Rule Modal */}
      {modalOpen && (
        <div
          onClick={() => setModalOpen(false)}
          className="tb-animate-fade-in fixed inset-0 z-[90] flex items-center justify-center bg-black/35 p-4 backdrop-blur-[2px]"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={handleSaveRule}
            className="tb-animate-dialog-in max-h-[92vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 shadow-2xl sm:p-6"
          >
            <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
              <div>
                <h3 className="t-heading">
                  {editingRule ? `编辑通知规则：${editingRule.name}` : '新建通知规则'}
                </h3>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  为微应用「{tool.name}」配置定时或事件推送规则，支持安全变量模板与数据摘要
                </p>
              </div>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                aria-label="关闭"
                className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 space-y-4">
              {/* Name & Channel */}
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    规则名称
                  </label>
                  <input
                    required
                    value={form.name}
                    onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                    placeholder="例如：拼好饭点餐提醒"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    绑定通知通道
                  </label>
                  <select
                    required
                    value={form.connection_id}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, connection_id: e.target.value }))
                    }
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  >
                    <option value="">请选择通知通道...</option>
                    {usableConnections.map((c) => (
                      <option key={c.id} value={c.id}>
                        [{SCOPE_SHORT[c.scope] || c.scope}] {c.name}
                        {!c.enabled ? ' (已暂停)' : ''}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              {/* Trigger Mode */}
              <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="t-sm font-semibold text-[var(--ink-primary)]">触发方式</span>
                  <SpringTabs
                    layoutId="notify-trigger-type"
                    size="sm"
                    value={form.trigger_type}
                    onChange={(v) => setForm((prev) => ({ ...prev, trigger_type: v }))}
                    options={[
                      { value: 'cron', label: '定时计划 (Cron)', icon: <Clock className="h-3.5 w-3.5" /> },
                      { value: 'event', label: '数据事件 (Event)', icon: <Zap className="h-3.5 w-3.5" /> },
                    ]}
                  />
                </div>

                {form.trigger_type === 'cron' ? (
                  <div className="space-y-3">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="t-sm text-[var(--ink-muted)]">常用预设：</span>
                      {CRON_PRESETS.map((preset) => (
                        <button
                          key={preset.expr}
                          type="button"
                          onClick={() =>
                            setForm((prev) => ({ ...prev, cron_expr: preset.expr }))
                          }
                          className={`t-sm rounded-lg border px-2 py-0.5 transition-colors ${
                            form.cron_expr === preset.expr
                              ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                              : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'
                          }`}
                        >
                          {preset.label}
                        </button>
                      ))}
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          Cron 表达式（分 时 日 月 周）
                        </label>
                        <input
                          required
                          value={form.cron_expr}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, cron_expr: e.target.value }))
                          }
                          placeholder="30 10 * * 1,2,4"
                          spellCheck={false}
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                        />
                      </div>
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          时区 (IANA Timezone)
                        </label>
                        <input
                          required
                          list="tb-common-timezones"
                          value={form.timezone}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, timezone: e.target.value }))
                          }
                          placeholder="Asia/Shanghai"
                          spellCheck={false}
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                        />
                        <datalist id="tb-common-timezones">
                          {COMMON_TIMEZONES.map((tz) => (
                            <option key={tz} value={tz} />
                          ))}
                        </datalist>
                      </div>
                    </div>
                  </div>
                ) : (
                  <div className="space-y-3">
                    <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                      {EVENT_OPTIONS.map((opt) => (
                        <label
                          key={opt.value}
                          className="t-sm flex cursor-pointer items-center gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 text-[var(--ink-primary)]"
                        >
                          <input
                            type="checkbox"
                            checked={form.events.includes(opt.value)}
                            onChange={() => toggleEventSelection(opt.value)}
                          />
                          <span className="truncate">{opt.label}</span>
                        </label>
                      ))}
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <div>
                        <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                          按表名过滤（可选）
                        </label>
                        <input
                          value={form.filter_table_name}
                          onChange={(e) =>
                            setForm((prev) => ({
                              ...prev,
                              filter_table_name: e.target.value,
                            }))
                          }
                          placeholder="例如：orders"
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                      </div>
                      <div>
                        <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                          按 KV Key 过滤（可选）
                        </label>
                        <input
                          value={form.filter_key}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, filter_key: e.target.value }))
                          }
                          placeholder="例如：config"
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                      </div>
                    </div>
                  </div>
                )}
              </div>

              {/* Message Template */}
              <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="t-sm font-semibold text-[var(--ink-primary)]">消息模板</span>
                  <SpringTabs
                    layoutId="notify-template-format"
                    size="sm"
                    value={form.format}
                    onChange={(v) => setForm((prev) => ({ ...prev, format: v }))}
                    options={[
                      { value: 'card', label: '交互卡片' },
                      { value: 'markdown', label: 'Markdown' },
                      { value: 'text', label: '纯文本' },
                    ]}
                  />
                </div>

                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    消息标题
                  </label>
                  <input
                    value={form.title}
                    onChange={(e) => setForm((prev) => ({ ...prev, title: e.target.value }))}
                    placeholder="例如：拼好饭提醒 · {{now.weekday}}"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>

                <div>
                  <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
                    <label className="t-sm font-medium text-[var(--ink-primary)]">消息正文</label>
                    <span className="t-sm text-[var(--ink-muted)]">点击下方变量插入</span>
                  </div>
                  <textarea
                    rows={4}
                    value={form.body}
                    onChange={(e) => setForm((prev) => ({ ...prev, body: e.target.value }))}
                    placeholder="今天（{{now.date}}）记得及时登记，当前已登记：{{table.count}} 条"
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                  <div className="mt-1.5 flex flex-wrap gap-1.5">
                    {TEMPLATE_VARS.map((v) => (
                      <button
                        key={v}
                        type="button"
                        onClick={() => appendTemplateVar(v)}
                        className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
                      >
                        {v}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1.5fr_1fr]">
                  <div>
                    <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                      跳转链接（卡片按钮 / 正文链接）
                    </label>
                    <input
                      value={form.link_url}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, link_url: e.target.value }))
                      }
                      placeholder={liveUrl}
                      spellCheck={false}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                    />
                  </div>
                  <div>
                    <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                      按钮文案
                    </label>
                    <input
                      value={form.link_text}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, link_text: e.target.value }))
                      }
                      placeholder="立即打开"
                      className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                    />
                  </div>
                </div>

                <label className="t-sm inline-flex cursor-pointer items-center gap-2 text-[var(--ink-primary)]">
                  <input
                    type="checkbox"
                    checked={form.mention_all}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, mention_all: e.target.checked }))
                    }
                  />
                  <span>发送时 @所有人（适用于飞书群机器人卡片/文本消息）</span>
                </label>
              </div>

              {/* Advanced: Data Context & Skip Condition */}
              <div className="border-t border-[var(--border-hairline)] pt-3">
                <button
                  type="button"
                  onClick={() => setShowAdvancedContext((v) => !v)}
                  className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                >
                  {showAdvancedContext ? (
                    <ChevronDown className="h-4 w-4" />
                  ) : (
                    <ChevronRight className="h-4 w-4" />
                  )}
                  数据上下文与跳过条件（可选：注入 KV/表格摘要或动态判断星期）
                </button>

                {showAdvancedContext && (
                  <div className="mt-3 space-y-3.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        读取 KV 键（逗号分隔，最多 5 个，供 {'{{kv.<key>}}'} 使用）
                      </label>
                      <input
                        value={form.kv_keys}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, kv_keys: e.target.value }))
                        }
                        placeholder="例如：config, defaults"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                      {dataSummary && dataSummary.kv.length > 0 && (
                        <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                          <span className="t-sm text-[var(--ink-muted)]">已有 KV：</span>
                          {dataSummary.kv.slice(0, 8).map((item) => (
                            <button
                              key={item.key}
                              type="button"
                              onClick={() => toggleKVKeyChip(item.key)}
                              className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--accent)]"
                            >
                              {item.key}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1.5fr_0.7fr]">
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          读取数据表摘要（供 {'{{table.count}}'} / {'{{table.summary}}'}）
                        </label>
                        <input
                          value={form.summary_table}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, summary_table: e.target.value }))
                          }
                          placeholder="例如：orders"
                          className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                        {dataSummary && dataSummary.tables.length > 0 && (
                          <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                            <span className="t-sm text-[var(--ink-muted)]">已有数据表：</span>
                            {dataSummary.tables.map((t) => (
                              <button
                                key={t.name}
                                type="button"
                                onClick={() =>
                                  setForm((prev) => ({ ...prev, summary_table: t.name }))
                                }
                                className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--accent)]"
                              >
                                {t.name} ({t.row_count})
                              </button>
                            ))}
                          </div>
                        )}
                      </div>
                      <div>
                        <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                          摘要条数 (1-20)
                        </label>
                        <input
                          type="number"
                          min={1}
                          max={20}
                          value={form.summary_limit}
                          onChange={(e) =>
                            setForm((prev) => ({ ...prev, summary_limit: e.target.value }))
                          }
                          className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                        />
                      </div>
                    </div>

                    <div>
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        数据表行过滤（可选，字段=值，逗号分隔，支持 {'{{now.date}}'} / {'{{tomorrow.date}}'}）
                      </label>
                      <input
                        value={form.summary_where}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, summary_where: e.target.value }))
                        }
                        placeholder="例如：day={{tomorrow.date}}"
                        spellCheck={false}
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5"
                      />
                    </div>

                    <div className="border-t border-[var(--border-hairline)] pt-3">
                      <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                        触发条件（不满足时记录为 skipped 跳过发送）
                      </label>
                      <select
                        value={form.condition_kind}
                        onChange={(e) =>
                          setForm((prev) => ({
                            ...prev,
                            condition_kind: e.target.value as NotifyConditionKind,
                          }))
                        }
                        className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)]"
                      >
                        <option value="always">始终发送 (always)</option>
                        <option value="kv_contains_today_weekday">
                          KV 数组包含当日星期 (kv_contains_today_weekday)
                        </option>
                        <option value="kv_contains_tomorrow_weekday">
                          明天星期几在 KV 列表中（提前一天提醒 · kv_contains_tomorrow_weekday）
                        </option>
                        <option value="kv_equals">KV 字段等于预期值 (kv_equals)</option>
                        <option value="row_count_gt">表格行数大于阈值 (row_count_gt)</option>
                      </select>

                      {(form.condition_kind === 'kv_contains_today_weekday' ||
                        form.condition_kind === 'kv_contains_tomorrow_weekday' ||
                        form.condition_kind === 'kv_equals') && (
                        <div className="mt-2.5 grid grid-cols-1 gap-2.5 sm:grid-cols-3">
                          <div>
                            <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                              KV Key
                            </label>
                            <input
                              value={form.condition_key}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  condition_key: e.target.value,
                                }))
                              }
                              placeholder="config"
                              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                          </div>
                          <div>
                            <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                              JSON 字段路径（可选）
                            </label>
                            <input
                              value={form.condition_path}
                              onChange={(e) =>
                                setForm((prev) => ({
                                  ...prev,
                                  condition_path: e.target.value,
                                }))
                              }
                              placeholder="days"
                              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                            />
                          </div>
                          {form.condition_kind === 'kv_equals' && (
                            <div>
                              <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                                预期值
                              </label>
                              <input
                                value={form.condition_expected}
                                onChange={(e) =>
                                  setForm((prev) => ({
                                    ...prev,
                                    condition_expected: e.target.value,
                                  }))
                                }
                                placeholder="true"
                                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                              />
                            </div>
                          )}
                        </div>
                      )}

                      {form.condition_kind === 'row_count_gt' && (
                        <div className="mt-2.5 max-w-[200px]">
                          <label className="t-sm mb-1 block text-[var(--ink-secondary)]">
                            行数阈值（大于此值才发送）
                          </label>
                          <input
                            type="number"
                            min={0}
                            value={form.condition_threshold}
                            onChange={(e) =>
                              setForm((prev) => ({
                                ...prev,
                                condition_threshold: e.target.value,
                              }))
                            }
                            className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                          />
                        </div>
                      )}
                    </div>
                  </div>
                )}
              </div>

              <label className="t-sm inline-flex cursor-pointer items-center gap-2 text-[var(--ink-primary)]">
                <input
                  type="checkbox"
                  checked={form.enabled}
                  onChange={(e) => setForm((prev) => ({ ...prev, enabled: e.target.checked }))}
                />
                <span>保存后立即启用调度 / 事件监听</span>
              </label>

              {formError && (
                <div className="t-sm rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
                  {formError}
                </div>
              )}
            </div>

            <div className="mt-6 flex items-center justify-end gap-2.5 border-t border-[var(--border-hairline)] pt-4">
              <button
                type="button"
                disabled={saving}
                onClick={() => setModalOpen(false)}
                className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={saving}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
              >
                {saving && <Loader2 className="h-4 w-4 animate-spin" />}
                <span>{saving ? '保存中...' : editingRule ? '保存规则' : '创建规则'}</span>
              </button>
            </div>
          </form>
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除通知规则"
        description={
          deleteTarget
            ? `确定要删除通知规则「${deleteTarget.name}」吗？删除后将立即停止定时调度或事件触发。`
            : ''
        }
        confirmLabel="确认删除"
        danger
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void handleDeleteRule()}
      />
    </div>
  );
};
