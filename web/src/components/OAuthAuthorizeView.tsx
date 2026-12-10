import React, { useEffect, useMemo, useState } from 'react';
import { CheckCircle2, ShieldCheck, XCircle } from 'lucide-react';
import { api } from '../api';
import { BrandMark } from './BrandMark';
import { useToast } from './Toast';
import type { UserActor } from '../types';

interface OAuthAuthorizeViewProps {
  mode: 'pkce' | 'device' | 'sandbox';
  user: UserActor | null;
  onNeedLogin: () => void;
  onBackHome: () => void;
}

function parseSafeOrigin(raw: string): string {
  if (!raw) return '';
  try {
    const u = new URL(raw);
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return '';
    return u.origin;
  } catch {
    return '';
  }
}

function parseSafeReturnURL(raw: string, targetOrigin: string): string {
  if (!raw || !targetOrigin) return '';
  try {
    const u = new URL(raw);
    if ((u.protocol !== 'http:' && u.protocol !== 'https:') || u.origin !== targetOrigin) {
      return '';
    }
    return raw.startsWith(targetOrigin) ? raw : '';
  } catch {
    return '';
  }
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
  const [sandboxToolName, setSandboxToolName] = useState(
    () => (params.get('tool_name') || params.get('name') || '').trim()
  );
  const [sandboxFallbackMsg, setSandboxFallbackMsg] = useState('');

  const pkceClientId = params.get('client_id') || 'toolbay-cli';
  const pkceRedirectURI = params.get('redirect_uri') || '';
  const pkceChallenge = params.get('code_challenge') || '';
  const pkceMethod = params.get('code_challenge_method') || 'S256';
  const pkceState = params.get('state') || '';
  const pkceDeviceName = params.get('device_name') || 'Terminal CLI';

  const sandboxSlug = (params.get('slug') || '').trim();
  const sandboxOriginParam = (params.get('origin') || '').trim();
  const sandboxState = params.get('state') || '';
  const sandboxReturnURLParam = (params.get('return_url') || '').trim();
  const targetOrigin = useMemo(() => parseSafeOrigin(sandboxOriginParam), [sandboxOriginParam]);
  const safeReturnURL = useMemo(
    () => parseSafeReturnURL(sandboxReturnURLParam, targetOrigin),
    [sandboxReturnURLParam, targetOrigin]
  );
  const sandboxDisplayName = sandboxToolName || sandboxSlug || '未知微应用';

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

  const handleSandboxApprove = async () => {
    if (!sandboxSlug || !targetOrigin) {
      notify('授权请求参数不完整或来源地址无效，请回到微应用重新发起登录', 'error');
      return;
    }
    setSubmitting(true);
    try {
      const res = await api.oauthSandboxAuthorize(sandboxSlug, targetOrigin);
      if (res.tool_name) {
        setSandboxToolName(res.tool_name);
      }
      const authorizedSlug = res.slug || sandboxSlug;
      if (window.opener) {
        window.opener.postMessage(
          { type: 'toolbay:auth-code', slug: authorizedSlug, state: sandboxState, code: res.code },
          targetOrigin
        );
        setSandboxFallbackMsg('已授权，若窗口未自动关闭请手动关闭返回微应用');
        setDoneStatus('approved');
        window.close();
        return;
      }
      if (safeReturnURL) {
        const base = safeReturnURL.split('#')[0];
        window.location.href = `${base}#tb_auth_code=${encodeURIComponent(res.code)}&state=${encodeURIComponent(sandboxState)}`;
        return;
      }
      setSandboxFallbackMsg('已授权，若窗口未自动关闭请手动关闭返回微应用');
      setDoneStatus('approved');
    } catch (err) {
      notify(err instanceof Error ? err.message : '授权失败', 'error');
    } finally {
      setSubmitting(false);
    }
  };

  const handleSandboxCancel = () => {
    if (window.opener && targetOrigin) {
      try {
        window.opener.postMessage(
          { type: 'toolbay:auth-denied', slug: sandboxSlug, state: sandboxState },
          targetOrigin
        );
      } catch {
        // ignore postMessage failure
      }
      setSandboxFallbackMsg('已取消授权，若窗口未自动关闭请手动关闭返回微应用');
      setDoneStatus('denied');
      window.close();
      return;
    }
    onBackHome();
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--bg-canvas)] px-4 py-12">
      <div className="w-full max-w-md rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-7 shadow-sm">
        <div className="flex items-center gap-3">
          <BrandMark size={28} />
          <div>
            <h1 className="t-heading">
              {mode === 'sandbox'
                ? '授权登录微应用 · 兔贝 ToolBay'
                : mode === 'pkce'
                  ? '授权接入 兔贝 ToolBay'
                  : '设备码授权确认 · 兔贝 ToolBay'}
            </h1>
            <p className="t-sm text-[var(--ink-muted)]">
              {mode === 'sandbox' ? '微应用安全身份授权' : 'OAuth 2.0 安全登录授权'}
            </p>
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
                  {doneStatus === 'approved'
                    ? '授权已完成'
                    : mode === 'sandbox'
                      ? '已取消授权'
                      : '已拒绝该授权请求'}
                </p>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  {mode === 'sandbox'
                    ? sandboxFallbackMsg || '已授权，若窗口未自动关闭请手动关闭返回微应用'
                    : '你可以关闭此页面，直接回到终端或 AI Agent 继续操作。'}
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={onBackHome}
              className="t-sm w-full rounded-lg border border-[var(--border-hairline)] py-2.5 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
            >
              返回 兔贝 ToolBay 首页
            </button>
          </div>
        ) : !user ? (
          <div className="mt-6 space-y-4">
            {mode === 'sandbox' ? (
              <p className="t-body text-[var(--ink-secondary)]">
                微应用「{sandboxDisplayName}」请求使用你的 兔贝 ToolBay 基础身份标识（仅分享用户 ID 与显示昵称，不会提供邮箱、密码或账号管理权限）。请先登录或注册你的账号后继续。
              </p>
            ) : (
              <p className="t-body text-[var(--ink-secondary)]">
                请先登录或注册你的 兔贝 ToolBay 账号，以确认将名下工具与数据操作权限授予命令行设备。
              </p>
            )}
            <button
              type="button"
              onClick={onNeedLogin}
              className="t-sm w-full rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity hover:opacity-90"
            >
              登录 / 注册并继续授权
            </button>
          </div>
        ) : mode === 'sandbox' ? (
          <div className="mt-6 space-y-5">
            <p className="t-body text-[var(--ink-secondary)]">
              微应用「{sandboxDisplayName}」请求使用你的 兔贝 ToolBay 基础身份标识（仅分享用户 ID 与显示昵称，不会提供邮箱、密码或账号管理权限）。
            </p>

            <div className="space-y-2.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
              <div className="t-sm flex justify-between gap-2">
                <span className="shrink-0 text-[var(--ink-muted)]">授权账号</span>
                <span className="truncate font-medium text-[var(--ink-primary)]">
                  {user.name}
                  {user.handle ? ` (@${user.handle})` : ''}
                </span>
              </div>
              <div className="t-sm flex justify-between gap-2">
                <span className="shrink-0 text-[var(--ink-muted)]">微应用</span>
                <span className="t-mono truncate font-medium text-[var(--ink-primary)]">
                  {sandboxDisplayName}
                </span>
              </div>
              <div className="t-sm flex justify-between gap-2">
                <span className="shrink-0 text-[var(--ink-muted)]">来源地址</span>
                <span className="t-mono truncate text-[var(--ink-secondary)]">
                  {targetOrigin || sandboxOriginParam || '未提供'}
                </span>
              </div>
              <div className="t-sm flex items-start justify-between gap-2 border-t border-[var(--border-hairline)] pt-2.5">
                <span className="shrink-0 text-[var(--ink-muted)]">分享信息</span>
                <span className="inline-flex items-center gap-1 text-right text-[var(--ink-secondary)]">
                  <ShieldCheck className="h-4 w-4 shrink-0 text-[var(--ok)]" />
                  仅用户 ID 与显示昵称
                </span>
              </div>
            </div>

            {(!sandboxSlug || !targetOrigin) && (
              <p className="t-sm rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/8 px-3 py-2 text-[var(--danger)]">
                授权参数不完整或来源地址无效，请回到微应用重新发起登录。
              </p>
            )}

            <div className="flex gap-2.5">
              <button
                type="button"
                onClick={handleSandboxCancel}
                disabled={submitting}
                className="t-sm flex-1 rounded-lg border border-[var(--border-hairline)] py-2.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
              >
                取消
              </button>
              <button
                type="button"
                onClick={() => void handleSandboxApprove()}
                disabled={submitting || !sandboxSlug || !targetOrigin}
                className="t-sm flex-1 rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
              >
                {submitting ? '正在授权...' : '确认授权并继续'}
              </button>
            </div>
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
