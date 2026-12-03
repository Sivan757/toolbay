import React, { useEffect, useState } from 'react';
import { Check, Copy, Plus, Trash2 } from 'lucide-react';
import { api } from '../api';
import { ConfirmDialog } from './ConfirmDialog';
import { BlurText } from './motion';
import { useToast } from './Toast';
import type { APITokenItem } from '../types';

export const MCPView: React.FC<{ isLoggedIn: boolean; onNeedLogin: () => void }> = ({
  isLoggedIn,
  onNeedLogin,
}) => {
  const { notify } = useToast();
  const [tokens, setTokens] = useState<APITokenItem[]>([]);
  const [name, setName] = useState('');
  const [newRawToken, setNewRawToken] = useState('');
  const [copiedId, setCopiedId] = useState('');
  const [revokeTarget, setRevokeTarget] = useState<APITokenItem | null>(null);

  const loadTokens = async () => {
    if (!isLoggedIn) return;
    try {
      const res = await api.listTokens();
      setTokens(res.items);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void loadTokens();
  }, [isLoggedIn]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    try {
      const res = await api.createToken(name.trim());
      setNewRawToken(res.raw_token);
      setName('');
      notify('已生成新的 MCP 访问令牌', 'success');
      await loadTokens();
    } catch (err) {
      notify(err instanceof Error ? err.message : '生成失败', 'error');
    }
  };

  const mcpEndpoint = `${window.location.origin}/mcp`;
  const mcpSnippet = JSON.stringify(
    {
      mcpServers: {
        toolbay: {
          type: 'http',
          url: mcpEndpoint,
          headers: {
            Authorization: `Bearer ${newRawToken || 'tb_your_token_here'}`,
          },
        },
      },
    },
    null,
    2
  );

  const sdkPrompt = `当为公司内部生成单页 HTML 小工具时，请遵守以下规范：
1. 使用纯单 HTML 文件（内联 CSS 与 Vanilla JS），不引入外部 CDN，保证内网环境可直接打开。
2. 沙箱会自动注入 window.ToolBay SDK，可直接调用：
   - await ToolBay.kv.get(key) / set(key, value) / del(key)
   - await ToolBay.table('表名').list() / add(obj) / update(id, patch) / remove(id)
   - ToolBay.table('表名').exportUrl('csv')
3. 编写完成后，直接调用 MCP 工具 toolbay_publish_html 发布到 ToolBay。`;

  const copyText = async (id: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      notify('已复制到剪贴板', 'success');
      window.setTimeout(() => setCopiedId(''), 1800);
    } catch {
      notify('复制失败', 'error');
    }
  };

  return (
    <div className="mx-auto max-w-5xl space-y-8 px-4 py-10 sm:px-6">
      <div>
        <BlurText text="AI 与 MCP 自动化接入" as="h1" className="t-display" />
        <p className="t-body mt-2 max-w-2xl text-[var(--ink-secondary)]">
          将 ToolBay 接入 Cursor、Claude Code 或内部 Agent 后，AI 写完 HTML 工具即可一键发布为新版本，并自动读写线上数据表。
        </p>
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="t-heading">MCP 客户端配置</h2>
            <button
              type="button"
              onClick={() => void copyText('mcp', mcpSnippet)}
              className="t-sm inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
            >
              {copiedId === 'mcp' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              {copiedId === 'mcp' ? '已复制' : '复制配置'}
            </button>
          </div>
          <pre className="t-sm t-mono overflow-x-auto rounded-xl bg-[#191918] p-4 text-[#F4F4F1]">
            {mcpSnippet}
          </pre>
        </section>

        <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="t-heading">给 AI 的开发规范提示词</h2>
            <button
              type="button"
              onClick={() => void copyText('sdk', sdkPrompt)}
              className="t-sm inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
            >
              {copiedId === 'sdk' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              {copiedId === 'sdk' ? '已复制' : '复制提示词'}
            </button>
          </div>
          <pre className="t-sm t-mono overflow-x-auto whitespace-pre-wrap rounded-xl bg-[#191918] p-4 text-[#E6E6E1]">
            {sdkPrompt}
          </pre>
        </section>
      </div>

      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h2 className="t-heading">个人访问令牌</h2>
          <span className="t-sm text-[var(--ink-muted)]">
            令牌仅拥有你名下工具的发布、版本与数据权限
          </span>
        </div>

        {!isLoggedIn ? (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl bg-[var(--bg-canvas)] p-4">
            <span className="t-body text-[var(--ink-secondary)]">
              登录或注册账号后，即可创建个人 MCP 访问令牌。
            </span>
            <button
              type="button"
              onClick={onNeedLogin}
              className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
            >
              登录 / 注册
            </button>
          </div>
        ) : (
          <div className="mt-4 space-y-4">
            <form onSubmit={handleCreate} className="flex flex-wrap gap-2.5">
              <input
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="令牌备注名称（如：cursor-dev）"
                className="t-body min-w-[220px] flex-1 rounded-lg border border-[var(--border-hairline)] px-3 py-2"
              />
              <button
                type="submit"
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
              >
                <Plus className="h-4 w-4" /> 生成令牌
              </button>
            </form>

            {newRawToken && (
              <div className="rounded-xl border border-[var(--ok)]/30 bg-[var(--ok)]/5 p-4">
                <div className="t-sm font-medium text-[var(--ok)]">
                  令牌已生成（仅显示这一次，请立即保存）：
                </div>
                <div className="mt-2 flex items-center justify-between gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2">
                  <span className="t-sm t-mono break-all text-[var(--ink-primary)]">
                    {newRawToken}
                  </span>
                  <button
                    type="button"
                    onClick={() => void copyText('raw', newRawToken)}
                    className="t-sm shrink-0 font-medium text-[var(--accent)] hover:underline"
                  >
                    复制
                  </button>
                </div>
              </div>
            )}

            <div className="divide-y divide-[var(--border-hairline)]">
              {tokens.length === 0 ? (
                <p className="t-body py-4 text-[var(--ink-muted)]">尚无已签发的访问令牌</p>
              ) : (
                tokens.map((t) => (
                  <div
                    key={t.id}
                    className="flex flex-wrap items-center justify-between gap-3 py-3"
                  >
                    <div className="t-body flex flex-wrap items-center gap-3">
                      <span className="font-medium text-[var(--ink-primary)]">{t.name}</span>
                      <span className="t-sm t-mono text-[var(--ink-muted)]">{t.token_prefix}</span>
                      <span className="t-sm t-num text-[var(--ink-muted)]">
                        最近使用：{t.last_used_at || '尚未使用'}
                      </span>
                    </div>
                    <button
                      type="button"
                      onClick={() => setRevokeTarget(t)}
                      className="t-sm inline-flex items-center gap-1 font-medium text-[var(--danger)] hover:underline"
                    >
                      <Trash2 className="h-3.5 w-3.5" /> 吊销
                    </button>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </section>

      <ConfirmDialog
        open={Boolean(revokeTarget)}
        title={`吊销令牌「${revokeTarget?.name || ''}」`}
        description="吊销后使用该令牌的 MCP 客户端将立即失去访问权限，确定继续吗？"
        confirmLabel="确认吊销"
        danger
        onCancel={() => setRevokeTarget(null)}
        onConfirm={async () => {
          if (!revokeTarget) return;
          await api.deleteToken(revokeTarget.id);
          notify('令牌已吊销', 'success');
          setRevokeTarget(null);
          await loadTokens();
        }}
      />
    </div>
  );
};
