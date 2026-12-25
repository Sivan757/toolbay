import { useCallback, useEffect, useMemo, useState } from 'react';

import { ApiError, api } from '../../api';
import type { AppActionSpec, AppAPISpec } from '../../types';
import { useToast } from '../Toast';
import { SCRIPT_MCP_TEMPLATE, TASK_BOARD_TEMPLATE, buildActionDefaultParams, formatTemplateJSON, parseAPISpecDraft } from './appApiHelpers';
import type { AppAPIPanelProps } from './appApiHelpers';

export function useAppAPIPanelController({ slug, toolName, onSpecUpdated }: AppAPIPanelProps) {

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

  const mcpEndpoint = `${origin}/mcp/${slug}`;
  const openApiUrl = `${origin}/api/v2/apps/${slug}/openapi.json`;
  const actionsEndpoint = `${origin}/api/v2/apps/${slug}/actions`;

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

  useEffect(() => {
    setInvokeResult(null);
    void loadSpec();
  }, [slug, loadSpec]);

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

  const handleLoadScriptTemplate = () => {
    const formatted = formatTemplateJSON(SCRIPT_MCP_TEMPLATE);
    setRawSpec(formatted);
    setSpecSaveError('');
    notify('已载入脚本 Action 与 MCP 网关模板，点击「保存接口定义」即可生效', 'info');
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

  const hasUnsavedSpecChanges = rawSpec.trim() !== savedRaw.trim();
  const savedActionCount = savedSpec?.actions?.length || 0;

  return {
    slug,
    toolName,
    onSpecUpdated,
    notify,
    origin,
    copiedId,
    setCopiedId,
    specLoading,
    setSpecLoading,
    savedSpec,
    setSavedSpec,
    savedRaw,
    setSavedRaw,
    rawSpec,
    setRawSpec,
    specSaving,
    setSpecSaving,
    specClearing,
    setSpecClearing,
    specSaveError,
    setSpecSaveError,
    confirmClearSpecOpen,
    setConfirmClearSpecOpen,
    selectedActionName,
    setSelectedActionName,
    actionInputRaw,
    setActionInputRaw,
    invoking,
    setInvoking,
    invokeResult,
    setInvokeResult,
    mcpEndpoint,
    openApiUrl,
    actionsEndpoint,
    mcpClientSnippet,
    copyText,
    loadSpec,
    draftParse,
    runnerActions,
    selectedAction,
    handleSelectAction,
    handleLoadTemplate,
    handleLoadScriptTemplate,
    handleSaveSpec,
    handleConfirmClearSpec,
    handleInvokeAction,
    hasUnsavedSpecChanges,
    savedActionCount,
  };
}

export type AppAPIPanelController = ReturnType<typeof useAppAPIPanelController>;
