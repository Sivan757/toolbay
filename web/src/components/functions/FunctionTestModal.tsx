import React, { useEffect, useState } from 'react';
import { Loader2, Play, Radio, X } from 'lucide-react';
import { api } from '../../api';
import type { FunctionDTO, FunctionTestResultDTO } from '../../types';
import { ModalDialog } from '../ModalDialog';
import { useToast } from '../Toast';
import {
  FUNCTION_HTTP_METHODS,
  FUNCTION_STATUS_META,
  formatMemoryMB,
} from './functionHelpers';

interface FunctionTestModalProps {
  slug: string;
  fn: FunctionDTO | null;
  onClose: () => void;
  onTested?: () => void;
}

export const FunctionTestModal: React.FC<FunctionTestModalProps> = ({
  slug,
  fn,
  onClose,
  onTested,
}) => {
  const { notify } = useToast();
  const [method, setMethod] = useState('POST');
  const [path, setPath] = useState('/');
  const [queryRaw, setQueryRaw] = useState('{}');
  const [headersRaw, setHeadersRaw] = useState('{}');
  const [bodyMode, setBodyMode] = useState<'json' | 'text'>('json');
  const [bodyRaw, setBodyRaw] = useState('{\n  "name": "ToolBay"\n}');
  const [dryRun, setDryRun] = useState(true);
  const [running, setRunning] = useState(false);
  const [parseError, setParseError] = useState('');
  const [result, setResult] = useState<FunctionTestResultDTO | null>(null);

  useEffect(() => {
    if (!fn) return;
    const defaultMethod = fn.methods?.[0] || 'POST';
    setMethod(defaultMethod);
    setPath(fn.route.endsWith('/*') ? `${fn.route.slice(0, -1)}sample` : fn.route);
    setQueryRaw('{}');
    setHeadersRaw('{}');
    setBodyMode('json');
    setBodyRaw(defaultMethod === 'GET' ? '' : '{\n  "name": "ToolBay"\n}');
    setDryRun(true);
    setParseError('');
    setResult(null);
  }, [fn]);

  const handleRun = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!fn) return;
    setParseError('');

    let query: Record<string, string> | undefined;
    let headers: Record<string, string> | undefined;
    try {
      if (queryRaw.trim()) {
        const parsed = JSON.parse(queryRaw) as unknown;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
          setParseError('Query 参数必须为 JSON 对象（键值均为字符串）');
          return;
        }
        query = Object.fromEntries(
          Object.entries(parsed as Record<string, unknown>).map(([k, v]) => [k, String(v)])
        );
      }
    } catch (err) {
      setParseError(`Query JSON 解析失败：${err instanceof Error ? err.message : '格式错误'}`);
      return;
    }

    try {
      if (headersRaw.trim()) {
        const parsed = JSON.parse(headersRaw) as unknown;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
          setParseError('Headers 必须为 JSON 对象');
          return;
        }
        headers = Object.fromEntries(
          Object.entries(parsed as Record<string, unknown>).map(([k, v]) => [k, String(v)])
        );
      }
    } catch (err) {
      setParseError(`Headers JSON 解析失败：${err instanceof Error ? err.message : '格式错误'}`);
      return;
    }

    let jsonBody: unknown;
    let textBody: string | undefined;
    if (method !== 'GET' && bodyRaw.trim()) {
      if (bodyMode === 'json') {
        try {
          jsonBody = JSON.parse(bodyRaw);
        } catch (err) {
          setParseError(`Body JSON 解析失败：${err instanceof Error ? err.message : '格式错误'}`);
          return;
        }
      } else {
        textBody = bodyRaw;
      }
    }

    setRunning(true);
    try {
      const res = await api.testFunction(slug, fn.id, {
        method,
        path: path.trim() || fn.route,
        query,
        headers,
        ...(jsonBody !== undefined ? { json: jsonBody } : {}),
        ...(textBody !== undefined ? { body: textBody } : {}),
        dry_run: dryRun,
      });
      setResult(res.result);
      onTested?.();
      if (res.result.status === 'ok' || res.result.status === 'streamed') {
        notify(`调试完成 · HTTP ${res.result.http_status} · ${res.result.duration_ms}ms`, 'success');
      } else {
        notify(`调试返回异常：${res.result.error || res.result.status}`, 'error');
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : '调试调用失败';
      setParseError(msg);
      notify(msg, 'error');
    } finally {
      setRunning(false);
    }
  };

  const statusMeta = result ? FUNCTION_STATUS_META[result.status] : null;
  const responseHeaders = result?.headers ? Object.entries(result.headers) : [];

  return (
    <ModalDialog
      open={Boolean(fn)}
      onClose={onClose}
      lightDismiss={false}
      preventClose={running}
      ariaLabelledBy="fn-test-modal-title"
      className="w-full max-w-4xl"
    >
      <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-hairline)] px-5 py-3.5 sm:px-6">
        <div className="min-w-0">
          <h3 id="fn-test-modal-title" className="t-heading truncate">
            在线调试函数：{fn?.name ?? ''}
          </h3>
          {fn && (
            <p className="t-sm t-mono mt-0.5 truncate text-[var(--ink-muted)]">
              /_fn/{slug}
              {fn.route}
            </p>
          )}
        </div>
        <button
          type="button"
          disabled={running}
          onClick={onClose}
          aria-label="关闭"
          className="rounded-lg p-1.5 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <div className="grid min-h-0 flex-1 grid-cols-1 overflow-y-auto lg:grid-cols-2 lg:overflow-hidden">
        {/* Request Form */}
        <form
          onSubmit={(e) => void handleRun(e)}
          className="space-y-3.5 border-b border-[var(--border-hairline)] p-5 lg:overflow-y-auto lg:border-b-0 lg:border-r"
        >
          <div className="grid grid-cols-[110px_1fr] gap-2.5">
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-secondary)]">方法</span>
              <select
                value={method}
                onChange={(e) => setMethod(e.target.value)}
                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              >
                {(fn?.methods?.length ? fn.methods : FUNCTION_HTTP_METHODS).map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
            </label>
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-secondary)]">模拟路径</span>
              <input
                value={path}
                onChange={(e) => setPath(e.target.value)}
                placeholder="/chat"
                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-secondary)]">Query (JSON)</span>
              <textarea
                rows={3}
                spellCheck={false}
                value={queryRaw}
                onChange={(e) => setQueryRaw(e.target.value)}
                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-2.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
            <label className="block space-y-1">
              <span className="t-sm font-medium text-[var(--ink-secondary)]">Headers (JSON)</span>
              <textarea
                rows={3}
                spellCheck={false}
                value={headersRaw}
                onChange={(e) => setHeadersRaw(e.target.value)}
                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-2.5 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </label>
          </div>

          {method !== 'GET' && (
            <div className="space-y-1">
              <div className="flex items-center justify-between gap-2">
                <span className="t-sm font-medium text-[var(--ink-secondary)]">请求体</span>
                <div className="inline-flex rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-0.5">
                  <button
                    type="button"
                    onClick={() => setBodyMode('json')}
                    className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                      bodyMode === 'json'
                        ? 'bg-[var(--bg-surface)] text-[var(--ink-primary)] shadow-xs'
                        : 'text-[var(--ink-muted)]'
                    }`}
                  >
                    JSON
                  </button>
                  <button
                    type="button"
                    onClick={() => setBodyMode('text')}
                    className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                      bodyMode === 'text'
                        ? 'bg-[var(--bg-surface)] text-[var(--ink-primary)] shadow-xs'
                        : 'text-[var(--ink-muted)]'
                    }`}
                  >
                    Text
                  </button>
                </div>
              </div>
              <textarea
                rows={6}
                spellCheck={false}
                value={bodyRaw}
                onChange={(e) => setBodyRaw(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Tab') {
                    e.preventDefault();
                    const el = e.currentTarget;
                    const start = el.selectionStart;
                    const end = el.selectionEnd;
                    const next = bodyRaw.slice(0, start) + '  ' + bodyRaw.slice(end);
                    setBodyRaw(next);
                    window.requestAnimationFrame(() => {
                      el.selectionStart = el.selectionEnd = start + 2;
                    });
                  }
                }}
                placeholder={bodyMode === 'json' ? '{"key": "value"}' : '原始文本请求体'}
                className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-2.5 leading-relaxed text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
            <div className="inline-flex items-center gap-2.5">
              <button
                type="button"
                role="switch"
                aria-checked={dryRun}
                aria-label="模拟运行，不写入业务数据"
                onClick={() => setDryRun((v) => !v)}
                className="tb-switch"
              >
                <span className="tb-switch-thumb" />
              </button>
              <span className="t-sm text-[var(--ink-primary)]">
                模拟运行（不写入业务数据、不建立长流）
              </span>
            </div>
            <button
              type="submit"
              disabled={running}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-2 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {running ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Play className="h-4 w-4" />
              )}
              {running ? '执行中...' : '发送测试请求'}
            </button>
          </div>

          {parseError && (
            <div className="t-sm rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3 py-2 text-[var(--danger)]">
              {parseError}
            </div>
          )}
        </form>

        {/* Result Panel */}
        <div className="space-y-3.5 bg-[var(--bg-canvas)]/60 p-5 lg:overflow-y-auto">
          {!result ? (
            <div className="t-sm flex h-full min-h-[220px] flex-col items-center justify-center text-center text-[var(--ink-muted)]">
              <p>配置左侧请求参数并点击「发送测试请求」</p>
              <p className="mt-1">可在此查看 HTTP 状态、响应头、返回体、流式指令与运行日志。</p>
            </div>
          ) : (
            <>
              <div className="flex flex-wrap items-center gap-2">
                {statusMeta && (
                  <span className={`t-sm rounded-md px-2 py-0.5 font-semibold ${statusMeta.cls}`}>
                    {statusMeta.label}
                  </span>
                )}
                <span className="t-sm t-mono t-num rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 font-medium text-[var(--ink-primary)]">
                  HTTP {result.http_status}
                </span>
                <span className="t-sm t-num text-[var(--ink-secondary)]">
                  耗时 <strong>{result.duration_ms} ms</strong>
                </span>
                <span className="t-sm t-num text-[var(--ink-secondary)]">
                  峰值内存 <strong>{formatMemoryMB(result.memory_peak_kb)}</strong>
                </span>
                <span className="t-sm t-num text-[var(--ink-secondary)]">
                  HTTP 出站 <strong>{result.http_requests}</strong>
                </span>
              </div>

              {result.error && (
                <div className="t-sm rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/5 p-3 text-[var(--danger)] whitespace-pre-wrap break-all">
                  {result.error}
                </div>
              )}

              {result.stream_directive && (
                <div className="space-y-1.5 rounded-xl border border-[var(--accent)]/25 bg-[var(--accent-soft)] p-3">
                  <div className="t-sm flex items-center gap-1.5 font-semibold text-[var(--accent)]">
                    <Radio className="h-4 w-4" />
                    <span>流式转发预览（正式调用将直接流式返回，调试仅展示脱敏请求信息）</span>
                  </div>
                  <pre className="t-sm t-mono max-h-44 overflow-auto rounded-lg bg-[var(--bg-surface)] p-2.5 text-[var(--ink-primary)]">
                    {JSON.stringify(result.stream_directive, null, 2)}
                  </pre>
                </div>
              )}

              {responseHeaders.length > 0 && (
                <div className="space-y-1">
                  <div className="t-sm font-medium text-[var(--ink-primary)]">响应头</div>
                  <div className="overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2.5">
                    <div className="space-y-1">
                      {responseHeaders.map(([k, v]) => (
                        <div key={k} className="t-sm t-mono flex flex-wrap gap-1.5 break-all">
                          <span className="font-semibold text-[var(--ink-secondary)]">{k}:</span>
                          <span className="text-[var(--ink-primary)]">{v}</span>
                        </div>
                      ))}
                    </div>
                  </div>
                </div>
              )}

              <div className="space-y-1">
                <div className="t-sm font-medium text-[var(--ink-primary)]">响应体</div>
                <pre className="t-sm t-mono max-h-56 overflow-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3 text-[var(--ink-primary)] whitespace-pre-wrap break-all">
                  {result.json !== undefined && result.json !== null
                    ? JSON.stringify(result.json, null, 2)
                    : result.body || '（空响应体）'}
                </pre>
              </div>

              <div className="space-y-1">
                <div className="t-sm font-medium text-[var(--ink-primary)]">运行日志 (ctx.log)</div>
                <pre className="t-sm t-mono max-h-44 overflow-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3 text-[var(--ink-secondary)] whitespace-pre-wrap break-all">
                  {result.logs || '（无日志输出）'}
                </pre>
              </div>
            </>
          )}
        </div>
      </div>
    </ModalDialog>
  );
};
