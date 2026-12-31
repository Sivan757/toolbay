import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertCircle,
  Check,
  Copy,
  Edit3,
  Globe,
  History,
  KeyRound,
  Link2,
  Loader2,
  Lock,
  Play,
  Plus,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Trash2,
  X,
  Zap,
} from 'lucide-react';
import { api, buildFunctionURL } from '../api';
import type {
  FunctionAuthMode,
  FunctionCapabilitiesDTO,
  FunctionDTO,
  FunctionHTTPMethod,
  PublicConfig,
  ToolItem,
} from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { ModalDialog } from './ModalDialog';
import { useToast } from './Toast';
import {
  DEFAULT_FUNCTION_SCRIPT,
  FUNCTION_AUTH_MODE_META,
  FUNCTION_HTTP_METHODS,
  FUNCTION_LAST_STATUS_META,
  FUNCTION_STARTER_TEMPLATES,
  METHOD_BADGE_CLASSES,
  extractCandidateHostsFromScript,
  formatFnTime,
} from './functions/functionHelpers';
import { FunctionTestModal } from './functions/FunctionTestModal';
import { FunctionLogsModal } from './functions/FunctionLogsModal';

interface ToolFunctionsPanelProps {
  slug: string;
  tool: ToolItem;
  config: PublicConfig | null;
  onOpenConnections?: () => void;
}

interface SecretRow {
  key: string;
  value: string;
  existing: boolean;
}

