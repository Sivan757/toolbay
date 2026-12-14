import { useEffect, useMemo, useRef, useState } from 'react';
import { AnimatePresence, MotionConfig, motion } from 'motion/react';
import { ArrowUpRight, ChevronDown, Download, Lock, Plus, Search, Upload, X } from 'lucide-react';
import { api, buildToolURL, getStoredJWT, setStoredJWT } from './api';
import { usePWAInstall } from './pwa';
import { AuthModal } from './components/AuthModal';
import { BrandMark } from './components/BrandMark';
import { CommandPalette } from './components/CommandPalette';
import { CreatorConsoleView } from './components/CreatorConsoleView';
import { MCPView } from './components/MCPView';
import { OAuthAuthorizeView } from './components/OAuthAuthorizeView';
import {
  AmbientDotGrid,
  BlurText,
  ClickSpark,
  Magnet,
  SpotlightCard,
  SpringTabs,
} from './components/motion';
import { PublishSheet } from './components/PublishSheet';
import { ToastProvider, useToast } from './components/Toast';
import { ToolThumbnail } from './components/ToolThumbnail';
import { ToolWorkspace, type WorkspaceTab } from './components/ToolWorkspace';
import type { PublicConfig, QuotaSummary, ToolItem, UserActor } from './types';

type AppView = 'gallery' | 'console' | 'mcp' | 'detail' | 'terms' | 'privacy';

function getCategoryPillClass(category: string): string {
  switch (category) {
    case '官方展示':
      return 'bg-[var(--coral-soft)] text-[var(--coral)]';
    case '能力演示':
      return 'bg-[var(--accent-soft)] text-[var(--accent)]';
    case '效率工具':
      return 'bg-[var(--mint-soft)] text-[var(--ok)]';
    default:
      return 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]';
  }
}

