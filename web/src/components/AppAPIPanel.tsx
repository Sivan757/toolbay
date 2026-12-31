import React from 'react';
import { AlertTriangle, Bot, Check, CheckCircle2, Code2, Copy, FileJson, Globe, Layers, Play, Sparkles, Trash2, XCircle, Zap } from 'lucide-react';

import { ConfirmDialog } from './ConfirmDialog';
import { useAppAPIPanelController } from './app-api/useAppAPIPanelController';
import { buildActionDefaultParams } from './app-api/appApiHelpers';
import type { AppAPIPanelProps } from './app-api/appApiHelpers';

export const AppAPIPanel: React.FC<AppAPIPanelProps> = (props) => {
  const ctrl = useAppAPIPanelController(props);
  const [mcpConfigExpanded, setMcpConfigExpanded] = React.useState(false);
  const { slug, toolName, copiedId, specLoading, savedSpec, rawSpec, setRawSpec, specSaving, specClearing, specSaveError, setSpecSaveError, confirmClearSpecOpen, setConfirmClearSpecOpen, selectedActionName, actionInputRaw, setActionInputRaw, invoking, invokeResult, mcpEndpoint, openApiUrl, actionsEndpoint, mcpClientSnippet, copyText, draftParse, runnerActions, selectedAction, handleSelectAction, handleLoadTemplate, handleLoadScriptTemplate, handleSaveSpec, handleConfirmClearSpec, handleInvokeAction, hasUnsavedSpecChanges, savedActionCount } = ctrl;
  const activeSpec = draftParse.spec || savedSpec;
  const scriptActionCount = runnerActions.filter((a) => a.kind === 'script').length;
  const mcpGateway = activeSpec?.mcp_gateway;
  return (
    <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
      <div className="border-b border-[var(--border-hairline)] pb-4">
        <h2 className="t-heading">AI 接口契约</h2>
        <p className="t-body mt-1 text-[var(--ink-secondary)]">
          为{toolName ? `「${toolName}」` : '当前微应用'}提供专属 AI 工具地址与标准接口文档；事件推送与定时提醒可在「消息推送」中统一配置。
        </p>
      </div>

      {/* Section A: Per-App AI 接入卡片 */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 className="t-heading flex items-center gap-2">
              <Bot className="h-4 w-4 text-[var(--accent)]" />
              专属 AI 接入地址
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              复制下方地址到 AI 客户端，即可直接按业务能力读写当前微应用数据。
            </p>
          </div>
          <span
            className={`t-sm t-num rounded-md px-2.5 py-1 font-medium ${
              specLoading
                ? 'bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                : savedActionCount > 0
                  ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                  : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
            }`}
          >
            {specLoading
              ? '正在加载接口定义...'
              : savedActionCount > 0
                ? `已启用 ${savedActionCount} 个业务接口`
                : '尚未自定义业务接口（当前提供通用数据读写）'}
          </span>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-3">
          {[
            {
              id: 'mcp-endpoint',
              label: '专属 AI 接口地址 (MCP)',
              value: mcpEndpoint,
              toast: '已复制专属 AI 接口地址',
            },
            {
              id: 'openapi-url',
              label: '标准接口文档 (OpenAPI 3.1)',
              value: openApiUrl,
              toast: '已复制标准接口文档地址',
            },
            {
              id: 'actions-endpoint',
              label: '接口直接调用地址',
              value: actionsEndpoint,
              toast: '已复制接口直接调用地址',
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

        <div className="mt-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <button
              type="button"
              onClick={() => setMcpConfigExpanded((v) => !v)}
              className="t-sm font-medium text-[var(--ink-primary)] hover:text-[var(--accent)]"
            >
              {mcpConfigExpanded ? '▾ 收起 AI 客户端配置 JSON' : '▸ 查看 / 复制 AI 客户端配置 JSON'}
            </button>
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
          {mcpConfigExpanded && (
            <>
              <pre className="t-sm t-mono mt-2.5 overflow-x-auto rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-3 leading-relaxed text-[var(--ink-primary)]">
                {mcpClientSnippet}
              </pre>
              <p className="t-sm mt-2 text-[var(--ink-muted)]">
                请将 <span className="t-mono">&lt;YOUR_SCOPED_TOKEN&gt;</span> 替换为在工作台「令牌」中心生成的受限访问令牌（建议限定当前应用 <span className="t-mono">{slug}</span> 与最小读写权限）。
              </p>
            </>
          )}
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
              通过声明 CRUD Action 或 <span className="t-mono">kind: &quot;script&quot;</span> 可编程脚本 Action（绑定函数或内联逻辑），并支持 <span className="t-mono">mcp_gateway</span> 聚合远程 Streamable HTTP MCP。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={handleLoadTemplate}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
            >
              <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
              载入任务看板模板
            </button>
            <button
              type="button"
              onClick={handleLoadScriptTemplate}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
            >
              <Zap className="h-3.5 w-3.5 text-[var(--violet)]" />
              载入脚本 / MCP 网关模板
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

        {/* Actions Overview Badges (CRUD vs Script + MCP Gateway) */}
        {(runnerActions.length > 0 || mcpGateway?.enabled) && (
          <div className="mt-4 space-y-2.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            {runnerActions.length > 0 && (
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="t-sm mr-1 font-medium text-[var(--ink-secondary)]">
                  已声明 Action（{runnerActions.length}，其中脚本 {scriptActionCount}）：
                </span>
                {runnerActions.map((act) => {
                  const isScript = act.kind === 'script';
                  const isSelected = act.name === selectedActionName;
                  return (
                    <button
                      key={act.name}
                      type="button"
                      onClick={() => handleSelectAction(act.name)}
                      className={`t-sm inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 transition-colors ${
                        isSelected
                          ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--ink-primary)]'
                          : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:border-[var(--border-strong)]'
                      }`}
                    >
                      <span
                        className={`rounded px-1.5 py-0.2 font-mono font-medium ${
                          isScript
                            ? 'bg-[var(--violet-soft)] text-[var(--violet)]'
                            : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                        }`}
                      >
                        {act.kind}
                      </span>
                      <span className="t-mono font-medium text-[var(--ink-primary)]">{act.name}</span>
                      {isScript && (
                        <span className="text-[var(--ink-muted)]">
                          {act.function ? `→ fn:${act.function}` : '· 内联脚本'}
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
            )}

            {mcpGateway?.enabled && (
              <div className="flex flex-wrap items-center gap-2 border-t border-[var(--border-hairline)] pt-2.5">
                <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--mint-soft)] px-2 py-0.5 font-medium text-[var(--ok)]">
                  <Layers className="h-3.5 w-3.5" />
                  MCP Gateway 聚合已启用
                </span>
                {mcpGateway.list_function && (
                  <span className="t-sm t-mono rounded-md bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]">
                    list: {mcpGateway.list_function}
                  </span>
                )}
                {mcpGateway.call_function && (
                  <span className="t-sm t-mono rounded-md bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)]">
                    call: {mcpGateway.call_function}
                  </span>
                )}
                {(mcpGateway.upstreams || []).map((up) => (
                  <span
                    key={up.name}
                    className={`t-sm t-mono rounded-md border px-2 py-0.5 ${
                      up.enabled === false
                        ? 'border-[var(--border-hairline)] bg-[var(--bg-subtle)] text-[var(--ink-muted)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-primary)]'
                    }`}
                  >
                    {up.name} → conn:{up.connection}
                    {up.prefix ? ` (${up.prefix}*)` : ''}
                  </span>
                ))}
              </div>
            )}
          </div>
        )}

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
                <span
                  className={`t-sm t-mono rounded-md px-2 py-0.5 font-medium ${
                    selectedAction.kind === 'script'
                      ? 'bg-[var(--violet-soft)] text-[var(--violet)]'
                      : 'bg-[var(--bg-surface)] text-[var(--ink-secondary)]'
                  }`}
                >
                  {selectedAction.kind}
                  {selectedAction.kind === 'script'
                    ? selectedAction.function
                      ? ` · fn:${selectedAction.function}`
                      : ' · 内联脚本'
                    : selectedAction.table
                      ? ` · ${selectedAction.table}`
                      : ''}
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
                      {selectedAction.kind === 'script' && (
                        <>
                          <span className="t-sm inline-flex items-center gap-1 rounded bg-[var(--violet-soft)] px-2 py-0.5 font-medium text-[var(--violet)]">
                            <Zap className="h-3.5 w-3.5" />
                            {selectedAction.function
                              ? `绑定函数：${selectedAction.function}`
                              : '内联函数脚本'}
                          </span>
                          <span
                            className={`t-sm rounded px-2 py-0.5 font-medium ${
                              selectedAction.read_only
                                ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                                : 'bg-[var(--amber-soft)] text-[var(--warn)]'
                            }`}
                          >
                            {selectedAction.read_only ? '只读 (data:read)' : '可写 (data:write)'}
                          </span>
                          {selectedAction.allowed_hosts && selectedAction.allowed_hosts.length > 0 && (
                            <span className="t-sm t-mono inline-flex items-center gap-1 rounded bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                              <Globe className="h-3.5 w-3.5 text-[var(--accent)]" />
                              {selectedAction.allowed_hosts.join(', ')}
                            </span>
                          )}
                        </>
                      )}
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
                    POST /api/v2/apps/{slug}/actions/{selectedActionName}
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

      {(props.onOpenFunctions || props.onOpenNotifications) && (
        <section className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-6 py-4">
          <div>
            <h3 className="t-heading">请求函数与事件推送联动</h3>
            <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
              可先在「请求函数」中编写并调试业务逻辑，再通过 <span className="t-mono">kind: &quot;script&quot;</span> 暴露为 MCP / OpenAPI Action。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {props.onOpenFunctions && (
              <button
                type="button"
                onClick={props.onOpenFunctions}
                className="t-sm shrink-0 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--bg-subtle)]"
              >
                前往请求函数 (/_fn)
              </button>
            )}
            {props.onOpenNotifications && (
              <button
                type="button"
                onClick={props.onOpenNotifications}
                className="t-sm shrink-0 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--bg-subtle)]"
              >
                前往消息推送与提醒
              </button>
            )}
          </div>
        </section>
      )}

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
    </div>
  );
};
