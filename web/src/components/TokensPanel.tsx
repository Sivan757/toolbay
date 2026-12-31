import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Building2, Check, Copy, KeyRound, Plus, RefreshCw, Terminal, Trash2 } from 'lucide-react';
import { api } from '../api';
import type { APITokenItem, ToolItem, WorkspaceDTO } from '../types';
import { ConfirmDialog } from './ConfirmDialog';
import { SpringTabs } from './motion';
import { useToast } from './Toast';

const TOKEN_SCOPE_OPTIONS = [
  { value: 'deploy', desc: '发布' },
  { value: 'read', desc: '读取' },
  { value: 'data:read', desc: '读数据' },
  { value: 'data:write', desc: '写数据' },
  { value: 'analytics:read', desc: '统计' },
  { value: 'delete', desc: '删除' },
] as const;

interface TokensPanelProps {
  activeWorkspace: WorkspaceDTO | null;
  workspaces: WorkspaceDTO[];
}

export const TokensPanel: React.FC<TokensPanelProps> = ({ activeWorkspace, workspaces }) => {
  const { notify } = useToast();
  const [tokens, setTokens] = useState<APITokenItem[]>([]);
  const [tools, setTools] = useState<ToolItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [tokenName, setTokenName] = useState('');
  const [workspaceId, setWorkspaceId] = useState<string>('');
  const [slugsRaw, setSlugsRaw] = useState('');
  const [selectedScopes, setSelectedScopes] = useState<string[]>([]);
  const [creating, setCreating] = useState(false);
  const [createdRawToken, setCreatedRawToken] = useState('');
  const [copiedId, setCopiedId] = useState('');
  const [revokeTarget, setRevokeTarget] = useState<APITokenItem | null>(null);
  const [listFilter, setListFilter] = useState<'all' | 'workspace'>('all');

  const workspaceMap = useMemo(
    () => new Map(workspaces.map((ws) => [ws.id, ws])),
    [workspaces]
  );

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const [tokenRes, toolsRes] = await Promise.all([
        api.listTokens(),
        api.listTools('mine').catch(() => ({ items: [] as ToolItem[] })),
      ]);
      setTokens(tokenRes.items || []);
      setTools((toolsRes.items || []).filter((t) => t.can_manage));
    } catch (err) {
      notify(err instanceof Error ? err.message : '加载令牌列表失败', 'error');
    } finally {
      setLoading(false);
    }
  }, [notify]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const candidateTools = useMemo(() => {
    if (!workspaceId) return tools;
    return tools.filter((t) => t.workspace_id === workspaceId);
  }, [tools, workspaceId]);

  const parsedSlugs = useMemo(
    () =>
      Array.from(
        new Set(
          slugsRaw
            .split(/[\s,，]+/)
            .map((s) => s.trim().toLowerCase())
            .filter(Boolean)
        )
      ),
    [slugsRaw]
  );

  const toggleScope = (scope: string) => {
    setSelectedScopes((prev) =>
      prev.includes(scope) ? prev.filter((s) => s !== scope) : [...prev, scope]
    );
  };

  const toggleSlug = (slug: string) => {
    const next = parsedSlugs.includes(slug)
      ? parsedSlugs.filter((s) => s !== slug)
      : [...parsedSlugs, slug];
    setSlugsRaw(next.join(', '));
  };

  const applyPreset = (preset: 'full' | 'workspace_ci' | 'app_data') => {
    if (preset === 'full') {
      setTokenName((prev) => prev || 'local-cli');
      setWorkspaceId('');
      setSlugsRaw('');
      setSelectedScopes([]);
    } else if (preset === 'workspace_ci') {
      setTokenName((prev) => prev || `${activeWorkspace?.slug || 'workspace'}-ci-deploy`);
      setWorkspaceId(activeWorkspace?.id || '');
      setSlugsRaw('');
      setSelectedScopes(['deploy', 'read']);
    } else {
      setTokenName((prev) => prev || 'mcp-app-client');
      setWorkspaceId(activeWorkspace?.id || '');
      setSelectedScopes(['read', 'data:read', 'data:write']);
    }
  };

  const copyText = async (id: string, text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      notify(label, 'success');
      window.setTimeout(() => setCopiedId(''), 1800);
    } catch {
      notify('复制失败，请手动选中复制', 'error');
    }
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleanName = tokenName.trim();
    if (!cleanName) return;
    setCreating(true);
    try {
      const res = await api.createToken(cleanName, {
        ...(selectedScopes.length > 0 ? { scopes: selectedScopes } : {}),
        ...(parsedSlugs.length > 0 ? { allowedSlugs: parsedSlugs } : {}),
        ...(workspaceId ? { workspaceId } : {}),
      });
      setCreatedRawToken(res.raw_token);
      setTokenName('');
      setSlugsRaw('');
      setSelectedScopes([]);
      notify('API 令牌已生成，请立即复制保存明文', 'success');
      await loadData();
    } catch (err) {
      notify(err instanceof Error ? err.message : '创建 API 令牌失败', 'error');
    } finally {
      setCreating(false);
    }
  };

  const workspaceTokenCount = useMemo(
    () => (activeWorkspace ? tokens.filter((t) => t.workspace_id === activeWorkspace.id).length : 0),
    [tokens, activeWorkspace]
  );

  const displayedTokens = useMemo(() => {
    if (listFilter === 'workspace' && activeWorkspace) {
      return tokens.filter((t) => t.workspace_id === activeWorkspace.id);
    }
    return tokens;
  }, [tokens, listFilter, activeWorkspace]);

  const envSnippet = createdRawToken
    ? `export TOOLBAY_SERVER="${window.location.origin}"\nexport TOOLBAY_TOKEN="${createdRawToken}"`
    : '';

  return (
    <div className="mt-6 space-y-6">
      {/* Creation Form */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="t-heading flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-[var(--accent)]" />
              创建令牌
            </h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              按空间、应用与权限隔离。本地交互推荐 <span className="t-mono">toolbay login</span>。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              onClick={() => applyPreset('workspace_ci')}
              className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
            >
              CI 发布
            </button>
            <button
              type="button"
              onClick={() => applyPreset('app_data')}
              className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
            >
              MCP 读写
            </button>
            <button
              type="button"
              onClick={() => applyPreset('full')}
              className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2.5 py-1 font-medium text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
            >
              全权限
            </button>
          </div>
        </div>

        <form onSubmit={handleCreate} className="mt-5 space-y-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                名称
              </label>
              <input
                required
                value={tokenName}
                onChange={(e) => setTokenName(e.target.value)}
                placeholder="github-actions"
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
              />
            </div>

            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                空间
              </label>
              <select
                value={workspaceId}
                onChange={(e) => setWorkspaceId(e.target.value)}
                className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
              >
                <option value="">全部空间</option>
                {workspaces.map((ws) => (
                  <option key={ws.id} value={ws.id}>
                    {ws.name} ({ws.slug})
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                限定应用
              </label>
              <input
                value={slugsRaw}
                onChange={(e) => setSlugsRaw(e.target.value)}
                placeholder="留空不限，如 demo, kanban"
                className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
              />
            </div>
          </div>

          {candidateTools.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="t-sm text-[var(--ink-muted)]">应用：</span>
              {candidateTools.slice(0, 10).map((t) => {
                const active = parsedSlugs.includes(t.slug);
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => toggleSlug(t.slug)}
                    className={`t-sm t-mono rounded-md border px-2 py-0.5 transition-colors ease-studio ${
                      active
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                    }`}
                  >
                    {t.slug}
                  </button>
                );
              })}
            </div>
          )}

          <div>
            <div className="t-sm mb-2 font-medium text-[var(--ink-primary)]">
              权限 <span className="font-normal text-[var(--ink-muted)]">（留空即全权限）</span>
            </div>
            <div className="flex flex-wrap gap-2">
              {TOKEN_SCOPE_OPTIONS.map((opt) => {
                const checked = selectedScopes.includes(opt.value);
                return (
                  <button
                    key={opt.value}
                    type="button"
                    aria-pressed={checked}
                    onClick={() => toggleScope(opt.value)}
                    className={`t-sm inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 transition-colors ease-studio ${
                      checked
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]'
                    }`}
                  >
                    <Check
                      className={`h-3.5 w-3.5 shrink-0 ${
                        checked ? 'text-[var(--accent)] opacity-100' : 'opacity-25'
                      }`}
                    />
                    <span className="t-mono">{opt.value}</span>
                    <span className={checked ? 'text-[var(--accent)]/85' : 'text-[var(--ink-muted)]'}>
                      {opt.desc}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>

          <div className="flex items-center justify-end">
            <button
              type="submit"
              disabled={creating || !tokenName.trim()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-45"
            >
              <Plus className="h-4 w-4" />
              {creating ? '生成中...' : '生成令牌'}
            </button>
          </div>
        </form>

        {createdRawToken && (
          <div className="mt-5 rounded-xl border border-[var(--accent)]/30 bg-[var(--accent-soft)] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="t-sm font-semibold text-[var(--ink-primary)]">
                新令牌已生成（明文仅展示一次，请立即复制妥善保管）
              </span>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => void copyText('raw-token', createdRawToken, '已复制 API 令牌明文')}
                  className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 font-medium text-white"
                >
                  {copiedId === 'raw-token' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  复制明文令牌
                </button>
                <button
                  type="button"
                  onClick={() => void copyText('env-token', envSnippet, '已复制 CLI 环境变量片段')}
                  className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)]"
                >
                  {copiedId === 'env-token' ? <Check className="h-3.5 w-3.5 text-[var(--ok)]" /> : <Terminal className="h-3.5 w-3.5" />}
                  复制 CLI 环境变量
                </button>
                <button
                  type="button"
                  onClick={() => setCreatedRawToken('')}
                  className="t-sm px-2 py-1 text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                >
                  收起
                </button>
              </div>
            </div>
            <p className="t-sm t-mono mt-2.5 break-all rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[var(--ink-primary)]">
              {createdRawToken}
            </p>
          </div>
        )}
      </section>

      {/* Authorized Devices & Tokens List */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="t-heading">已授权设备与令牌 ({displayedTokens.length})</h2>
            <p className="t-sm mt-1 text-[var(--ink-secondary)]">
              仅展示当前账号名下的设备授权与 API 令牌
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {activeWorkspace && (
              <SpringTabs
                layoutId="tokens-list-filter"
                size="sm"
                value={listFilter}
                onChange={setListFilter}
                options={[
                  { value: 'all', label: `全部 (${tokens.length})` },
                  { value: 'workspace', label: `当前空间 (${workspaceTokenCount})` },
                ]}
              />
            )}
            <button
              type="button"
              disabled={loading}
              onClick={() => void loadData()}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
          </div>
        </div>

        {loading ? (
          <div className="t-sm py-10 text-center text-[var(--ink-muted)]">正在读取授权令牌...</div>
        ) : displayedTokens.length === 0 ? (
          <div className="t-sm mt-4 rounded-xl border border-dashed border-[var(--border-hairline)] bg-[var(--bg-canvas)] py-10 text-center text-[var(--ink-muted)]">
            {listFilter === 'workspace' && activeWorkspace
              ? '当前空间暂无专属绑定令牌，可在上方创建或切换查看全部。'
              : (
                <>
                  暂无已授权的设备或 API 令牌；可在上方生成令牌，或在终端运行 <span className="t-mono">toolbay login</span>。
                </>
              )}
          </div>
        ) : (
          <div className="mt-4 divide-y divide-[var(--border-hairline)]">
            {displayedTokens.map((t) => {
              const boundWs = t.workspace_id ? workspaceMap.get(t.workspace_id) : undefined;
              return (
                <div key={t.id} className="flex flex-wrap items-center justify-between gap-3 py-3.5">
                  <div className="min-w-0 space-y-1.5">
                    <div className="t-sm flex flex-wrap items-center gap-2">
                      <span className="font-semibold text-[var(--ink-primary)]">{t.name}</span>
                      <span className="t-mono rounded bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[var(--ink-muted)]">
                        {t.token_prefix}
                      </span>
                      {t.workspace_id && (
                        <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          <Building2 className="h-3.5 w-3.5 text-[var(--accent)]" />
                          空间: {boundWs ? boundWs.name : t.workspace_id}
                        </span>
                      )}
                      {t.allowed_slugs?.map((slug) => (
                        <span
                          key={slug}
                          className="t-mono rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]"
                        >
                          应用: {slug}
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
                    className="t-sm inline-flex shrink-0 items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors hover:bg-[var(--danger)]/8"
                  >
                    <Trash2 className="h-3.5 w-3.5" /> 吊销
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </section>

      <ConfirmDialog
        open={Boolean(revokeTarget)}
        title={`吊销「${revokeTarget?.name || ''}」的授权`}
        description="吊销后该令牌或 CLI 设备将立即失效，关联的自动化流水线或客户端需更新凭证后才能继续访问。"
        confirmLabel="确认吊销"
        danger
        onCancel={() => setRevokeTarget(null)}
        onConfirm={async () => {
          if (!revokeTarget) return;
          await api.deleteToken(revokeTarget.id);
          notify('已吊销该令牌授权', 'success');
          setRevokeTarget(null);
          await loadData();
        }}
      />
    </div>
  );
};
