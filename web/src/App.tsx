import { Suspense, lazy, useCallback, useEffect, useState } from 'react';
import { Upload } from 'lucide-react';
import { useStudioRouter } from './hooks/useStudioRouter';
import { useStudioSession } from './hooks/useStudioSession';
import type { ConsoleTab } from './components/CreatorConsoleView';
import { GalleryView } from './components/GalleryView';
import { StudioHeader } from './components/StudioHeader';
import { ClickSpark } from './components/motion';
import { ToastProvider, useToast } from './components/Toast';
import type { ToolItem } from './types';

const loadCreatorConsoleView = () => import('./components/CreatorConsoleView');
const loadToolWorkspace = () => import('./components/ToolWorkspace');
const loadMCPView = () => import('./components/MCPView');
const loadOAuthAuthorizeView = () => import('./components/OAuthAuthorizeView');
const loadOIDCCallbackView = () => import('./components/OIDCCallbackView');
const loadAuthModal = () => import('./components/AuthModal');
const loadProfileModal = () => import('./components/ProfileModal');
const loadPublishSheet = () => import('./components/PublishSheet');
const loadCommandPalette = () => import('./components/CommandPalette');
const loadRemixModal = () => import('./components/RemixModal');
const loadLegalDocView = () => import('./components/LegalDocView');

const CreatorConsoleView = lazy(() =>
  loadCreatorConsoleView().then((m) => ({ default: m.CreatorConsoleView }))
);
const ToolWorkspace = lazy(() =>
  loadToolWorkspace().then((m) => ({ default: m.ToolWorkspace }))
);
const MCPView = lazy(() => loadMCPView().then((m) => ({ default: m.MCPView })));
const OAuthAuthorizeView = lazy(() =>
  loadOAuthAuthorizeView().then((m) => ({ default: m.OAuthAuthorizeView }))
);
const OIDCCallbackView = lazy(() =>
  loadOIDCCallbackView().then((m) => ({ default: m.OIDCCallbackView }))
);
const AuthModal = lazy(() => loadAuthModal().then((m) => ({ default: m.AuthModal })));
const ProfileModal = lazy(() => loadProfileModal().then((m) => ({ default: m.ProfileModal })));
const PublishSheet = lazy(() =>
  loadPublishSheet().then((m) => ({ default: m.PublishSheet }))
);
const CommandPalette = lazy(() =>
  loadCommandPalette().then((m) => ({ default: m.CommandPalette }))
);
const RemixModal = lazy(() => loadRemixModal().then((m) => ({ default: m.RemixModal })));
const LegalDocView = lazy(() =>
  loadLegalDocView().then((m) => ({ default: m.LegalDocView }))
);

function ViewFallback() {
  return <div className="t-body py-24 text-center text-[var(--ink-muted)]">正在加载视图...</div>;
}