function StudioShell() {
  const { notify } = useToast();
  const { canInstall, promptInstall } = usePWAInstall();
  const [config, setConfig] = useState<PublicConfig | null>(null);
  const [user, setUser] = useState<UserActor | null>(null);
  const [quota, setQuota] = useState<QuotaSummary | null>(null);
  const [routePath, setRoutePath] = useState(() => window.location.pathname);
  const [view, setView] = useState<AppView>(() => {
    const p = window.location.pathname;
    const params = new URLSearchParams(window.location.search);
    if (p === '/console' || params.get('view') === 'console') return 'console';
    if (p === '/terms') return 'terms';
    if (p === '/privacy') return 'privacy';
    return 'gallery';
  });
  const [selectedSlug, setSelectedSlug] = useState('');
  const [detailInitialTab, setDetailInitialTab] = useState<WorkspaceTab>('preview');
  const [detailReturnView, setDetailReturnView] = useState<'gallery' | 'console'>('gallery');
  const [tools, setTools] = useState<ToolItem[]>([]);
  const [scope, setScope] = useState<'all' | 'mine'>('all');
  const [categoryFilter, setCategoryFilter] = useState('全部');
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);

  const [cmdOpen, setCmdOpen] = useState(false);
  const [authModalMode, setAuthModalMode] = useState<'login' | 'register' | null>(null);
  const [initialInviteCode, setInitialInviteCode] = useState('');
  const pendingInviteRef = useRef<string>('');
  const pendingRemixRef = useRef<string>('');
  const remixAuthPromptedRef = useRef(false);

  const [remixSourceSlug, setRemixSourceSlug] = useState('');
  const [remixNewSlug, setRemixNewSlug] = useState('');
  const [remixName, setRemixName] = useState('');
  const [remixVisibility, setRemixVisibility] = useState<'public' | 'private'>('private');
  const [remixSubmitting, setRemixSubmitting] = useState(false);
  const [remixError, setRemixError] = useState('');

  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const userMenuRef = useRef<HTMLDivElement>(null);

  const [publishTarget, setPublishTarget] = useState<ToolItem | null | undefined>(undefined);
  const [droppedFile, setDroppedFile] = useState<File | null>(null);
  const [windowDragging, setWindowDragging] = useState(false);

  const isLoggedIn = Boolean(user);
  const isAdmin = Boolean(user?.is_admin);

  const openRemixModal = (sourceSlug: string) => {
    const normalized = sourceSlug.trim().toLowerCase();
    if (!normalized) return;
    setRemixSourceSlug(normalized);
    setRemixNewSlug(`${normalized}-copy`);
    setRemixName('');
    setRemixVisibility('private');
    setRemixError('');
  };

  const bootstrap = async (nextScope: 'all' | 'mine' = scope) => {
    setLoading(true);
    try {
      const cfg = await api.getPublicConfig();
      setConfig(cfg);
      if (getStoredJWT()) {
        try {
          const me = await api.checkMe();
          setUser(me.user);
          setQuota(me.quota ?? null);
          pendingInviteRef.current = '';
          const res = await api.listTools(nextScope);
          setTools(res.items);
          if (pendingRemixRef.current) {
            const targetRemix = pendingRemixRef.current;
            pendingRemixRef.current = '';
            remixAuthPromptedRef.current = false;
            openRemixModal(targetRemix);
          }
          setLoading(false);
          return;
        } catch {
          setStoredJWT('');
        }
      }
      setUser(null);
      setQuota(null);
      setScope('all');
      if (pendingInviteRef.current) {
        setInitialInviteCode(pendingInviteRef.current);
        setAuthModalMode('register');
        pendingInviteRef.current = '';
      } else if (pendingRemixRef.current && !remixAuthPromptedRef.current) {
        remixAuthPromptedRef.current = true;
        setAuthModalMode('login');
        notify('请先登录或注册账号以复刻此微应用', 'info');
      }
      const res = await api.listPublicTools();
      setTools(res.items);
    } finally {
      setLoading(false);
    }
  };

  const navigateToView = (nextView: AppView) => {
    setView(nextView);
    const targetPath =
      nextView === 'console'
        ? '/console'
        : nextView === 'terms'
          ? '/terms'
          : nextView === 'privacy'
            ? '/privacy'
            : null;
    if (targetPath) {
      if (window.location.pathname !== targetPath) {
        window.history.pushState({}, '', targetPath);
        setRoutePath(targetPath);
      }
    } else if (
      window.location.pathname === '/console' ||
      window.location.pathname === '/terms' ||
      window.location.pathname === '/privacy'
    ) {
      window.history.pushState({}, '', '/');
      setRoutePath('/');
    }
    window.scrollTo({ top: 0, behavior: 'auto' });
  };

  const openToolDetail = (
    slug: string,
    tab: WorkspaceTab = 'preview',
    returnTo: 'gallery' | 'console' = 'gallery'
  ) => {
    setSelectedSlug(slug);
    setDetailInitialTab(tab);
    setDetailReturnView(returnTo);
    navigateToView('detail');
  };

  useEffect(() => {
    const url = new URL(window.location.href);
    const inviteParam = (url.searchParams.get('invite') || '').trim().toUpperCase();
    const remixParam = (url.searchParams.get('remix') || '').trim().toLowerCase();
    let changedUrl = false;
    if (inviteParam) {
      pendingInviteRef.current = inviteParam;
      url.searchParams.delete('invite');
      changedUrl = true;
    }
    if (remixParam) {
      pendingRemixRef.current = remixParam;
      url.searchParams.delete('remix');
      changedUrl = true;
    }
    if (changedUrl) {
      const nextSearch = url.searchParams.toString();
      const nextUrl = `${url.pathname}${nextSearch ? `?${nextSearch}` : ''}${url.hash}`;
      window.history.replaceState({}, '', nextUrl);
    }

    void bootstrap('all');
    const onPopState = () => {
      const p = window.location.pathname;
      setRoutePath(p);
      if (p === '/console') {
        setView('console');
      } else if (p === '/terms') {
        setView('terms');
      } else if (p === '/privacy') {
        setView('privacy');
      } else if (p === '/') {
        setView((cur) =>
          cur === 'console' || cur === 'detail' || cur === 'terms' || cur === 'privacy'
            ? 'gallery'
            : cur
        );
      }
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  useEffect(() => {
    if ((view === 'terms' || view === 'privacy') && config) {
      window.location.replace(buildToolURL(config, view));
    }
  }, [view, config]);

  useEffect(() => {
    if (!userMenuOpen) return;
    const onDocClick = (e: MouseEvent) => {
      if (userMenuRef.current && !userMenuRef.current.contains(e.target as Node)) {
        setUserMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', onDocClick);
    return () => document.removeEventListener('mousedown', onDocClick);
  }, [userMenuOpen]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdOpen((v) => !v);
      }
      if (e.key === 'Escape') {
        setCmdOpen(false);
        setUserMenuOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => {
    let dragDepth = 0;
    const hasFiles = (e: DragEvent) =>
      Array.from(e.dataTransfer?.types || []).includes('Files');

    const onDragEnter = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      dragDepth++;
      setWindowDragging(true);
    };
    const onDragOver = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
    };
    const onDragLeave = () => {
      dragDepth = Math.max(0, dragDepth - 1);
      if (dragDepth === 0) setWindowDragging(false);
    };
    const onDrop = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      dragDepth = 0;
      setWindowDragging(false);
      const file = e.dataTransfer?.files?.[0];
      if (!file) return;
      if (!/\.(html?|zip)$/i.test(file.name)) {
        notify('仅支持拖入 .html 或 .zip 前端包', 'error');
        return;
      }
      setDroppedFile(file);
      if (!isLoggedIn) {
        setAuthModalMode('login');
        notify('请先登录或注册账号后完成发布', 'info');
      } else {
        setPublishTarget(null);
      }
    };

    window.addEventListener('dragenter', onDragEnter);
    window.addEventListener('dragover', onDragOver);
    window.addEventListener('dragleave', onDragLeave);
    window.addEventListener('drop', onDrop);
    return () => {
      window.removeEventListener('dragenter', onDragEnter);
      window.removeEventListener('dragover', onDragOver);
      window.removeEventListener('dragleave', onDragLeave);
      window.removeEventListener('drop', onDrop);
    };
  }, [isLoggedIn, notify]);

  const categories = useMemo(() => {
    const set = new Set<string>(['全部']);
    for (const t of tools) {
      if (t.category) set.add(t.category);
    }
    return Array.from(set);
  }, [tools]);

  const filteredTools = useMemo(() => {
    const q = search.trim().toLowerCase();
    return tools.filter((t) => {
      if (categoryFilter !== '全部' && t.category !== categoryFilter) return false;
      if (!q) return true;
      return (
        t.name.toLowerCase().includes(q) ||
        t.slug.toLowerCase().includes(q) ||
        (t.owner_name || '').toLowerCase().includes(q) ||
        t.description.toLowerCase().includes(q)
      );
    });
  }, [tools, categoryFilter, search]);

  const handleScopeChange = async (nextScope: 'all' | 'mine') => {
    setScope(nextScope);
    setCategoryFilter('全部');
    await bootstrap(nextScope);
  };

  const handleLogout = async () => {
    setStoredJWT('');
    setUser(null);
    setQuota(null);
    setUserMenuOpen(false);
    setScope('all');
    navigateToView('gallery');
    notify('已退出登录', 'info');
    await bootstrap('all');
  };

  const handleRemixSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!remixSourceSlug) return;
    const normalizedSlug = remixNewSlug.trim().toLowerCase();
    if (!/^[a-z0-9][a-z0-9-]{1,79}$/.test(normalizedSlug)) {
      setRemixError('新应用标识需以小写字母或数字开头，长度 2-80 位，仅支持小写字母、数字和连字符 -');
      return;
    }

    setRemixSubmitting(true);
    setRemixError('');
    try {
      const res = await api.remixTool(remixSourceSlug, {
        new_slug: normalizedSlug,
        ...(remixName.trim() ? { name: remixName.trim() } : {}),
        visibility: remixVisibility,
      });
      setRemixSourceSlug('');
      notify(`已成功复刻「${res.tool.name}」`, 'success');
      openToolDetail(res.tool.slug, 'preview', 'gallery');
      void bootstrap(scope);
    } catch (err) {
      setRemixError(err instanceof Error ? err.message : '复刻微应用失败');
    } finally {
      setRemixSubmitting(false);
    }
  };

  const activeNavTab: 'gallery' | 'console' | 'mcp' =
    view === 'console' ? 'console' : view === 'mcp' ? 'mcp' : 'gallery';
  const navOptions: { value: 'gallery' | 'console' | 'mcp'; label: string }[] = [
    { value: 'gallery', label: '工具' },
    ...(isLoggedIn ? [{ value: 'console' as const, label: '工作台' }] : []),
    { value: 'mcp', label: 'AI 接入' },
  ];
  const avatarInitial = (user?.name || user?.email || 'U').slice(0, 1).toUpperCase();
  const isOAuthRoute =
    routePath === '/oauth/authorize' ||
    routePath === '/device' ||
    routePath === '/oauth/sandbox';

  if (isOAuthRoute) {
    return (
      <>
        <OAuthAuthorizeView
          mode={routePath === '/device' ? 'device' : routePath === '/oauth/sandbox' ? 'sandbox' : 'pkce'}
          user={user}
          onNeedLogin={() => setAuthModalMode('login')}
          onBackHome={() => {
            window.history.pushState({}, '', '/');
            setRoutePath('/');
          }}
        />
        <AnimatePresence>
          {authModalMode && (
            <AuthModal
              config={config}
              initialMode={authModalMode}
              initialInviteCode={initialInviteCode}
              onClose={() => {
                setAuthModalMode(null);
                setInitialInviteCode('');
              }}
              onSuccess={() => {
                setAuthModalMode(null);
                setInitialInviteCode('');
                void bootstrap('all');
              }}
            />
          )}
        </AnimatePresence>
      </>
    );
  }

  return (
    <div className="min-h-screen bg-[var(--bg-canvas)] text-[var(--ink-primary)]">
      {/* Single-line calm header */}
      <header className="sticky top-0 z-30 h-14 border-b border-[var(--border-hairline)] bg-[var(--bg-surface)]/92 backdrop-blur-md">
        <div className="mx-auto flex h-full max-w-[1400px] items-center justify-between gap-2 px-4 sm:gap-4 sm:px-6">
          <div className="flex min-w-0 items-center gap-4 sm:gap-6">
            <Magnet strength={0.14} maxOffset={3}>
              <button
                type="button"
                onClick={() => navigateToView('gallery')}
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
                onChange={(v) => navigateToView(v)}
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

          <div className="flex items-center gap-1.5 sm:gap-2.5 shrink-0">
            {isLoggedIn && (
              <button
                type="button"
                onClick={() => navigateToView(view === 'console' ? 'gallery' : 'console')}
                className="t-sm md:hidden shrink-0 whitespace-nowrap rounded-lg px-2 py-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
              >
                {view === 'console' ? '广场' : '工作台'}
              </button>
            )}
            <button
              type="button"
              onClick={() => navigateToView(view === 'mcp' ? 'gallery' : 'mcp')}
              className="t-sm md:hidden shrink-0 whitespace-nowrap rounded-lg px-2 py-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              {view === 'mcp' ? '广场' : 'AI 接入'}
            </button>

            {canInstall && (
              <button
                type="button"
                onClick={async () => {
                  const outcome = await promptInstall();
                  if (outcome === 'accepted') {
                    notify('已将兔贝 ToolBay 添加到桌面', 'success');
                  }
                }}
                title="安装兔贝 ToolBay 到桌面"
                className="t-sm inline-flex shrink-0 whitespace-nowrap items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
              >
                <Download className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">安装应用</span>
              </button>
            )}

            <button
              type="button"
              onClick={() => setCmdOpen(true)}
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
                    onClick={() => {
                      setDroppedFile(null);
                      setPublishTarget(null);
                    }}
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

                  <AnimatePresence>
                    {userMenuOpen && (
                      <motion.div
                        initial={{ opacity: 0, y: 6, scale: 0.97 }}
                        animate={{ opacity: 1, y: 0, scale: 1 }}
                        exit={{ opacity: 0, y: 4, scale: 0.97 }}
                        transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
                        className="absolute right-0 top-full z-40 mt-2 w-60 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2 shadow-xl"
                      >
                        <div className="border-b border-[var(--border-hairline)] px-3 py-2.5">
                          <div className="t-body truncate font-semibold text-[var(--ink-primary)]">
                            {user.name}
                          </div>
                          <div className="t-sm truncate text-[var(--ink-muted)]">{user.email}</div>
                          <div className="t-sm mt-1 text-[var(--ink-secondary)]">
                            身份：{user.is_admin ? '平台管理员' : '团队成员'}
                          </div>
                        </div>

                        <div className="pt-1.5 space-y-0.5">
                          <button
                            type="button"
                            onClick={() => {
                              setUserMenuOpen(false);
                              navigateToView('console');
                            }}
                            className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                          >
                            我的工作台
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              setUserMenuOpen(false);
                              navigateToView('gallery');
                              void handleScopeChange('mine');
                            }}
                            className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                          >
                            我创建的工具
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              setUserMenuOpen(false);
                              navigateToView('mcp');
                            }}
                            className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                          >
                            AI 接入与授权
                          </button>
                          <button
                            type="button"
                            onClick={() => void handleLogout()}
                            className="t-sm flex w-full items-center rounded-lg px-3 py-2 text-left text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/5"
                          >
                            退出登录
                          </button>
                        </div>
                      </motion.div>
                    )}
                  </AnimatePresence>
                </div>
              </>
            ) : (
              <Magnet strength={0.18} maxOffset={5}>
                <button
                  type="button"
                  onClick={() => setAuthModalMode('login')}
                  className="t-sm shrink-0 whitespace-nowrap rounded-lg bg-[var(--ink-primary)] px-3 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 sm:px-4"
                >
                  登录 / 注册
                </button>
              </Magnet>
            )}
          </div>
        </div>
      </header>

      {/* Main content */}
      {view === 'gallery' && (
        <main className="relative overflow-hidden">
          <AmbientDotGrid />

          <div className="relative mx-auto max-w-[1400px] px-4 py-8 sm:px-6 sm:py-10">
            <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[var(--border-hairline)] pb-6">
              <div>
                <BlurText text="兔贝微应用广场" as="h1" className="t-display" />
                <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
                  拖入单页 HTML 或让 AI 一句话直发，1 秒拥有独立域名与云端存储
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-3">
                {isLoggedIn && (
                  <SpringTabs
                    layoutId="gallery-scope"
                    size="sm"
                    value={scope}
                    onChange={(s) => void handleScopeChange(s)}
                    options={[
                      { value: 'all', label: '全部广场' },
                      { value: 'mine', label: '我的工具' },
                    ]}
                  />
                )}

                {categories.length > 1 && (
                  <SpringTabs
                    layoutId="gallery-cat"
                    size="sm"
                    value={categoryFilter}
                    onChange={setCategoryFilter}
                    options={categories.map((cat) => ({ value: cat, label: cat }))}
                  />
                )}

                <div className="relative">
                  <Search className="absolute left-3 top-2.5 h-4 w-4 text-[var(--ink-muted)]" />
                  <input
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="筛选工具..."
                    className="t-sm w-48 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-9 pr-3 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none sm:w-56"
                  />
                </div>
              </div>
            </div>

            {loading ? (
              <div className="grid grid-cols-1 gap-6 pt-8 md:grid-cols-2 lg:grid-cols-3">
                {[1, 2, 3].map((n) => (
                  <div
                    key={n}
                    className="overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]"
                  >
                    <div className="aspect-[16/10] bg-[var(--bg-subtle)]" />
                    <div className="space-y-2 p-5">
                      <div className="h-5 w-40 rounded bg-[var(--bg-subtle)]" />
                      <div className="h-4 w-full rounded bg-[var(--bg-subtle)]" />
                    </div>
                  </div>
                ))}
              </div>
            ) : filteredTools.length === 0 ? (
              <div className="mt-10 rounded-2xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-surface)] px-6 py-20 text-center">
                <p className="t-heading">
                  {scope === 'mine' ? '你还没有发布过自己的工具' : '还没有符合条件的微应用'}
                </p>
                <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
                  直接将 .html 文件拖到页面任意位置，即可立刻生成可分享的在线工具。
                </p>
              </div>
            ) : (
              <div className="grid grid-cols-1 gap-6 pt-8 md:grid-cols-2 lg:grid-cols-3">
                {filteredTools.map((tool, index) => {
                  const liveURL = buildToolURL(config, tool.slug);
                  const categoryLabel = tool.category || '效率工具';
                  const lifecycleLabel =
                    tool.lifecycle_status === 'archived'
                      ? '已归档'
                      : tool.lifecycle_status === 'sunsetting'
                        ? '计划下线'
                        : tool.lifecycle_status === 'offline'
                          ? '已下线'
                          : null;
                  const metaParts = [
                    `v${tool.active_version}`,
                    tool.owner_name || null,
                    tool.views_7d && tool.views_7d > 0 ? `近7日 ${tool.views_7d} 浏览` : null,
                    tool.can_manage ? `${tool.row_count || 0} 条记录` : null,
                  ].filter(Boolean);

                  return (
                    <SpotlightCard key={tool.id} index={index}>
                      <a
                        href={liveURL}
                        target="_blank"
                        rel="noreferrer"
                        aria-label={`打开 ${tool.name}`}
                        className="block w-full text-left focus:outline-none"
                      >
                        <ToolThumbnail
                          src={liveURL}
                          title={tool.name}
                          hasPasscode={tool.has_passcode}
                          eager={index < 6}
                        />
                      </a>

                      <div className="flex flex-1 flex-col p-5">
                        <div className="flex items-start justify-between gap-3">
                          <a
                            href={liveURL}
                            target="_blank"
                            rel="noreferrer"
                            className="t-heading flex min-w-0 items-center gap-1.5 text-left transition-colors ease-studio group-hover:text-[var(--accent)]"
                          >
                            <span className="truncate">{tool.name}</span>
                            {tool.has_passcode && (
                              <Lock
                                className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]"
                                aria-label="口令保护"
                              />
                            )}
                          </a>
                          <a
                            href={liveURL}
                            target="_blank"
                            rel="noreferrer"
                            aria-label={`在新窗口打开 ${tool.name}`}
                            className="shrink-0 rounded-md p-1 text-[var(--ink-muted)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                          >
                            <ArrowUpRight className="h-4 w-4" />
                          </a>
                        </div>

                        <p className="t-body mt-1.5 line-clamp-2 text-[var(--ink-secondary)]">
                          {tool.description || '独立运行在安全沙箱中的单页微应用'}
                        </p>

                        <div className="mt-3 flex flex-wrap items-center gap-1.5">
                          {tool.pinned && (
                            <span className="inline-flex items-center rounded-md bg-[var(--amber-soft)] px-2 py-0.5 text-[11px] font-semibold text-[var(--warn)]">
                              置顶
                            </span>
                          )}
                          <span
                            className={`inline-flex items-center rounded-md px-2 py-0.5 text-[11px] font-semibold ${getCategoryPillClass(categoryLabel)}`}
                          >
                            {categoryLabel}
                          </span>
                          {lifecycleLabel && (
                            <span
                              className={`inline-flex items-center rounded-md px-2 py-0.5 text-[11px] font-semibold ${
                                tool.lifecycle_status === 'sunsetting'
                                  ? 'bg-[var(--amber-soft)] text-[var(--warn)]'
                                  : tool.lifecycle_status === 'offline'
                                    ? 'bg-[var(--danger)]/10 text-[var(--danger)]'
                                    : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                              }`}
                            >
                              {lifecycleLabel}
                            </span>
                          )}
                          {tool.visibility === 'private' && (
                            <span className="inline-flex items-center rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 text-[11px] font-medium text-[var(--ink-secondary)]">
                              仅直链
                            </span>
                          )}
                        </div>

                        <div className="t-sm t-num mt-auto flex items-center justify-between gap-2 pt-3.5 text-[var(--ink-muted)]">
                          <span className="min-w-0 truncate">{metaParts.join(' · ')}</span>
                          {tool.can_manage && (
                            <button
                              type="button"
                              onClick={() => openToolDetail(tool.slug, 'analytics', 'gallery')}
                              className="shrink-0 rounded-md px-2 py-0.5 font-medium text-[var(--accent)] transition-colors ease-studio hover:bg-[var(--accent)]/8"
                            >
                              管理
                            </button>
                          )}
                        </div>
                      </div>
                    </SpotlightCard>
                  );
                })}
              </div>
            )}
          </div>

          <footer className="border-t border-[var(--border-hairline)]">
            <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-3 px-4 py-6 sm:px-6">
              <div className="flex items-center gap-2 text-[var(--ink-muted)]">
                <BrandMark size={20} />
                <p className="t-sm">兔贝 ToolBay · 轻量化微应用创意工坊</p>
              </div>
              <div className="t-sm flex flex-wrap items-center gap-4 text-[var(--ink-secondary)]">
                <a
                  href="/explore"
                  className="hover:text-[var(--ink-primary)] hover:underline"
                >
                  专题目录
                </a>
                <a
                  href={buildToolURL(config, 'home')}
                  target="_blank"
                  rel="noreferrer"
                  className="hover:text-[var(--ink-primary)] hover:underline"
                >
                  官方首页
                </a>
                <a
                  href={config ? buildToolURL(config, 'terms') : '/terms'}
                  target="_blank"
                  rel="noreferrer"
                  className="hover:text-[var(--ink-primary)] hover:underline"
                >
                  用户服务协议
                </a>
                <a
                  href={config ? buildToolURL(config, 'privacy') : '/privacy'}
                  target="_blank"
                  rel="noreferrer"
                  className="hover:text-[var(--ink-primary)] hover:underline"
                >
                  隐私保护政策
                </a>
              </div>
            </div>
          </footer>
        </main>
      )}

      {view === 'console' &&
        (isLoggedIn ? (
          <CreatorConsoleView
            config={config}
            isAdmin={isAdmin}
            onOpenTool={(slug, tab) => openToolDetail(slug, tab || 'preview', 'console')}
            onOpenPublish={() => {
              setDroppedFile(null);
              setPublishTarget(null);
            }}
          />
        ) : (
          <main className="mx-auto max-w-md px-4 py-20 text-center">
            <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8">
              <p className="t-heading">请先登录以打开兔贝工作台</p>
              <p className="t-body mt-2 text-[var(--ink-secondary)]">
                登录后可集中管理你的微应用、查看访问统计与处理用户反馈。
              </p>
              <div className="mt-6 flex items-center justify-center gap-2.5">
                <button
                  type="button"
                  onClick={() => navigateToView('gallery')}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)]"
                >
                  返回广场
                </button>
                <button
                  type="button"
                  onClick={() => setAuthModalMode('login')}
                  className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white"
                >
                  立即登录
                </button>
              </div>
            </div>
          </main>
        ))}

      {view === 'mcp' && (
        <MCPView isLoggedIn={isLoggedIn} onNeedLogin={() => setAuthModalMode('login')} />
      )}

      {(view === 'terms' || view === 'privacy') && (() => {
        const target = config ? buildToolURL(config, view) : `/${view}`;
        const docLabel = view === 'privacy' ? '隐私保护政策' : '用户服务协议';
        return (
          <main className="mx-auto max-w-md px-4 py-20 text-center">
            <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8">
              <p className="t-heading">正在前往{docLabel}…</p>
              <p className="t-body mt-2 text-[var(--ink-secondary)]">
                平台条款已托管为独立微应用页面，若浏览器未自动跳转，请点击下方按钮打开。
              </p>
              <div className="mt-6 flex items-center justify-center gap-2.5">
                <button
                  type="button"
                  onClick={() => navigateToView('gallery')}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                >
                  返回广场
                </button>
                <a
                  href={target}
                  className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                >
                  立即前往
                </a>
              </div>
            </div>
          </main>
        );
      })()}

      {view === 'detail' && selectedSlug && (
        <ToolWorkspace
          slug={selectedSlug}
          config={config}
          isLoggedIn={isLoggedIn}
          isAdmin={isAdmin}
          initialTab={detailInitialTab}
          onBack={() => {
            navigateToView(detailReturnView);
            void bootstrap(scope);
          }}
          onOpenPublishModal={(t) => {
            setDroppedFile(null);
            setPublishTarget(t);
          }}
          onDeleted={() => {
            navigateToView(detailReturnView);
            void bootstrap(scope);
          }}
        />
      )}

      {/* Global drag-and-drop overlay */}
      <AnimatePresence>
        {windowDragging && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className="pointer-events-none fixed inset-0 z-[110] flex items-center justify-center bg-[var(--bg-canvas)]/90 p-6 backdrop-blur-xs"
          >
            <motion.div
              initial={{ scale: 0.96, opacity: 0 }}
              animate={{ scale: 1, opacity: 1 }}
              exit={{ scale: 0.96, opacity: 0 }}
              transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
              className="flex flex-col items-center rounded-3xl border-2 border-dashed border-[var(--accent)] bg-[var(--bg-surface)] px-12 py-14 text-center shadow-2xl"
            >
              <Upload className="h-8 w-8 text-[var(--accent)]" />
              <p className="t-heading mt-3">松开即可发布到 兔贝 ToolBay</p>
              <p className="t-body mt-1 text-[var(--ink-secondary)]">
                支持单个 .html 文件或纯前端构建 .zip 压缩包
              </p>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>

      {/* Command Palette */}
      <CommandPalette
        open={cmdOpen}
        tools={tools}
        isAdmin={isLoggedIn}
        onClose={() => setCmdOpen(false)}
        onSelectTool={(slug) => openToolDetail(slug, 'preview', 'gallery')}
        onOpenPublish={() => {
          setDroppedFile(null);
          setPublishTarget(null);
        }}
        onOpenMCP={() => navigateToView('mcp')}
      />

      {/* Login & Registration Modal */}
      <AnimatePresence>
        {authModalMode && (
          <AuthModal
            config={config}
            initialMode={authModalMode}
            initialInviteCode={initialInviteCode}
            onClose={() => {
              setAuthModalMode(null);
              setInitialInviteCode('');
              pendingRemixRef.current = '';
              remixAuthPromptedRef.current = false;
            }}
            onSuccess={() => {
              setAuthModalMode(null);
              setInitialInviteCode('');
              void bootstrap(scope);
              if (droppedFile) {
                setPublishTarget(null);
              }
            }}
          />
        )}
      </AnimatePresence>

      {/* Publish Sheet */}
      <AnimatePresence>
        {publishTarget !== undefined && (
          <PublishSheet
            existingTool={publishTarget}
            initialFile={droppedFile}
            isAdmin={isAdmin}
            quota={quota}
            onClose={() => {
              setPublishTarget(undefined);
              setDroppedFile(null);
            }}
            onPublished={(tool) => {
              setPublishTarget(undefined);
              setDroppedFile(null);
              openToolDetail(tool.slug, 'preview', view === 'console' ? 'console' : 'gallery');
              void bootstrap(scope);
            }}
          />
        )}
      </AnimatePresence>

      {/* Remix Modal */}
      <AnimatePresence>
        {remixSourceSlug && (
          <motion.div
            onClick={() => !remixSubmitting && setRemixSourceSlug('')}
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className="fixed inset-0 z-[85] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[2px]"
          >
            <motion.form
              onClick={(e) => e.stopPropagation()}
              onSubmit={handleRemixSubmit}
              initial={{ opacity: 0, y: 10, scale: 0.97 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 6, scale: 0.97 }}
              transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
              className="w-full max-w-md space-y-4 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl"
            >
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h2 className="t-heading">复刻微应用源码</h2>
                  <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                    基于 <span className="t-mono font-medium text-[var(--ink-primary)]">{remixSourceSlug}</span> 创建属于你的独立副本（不包含原作者线上数据）。
                  </p>
                </div>
                <button
                  type="button"
                  disabled={remixSubmitting}
                  onClick={() => setRemixSourceSlug('')}
                  aria-label="关闭复刻窗口"
                  className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)] disabled:opacity-50"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  新应用标识（Slug）
                </label>
                <input
                  required
                  value={remixNewSlug}
                  onChange={(e) => {
                    setRemixNewSlug(e.target.value.toLowerCase());
                    if (remixError) setRemixError('');
                  }}
                  placeholder={`${remixSourceSlug}-copy`}
                  spellCheck={false}
                  autoCapitalize="none"
                  className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                />
                <p className="t-sm mt-1 text-[var(--ink-muted)]">
                  仅限小写字母、数字和连字符 -，长度 2-80 位。
                </p>
              </div>

              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  应用名称（可选）
                </label>
                <input
                  value={remixName}
                  onChange={(e) => setRemixName(e.target.value)}
                  placeholder="留空则保留原作者名称 + (复刻)"
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  可见范围
                </label>
                <select
                  value={remixVisibility}
                  onChange={(e) => setRemixVisibility(e.target.value as 'public' | 'private')}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                >
                  <option value="private">私密（仅直链可访问）</option>
                  <option value="public">公开（展示在广场）</option>
                </select>
              </div>

              {remixError && <p className="t-sm text-[var(--danger)]">{remixError}</p>}

              <div className="flex items-center justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  disabled={remixSubmitting}
                  onClick={() => setRemixSourceSlug('')}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={remixSubmitting}
                  className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
                >
                  {remixSubmitting ? '创建中...' : '创建我的副本'}
                </button>
              </div>
            </motion.form>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

export function App() {
  return (
    <MotionConfig reducedMotion="user">
      <ClickSpark>
        <ToastProvider>
          <StudioShell />
        </ToastProvider>
      </ClickSpark>
    </MotionConfig>
  );
}

export default App;
