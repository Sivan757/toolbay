import React, { useEffect, useState } from 'react';
import {
  Check,
  ChevronDown,
  Copy,
  Download,
  ExternalLink,
  KeyRound,
  Plus,
  Terminal,
  Trash2,
} from 'lucide-react';
import { api } from '../api';
import { ConfirmDialog } from './ConfirmDialog';
import { BlurText } from './motion';
import { useToast } from './Toast';
import type { APITokenItem, ToolItem } from '../types';

const TOKEN_SCOPE_OPTIONS = [
  { value: 'deploy', label: 'deploy（发布与版本）' },
  { value: 'read', label: 'read（读取应用）' },
  { value: 'data:read', label: 'data:read（读取数据）' },
  { value: 'data:write', label: 'data:write（写入数据）' },
  { value: 'analytics:read', label: 'analytics:read（读取分析）' },
] as const;

export const MCPView: React.FC<{ isLoggedIn: boolean; onNeedLogin: () => void }> = ({
  isLoggedIn,
  onNeedLogin,
}) => {
  const { notify } = useToast();
  const [skillMarkdown, setSkillMarkdown] = useState('');
  const [skillLoading, setSkillLoading] = useState(true);
  const [tokens, setTokens] = useState<APITokenItem[]>([]);
  const [myTools, setMyTools] = useState<ToolItem[]>([]);
  const [devicesOpen, setDevicesOpen] = useState(true);
  const [tokenName, setTokenName] = useState('');
  const [tokenSlug, setTokenSlug] = useState('');
  const [selectedScopes, setSelectedScopes] = useState<string[]>([]);
  const [creatingToken, setCreatingToken] = useState(false);
  const [createdRawToken, setCreatedRawToken] = useState('');
  const [copiedId, setCopiedId] = useState('');
  const [revokeTarget, setRevokeTarget] = useState<APITokenItem | null>(null);

  const origin = window.location.origin;
  const cliInstallUrl = `${origin}/downloads/toolbay-cli.tgz`;
  const skillUrl = `${origin}/skills/toolbay/SKILL.md`;
  const cliCommand = `npm install -g ${cliInstallUrl} && toolbay login --server ${origin} && toolbay skill install --agent all`;
  const oneSentencePrompt = `请帮我接入 兔贝 ToolBay（${origin}）：先运行 npm install -g ${cliInstallUrl} 安装 CLI，再执行 toolbay login --server ${origin} 引导我完成 OAuth2 浏览器授权，并下载 ${skillUrl} 安装为本地 toolbay skill。`;

  useEffect(() => {
    let active = true;
    setSkillLoading(true);
    api
      .getSkillMarkdown()
      .then((text) => {
        if (active) setSkillMarkdown(text);
      })
      .catch(() => {
        if (active) setSkillMarkdown('加载 SKILL.md 失败，请刷新重试。');
      })
      .finally(() => {
        if (active) setSkillLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  const loadTokens = async () => {
    if (!isLoggedIn) {
      setTokens([]);
      setMyTools([]);
      return;
    }
    try {
      const [tokenRes, toolsRes] = await Promise.all([
        api.listTokens(),
        api.listTools('mine').catch(() => ({ items: [] as ToolItem[] })),
      ]);
      setTokens(tokenRes.items);
      setMyTools(toolsRes.items);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void loadTokens();
  }, [isLoggedIn]);

  const toggleScope = (scope: string) => {
    setSelectedScopes((prev) =>
      prev.includes(scope) ? prev.filter((s) => s !== scope) : [...prev, scope]
    );
  };

  const handleCreateToken = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleanName = tokenName.trim();
    if (!cleanName) return;
    const cleanSlug = tokenSlug.trim();
    setCreatingToken(true);
    try {
      const res = await api.createToken(cleanName, {
        ...(selectedScopes.length > 0 ? { scopes: selectedScopes } : {}),
        ...(cleanSlug ? { slug: cleanSlug } : {}),
      });
      setCreatedRawToken(res.raw_token);
      setTokenName('');
      setTokenSlug('');
      setSelectedScopes([]);
      notify('API 令牌已创建，请立即复制保存明文', 'success');
      await loadTokens();
    } catch (err) {
      notify(err instanceof Error ? err.message : '创建 API 令牌失败', 'error');
    } finally {
      setCreatingToken(false);
    }
  };

  const copyText = async (id: string, text: string, label = '已复制到剪贴板') => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      notify(label, 'success');
      window.setTimeout(() => setCopiedId(''), 1800);
    } catch {
      notify('复制失败，请手动选中复制', 'error');
    }
  };

  return (
    <div className="mx-auto max-w-4xl space-y-6 px-4 py-10 sm:px-6">
      <div className="border-b border-[var(--border-hairline)] pb-5">
        <BlurText text="AI 接入 · 兔贝 ToolBay" as="h1" className="t-display" />
        <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
          一条指令让 AI Agent 自动完成 CLI 安装、OAuth2 授权与 Skill 配置，随时发布微应用
        </p>
      </div>

      {/* Single-sentence Agent prompt + convenient AI quick actions */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <p className="t-body leading-relaxed text-[var(--ink-primary)]">
          请把下面这句话直接发给任意 AI Agent，即可自动完成 兔贝 ToolBay CLI 安装、浏览器 OAuth2 授权与 Skill 下载配置：
        </p>

        <div className="mt-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
          <p className="t-body t-mono break-all leading-relaxed text-[var(--ink-primary)]">
            {oneSentencePrompt}
          </p>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={() => void copyText('prompt', oneSentencePrompt, '已复制 Agent 一句话指令')}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
          >
            {copiedId === 'prompt' ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
            {copiedId === 'prompt' ? '已复制指令' : '复制发给 Agent'}
          </button>

          <button
            type="button"
            onClick={() => void copyText('cli', cliCommand, '已复制 CLI 安装与授权命令')}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
          >
            {copiedId === 'cli' ? <Check className="h-4 w-4 text-[var(--ok)]" /> : <Terminal className="h-4 w-4 text-[var(--ink-secondary)]" />}
            复制 CLI 安装与授权命令
          </button>

          <a
            href="/skills/toolbay/SKILL.md"
            download="SKILL.md"
            className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
          >
            <Download className="h-4 w-4 text-[var(--ink-secondary)]" />
            下载 SKILL.md
          </a>

          <button
            type="button"
            onClick={() => {
              if (!isLoggedIn) {
                onNeedLogin();
                return;
              }
              setDevicesOpen((v) => !v);
            }}
            className="t-sm ml-auto inline-flex items-center gap-1.5 rounded-lg px-3 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
          >
            <KeyRound className="h-4 w-4" />
            <span>{isLoggedIn ? `已授权设备 (${tokens.length})` : '管理已授权设备'}</span>
            {isLoggedIn && (
              <ChevronDown className={`h-3.5 w-3.5 transition-transform ${devicesOpen ? 'rotate-180' : ''}`} />
            )}
          </button>
        </div>

        {isLoggedIn && devicesOpen && (
          <div className="mt-4 space-y-5 border-t border-[var(--border-hairline)] pt-5">
            {/* Scoped API Token creation card */}
            <form
              onSubmit={handleCreateToken}
              className="space-y-3.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="t-sm font-semibold text-[var(--ink-primary)]">
                  新建 API 令牌（支持按应用与权限范围限定）
                </span>
                <span className="t-sm text-[var(--ink-muted)]">
                  未指定应用与权限时默认拥有全部访问权限
                </span>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                    令牌名称
                  </label>
                  <input
                    required
                    value={tokenName}
                    onChange={(e) => setTokenName(e.target.value)}
                    placeholder="例如：ci-deploy 或 my-agent"
                    className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 focus:border-[var(--accent)] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                    限定单个应用 slug（可选）
                  </label>
                  <input
                    list="mcp-my-tools-datalist"
                    value={tokenSlug}
                    onChange={(e) => setTokenSlug(e.target.value)}
                    placeholder="留空则不限制应用"
                    className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 focus:border-[var(--accent)] focus:outline-none"
                  />
                  <datalist id="mcp-my-tools-datalist">
                    {myTools.map((tool) => (
                      <option key={tool.id} value={tool.slug}>
                        {tool.name}
                      </option>
                    ))}
                  </datalist>
                </div>
              </div>

              <div>
                <div className="t-sm mb-1.5 font-medium text-[var(--ink-secondary)]">
                  权限范围（不勾选则默认授予全部权限）
                </div>
                <div className="flex flex-wrap gap-2">
                  {TOKEN_SCOPE_OPTIONS.map((opt) => {
                    const checked = selectedScopes.includes(opt.value);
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
                          onChange={() => toggleScope(opt.value)}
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
                  disabled={creatingToken || !tokenName.trim()}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
                >
                  <Plus className="h-4 w-4" />
                  {creatingToken ? '创建中...' : '生成 API 令牌'}
                </button>
              </div>
            </form>

            {createdRawToken && (
              <div className="rounded-xl border border-[var(--accent)]/30 bg-[var(--accent-soft)] p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="t-sm font-semibold text-[var(--ink-primary)]">
                    新令牌已生成（仅展示一次，请立即复制保存）
                  </span>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={() => void copyText('new-token', createdRawToken, '已复制 API 令牌')}
                      className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 font-medium text-white"
                    >
                      {copiedId === 'new-token' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                      复制令牌
                    </button>
                    <button
                      type="button"
                      onClick={() => setCreatedRawToken('')}
                      className="t-sm text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                    >
                      收起
                    </button>
                  </div>
                </div>
                <p className="t-sm t-mono mt-2 break-all rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)]">
                  {createdRawToken}
                </p>
              </div>
            )}

            {tokens.length === 0 ? (
              <p className="t-sm text-[var(--ink-muted)]">
                暂无已授权的 CLI 设备或令牌；可通过上方表单新建，或执行 <span className="t-mono">toolbay login</span> 授权。
              </p>
            ) : (
              <div className="divide-y divide-[var(--border-hairline)]">
                {tokens.map((t) => (
                  <div key={t.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                    <div className="min-w-0 space-y-1.5">
                      <div className="t-sm flex flex-wrap items-center gap-2.5">
                        <span className="font-medium text-[var(--ink-primary)]">{t.name}</span>
                        <span className="t-mono text-[var(--ink-muted)]">{t.token_prefix}</span>
                        {t.allowed_slugs?.map((slug) => (
                          <span
                            key={slug}
                            className="t-sm rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]"
                          >
                            仅限应用: {slug}
                          </span>
                        ))}
                        <span className="t-num text-[var(--ink-muted)]">
                          最近使用：{t.last_used_at || '尚未使用'}
                        </span>
                      </div>
                      <div className="flex flex-wrap items-center gap-1.5">
                        {t.scopes && t.scopes.length > 0 ? (
                          t.scopes.map((scope) => (
                            <span
                              key={scope}
                              className="t-sm t-mono rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]"
                            >
                              {scope}
                            </span>
                          ))
                        ) : (
                          <span className="t-sm rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--ink-secondary)]">
                            全部权限
                          </span>
                        )}
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => setRevokeTarget(t)}
                      className="t-sm inline-flex shrink-0 items-center gap-1 font-medium text-[var(--danger)] hover:underline"
                    >
                      <Trash2 className="h-3.5 w-3.5" /> 吊销
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </section>

      {/* SKILL.md Full Text Viewer */}
      <section className="overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] px-6 py-4">
          <span className="t-heading t-mono">skills/toolbay/SKILL.md</span>
          <div className="flex items-center gap-3">
            <button
              type="button"
              disabled={skillLoading || !skillMarkdown}
              onClick={() => void copyText('skill-body', skillMarkdown, '已复制 SKILL.md 正文')}
              className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--accent)] hover:underline disabled:opacity-40"
            >
              {copiedId === 'skill-body' ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
              {copiedId === 'skill-body' ? '已复制' : '复制正文'}
            </button>
            <a
              href="/skills/toolbay/SKILL.md"
              target="_blank"
              rel="noreferrer"
              className="t-sm inline-flex items-center gap-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              原始文件 <ExternalLink className="h-3.5 w-3.5" />
            </a>
          </div>
        </div>

        <pre className="t-sm t-mono overflow-x-auto whitespace-pre-wrap break-words bg-[var(--bg-canvas)]/55 p-6 leading-relaxed text-[var(--ink-primary)]">
          {skillLoading ? '正在加载 SKILL.md...' : skillMarkdown}
        </pre>
      </section>

      <ConfirmDialog
        open={Boolean(revokeTarget)}
        title={`吊销「${revokeTarget?.name || ''}」的授权`}
        description="吊销后该设备上的 兔贝 ToolBay CLI 将立即失效，需要重新执行 toolbay login 才能使用。"
        confirmLabel="确认吊销"
        danger
        onCancel={() => setRevokeTarget(null)}
        onConfirm={async () => {
          if (!revokeTarget) return;
          await api.deleteToken(revokeTarget.id);
          notify('已吊销该设备授权', 'success');
          setRevokeTarget(null);
          await loadTokens();
        }}
      />
    </div>
  );
};
