import React, { useEffect, useMemo, useRef, useState } from 'react';
import { CheckCircle2, ShieldCheck, XCircle } from 'lucide-react';
import { api } from '../api';
import { getCategoryAccentHex } from '../categories';
import type { UserActor, VisitorAuthScope } from '../types';
import { BrandMark } from './BrandMark';
import { ProfileModal } from './ProfileModal';
import { useToast } from './Toast';
import { SandboxAuthorizeCard } from './auth/SandboxAuthorizeCard';

interface OAuthAuthorizeViewProps {
  mode: 'pkce' | 'device' | 'sandbox';
  user: UserActor | null;
  sessionLoading?: boolean;
  onNeedLogin: () => void;
  onBackHome: () => void;
  onUserUpdated?: (user: UserActor) => void;
  onSwitchAccount?: () => void;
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
    if ((u.protocol !== 'http:' && u.protocol !== 'https:') || u.origin !== targetOrigin) return '';
    return raw.startsWith(targetOrigin) ? raw : '';
  } catch {
    return '';
  }
}

function parseRequestedScopes(raw: string | null): VisitorAuthScope[] {
  if (!raw || !raw.trim()) return ['id', 'profile'];
  const tokens = raw.split(',').map((s) => s.trim().toLowerCase());
  const out: VisitorAuthScope[] = ['id'];
  if (tokens.includes('profile')) out.push('profile');
  return out;
}

function formatOriginHost(origin: string): string {
  if (!origin) return '未提供';
  try {
    return new URL(origin).host || origin;
  } catch {
    return origin;
  }
}

