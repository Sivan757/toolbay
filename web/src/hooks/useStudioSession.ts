import { useCallback, useEffect, useRef, useState } from 'react';
import { api, getStoredJWT, setStoredJWT } from '../api';
import { getBootstrapData } from '../bootstrap';
import type { PublicConfig, QuotaSummary, ToolItem, UserActor } from '../types';

interface UseStudioSessionOptions {
  consumePendingInvite: () => string;
  consumePendingRemix: () => string;
  peekPendingRemix: () => string;
  markRemixAuthPrompted: () => boolean;
  onInviteFound: (code: string) => void;
  onRemixReady: (slug: string) => void;
  onRemixNeedAuth: () => void;
}

export function useStudioSession({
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
  const canHydrateAnonymously =
    !initialJWT &&
    Boolean(initialBootstrap?.config) &&
    Array.isArray(initialBootstrap?.publicTools);

  const [config, setConfig] = useState<PublicConfig | null>(
    () => initialBootstrap?.config ?? null
  );
  const configRef = useRef<PublicConfig | null>(initialBootstrap?.config ?? null);
  const [user, setUser] = useState<UserActor | null>(null);
  const [quota, setQuota] = useState<QuotaSummary | null>(null);
  const [tools, setTools] = useState<ToolItem[]>(() =>
    Array.isArray(initialBootstrap?.publicTools) ? initialBootstrap.publicTools : []
  );
  const [scope, setScope] = useState<'all' | 'mine'>('all');
  const [loading, setLoading] = useState<boolean>(() => !canHydrateAnonymously);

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
    async (nextScope: 'all' | 'mine' = scope) => {
      setLoading(true);
      try {
        const existingConfig = configRef.current;
        const jwt = getStoredJWT();

        if (jwt) {
          const [cfg, authResult] = await Promise.all([
            existingConfig ? Promise.resolve(existingConfig) : api.getPublicConfig(),
            Promise.all([api.checkMe(), api.listTools(nextScope)]).catch(() => null),
          ]);
          configRef.current = cfg;
          setConfig(cfg);

          if (authResult) {
            const [me, toolsRes] = authResult;
            setUser(me.user);
            setQuota(me.quota ?? null);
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
      onRemixReady,
      scope,
    ]
  );

  const didHydrateRef = useRef(false);
  useEffect(() => {
    if (didHydrateRef.current) return;
    didHydrateRef.current = true;

    if (canHydrateAnonymously) {
      handleAnonymousPendingParams();
      return;
    }
    void refresh('all');
  }, [canHydrateAnonymously, handleAnonymousPendingParams, refresh]);

  const clearAuth = useCallback(() => {
    setStoredJWT('');
    setUser(null);
    setQuota(null);
    setScope('all');
  }, []);

  return {
    config,
    user,
    quota,
    tools,
    scope,
    loading,
    setScope,
    refresh,
    clearAuth,
  };
}
