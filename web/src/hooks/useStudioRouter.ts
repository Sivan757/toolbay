import { useCallback, useEffect, useRef, useState } from 'react';
import type { StudioWorkspaceTab } from '../types';

export type AppView = 'gallery' | 'console' | 'mcp' | 'detail' | 'terms' | 'privacy';

function sanitizeReturnPath(raw: string | undefined): string {
  const trimmed = (raw || '').trim();
  if (!trimmed.startsWith('/') || trimmed.startsWith('//')) {
    return '/';
  }
  if (trimmed.startsWith('/api/')) {
    return '/';
  }
  return trimmed;
}

function getInitialView(): AppView {
  const p = window.location.pathname;
  const params = new URLSearchParams(window.location.search);
  if (p === '/console' || params.get('view') === 'console') return 'console';
  if (p === '/terms') return 'terms';
  if (p === '/privacy') return 'privacy';
  return 'gallery';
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

  const [routePath, setRoutePath] = useState(() => window.location.pathname);
  const [view, setView] = useState<AppView>(getInitialView);
  const [selectedSlug, setSelectedSlug] = useState('');
  const [detailInitialTab, setDetailInitialTab] = useState<StudioWorkspaceTab>('preview');
  const [detailReturnView, setDetailReturnView] = useState<'gallery' | 'console'>('gallery');

  const navigateToView = useCallback((nextView: AppView) => {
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
  }, []);

  const openToolDetail = useCallback(
    (
      slug: string,
      tab: StudioWorkspaceTab = 'preview',
      returnTo: 'gallery' | 'console' = 'gallery'
    ) => {
      setSelectedSlug(slug);
      setDetailInitialTab(tab);
      setDetailReturnView(returnTo);
      navigateToView('detail');
    },
    [navigateToView]
  );

  const navigateToPath = useCallback((rawPath: string) => {
    const safePath = sanitizeReturnPath(rawPath);
    const parsed = new URL(safePath, window.location.origin);
    window.history.replaceState({}, '', `${parsed.pathname}${parsed.search}${parsed.hash}`);
    setRoutePath(parsed.pathname);
    if (parsed.pathname === '/console' || parsed.searchParams.get('view') === 'console') {
      setView('console');
    } else if (parsed.pathname === '/terms') {
      setView('terms');
    } else if (parsed.pathname === '/privacy') {
      setView('privacy');
    } else {
      setView('gallery');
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
    selectedSlug,
    detailInitialTab,
    detailReturnView,
    isOAuthRoute,
    isOIDCCallbackRoute,
    navigateToView,
    navigateToPath,
    openToolDetail,
    goHomeFromOAuth,
    consumePendingInvite,
    consumePendingRemix,
    peekPendingRemix,
    clearPendingRemix,
    markRemixAuthPrompted,
  };
}
