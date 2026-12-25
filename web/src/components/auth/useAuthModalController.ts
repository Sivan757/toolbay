import React, { useEffect, useMemo, useRef, useState } from 'react';
import { api, buildToolURL } from '../../api';
import { useToast } from '../Toast';
import type { PublicConfig, PublicOIDCProviderDTO, UserActor } from '../../types';

export interface AuthModalProps {
  config: PublicConfig | null;
  initialMode?: 'login' | 'register';
  initialInviteCode?: string;
  returnTo?: string;
  onClose: () => void;
  onSuccess: (user: UserActor) => void;
}

export interface TurnstileInstance {
  render: (
    container: HTMLElement,
    options: {
      sitekey: string;
      theme?: 'light' | 'dark' | 'auto';
      language?: string;
      callback?: (token: string) => void;
      'expired-callback'?: () => void;
      'error-callback'?: () => void;
    }
  ) => string;
  reset: (widgetId?: string) => void;
  remove: (widgetId?: string) => void;
}

declare global {
  interface Window {
    turnstile?: TurnstileInstance;
  }
}

export const TURNSTILE_SCRIPT_SRC =
  'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';

let turnstileLoaderPromise: Promise<TurnstileInstance> | null = null;

export function loadTurnstileScript(): Promise<TurnstileInstance> {
  if (typeof window === 'undefined') {
    return Promise.reject(new Error('仅支持在浏览器环境中加载人机验证'));
  }
  if (window.turnstile) {
    return Promise.resolve(window.turnstile);
  }
  if (turnstileLoaderPromise) {
    return turnstileLoaderPromise;
  }

  turnstileLoaderPromise = new Promise<TurnstileInstance>((resolve, reject) => {
    let settled = false;
    const finishResolve = (inst: TurnstileInstance) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(scriptTimer);
      resolve(inst);
    };
    const finishReject = (err: Error) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(scriptTimer);
      turnstileLoaderPromise = null;
      reject(err);
    };
    const scriptTimer = window.setTimeout(() => {
      finishReject(new Error('安全验证组件加载超时'));
    }, 5000);

    const waitForGlobal = () => {
      if (window.turnstile) {
        finishResolve(window.turnstile);
        return;
      }
      let attempts = 0;
      const poll = () => {
        if (settled) return;
        if (window.turnstile) {
          finishResolve(window.turnstile);
          return;
        }
        attempts += 1;
        if (attempts > 60) {
          finishReject(new Error('安全验证组件初始化超时'));
          return;
        }
        window.setTimeout(poll, 50);
      };
      poll();
    };

    const existing = document.querySelector<HTMLScriptElement>(
      `script[src="${TURNSTILE_SCRIPT_SRC}"]`
    );
    if (existing) {
      if (window.turnstile) {
        finishResolve(window.turnstile);
        return;
      }
      existing.addEventListener('load', waitForGlobal, { once: true });
      existing.addEventListener(
        'error',
        () => {
          finishReject(new Error('无法加载安全验证组件'));
        },
        { once: true }
      );
      return;
    }

    const script = document.createElement('script');
    script.src = TURNSTILE_SCRIPT_SRC;
    script.async = true;
    script.defer = true;
    script.onload = waitForGlobal;
    script.onerror = () => {
      finishReject(new Error('无法加载安全验证组件'));
    };
    document.head.appendChild(script);
  });

  return turnstileLoaderPromise;
}

export function countLeadingZeroBits(bytes: Uint8Array): number {
  let bits = 0;
  for (let i = 0; i < bytes.length; i += 1) {
    const b = bytes[i];
    if (b === 0) {
      bits += 8;
    } else {
      bits += Math.clz32(b) - 24;
      break;
    }
  }
  return bits;
}

