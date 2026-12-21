import React, { useEffect, useState } from 'react';
import { Loader2, ShieldCheck, UserRound, X } from 'lucide-react';
import { api } from '../api';
import type { UserActor } from '../types';
import { ProfileGrantsTab } from './auth/ProfileGrantsTab';
import { SpringTabs } from './motion';
import { useToast } from './Toast';

interface ProfileModalProps {
  user: UserActor;
  initialTab?: 'profile' | 'grants';
  onClose: () => void;
  onSaved: (user: UserActor) => void;
}

const HANDLE_RE = /^[a-z0-9][a-z0-9_-]{1,31}$/;

function isSafeHttpURL(raw: string): boolean {
  try {
    const u = new URL(raw);
    return (
      (u.protocol === 'http:' || u.protocol === 'https:') &&
      Boolean(u.host) &&
      !u.username &&
      !u.password
    );
  } catch {
    return false;
  }
}

export const ProfileModal: React.FC<ProfileModalProps> = ({
  user,
  initialTab = 'profile',
  onClose,
  onSaved,
}) => {
  const { notify } = useToast();
  const [tab, setTab] = useState<'profile' | 'grants'>(initialTab);
  const [name, setName] = useState(user.name || '');
  const [handle, setHandle] = useState(user.handle || '');
  const [avatarUrl, setAvatarUrl] = useState(user.avatar || '');
  const [previewFailed, setPreviewFailed] = useState(false);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  useEffect(() => {
    setPreviewFailed(false);
  }, [avatarUrl]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !saving) onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onClose, saving]);

  const trimmedAvatar = avatarUrl.trim();
  const avatarValid = !trimmedAvatar || (trimmedAvatar.length <= 500 && isSafeHttpURL(trimmedAvatar));
  const initialChar = (name.trim() || user.name || user.handle || '我').slice(0, 1).toUpperCase();

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    const nextName = name.trim();
    const nextHandle = handle.trim().toLowerCase();
    const nextAvatar = avatarUrl.trim();

    if (nextName.length < 1 || nextName.length > 40) {
      setFormError('昵称长度需在 1 到 40 个字符之间');
      return;
    }
    if (nextHandle && !HANDLE_RE.test(nextHandle)) {
      setFormError('用户标识需以小写字母或数字开头，长度 2–32 位，仅支持小写字母、数字、_ 和 -');
      return;
    }
    if (nextAvatar && (nextAvatar.length > 500 || !isSafeHttpURL(nextAvatar))) {
      setFormError('头像链接需为有效的 http:// 或 https:// 地址，且不超过 500 个字符');
      return;
    }

    setSaving(true);
    setFormError('');
    try {
      const res = await api.updateMe({
        name: nextName,
        handle: nextHandle,
        avatar_url: nextAvatar,
      });
      notify('个人资料已保存', 'success');
      onSaved(res.user);
      onClose();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存失败，请稍后重试');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      onClick={() => !saving && onClose()}
      className="tb-animate-fade-in fixed inset-0 z-[90] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[2px]"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="profile-modal-title"
        onClick={(e) => e.stopPropagation()}
        className="tb-animate-dialog-in flex max-h-[calc(100vh-2rem)] w-full max-w-lg flex-col overflow-hidden rounded-2xl border border-[#E8E4DC] bg-[#FFFFFF] shadow-2xl"
      >
        <div className="flex items-start justify-between gap-3 border-b border-[#E8E4DC] bg-[#FAF8F5] px-5 py-4 sm:px-6">
          <div className="min-w-0">
            <h2 id="profile-modal-title" className="t-heading text-[#171615]">
              个人资料
            </h2>
            <p className="t-sm mt-0.5 text-[var(--ink-muted)]">
              管理你的展示信息与已授权的微应用
            </p>
          </div>
          <button
            type="button"
            disabled={saving}
            onClick={onClose}
            aria-label="关闭个人资料弹窗"
            className="shrink-0 rounded-lg p-1.5 text-[var(--ink-muted)] transition-colors hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="border-b border-[#E8E4DC] px-5 py-3 sm:px-6">
          <SpringTabs
            layoutId="profile-modal-tabs"
            size="sm"
            value={tab}
            onChange={(next) => setTab(next)}
            options={[
              { value: 'profile', label: '基本信息', icon: <UserRound className="h-3.5 w-3.5" /> },
              { value: 'grants', label: '已授权应用', icon: <ShieldCheck className="h-3.5 w-3.5" /> },
            ]}
          />
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5 sm:px-6">
          {tab === 'profile' ? (
            <form noValidate onSubmit={handleSave} className="space-y-4">
              <div className="flex items-center gap-4 rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] p-3.5">
                {trimmedAvatar && avatarValid && !previewFailed ? (
                  <img
                    src={trimmedAvatar}
                    alt={name.trim() || '头像预览'}
                    onError={() => setPreviewFailed(true)}
                    className="h-14 w-14 shrink-0 rounded-2xl border border-[#E8E4DC] bg-white object-cover"
                  />
                ) : (
                  <span className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-[#171615] text-[20px] font-semibold text-white">
                    {initialChar}
                  </span>
                )}
                <div className="min-w-0 flex-1">
                  <div className="t-body truncate font-semibold text-[#171615]">
                    {name.trim() || '未填写昵称'}
                  </div>
                  <div className="t-sm truncate text-[var(--ink-muted)]">
                    {handle.trim() ? `@${handle.trim().toLowerCase()}` : '未设置用户标识'}
                  </div>
                  {trimmedAvatar && previewFailed && (
                    <p className="t-sm mt-1 text-[var(--danger)]">当前头像链接无法加载预览</p>
                  )}
                </div>
              </div>

              <div>
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <label htmlFor="tb-profile-name" className="t-sm font-medium text-[var(--ink-secondary)]">
                    昵称 <span className="text-[var(--danger)]">*</span>
                  </label>
                  <span className="t-sm t-num text-[var(--ink-muted)]">
                    {name.trim().length}/40
                  </span>
                </div>
                <input
                  id="tb-profile-name"
                  required
                  maxLength={40}
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (formError) setFormError('');
                  }}
                  placeholder="例如：阿兔"
                  className="t-body w-full rounded-xl border border-[#E8E4DC] bg-white px-3.5 py-2.5 text-[#171615] focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div>
                <label htmlFor="tb-profile-handle" className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  用户标识（可选）
                </label>
                <div className="flex items-center rounded-xl border border-[#E8E4DC] bg-white focus-within:border-[var(--accent)]">
                  <span className="t-body pl-3.5 text-[var(--ink-muted)]">@</span>
                  <input
                    id="tb-profile-handle"
                    value={handle}
                    maxLength={32}
                    spellCheck={false}
                    autoCapitalize="none"
                    onChange={(e) => {
                      setHandle(e.target.value.toLowerCase());
                      if (formError) setFormError('');
                    }}
                    placeholder="rabbit_dev"
                    className="t-body t-mono min-w-0 flex-1 bg-transparent px-1.5 py-2.5 pr-3.5 text-[#171615] focus:outline-none"
                  />
                </div>
                <p className="t-sm mt-1 text-[var(--ink-muted)]">
                  仅小写字母、数字、_ 或 -（2–32 位），留空则不公开展示。
                </p>
              </div>

              <div>
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <label htmlFor="tb-profile-avatar" className="t-sm font-medium text-[var(--ink-secondary)]">
                    头像链接（可选）
                  </label>
                  {avatarUrl.trim() && (
                    <button
                      type="button"
                      onClick={() => {
                        setAvatarUrl('');
                        setFormError('');
                      }}
                      className="t-sm font-medium text-[var(--accent)] hover:underline"
                    >
                      清除头像
                    </button>
                  )}
                </div>
                <input
                  id="tb-profile-avatar"
                  type="url"
                  maxLength={500}
                  value={avatarUrl}
                  onChange={(e) => {
                    setAvatarUrl(e.target.value);
                    if (formError) setFormError('');
                  }}
                  placeholder="https://example.com/avatar.png"
                  className="t-body w-full rounded-xl border border-[#E8E4DC] bg-white px-3.5 py-2.5 text-[#171615] focus:border-[var(--accent)] focus:outline-none"
                />
                <p className="t-sm mt-1 text-[var(--ink-muted)]">
                  支持 http:// 或 https:// 图片地址，留空则显示昵称首字头像。
                </p>
              </div>

              {formError && (
                <p className="t-sm rounded-xl border border-[var(--danger)]/25 bg-[var(--danger)]/6 px-3.5 py-2.5 text-[var(--danger)]">
                  {formError}
                </p>
              )}

              <div className="flex items-center justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  disabled={saving}
                  onClick={onClose}
                  className="t-sm rounded-xl border border-[#E8E4DC] bg-white px-4 py-2 font-medium text-[var(--ink-secondary)] transition-colors hover:bg-[var(--bg-subtle)] hover:text-[#171615] disabled:opacity-50"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="t-sm inline-flex items-center gap-1.5 rounded-xl bg-[#171615] px-5 py-2 font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
                >
                  {saving && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                  {saving ? '保存中...' : '保存'}
                </button>
              </div>
            </form>
          ) : (
            <ProfileGrantsTab />
          )}
        </div>
      </div>
    </div>
  );
};