function StudioShell() {
  const { notify } = useToast();
  const router = useStudioRouter();

  const [cmdOpen, setCmdOpen] = useState(false);
  const [authModalMode, setAuthModalMode] = useState<'login' | 'register' | null>(null);
  const [profileModalOpen, setProfileModalOpen] = useState(false);
  const [initialInviteCode, setInitialInviteCode] = useState('');
  const [remixSourceSlug, setRemixSourceSlug] = useState('');
  const [pendingAuthRemixSlug, setPendingAuthRemixSlug] = useState('');
  const [publishTarget, setPublishTarget] = useState<ToolItem | null | undefined>(undefined);
  const [publishInitialMode, setPublishInitialMode] = useState<'ai' | 'file' | 'paste' | undefined>(undefined);
  const [droppedFile, setDroppedFile] = useState<File | null>(null);
  const [windowDragging, setWindowDragging] = useState(false);
  const [detailTool, setDetailTool] = useState<ToolItem | null>(null);

  const openConsoleTab = useCallback(
    (tab: ConsoleTab) => {
      router.openConsoleTab(tab);
    },
    [router]
  );

  const openRemixModal = useCallback((sourceSlug: string) => {
    const normalized = sourceSlug.trim().toLowerCase();
    if (normalized) setRemixSourceSlug(normalized);
  }, []);

  const handleInviteFound = useCallback((code: string) => {
    setInitialInviteCode(code);
    setAuthModalMode('register');
  }, []);

  const handleRemixNeedAuth = useCallback(() => {
    setAuthModalMode('login');
    notify('请先登录或注册账号以复刻此微应用', 'info');
  }, [notify]);

  const session = useStudioSession({
    skipInitialHydration: router.isOIDCCallbackRoute,
    consumePendingInvite: router.consumePendingInvite,
    consumePendingRemix: router.consumePendingRemix,
    peekPendingRemix: router.peekPendingRemix,
    markRemixAuthPrompted: router.markRemixAuthPrompted,
    onInviteFound: handleInviteFound,
    onRemixReady: openRemixModal,
    onRemixNeedAuth: handleRemixNeedAuth,
  });

  const isLoggedIn = Boolean(session.user);
  const isAdmin = Boolean(session.user?.is_admin);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        void loadCommandPalette();
        setCmdOpen((v) => !v);
      } else if (e.key === 'Escape') {
        setCmdOpen(false);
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

  useEffect(() => {
    if (router.view !== 'detail' || !router.selectedSlug) {
      setDetailTool(null);
      return;
    }
    setDetailTool((prev) => {
      if (prev && prev.slug === router.selectedSlug) return prev;
      return session.tools.find((t) => t.slug === router.selectedSlug) || null;
    });
  }, [router.view, router.selectedSlug, session.tools]);

  const handleLogout = async () => {
    session.clearAuth();
    router.navigateToView('gallery');
    notify('已退出登录', 'info');
    await session.refresh();
  };

  const handlePrefetch = (target: 'console' | 'mcp' | 'cmd' | 'auth' | 'publish') => {
    if (target === 'console') void loadCreatorConsoleView();
    else if (target === 'mcp') void loadMCPView();
    else if (target === 'cmd') void loadCommandPalette();
    else if (target === 'auth') void loadAuthModal();
    else if (target === 'publish') void loadPublishSheet();
  };

  if (router.isOIDCCallbackRoute) {
    return (
      <Suspense fallback={<ViewFallback />}>
        <OIDCCallbackView
          onSuccess={(returnTo, user) => {
            session.setUser(user);
            router.navigateToPath(returnTo);
            void session.refresh();
          }}
          onBackHome={() => {
            router.navigateToPath('/');
            void session.refresh();
          }}
          onOpenAuth={() => setAuthModalMode('login')}
        />
      </Suspense>
    );
  }

  if (router.isOAuthRoute) {
    const oauthReturnTo = `${window.location.pathname}${window.location.search}`;
    return (
      <>
        <Suspense fallback={<ViewFallback />}>
          <OAuthAuthorizeView
            mode={
              router.routePath === '/device'
                ? 'device'
                : router.routePath === '/oauth/sandbox'
                  ? 'sandbox'
                  : 'pkce'
            }
            user={session.user}
            sessionLoading={session.loading}
            onNeedLogin={() => setAuthModalMode('login')}
            onBackHome={router.goHomeFromOAuth}
            onUserUpdated={session.setUser}
            onSwitchAccount={() => {
              session.clearAuth();
              setAuthModalMode('login');
            }}
          />
        </Suspense>
        {authModalMode && (
          <Suspense fallback={null}>
            <AuthModal
              config={session.config}
              initialMode={authModalMode}
              initialInviteCode={initialInviteCode}
              returnTo={oauthReturnTo}
              onClose={() => {
                setAuthModalMode(null);
                setInitialInviteCode('');
              }}
              onSuccess={() => {
                setAuthModalMode(null);
                setInitialInviteCode('');
                void session.refresh();
              }}
            />
          </Suspense>
        )}
      </>
    );
  }

  return (
    <div className="min-h-screen bg-[var(--bg-canvas)] text-[var(--ink-primary)]">
      <StudioHeader
        view={router.view}
        user={session.user}
        detailContext={
          router.view === 'detail' && detailTool
            ? {
                tool: detailTool,
                onBack: () => {
                  router.navigateToView(router.detailReturnView);
                  void session.refresh();
                },
                onOpenWorkspace:
                  isLoggedIn &&
                  detailTool.workspace_id &&
                  session.workspaces.some((w) => w.id === detailTool.workspace_id)
                    ? () => {
                        session.setActiveWorkspaceId(detailTool.workspace_id!);
                        router.openConsoleTab('apps');
                      }
                    : undefined,
              }
            : null
        }
        onOpenConsoleTab={openConsoleTab}
        onNavigate={router.navigateToView}
        onOpenCmd={() => setCmdOpen(true)}
        onOpenAuth={() => setAuthModalMode('login')}
        onOpenProfile={() => setProfileModalOpen(true)}
        onOpenPublish={() => {
          setDroppedFile(null);
          setPublishTarget(null);
        }}
        onLogout={() => void handleLogout()}
        onPrefetch={handlePrefetch}
      />

      {router.view === 'gallery' && (
        <GalleryView
          config={session.config}
          tools={session.tools}
          loading={session.loading}
          onOpenToolDetail={router.openToolDetail}
          onRemixTool={(sourceSlug) => {
            if (!isLoggedIn) {
              setPendingAuthRemixSlug(sourceSlug);
              setAuthModalMode('login');
              notify('请先登录或注册账号以复刻此微应用', 'info');
              return;
            }
            openRemixModal(sourceSlug);
          }}
          onPrefetchWorkspace={() => void loadToolWorkspace()}
        />
      )}

      {router.view === 'console' &&
        (isLoggedIn ? (
          <Suspense fallback={<ViewFallback />}>
            <CreatorConsoleView
              config={session.config}
              user={session.user}
              isAdmin={isAdmin}
              workspaces={session.workspaces}
              activeWorkspace={session.activeWorkspace}
              onSelectWorkspace={(wsId) => {
              session.setActiveWorkspaceId(wsId);
              if (router.view !== 'console') {
                router.openConsoleTab('apps');
              }
            }}
              onRefreshWorkspaces={session.refreshWorkspaces}
              initialTab={router.consoleTab}
              onTabChange={router.syncConsoleTab}
              onOpenTool={(slug, tab) => router.openToolDetail(slug, tab || 'preview', 'console')}
              onOpenPublish={() => {
                setDroppedFile(null);
                setPublishTarget(null);
              }}
            />
          </Suspense>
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
                  onClick={() => router.navigateToView('gallery')}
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

      {router.view === 'mcp' && (
        <Suspense fallback={<ViewFallback />}>
          <MCPView
            isLoggedIn={isLoggedIn}
            onNeedLogin={() => setAuthModalMode('login')}
            onOpenTokens={() => openConsoleTab('tokens')}
            onOpenPublish={(mode) => {
              setDroppedFile(null);
              setPublishInitialMode(mode);
              setPublishTarget(null);
            }}
          />
        </Suspense>
      )}

      {(router.view === 'terms' || router.view === 'privacy') && (
        <Suspense fallback={<ViewFallback />}>
          <LegalDocView
            docType={router.view}
            config={session.config}
            onBackToGallery={() => router.navigateToView('gallery')}
          />
        </Suspense>
      )}

      {router.view === 'detail' && router.selectedSlug && (
        <Suspense fallback={<ViewFallback />}>
          <ToolWorkspace
            slug={router.selectedSlug}
            config={session.config}
            isLoggedIn={isLoggedIn}
            isAdmin={isAdmin}
            initialTab={router.detailInitialTab}
            onTabChange={(nextTab) => router.syncDetailTab(router.selectedSlug, nextTab)}
            onBack={() => {
              router.navigateToView(router.detailReturnView);
              void session.refresh();
            }}
            onOpenPublishModal={(t) => {
              setDroppedFile(null);
              setPublishTarget(t);
            }}
            onToolLoaded={setDetailTool}
            onOpenConsoleConnections={() => openConsoleTab('connections')}
            onDeleted={() => {
              router.navigateToView(router.detailReturnView);
              void session.refresh();
            }}
          />
        </Suspense>
      )}

      {windowDragging && (
        <div className="tb-animate-fade-in pointer-events-none fixed inset-0 z-[110] flex items-center justify-center bg-[var(--bg-canvas)]/90 p-6 backdrop-blur-xs">
          <div className="tb-animate-dialog-in flex flex-col items-center rounded-3xl border-2 border-dashed border-[var(--accent)] bg-[var(--bg-surface)] px-12 py-14 text-center shadow-2xl">
            <Upload className="h-8 w-8 text-[var(--accent)]" />
            <p className="t-heading mt-3">松开即可发布到 兔贝 ToolBay</p>
            <p className="t-body mt-1 text-[var(--ink-secondary)]">
              支持 AI 生成的网页文件或压缩包
            </p>
          </div>
        </div>
      )}

      {cmdOpen && (
        <Suspense fallback={null}>
          <CommandPalette
            open={cmdOpen}
            tools={session.tools}
            isLoggedIn={isLoggedIn}
            isAdmin={isAdmin}
            workspaces={session.workspaces}
            activeWorkspace={session.activeWorkspace}
            onClose={() => setCmdOpen(false)}
            onSelectTool={(slug, tab = 'preview') =>
              router.openToolDetail(slug, tab, router.view === 'console' ? 'console' : 'gallery')
            }
            onSelectWorkspace={(wsId) => {
              session.setActiveWorkspaceId(wsId);
              if (router.view !== 'console') {
                router.openConsoleTab('apps');
              }
            }}
            onOpenConsoleTab={openConsoleTab}
            onOpenPublish={() => {
              setDroppedFile(null);
              setPublishTarget(null);
            }}
            onOpenMCP={() => router.navigateToView('mcp')}
            onOpenAuth={() => setAuthModalMode('login')}
          />
        </Suspense>
      )}

      {authModalMode && (
        <Suspense fallback={null}>
          <AuthModal
            config={session.config}
            initialMode={authModalMode}
            initialInviteCode={initialInviteCode}
            onClose={() => {
              setAuthModalMode(null);
              setInitialInviteCode('');
              setPendingAuthRemixSlug('');
              router.clearPendingRemix();
            }}
            onSuccess={() => {
              setAuthModalMode(null);
              setInitialInviteCode('');
              void session.refresh();
              if (pendingAuthRemixSlug) {
                openRemixModal(pendingAuthRemixSlug);
                setPendingAuthRemixSlug('');
              } else if (droppedFile) {
                setPublishTarget(null);
              }
            }}
          />
        </Suspense>
      )}

      {publishTarget !== undefined && (
        <Suspense fallback={null}>
          <PublishSheet
            existingTool={publishTarget}
            initialFile={droppedFile}
            initialMode={publishInitialMode}
            isAdmin={isAdmin}
            quota={session.quota}
            workspaces={session.workspaces}
            defaultWorkspaceId={session.activeWorkspace?.id || session.defaultWorkspaceId}
            onClose={() => {
              setPublishTarget(undefined);
              setDroppedFile(null);
              setPublishInitialMode(undefined);
            }}
            onPublished={(tool) => {
              setPublishTarget(undefined);
              setDroppedFile(null);
              setPublishInitialMode(undefined);
              router.openToolDetail(
                tool.slug,
                'preview',
                router.view === 'console' ? 'console' : 'gallery'
              );
              void session.refresh();
            }}
          />
        </Suspense>
      )}

      {profileModalOpen && session.user && (
        <Suspense fallback={null}>
          <ProfileModal
            user={session.user}
            onClose={() => setProfileModalOpen(false)}
            onSaved={(nextUser) => {
              session.setUser(nextUser);
            }}
          />
        </Suspense>
      )}

      {remixSourceSlug && (
        <Suspense fallback={null}>
          <RemixModal
            sourceSlug={remixSourceSlug}
            onClose={() => setRemixSourceSlug('')}
            onSuccess={(tool) => {
              setRemixSourceSlug('');
              router.openToolDetail(tool.slug, 'preview', 'gallery');
              void session.refresh();
            }}
          />
        </Suspense>
      )}
    </div>
  );
}

export function App() {
  return (
    <ClickSpark>
      <ToastProvider>
        <StudioShell />
      </ToastProvider>
    </ClickSpark>
  );
}

export default App;