export async function solvePowChallenge(challenge: string, difficulty: number): Promise<string> {
  if (typeof crypto === 'undefined' || !crypto.subtle) {
    throw new Error('当前浏览器环境不支持安全校验（需要 HTTPS 或 localhost）');
  }
  const encoder = new TextEncoder();
  let nonce = 0;
  while (true) {
    const input = encoder.encode(`${challenge}:${nonce}`);
    const digest = await crypto.subtle.digest('SHA-256', input);
    const bytes = new Uint8Array(digest);
    if (countLeadingZeroBits(bytes) >= difficulty) {
      return String(nonce);
    }
    nonce += 1;
    if (nonce % 200 === 0) {
      await new Promise<void>((resolve) => {
        window.setTimeout(resolve, 0);
      });
    }
  }
}

export const INPUT_BASE_CLASS =
  't-body w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]/70 py-2.5 text-[var(--ink-primary)] placeholder:text-[var(--ink-muted)]/80 transition-all ease-studio hover:border-[var(--border-strong)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none focus:ring-[3px] focus:ring-[var(--accent)]/12';

export function useAuthModalController({ config, initialMode = 'login', initialInviteCode, returnTo, onClose, onSuccess }: AuthModalProps) {

  const { notify } = useToast();
  const passwordLoginEnabled = config?.password_login_enabled !== false;
  const registrationAllowed =
    passwordLoginEnabled && config?.registration_enabled !== false;
  const normalizedInitialInvite = (initialInviteCode || '').trim().toUpperCase();
  const [mode, setMode] = useState<'login' | 'register'>(() =>
    registrationAllowed && normalizedInitialInvite
      ? 'register'
      : registrationAllowed
        ? initialMode
        : 'login'
  );
  const [oidcProviders, setOidcProviders] = useState<PublicOIDCProviderDTO[]>(
    () => config?.oidc_providers || []
  );
  const [loadingProviders, setLoadingProviders] = useState<boolean>(
    () => !config?.oidc_providers
  );
  const [redirectingSlug, setRedirectingSlug] = useState('');
  const [showEmergencyPassword, setShowEmergencyPassword] = useState(false);

  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [inviteCode, setInviteCode] = useState(normalizedInitialInvite);
  const [password, setPassword] = useState('');
  const [passwordConfirm, setPasswordConfirm] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [showPasswordConfirm, setShowPasswordConfirm] = useState(false);
  const [website, setWebsite] = useState('');
  const [acceptedTerms, setAcceptedTerms] = useState(false);
  const [termsOpen, setTermsOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submittingPhase, setSubmittingPhase] = useState<'idle' | 'pow' | 'submit'>('idle');
  const [error, setError] = useState('');

  const [turnstileToken, setTurnstileToken] = useState('');
  const [turnstileLoading, setTurnstileLoading] = useState(false);
  const [turnstileError, setTurnstileError] = useState('');
  const [usePowFallback, setUsePowFallback] = useState(false);
  const turnstileContainerRef = useRef<HTMLDivElement>(null);
  const turnstileWidgetIdRef = useRef<string | null>(null);

  const turnstileSiteKey = config?.turnstile_site_key?.trim() || '';
  const termsUrl = config ? buildToolURL(config, 'terms') : '/terms';
  const privacyUrl = config ? buildToolURL(config, 'privacy') : '/privacy';

  const effectiveReturnTo = useMemo(() => {
    if (returnTo && returnTo.startsWith('/') && !returnTo.startsWith('//')) {
      return returnTo;
    }
    const current = `${window.location.pathname}${window.location.search}`;
    if (!current || current.startsWith('/auth/callback')) {
      return '/';
    }
    return current;
  }, [returnTo]);

  useEffect(() => {
    if (Array.isArray(config?.oidc_providers) && config.oidc_providers.length > 0) {
      setOidcProviders(config.oidc_providers);
    }
  }, [config?.oidc_providers]);

  useEffect(() => {
    let active = true;
    api
      .listPublicOIDCProviders()
      .then((res) => {
        if (!active) return;
        if (Array.isArray(res?.items)) {
          setOidcProviders(res.items);
        }
      })
      .catch(() => {
        // Keep config-provided OIDC providers when endpoint is unavailable.
      })
      .finally(() => {
        if (active) setLoadingProviders(false);
      });
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    if (!registrationAllowed && mode === 'register') {
      setMode('login');
    }
  }, [mode, registrationAllowed]);

  const handleStartOIDC = (provider: PublicOIDCProviderDTO) => {
    setError('');
    setRedirectingSlug(provider.slug);
    window.location.href = api.buildOIDCStartURL(provider.slug, effectiveReturnTo);
  };

  const showPasswordForm = passwordLoginEnabled || showEmergencyPassword || oidcProviders.length === 0;

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onClose]);

  useEffect(() => {
    const nextCode = (initialInviteCode || '').trim().toUpperCase();
    if (nextCode) {
      setInviteCode(nextCode);
      setMode('register');
      setError('');
    }
  }, [initialInviteCode]);

  useEffect(() => {
    if (mode !== 'register' || !turnstileSiteKey) {
      setTurnstileToken('');
      setTurnstileError('');
      setTurnstileLoading(false);
      setUsePowFallback(false);
      return;
    }

    let cancelled = false;
    setTurnstileLoading(true);
    setTurnstileError('');
    setTurnstileToken('');
    setUsePowFallback(false);

    loadTurnstileScript()
      .then((turnstile) => {
        if (cancelled || !turnstileContainerRef.current) return;
        turnstileContainerRef.current.innerHTML = '';
        const widgetId = turnstile.render(turnstileContainerRef.current, {
          sitekey: turnstileSiteKey,
          theme: 'light',
          language: 'zh-cn',
          callback: (token) => {
            if (!cancelled) {
              setTurnstileToken(token);
              setTurnstileError('');
              setUsePowFallback(false);
            }
          },
          'expired-callback': () => {
            if (!cancelled) {
              setTurnstileToken('');
              setTurnstileError('人机验证已过期，请重新完成验证');
            }
          },
          'error-callback': () => {
            if (!cancelled) {
              setTurnstileToken('');
              setTurnstileError('');
              setUsePowFallback(true);
            }
          },
        });
        turnstileWidgetIdRef.current = widgetId;
      })
      .catch(() => {
        if (!cancelled) {
          setTurnstileError('');
          setUsePowFallback(true);
        }
      })
      .finally(() => {
        if (!cancelled) {
          setTurnstileLoading(false);
        }
      });

    return () => {
      cancelled = true;
      if (turnstileWidgetIdRef.current !== null && window.turnstile) {
        try {
          window.turnstile.remove(turnstileWidgetIdRef.current);
        } catch {
          // ignore cleanup failure
        }
        turnstileWidgetIdRef.current = null;
      }
    };
  }, [mode, turnstileSiteKey]);

  const resetTurnstileWidget = () => {
    setTurnstileToken('');
    if (turnstileWidgetIdRef.current !== null && window.turnstile) {
      try {
        window.turnstile.reset(turnstileWidgetIdRef.current);
      } catch {
        // ignore reset failure
      }
    }
  };

  const switchMode = (nextMode: 'login' | 'register') => {
    setMode(nextMode);
    setError('');
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    if (mode === 'register') {
      const trimmedInvite = inviteCode.trim().toUpperCase();
      if (config?.require_invite && !trimmedInvite) {
        setError('当前仅限凭邀请码注册，请填写有效邀请码');
        return;
      }
      if (password.length < 8) {
        setError('密码长度至少需要 8 位');
        return;
      }
      if (password !== passwordConfirm) {
        setError('两次输入的密码不一致');
        return;
      }
      if (!acceptedTerms) {
        setError('请先阅读并勾选同意《用户服务协议》与《隐私保护政策》');
        return;
      }
      if (turnstileSiteKey && !usePowFallback && !turnstileToken) {
        setError('请先完成人机安全验证后再提交注册');
        return;
      }
    }

    setSubmitting(true);
    setSubmittingPhase('submit');
    try {
      if (mode === 'login') {
        const res = await api.login(email.trim(), password);
        notify(`欢迎回来，${res.user.name || res.user.email}`, 'success');
        onSuccess(res.user);
      } else {
        const trimmedInvite = inviteCode.trim().toUpperCase();
        let powChallenge: string | undefined;
        let powNonce: string | undefined;
        const needPow = !turnstileSiteKey || usePowFallback;

        if (needPow) {
          setSubmittingPhase('pow');
          const challengeRes = await api.getAuthChallenge(usePowFallback ? 'pow' : undefined);
          if (challengeRes.mode === 'pow') {
            const challenge = challengeRes.challenge || '';
            const difficulty = challengeRes.difficulty ?? 16;
            if (!challenge) {
              throw new Error('无法获取安全校验挑战，请稍后重试');
            }
            powChallenge = challenge;
            powNonce = await solvePowChallenge(challenge, difficulty);
          } else {
            throw new Error('服务端已开启人机验证，请刷新页面后重试');
          }
        }

        setSubmittingPhase('submit');
        const res = await api.register({
          email: email.trim(),
          password,
          password_confirm: passwordConfirm,
          name: name.trim(),
          ...(trimmedInvite ? { invite_code: trimmedInvite } : {}),
          ...(turnstileSiteKey && !usePowFallback ? { turnstile_token: turnstileToken } : {}),
          ...(powChallenge ? { pow_challenge: powChallenge, pow_nonce: powNonce } : {}),
          website,
          accepted_terms: true,
        });
        notify(`注册成功，欢迎加入 ${res.user.name || res.user.email}`, 'success');
        onSuccess(res.user);
      }
    } catch (err) {
      if (mode === 'register' && turnstileSiteKey) {
        resetTurnstileWidget();
      }
      setError(err instanceof Error ? err.message : '操作失败');
    } finally {
      setSubmitting(false);
      setSubmittingPhase('idle');
    }
  };

  const submitLabel = submitting
    ? mode === 'login'
      ? '正在登录...'
      : submittingPhase === 'pow'
        ? '正在进行安全校验...'
        : '正在创建账号...'
    : mode === 'login'
      ? '登录工作台'
      : '注册并登录';

  return {
    config,
    initialMode,
    initialInviteCode,
    returnTo,
    onClose,
    onSuccess,
    notify,
    passwordLoginEnabled,
    registrationAllowed,
    normalizedInitialInvite,
    mode,
    setMode,
    oidcProviders,
    setOidcProviders,
    loadingProviders,
    setLoadingProviders,
    redirectingSlug,
    setRedirectingSlug,
    showEmergencyPassword,
    setShowEmergencyPassword,
    email,
    setEmail,
    name,
    setName,
    inviteCode,
    setInviteCode,
    password,
    setPassword,
    passwordConfirm,
    setPasswordConfirm,
    showPassword,
    setShowPassword,
    showPasswordConfirm,
    setShowPasswordConfirm,
    website,
    setWebsite,
    acceptedTerms,
    setAcceptedTerms,
    termsOpen,
    setTermsOpen,
    submitting,
    setSubmitting,
    submittingPhase,
    setSubmittingPhase,
    error,
    setError,
    turnstileToken,
    setTurnstileToken,
    turnstileLoading,
    setTurnstileLoading,
    turnstileError,
    setTurnstileError,
    usePowFallback,
    turnstileContainerRef,
    turnstileWidgetIdRef,
    turnstileSiteKey,
    termsUrl,
    privacyUrl,
    effectiveReturnTo,
    handleStartOIDC,
    showPasswordForm,
    resetTurnstileWidget,
    switchMode,
    handleSubmit,
    submitLabel,
  };
}

export type AuthModalController = ReturnType<typeof useAuthModalController>;
