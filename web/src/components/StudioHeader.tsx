import React, { useEffect, useRef, useState } from 'react';
import { ArrowLeft, Bot, Building2, ChevronDown, ChevronRight, Download, LayoutGrid, Loader2, LogOut, Plus, Search, Shield, UserRound, Wrench } from 'lucide-react';
import type { AppView, StudioConsoleTab } from '../hooks/useStudioRouter';
import { usePWAInstall } from '../pwa';
import type { ToolItem, ToolLifecycleStatus, UserActor } from '../types';
import { AppCapabilityBadges } from './AppCapabilityBadges';
import { BrandMark } from './BrandMark';
import { Magnet, SpringTabs } from './motion';
import { useToast } from './Toast';

export interface StudioHeaderDetailContext {
  tool: ToolItem;
  onBack: () => void;
  onOpenWorkspace?: () => void;
}

interface StudioHeaderProps {
  view: AppView;
  user: UserActor | null;
  detailContext?: StudioHeaderDetailContext | null;
  onOpenConsoleTab?: (tab: StudioConsoleTab) => void;
  onNavigate: (view: AppView) => void;
  onOpenCmd: () => void;
  onOpenAuth: () => void;
  onOpenProfile: () => void;
  onOpenPublish: () => void;
  onLogout: () => void;
  onPrefetch: (target: 'console' | 'mcp' | 'cmd' | 'auth' | 'publish') => void;
}

