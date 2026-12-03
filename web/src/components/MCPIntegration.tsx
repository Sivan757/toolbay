import React, { useEffect, useState } from 'react';
import { Bot, Check, Copy, Key, Plus, Trash2 } from 'lucide-react';
import { api } from '../api';
import type { APITokenItem } from '../types';

export const MCPIntegration: React.FC<{ isAdmin: boolean; onNeedLogin: () => void }> = ({
  isAdmin,
  onNeedLogin,
}) => {
  const [tokens, setTokens] = useState<APITokenItem[]>([]);
  const [name, setName] = useState('');
  const [newRawToken, setNewRawToken] = useState('');
  const [copiedId, setCopiedId] = useState('');

  const loadTokens = async () => {
    if (!isAdmin) return;
    try {
      const res = await api.listTokens();
      setTokens(res.items);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    loadTokens();
  }, [isAdmin]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    const res = await api.createToken(name.trim());
    setNewRawToken(res.raw_token);
    setName('');
    loadTokens();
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
1. 必须纯单 HTML 文件（内联 CSS 和 Vanilla JS），禁止引用任何外部公网 CDN（如 unpkg / cdnjs / tailwindcss cdn），确保内网零外网可运行。
2. ToolBay 沙箱会自动注入 window.ToolBay SDK，可直接调用：
   - await ToolBay.kv.get(key) / set(key, value) / del(key)
   - await ToolBay.table('表名').list() / add(obj) / update(id, patch) / remove(id)
   - ToolBay.table('表名').exportUrl('csv')
3. 写好 HTML 后，可直接调用 MCP 工具 toolbay_publish_html 一键发布到 ToolBay。`;

  const copyText = (id: string, text: string) => {
    navigator.clipboard.writeText(text);
    setCopiedId(id);
    setTimeout(() => setCopiedId(''), 1800);
  };

  return (
    <div className="space-y-6">
      <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
        <div className="flex items-start justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="rounded-xl bg-blue-50 p-2.5 text-blue-600">
              <Bot className="h-6 w-6" />
            </div>
            <div>
              <h2 className="text-base font-bold text-slate-900">AI Agent / MCP 一键发布接入</h2>
              <p className="text-xs text-slate-500 mt-0.5">
                在 Cursor、Claude Code、DSH 等客户端接入后，AI 写完 HTML 小工具即可直接推送新版本并读写线上数据
              </p>
            </div>
          </div>
        </div>

        <div className="mt-5 grid grid-cols-1 gap-5 lg:grid-cols-2">
          <div>
            <div className="mb-2 flex items-center justify-between">
              <span className="text-xs font-semibold text-slate-700">MCP 客户端配置 (Streamable HTTP)</span>
              <button
                onClick={() => copyText('mcp', mcpSnippet)}
                className="inline-flex items-center gap-1 text-xs font-medium text-blue-600 hover:underline"
              >
                {copiedId === 'mcp' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                {copiedId === 'mcp' ? '已复制' : '复制配置'}
              </button>
            </div>
            <pre className="overflow-x-auto rounded-xl bg-slate-950 p-4 font-mono text-xs text-slate-100">
              {mcpSnippet}
            </pre>
          </div>

          <div>
            <div className="mb-2 flex items-center justify-between">
              <span className="text-xs font-semibold text-slate-700">给 AI 的 SDK 开发规范提示词</span>
              <button
                onClick={() => copyText('sdk', sdkPrompt)}
                className="inline-flex items-center gap-1 text-xs font-medium text-blue-600 hover:underline"
              >
                {copiedId === 'sdk' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                {copiedId === 'sdk' ? '已复制' : '复制提示词'}
              </button>
            </div>
            <pre className="overflow-x-auto whitespace-pre-wrap rounded-xl bg-slate-950 p-4 font-mono text-xs text-emerald-200">
              {sdkPrompt}
            </pre>
          </div>
        </div>
      </div>

      {/* Token management */}
      <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
        <div className="flex items-center gap-2 mb-4">
          <Key className="h-4 w-4 text-slate-600" />
          <h3 className="text-sm font-bold text-slate-900">API / MCP Token 管理</h3>
        </div>

        {!isAdmin ? (
          <div className="rounded-xl bg-slate-50 p-4 text-xs text-slate-600 flex items-center justify-between">
            <span>请先登录管理员账号以签发或吊销 MCP Token。</span>
            <button onClick={onNeedLogin} className="rounded-lg bg-slate-900 px-3 py-1.5 text-white font-medium">
              管理员登录
            </button>
          </div>
        ) : (
          <div className="space-y-4">
            <form onSubmit={handleCreate} className="flex flex-wrap gap-2">
              <input
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Token 名称（如：cursor-dev）"
                className="flex-1 min-w-[220px] rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <button
                type="submit"
                className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800"
              >
                <Plus className="h-4 w-4" /> 生成 Token
              </button>
            </form>

            {newRawToken && (
              <div className="rounded-xl border border-emerald-200 bg-emerald-50 p-3 text-xs text-emerald-900">
                <div className="font-semibold">新 Token 已生成（仅展示这一次，请立即复制保存）：</div>
                <div className="mt-1.5 flex items-center justify-between gap-2 rounded-lg bg-white px-3 py-2 font-mono">
                  <span className="break-all">{newRawToken}</span>
                  <button
                    onClick={() => copyText('raw', newRawToken)}
                    className="shrink-0 text-blue-600 font-sans font-medium"
                  >
                    {copiedId === 'raw' ? '已复制' : '复制'}
                  </button>
                </div>
              </div>
            )}

            <div className="divide-y divide-slate-100">
              {tokens.length === 0 ? (
                <p className="py-4 text-xs text-slate-400">暂无 API Token</p>
              ) : (
                tokens.map((t) => (
                  <div key={t.id} className="flex items-center justify-between py-2.5 text-xs">
                    <div>
                      <span className="font-semibold text-slate-900">{t.name}</span>
                      <span className="ml-2 font-mono text-slate-500">{t.token_prefix}</span>
                      <span className="ml-3 text-slate-400">
                        最近使用：{t.last_used_at || '尚未使用'}
                      </span>
                    </div>
                    <button
                      onClick={async () => {
                        await api.deleteToken(t.id);
                        loadTokens();
                      }}
                      className="inline-flex items-center gap-1 text-red-600 hover:underline"
                    >
                      <Trash2 className="h-3.5 w-3.5" /> 吊销
                    </button>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
