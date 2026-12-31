import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowRight,
  Bell,
  Bot,
  Building2,
  Check,
  HardDrive,
  KeyRound,
  Layers,
  LogIn,
  Plus,
  Search,
  Shield,
  Users,
  X,
} from 'lucide-react';
import { getCategoryDisplayLabel } from '../categories';
import type { StudioConsoleTab } from '../hooks/useStudioRouter';
import type { StudioWorkspaceTab, ToolItem, WorkspaceDTO } from '../types';

interface CommandPaletteProps {
  open: boolean;
  tools: ToolItem[];
  isLoggedIn: boolean;
  isAdmin: boolean;
  workspaces: WorkspaceDTO[];
  activeWorkspace: WorkspaceDTO | null;
  onClose: () => void;
  onSelectTool: (slug: string, tab?: StudioWorkspaceTab) => void;
  onSelectWorkspace: (workspaceId: string) => void;
  onOpenConsoleTab: (tab: StudioConsoleTab) => void;
  onOpenPublish: () => void;
  onOpenMCP: () => void;
  onOpenAuth: () => void;
}

interface CommandItem {
  id: string;
  section: '快捷操作与导航' | '切换工作空间' | '微应用直达';
  title: string;
  subtitle?: string;
  keywords: string;
  icon: React.ReactNode;
  badge?: string;
  toolSlug?: string;
  canManageTool?: boolean;
  onRun: () => void;
}