export const StudioHeader: React.FC<StudioHeaderProps> = ({
  view,
  user,
  detailContext,
  onOpenConsoleTab,
  onNavigate,
  onOpenCmd,
  onOpenAuth,
  onOpenProfile,
  onOpenPublish,
  onLogout,
  onPrefetch,
}) => {
  const { notify } = useToast();
  const { canInstall, installing, promptInstall } = usePWAInstall();
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const [avatarFailed, setAvatarFailed] = useState(false);
  const userMenuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setAvatarFailed(false);
  }, [user?.avatar]);

  const isLoggedIn = Boolean(user);
  const isAdmin = Boolean(user?.is_admin);
  const isDetailMode = view === 'detail' && Boolean(detailContext);
  const detailTool = isDetailMode ? detailContext!.tool : null;
  const detailLifecycle: ToolLifecycleStatus = detailTool?.lifecycle_status || 'active';
  const detailSunsetDate = detailTool?.sunset_at ? detailTool.sunset_at.slice(0, 10) : '';
  const activeNavTab: 'gallery' | 'console' | 'mcp' =
    view === 'console' ? 'console' : view === 'mcp' ? 'mcp' : 'gallery';
  const navOptions: { value: 'gallery' | 'console' | 'mcp'; label: string }[] = [
    { value: 'gallery', label: '广场' },
    ...(isLoggedIn ? [{ value: 'console' as const, label: '工作台' }] : []),
    { value: 'mcp', label: 'AI 接入' },
  ];
  const avatarInitial = (user?.name || user?.email || 'U').slice(0, 1).toUpperCase();

  useEffect(() => {
    if (!userMenuOpen) return;
    const onDocClick = (e: MouseEvent) => {
      if (userMenuRef.current && !userMenuRef.current.contains(e.target as Node)) {
        setUserMenuOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setUserMenuOpen(false);
    };
    document.addEventListener('mousedown', onDocClick);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onDocClick);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [userMenuOpen]);

  return (
    <header className="sticky top-0 z-30 h-14 border-b border-[var(--border-hairline)] bg-[var(--bg-surface)]/92 backdrop-blur-md">
      <div className="mx-auto flex h-full max-w-[1400px] items-center justify-between gap-2 px-3 sm:gap-4 sm:px-6">
        <div className="flex min-w-0 items-center gap-2 sm:gap-3">
          {isDetailMode && detailContext && detailTool ? (
            <nav aria-label="面包屑导航" className="flex min-w-0 items-center gap-1.5 sm:gap-2">
              <button
                type="button"
                onClick={detailContext.onBack}
                aria-label="返回上一页"
                className="shrink-0 rounded-lg p-1.5 text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
              >
                <ArrowLeft className="h-4 w-4" />
              </button>

              <button
                type="button"
                onClick={() => onNavigate('gallery')}
                title="返回兔贝工具广场"
                className="tubei-ear-hover hidden shrink-0 items-center sm:flex"
              >
                <BrandMark size={24} />
              </button>

              <ChevronRight className="hidden h-3.5 w-3.5 shrink-0 text-[var(--ink-muted)] sm:block" />

              {detailTool.workspace_name ? (
                detailContext.onOpenWorkspace ? (
                  <button
                    type="button"
                    onClick={detailContext.onOpenWorkspace}
                    className="t-sm hidden shrink-0 items-center gap-1 rounded-md px-1.5 py-1 text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] md:inline-flex"
                  >
                    <Building2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                    <span className="max-w-[140px] truncate">{detailTool.workspace_name}</span>
                  </button>
                ) : (
                  <span className="t-sm hidden shrink-0 items-center gap-1 rounded-md px-1.5 py-1 text-[var(--ink-secondary)] md:inline-flex">
                    <Building2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                    <span className="max-w-[140px] truncate">{detailTool.workspace_name}</span>
                  </span>
                )
              ) : (
                <button
                  type="button"
                  onClick={() => onNavigate('gallery')}
                  className="t-sm hidden shrink-0 rounded-md px-1.5 py-1 text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] md:inline-flex"
                >
                  广场
                </button>
              )}

              <ChevronRight className="hidden h-3.5 w-3.5 shrink-0 text-[var(--ink-muted)] md:block" />

              <h1
                aria-current="page"
                className="t-heading max-w-[160px] truncate sm:max-w-[260px] md:max-w-[340px]"
              >
                {detailTool.name}
              </h1>

              {detailLifecycle !== 'active' && (
                <span
                  className={`t-sm hidden shrink-0 rounded-md px-2 py-0.5 font-medium sm:inline-flex ${
                    detailLifecycle === 'archived'
                      ? 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                      : detailLifecycle === 'sunsetting'
                        ? 'bg-[var(--warn)]/12 text-[var(--warn)]'
                        : 'bg-[var(--danger)]/10 text-[var(--danger)]'
                  }`}
                >
                  {detailLifecycle === 'archived'
                    ? '只读归档'
                    : detailLifecycle === 'sunsetting'
                      ? `计划下线${detailSunsetDate ? `（${detailSunsetDate}）` : ''}`
                      : '已下线 410'}
                </span>
              )}

              <div className="hidden shrink-0 items-center gap-1.5 xl:flex">
                <AppCapabilityBadges tool={detailTool} max={2} includeRemix />
              </div>
            </nav>
          ) : (
            <>
              <Magnet strength={0.14} maxOffset={3}>
                <button
                  type="button"
                  onClick={() => onNavigate('gallery')}
                  className="tubei-ear-hover flex shrink-0 items-center text-left"
                >
                  <BrandMark
                    size={26}
                    showWordmark
                    hideWordmarkOnMobile={isLoggedIn}
                  />
                </button>
              </Magnet>

              <nav aria-label="主导航" className="hidden md:flex items-center gap-2">
                <SpringTabs
                  layoutId="nav-tab"
                  size="sm"
                  value={activeNavTab}
                  onChange={(v) => onNavigate(v)}
                  onOptionHover={(v) => {
                    if (v === 'console' || v === 'mcp') onPrefetch(v);
                  }}
                  options={navOptions}
                />
              </nav>

              {isLoggedIn && (
                <nav
                  aria-label="移动端主导航"
                  className="inline-flex md:hidden items-center rounded-lg bg-[var(--bg-subtle)] p-0.5"
                >
                  <button
                    type="button"
                    aria-current={activeNavTab === 'gallery' ? 'page' : undefined}
                    onClick={() => onNavigate('gallery')}
                    className={`t-sm rounded-md px-2 py-1 font-medium whitespace-nowrap transition-colors ease-studio ${
                      activeNavTab === 'gallery'
                        ? 'bg-[var(--bg-surface)] text-[var(--ink-primary)] shadow-[0_1px_2px_rgba(20,20,19,0.06)]'
                        : 'text-[var(--ink-secondary)]'
                    }`}
                  >
                    广场
                  </button>
                  <button
                    type="button"
                    aria-current={activeNavTab === 'console' ? 'page' : undefined}
                    onMouseEnter={() => onPrefetch('console')}
                    onClick={() => onNavigate('console')}
                    className={`t-sm rounded-md px-2 py-1 font-medium whitespace-nowrap transition-colors ease-studio ${
                      activeNavTab === 'console'
                        ? 'bg-[var(--bg-surface)] text-[var(--ink-primary)] shadow-[0_1px_2px_rgba(20,20,19,0.06)]'
                        : 'text-[var(--ink-secondary)]'
                    }`}
                  >
                    工作台
                  </button>
                </nav>
              )}
            </>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1.5 sm:gap-2.5">
          {!isDetailMode && !isLoggedIn && (
            <button
              type="button"
              onMouseEnter={() => onPrefetch('mcp')}
              onClick={() => onNavigate(view === 'mcp' ? 'gallery' : 'mcp')}
              className="t-sm md:hidden shrink-0 whitespace-nowrap rounded-lg px-2 py-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              {view === 'mcp' ? '广场' : 'AI 接入'}
            </button>
          )}

          {!isDetailMode && (canInstall || installing) && (
            <button
              type="button"
              disabled={installing}
              aria-busy={installing}
              onClick={async () => {
                const outcome = await promptInstall();
                if (outcome === 'accepted') {
                  notify('已将兔贝 ToolBay 添加到桌面', 'success');
                }
              }}
              title="安装兔贝 ToolBay 到桌面"
              className={`t-sm ${
                isLoggedIn ? 'hidden sm:inline-flex' : 'inline-flex'
              } shrink-0 whitespace-nowrap items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:cursor-wait disabled:opacity-75`}
            >
              {installing ? (
                <>
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  <span>准备安装...</span>
                </>
              ) : (
                <>
                  <Download className="h-3.5 w-3.5" />
                  <span className="hidden sm:inline">安装应用</span>
                </>
              )}
            </button>
          )}

          <button
            type="button"
            aria-label="快速跳转"
            onMouseEnter={() => onPrefetch('cmd')}
            onFocus={() => onPrefetch('cmd')}
            onClick={onOpenCmd}
            className="t-sm inline-flex sm:hidden shrink-0 items-center justify-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-1.5 text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
          >
            <Search className="h-4 w-4" />
          </button>

          <button
            type="button"
            onMouseEnter={() => onPrefetch('cmd')}
            onFocus={() => onPrefetch('cmd')}
            onClick={onOpenCmd}
            className="t-sm hidden sm:inline-flex shrink-0 whitespace-nowrap items-center gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 text-[var(--ink-muted)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
          >
            <Search className="h-3.5 w-3.5" />
            <span>快速跳转</span>
            <span className="t-mono text-[var(--ink-muted)]">⌘K</span>
          </button>

          {isLoggedIn && user ? (
            <>
              {!isDetailMode && (
                <Magnet strength={0.18} maxOffset={5}>
                  <button
                    type="button"
                    data-spark="true"
                    onMouseEnter={() => onPrefetch('publish')}
                    onFocus={() => onPrefetch('publish')}
                    onClick={onOpenPublish}
                    className="t-sm inline-flex shrink-0 whitespace-nowrap items-center gap-1 rounded-lg bg-[var(--ink-primary)] px-2.5 sm:px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                  >
                    <Plus className="h-4 w-4" />
                    <span className="hidden sm:inline">发布工具</span>
                    <span className="sm:hidden">发布</span>
                  </button>
                </Magnet>
              )}

              <div ref={userMenuRef} className="relative">
                <button
                  type="button"
                  onClick={() => setUserMenuOpen((v) => !v)}
                  aria-label="用户菜单"
                  aria-haspopup="menu"
                  aria-expanded={userMenuOpen}
                  className="t-sm inline-flex items-center gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                >
                  {user.avatar && !avatarFailed ? (
                    <img
                      src={user.avatar}
                      alt={user.name || user.email}
                      onError={() => setAvatarFailed(true)}
                      className="h-5 w-5 rounded-md object-cover"
                    />
                  ) : (
                    <span className="flex h-5 w-5 items-center justify-center rounded-md bg-[var(--ink-primary)] text-[13px] font-semibold text-white">
                      {avatarInitial}
                    </span>
                  )}
                  <span className="hidden sm:inline max-w-[110px] truncate">{user.name}</span>
                  <ChevronDown className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                </button>

                {userMenuOpen && (
                  <div className="tb-animate-slide-up absolute right-0 top-full z-40 mt-2 w-64 max-w-[calc(100vw-1.5rem)] rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2 shadow-xl">
                    <div className="border-b border-[var(--border-hairline)] px-3 py-2.5">
                      <div className="flex items-center gap-2.5">
                        {user.avatar && !avatarFailed ? (
                          <img
                            src={user.avatar}
                            alt={user.name || user.email}
                            onError={() => setAvatarFailed(true)}
                            className="h-9 w-9 shrink-0 rounded-xl border border-[var(--border-hairline)] object-cover"
                          />
                        ) : (
                          <span className="t-sm flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--ink-primary)] font-semibold text-white">
                            {avatarInitial}
                          </span>
                        )}
                        <div className="min-w-0">
                          <div className="t-body truncate font-semibold text-[var(--ink-primary)]">
                            {user.name}
                          </div>
                          <div className="t-sm truncate text-[var(--ink-muted)]">
                            {user.email || (user.handle ? `@${user.handle}` : user.id)}
                          </div>
                        </div>
                      </div>
                      <div className="t-sm mt-2 flex flex-wrap items-center gap-1.5 text-[var(--ink-secondary)]">
                        <span className="rounded-md bg-[var(--bg-subtle)] px-2 py-0.5">
                          {user.is_admin ? '管理员' : '开发者'}
                        </span>
                      </div>
                    </div>

                    <div className="space-y-0.5 pt-1.5">
                      <div className={isDetailMode ? 'space-y-0.5' : 'space-y-0.5 md:hidden'}>
                        <button
                          type="button"
                          aria-current={view === 'gallery' ? 'page' : undefined}
                          onClick={() => {
                            setUserMenuOpen(false);
                            onNavigate('gallery');
                          }}
                          className={`t-sm flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left font-medium transition-colors ease-studio ${
                            view === 'gallery'
                              ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                              : 'text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
                          }`}
                        >
                          <LayoutGrid className="h-4 w-4 opacity-80" />
                          <span>工具广场</span>
                        </button>
                        <button
                          type="button"
                          aria-current={view === 'console' ? 'page' : undefined}
                          onMouseEnter={() => onPrefetch('console')}
                          onClick={() => {
                            setUserMenuOpen(false);
                            onNavigate('console');
                          }}
                          className={`t-sm flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left font-medium transition-colors ease-studio ${
                            view === 'console'
                              ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                              : 'text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
                          }`}
                        >
                          <Wrench className="h-4 w-4 opacity-80" />
                          <span>创作者工作台</span>
                        </button>
                        <button
                          type="button"
                          aria-current={view === 'mcp' ? 'page' : undefined}
                          onMouseEnter={() => onPrefetch('mcp')}
                          onClick={() => {
                            setUserMenuOpen(false);
                            onNavigate('mcp');
                          }}
                          className={`t-sm flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left font-medium transition-colors ease-studio ${
                            view === 'mcp'
                              ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                              : 'text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
                          }`}
                        >
                          <Bot className="h-4 w-4 opacity-80" />
                          <span>AI 接入</span>
                        </button>
                        <div className="my-1 border-t border-[var(--border-hairline)]" />
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          setUserMenuOpen(false);
                          onOpenProfile();
                        }}
                        className="t-sm flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                      >
                        <UserRound className="h-4 w-4 text-[var(--ink-secondary)]" />
                        <span>个人资料</span>
                      </button>
                      {isAdmin && (
                        <button
                          type="button"
                          onMouseEnter={() => onPrefetch('console')}
                          onClick={() => {
                            setUserMenuOpen(false);
                            if (onOpenConsoleTab) onOpenConsoleTab('admin');
                            else onNavigate('console');
                          }}
                          className="t-sm flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left font-medium text-[var(--accent)] transition-colors ease-studio hover:bg-[var(--accent-soft)]"
                        >
                          <Shield className="h-4 w-4" />
                          <span>管理后台</span>
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => {
                          setUserMenuOpen(false);
                          onLogout();
                        }}
                        className="t-sm flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/6"
                      >
                        <LogOut className="h-4 w-4" />
                        <span>退出登录</span>
                      </button>
                    </div>
                  </div>
                )}
              </div>
            </>
          ) : (
            <Magnet strength={0.18} maxOffset={5}>
              <button
                type="button"
                onMouseEnter={() => onPrefetch('auth')}
                onFocus={() => onPrefetch('auth')}
                onClick={onOpenAuth}
                className="t-sm shrink-0 whitespace-nowrap rounded-lg bg-[var(--ink-primary)] px-3 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 sm:px-4"
              >
                登录 / 注册
              </button>
            </Magnet>
          )}
        </div>
      </div>
    </header>
  );
};
