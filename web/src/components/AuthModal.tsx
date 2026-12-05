import React, { useEffect, useRef, useState } from 'react';
import { motion } from 'motion/react';
import { ShieldCheck, X } from 'lucide-react';
import { api, buildToolURL } from '../api';
import { SpringTabs } from './motion';
import { useToast } from './Toast';
import type { PublicConfig, UserActor } from '../types';

interface AuthModalProps {
  config: PublicConfig | null;
  initialMode?: 'login' | 'register';
  initialInviteCode?: string;
  onClose: () => void;
  onSuccess: (user: UserActor) => void;
}

interface TurnstileInstance {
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

const TURNSTILE_SCRIPT_SRC =
  'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';

let turnstileLoaderPromise: Promise<TurnstileInstance> | null = null;

function loadTurnstileScript(): Promise<TurnstileInstance> {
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
    const waitForGlobal = () => {
      if (window.turnstile) {
        resolve(window.turnstile);
        return;
      }
      let attempts = 0;
      const poll = () => {
        if (window.turnstile) {
          resolve(window.turnstile);
          return;
        }
        attempts += 1;
        if (attempts > 60) {
          turnstileLoaderPromise = null;
          reject(new Error('人机验证组件初始化超时'));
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
        resolve(window.turnstile);
        return;
      }
      existing.addEventListener('load', waitForGlobal, { once: true });
      existing.addEventListener(
        'error',
        () => {
          turnstileLoaderPromise = null;
          reject(new Error('无法加载人机验证脚本，请检查网络后重试'));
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
      turnstileLoaderPromise = null;
      reject(new Error('无法加载人机验证脚本，请检查网络后重试'));
    };
    document.head.appendChild(script);
  });

  return turnstileLoaderPromise;
}

function countLeadingZeroBits(bytes: Uint8Array): number {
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

async function solvePowChallenge(challenge: string, difficulty: number): Promise<string> {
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

export const AuthModal: React.FC<AuthModalProps> = ({
  config,
  initialMode = 'login',
  initialInviteCode,
  onClose,
  onSuccess,
}) => {
  const { notify } = useToast();
  const normalizedInitialInvite = (initialInviteCode || '').trim().toUpperCase();
  const [mode, setMode] = useState<'login' | 'register'>(
    normalizedInitialInvite ? 'register' : initialMode
  );
  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [inviteCode, setInviteCode] = useState(normalizedInitialInvite);
  const [password, setPassword] = useState('');
  const [passwordConfirm, setPasswordConfirm] = useState('');
  const [website, setWebsite] = useState('');
  const [acceptedTerms, setAcceptedTerms] = useState(false);
  const [termsExpanded, setTermsExpanded] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submittingPhase, setSubmittingPhase] = useState<'idle' | 'pow' | 'submit'>('idle');
  const [error, setError] = useState('');

  const [turnstileToken, setTurnstileToken] = useState('');
  const [turnstileLoading, setTurnstileLoading] = useState(false);
  const [turnstileError, setTurnstileError] = useState('');
  const turnstileContainerRef = useRef<HTMLDivElement>(null);
  const turnstileWidgetIdRef = useRef<string | null>(null);

  const turnstileSiteKey = config?.turnstile_site_key?.trim() || '';
  const termsUrl = config ? buildToolURL(config, 'terms') : '/terms';
  const privacyUrl = config ? buildToolURL(config, 'privacy') : '/privacy';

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
      return;
    }

    let cancelled = false;
    setTurnstileLoading(true);
    setTurnstileError('');
    setTurnstileToken('');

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
              setTurnstileError('人机验证异常，请重试');
            }
          },
        });
        turnstileWidgetIdRef.current = widgetId;
      })
      .catch((err) => {
        if (!cancelled) {
          setTurnstileError(err instanceof Error ? err.message : '人机验证加载失败');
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
      if (turnstileSiteKey && !turnstileToken) {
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

        if (!turnstileSiteKey) {
          setSubmittingPhase('pow');
          const challengeRes = await api.getAuthChallenge();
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
          ...(turnstileSiteKey ? { turnstile_token: turnstileToken } : {}),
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

  return (
    <motion.div
      onClick={onClose}
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
      className="fixed inset-0 z-[85] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[2px]"
    >
      <motion.form
        onClick={(e) => e.stopPropagation()}
        onSubmit={handleSubmit}
        initial={{ opacity: 0, y: 10, scale: 0.97 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        exit={{ opacity: 0, y: 6, scale: 0.97 }}
        transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
        className={`max-h-[90vh] w-full ${mode === 'register' ? 'max-w-md' : 'max-w-sm'} space-y-4 overflow-y-auto rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl`}
      >
        <div className="flex items-center justify-between">
          <SpringTabs
            layoutId="auth-modal-mode"
            size="sm"
            value={mode}
            onChange={(m) => {
              setMode(m);
              setError('');
            }}
            options={[
              { value: 'login', label: '登录' },
              { value: 'register', label: '注册账号' },
            ]}
          />
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭登录窗口"
            className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Honeypot field */}
        <input
          type="text"
          name="website"
          value={website}
          onChange={(e) => setWebsite(e.target.value)}
          tabIndex={-1}
          autoComplete="off"
          className="hidden"
          aria-hidden="true"
        />

        {mode === 'register' && (
          <div>
            <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
              {config?.require_invite ? '邀请码' : '邀请码（可选）'}
            </label>
            <input
              required={Boolean(config?.require_invite)}
              value={inviteCode}
              onChange={(e) => setInviteCode(e.target.value.toUpperCase())}
              placeholder={config?.require_invite ? '请输入邀请码' : '如有邀请码可填写'}
              autoCapitalize="characters"
              spellCheck={false}
              className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 uppercase tracking-wider focus:border-[var(--accent)] focus:outline-none"
            />
          </div>
        )}

        {mode === 'register' && (
          <div>
            <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
              昵称（可选）
            </label>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如：林晓宇"
              className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
            />
          </div>
        )}

        <div>
          <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
            邮箱地址
          </label>
          <input
            required
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="name@company.com"
            className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
          />
        </div>

        <div>
          <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
            密码{mode === 'register' ? '（至少 8 位）' : ''}
          </label>
          <input
            required
            type="password"
            minLength={mode === 'register' ? 8 : undefined}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="请输入密码"
            className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
          />
        </div>

        {mode === 'register' && (
          <div>
            <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
              确认密码
            </label>
            <input
              required
              type="password"
              minLength={8}
              value={passwordConfirm}
              onChange={(e) => setPasswordConfirm(e.target.value)}
              placeholder="再次输入密码"
              className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
            />
          </div>
        )}

        {mode === 'register' && turnstileSiteKey && (
          <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3">
            <div className="t-sm mb-2 flex items-center gap-1.5 font-medium text-[var(--ink-secondary)]">
              <ShieldCheck className="h-4 w-4 text-[var(--accent)]" />
              <span>人机安全验证</span>
            </div>
            {turnstileLoading && (
              <p className="t-sm py-2 text-[var(--ink-muted)]">正在加载安全验证组件...</p>
            )}
            <div ref={turnstileContainerRef} className="min-h-[65px]" />
            {turnstileError && (
              <p className="t-sm mt-1.5 text-[var(--danger)]">{turnstileError}</p>
            )}
          </div>
        )}

        {mode === 'register' && (
          <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3.5">
            <div className="mb-2 flex items-center justify-between gap-2">
              <span className="t-sm font-semibold text-[var(--ink-primary)]">
                使用须知与免责声明
              </span>
              <button
                type="button"
                onClick={() => setTermsExpanded((v) => !v)}
                className="t-sm shrink-0 font-medium text-[var(--accent)] hover:underline"
              >
                {termsExpanded ? '收起条款' : '展开全部'}
              </button>
            </div>
            <div
              className={`${
                termsExpanded ? 'max-h-72' : 'max-h-28'
              } space-y-1.5 overflow-y-auto pr-1 text-[13px] leading-relaxed text-[var(--ink-secondary)]`}
            >
              <p>
                <strong className="font-medium text-[var(--ink-primary)]">1. 数据安全与隐私承诺：</strong>
                兔贝（ToolBay）为个人独立开发与维护的项目，你发布的源码与在线数据会留存于平台服务器。我们尊重你的数据隐私，不会查阅或向第三方出售、共享用户未公开的数据，基础账号信息仅用于注册与登录鉴权；请切勿存放账号密码、隐私证件、商业机密或支付信息等敏感内容。
              </p>
              <p>
                <strong className="font-medium text-[var(--ink-primary)]">2. 平台定位与环境维护：</strong>
                本平台仅用于学习交流与轻量化创意 / Idea 验证。请共同维护健康合规的使用环境，严禁发布或传播任何违反法律法规、侵权、钓鱼诈骗、恶意攻击或危害网络安全的行为。
              </p>
              <p>
                <strong className="font-medium text-[var(--ink-primary)]">3. 违规处理与反馈举报：</strong>
                平台严格遵守法律法规，不对任何违法违规行为作任何背书。一经发现违规内容，将立即下架并封禁相关账号；如在使用中发现违规内容，请随时通过应用右下角「反馈」渠道向管理员举报。
              </p>
              <p>
                <strong className="font-medium text-[var(--ink-primary)]">4. 免责声明：</strong>
                平台仅提供中立的技术托管工具服务，使用者对其发布及应用内产生的一切内容独立承担全部责任，平台及开发者不承担任何连带责任。
              </p>
            </div>
            <label className="mt-2.5 flex cursor-pointer items-start gap-2 border-t border-[var(--border-hairline)] pt-2.5 text-[13px] font-medium text-[var(--ink-primary)]">
              <input
                type="checkbox"
                checked={acceptedTerms}
                onChange={(e) => {
                  setAcceptedTerms(e.target.checked);
                  if (e.target.checked && (error.includes('免责声明') || error.includes('用户服务协议'))) {
                    setError('');
                  }
                }}
                className="mt-0.5 h-4 w-4 shrink-0 rounded border-[var(--border-strong)] accent-[var(--ink-primary)]"
              />
              <span>
                我已阅读并同意{' '}
                <a
                  href={termsUrl}
                  target="_blank"
                  rel="noreferrer"
                  onClick={(e) => e.stopPropagation()}
                  className="text-[var(--accent)] hover:underline"
                >
                  《用户服务协议》
                </a>{' '}
                与{' '}
                <a
                  href={privacyUrl}
                  target="_blank"
                  rel="noreferrer"
                  onClick={(e) => e.stopPropagation()}
                  className="text-[var(--accent)] hover:underline"
                >
                  《隐私保护政策》
                </a>
              </span>
            </label>
          </div>
        )}

        {error && <p className="t-sm text-[var(--danger)]">{error}</p>}

        <button
          type="submit"
          disabled={submitting || (mode === 'register' && !acceptedTerms)}
          className="t-body w-full rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
        >
          {submitLabel}
        </button>
      </motion.form>
    </motion.div>
  );
};
