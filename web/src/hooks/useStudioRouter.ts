import { useCallback, useEffect, useRef, useState } from 'react';
import type { StudioWorkspaceTab } from '../types';

export type AppView = 'gallery' | 'console' | 'mcp' | 'detail' | 'terms' | 'privacy';
export type StudioConsoleTab =
  | 'apps'
  | 'storage'
  | 'tokens'
  | 'connections'
  | 'workspace_settings'
  | 'admin';

const CONSOLE_TAB_ALIASES: Record<string, StudioConsoleTab> = {
  apps: 'apps',
  overview: 'apps',
  storage: 'storage',
  tokens: 'tokens',
  connections: 'connections',
  notifications: 'connections',
  workspace_settings: 'workspace_settings',
  workspace: 'workspace_settings',
  members: 'workspace_settings',
  admin: 'admin',
};

const VALID_WORKSPACE_TABS = new Set<StudioWorkspaceTab>([
  'preview',
  'analytics',
  'feedback',
  'data',
  'api',
  'functions',
  'workflows',
  'notifications',
  'jobs',
  'versions',
  'settings',
]);

interface ParsedStudioLocation {
  view: AppView;
  consoleTab: StudioConsoleTab;
  selectedSlug: string;
  detailTab: StudioWorkspaceTab;
}

function sanitizeReturnPath(raw: string | undefined): string {
  const trimmed = (raw || '').trim();
  if (!trimmed.startsWith('/') || trimmed.startsWith('//')) {
    return '/';
  }
  if (trimmed.startsWith('/api/') || trimmed === '/mcp' || trimmed.startsWith('/mcp/')) {
    return '/';
  }
  return trimmed;
}

export function buildConsolePath(tab: StudioConsoleTab = 'apps'): string {
  return tab === 'apps' ? '/console' : `/console/${tab}`;
}

export function buildToolDetailPath(
  slug: string,
  tab: StudioWorkspaceTab = 'preview'
): string {
  const encoded = encodeURIComponent(slug.trim().toLowerCase());
  return tab === 'preview' ? `/apps/${encoded}` : `/apps/${encoded}/${tab}`;
}

export function parseStudioLocation(pathname: string, search = ''): ParsedStudioLocation {
  const cleanPath = pathname.replace(/\/+$/, '') || '/';
  const params = new URLSearchParams(search);

  if (cleanPath === '/terms') {
    return { view: 'terms', consoleTab: 'apps', selectedSlug: '', detailTab: 'preview' };
  }
  if (cleanPath === '/privacy') {
    return { view: 'privacy', consoleTab: 'apps', selectedSlug: '', detailTab: 'preview' };
  }
  if (cleanPath === '/mcp-guide') {
    return { view: 'mcp', consoleTab: 'apps', selectedSlug: '', detailTab: 'preview' };
  }

  if (cleanPath === '/console' || cleanPath.startsWith('/console/') || params.get('view') === 'console') {
    const rawSeg = cleanPath.startsWith('/console/')
      ? cleanPath.slice('/console/'.length).split('/')[0]
      : '';
    const tab = CONSOLE_TAB_ALIASES[rawSeg] ?? 'apps';
    return { view: 'console', consoleTab: tab, selectedSlug: '', detailTab: 'preview' };
  }

  if (cleanPath.startsWith('/apps/')) {
    const rest = cleanPath.slice('/apps/'.length);
    const [rawSlug, rawTab = ''] = rest.split('/');
    let decodedSlug = '';
    try {
      decodedSlug = decodeURIComponent(rawSlug || '').trim().toLowerCase();
    } catch {
      decodedSlug = (rawSlug || '').trim().toLowerCase();
    }
    if (decodedSlug) {
      const tab = VALID_WORKSPACE_TABS.has(rawTab as StudioWorkspaceTab)
        ? (rawTab as StudioWorkspaceTab)
        : 'preview';
      return { view: 'detail', consoleTab: 'apps', selectedSlug: decodedSlug, detailTab: tab };
    }
  }

  return { view: 'gallery', consoleTab: 'apps', selectedSlug: '', detailTab: 'preview' };
}

function extractInitialUrlParams() {
  const url = new URL(window.location.href);
  const invite = (url.searchParams.get('invite') || '').trim().toUpperCase();
  const remix = (url.searchParams.get('remix') || '').trim().toLowerCase();
  return { invite, remix };
}

