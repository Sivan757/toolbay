import React, { useEffect, useMemo, useState } from 'react';
import { CheckCircle2, ShieldCheck, Terminal, XCircle } from 'lucide-react';
import { api } from '../api';
import { useToast } from './Toast';
import type { UserActor } from '../types';

interface OAuthAuthorizeViewProps {
  mode: 'pkce' | 'device';
  user: UserActor | null;
  onNeedLogin: () => void;
  onBackHome: () => void;
}

export const OAuthAuthorizeView: React.FC<OAuthAuthorizeViewProps> = ({
  mode,
  user,
  onNeedLogin,
  onBackHome,
}) => {
  const { notify } = useToast();
  const params = useMemo(() => new URLSearchParams(window.location.search), []);

  const [userCode, setUserCode] = useState(() => (params.get('user_code') || '').toUpperCase());
  const [deviceInfo, setDeviceInfo] = useState<{
    user_code: string;
    device_name: string;
    client_id: string;
    status: string;
  } | null>(null);
  const [lookupError, setLookupError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [doneStatus, setDoneStatus] = useState<'approved' | 'denied' | ''>('');

  const pkceClientId = params.get('client_id') || 'toolbay-cli';
  const pkceRedirectURI = params.get('redirect_uri') || '';
  const pkceChallenge = params.get('code_challenge') || '';
  const pkceMethod = params.get('code_challenge_method') || 'S256';
  const pkceState = params.get('state') || '';
  const pkceDeviceName = params.get('device_name') || 'Terminal CLI';

  useEffect(() => {
    if (mode !== 'device' || !user || !userCode.trim()) return;
    setLookupError('');
    api
      .oauthDeviceLookup(userCode.trim())
      .then((info) => setDeviceInfo(info))
      .catch((err) => {
        setDeviceInfo(null);
        setLookupError(err instanceof Error ? err.message : '授权码无效或已过期');
      });
  }, [mode, user, userCode]);

  const handlePKCEApprove = async () => {
    if (!pkceRedirectURI || !pkceChallenge) {
      notify('OAuth 请求参数不完整，请回到终端重新发起登录', 'error');
      return;
    }
    setSubmitting(true);
    try {
      const res = await api.oauthAuthorize({
        client_id: pkceClientId,
        redirect_uri: pkceRedirectURI,
        code_challenge: pkceChallenge,
        code_challenge_method: pkceMethod,
        state: pkceState,
        device_name: pkceDeviceName,
      });
      window.location.href = res.redirect_to;
    } catch (err) {
      notify(err instanceof Error ? err.message : '授权失败', 'error');
      setSubmitting(false);
    }
  };

  const handlePKCEDeny = () => {
    if (pkceRedirectURI) {
      const target = new URL(pkceRedirectURI);
      target.searchParams.set('error', 'access_denied');
      if (pkceState) target.searchParams.set('state', pkceState);
      window.location.href = target.toString();
      return;
    }
    onBackHome();
  };

  const handleDeviceAction = async (action: 'approve' | 'deny') => {
    setSubmitting(true);
    try {
      const res = await api.oauthDeviceApprove(userCode.trim(), action);
      setDoneStatus(res.status === 'denied' ? 'denied' : 'approved');
      notify(action === 'approve' ? '设备授权成功，请返回终端' : '已拒绝授权请求', 'info');
    } catch (err) {
      notify(err instanceof Error ? err.message : '处理失败', 'error');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--bg-canvas)] px-4 py-12">
      <div className="w-full max-w-md rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-7 shadow-sm">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[var(--ink-primary)] text-white">
            <Terminal className="h-5 w-5" />
          </div>
          <div>
            <h1 className="t-heading">
              {mode === 'pkce' ? '授权 ToolBay CLI 访问' : '设备码授权确认'}
            </h1>
            <p className="t-sm text-[var(--ink-muted)]">OAuth 2.0 安全登录授权</p>
          </div>
        </div>

        {doneStatus ? (
          <div className="mt-6 space-y-4">
            <div className="flex items-start gap-3 rounded-xl bg-[var(--bg-canvas)] p-4">
              {doneStatus === 'approved' ? (
                <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0 text-[var(--ok)]" />
              ) : (
                <XCircle className="mt-0.5 h-5 w-5 shrink-0 text-[var(--danger)]" />
              )}
              <div>
                <p className="t-body font-medium text-[var(--ink-primary)]">
                  {doneStatus === 'approved' ? '授权已完成' : '已拒绝该授权请求'}
                </p>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  你可以关闭此页面，直接回到终端或 AI Agent 继续操作。
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={onBackHome}
              className="t-sm w-full rounded-lg border border-[var(--border-hairline)] py-2.5 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
            >
              返回 ToolBay 首页
            </button>
          </div>
        ) : !user ? (
          <div className="mt-6 space-y-4">
            <p className="t-body text-[var(--ink-secondary)]">
              请先登录或注册你的 ToolBay 账号，以确认将名下工具与数据操作权限授予命令行设备。
            </p>
            <button
              type="button"
              onClick={onNeedLogin}
              className="t-sm w-full rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity hover:opacity-90"
            >
              登录 / 注册并继续授权
            </button>
          </div>
        ) : mode === 'pkce' ? (
          <div className="mt-6 space-y-5">
            <div className="space-y-2.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="t-sm flex justify-between gap-2">
                <span className="text-[var(--ink-muted)]">授权账号</span>
                <span className="font-medium text-[var(--ink-primary)]">
                  {user.name} ({user.email})
                </span>
              </div>
              <div className="t-sm flex justify-between gap-2">
                <span className="text-[var(--ink-muted)]">请求设备</span>
                <span className="t-mono font-medium text-[var(--ink-primary)]">{pkceDeviceName}</span>
              </div>
              <div className="t-sm flex items-start justify-between gap-2 border-t border-[var(--border-hairline)] pt-2.5">
                <span className="text-[var(--ink-muted)]">授予权限</span>
                <span className="inline-flex items-center gap-1 text-right text-[var(--ink-secondary)]">
                  <ShieldCheck className="h-4 w-4 shrink-0 text-[var(--ok)]" />
                  发布微应用、切换版本与读写数据
                </span>
              </div>
            </div>

            <div className="flex gap-2.5">
              <button
                type="button"
                onClick={handlePKCEDeny}
                disabled={submitting}
                className="t-sm flex-1 rounded-lg border border-[var(--border-hairline)] py-2.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
              >
                拒绝
              </button>
              <button
                type="button"
                onClick={() => void handlePKCEApprove()}
                disabled={submitting || !pkceRedirectURI || !pkceChallenge}
                className="t-sm flex-1 rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
              >
                {submitting ? '正在授权...' : '确认授权'}
              </button>
            </div>
          </div>
        ) : (
          <div className="mt-6 space-y-5">
            <div>
              <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                终端显示的设备授权码
              </label>
              <input
                value={userCode}
                onChange={(e) => setUserCode(e.target.value.toUpperCase())}
                placeholder="例如：ABCD-1234"
                className="t-heading t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-2.5 tracking-widest text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
              {lookupError && (
                <p className="t-sm mt-2 text-[var(--danger)]">{lookupError}</p>
              )}
              {deviceInfo && (
                <p className="t-sm mt-2 text-[var(--ink-secondary)]">
                  设备：{deviceInfo.device_name} · 账号：{user.email}
                </p>
              )}
            </div>

            <div className="flex gap-2.5">
              <button
                type="button"
                onClick={() => void handleDeviceAction('deny')}
                disabled={submitting || !deviceInfo}
                className="t-sm flex-1 rounded-lg border border-[var(--border-hairline)] py-2.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] disabled:opacity-40"
              >
                拒绝
              </button>
              <button
                type="button"
                onClick={() => void handleDeviceAction('approve')}
                disabled={submitting || !deviceInfo}
                className="t-sm flex-1 rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-40"
              >
                {submitting ? '处理中...' : '确认授权'}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