export const ToolFunctionsPanel: React.FC<ToolFunctionsPanelProps> = ({
  slug,
  tool,
  config,
  onOpenConnections,
}) => {
  const { notify } = useToast();
  const [functions, setFunctions] = useState<FunctionDTO[]>([]);
  const [canManage, setCanManage] = useState(false);
  const [caps, setCaps] = useState<FunctionCapabilitiesDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [copiedId, setCopiedId] = useState('');

  // Create / Edit modal state
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingFn, setEditingFn] = useState<FunctionDTO | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [formName, setFormName] = useState('');
  const [formDesc, setFormDesc] = useState('');
  const [formRoute, setFormRoute] = useState('/hello');
  const [formMethods, setFormMethods] = useState<FunctionHTTPMethod[]>(['POST']);
  const [formAuthMode, setFormAuthMode] = useState<FunctionAuthMode>('visitor');
  const [formEnabled, setFormEnabled] = useState(true);
  const [formDebugLogs, setFormDebugLogs] = useState(false);
  const [formHosts, setFormHosts] = useState('');
  const [formScript, setFormScript] = useState(DEFAULT_FUNCTION_SCRIPT);
  const [formSecrets, setFormSecrets] = useState<SecretRow[]>([]);
  const [deletedSecrets, setDeletedSecrets] = useState<string[]>([]);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [showApiHelp, setShowApiHelp] = useState(false);
  const [formTimeout, setFormTimeout] = useState('');
  const [formMemory, setFormMemory] = useState('');
  const [formMaxHttp, setFormMaxHttp] = useState('');
  const [formRpm, setFormRpm] = useState('');

  // Dry-run & Logs modals
  const [testTarget, setTestTarget] = useState<FunctionDTO | null>(null);
  const [logsModalOpen, setLogsModalOpen] = useState(false);
  const [logsTargetFn, setLogsTargetFn] = useState<FunctionDTO | null>(null);
  const [togglingId, setTogglingId] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<FunctionDTO | null>(null);
  const [deleting, setDeleting] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listFunctions(slug);
      setFunctions(res.items || []);
      setCanManage(Boolean(res.can_manage));
      setCaps(res.capabilities || null);
    } catch (e) {
      setError(e instanceof Error ? e.message : '加载请求函数失败');
    } finally {
      setLoading(false);
    }
  }, [slug]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const copyEndpoint = async (fn: FunctionDTO) => {
    const url = buildFunctionURL(config, tool, fn.route);
    try {
      await navigator.clipboard.writeText(url);
      setCopiedId(fn.id);
      notify(`已复制函数调用地址：${url}`, 'success');
      window.setTimeout(() => setCopiedId((cur) => (cur === fn.id ? '' : cur)), 1800);
    } catch {
      notify('复制失败，请手动选中复制', 'error');
    }
  };

  const openCreate = () => {
    setEditingFn(null);
    setFormName('');
    setFormDesc('');
    setFormRoute('/hello');
    setFormMethods(['POST']);
    setFormAuthMode('visitor');
    setFormEnabled(true);
    setFormDebugLogs(false);
    setFormHosts('');
    setFormScript(DEFAULT_FUNCTION_SCRIPT);
    setFormSecrets([]);
    setDeletedSecrets([]);
    setFormTimeout('');
    setFormMemory('');
    setFormMaxHttp('');
    setFormRpm('');
    setShowAdvanced(false);
    setFormError('');
    setEditorOpen(true);
  };

  const openEdit = (fn: FunctionDTO) => {
    setEditingFn(fn);
    setFormName(fn.name);
    setFormDesc(fn.description || '');
    setFormRoute(fn.route);
    setFormMethods(fn.methods?.length ? [...fn.methods] : ['POST']);
    setFormAuthMode(fn.auth_mode || 'visitor');
    setFormEnabled(fn.enabled);
    setFormDebugLogs(Boolean(fn.debug_logs));
    setFormHosts((fn.allowed_hosts || []).join(', '));
    setFormScript(fn.script);
    setFormSecrets(
      (fn.secrets_preview || []).map((k) => ({ key: k, value: '', existing: true }))
    );
    setDeletedSecrets([]);
    setFormTimeout(fn.timeout_seconds ? String(fn.timeout_seconds) : '');
    setFormMemory(fn.memory_limit_mb ? String(fn.memory_limit_mb) : '');
    setFormMaxHttp(fn.max_http_requests ? String(fn.max_http_requests) : '');
    setFormRpm(fn.rate_limit_rpm ? String(fn.rate_limit_rpm) : '');
    setShowAdvanced(false);
    setFormError('');
    setEditorOpen(true);
  };

  const applyStarterTemplate = (tplId: string) => {
    const tpl = FUNCTION_STARTER_TEMPLATES.find((t) => t.id === tplId);
    if (!tpl) return;
    if (!editingFn) {
      setFormName(tpl.name);
      setFormRoute(tpl.route);
    }
    setFormMethods([...tpl.methods]);
    setFormAuthMode(tpl.auth_mode);
    setFormHosts(tpl.allowed_hosts.join(', '));
    setFormScript(tpl.script);
    notify(`已载入「${tpl.label}」模板`, 'info');
  };

  const toggleMethod = (m: FunctionHTTPMethod) => {
    setFormMethods((prev) => {
      if (prev.includes(m)) {
        if (prev.length <= 1) return prev; // must keep at least 1 method
        return prev.filter((x) => x !== m);
      }
      return [...prev, m];
    });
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
    notify(`已提取 ${found.length} 个候选外联域名`, 'success');
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');
    const normRoute = formRoute.trim().startsWith('/')
      ? formRoute.trim()
      : `/${formRoute.trim()}`;
    if (normRoute.length < 2 || normRoute.length > 128) {
      setFormError('路由需以 / 开头，长度在 2–128 字符之间（例如 /chat 或 /hook/*）');
      return;
    }
    if (formMethods.length === 0) {
      setFormError('请至少选择一个允许的 HTTP 方法');
      return;
    }

    setSaving(true);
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
      const rpmNum = formRpm.trim() ? Number(formRpm.trim()) : undefined;

      if (editingFn) {
        await api.updateFunction(slug, editingFn.id, {
          name: formName.trim(),
          description: formDesc.trim(),
          enabled: formEnabled,
          route: normRoute,
          methods: formMethods,
          auth_mode: formAuthMode,
          script: formScript,
          allowed_hosts: hosts,
          debug_logs: formDebugLogs,
          ...(Object.keys(secretsPayload).length > 0 ? { secrets: secretsPayload } : {}),
          ...(deletedSecrets.length > 0 ? { delete_secrets: deletedSecrets } : {}),
          ...(timeoutNum ? { timeout_seconds: timeoutNum } : {}),
          ...(memoryNum ? { memory_limit_mb: memoryNum } : {}),
          ...(httpNum ? { max_http_requests: httpNum } : {}),
          ...(rpmNum ? { rate_limit_rpm: rpmNum } : {}),
        });
        notify('请求函数已更新', 'success');
      } else {
        await api.createFunction(slug, {
          name: formName.trim(),
          description: formDesc.trim(),
          enabled: formEnabled,
          route: normRoute,
          methods: formMethods,
          auth_mode: formAuthMode,
          script: formScript,
          allowed_hosts: hosts,
          debug_logs: formDebugLogs,
          ...(Object.keys(secretsPayload).length > 0 ? { secrets: secretsPayload } : {}),
          ...(timeoutNum ? { timeout_seconds: timeoutNum } : {}),
          ...(memoryNum ? { memory_limit_mb: memoryNum } : {}),
          ...(httpNum ? { max_http_requests: httpNum } : {}),
          ...(rpmNum ? { rate_limit_rpm: rpmNum } : {}),
        });
        notify('请求函数已创建', 'success');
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

  const handleToggle = async (fn: FunctionDTO) => {
    setTogglingId(fn.id);
    try {
      await api.updateFunction(slug, fn.id, { enabled: !fn.enabled });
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
      await api.deleteFunction(slug, deleteTarget.id);
      notify('请求函数已删除', 'success');
      setDeleteTarget(null);
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除失败', 'error');
    } finally {
      setDeleting(false);
    }
  };

  const maxPerTool = caps?.max_per_tool ?? 10;
  const effectivePrivateHosts =
    caps?.workspace_private_hosts && caps.workspace_private_hosts.length > 0
      ? caps.workspace_private_hosts
      : caps?.private_host_allowlist || [];

  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div className="min-w-0">
            <h2 className="t-heading flex items-center gap-2">
              <Zap className="h-4 w-4 text-[var(--accent)]" />
              <span>
                请求函数 /_fn ({functions.length} / {maxPerTool})
              </span>
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              按请求即时触发受控服务端函数，支持隐藏密钥调用外部接口、接收 Webhook 验签及流式透传大模型对话。
            </p>
            {caps && (
              <div className="mt-2.5 flex flex-wrap items-center gap-2">
                <span
                  className={`t-sm inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 font-medium ${
                    caps.runtime_profile === 'intranet'
                      ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                      : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                  }`}
                >
                  {caps.runtime_profile === 'intranet' ? '内网协作模式' : '公网安全模式'}
                </span>
                <span className="t-sm inline-flex items-center gap-1 rounded-full border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-0.5 text-[var(--ink-secondary)]">
                  <ShieldCheck className="h-3.5 w-3.5 text-[var(--ok)]" />
                  单次 ≤ {caps.max_memory_mb} MB · 超时 ≤ {caps.max_timeout_seconds}s · 并发 ≤{' '}
                  {caps.max_concurrent} · 流式上限 {caps.stream_max_duration_seconds}s
                </span>
                {onOpenConnections && (
                  <button
                    type="button"
                    onClick={onOpenConnections}
                    className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    <Link2 className="h-3.5 w-3.5" />
                    管理外部连接
                  </button>
                )}
              </div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setLogsTargetFn(null);
                setLogsModalOpen(true);
              }}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
            >
              <History className="h-3.5 w-3.5" />
              全部日志
            </button>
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
                disabled={functions.length >= maxPerTool || caps?.enabled === false}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-45"
              >
                <Plus className="h-4 w-4" />
                新建函数
              </button>
            )}
          </div>
        </div>

        {!loading && caps && !caps.enabled && (
          <div className="t-sm mt-4 flex items-center gap-2 rounded-xl border border-[var(--amber)]/35 bg-[var(--amber-soft)] px-4 py-3 text-[var(--ink-primary)]">
            <AlertCircle className="h-4 w-4 shrink-0 text-[var(--warn)]" />
            <span>平台当前未启用请求函数功能，请联系管理员开启。</span>
          </div>
        )}

        {!loading && caps?.enabled && !canManage && (
          <div className="t-sm mt-4 flex items-center gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3 text-[var(--ink-secondary)]">
            <ShieldCheck className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
            <span>
              当前为只读视图：
              {caps.runtime_profile === 'intranet'
                ? '仅平台管理员或工作区管理员、开发者可管理与调试函数。'
                : '当前处于公网安全模式，仅平台管理员或工作区管理员可创建、修改或调试函数。'}
            </span>
          </div>
        )}

        {error && (
          <div className="t-sm mt-4 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3.5 py-2.5 text-[var(--danger)]">
            {error}
          </div>
        )}

        {loading && functions.length === 0 ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">正在加载请求函数...</div>
        ) : functions.length === 0 ? (
          <div className="mt-5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-canvas)] px-5 py-10 text-center">
            <p className="t-body font-medium text-[var(--ink-primary)]">尚未创建请求函数</p>
            <p className="t-sm mx-auto mt-1.5 max-w-lg text-[var(--ink-secondary)]">
              前端可通过 <code className="t-mono">ToolBay.fn.call(&apos;/route&apos;)</code> 或{' '}
              <code className="t-mono">ToolBay.fn.stream(&apos;/chat&apos;)</code> 直接调用同源函数，也可接收外部 Webhook 回调。
            </p>
            {canManage && (
              <div className="mt-5 flex flex-wrap items-center justify-center gap-2">
                {FUNCTION_STARTER_TEMPLATES.map((tpl) => (
                  <button
                    key={tpl.id}
                    type="button"
                    onClick={() => {
                      openCreate();
                      setFormName(tpl.name);
                      setFormRoute(tpl.route);
                      setFormMethods([...tpl.methods]);
                      setFormAuthMode(tpl.auth_mode);
                      setFormHosts(tpl.allowed_hosts.join(', '));
                      setFormScript(tpl.script);
                    }}
                    className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                  >
                    <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
                    {tpl.label}
                  </button>
                ))}
                <button
                  type="button"
                  onClick={openCreate}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white hover:opacity-90"
                >
                  <Plus className="h-4 w-4" />
                  空白函数
                </button>
              </div>
            )}
          </div>
        ) : (
          <div className="mt-5 space-y-3.5">
            {functions.map((fn) => {
              const statusMeta =
                FUNCTION_LAST_STATUS_META[fn.last_status || ''] || FUNCTION_LAST_STATUS_META[''];
              const authMeta =
                FUNCTION_AUTH_MODE_META[fn.auth_mode] || FUNCTION_AUTH_MODE_META.visitor;
              return (
                <div
                  key={fn.id}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-4 transition-colors hover:border-[var(--border-strong)]"
                >
                  <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                    <div className="min-w-0 flex-1 space-y-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="t-body font-semibold text-[var(--ink-primary)]">
                          {fn.name}
                        </span>
                        <span
                          className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                            fn.enabled
                              ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                              : 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                          }`}
                        >
                          {fn.enabled ? '已启用' : '已暂停'}
                        </span>
                        <span className={`t-sm rounded-md px-2 py-0.5 font-medium ${statusMeta.cls}`}>
                          {statusMeta.label}
                        </span>
                        <span
                          className={`t-sm inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium ${authMeta.badgeClass}`}
                        >
                          <Lock className="h-3 w-3" />
                          {authMeta.shortLabel}
                        </span>
                        {fn.debug_logs && (
                          <span className="t-sm rounded-md border border-[var(--amber)]/35 bg-[var(--amber-soft)] px-2 py-0.5 text-[var(--warn)]">
                            全量调试日志
                          </span>
                        )}
                      </div>

                      {fn.description && (
                        <p className="t-sm text-[var(--ink-secondary)]">{fn.description}</p>
                      )}

                      <div className="flex flex-wrap items-center gap-2">
                        {(fn.methods || ['POST']).map((m) => (
                          <span
                            key={m}
                            className={`t-sm t-mono rounded-md px-2 py-0.5 font-semibold ${
                              METHOD_BADGE_CLASSES[m] ||
                              'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                            }`}
                          >
                            {m}
                          </span>
                        ))}
                        <span className="t-sm t-mono break-all rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-0.5 text-[var(--ink-primary)]">
                          /_fn/{slug}
                          {fn.route}
                        </span>
                        <button
                          type="button"
                          onClick={() => void copyEndpoint(fn)}
                          className="t-sm inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                        >
                          {copiedId === fn.id ? (
                            <Check className="h-3.5 w-3.5 text-[var(--ok)]" />
                          ) : (
                            <Copy className="h-3.5 w-3.5" />
                          )}
                          {copiedId === fn.id ? '已复制' : '复制地址'}
                        </button>
                      </div>

                      <div className="t-sm t-num flex flex-wrap items-center gap-x-4 gap-y-1 text-[var(--ink-muted)]">
                        <span>限流 {fn.rate_limit_rpm || 60} rpm</span>
                        <span>超时 {fn.timeout_seconds || 15}s</span>
                        <span>内存 {fn.memory_limit_mb || 32} MB</span>
                        {fn.last_invoked_at && (
                          <span>
                            最近调用：{formatFnTime(fn.last_invoked_at)}
                            {fn.last_duration_ms > 0 ? ` · ${fn.last_duration_ms}ms` : ''}
                          </span>
                        )}
                      </div>

                      <div className="flex flex-wrap items-center gap-1.5">
                        {fn.allowed_hosts.length === 0 ? (
                          <span className="t-sm rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-muted)]">
                            未声明外联域名（仅本地数据或 ctx.conn）
                          </span>
                        ) : (
                          fn.allowed_hosts.map((h) => (
                            <span
                              key={h}
                              className="t-sm inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-mono text-[var(--ink-secondary)]"
                            >
                              <Globe className="h-3 w-3 text-[var(--accent)]" />
                              {h}
                            </span>
                          ))
                        )}
                        {fn.secrets_preview.map((k) => (
                          <span
                            key={k}
                            className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--amber-soft)] px-2 py-0.5 font-mono text-[var(--warn)]"
                          >
                            <KeyRound className="h-3 w-3" />
                            {k}
                          </span>
                        ))}
                      </div>

                      {fn.last_error && (
                        <p className="t-sm rounded-lg bg-[var(--danger)]/5 px-2.5 py-1.5 text-[var(--danger)] break-all">
                          {fn.last_error}
                        </p>
                      )}
                    </div>

                    <div className="flex max-w-full flex-wrap items-center gap-1.5 sm:shrink-0 sm:justify-end">
                      {canManage && (
                        <button
                          type="button"
                          onClick={() => setTestTarget(fn)}
                          className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 font-medium text-white transition-opacity hover:opacity-90"
                        >
                          <Play className="h-3.5 w-3.5" />
                          调试
                        </button>
                      )}
                      <div className="inline-flex max-w-full flex-wrap items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-0.5">
                        <button
                          type="button"
                          onClick={() => {
                            setLogsTargetFn(fn);
                            setLogsModalOpen(true);
                          }}
                          className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)]"
                        >
                          <History className="h-3.5 w-3.5" />
                          日志
                        </button>
                        {canManage && (
                          <>
                            <button
                              type="button"
                              onClick={() => openEdit(fn)}
                              className="t-sm inline-flex items-center gap-1 rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)]"
                            >
                              <Edit3 className="h-3.5 w-3.5" />
                              编辑
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleToggle(fn)}
                              disabled={togglingId === fn.id}
                              className="t-sm rounded-md px-2 py-1 text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-surface)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                            >
                              {fn.enabled ? '暂停' : '启用'}
                            </button>
                            <button
                              type="button"
                              onClick={() => setDeleteTarget(fn)}
                              aria-label="删除函数"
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

      {/* Create / Edit Function Modal */}
      <ModalDialog
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        lightDismiss={false}
        preventClose={saving}
        ariaLabelledBy="fn-editor-title"
        className="w-full max-w-3xl"
      >
        <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-hairline)] px-5 py-3.5 sm:px-6">
          <h3 id="fn-editor-title" className="t-heading">
            {editingFn ? `编辑请求函数：${editingFn.name}` : '新建请求函数'}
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
          {/* Starter Templates */}
          <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3">
            <div className="t-sm mb-2 flex items-center gap-1.5 font-medium text-[var(--ink-secondary)]">
              <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
              <span>快速套用内置模板：</span>
            </div>
            <div className="flex flex-wrap gap-2">
              {FUNCTION_STARTER_TEMPLATES.map((tpl) => (
                <button
                  key={tpl.id}
                  type="button"
                  onClick={() => applyStarterTemplate(tpl.id)}
                  title={tpl.summary}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1 font-medium text-[var(--ink-primary)] transition-colors hover:border-[var(--accent)] hover:text-[var(--accent)]"
                >
                  {tpl.label}
                </button>
              ))}
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-primary)]">函数名称</span>
              <input
                required
                value={formName}
                onChange={(e) => setFormName(e.target.value)}
                placeholder="例如：AI 对话代理"
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-primary)]">说明备注（可选）</span>
              <input
                value={formDesc}
                onChange={(e) => setFormDesc(e.target.value)}
                placeholder="简述函数用途与入参约定"
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-primary)]">
                触发路由（以 / 开头，支持末尾 /* 通配）
              </span>
              <input
                required
                value={formRoute}
                onChange={(e) => setFormRoute(e.target.value)}
                placeholder="/chat 或 /hook/*"
                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-primary)]">访问鉴权方式</span>
              <select
                value={formAuthMode}
                onChange={(e) => setFormAuthMode(e.target.value as FunctionAuthMode)}
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              >
                {(['visitor', 'public', 'workspace', 'token'] as FunctionAuthMode[]).map((mode) => (
                  <option key={mode} value={mode}>
                    {FUNCTION_AUTH_MODE_META[mode].label}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <p className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-secondary)]">
            {FUNCTION_AUTH_MODE_META[formAuthMode].hint}
          </p>

          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="t-sm font-medium text-[var(--ink-primary)]">允许方法：</span>
              {FUNCTION_HTTP_METHODS.map((m) => {
                const active = formMethods.includes(m);
                return (
                  <button
                    key={m}
                    type="button"
                    onClick={() => toggleMethod(m)}
                    className={`t-sm t-mono rounded-lg border px-2.5 py-1 font-medium transition-colors ${
                      active
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-muted)]'
                    }`}
                  >
                    {m}
                  </button>
                );
              })}
            </div>

            <div className="flex flex-wrap items-center gap-4">
              <div className="inline-flex items-center gap-2">
                <button
                  type="button"
                  role="switch"
                  aria-checked={formEnabled}
                  aria-label="启用路由"
                  onClick={() => setFormEnabled((v) => !v)}
                  className="tb-switch"
                >
                  <span className="tb-switch-thumb" />
                </button>
                <span className="t-sm text-[var(--ink-primary)]">启用路由</span>
              </div>
              <div className="inline-flex items-center gap-2">
                <button
                  type="button"
                  role="switch"
                  aria-checked={formDebugLogs}
                  aria-label="记录全量调试日志"
                  onClick={() => setFormDebugLogs((v) => !v)}
                  className="tb-switch"
                >
                  <span className="tb-switch-thumb" />
                </button>
                <span className="t-sm text-[var(--ink-primary)]">全量调试日志</span>
              </div>
            </div>
          </div>

          {/* Allowed Hosts */}
          <div className="space-y-1.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
                <Globe className="h-3.5 w-3.5 text-[var(--accent)]" />
                允许访问的外部域名（逗号分隔，ctx.conn 无需重复填写）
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
              placeholder="例如：api.openai.com, open.feishu.cn"
              className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
            />
            <p className="t-sm text-[var(--ink-muted)]">
              默认仅允许公网域名；内网地址需在平台允许池中开启并授予当前工作空间。
              {effectivePrivateHosts.length > 0 && (
                <span> 当前空间已授权内网主机：{effectivePrivateHosts.join(', ')}</span>
              )}
            </p>
          </div>

          {/* Encrypted Secrets */}
          <div className="space-y-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            <div className="flex items-center justify-between">
              <span className="t-sm flex items-center gap-1.5 font-medium text-[var(--ink-primary)]">
                <KeyRound className="h-3.5 w-3.5 text-[var(--warn)]" />
                加密密钥（通过 <code className="t-mono">ctx.secret(&apos;key&apos;)</code> 读取，日志自动脱敏）
              </span>
              <button
                type="button"
                onClick={() =>
                  setFormSecrets((prev) => [...prev, { key: '', value: '', existing: false }])
                }
                disabled={formSecrets.length >= (caps?.max_secrets_per_function ?? 20)}
                className="t-sm inline-flex items-center gap-1 text-[var(--accent)] hover:underline disabled:opacity-45"
              >
                <Plus className="h-3.5 w-3.5" />
                添加密钥
              </button>
            </div>
            {formSecrets.length === 0 ? (
              <p className="t-sm text-[var(--ink-muted)]">
                暂无私有密钥。若调用企业统一 LLM 或远程 MCP，优先使用 <code className="t-mono">ctx.conn(&apos;名称&apos;)</code>。
              </p>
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
                      placeholder="密钥名，如 webhook_secret"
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
              <span className="t-sm font-medium text-[var(--ink-primary)]">JavaScript 函数脚本</span>
              <button
                type="button"
                onClick={() => setShowApiHelp((v) => !v)}
                className="t-sm text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
              >
                {showApiHelp ? '收起 ctx API 速查' : '查看 ctx API 速查'}
              </button>
            </div>
            {showApiHelp && (
              <pre className="t-sm t-mono overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3 text-[var(--ink-secondary)]">
{`ctx.req         -> { method, path, params, query, headers, text, json(), actor, visitor }
return          -> { status, headers, json | text | body } 或 ctx.proxyStream(opts)
ctx.proxyStream -> ({ url, method, headers, query, json, body, mode: 'sse', timeoutMs, idleTimeoutMs })
ctx.conn(name)  -> { name, provider_type, default_model, protocol, request(path, opts), proxyStream(path, opts) }
ctx.crypto      -> sha256 / hmacSha256 / hmacSha1 / timingSafeEqual / randomUUID / base64Encode / base64Decode
ctx.kv          -> get(k) / set(k, v) / del(k)      ctx.table(t) -> query / add / update / remove
ctx.http        -> get(url, opts) / post(url, opts) ctx.secret(k) / ctx.log.info|warn|error`}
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

          {/* Collapsed Advanced Limits */}
          <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="t-sm font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              {showAdvanced ? '▾ 收起高级配额选项' : '▸ 高级配额选项（超时 / 内存 / 限流）'}
            </button>
            {showAdvanced && (
              <div className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <label className="block space-y-1">
                  <span className="t-sm text-[var(--ink-secondary)]">
                    超时秒数 (≤ {caps?.max_timeout_seconds ?? 30})
                  </span>
                  <input
                    type="number"
                    min={1}
                    max={caps?.max_timeout_seconds ?? 30}
                    value={formTimeout}
                    onChange={(e) => setFormTimeout(e.target.value)}
                    placeholder={String(caps?.default_timeout_seconds ?? 15)}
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
                  <span className="t-sm text-[var(--ink-secondary)]">
                    HTTP 上限 (≤ {caps?.max_http_requests ?? 25})
                  </span>
                  <input
                    type="number"
                    min={1}
                    max={caps?.max_http_requests ?? 25}
                    value={formMaxHttp}
                    onChange={(e) => setFormMaxHttp(e.target.value)}
                    placeholder={String(caps?.max_http_requests ?? 25)}
                    className="t-sm t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
                  />
                </label>
                <label className="block space-y-1">
                  <span className="t-sm text-[var(--ink-secondary)]">
                    限流 RPM (≤ {caps?.max_rate_limit_rpm ?? 600})
                  </span>
                  <input
                    type="number"
                    min={1}
                    max={caps?.max_rate_limit_rpm ?? 600}
                    value={formRpm}
                    onChange={(e) => setFormRpm(e.target.value)}
                    placeholder="60"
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
              {editingFn ? '保存修改' : '创建函数'}
            </button>
          </div>
        </form>
      </ModalDialog>

      <FunctionTestModal
        slug={slug}
        fn={testTarget}
        onClose={() => setTestTarget(null)}
        onTested={() => void loadAll()}
      />

      <FunctionLogsModal
        slug={slug}
        open={logsModalOpen}
        targetFn={logsTargetFn}
        onClose={() => setLogsModalOpen(false)}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除请求函数"
        description={
          deleteTarget
            ? `确定删除函数「${deleteTarget.name}」(${deleteTarget.route}) 及其调用日志吗？此操作不可撤销。`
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