export function useStudioRouter() {
  const initialParams = useRef(extractInitialUrlParams());
  const pendingInviteRef = useRef<string>(initialParams.current.invite);
  const pendingRemixRef = useRef<string>(initialParams.current.remix);
  const remixAuthPromptedRef = useRef(false);

  const initialRoute = parseStudioLocation(window.location.pathname, window.location.search);
  const [routePath, setRoutePath] = useState(() => window.location.pathname);
  const [view, setView] = useState<AppView>(initialRoute.view);
  const [consoleTab, setConsoleTabState] = useState<StudioConsoleTab>(initialRoute.consoleTab);
  const [selectedSlug, setSelectedSlug] = useState(initialRoute.selectedSlug);
  const [detailInitialTab, setDetailInitialTab] = useState<StudioWorkspaceTab>(
    initialRoute.detailTab
  );
  const [detailReturnView, setDetailReturnView] = useState<'gallery' | 'console'>('gallery');

  const pushPathIfChanged = useCallback((targetPath: string) => {
    if (window.location.pathname !== targetPath) {
      window.history.pushState({}, '', targetPath);
      setRoutePath(targetPath);
    }
  }, []);

  const navigateToView = useCallback(
    (nextView: AppView) => {
      setView(nextView);
      const targetPath =
        nextView === 'console'
          ? buildConsolePath(consoleTab)
          : nextView === 'mcp'
            ? '/mcp-guide'
            : nextView === 'terms'
              ? '/terms'
              : nextView === 'privacy'
                ? '/privacy'
                : nextView === 'detail' && selectedSlug
                  ? buildToolDetailPath(selectedSlug, detailInitialTab)
                  : '/';
      pushPathIfChanged(targetPath);
      window.scrollTo({ top: 0, behavior: 'auto' });
    },
    [consoleTab, detailInitialTab, pushPathIfChanged, selectedSlug]
  );

  const openConsoleTab = useCallback(
    (tab: StudioConsoleTab) => {
      setConsoleTabState(tab);
      setView('console');
      pushPathIfChanged(buildConsolePath(tab));
      window.scrollTo({ top: 0, behavior: 'auto' });
    },
    [pushPathIfChanged]
  );

  const syncConsoleTab = useCallback(
    (tab: StudioConsoleTab) => {
      setConsoleTabState(tab);
      if (view === 'console') {
        pushPathIfChanged(buildConsolePath(tab));
      }
    },
    [pushPathIfChanged, view]
  );

  const openToolDetail = useCallback(
    (
      slug: string,
      tab: StudioWorkspaceTab = 'preview',
      returnTo: 'gallery' | 'console' = 'gallery'
    ) => {
      const normSlug = slug.trim().toLowerCase();
      setSelectedSlug(normSlug);
      setDetailInitialTab(tab);
      setDetailReturnView(returnTo);
      setView('detail');
      pushPathIfChanged(buildToolDetailPath(normSlug, tab));
      window.scrollTo({ top: 0, behavior: 'auto' });
    },
    [pushPathIfChanged]
  );

  const syncDetailTab = useCallback(
    (slug: string, tab: StudioWorkspaceTab) => {
      const normSlug = slug.trim().toLowerCase();
      setDetailInitialTab(tab);
      if (normSlug) {
        pushPathIfChanged(buildToolDetailPath(normSlug, tab));
      }
    },
    [pushPathIfChanged]
  );

  const navigateToPath = useCallback((rawPath: string) => {
    const safePath = sanitizeReturnPath(rawPath);
    const parsed = new URL(safePath, window.location.origin);
    window.history.replaceState({}, '', `${parsed.pathname}${parsed.search}${parsed.hash}`);
    setRoutePath(parsed.pathname);
    const loc = parseStudioLocation(parsed.pathname, parsed.search);
    setView(loc.view);
    setConsoleTabState(loc.consoleTab);
    if (loc.selectedSlug) {
      setSelectedSlug(loc.selectedSlug);
      setDetailInitialTab(loc.detailTab);
    }
    window.scrollTo({ top: 0, behavior: 'auto' });
  }, []);

  const goHomeFromOAuth = useCallback(() => {
    window.history.pushState({}, '', '/');
    setRoutePath('/');
    setView('gallery');
  }, []);

  useEffect(() => {
    const url = new URL(window.location.href);
    let changedUrl = false;
    if (url.searchParams.has('invite')) {
      url.searchParams.delete('invite');
      changedUrl = true;
    }
    if (url.searchParams.has('remix')) {
      url.searchParams.delete('remix');
      changedUrl = true;
    }
    if (changedUrl) {
      const nextSearch = url.searchParams.toString();
      const nextUrl = `${url.pathname}${nextSearch ? `?${nextSearch}` : ''}${url.hash}`;
      window.history.replaceState({}, '', nextUrl);
    }

    const onPopState = () => {
      const p = window.location.pathname;
      const s = window.location.search;
      setRoutePath(p);
      const loc = parseStudioLocation(p, s);
      setView(loc.view);
      setConsoleTabState(loc.consoleTab);
      if (loc.view === 'detail' && loc.selectedSlug) {
        setSelectedSlug(loc.selectedSlug);
        setDetailInitialTab(loc.detailTab);
      }
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  const consumePendingInvite = useCallback(() => {
    const code = pendingInviteRef.current;
    pendingInviteRef.current = '';
    return code;
  }, []);

  const consumePendingRemix = useCallback(() => {
    const slug = pendingRemixRef.current;
    pendingRemixRef.current = '';
    if (slug) {
      remixAuthPromptedRef.current = false;
    }
    return slug;
  }, []);

  const peekPendingRemix = useCallback(() => pendingRemixRef.current, []);

  const clearPendingRemix = useCallback(() => {
    pendingRemixRef.current = '';
    remixAuthPromptedRef.current = false;
  }, []);

  const markRemixAuthPrompted = useCallback(() => {
    if (remixAuthPromptedRef.current) return true;
    remixAuthPromptedRef.current = true;
    return false;
  }, []);

  const isOAuthRoute =
    routePath === '/oauth/authorize' ||
    routePath === '/device' ||
    routePath === '/oauth/sandbox';

  const isOIDCCallbackRoute = routePath === '/auth/callback';

  return {
    routePath,
    view,
    consoleTab,
    selectedSlug,
    detailInitialTab,
    detailReturnView,
    isOAuthRoute,
    isOIDCCallbackRoute,
    navigateToView,
    navigateToPath,
    openConsoleTab,
    syncConsoleTab,
    openToolDetail,
    syncDetailTab,
    goHomeFromOAuth,
    consumePendingInvite,
    consumePendingRemix,
    peekPendingRemix,
    clearPendingRemix,
    markRemixAuthPrompted,
  };
}
