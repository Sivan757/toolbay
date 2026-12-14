import React, { useEffect, useRef, useState } from 'react';
import { ArrowUpRight, ChevronDown, Download, Loader2, Plus, Search } from 'lucide-react';
import type { AppView } from '../hooks/useStudioRouter';
import { usePWAInstall } from '../pwa';
import type { UserActor } from '../types';
import { BrandMark } from './BrandMark';
import { Magnet, SpringTabs } from './motion';
import { useToast } from './Toast';

interface StudioHeaderProps {
  view: AppView;
  user: UserActor | null;
  onNavigate: (view: AppView) => void;
  onOpenCmd: () => void;
  onOpenAuth: () => void;
  onOpenPublish: () => void;
  onSelectMine: () => void;
  onLogout: () => void;
  onPrefetch: (target: 'console' | 'mcp' | 'cmd' | 'auth' | 'publish') => void;
}

export const StudioHeader: React.FC<StudioHeaderProps> = ({
  view,
  user,
  onNavigate,
  onOpenCmd,
  onOpenAuth,
  onOpenPublish,
  onSelectMine,
  onLogout,
  onPrefetch,
}) => {
  const { notify } = useToast();
  const { canInstall, installing, promptInstall } = usePWAInstall();
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const userMenuRef = useRef<HTMLDivElement>(null);

  const isLoggedIn = Boolean(user);
  const isAdmin = Boolean(user?.is_admin);
  const activeNavTab: 'gallery' | 'console' | 'mcp' =
    view === 'console' ? 'console' : view === 'mcp' ? 'mcp' : 'gallery';
  const navOptions: { value: 'gallery' | 'console' | 'mcp'; label: string }[] = [
    { value: 'gallery', label: '工具' },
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
      <div className="mx-auto flex h-full max-w-[1400px] items-center justify-between gap-2 px-4 sm:gap-4 sm:px-6">
        <div className="flex min-w-0 items-center gap-4 sm:gap-6">
          <Magnet strength={0.14} maxOffset={3}>
            <button
              type="button"
              onClick={() => onNavigate('gallery')}
              className="tubei-ear-hover flex items-center text-left"
            >
              <BrandMark size={26} showWordmark />
            </button>
          </Magnet>

          <nav className="hidden md:flex items-center gap-2">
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
            {isAdmin && (
              <a
                href="/_/"
                target="_blank"
                rel="noreferrer"
                className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:text-[var(--ink-primary)]"
              >
                底层数据 <ArrowUpRight className="h-3.5 w-3.5" />
              </a>
            )}
          </nav>
        </div>

        <div className="flex shrink-0 items-center gap-1.5 sm:gap-2.5">
          {isLoggedIn && (
            <button
              type="button"
              onMouseEnter={() => onPrefetch('console')}
              onClick={() => onNavigate(view === 'console' ? 'gallery' : 'console')}
              className="t-sm md:hidden shrink-0 whitespace-nowrap rounded-lg px-2 py-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              {view === 'console' ? '广场' : '工作台'}
            </button>
          )}
          <button
            type="button"
            onMouseEnter={() => onPrefetch('mcp')}
            onClick={() => onNavigate(view === 'mcp' ? 'gallery' : 'mcp')}
            className="t-sm md:hidden shrink-0 whitespace-nowrap rounded-lg px-2 py-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
          >
            {view === 'mcp' ? '广场' : 'AI 接入'}
          </button>

          {(canInstall || installing) && (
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
              className="t-sm inline-flex shrink-0 whitespace-nowrap items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:cursor-wait disabled:opacity-75"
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
              <Magnet strength={0.18} maxOffset={5}>
                <button
                  type="button"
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

              <div ref={userMenuRef} className="relative">
                <button
                  type="button"
                  onClick={() => setUserMenuOpen((v) => !v)}
                  aria-label="用户菜单"
                  className="t-sm inline-flex items-center gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
                >
                  <span className="flex h-5 w-5 items-center justify-center rounded-md bg-[var(--ink-primary)] text-[13px] font-semibold text-white">
                    {avatarInitial}
                  </span>
                  <span className="hidden sm:inline max-w-[110px] truncate">{user.name}</span>
                  <ChevronDown className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                </button>

                {userMenuOpen && (
                  <div className="tb-animate-slide-up absolute right-0 top-full z-40 mt-2 w-60 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2 shadow-xl">
                    <div className="border-b border-[var(--border-hairline)] px-3 py-2.5">
                      <div className="t-body truncate font-semibold text-[var(--ink-primary)]">
                        {user.name}
                      </div>
                      <div className="t-sm truncate text-[var(--ink-muted)]">{user.email}</div>
                      <div className="t-sm mt-1 text-[var(--ink-secondary)]">
                        身份：{user.is_admin ? '平台管理员' : '团队成员'}
                      </div>
                    </div>

                    <div className="space-y-0.5 pt-1.5">
                      <button
                        type="button"
                        onMouseEnter={() => onPrefetch('console')}
                        onClick={() => {
                          setUserMenuOpen(false);
                          onNavigate('console');
                        }}
                        className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                      >
                        我的工作台
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setUserMenuOpen(false);
                          onSelectMine();
                        }}
                        className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                      >
                        我创建的工具
                      </button>
                      <button
                        type="button"
                        onMouseEnter={() => onPrefetch('mcp')}
                        onClick={() => {
                          setUserMenuOpen(false);
                          onNavigate('mcp');
                        }}
                        className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                      >
                        AI 接入与授权
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setUserMenuOpen(false);
                          onLogout();
                        }}
                        className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/5"
                      >
                        退出登录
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
