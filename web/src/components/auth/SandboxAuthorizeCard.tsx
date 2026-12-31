import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Check, Loader2, Lock } from 'lucide-react';
import { ApiError, api, buildToolThumbnailURL } from '../../api';
import { getCategoryAccentHex } from '../../categories';
import type { SandboxOAuthInfo, UserActor, VisitorAuthScope } from '../../types';
import { useToast } from '../Toast';

interface SandboxAuthorizeCardProps {
  user: UserActor;
  slug: string;
  targetOrigin: string;
  rawOriginParam: string;
  state: string;
  txId?: string;
  safeReturnURL: string;
  prompt: 'auto' | 'consent';
  requestedScopes: VisitorAuthScope[];
  initialToolName: string;
  onApproved: (fallbackMsg: string) => void;
  onCancel: () => void;
  onOpenProfile: () => void;
  onSwitchAccount?: () => void;
  profilePatch?: Pick<UserActor, 'id' | 'name' | 'handle' | 'avatar'> | null;
}

function formatOriginHost(origin: string): string {
  if (!origin) return '未提供';
  try {
    return new URL(origin).host || origin;
  } catch {
    return origin;
  }
}

export const SandboxAuthorizeCard: React.FC<SandboxAuthorizeCardProps> = ({
  user,
  slug,
  targetOrigin,
  rawOriginParam,
  state,
  txId,
  safeReturnURL,
  prompt,
  requestedScopes,
  initialToolName,
  onApproved,
  onCancel,
  onOpenProfile,
  onSwitchAccount,
  profilePatch,
}) => {
  const { notify } = useToast();
  const [toolName, setToolName] = useState(initialToolName);
  const [info, setInfo] = useState<SandboxOAuthInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [infoError, setInfoError] = useState('');
  const [infoBlocked, setInfoBlocked] = useState(false);
  const [appThumbFailed, setAppThumbFailed] = useState(false);
  const [avatarFailed, setAvatarFailed] = useState(false);
  const [shareProfile, setShareProfile] = useState(() => requestedScopes.includes('profile'));
  const [rememberGrant, setRememberGrant] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [silentAuthorizing, setSilentAuthorizing] = useState(false);

  const userId = user.id;
  const autoAttemptKeyRef = useRef('');
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const displayName = info?.tool_name || toolName || slug || '此微应用';
  const accentHex = getCategoryAccentHex(info?.category || '', info?.slug || slug);
  const appThumbSrc =
    info?.has_custom_thumbnail && info.thumbnail_tag && !appThumbFailed
      ? buildToolThumbnailURL(info.slug, info.thumbnail_tag)
      : '';

  const finishRedirect = useCallback(
    (code: string, authorizedSlug: string, nextToolName?: string, txDelivered?: boolean) => {
      if (nextToolName) setToolName(nextToolName);
      if (typeof BroadcastChannel === 'function' && authorizedSlug && state) {
        try {
          const bc = new BroadcastChannel('toolbay:sandbox-auth');
          bc.postMessage({
            type: 'toolbay:auth-code',
            slug: authorizedSlug,
            state,
            code,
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
            { type: 'toolbay:auth-code', slug: authorizedSlug, state, code },
            targetOrigin
          );
        } catch {
          // ignore postMessage failure
        }
      }
      if (window.opener || txDelivered) {
        setSilentAuthorizing(false);
        onApproved(
          txDelivered && !window.opener
            ? '原应用已自动完成登录，可以安全关闭此窗口'
            : '已授权，若窗口未自动关闭请手动关闭返回应用'
        );
        window.close();
        return;
      }
      if (safeReturnURL) {
        const base = safeReturnURL.split('#')[0];
        window.location.href = `${base}#tb_auth_code=${encodeURIComponent(code)}&state=${encodeURIComponent(state)}`;
        return;
      }
      setSilentAuthorizing(false);
      onApproved('已授权，若窗口未自动关闭请手动关闭返回应用');
    },
    [onApproved, safeReturnURL, state, targetOrigin]
  );

  const loadInfo = useCallback(async () => {
    if (!slug || !userId) return;
    setLoading(true);
    setInfoError('');
    setInfoBlocked(false);
    try {
      const next = await api.getSandboxOAuthInfo(slug);
      if (!mountedRef.current) return;
      setInfo(next);
      setToolName(next.tool_name || slug);
      setAppThumbFailed(false);
      setAvatarFailed(false);
      const grantedSet = new Set(next.granted_scopes || []);
      const key = `${next.slug}:${userId}:${requestedScopes.join(',')}`;
      if (
        targetOrigin &&
        prompt !== 'consent' &&
        next.granted &&
        requestedScopes.every((s) => grantedSet.has(s)) &&
        autoAttemptKeyRef.current !== key
      ) {
        setSilentAuthorizing(true);
      }
    } catch (err) {
      if (!mountedRef.current) return;
      setInfo(null);
      if (err instanceof ApiError && (err.status === 410 || err.status === 404)) {
        setInfoBlocked(true);
        setInfoError(err.status === 410 ? '此应用已下线，暂时无法登录' : '未找到该微应用，请确认链接是否正确');
      } else {
        setInfoError(err instanceof Error ? err.message : '加载应用信息失败');
      }
    } finally {
      if (mountedRef.current) setLoading(false);
    }
  }, [prompt, requestedScopes, slug, targetOrigin, userId]);

  useEffect(() => {
    void loadInfo();
  }, [loadInfo]);

  useEffect(() => {
    if (!info || !targetOrigin || prompt === 'consent' || !info.granted) return;
    const grantedSet = new Set(info.granted_scopes || []);
    if (!requestedScopes.every((s) => grantedSet.has(s))) return;
    const key = `${info.slug}:${userId}:${requestedScopes.join(',')}`;
    if (autoAttemptKeyRef.current === key) return;
    autoAttemptKeyRef.current = key;

    setSilentAuthorizing(true);
    api
      .oauthSandboxAuthorize({
        slug: info.slug || slug,
        origin: targetOrigin,
        scopes: requestedScopes,
        remember: true,
        silent: true,
        tx_id: txId || undefined,
      })
      .then((res) => {
        if (mountedRef.current) {
          finishRedirect(res.code, res.slug || slug, res.tool_name, res.tx_delivered);
        }
      })
      .catch(() => {
        if (mountedRef.current) setSilentAuthorizing(false);
      });
  }, [finishRedirect, info, prompt, requestedScopes, slug, targetOrigin, txId, userId]);

  const displayUser = useMemo(() => {
    if (profilePatch && profilePatch.id === userId) return profilePatch;
    return info?.user || { id: user.id, name: user.name, handle: user.handle, avatar: user.avatar };
  }, [info?.user, profilePatch, user.avatar, user.handle, user.id, user.name, userId]);

  useEffect(() => {
    setAvatarFailed(false);
  }, [displayUser.avatar]);

  const handleApprove = async () => {
    if (!slug || !targetOrigin || infoBlocked) {
      notify('授权请求参数不完整或来源地址无效，请回到微应用重新发起登录', 'error');
      return;
    }
    const scopesToGrant: VisitorAuthScope[] = shareProfile ? ['id', 'profile'] : ['id'];
    setSubmitting(true);
    try {
      const res = await api.oauthSandboxAuthorize({
        slug: info?.slug || slug,
        origin: targetOrigin,
        scopes: scopesToGrant,
        remember: rememberGrant,
        silent: false,
        tx_id: txId || undefined,
      });
      finishRedirect(res.code, res.slug || slug, res.tool_name, res.tx_delivered);
    } catch (err) {
      notify(err instanceof Error ? err.message : '授权失败', 'error');
      setSubmitting(false);
    }
  };

  if (silentAuthorizing) {
    return (
      <div className="mt-6 flex flex-col items-center rounded-2xl border border-[#E8E4DC] bg-[#FAF8F5] px-5 py-10 text-center">
        <Loader2 className="h-6 w-6 animate-spin text-[var(--accent)]" />
        <p className="t-body mt-3 font-medium text-[#171615]">
          已授权，正在返回「{displayName}」...
        </p>
        <p className="t-sm mt-1 text-[var(--ink-muted)]">正在为你自动完成登录</p>
      </div>
    );
  }

  if (loading && !info) {
    return (
      <div className="mt-6 flex flex-col items-center rounded-2xl border border-[#E8E4DC] bg-[#FAF8F5] px-5 py-10 text-center">
        <Loader2 className="h-5 w-5 animate-spin text-[var(--ink-muted)]" />
        <p className="t-sm mt-2.5 text-[var(--ink-muted)]">正在准备应用信息...</p>
      </div>
    );
  }

  const displayInitial = (displayUser.name || displayUser.handle || '我').slice(0, 1).toUpperCase();

  return (
    <div className="mt-5 space-y-4">
      <div className="flex items-center gap-3.5 rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] p-3.5">
        {appThumbSrc ? (
          <img
            src={appThumbSrc}
            alt={displayName}
            onError={() => setAppThumbFailed(true)}
            className="h-12 w-12 shrink-0 rounded-xl border border-[#E8E4DC] bg-white object-cover"
          />
        ) : (
          <div
            className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl border border-[#E8E4DC] bg-white text-[17px] font-semibold text-[#171615]"
            style={{ borderTop: `3px solid ${accentHex}` }}
          >
            {displayName.slice(0, 1).toUpperCase()}
          </div>
        )}
        <div className="min-w-0 flex-1">
          <div className="t-body truncate font-semibold text-[#171615]">{displayName}</div>
          <div className="t-sm mt-0.5 flex flex-wrap items-center gap-x-1.5 text-[var(--ink-muted)]">
            {info?.owner_name && <span className="truncate">由 {info.owner_name} 创建</span>}
            {info?.owner_name && <span aria-hidden="true">·</span>}
            <span className="t-mono truncate">{formatOriginHost(targetOrigin || rawOriginParam)}</span>
          </div>
        </div>
      </div>

      {infoError && (
        <div className="rounded-xl border border-[var(--danger)]/25 bg-[var(--danger)]/6 px-3.5 py-2.5">
          <p className="t-sm text-[var(--danger)]">{infoError}</p>
          {!infoBlocked && (
            <button
              type="button"
              onClick={() => void loadInfo()}
              className="t-sm mt-1.5 font-medium text-[var(--accent)] hover:underline"
            >
              重试加载
            </button>
          )}
        </div>
      )}

      <div className="flex items-center justify-between gap-3 rounded-xl border border-[#E8E4DC] bg-white px-3.5 py-3">
        <div className="flex min-w-0 items-center gap-3">
          {displayUser.avatar && !avatarFailed ? (
            <img
              src={displayUser.avatar}
              alt={displayUser.name || '用户头像'}
              onError={() => setAvatarFailed(true)}
              className="h-9 w-9 shrink-0 rounded-xl border border-[#E8E4DC] object-cover"
            />
          ) : (
            <span className="t-sm flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#171615] font-semibold text-white">
              {displayInitial}
            </span>
          )}
          <div className="min-w-0">
            <div className="t-body truncate font-medium text-[#171615]">
              {displayUser.name || '兔贝用户'}
            </div>
            {displayUser.handle && (
              <div className="t-sm truncate text-[var(--ink-muted)]">@{displayUser.handle}</div>
            )}
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            onClick={onOpenProfile}
            className="t-sm shrink-0 rounded-lg px-2 py-1 font-medium text-[var(--accent)] hover:bg-[var(--accent-soft)]"
          >
            修改昵称
          </button>
          {onSwitchAccount && (
            <button
              type="button"
              onClick={onSwitchAccount}
              className="t-sm shrink-0 rounded-lg px-2 py-1 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[#171615]"
            >
              切换账号
            </button>
          )}
        </div>
      </div>

      <div className="space-y-2 rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] p-3.5">
        <p className="t-sm font-medium text-[var(--ink-secondary)]">
          将向此微应用提供以下基础信息
        </p>
        <div className="flex items-start gap-2.5 pt-1">
          <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-md bg-[var(--ok)]/12 text-[var(--ok)]">
            <Lock className="h-3.5 w-3.5" />
          </span>
          <div className="min-w-0">
            <p className="t-sm font-medium text-[#171615]">用户标识（必选）</p>
            <p className="t-sm text-[var(--ink-muted)]">用于在应用内识别你的记录</p>
          </div>
        </div>
        <label className="flex cursor-pointer items-start gap-2.5 border-t border-[#E8E4DC] pt-2.5">
          <span className="relative mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center">
            <input
              type="checkbox"
              checked={shareProfile}
              onChange={(e) => setShareProfile(e.target.checked)}
              className="peer sr-only"
            />
            <span className="flex h-5 w-5 items-center justify-center rounded-md border border-[#D4CEC2] bg-white transition-colors peer-checked:border-[#171615] peer-checked:bg-[#171615] peer-focus-visible:ring-2 peer-focus-visible:ring-[var(--accent)]">
              {shareProfile && <Check className="h-3.5 w-3.5 text-white" />}
            </span>
          </span>
          <div className="min-w-0">
            <p className="t-sm font-medium text-[#171615]">昵称与头像（可选）</p>
            <p className="t-sm text-[var(--ink-muted)]">
              关闭后仅传匿名标识，不展示你的昵称和头像
            </p>
          </div>
        </label>
      </div>

      <label className="flex cursor-pointer items-center gap-2.5 px-1">
        <input
          type="checkbox"
          checked={rememberGrant}
          onChange={(e) => setRememberGrant(e.target.checked)}
          className="h-4 w-4 rounded border-[#D4CEC2] accent-[#171615]"
        />
        <span className="t-sm text-[var(--ink-secondary)]">记住此次授权（下次免确认自动登录）</span>
      </label>

      {(!slug || !targetOrigin) && (
        <p className="t-sm rounded-xl border border-[var(--danger)]/25 bg-[var(--danger)]/6 px-3.5 py-2.5 text-[var(--danger)]">
          授权参数不完整或来源地址无效，请回到微应用重新发起登录。
        </p>
      )}

      <div className="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:gap-2.5">
        <button
          type="button"
          onClick={onCancel}
          disabled={submitting}
          className="t-sm rounded-xl border border-[#E8E4DC] bg-white px-4 py-2.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] sm:w-28"
        >
          暂不授权
        </button>
        <button
          type="button"
          onClick={() => void handleApprove()}
          disabled={submitting || !slug || !targetOrigin || infoBlocked}
          className="t-sm flex-1 truncate rounded-xl bg-[#171615] px-4 py-2.5 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
        >
          {submitting ? '正在继续...' : `使用 ${displayUser.name || '此账号'} 继续`}
        </button>
      </div>

      <p className="t-sm text-center text-[var(--ink-muted)]">不会提供邮箱、密码或账号管理权限</p>
    </div>
  );
};