export const CommandPalette: React.FC<CommandPaletteProps> = ({
  open,
  tools,
  isLoggedIn,
  isAdmin,
  workspaces,
  activeWorkspace,
  onClose,
  onSelectTool,
  onSelectWorkspace,
  onOpenConsoleTab,
  onOpenPublish,
  onOpenMCP,
  onOpenAuth,
}) => {
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const itemRefs = useRef<(HTMLDivElement | null)[]>([]);

  useEffect(() => {
    if (!open) {
      setQuery('');
      setActiveIndex(0);
      return;
    }
    window.setTimeout(() => inputRef.current?.focus(), 20);
  }, [open]);

  const allItems = useMemo<CommandItem[]>(() => {
    const items: CommandItem[] = [];

    if (isLoggedIn) {
      items.push(
        {
          id: 'act-publish',
          section: '快捷操作与导航',
          title: '发布新应用',
          subtitle: activeWorkspace ? `默认发布到「${activeWorkspace.name}」` : undefined,
          keywords: 'publish upload html zip ai 发布 上传 新建',
          icon: <Plus className="h-4 w-4 text-[var(--accent)]" />,
          onRun: () => {
            onClose();
            onOpenPublish();
          },
        },
        {
          id: 'nav-console-apps',
          section: '快捷操作与导航',
          title: '工作台 · 我的应用',
          keywords: 'console overview apps 工作台 应用 我的应用 总览 反馈 流量',
          icon: <Layers className="h-4 w-4 text-[var(--ink-secondary)]" />,
          onRun: () => {
            onClose();
            onOpenConsoleTab('apps');
          },
        },
        {
          id: 'nav-console-storage',
          section: '快捷操作与导航',
          title: '工作台 · 空间用量',
          keywords: 'storage quota cas blob kv 存储 配额 空间 占用 用量',
          icon: <HardDrive className="h-4 w-4 text-[var(--ink-secondary)]" />,
          onRun: () => {
            onClose();
            onOpenConsoleTab('storage');
          },
        },
        {
          id: 'nav-console-tokens',
          section: '快捷操作与导航',
          title: '工作台 · 授权密钥',
          keywords: 'token api key cli oauth 令牌 凭证 密钥 授权 口令',
          icon: <KeyRound className="h-4 w-4 text-[var(--ink-secondary)]" />,
          onRun: () => {
            onClose();
            onOpenConsoleTab('tokens');
          },
        },
        {
          id: 'nav-console-connections',
          section: '快捷操作与导航',
          title: '工作台 · 消息与连接',
          keywords: 'connections feishu webhook llm mcp external_http 飞书 通知 通道 连接 大模型 消息提醒',
          icon: <Bell className="h-4 w-4 text-[var(--ink-secondary)]" />,
          onRun: () => {
            onClose();
            onOpenConsoleTab('connections');
          },
        },
        {
          id: 'nav-console-workspace',
          section: '快捷操作与导航',
          title: '工作台 · 空间成员',
          keywords: 'workspace members team 空间 团队 成员 权限',
          icon: <Users className="h-4 w-4 text-[var(--ink-secondary)]" />,
          onRun: () => {
            onClose();
            onOpenConsoleTab('workspace_settings');
          },
        }
      );

      if (isAdmin) {
        items.push({
          id: 'nav-console-admin',
          section: '快捷操作与导航',
          title: '管理后台',
          keywords: 'admin oidc quota cas 管理员 平台 运维 配额',
          icon: <Shield className="h-4 w-4 text-[var(--accent)]" />,
          onRun: () => {
            onClose();
            onOpenConsoleTab('admin');
          },
        });
      }
    } else {
      items.push({
        id: 'act-login',
        section: '快捷操作与导航',
        title: '登录或注册 兔贝 ToolBay 账号',
        keywords: 'login register auth 登录 注册',
        icon: <LogIn className="h-4 w-4 text-[var(--accent)]" />,
        onRun: () => {
          onClose();
          onOpenAuth();
        },
      });
    }

    items.push({
      id: 'nav-mcp',
      section: '快捷操作与导航',
      title: '打开「用 AI 做应用」指南',
      keywords: 'mcp ai agent cli skill claude cursor 接入 技能',
      icon: <Bot className="h-4 w-4 text-[var(--ink-secondary)]" />,
      onRun: () => {
        onClose();
        onOpenMCP();
      },
    });

    if (isLoggedIn && workspaces.length > 1) {
      for (const ws of workspaces) {
        const isCurrent = activeWorkspace?.id === ws.id;
        items.push({
          id: `ws-${ws.id}`,
          section: '切换工作空间',
          title: `切换到空间：${ws.name}`,
          subtitle: `${ws.is_system ? '官方空间' : ws.kind === 'team' ? '团队空间' : '个人空间'} · ${ws.slug}`,
          keywords: `workspace switch 切换 空间 ${ws.name} ${ws.slug}`,
          icon: isCurrent ? (
            <Check className="h-4 w-4 text-[var(--ok)]" />
          ) : (
            <Building2 className="h-4 w-4 text-[var(--ink-secondary)]" />
          ),
          badge: isCurrent ? '当前空间' : undefined,
          onRun: () => {
            onSelectWorkspace(ws.id);
            onClose();
          },
        });
      }
    }

    for (const t of tools) {
      items.push({
        id: `tool-${t.id}`,
        section: '微应用直达',
        title: t.name,
        subtitle: `${getCategoryDisplayLabel(t.category)} · /${t.slug} · v${t.active_version}${
          t.workspace_name ? ` · ${t.workspace_name}` : ''
        }`,
        keywords: `${t.name} ${t.slug} ${t.category} ${t.workspace_name || ''} ${t.description || ''}`,
        icon: <Layers className="h-4 w-4 text-[var(--ink-secondary)]" />,
        toolSlug: t.slug,
        canManageTool: Boolean(t.can_manage),
        onRun: () => {
          onClose();
          onSelectTool(t.slug, 'preview');
        },
      });
    }

    return items;
  }, [
    isLoggedIn,
    isAdmin,
    workspaces,
    activeWorkspace,
    tools,
    onClose,
    onOpenPublish,
    onOpenConsoleTab,
    onOpenAuth,
    onOpenMCP,
    onSelectWorkspace,
    onSelectTool,
  ]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return allItems;
    return allItems.filter(
      (item) =>
        item.title.toLowerCase().includes(q) ||
        (item.subtitle || '').toLowerCase().includes(q) ||
        item.keywords.toLowerCase().includes(q)
    );
  }, [allItems, query]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  useEffect(() => {
    const el = itemRefs.current[activeIndex];
    if (el) {
      el.scrollIntoView({ block: 'nearest' });
    }
  }, [activeIndex]);

  if (!open) return null;

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (filtered.length === 0) return;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIndex((prev) => (prev + 1) % filtered.length);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIndex((prev) => (prev - 1 + filtered.length) % filtered.length);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      filtered[activeIndex]?.onRun();
    }
  };

  let lastSection = '';

  return (
    <div
      onClick={onClose}
      className="tb-animate-fade-in fixed inset-0 z-[95] flex items-start justify-center bg-black/25 px-4 pt-[12vh] backdrop-blur-[2px]"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="快速跳转命令面板"
        onClick={(e) => e.stopPropagation()}
        onKeyDown={handleKeyDown}
        className="tb-animate-dialog-in w-full max-w-xl overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] shadow-2xl"
      >
        <div className="flex items-center gap-2.5 border-b border-[var(--border-hairline)] px-4 py-3">
          <Search className="h-4 w-4 text-[var(--ink-muted)]" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索微应用、切换工作空间或跳转工作台模块..."
            className="t-body flex-1 bg-transparent text-[var(--ink-primary)] placeholder:text-[var(--ink-muted)] focus:outline-none"
          />
          <span className="t-sm hidden sm:inline text-[var(--ink-muted)]">↑↓ 选择 · ↵ 直达</span>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭命令面板"
            className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="max-h-96 overflow-y-auto p-2">
          {filtered.length === 0 ? (
            <div className="t-sm px-3 py-8 text-center text-[var(--ink-muted)]">
              没有找到匹配的操作、空间或微应用
            </div>
          ) : (
            filtered.map((item, idx) => {
              const showSection = item.section !== lastSection;
              lastSection = item.section;
              const isSelected = idx === activeIndex;

              return (
                <React.Fragment key={item.id}>
                  {showSection && (
                    <div className="t-sm mt-1.5 first:mt-0 px-2.5 py-1.5 font-medium text-[var(--ink-muted)]">
                      {item.section}
                    </div>
                  )}
                  <div
                    ref={(el) => {
                      itemRefs.current[idx] = el;
                    }}
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={item.onRun}
                    role="option"
                    aria-selected={isSelected}
                    className={`flex cursor-pointer items-center justify-between gap-2 rounded-xl px-3 py-2.5 transition-colors ease-studio ${
                      isSelected ? 'bg-[var(--bg-subtle)]' : 'hover:bg-[var(--bg-subtle)]/60'
                    }`}
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span className="shrink-0">{item.icon}</span>
                      <div className="min-w-0">
                        <div className="t-body truncate font-medium text-[var(--ink-primary)]">
                          {item.title}
                        </div>
                        {item.subtitle && (
                          <div className="t-sm truncate text-[var(--ink-muted)]">
                            {item.subtitle}
                          </div>
                        )}
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5">
                      {item.badge && (
                        <span className="t-sm rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                          {item.badge}
                        </span>
                      )}
                      {item.toolSlug && item.canManageTool && (
                        <>
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              onClose();
                              onSelectTool(item.toolSlug!, 'data');
                            }}
                            className="t-sm rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                          >
                            数据
                          </button>
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              onClose();
                              onSelectTool(item.toolSlug!, 'settings');
                            }}
                            className="t-sm rounded-md border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
                          >
                            设置
                          </button>
                        </>
                      )}
                      <ArrowRight className="h-4 w-4 text-[var(--ink-muted)]" />
                    </div>
                  </div>
                </React.Fragment>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
};