export const OAuthAuthorizeView: React.FC<OAuthAuthorizeViewProps> = ({
  mode,
  user,
  sessionLoading = false,
  onNeedLogin,
  onBackHome,
  onUserUpdated,
  onSwitchAccount,
}) => {
  const { notify } = useToast();
  const locationSearch = window.location.search;
  const params = useMemo(() => new URLSearchParams(locationSearch), [locationSearch]);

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
  const [sandboxFallbackMsg, setSandboxFallbackMsg] = useState('');
  const [profileModalOpen, setProfileModalOpen] = useState(false);
  const [profilePatch, setProfilePatch] = useState<Pick<
    UserActor,
    'id' | 'name' | 'handle' | 'avatar'
  > | null>(null);

  const pkceClientId = params.get('client_id') || 'toolbay-cli';
  const pkceRedirectURI = params.get('redirect_uri') || '';
  const pkceChallenge = params.get('code_challenge') || '';
  const pkceMethod = params.get('code_challenge_method') || 'S256';
  const pkceState = params.get('state') || '';
  const pkceDeviceName = params.get('device_name') || 'Terminal CLI';

  const sandboxSlug = (params.get('slug') || '').trim();
  const sandboxInitialName = (params.get('tool_name') || params.get('name') || '').trim();
  const sandboxOriginParam = (params.get('origin') || '').trim();
  const sandboxState = params.get('state') || '';
  const sandboxTx = (params.get('tx') || '').trim();
  const sandboxReturnURLParam = (params.get('return_url') || '').trim();
  const sandboxPrompt = params.get('prompt') === 'consent' ? 'consent' : 'auto';
  const wantsSwitchAccount = params.get('switch_account') === '1';
  const requestedScopes = useMemo(() => parseRequestedScopes(params.get('scopes')), [params]);
  const autoPromptedRef = useRef(false);
  const switchedAccountRef = useRef(false);

  const targetOrigin = useMemo(() => parseSafeOrigin(sandboxOriginParam), [sandboxOriginParam]);
  const safeReturnURL = useMemo(
    () => parseSafeReturnURL(sandboxReturnURLParam, targetOrigin),
    [sandboxReturnURLParam, targetOrigin]
  );
  const sandboxDisplayName = sandboxInitialName || sandboxSlug || '此微应用';

  useEffect(() => {
    if (mode !== 'sandbox' || sessionLoading || doneStatus) return;
    if (wantsSwitchAccount && user && onSwitchAccount && !switchedAccountRef.current) {
      switchedAccountRef.current = true;
      autoPromptedRef.current = true;
      const nextParams = new URLSearchParams(window.location.search);
      nextParams.delete('switch_account');
      const qs = nextParams.toString();
      window.history.replaceState(null, '', `${window.location.pathname}${qs ? `?${qs}` : ''}`);
      onSwitchAccount();
      return;
    }
    if (!user && !autoPromptedRef.current) {
      autoPromptedRef.current = true;
      onNeedLogin();
    }
  }, [mode, sessionLoading, user, doneStatus, wantsSwitchAccount, onSwitchAccount, onNeedLogin]);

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
      notify('授权请求参数不完整，请回到终端重新发起登录', 'error');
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

  const handleSandboxCancel = () => {
    if (sandboxTx && sandboxSlug && targetOrigin) {
      void api
        .oauthSandboxDeny({ tx_id: sandboxTx, slug: sandboxSlug, origin: targetOrigin })
        .catch(() => {
          // ignore network errors on cancel
        });
    }
    if (typeof BroadcastChannel === 'function' && sandboxSlug && sandboxState) {
      try {
        const bc = new BroadcastChannel('toolbay:sandbox-auth');
        bc.postMessage({
          type: 'toolbay:auth-denied',
          slug: sandboxSlug,
          state: sandboxState,
          origin: targetOrigin,
        });
        bc.close();
      } catch {
        // ignore BroadcastChannel failure
      }
    }
    if (window.opener && targetOrigin) {
      try {
        window.opener.postMessage(
          { type: 'toolbay:auth-denied', slug: sandboxSlug, state: sandboxState },
          targetOrigin
        );
      } catch {
        // ignore postMessage failure
      }
    }
    if (window.opener || sandboxTx) {
      setSandboxFallbackMsg('已暂不授权，可以关闭此窗口返回应用');
      setDoneStatus('denied');
      window.close();
      return;
    }
    if (safeReturnURL) {
      window.location.href = safeReturnURL;
      return;
    }
    onBackHome();
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[#FAF8F5] px-4 py-10 sm:py-12">
      <div className="w-full max-w-md overflow-hidden rounded-2xl border border-[#E8E4DC] bg-[#FFFFFF] p-5 shadow-sm sm:p-7">
        <div className="flex items-center gap-3">
          <BrandMark size={28} />
          <div className="min-w-0">
            <h1 className="t-heading truncate text-[#171615]">
              {mode === 'sandbox'
                ? '使用兔贝账号登录'
                : mode === 'pkce'
                  ? '授权接入 兔贝 ToolBay'
                  : '设备码授权确认 · 兔贝 ToolBay'}
            </h1>
            <p className="t-sm text-[var(--ink-muted)]">
              {mode === 'sandbox' ? '轻点即可进入微应用' : '安全登录授权'}
            </p>
          </div>
        </div>

        {doneStatus ? (
          <div className="mt-6 space-y-4">
            <div className="flex items-start gap-3 rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] p-4">
              {doneStatus === 'approved' ? (
                <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0 text-[var(--ok)]" />
              ) : (
                <XCircle className="mt-0.5 h-5 w-5 shrink-0 text-[var(--danger)]" />
              )}
              <div className="min-w-0">
                <p className="t-body font-medium text-[#171615]">
                  {doneStatus === 'approved'
                    ? '已完成登录授权'
                    : mode === 'sandbox'
                      ? '已暂不授权'
                      : '已拒绝该授权请求'}
                </p>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  {mode === 'sandbox'
                    ? sandboxFallbackMsg || '已授权，若窗口未自动关闭请手动关闭返回应用'
                    : '你可以关闭此页面，直接回到终端或 AI Agent 继续操作。'}
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={onBackHome}
              className="t-sm w-full rounded-xl border border-[#E8E4DC] py-2.5 font-medium text-[#171615] hover:bg-[var(--bg-subtle)]"
            >
              返回 兔贝 ToolBay 首页
            </button>
          </div>
        ) : !user ? (
          <div className="mt-6 space-y-4">
            {mode === 'sandbox' ? (
              <>
                <div className="flex items-center gap-3 rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] p-4">
                  <div
                    className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border border-[#E8E4DC] bg-white text-[16px] font-semibold text-[#171615]"
                    style={{ borderTop: `3px solid ${getCategoryAccentHex('', sandboxSlug)}` }}
                  >
                    {sandboxDisplayName.slice(0, 1).toUpperCase()}
                  </div>
                  <div className="min-w-0">
                    <p className="t-body truncate font-semibold text-[#171615]">
                      {sandboxDisplayName}
                    </p>
                    <p className="t-sm t-mono truncate text-[var(--ink-muted)]">
                      {formatOriginHost(targetOrigin || sandboxOriginParam)}
                    </p>
                  </div>
                </div>
                <p className="t-body text-[var(--ink-secondary)]">
                  先登录兔贝账号，即可一键授权使用。你可以自由选择是否分享昵称与头像，不会提供邮箱、密码或账号管理权限。
                </p>
              </>
            ) : (
              <p className="t-body text-[var(--ink-secondary)]">
                请先登录或注册你的 兔贝 ToolBay 账号，以确认将名下工具与数据操作权限授予命令行设备。
              </p>
            )}
            <button
              type="button"
              onClick={onNeedLogin}
              className="t-sm w-full rounded-xl bg-[#171615] py-2.5 font-medium text-white transition-opacity hover:opacity-90"
            >
              {mode === 'sandbox' ? '登录 / 注册并继续' : '登录 / 注册并继续授权'}
            </button>
            {mode === 'sandbox' && (
              <button
                type="button"
                onClick={handleSandboxCancel}
                className="t-sm w-full rounded-xl border border-[#E8E4DC] bg-white py-2.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
              >
                取消
              </button>
            )}
          </div>
        ) : mode === 'sandbox' ? (
          <SandboxAuthorizeCard
            user={user}
            slug={sandboxSlug}
            targetOrigin={targetOrigin}
            rawOriginParam={sandboxOriginParam}
            state={sandboxState}
            txId={sandboxTx}
            safeReturnURL={safeReturnURL}
            prompt={sandboxPrompt}
            requestedScopes={requestedScopes}
            initialToolName={sandboxInitialName}
            profilePatch={profilePatch}
            onApproved={(msg) => {
              setSandboxFallbackMsg(msg);
              setDoneStatus('approved');
            }}
            onCancel={handleSandboxCancel}
            onOpenProfile={() => setProfileModalOpen(true)}
            onSwitchAccount={onSwitchAccount}
          />
        ) : mode === 'pkce' ? (
          <div className="mt-6 space-y-5">
            <div className="space-y-2.5 rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] p-4">
              <div className="t-sm flex justify-between gap-2">
                <span className="text-[var(--ink-muted)]">授权账号</span>
                <span className="truncate font-medium text-[#171615]">
                  {user.name} ({user.email})
                </span>
              </div>
              <div className="t-sm flex justify-between gap-2">
                <span className="text-[var(--ink-muted)]">请求设备</span>
                <span className="t-mono truncate font-medium text-[#171615]">{pkceDeviceName}</span>
              </div>
              <div className="t-sm flex items-start justify-between gap-2 border-t border-[#E8E4DC] pt-2.5">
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
                className="t-sm flex-1 rounded-xl border border-[#E8E4DC] py-2.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
              >
                拒绝
              </button>
              <button
                type="button"
                onClick={() => void handlePKCEApprove()}
                disabled={submitting || !pkceRedirectURI || !pkceChallenge}
                className="t-sm flex-1 rounded-xl bg-[#171615] py-2.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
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
                className="t-heading t-mono w-full rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] px-4 py-2.5 tracking-widest text-[#171615] focus:border-[var(--accent)] focus:outline-none"
              />
              {lookupError && <p className="t-sm mt-2 text-[var(--danger)]">{lookupError}</p>}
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
                className="t-sm flex-1 rounded-xl border border-[#E8E4DC] py-2.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] disabled:opacity-40"
              >
                拒绝
              </button>
              <button
                type="button"
                onClick={() => void handleDeviceAction('approve')}
                disabled={submitting || !deviceInfo}
                className="t-sm flex-1 rounded-xl bg-[#171615] py-2.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-40"
              >
                {submitting ? '处理中...' : '确认授权'}
              </button>
            </div>
          </div>
        )}
      </div>

      {profileModalOpen && user && (
        <ProfileModal
          user={user}
          initialTab="profile"
          onClose={() => setProfileModalOpen(false)}
          onSaved={(updated) => {
            onUserUpdated?.(updated);
            setProfilePatch({
              id: updated.id,
              name: updated.name,
              handle: updated.handle,
              avatar: updated.avatar,
            });
          }}
        />
      )}
    </div>
  );
};
