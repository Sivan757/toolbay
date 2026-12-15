import React, { useEffect, useState } from 'react';
import { AlertCircle, CheckCircle2, Loader2 } from 'lucide-react';
import { api } from '../api';
import type { UserActor } from '../types';
import { BrandMark } from './BrandMark';
import { useToast } from './Toast';

interface OIDCCallbackViewProps {
  onSuccess: (returnTo: string, user: UserActor) => void;
  onBackHome: () => void;
  onOpenAuth?: () => void;
}

interface ParsedCallbackPayload {
  code: string;
  returnTo: string;
  error: string;
}

const exchangePromiseMap = new Map<
  string,
  Promise<{ token: string; user: UserActor; return_to?: string }>
>();

function parseSafeReturnTo(raw: string | null | undefined): string {
  const value = (raw || '').trim();
  if (!value || !value.startsWith('/') || value.startsWith('//') || value.startsWith('/api/')) {
    return '/';
  }
  return value;
}

function parseCallbackLocation(): ParsedCallbackPayload {
  const hashRaw = window.location.hash.startsWith('#')
    ? window.location.hash.slice(1)
    : window.location.hash;
  const hashParams = new URLSearchParams(hashRaw);
  const queryParams = new URLSearchParams(window.location.search);

  const code = (hashParams.get('code') || queryParams.get('code') || '').trim();
  const returnTo = parseSafeReturnTo(
    hashParams.get('return_to') || queryParams.get('return_to') || '/'
  );
  const error =
    (
      hashParams.get('error_description') ||
      hashParams.get('error') ||
      queryParams.get('error_description') ||
      queryParams.get('error') ||
      ''
    ).trim();

  return { code, returnTo, error };
}

function getOrStartExchange(code: string) {
  let promise = exchangePromiseMap.get(code);
  if (!promise) {
    promise = api.exchangeOIDCCode(code);
    exchangePromiseMap.set(code, promise);
    promise.finally(() => {
      window.setTimeout(() => {
        exchangePromiseMap.delete(code);
      }, 15000);
    });
  }
  return promise;
}

export const OIDCCallbackView: React.FC<OIDCCallbackViewProps> = ({
  onSuccess,
  onBackHome,
  onOpenAuth,
}) => {
  const { notify } = useToast();
  const [payload] = useState<ParsedCallbackPayload>(() => parseCallbackLocation());
  const [status, setStatus] = useState<'exchanging' | 'done' | 'error'>(() =>
    payload.error || !payload.code ? 'error' : 'exchanging'
  );
  const [errorMsg, setErrorMsg] = useState(() => {
    if (payload.error) return payload.error;
    if (!payload.code) return '未收到有效的登录交换码，请重新发起登录';
    return '';
  });

  useEffect(() => {
    // Immediately strip the sensitive fragment/query from the address bar.
    if (window.location.hash || window.location.search) {
      window.history.replaceState({}, '', '/auth/callback');
    }
  }, []);

  useEffect(() => {
    if (!payload.code || payload.error) return;
    let active = true;

    getOrStartExchange(payload.code)
      .then((res) => {
        if (!active) return;
        setStatus('done');
        const displayName = res.user.name || res.user.email || '开发者';
        notify(`欢迎回来，${displayName}`, 'success');
        const nextPath = parseSafeReturnTo(res.return_to || payload.returnTo);
        onSuccess(nextPath, res.user);
      })
      .catch((err) => {
        if (!active) return;
        setStatus('error');
        setErrorMsg(
          err instanceof Error ? err.message : '登录凭据交换失败或已过期，请重新登录'
        );
      });

    return () => {
      active = false;
    };
  }, [notify, onSuccess, payload.code, payload.error, payload.returnTo]);

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--bg-canvas)] px-4 py-12">
      <div className="tb-animate-dialog-in w-full max-w-md rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-7 shadow-sm">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
            <BrandMark size={26} />
          </div>
          <div className="min-w-0">
            <h1 className="t-heading text-[var(--ink-primary)]">统一身份认证 · 兔贝 ToolBay</h1>
            <p className="t-sm text-[var(--ink-muted)]">OAuth2 / OIDC 安全登录回调</p>
          </div>
        </div>

        {status === 'exchanging' && (
          <div className="mt-6 flex items-center gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
            <Loader2 className="h-5 w-5 shrink-0 animate-spin text-[var(--accent)]" />
            <div className="min-w-0">
              <p className="t-body font-medium text-[var(--ink-primary)]">正在完成身份验证...</p>
              <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">
                正在安全换取工作台会话，完成后将自动跳转
              </p>
            </div>
          </div>
        )}

        {status === 'done' && (
          <div className="mt-6 flex items-center gap-3 rounded-xl border border-[var(--ok)]/25 bg-[var(--mint-soft)] p-4">
            <CheckCircle2 className="h-5 w-5 shrink-0 text-[var(--ok)]" />
            <div className="min-w-0">
              <p className="t-body font-medium text-[var(--ink-primary)]">登录成功，正在进入...</p>
              <p className="t-sm mt-0.5 text-[var(--ink-secondary)]">正在同步你的工作空间与权限</p>
            </div>
          </div>
        )}

        {status === 'error' && (
          <div className="mt-6 space-y-4">
            <div className="flex items-start gap-3 rounded-xl border border-[var(--danger)]/25 bg-[var(--danger)]/5 p-4">
              <AlertCircle className="mt-0.5 h-5 w-5 shrink-0 text-[var(--danger)]" />
              <div className="min-w-0">
                <p className="t-body font-medium text-[var(--ink-primary)]">无法完成登录</p>
                <p className="t-sm mt-1 break-words text-[var(--ink-secondary)]">{errorMsg}</p>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                onClick={onBackHome}
                className="t-sm flex-1 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-2.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
              >
                返回首页
              </button>
              {onOpenAuth && (
                <button
                  type="button"
                  onClick={() => {
                    onBackHome();
                    onOpenAuth();
                  }}
                  className="t-sm flex-1 rounded-xl bg-[var(--ink-primary)] px-4 py-2.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                >
                  重新登录
                </button>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
