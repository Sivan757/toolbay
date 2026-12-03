import React, { useState } from 'react';
import { motion } from 'motion/react';
import { X } from 'lucide-react';
import { api } from '../api';
import { SpringTabs } from './motion';
import { useToast } from './Toast';
import type { PublicConfig, UserActor } from '../types';

interface AuthModalProps {
  config: PublicConfig | null;
  initialMode?: 'login' | 'register';
  onClose: () => void;
  onSuccess: (user: UserActor) => void;
}

export const AuthModal: React.FC<AuthModalProps> = ({
  config,
  initialMode = 'login',
  onClose,
  onSuccess,
}) => {
  const { notify } = useToast();
  const [mode, setMode] = useState<'login' | 'register'>(initialMode);
  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [passwordConfirm, setPasswordConfirm] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      if (mode === 'login') {
        const res = await api.login(email.trim(), password);
        notify(`欢迎回来，${res.user.name || res.user.email}`, 'success');
        onSuccess(res.user);
      } else {
        if (password.length < 8) {
          throw new Error('密码长度至少需要 8 位');
        }
        if (password !== passwordConfirm) {
          throw new Error('两次输入的密码不一致');
        }
        const res = await api.register({
          email: email.trim(),
          password,
          password_confirm: passwordConfirm,
          name: name.trim(),
        });
        notify(`注册成功，欢迎加入 ${res.user.name || res.user.email}`, 'success');
        onSuccess(res.user);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作失败');
    } finally {
      setSubmitting(false);
    }
  };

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
        className="w-full max-w-sm space-y-4 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl"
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

        {error && <p className="t-sm text-[var(--danger)]">{error}</p>}

        <button
          type="submit"
          disabled={submitting}
          className="t-body w-full rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
        >
          {submitting
            ? mode === 'login'
              ? '正在登录...'
              : '正在创建账号...'
            : mode === 'login'
              ? '登录工作台'
              : '注册并登录'}
        </button>

        {config?.auth_pb_host && (
          <p className="t-sm text-center text-[var(--ink-muted)]">
            账号体系由 {config.auth_pb_host} 统一托管
          </p>
        )}
      </motion.form>
    </motion.div>
  );
};
