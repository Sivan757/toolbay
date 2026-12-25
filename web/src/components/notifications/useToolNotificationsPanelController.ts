import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { api, buildToolURL } from '../../api';
import type { ConnectionDTO, DataSummary, NotifyCondition, NotifyDataContext, NotifyDeliveryDTO, NotifyRuleDTO, NotifyRuleInput } from '../../types';
import { useToast } from '../Toast';
import { createInitialForm, ruleToForm } from './notifyHelpers';
import type { RuleFormState, ToolNotificationsPanelProps } from './notifyHelpers';

export function useToolNotificationsPanelController({ slug, tool, config, onOpenConnections }: ToolNotificationsPanelProps) {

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
    () =>
      connections.filter(
        (c) =>
          c.provider_type === 'feishu_webhook' || c.provider_type === 'generic_webhook'
      ),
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
        setFormError('请填写有效时区，例如 Asia/Shanghai');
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

  return {
    slug,
    tool,
    config,
    onOpenConnections,
    notify,
    liveUrl,
    rules,
    setRules,
    deliveries,
    setDeliveries,
    connections,
    setConnections,
    dataSummary,
    setDataSummary,
    loading,
    setLoading,
    error,
    setError,
    deliveryRuleFilter,
    setDeliveryRuleFilter,
    loadingDeliveries,
    setLoadingDeliveries,
    expandedDeliveryIds,
    setExpandedDeliveryIds,
    modalOpen,
    setModalOpen,
    editingRule,
    setEditingRule,
    form,
    setForm,
    showAdvancedContext,
    setShowAdvancedContext,
    saving,
    setSaving,
    formError,
    setFormError,
    testingRuleId,
    setTestingRuleId,
    togglingRuleId,
    setTogglingRuleId,
    deleteTarget,
    setDeleteTarget,
    deleting,
    setDeleting,
    loadAll,
    refreshDeliveries,
    usableConnections,
    ruleNameMap,
    openCreateModal,
    openEditModal,
    toggleEventSelection,
    handleSaveRule,
    handleToggleRule,
    handleTestRule,
    handleDeleteRule,
    appendTemplateVar,
    toggleKVKeyChip,
    visibleDeliveries,
  };
}

export type ToolNotificationsPanelController = ReturnType<typeof useToolNotificationsPanelController>;
