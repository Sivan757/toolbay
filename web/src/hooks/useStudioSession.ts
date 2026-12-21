import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api, getStoredJWT, setStoredJWT } from '../api';
import { getBootstrapData } from '../bootstrap';
import type { PublicConfig, QuotaSummary, ToolItem, UserActor, WorkspaceDTO } from '../types';

const ACTIVE_WORKSPACE_KEY = 'toolbay_active_workspace';

function getStoredWorkspaceId(): string {
  try {
    return localStorage.getItem(ACTIVE_WORKSPACE_KEY) || '';
  } catch {
    return '';
  }
}

function setStoredWorkspaceId(id: string) {
  try {
    if (id) {
      localStorage.setItem(ACTIVE_WORKSPACE_KEY, id);
    } else {
      localStorage.removeItem(ACTIVE_WORKSPACE_KEY);
    }
  } catch {
    // ignore storage errors
  }
}

interface UseStudioSessionOptions {
  skipInitialHydration?: boolean;
  consumePendingInvite: () => string;
  consumePendingRemix: () => string;
  peekPendingRemix: () => string;
  markRemixAuthPrompted: () => boolean;
  onInviteFound: (code: string) => void;
  onRemixReady: (slug: string) => void;
  onRemixNeedAuth: () => void;
}

export function useStudioSession({
  skipInitialHydration = false,
  consumePendingInvite,
  consumePendingRemix,
  peekPendingRemix,
  markRemixAuthPrompted,
  onInviteFound,
  onRemixReady,
  onRemixNeedAuth,
}: UseStudioSessionOptions) {
  const initialBootstrap = getBootstrapData();
  const initialJWT = Boolean(getStoredJWT());
  const hasBootstrapConfig = Boolean(initialBootstrap?.config);
  const hasBootstrapTools = Array.isArray(initialBootstrap?.publicTools);
  const initialPublicTools: ToolItem[] = Array.isArray(initialBootstrap?.publicTools)
    ? initialBootstrap.publicTools
    : [];
  const canHydrateAnonymously =
    !skipInitialHydration && !initialJWT && hasBootstrapConfig && hasBootstrapTools;
  const hasInitialCards = initialPublicTools.length > 0;

  const [config, setConfig] = useState<PublicConfig | null>(
    () => initialBootstrap?.config ?? null
  );
  const configRef = useRef<PublicConfig | null>(initialBootstrap?.config ?? null);
  const [user, setUser] = useState<UserActor | null>(null);
  const [quota, setQuota] = useState<QuotaSummary | null>(null);
  const [workspaces, setWorkspaces] = useState<WorkspaceDTO[]>([]);
  const [defaultWorkspaceId, setDefaultWorkspaceId] = useState('');
  const [activeWorkspaceId, setActiveWorkspaceIdState] = useState<string>(() =>
    getStoredWorkspaceId()
  );
  const [tools, setTools] = useState<ToolItem[]>(() => initialPublicTools);
  const toolsCountRef = useRef<number>(initialPublicTools.length);
  const [scope, setScope] = useState<'all' | 'workspace' | 'mine'>('all');
  const [loading, setLoading] = useState<boolean>(
    () => !canHydrateAnonymously && !hasInitialCards
  );

  useEffect(() => {
    toolsCountRef.current = tools.length;
  }, [tools.length]);

  const reconcileWorkspaces = useCallback((list: WorkspaceDTO[], fallbackDefaultId = '') => {
    setWorkspaces(list);
    if (fallbackDefaultId) {
      setDefaultWorkspaceId(fallbackDefaultId);
    }
    setActiveWorkspaceIdState((prev) => {
      const candidate = prev || getStoredWorkspaceId();
      if (candidate && list.some((w) => w.id === candidate)) {
        setStoredWorkspaceId(candidate);
        return candidate;
      }
      if (fallbackDefaultId && list.some((w) => w.id === fallbackDefaultId)) {
        setStoredWorkspaceId(fallbackDefaultId);
        return fallbackDefaultId;
      }
      const firstId = list[0]?.id || '';
      setStoredWorkspaceId(firstId);
      return firstId;
    });
  }, []);

  const setActiveWorkspaceId = useCallback((id: string) => {
    setActiveWorkspaceIdState(id);
    setStoredWorkspaceId(id);
  }, []);

  const refreshWorkspaces = useCallback(async () => {
    if (!getStoredJWT()) {
      setWorkspaces([]);
      setDefaultWorkspaceId('');
      setActiveWorkspaceId('');
      return [];
    }
    try {
      const res = await api.listWorkspaces();
      const items = res.items || [];
      reconcileWorkspaces(items, defaultWorkspaceId);
      return items;
    } catch {
      return [];
    }
  }, [defaultWorkspaceId, reconcileWorkspaces, setActiveWorkspaceId]);

  const handleAnonymousPendingParams = useCallback(() => {
    const inviteCode = consumePendingInvite();
    if (inviteCode) {
      onInviteFound(inviteCode);
      return;
    }
    if (peekPendingRemix() && !markRemixAuthPrompted()) {
      onRemixNeedAuth();
    }
  }, [
    consumePendingInvite,
    markRemixAuthPrompted,
    onInviteFound,
    onRemixNeedAuth,
    peekPendingRemix,
  ]);

  const refresh = useCallback(
    async (nextScope: 'all' | 'workspace' | 'mine' = scope, workspaceOverride?: string) => {
      if (toolsCountRef.current === 0 || nextScope !== scope) {
        setLoading(true);
      }
      try {
        const existingConfig = configRef.current;
        const jwt = getStoredJWT();

        if (jwt) {
          const targetWsId = workspaceOverride ?? activeWorkspaceId;
          const listPromise =
            nextScope === 'workspace' && targetWsId
              ? api.listTools('all', targetWsId)
              : api.listTools(nextScope === 'mine' ? 'mine' : 'all');
          const [cfg, authResult] = await Promise.all([
            existingConfig ? Promise.resolve(existingConfig) : api.getPublicConfig(),
            Promise.all([api.checkMe(), listPromise]).catch(() => null),
          ]);
          configRef.current = cfg;
          setConfig(cfg);

          if (authResult) {
            const [me, toolsRes] = authResult;
            setUser(me.user);
            setQuota(me.quota ?? null);
            let wsItems = me.workspaces;
            if (!Array.isArray(wsItems) || wsItems.length === 0) {
              const wsRes = await api.listWorkspaces().catch(() => ({ items: [] as WorkspaceDTO[] }));
              wsItems = wsRes.items || [];
            }
            reconcileWorkspaces(wsItems, me.default_workspace_id || '');
            consumePendingInvite();
            setTools(toolsRes.items);
            const targetRemix = consumePendingRemix();
            if (targetRemix) {
              onRemixReady(targetRemix);
            }
            return;
          }
          setStoredJWT('');
        }

        setUser(null);
        setQuota(null);
        setWorkspaces([]);
        setDefaultWorkspaceId('');
        setScope('all');
        handleAnonymousPendingParams();

        const [cfg, publicRes] = await Promise.all([
          configRef.current ? Promise.resolve(configRef.current) : api.getPublicConfig(),
          api.listPublicTools(),
        ]);
        configRef.current = cfg;
        setConfig(cfg);
        setTools(publicRes.items);
      } finally {
        setLoading(false);
      }
    },
    [
      consumePendingInvite,
      consumePendingRemix,
      handleAnonymousPendingParams,
      activeWorkspaceId,
      onRemixReady,
      reconcileWorkspaces,
      scope,
    ]
  );

  useEffect(() => {
    if (!didHydrateRef.current) return;
    if (scope === 'workspace' && activeWorkspaceId && getStoredJWT()) {
      void api
        .listTools('all', activeWorkspaceId)
        .then((res) => setTools(res.items))
        .catch(() => {});
    }
  }, [activeWorkspaceId, scope]);

  const didHydrateRef = useRef(false);
  useEffect(() => {
    if (skipInitialHydration) return;
    if (didHydrateRef.current) return;
    didHydrateRef.current = true;

    if (canHydrateAnonymously) {
      handleAnonymousPendingParams();
      return;
    }
    void refresh('all');
  }, [canHydrateAnonymously, handleAnonymousPendingParams, refresh, skipInitialHydration]);

  const clearAuth = useCallback(() => {
    setStoredJWT('');
    setUser(null);
    setQuota(null);
    setWorkspaces([]);
    setDefaultWorkspaceId('');
    setActiveWorkspaceId('');
    setScope('all');
  }, [setActiveWorkspaceId]);

  const activeWorkspace = useMemo(
    () => workspaces.find((w) => w.id === activeWorkspaceId) || workspaces[0] || null,
    [workspaces, activeWorkspaceId]
  );

  return {
    config,
    user,
    quota,
    workspaces,
    defaultWorkspaceId,
    activeWorkspaceId,
    activeWorkspace,
    tools,
    scope,
    loading,
    setUser,
    setScope,
    setActiveWorkspaceId,
    refreshWorkspaces,
    refresh,
    clearAuth,
  };
}
