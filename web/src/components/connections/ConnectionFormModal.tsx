import React from 'react';
import { ChevronDown, ChevronRight, Eye, EyeOff, HelpCircle, Loader2, Plus, X } from 'lucide-react';
import { ModalDialog } from '../ModalDialog';
import type { ConnectionProviderType, ConnectionScope } from '../../types';
import {
  isRuntimeConnectorType,
  type ConnectionsPanelController,
} from './useConnectionsPanelController';

export const ConnectionFormModal: React.FC<{ ctrl: ConnectionsPanelController }> = ({ ctrl }) => {
  const {
    mode,
    isAdmin,
    modalOpen,
    setModalOpen,
    editing,
    form,
    setForm,
    showSecret,
    setShowSecret,
    feishuHelpOpen,
    setFeishuHelpOpen,
    saving,
    formError,
    manageableWorkspaces,
    handleSubmit,
  } = ctrl;

  const isRuntimeType = isRuntimeConnectorType(form.provider_type);
  const existingHasSecret = Boolean(
    editing?.config_preview?.has_secret || editing?.config_preview?.has_api_key
  );

  const renderCustomHeadersSection = () => (
    <div>
      <div className="mb-1.5 flex items-center justify-between">
        <label className="t-sm font-medium text-[var(--ink-primary)]">
          附加自定义请求头（可选）
        </label>
        <button
          type="button"
          onClick={() =>
            setForm((prev) => ({
              ...prev,
              custom_headers: [...prev.custom_headers, { key: '', value: '' }],
            }))
          }
          className="t-sm inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
        >
          <Plus className="h-3.5 w-3.5" />
          添加请求头
        </button>
      </div>
      {form.custom_headers.length > 0 && (
        <div className="space-y-2">
          {form.custom_headers.map((row, idx) => (
            <div key={idx} className="grid grid-cols-[1fr_1fr_auto] gap-2">
              <input
                value={row.key}
                onChange={(e) =>
                  setForm((prev) => ({
                    ...prev,
                    custom_headers: prev.custom_headers.map((r, i) =>
                      i === idx ? { ...r, key: e.target.value } : r
                    ),
                  }))
                }
                placeholder="Header 名"
                className="t-sm t-mono rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
              />
              <input
                value={row.value}
                onChange={(e) =>
                  setForm((prev) => ({
                    ...prev,
                    custom_headers: prev.custom_headers.map((r, i) =>
                      i === idx ? { ...r, value: e.target.value } : r
                    ),
                  }))
                }
                placeholder="Header 值"
                className="t-sm t-mono rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5"
              />
              <button
                type="button"
                onClick={() =>
                  setForm((prev) => ({
                    ...prev,
                    custom_headers: prev.custom_headers.filter((_, i) => i !== idx),
                  }))
                }
                aria-label="移除请求头"
                className="rounded-lg px-2 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--danger)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );

  const renderSecretToggleButton = () => (
    <button
      type="button"
      onClick={() => setShowSecret((v) => !v)}
      aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
      className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
    >
      {showSecret ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
    </button>
  );

  return (
    <ModalDialog
      open={modalOpen}
      onClose={() => setModalOpen(false)}
      lightDismiss={false}
      preventClose={saving}
      ariaLabelledBy="conn-form-modal-title"
      className="w-full max-w-xl"
    >
      <form onSubmit={handleSubmit} className="min-h-0 flex-1 overflow-y-auto p-5 sm:p-6">
        <div className="flex items-start justify-between gap-3 border-b border-[var(--border-hairline)] pb-4">
          <div>
            <h3 id="conn-form-modal-title" className="t-heading">
              {editing ? `编辑连接：${editing.name}` : '新建外部连接或通知通道'}
            </h3>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              凭据将加密保存，调用时由平台自动注入鉴权头，脚本与前端均不可见明文密钥。
            </p>
          </div>
          <button
            type="button"
            disabled={saving}
            onClick={() => setModalOpen(false)}
            aria-label="关闭"
            className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-4 space-y-4">
          {!editing && (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  连接类型
                </label>
                <select
                  value={form.provider_type}
                  onChange={(e) => {
                    const next = e.target.value as ConnectionProviderType;
                    setForm((prev) => ({ ...prev, provider_type: next }));
                    if (next === 'feishu_webhook') setFeishuHelpOpen(true);
                  }}
                  className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                >
                  <optgroup label="外部服务连接器（供应用与工具网关安全调用）">
                    <option value="llm_provider">大模型网关</option>
                    <option value="upstream_mcp">远程工具服务（MCP）</option>
                    <option value="external_http">外部 HTTP 服务</option>
                  </optgroup>
                  <optgroup label="消息通知推送通道">
                    <option value="feishu_webhook">飞书群自定义机器人</option>
                    <option value="generic_webhook">通用 Webhook</option>
                    <option value="feishu_app_bot" disabled>
                      飞书自建应用机器人（即将支持）
                    </option>
                  </optgroup>
                </select>
              </div>

              {mode === 'console' ? (
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    共享作用域
                  </label>
                  <select
                    value={form.scope}
                    onChange={(e) =>
                      setForm((prev) => ({
                        ...prev,
                        scope: e.target.value as ConnectionScope,
                      }))
                    }
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  >
                    <option value="user">个人通道（仅本人可用）</option>
                    {manageableWorkspaces.length > 0 && (
                      <option value="workspace">工作空间通道（空间内开发者共用）</option>
                    )}
                    {isAdmin && <option value="platform">平台共享通道（全站可用）</option>}
                  </select>
                </div>
              ) : (
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    作用域
                  </label>
                  <input
                    disabled
                    value="平台共享通道"
                    className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-3 py-2 text-[var(--ink-secondary)]"
                  />
                </div>
              )}
            </div>
          )}

          {!editing && mode === 'console' && form.scope === 'workspace' && (
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                所属工作空间
              </label>
              <select
                required
                value={form.workspace_id}
                onChange={(e) =>
                  setForm((prev) => ({ ...prev, workspace_id: e.target.value }))
                }
                className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
              >
                {manageableWorkspaces.map((ws) => (
                  <option key={ws.id} value={ws.id}>
                    {ws.name} ({ws.slug})
                  </option>
                ))}
              </select>
            </div>
          )}

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                连接名称{isRuntimeType ? '（供 ctx.conn(name) 引用）' : ''}
              </label>
              <input
                required
                value={form.name}
                onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                placeholder={
                  form.provider_type === 'llm_provider'
                    ? '例如：corp-llm'
                    : form.provider_type === 'upstream_mcp'
                      ? '例如：corp-jira-mcp'
                      : form.provider_type === 'external_http'
                        ? '例如：corp-erp-api'
                        : '例如：团队提醒机器人'
                }
                className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
              />
            </div>
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                用途备注（可选）
              </label>
              <input
                value={form.description}
                onChange={(e) => setForm((prev) => ({ ...prev, description: e.target.value }))}
                placeholder="例如：企业统一大模型代理 / 内部工单接口"
                className="t-sm w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
              />
            </div>
          </div>

          {/* LLM Provider Config */}
          {form.provider_type === 'llm_provider' && (
            <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  模型网关 Base URL
                </label>
                <input
                  required={!editing}
                  value={form.llm_base_url}
                  onChange={(e) => setForm((prev) => ({ ...prev, llm_base_url: e.target.value }))}
                  placeholder={
                    editing
                      ? '留空保留原 Base URL，填写新地址将覆盖'
                      : 'https://api.openai.com/v1 或企业网关地址'
                  }
                  spellCheck={false}
                  className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    接口协议 (protocol)
                  </label>
                  <select
                    value={form.llm_protocol}
                    onChange={(e) =>
                      setForm((prev) => ({
                        ...prev,
                        llm_protocol: e.target.value as 'openai_compatible' | 'anthropic',
                      }))
                    }
                    className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  >
                    <option value="openai_compatible">OpenAI 兼容 (openai_compatible)</option>
                    <option value="anthropic">Anthropic Messages (anthropic)</option>
                  </select>
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    默认模型（可选）
                  </label>
                  <input
                    value={form.llm_default_model}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, llm_default_model: e.target.value }))
                    }
                    placeholder="例如：gpt-4o-mini / claude-sonnet-4"
                    className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  API Key（加密存储）
                </label>
                <div className="relative">
                  <input
                    type={showSecret ? 'text' : 'password'}
                    required={!editing}
                    value={form.llm_api_key}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, llm_api_key: e.target.value }))
                    }
                    placeholder={editing ? '已加密保存（留空保持不变）' : 'sk-...'}
                    autoComplete="new-password"
                    className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                  {renderSecretToggleButton()}
                </div>
              </div>

              {renderCustomHeadersSection()}
            </div>
          )}

          {/* Upstream MCP Config */}
          {form.provider_type === 'upstream_mcp' && (
            <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  远程 Streamable HTTP MCP Endpoint URL
                </label>
                <input
                  required={!editing}
                  value={form.mcp_endpoint_url}
                  onChange={(e) =>
                    setForm((prev) => ({ ...prev, mcp_endpoint_url: e.target.value }))
                  }
                  placeholder={
                    editing
                      ? '留空保留原 Endpoint URL'
                      : 'https://mcp.corp.example.com/mcp'
                  }
                  spellCheck={false}
                  className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  认证方式 (auth_type)
                </label>
                <select
                  value={form.mcp_auth_type}
                  onChange={(e) =>
                    setForm((prev) => ({
                      ...prev,
                      mcp_auth_type: e.target.value as 'none' | 'bearer' | 'header',
                    }))
                  }
                  className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                >
                  <option value="bearer">Bearer Token (Authorization: Bearer ...)</option>
                  <option value="header">自定义认证请求头 (Header)</option>
                  <option value="none">无认证 (none)</option>
                </select>
              </div>

              {form.mcp_auth_type === 'bearer' && (
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    Bearer Token（加密存储）
                  </label>
                  <div className="relative">
                    <input
                      type={showSecret ? 'text' : 'password'}
                      value={form.mcp_bearer_token}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, mcp_bearer_token: e.target.value }))
                      }
                      placeholder={editing ? '留空保持原 Token 不变' : '输入上游 MCP Bearer Token'}
                      autoComplete="new-password"
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                    {renderSecretToggleButton()}
                  </div>
                </div>
              )}

              {form.mcp_auth_type === 'header' && (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      认证 Header 名称
                    </label>
                    <input
                      value={form.mcp_auth_header_name}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, mcp_auth_header_name: e.target.value }))
                      }
                      placeholder={editing ? '留空保持原 Header 名称' : 'X-API-Key'}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      认证 Header 值（加密）
                    </label>
                    <div className="relative">
                      <input
                        type={showSecret ? 'text' : 'password'}
                        value={form.mcp_auth_header_value}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, mcp_auth_header_value: e.target.value }))
                        }
                        placeholder={editing ? '留空保持不变' : '密钥值'}
                        autoComplete="new-password"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                      {renderSecretToggleButton()}
                    </div>
                  </div>
                </div>
              )}

              {renderCustomHeadersSection()}
            </div>
          )}

          {/* External HTTP Config */}
          {form.provider_type === 'external_http' && (
            <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  外部服务 Base URL
                </label>
                <input
                  required={!editing}
                  value={form.http_base_url}
                  onChange={(e) => setForm((prev) => ({ ...prev, http_base_url: e.target.value }))}
                  placeholder={
                    editing ? '留空保留原 Base URL' : 'https://erp.corp.example.com/api'
                  }
                  spellCheck={false}
                  className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  认证方式 (auth_type)
                </label>
                <select
                  value={form.http_auth_type}
                  onChange={(e) =>
                    setForm((prev) => ({
                      ...prev,
                      http_auth_type: e.target.value as 'none' | 'bearer' | 'header' | 'basic',
                    }))
                  }
                  className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                >
                  <option value="bearer">Bearer Token</option>
                  <option value="header">自定义认证请求头 (Header)</option>
                  <option value="basic">HTTP Basic Auth (用户名/密码)</option>
                  <option value="none">无认证 (none)</option>
                </select>
              </div>

              {form.http_auth_type === 'bearer' && (
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                    Bearer Token（加密存储）
                  </label>
                  <div className="relative">
                    <input
                      type={showSecret ? 'text' : 'password'}
                      value={form.http_bearer_token}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, http_bearer_token: e.target.value }))
                      }
                      placeholder={editing ? '留空保持不变' : '输入访问令牌'}
                      autoComplete="new-password"
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                    {renderSecretToggleButton()}
                  </div>
                </div>
              )}

              {form.http_auth_type === 'header' && (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      认证 Header 名称
                    </label>
                    <input
                      value={form.http_auth_header_name}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, http_auth_header_name: e.target.value }))
                      }
                      placeholder={editing ? '留空保持原 Header 名称' : 'X-API-Key'}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      认证 Header 值（加密）
                    </label>
                    <div className="relative">
                      <input
                        type={showSecret ? 'text' : 'password'}
                        value={form.http_auth_header_value}
                        onChange={(e) =>
                          setForm((prev) => ({
                            ...prev,
                            http_auth_header_value: e.target.value,
                          }))
                        }
                        placeholder={editing ? '留空保持不变' : '密钥值'}
                        autoComplete="new-password"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                      {renderSecretToggleButton()}
                    </div>
                  </div>
                </div>
              )}

              {form.http_auth_type === 'basic' && (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      用户名 (username)
                    </label>
                    <input
                      value={form.http_username}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, http_username: e.target.value }))
                      }
                      placeholder={editing ? '留空保持不变' : 'service_account'}
                      className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                      密码 (password，加密)
                    </label>
                    <div className="relative">
                      <input
                        type={showSecret ? 'text' : 'password'}
                        value={form.http_password}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, http_password: e.target.value }))
                        }
                        placeholder={editing ? '留空保持不变' : '输入密码或 Token'}
                        autoComplete="new-password"
                        className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                      />
                      {renderSecretToggleButton()}
                    </div>
                  </div>
                </div>
              )}

              {renderCustomHeadersSection()}
            </div>
          )}

          {/* Feishu Webhook */}
          {form.provider_type === 'feishu_webhook' && (
            <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  飞书机器人 Webhook 地址
                </label>
                <input
                  required={!editing}
                  value={form.webhook_url}
                  onChange={(e) => setForm((prev) => ({ ...prev, webhook_url: e.target.value }))}
                  placeholder={
                    editing
                      ? '留空保留原 Webhook 地址，填写新地址将覆盖'
                      : 'https://open.feishu.cn/open-apis/bot/v2/hook/...'
                  }
                  spellCheck={false}
                  className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  签名校验密钥（可选，推荐开启）
                </label>
                <div className="relative">
                  <input
                    type={showSecret ? 'text' : 'password'}
                    value={form.sign_secret}
                    onChange={(e) => setForm((prev) => ({ ...prev, sign_secret: e.target.value }))}
                    placeholder={
                      editing
                        ? '留空保持原签名密钥不变'
                        : '在飞书群机器人安全设置中开启「签名校验」后复制'
                    }
                    autoComplete="new-password"
                    className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                  {renderSecretToggleButton()}
                </div>
              </div>

              <div className="border-t border-[var(--border-hairline)] pt-2.5">
                <button
                  type="button"
                  onClick={() => setFeishuHelpOpen((v) => !v)}
                  className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--accent)]"
                >
                  <HelpCircle className="h-4 w-4" />
                  <span>如何获取飞书群机器人 Webhook？</span>
                  {feishuHelpOpen ? (
                    <ChevronDown className="h-3.5 w-3.5" />
                  ) : (
                    <ChevronRight className="h-3.5 w-3.5" />
                  )}
                </button>
                {feishuHelpOpen && (
                  <ol className="t-sm mt-2 list-decimal space-y-1 pl-5 text-[var(--ink-secondary)]">
                    <li>打开目标飞书群 → 右上角「设置」→「群机器人」→「添加机器人」→ 选择「自定义机器人」。</li>
                    <li>
                      复制生成的{' '}
                      <span className="t-mono">
                        https://open.feishu.cn/open-apis/bot/v2/hook/...
                      </span>{' '}
                      地址粘贴到上方。
                    </li>
                    <li>（推荐）开启「签名校验」并复制密钥填入，即可支持卡片消息、直达按钮与 @所有人。</li>
                  </ol>
                )}
              </div>
            </div>
          )}

          {/* Generic Webhook */}
          {form.provider_type === 'generic_webhook' && (
            <div className="space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  目标 Webhook URL
                </label>
                <input
                  required={!editing}
                  value={form.generic_url}
                  onChange={(e) => setForm((prev) => ({ ...prev, generic_url: e.target.value }))}
                  placeholder={
                    editing ? '留空保留原目标地址' : 'https://hooks.example.com/toolbay-notify'
                  }
                  spellCheck={false}
                  className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                />
                <p className="t-sm mt-1 text-[var(--ink-muted)]">
                  仅支持公网地址，不支持内网地址或自动跳转
                </p>
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  HMAC 签名密钥（可选）
                </label>
                <div className="relative">
                  <input
                    type={showSecret ? 'text' : 'password'}
                    value={form.generic_secret}
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, generic_secret: e.target.value }))
                    }
                    placeholder={
                      editing
                        ? '留空保持原签名密钥不变'
                        : '填写后将附带 X-ToolBay-Signature: sha256=... 请求头'
                    }
                    autoComplete="new-password"
                    className="t-sm t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-3 pr-9 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                  />
                  {renderSecretToggleButton()}
                </div>
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-primary)]">
                  消息格式
                </label>
                <select
                  value={form.generic_payload_mode}
                  onChange={(e) =>
                    setForm((prev) => ({
                      ...prev,
                      generic_payload_mode: e.target.value as 'rendered' | 'raw_event',
                    }))
                  }
                  className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                >
                  <option value="rendered">标题与正文 JSON</option>
                  <option value="raw_event">原始事件 JSON</option>
                </select>
              </div>

              {renderCustomHeadersSection()}
            </div>
          )}

          <div className="space-y-2.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3.5">
            <div className="flex items-center justify-between gap-3">
              <span className="t-sm font-medium text-[var(--ink-primary)]">创建/保存后立即启用此连接</span>
              <button
                type="button"
                role="switch"
                aria-checked={form.enabled}
                aria-label="创建/保存后立即启用此连接"
                onClick={() => setForm((prev) => ({ ...prev, enabled: !prev.enabled }))}
                className="tb-switch"
              >
                <span className="tb-switch-thumb" />
              </button>
            </div>

            {editing && isRuntimeType && existingHasSecret && (
              <div className="flex items-center justify-between gap-3 border-t border-[var(--border-hairline)] pt-2.5">
                <span className="t-sm font-medium text-[var(--danger)]">清除已保存的认证密钥</span>
                <button
                  type="button"
                  role="switch"
                  aria-checked={form.clear_secret}
                  aria-label="清除已保存的认证密钥"
                  onClick={() =>
                    setForm((prev) => ({ ...prev, clear_secret: !prev.clear_secret }))
                  }
                  className="tb-switch"
                >
                  <span className="tb-switch-thumb" />
                </button>
              </div>
            )}
          </div>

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
            <span>{saving ? '保存中...' : editing ? '保存修改' : '创建连接'}</span>
          </button>
        </div>
      </form>
    </ModalDialog>
  );
};
