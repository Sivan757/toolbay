import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  Bot,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Code2,
  Copy,
  FileJson,
  Play,
  Plus,
  RefreshCw,
  Send,
  Sparkles,
  Trash2,
  Webhook,
  XCircle,
} from 'lucide-react';
import { ApiError, api } from '../api';
import type {
  AppActionSpec,
  AppAPISpec,
  WebhookDeliveryItem,
  WebhookItem,
} from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { useToast } from './Toast';

interface AppAPIPanelProps {
  slug: string;
  toolName?: string;
  onSpecUpdated?: (spec: AppAPISpec | null) => void;
}

const WEBHOOK_EVENT_OPTIONS = [
  { value: 'row.created', label: 'row.created' },
  { value: 'row.updated', label: 'row.updated' },
  { value: 'row.deleted', label: 'row.deleted' },
  { value: 'kv.updated', label: 'kv.updated' },
  { value: 'action.executed', label: 'action.executed' },
  { value: 'feedback.created', label: 'feedback.created' },
  { value: '*', label: '*（全部事件）' },
] as const;

const TASK_BOARD_TEMPLATE: AppAPISpec = {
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

function formatTemplateJSON(spec: AppAPISpec): string {
  return JSON.stringify(spec, null, 2);
}

function parseAPISpecDraft(raw: string): { spec: AppAPISpec | null; error: string } {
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

function buildActionDefaultParams(action: AppActionSpec): Record<string, unknown> {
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

function formatTime(raw?: string): string {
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

export const AppAPIPanel: React.FC<AppAPIPanelProps> = ({
  slug,
  toolName,
  onSpecUpdated,
}) => {
  const { notify } = useToast();
  const origin = typeof window !== 'undefined' ? window.location.origin : '';

  const [copiedId, setCopiedId] = useState('');

  // Section B: API Spec & Action Runner state
  const [specLoading, setSpecLoading] = useState(true);
  const [savedSpec, setSavedSpec] = useState<AppAPISpec | null>(null);
  const [savedRaw, setSavedRaw] = useState('');
  const [rawSpec, setRawSpec] = useState('');
  const [specSaving, setSpecSaving] = useState(false);
  const [specClearing, setSpecClearing] = useState(false);
  const [specSaveError, setSpecSaveError] = useState('');
  const [confirmClearSpecOpen, setConfirmClearSpecOpen] = useState(false);

  const [selectedActionName, setSelectedActionName] = useState('');
  const [actionInputRaw, setActionInputRaw] = useState('{}');
  const [invoking, setInvoking] = useState(false);
  const [invokeResult, setInvokeResult] = useState<{
    status: number;
    ok: boolean;
    isConflict?: boolean;
    payload: unknown;
    ranAt: string;
  } | null>(null);

  // Section C: Webhooks state
  const [webhooksLoading, setWebhooksLoading] = useState(true);
  const [webhooks, setWebhooks] = useState<WebhookItem[]>([]);
  const [deliveries, setDeliveries] = useState<WebhookDeliveryItem[]>([]);
  const [webhookUrl, setWebhookUrl] = useState('');
  const [webhookDesc, setWebhookDesc] = useState('');
  const [webhookEvents, setWebhookEvents] = useState<string[]>([
    'row.created',
    'row.updated',
    'action.executed',
  ]);
  const [creatingWebhook, setCreatingWebhook] = useState(false);
  const [createdSecret, setCreatedSecret] = useState('');
  const [busyWebhookId, setBusyWebhookId] = useState('');
  const [testingWebhookId, setTestingWebhookId] = useState('');
  const [deleteWebhookTarget, setDeleteWebhookTarget] = useState<WebhookItem | null>(null);
  const [deletingWebhook, setDeletingWebhook] = useState(false);
  const [expandedDeliveryId, setExpandedDeliveryId] = useState('');

  const mcpEndpoint = `${origin}/mcp/${slug}`;
  const openApiUrl = `${origin}/api/apps/${slug}/openapi.json`;
  const actionsEndpoint = `${origin}/api/apps/${slug}/actions`;

  const mcpClientSnippet = useMemo(
    () =>
      JSON.stringify(
        {
          mcpServers: {
            [`toolbay-${slug}`]: {
              url: mcpEndpoint,
              headers: {
                Authorization: 'Bearer <YOUR_SCOPED_TOKEN>',
              },
            },
          },
        },
        null,
        2
      ),
    [slug, mcpEndpoint]
  );

  const copyText = async (id: string, text: string, message = '已复制到剪贴板') => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      notify(message, 'success');
      window.setTimeout(() => setCopiedId((cur) => (cur === id ? '' : cur)), 1800);
    } catch {
      notify('复制失败，请手动选中复制', 'error');
    }
  };

  const loadSpec = useCallback(async () => {
    setSpecLoading(true);
    setSpecSaveError('');
    try {
      const res = await api.getAppAPISpec(slug);
      const nextRaw =
        res.raw || (res.api_spec ? JSON.stringify(res.api_spec, null, 2) : '');
      setSavedSpec(res.api_spec || null);
      setSavedRaw(nextRaw);
      setRawSpec(nextRaw);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setSavedSpec(null);
        setSavedRaw('');
        setRawSpec('');
      } else {
        notify(err instanceof Error ? err.message : '加载接口契约失败', 'error');
      }
    } finally {
      setSpecLoading(false);
    }
  }, [slug, notify]);

  const loadWebhooks = useCallback(async () => {
    setWebhooksLoading(true);
    try {
      const res = await api.listWebhooks(slug);
      setWebhooks(Array.isArray(res.webhooks) ? res.webhooks : []);
      setDeliveries(Array.isArray(res.deliveries) ? res.deliveries : []);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setWebhooks([]);
        setDeliveries([]);
      } else {
        notify(err instanceof Error ? err.message : '加载 Webhook 配置失败', 'error');
      }
    } finally {
      setWebhooksLoading(false);
    }
  }, [slug, notify]);

  useEffect(() => {
    setCreatedSecret('');
    setInvokeResult(null);
    setExpandedDeliveryId('');
    void Promise.all([loadSpec(), loadWebhooks()]);
  }, [slug, loadSpec, loadWebhooks]);

  const draftParse = useMemo(() => parseAPISpecDraft(rawSpec), [rawSpec]);
  const runnerActions = useMemo<AppActionSpec[]>(() => {
    if (draftParse.spec?.actions?.length) return draftParse.spec.actions;
    return savedSpec?.actions || [];
  }, [draftParse.spec, savedSpec]);

  useEffect(() => {
    if (runnerActions.length === 0) {
      setSelectedActionName('');
      setActionInputRaw('{}');
      return;
    }
    const stillExists = runnerActions.some((a) => a.name === selectedActionName);
    if (!stillExists) {
      const first = runnerActions[0];
      setSelectedActionName(first.name);
      setActionInputRaw(JSON.stringify(buildActionDefaultParams(first), null, 2));
      setInvokeResult(null);
    }
  }, [runnerActions, selectedActionName]);

  const selectedAction = useMemo(
    () => runnerActions.find((a) => a.name === selectedActionName) || null,
    [runnerActions, selectedActionName]
  );

  const handleSelectAction = (actionName: string) => {
    setSelectedActionName(actionName);
    setInvokeResult(null);
    const found = runnerActions.find((a) => a.name === actionName);
    if (found) {
      setActionInputRaw(JSON.stringify(buildActionDefaultParams(found), null, 2));
    }
  };

  const handleLoadTemplate = () => {
    const formatted = formatTemplateJSON(TASK_BOARD_TEMPLATE);
    setRawSpec(formatted);
    setSpecSaveError('');
    notify('已载入任务看板示例模板，点击「保存接口定义」即可生效', 'info');
  };

  const handleSaveSpec = async () => {
    setSpecSaveError('');
    const trimmed = rawSpec.trim();
    if (!trimmed) {
      setSpecSaveError('接口契约不能为空；如需移除契约请点击「清空」。');
      return;
    }
    if (draftParse.error) {
      setSpecSaveError(draftParse.error);
      return;
    }
    setSpecSaving(true);
    try {
      const res = await api.saveAppAPISpec(slug, trimmed);
      const nextRaw =
        res.raw || (res.api_spec ? JSON.stringify(res.api_spec, null, 2) : trimmed);
      setSavedSpec(res.api_spec || null);
      setSavedRaw(nextRaw);
      setRawSpec(nextRaw);
      onSpecUpdated?.(res.api_spec || null);
      notify('接口契约已保存，Per-App MCP 与 OpenAPI 3.1 文档已同步更新', 'success');
    } catch (err) {
      const msg = err instanceof Error ? err.message : '保存接口契约失败';
      setSpecSaveError(msg);
      notify(msg, 'error');
    } finally {
      setSpecSaving(false);
    }
  };

  const handleConfirmClearSpec = async () => {
    setSpecClearing(true);
    try {
      await api.deleteAppAPISpec(slug);
      setSavedSpec(null);
      setSavedRaw('');
      setRawSpec('');
      setSpecSaveError('');
      setInvokeResult(null);
      setConfirmClearSpecOpen(false);
      onSpecUpdated?.(null);
      notify('已清空接口契约定义', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '清空接口契约失败', 'error');
    } finally {
      setSpecClearing(false);
    }
  };

  const handleInvokeAction = async () => {
    if (!selectedAction) return;
    let parsedParams: Record<string, unknown>;
    try {
      const parsed = JSON.parse(actionInputRaw.trim() || '{}') as unknown;
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        notify('调用参数必须是一个 JSON 对象', 'error');
        return;
      }
      parsedParams = parsed as Record<string, unknown>;
    } catch (err) {
      notify(
        err instanceof Error ? `参数 JSON 语法错误：${err.message}` : '参数 JSON 解析失败',
        'error'
      );
      return;
    }

    setInvoking(true);
    try {
      const data = await api.invokeAppAction(slug, selectedAction.name, parsedParams);
      setInvokeResult({
        status: 200,
        ok: true,
        payload: data,
        ranAt: new Date().toLocaleTimeString(),
      });
      notify(`Action「${selectedAction.name}」执行成功`, 'success');
      void loadWebhooks();
    } catch (err) {
      if (err instanceof ApiError) {
        const isConflict = err.status === 409;
        setInvokeResult({
          status: err.status,
          ok: false,
          isConflict,
          payload: err.body ?? { error: err.message, code: err.code },
          ranAt: new Date().toLocaleTimeString(),
        });
        notify(
          isConflict
            ? `409 Conflict：状态前置条件未满足 (${err.message})`
            : `调用失败 (${err.status})：${err.message}`,
          'error'
        );
      } else {
        const msg = err instanceof Error ? err.message : 'Action 调用失败';
        setInvokeResult({
          status: 500,
          ok: false,
          payload: { error: msg },
          ranAt: new Date().toLocaleTimeString(),
        });
        notify(msg, 'error');
      }
    } finally {
      setInvoking(false);
    }
  };

  const toggleWebhookEvent = (ev: string) => {
    setWebhookEvents((prev) => {
      if (ev === '*') {
        return prev.includes('*') ? [] : ['*'];
      }
      const withoutWildcard = prev.filter((item) => item !== '*');
      return withoutWildcard.includes(ev)
        ? withoutWildcard.filter((item) => item !== ev)
        : [...withoutWildcard, ev];
    });
  };

  const handleCreateWebhook = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleanUrl = webhookUrl.trim();
    if (!cleanUrl) return;
    if (webhookEvents.length === 0) {
      notify('请至少选择一个订阅事件', 'error');
      return;
    }
    setCreatingWebhook(true);
    try {
      const res = await api.createWebhook(slug, {
        url: cleanUrl,
        events: webhookEvents,
        description: webhookDesc.trim() || undefined,
        enabled: true,
      });
      setCreatedSecret(res.secret || '');
      setWebhookUrl('');
      setWebhookDesc('');
      notify('Webhook 已创建，请立即保存一次性签名密钥', 'success');
      await loadWebhooks();
    } catch (err) {
      notify(err instanceof Error ? err.message : '创建 Webhook 失败', 'error');
    } finally {
      setCreatingWebhook(false);
    }
  };

  const handleToggleWebhookEnabled = async (wh: WebhookItem) => {
    setBusyWebhookId(wh.id);
    try {
      await api.updateWebhook(slug, wh.id, { enabled: !wh.enabled });
      notify(wh.enabled ? 'Webhook 已停用' : 'Webhook 已启用', 'success');
      await loadWebhooks();
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新 Webhook 状态失败', 'error');
    } finally {
      setBusyWebhookId('');
    }
  };

  const handleTestWebhook = async (wh: WebhookItem) => {
    setTestingWebhookId(wh.id);
    try {
      const delivery = await api.testWebhook(slug, wh.id);
      if (delivery.success) {
        notify(`测试投递成功 (HTTP ${delivery.status_code}, ${delivery.duration_ms}ms)`, 'success');
      } else {
        notify(
          `测试投递返回异常 (HTTP ${delivery.status_code || 'ERR'}${delivery.error ? `: ${delivery.error}` : ''})`,
          'error'
        );
      }
      await loadWebhooks();
    } catch (err) {
      notify(err instanceof Error ? err.message : '发送测试事件失败', 'error');
    } finally {
      setTestingWebhookId('');
    }
  };

  const handleConfirmDeleteWebhook = async () => {
    if (!deleteWebhookTarget) return;
    setDeletingWebhook(true);
    try {
      await api.deleteWebhook(slug, deleteWebhookTarget.id);
      setDeleteWebhookTarget(null);
      notify('Webhook 已删除', 'success');
      await loadWebhooks();
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除 Webhook 失败', 'error');
    } finally {
      setDeletingWebhook(false);
    }
  };

  const hasUnsavedSpecChanges = rawSpec.trim() !== savedRaw.trim();
  const savedActionCount = savedSpec?.actions?.length || 0;

  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      <div className="border-b border-[var(--border-hairline)] pb-4">
        <h2 className="t-heading">接口契约与自动化</h2>
        <p className="t-body mt-1 text-[var(--ink-secondary)]">
          为{toolName ? `「${toolName}」` : '当前微应用'}暴露 Per-App MCP 工具集与 OpenAPI 3.1
          接口，并通过 HMAC-SHA256 Webhook 将状态变更实时推送到外部系统。
        </p>
      </div>

      {/* Section A: Per-App AI 接入卡片 */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 className="t-heading flex items-center gap-2">
              <Bot className="h-4 w-4 text-[var(--accent)]" />
              Per-App AI 接入（MCP & OpenAPI 3.1）
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              每个微应用拥有独立的语义化 MCP 端点与标准 OpenAPI 3.1 描述，AI 客户端可直接按业务 Action
              操作数据。
            </p>
          </div>
          <span
            className={`t-sm t-num rounded-md px-2.5 py-1 font-medium ${
              savedActionCount > 0
                ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
            }`}
          >
            {savedActionCount > 0
              ? `已启用 ${savedActionCount} 个语义 Action`
              : '未定义声明式 Action（通用数据模式）'}
          </span>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-3">
          {[
            {
              id: 'mcp-endpoint',
              label: 'Per-App Semantic MCP Endpoint',
              value: mcpEndpoint,
              toast: '已复制 Per-App MCP 端点地址',
            },
            {
              id: 'openapi-url',
              label: 'OpenAPI 3.1 Spec URL',
              value: openApiUrl,
              toast: '已复制 OpenAPI 3.1 文档地址',
            },
            {
              id: 'actions-endpoint',
              label: 'Actions Endpoint',
              value: actionsEndpoint,
              toast: '已复制 Actions 调用地址',
            },
          ].map((item) => (
            <div
              key={item.id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5"
            >
              <div className="min-w-0 flex-1">
                <div className="t-sm font-medium text-[var(--ink-secondary)]">{item.label}</div>
                <div className="t-sm t-mono mt-0.5 truncate text-[var(--ink-primary)]">
                  {item.value}
                </div>
              </div>
              <button
                type="button"
                onClick={() => void copyText(item.id, item.value, item.toast)}
                className="t-sm inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
              >
                {copiedId === item.id ? (
                  <Check className="h-3.5 w-3.5 text-[var(--ok)]" />
                ) : (
                  <Copy className="h-3.5 w-3.5 text-[var(--ink-secondary)]" />
                )}
                {copiedId === item.id ? '已复制' : '复制'}
              </button>
            </div>
          ))}
        </div>

        <div className="mt-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="t-sm font-medium text-[var(--ink-primary)]">
              Cursor / Claude Desktop / OpenClaw MCP 客户端配置片段
            </span>
            <button
              type="button"
              onClick={() => void copyText('mcp-json', mcpClientSnippet, '已复制 MCP 客户端配置 JSON')}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent-soft)] px-3 py-1 font-medium text-[var(--accent)] transition-opacity ease-studio hover:opacity-90"
            >
              {copiedId === 'mcp-json' ? (
                <Check className="h-3.5 w-3.5" />
              ) : (
                <Copy className="h-3.5 w-3.5" />
              )}
              {copiedId === 'mcp-json' ? '已复制配置' : '复制 MCP 配置'}
            </button>
          </div>
          <pre className="t-sm t-mono mt-2.5 overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3 leading-relaxed text-[var(--ink-primary)]">
            {mcpClientSnippet}
          </pre>
          <p className="t-sm mt-2 text-[var(--ink-muted)]">
            请将 <span className="t-mono">&lt;YOUR_SCOPED_TOKEN&gt;</span> 替换为在「AI 接入」页面生成的
            Scoped API 令牌（建议限定当前应用 <span className="t-mono">{slug}</span> 与{' '}
            <span className="t-mono">data:read / data:write</span> 权限）。
          </p>
        </div>
      </section>

      {/* Section B: 声明式接口契约 (toolbay.api.json) 编辑器 & 在线调试器 */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 className="t-heading flex items-center gap-2">
              <FileJson className="h-4 w-4 text-[var(--accent)]" />
              声明式接口契约 (toolbay.api.json)
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              通过声明 Action、默认参数、固定字段（fixed）和状态前置条件（expect），将底层表格收敛为安全可控的业务接口。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={handleLoadTemplate}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
            >
              <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
              载入任务看板示例模板
            </button>
            <button
              type="button"
              disabled={specSaving || specClearing || (!rawSpec.trim() && !savedSpec)}
              onClick={() => {
                if (savedSpec) {
                  setConfirmClearSpecOpen(true);
                } else {
                  setRawSpec('');
                  setSpecSaveError('');
                }
              }}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--danger)] disabled:opacity-45"
            >
              <Trash2 className="h-3.5 w-3.5" />
              清空
            </button>
            <button
              type="button"
              disabled={specSaving || specLoading || Boolean(draftParse.error)}
              onClick={() => void handleSaveSpec()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
            >
              {specSaving ? '保存中...' : '保存接口定义'}
            </button>
          </div>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-5 lg:grid-cols-[1.15fr_1fr]">
          {/* JSON Editor */}
          <div className="flex flex-col">
            <div className="mb-1.5 flex items-center justify-between gap-2">
              <span className="t-sm font-medium text-[var(--ink-secondary)]">
                契约 JSON 定义
                {hasUnsavedSpecChanges && (
                  <span className="ml-2 rounded bg-[var(--amber-soft)] px-1.5 py-0.5 text-[var(--warn)]">
                    有未保存修改
                  </span>
                )}
              </span>
              {draftParse.spec && (
                <span className="t-sm t-num text-[var(--ink-muted)]">
                  已解析 {draftParse.spec.actions.length} 个 Action
                </span>
              )}
            </div>
            <textarea
              rows={18}
              spellCheck={false}
              disabled={specLoading}
              value={rawSpec}
              onChange={(e) => {
                setRawSpec(e.target.value);
                if (specSaveError) setSpecSaveError('');
              }}
              placeholder={
                specLoading
                  ? '正在加载接口契约...'
                  : '在此粘贴或编写 toolbay.api.json，或点击右上角「载入任务看板示例模板」快速开始'
              }
              className="t-sm t-mono min-h-[340px] w-full flex-1 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5 leading-relaxed text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
            />
            {(draftParse.error || specSaveError) && (
              <div className="t-sm mt-2 flex items-start gap-2 rounded-lg border border-[var(--danger)]/25 bg-[var(--danger)]/8 px-3 py-2 text-[var(--danger)]">
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                <span>{specSaveError || draftParse.error}</span>
              </div>
            )}
          </div>

          {/* Interactive Action Runner */}
          <div className="flex flex-col rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="t-sm flex items-center gap-1.5 font-semibold text-[var(--ink-primary)]">
                <Code2 className="h-4 w-4 text-[var(--accent)]" />
                在线接口调试器 (Action Runner)
              </span>
              {selectedAction && (
                <span className="t-sm t-mono rounded-md bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]">
                  {selectedAction.kind}
                  {selectedAction.table ? ` · ${selectedAction.table}` : ''}
                </span>
              )}
            </div>

            {runnerActions.length === 0 ? (
              <div className="t-sm flex flex-1 flex-col items-center justify-center py-12 text-center text-[var(--ink-muted)]">
                <p>暂无可调试的 Action。</p>
                <p className="mt-1">请先在左侧编写契约或载入任务看板示例模板。</p>
              </div>
            ) : (
              <div className="mt-3 flex flex-1 flex-col space-y-3">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                    选择要调试的 Action
                  </label>
                  <select
                    value={selectedActionName}
                    onChange={(e) => handleSelectAction(e.target.value)}
                    className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                  >
                    {runnerActions.map((act) => (
                      <option key={act.name} value={act.name}>
                        {act.name}
                        {act.title ? ` — ${act.title}` : ''}
                      </option>
                    ))}
                  </select>
                </div>

                {selectedAction && (
                  <div className="space-y-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5">
                    {selectedAction.description && (
                      <p className="t-sm text-[var(--ink-secondary)]">{selectedAction.description}</p>
                    )}
                    <div className="flex flex-wrap gap-1.5">
                      {selectedAction.expect && Object.keys(selectedAction.expect).length > 0 && (
                        <span className="t-sm t-mono rounded bg-[var(--amber-soft)] px-2 py-0.5 text-[var(--warn)]">
                          expect: {JSON.stringify(selectedAction.expect)}
                        </span>
                      )}
                      {selectedAction.fixed && Object.keys(selectedAction.fixed).length > 0 && (
                        <span className="t-sm t-mono rounded bg-[var(--accent-soft)] px-2 py-0.5 text-[var(--accent)]">
                          fixed: {JSON.stringify(selectedAction.fixed)}
                        </span>
                      )}
                    </div>
                  </div>
                )}

                <div>
                  <div className="mb-1 flex items-center justify-between">
                    <label className="t-sm font-medium text-[var(--ink-secondary)]">
                      请求参数 (JSON)
                    </label>
                    {selectedAction && (
                      <button
                        type="button"
                        onClick={() =>
                          setActionInputRaw(
                            JSON.stringify(buildActionDefaultParams(selectedAction), null, 2)
                          )
                        }
                        className="t-sm text-[var(--accent)] hover:underline"
                      >
                        重置默认参数
                      </button>
                    )}
                  </div>
                  <textarea
                    rows={6}
                    spellCheck={false}
                    value={actionInputRaw}
                    onChange={(e) => setActionInputRaw(e.target.value)}
                    className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 leading-relaxed focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>

                {hasUnsavedSpecChanges && (
                  <p className="t-sm text-[var(--warn)]">
                    提示：在线调试会请求服务端当前已保存的契约版本，如需测试最新修改请先点击「保存接口定义」。
                  </p>
                )}

                <div className="flex items-center justify-between gap-2">
                  <span className="t-sm t-mono truncate text-[var(--ink-muted)]">
                    POST /api/apps/{slug}/actions/{selectedActionName}
                  </span>
                  <button
                    type="button"
                    disabled={invoking || !selectedAction}
                    onClick={() => void handleInvokeAction()}
                    className="t-sm inline-flex shrink-0 items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
                  >
                    <Play className="h-3.5 w-3.5" />
                    {invoking ? '执行中...' : '执行调试 (Invoke Action)'}
                  </button>
                </div>

                {invokeResult && (
                  <div className="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span
                        className={`t-sm t-num inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 font-semibold ${
                          invokeResult.ok
                            ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                            : invokeResult.isConflict
                              ? 'bg-[var(--amber-soft)] text-[var(--warn)]'
                              : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                        }`}
                      >
                        {invokeResult.ok ? (
                          <CheckCircle2 className="h-3.5 w-3.5" />
                        ) : invokeResult.isConflict ? (
                          <AlertTriangle className="h-3.5 w-3.5" />
                        ) : (
                          <XCircle className="h-3.5 w-3.5" />
                        )}
                        HTTP {invokeResult.status}
                        {invokeResult.isConflict ? ' Conflict（状态前置条件未满足）' : ''}
                      </span>
                      <span className="t-sm t-num text-[var(--ink-muted)]">
                        {invokeResult.ranAt}
                      </span>
                    </div>
                    <pre className="t-sm t-mono mt-2 max-h-56 overflow-auto rounded-md bg-[var(--bg-canvas)] p-2.5 text-[var(--ink-primary)]">
                      {JSON.stringify(invokeResult.payload, null, 2)}
                    </pre>
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      </section>

      {/* Section C: Outbound Webhooks (HMAC-SHA256) */}
      <section className="space-y-5 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 className="t-heading flex items-center gap-2">
              <Webhook className="h-4 w-4 text-[var(--accent)]" />
              Outbound Webhooks (HMAC-SHA256)
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              当应用数据增删改、Action 执行或收到用户反馈时，自动向订阅端点推送带{' '}
              <span className="t-mono">X-ToolBay-Signature</span> 签名的事件通知。
            </p>
          </div>
          <button
            type="button"
            disabled={webhooksLoading}
            onClick={() => void loadWebhooks()}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${webhooksLoading ? 'animate-spin' : ''}`} />
            刷新状态
          </button>
        </div>

        {/* Create Webhook Form */}
        <form
          onSubmit={handleCreateWebhook}
          className="space-y-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4"
        >
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                目标回调 URL
              </label>
              <input
                type="url"
                required
                value={webhookUrl}
                onChange={(e) => setWebhookUrl(e.target.value)}
                placeholder="https://hooks.example.com/toolbay"
                className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
              />
            </div>
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                备注说明（可选）
              </label>
              <input
                type="text"
                value={webhookDesc}
                onChange={(e) => setWebhookDesc(e.target.value)}
                placeholder="例如：同步工单系统 / 飞书自动化通知"
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
              />
            </div>
          </div>

          <div>
            <div className="t-sm mb-1.5 font-medium text-[var(--ink-secondary)]">订阅事件</div>
            <div className="flex flex-wrap gap-2">
              {WEBHOOK_EVENT_OPTIONS.map((opt) => {
                const checked = webhookEvents.includes(opt.value);
                return (
                  <label
                    key={opt.value}
                    className={`t-sm inline-flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-1.5 transition-colors ease-studio ${
                      checked
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                    }`}
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => toggleWebhookEvent(opt.value)}
                    />
                    <span className="t-mono">{opt.label}</span>
                  </label>
                );
              })}
            </div>
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={creatingWebhook || !webhookUrl.trim() || webhookEvents.length === 0}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
            >
              <Plus className="h-4 w-4" />
              {creatingWebhook ? '添加中...' : '添加 Webhook'}
            </button>
          </div>
        </form>

        {/* One-time Signing Secret Banner */}
        {createdSecret && (
          <div className="rounded-xl border border-[var(--accent)]/35 bg-[var(--accent-soft)] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="t-sm font-semibold text-[var(--ink-primary)]">
                Webhook 签名密钥已生成（仅展示一次，请立即复制保存）
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => void copyText('wh-secret', createdSecret, '已复制签名密钥')}
                  className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 font-medium text-white"
                >
                  {copiedId === 'wh-secret' ? (
                    <Check className="h-3.5 w-3.5" />
                  ) : (
                    <Copy className="h-3.5 w-3.5" />
                  )}
                  复制密钥
                </button>
                <button
                  type="button"
                  onClick={() => setCreatedSecret('')}
                  className="t-sm text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                >
                  我已保存，收起
                </button>
              </div>
            </div>
            <p className="t-sm t-mono mt-2 break-all rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)]">
              {createdSecret}
            </p>
            <p className="t-sm mt-2 text-[var(--ink-secondary)]">
              服务端将在每次请求头附带 <span className="t-mono">X-ToolBay-Signature: sha256=...</span>
              ，请使用该密钥验证 HMAC-SHA256 签名。
            </p>
          </div>
        )}

        {/* Webhook List */}
        <div>
          <h4 className="t-sm mb-2.5 font-semibold text-[var(--ink-primary)]">
            已配置的 Webhook（{webhooks.length}）
          </h4>
          {webhooksLoading && webhooks.length === 0 ? (
            <div className="t-sm rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-8 text-center text-[var(--ink-muted)]">
              正在加载 Webhook 列表...
            </div>
          ) : webhooks.length === 0 ? (
            <div className="t-sm rounded-xl border border-dashed border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-8 text-center text-[var(--ink-muted)]">
              暂未配置 Webhook，可在上方表单添加订阅端点。
            </div>
          ) : (
            <div className="divide-y divide-[var(--border-hairline)] rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
              {webhooks.map((wh) => (
                <div
                  key={wh.id}
                  className="flex flex-wrap items-start justify-between gap-4 p-4"
                >
                  <div className="min-w-0 flex-1 space-y-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <span
                        className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                          wh.enabled
                            ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                            : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                        }`}
                      >
                        {wh.enabled ? '已启用' : '已停用'}
                      </span>
                      <span className="t-sm t-mono break-all font-medium text-[var(--ink-primary)]">
                        {wh.url}
                      </span>
                      {wh.secret_preview && (
                        <span className="t-sm t-mono rounded bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-muted)]">
                          {wh.secret_preview}
                        </span>
                      )}
                    </div>

                    {wh.description && (
                      <p className="t-sm text-[var(--ink-secondary)]">{wh.description}</p>
                    )}

                    <div className="flex flex-wrap items-center gap-1.5">
                      {(wh.events || []).map((ev) => (
                        <span
                          key={ev}
                          className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]"
                        >
                          {ev}
                        </span>
                      ))}
                      {typeof wh.last_status === 'number' && wh.last_status > 0 && (
                        <span
                          className={`t-sm t-num rounded-md px-2 py-0.5 font-medium ${
                            wh.last_status >= 200 && wh.last_status < 300
                              ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                              : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                          }`}
                        >
                          最近状态: HTTP {wh.last_status}
                        </span>
                      )}
                      {wh.last_delivered_at && (
                        <span className="t-sm t-num text-[var(--ink-muted)]">
                          最近投递：{formatTime(wh.last_delivered_at)}
                        </span>
                      )}
                    </div>

                    {wh.last_error && (
                      <p className="t-sm text-[var(--danger)]">最近错误：{wh.last_error}</p>
                    )}
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={busyWebhookId === wh.id}
                      onClick={() => void handleToggleWebhookEnabled(wh)}
                      className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                    >
                      {busyWebhookId === wh.id ? '处理中...' : wh.enabled ? '停用' : '启用'}
                    </button>
                    <button
                      type="button"
                      disabled={testingWebhookId === wh.id}
                      onClick={() => void handleTestWebhook(wh)}
                      className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--accent)] transition-colors ease-studio hover:bg-[var(--accent-soft)] disabled:opacity-50"
                    >
                      <Send className="h-3.5 w-3.5" />
                      {testingWebhookId === wh.id ? '发送中...' : '发送测试 (webhook.test)'}
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeleteWebhookTarget(wh)}
                      className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--danger)]/30 bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/8"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                      删除
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Recent Delivery Logs */}
        <div>
          <h4 className="t-sm mb-2.5 font-semibold text-[var(--ink-primary)]">
            近期投递日志（tb_webhook_deliveries · {deliveries.length}）
          </h4>
          {deliveries.length === 0 ? (
            <div className="t-sm rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-7 text-center text-[var(--ink-muted)]">
              暂无投递记录，可点击上方「发送测试 (webhook.test)」触发一次签名推送测试。
            </div>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="t-sm border-b border-[var(--border-hairline)] text-[var(--ink-muted)]">
                    <th className="px-3.5 py-2.5 font-medium">状态</th>
                    <th className="px-3.5 py-2.5 font-medium">事件</th>
                    <th className="px-3.5 py-2.5 font-medium">Delivery ID</th>
                    <th className="px-3.5 py-2.5 font-medium">耗时</th>
                    <th className="px-3.5 py-2.5 font-medium">时间</th>
                    <th className="px-3.5 py-2.5 text-right font-medium">详情</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-hairline)]">
                  {deliveries.map((d) => {
                    const expanded = expandedDeliveryId === d.id;
                    const hasDetail = Boolean(
                      d.error || d.request_excerpt || d.response_excerpt || d.url
                    );
                    return (
                      <React.Fragment key={d.id}>
                        <tr className="t-sm bg-[var(--bg-surface)]">
                          <td className="px-3.5 py-2.5">
                            <span
                              className={`t-num inline-flex items-center gap-1 rounded px-2 py-0.5 font-medium ${
                                d.success
                                  ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                                  : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                              }`}
                            >
                              {d.success ? '成功' : '失败'}
                              {d.status_code > 0 ? ` · ${d.status_code}` : ''}
                            </span>
                          </td>
                          <td className="t-mono px-3.5 py-2.5 font-medium text-[var(--ink-primary)]">
                            {d.event}
                          </td>
                          <td className="t-mono px-3.5 py-2.5 text-[var(--ink-secondary)]">
                            {d.delivery_id}
                          </td>
                          <td className="t-num px-3.5 py-2.5 text-[var(--ink-secondary)]">
                            {d.duration_ms} ms
                          </td>
                          <td className="t-num px-3.5 py-2.5 text-[var(--ink-muted)]">
                            {formatTime(d.created)}
                          </td>
                          <td className="px-3.5 py-2.5 text-right">
                            {hasDetail && (
                              <button
                                type="button"
                                onClick={() =>
                                  setExpandedDeliveryId((cur) => (cur === d.id ? '' : d.id))
                                }
                                className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                              >
                                {expanded ? (
                                  <>
                                    收起 <ChevronDown className="h-3.5 w-3.5" />
                                  </>
                                ) : (
                                  <>
                                    查看 <ChevronRight className="h-3.5 w-3.5" />
                                  </>
                                )}
                              </button>
                            )}
                          </td>
                        </tr>
                        {expanded && (
                          <tr className="bg-[var(--bg-canvas)]">
                            <td colSpan={6} className="space-y-2 px-4 py-3">
                              <div className="t-sm t-mono break-all text-[var(--ink-secondary)]">
                                URL: {d.url}
                              </div>
                              {d.error && (
                                <div className="t-sm text-[var(--danger)]">错误：{d.error}</div>
                              )}
                              {d.request_excerpt && (
                                <div>
                                  <div className="t-sm mb-1 font-medium text-[var(--ink-secondary)]">
                                    请求摘要
                                  </div>
                                  <pre className="t-sm t-mono overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-primary)]">
                                    {d.request_excerpt}
                                  </pre>
                                </div>
                              )}
                              {d.response_excerpt && (
                                <div>
                                  <div className="t-sm mb-1 font-medium text-[var(--ink-secondary)]">
                                    响应摘要
                                  </div>
                                  <pre className="t-sm t-mono overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5 text-[var(--ink-primary)]">
                                    {d.response_excerpt}
                                  </pre>
                                </div>
                              )}
                            </td>
                          </tr>
                        )}
                      </React.Fragment>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </section>

      <ConfirmDialog
        open={confirmClearSpecOpen}
        title="清空声明式接口契约"
        description="清空后，当前应用的 Per-App MCP 将回退为通用数据工具模式，OpenAPI 3.1 自定义 Action 也会同步移除。确定继续吗？"
        confirmLabel="确认清空"
        danger
        loading={specClearing}
        onCancel={() => setConfirmClearSpecOpen(false)}
        onConfirm={() => void handleConfirmClearSpec()}
      />

      <ConfirmDialog
        open={Boolean(deleteWebhookTarget)}
        title="删除 Webhook 订阅"
        description={`确认删除指向「${deleteWebhookTarget?.url || ''}」的 Webhook 吗？删除后将不再推送事件通知。`}
        confirmLabel="确认删除"
        danger
        loading={deletingWebhook}
        onCancel={() => setDeleteWebhookTarget(null)}
        onConfirm={() => void handleConfirmDeleteWebhook()}
      />
    </div>
  );
};
