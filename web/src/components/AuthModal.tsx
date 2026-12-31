import React from 'react';
import { AlertCircle, ArrowRight, ChevronDown, Eye, EyeOff, KeyRound, Loader2, Lock, Mail, MessageSquare, ShieldCheck, Ticket, User, X } from 'lucide-react';
import { BrandMark } from './BrandMark';
import { SpringTabs } from './motion';
import { useAuthModalController } from './auth/useAuthModalController';
import { INPUT_BASE_CLASS } from './auth/useAuthModalController';
import type { AuthModalProps } from './auth/useAuthModalController';

export const AuthModal: React.FC<AuthModalProps> = (props) => {
  const ctrl = useAuthModalController(props);
  const { config, onClose, passwordLoginEnabled, registrationAllowed, mode, setMode, oidcProviders, loadingProviders, redirectingSlug, showEmergencyPassword, setShowEmergencyPassword, email, setEmail, name, setName, inviteCode, setInviteCode, password, setPassword, passwordConfirm, setPasswordConfirm, showPassword, setShowPassword, showPasswordConfirm, setShowPasswordConfirm, website, setWebsite, acceptedTerms, setAcceptedTerms, termsOpen, setTermsOpen, submitting, error, setError, turnstileLoading, turnstileError, usePowFallback, turnstileContainerRef, turnstileSiteKey, termsUrl, privacyUrl, handleStartOIDC, showPasswordForm, switchMode, handleSubmit, submitLabel } = ctrl;
  const isSandboxAuth = Boolean(props.returnTo && props.returnTo.startsWith('/oauth/sandbox'));
  return (
    <div
      onClick={onClose}
      className="tb-animate-fade-in fixed inset-0 z-[85] flex items-center justify-center bg-black/35 p-4 backdrop-blur-[3px]"
    >
      <form
        onClick={(e) => e.stopPropagation()}
        onSubmit={handleSubmit}
        className={`tb-animate-dialog-in max-h-[92vh] w-full ${
          mode === 'register' ? 'max-w-[440px]' : 'max-w-[392px]'
        } overflow-y-auto rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5 shadow-[0_24px_60px_-16px_rgba(23,22,21,0.24)] sm:p-6`}
      >
        {/* Header */}
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
              <BrandMark size={24} />
            </div>
            <div>
              <h2 className="t-heading text-[var(--ink-primary)]">
                {mode === 'login' ? '欢迎回到兔贝' : '创建兔贝账号'}
              </h2>
              <p className="t-sm text-[var(--ink-muted)]">
                {mode === 'login'
                  ? isSandboxAuth
                    ? '登录后将自动返回应用完成授权'
                    : '登录后管理你的微应用与在线数据'
                  : '一键发布单页微应用与云端存储'}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭登录窗口"
            className="rounded-lg p-1.5 text-[var(--ink-muted)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* OIDC / Feishu One-Click SSO Section */}
        {(oidcProviders.length > 0 || loadingProviders) && (
          <div className="mt-4 space-y-2.5">
            {loadingProviders && oidcProviders.length === 0 ? (
              <div className="t-sm flex items-center justify-center gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2.5 text-[var(--ink-muted)]">
                <Loader2 className="h-4 w-4 animate-spin" />
                <span>正在加载统一登录方式...</span>
              </div>
            ) : (
              oidcProviders.map((provider) => {
                const isFeishu =
                  provider.provider_type === 'feishu' ||
                  provider.icon === 'feishu' ||
                  provider.slug.toLowerCase().includes('feishu');
                const isRedirecting = redirectingSlug === provider.slug;
                return (
                  <button
                    key={provider.slug}
                    type="button"
                    disabled={Boolean(redirectingSlug) || submitting}
                    onClick={() => handleStartOIDC(provider)}
                    className={`t-body group flex w-full items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 font-medium transition-all ease-studio disabled:cursor-wait disabled:opacity-60 ${
                      !passwordLoginEnabled
                        ? 'border-[var(--ink-primary)] bg-[var(--ink-primary)] text-white shadow-sm hover:opacity-92'
                        : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)]/70 text-[var(--ink-primary)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]'
                    }`}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <span
                        className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg ${
                          !passwordLoginEnabled
                            ? 'bg-white/15 text-white'
                            : isFeishu
                              ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                              : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                        }`}
                      >
                        {isRedirecting ? (
                          <Loader2 className="h-4 w-4 animate-spin" />
                        ) : isFeishu ? (
                          <MessageSquare className="h-4 w-4" />
                        ) : (
                          <KeyRound className="h-4 w-4" />
                        )}
                      </span>
                      <span className="truncate">
                        {isRedirecting ? '正在跳转身份认证...' : `使用 ${provider.name} 登录`}
                      </span>
                    </span>
                    <ArrowRight
                      className={`h-4 w-4 shrink-0 transition-transform ease-studio group-hover:translate-x-0.5 ${
                        !passwordLoginEnabled ? 'text-white/80' : 'text-[var(--ink-muted)]'
                      }`}
                    />
                  </button>
                );
              })
            )}
          </div>
        )}

        {!passwordLoginEnabled && oidcProviders.length > 0 && (
          <div className="mt-4 border-t border-[var(--border-hairline)] pt-3 text-center">
            <button
              type="button"
              onClick={() => {
                setShowEmergencyPassword((v) => !v);
                setMode('login');
                setError('');
              }}
              className="t-sm inline-flex items-center gap-1 text-[var(--ink-muted)] transition-colors hover:text-[var(--ink-primary)]"
            >
              <span>{showEmergencyPassword ? '收起管理员应急密码登录' : '管理员应急邮箱密码登录'}</span>
              <ChevronDown
                className={`h-3.5 w-3.5 transition-transform duration-150 ${
                  showEmergencyPassword ? 'rotate-180' : ''
                }`}
              />
            </button>
          </div>
        )}

        {passwordLoginEnabled && oidcProviders.length > 0 && (
          <div className="relative my-4 flex items-center">
            <div className="flex-1 border-t border-[var(--border-hairline)]" />
            <span className="t-sm shrink-0 px-3 text-[var(--ink-muted)]">或使用邮箱密码</span>
            <div className="flex-1 border-t border-[var(--border-hairline)]" />
          </div>
        )}

        {showPasswordForm && (
          <>
            {/* Mode Switcher */}
            {registrationAllowed && (
              <div className="mt-4">
                <SpringTabs
                  layoutId="auth-modal-mode"
                  size="sm"
                  value={mode}
                  onChange={switchMode}
                  className="grid w-full grid-cols-2"
                  options={[
                    { value: 'login', label: '登录' },
                    { value: 'register', label: '注册账号' },
                  ]}
                />
              </div>
            )}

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

            {/* Form Fields */}
            <div className="mt-4 space-y-3">
          {mode === 'register' && (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                  {config?.require_invite ? '邀请码' : '邀请码（可选）'}
                </label>
                <div className="relative">
                  <Ticket className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ink-muted)]" />
                  <input
                    required={Boolean(config?.require_invite)}
                    value={inviteCode}
                    onChange={(e) => setInviteCode(e.target.value.toUpperCase())}
                    placeholder={config?.require_invite ? '填写邀请码' : '如有可填写'}
                    autoCapitalize="characters"
                    spellCheck={false}
                    className={`${INPUT_BASE_CLASS} t-mono pl-9 pr-3 uppercase tracking-wider`}
                  />
                </div>
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                  昵称（可选）
                </label>
                <div className="relative">
                  <User className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ink-muted)]" />
                  <input
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="例如：林晓宇"
                    autoComplete="nickname"
                    className={`${INPUT_BASE_CLASS} pl-9 pr-3`}
                  />
                </div>
              </div>
            </div>
          )}

          <div>
            <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
              邮箱地址
            </label>
            <div className="relative">
              <Mail className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ink-muted)]" />
              <input
                required
                type="email"
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="name@company.com"
                className={`${INPUT_BASE_CLASS} pl-9 pr-3`}
              />
            </div>
          </div>

          <div className={mode === 'register' ? 'grid grid-cols-1 gap-3 sm:grid-cols-2' : ''}>
            <div>
              <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                密码{mode === 'register' ? '（至少 8 位）' : ''}
              </label>
              <div className="relative">
                <Lock className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ink-muted)]" />
                <input
                  required
                  type={showPassword ? 'text' : 'password'}
                  autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                  minLength={mode === 'register' ? 8 : undefined}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="请输入密码"
                  className={`${INPUT_BASE_CLASS} pl-9 pr-9`}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((v) => !v)}
                  aria-label={showPassword ? '隐藏密码' : '显示密码'}
                  tabIndex={-1}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-md p-1 text-[var(--ink-muted)] transition-colors hover:text-[var(--ink-primary)]"
                >
                  {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
            </div>

            {mode === 'register' && (
              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                  确认密码
                </label>
                <div className="relative">
                  <Lock className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--ink-muted)]" />
                  <input
                    required
                    type={showPasswordConfirm ? 'text' : 'password'}
                    autoComplete="new-password"
                    minLength={8}
                    value={passwordConfirm}
                    onChange={(e) => setPasswordConfirm(e.target.value)}
                    placeholder="再次输入密码"
                    className={`${INPUT_BASE_CLASS} pl-9 pr-9`}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPasswordConfirm((v) => !v)}
                    aria-label={showPasswordConfirm ? '隐藏确认密码' : '显示确认密码'}
                    tabIndex={-1}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-md p-1 text-[var(--ink-muted)] transition-colors hover:text-[var(--ink-primary)]"
                  >
                    {showPasswordConfirm ? (
                      <EyeOff className="h-4 w-4" />
                    ) : (
                      <Eye className="h-4 w-4" />
                    )}
                  </button>
                </div>
              </div>
            )}
          </div>

          {mode === 'register' && turnstileSiteKey && (
            <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]/70 px-3 py-2.5">
              <div className="t-sm mb-1.5 flex items-center gap-1.5 font-medium text-[var(--ink-secondary)]">
                <ShieldCheck className="h-4 w-4 text-[var(--accent)]" />
                <span>人机安全验证</span>
              </div>
              {turnstileLoading && (
                <p className="t-sm py-1 text-[var(--ink-muted)]">正在加载安全验证组件...</p>
              )}
              {!usePowFallback && <div ref={turnstileContainerRef} className="min-h-[65px]" />}
              {usePowFallback && (
                <p className="t-sm py-1 text-[var(--ink-secondary)]">
                  当前网络加载较慢，提交注册时将自动启用本地安全校验。
                </p>
              )}
              {turnstileError && (
                <p className="t-sm mt-1 text-[var(--danger)]">{turnstileError}</p>
              )}
            </div>
          )}

          {/* Compact Agreement Section */}
          {mode === 'register' && (
            <div className="pt-0.5">
              <div className="flex items-start justify-between gap-2">
                <label className="t-sm flex cursor-pointer items-start gap-2 text-[var(--ink-secondary)] select-none">
                  <input
                    type="checkbox"
                    checked={acceptedTerms}
                    onChange={(e) => {
                      setAcceptedTerms(e.target.checked);
                      if (
                        e.target.checked &&
                        (error.includes('免责声明') || error.includes('用户服务协议'))
                      ) {
                        setError('');
                      }
                    }}
                    className="mt-0.5 h-4 w-4 shrink-0 rounded border-[var(--border-strong)] accent-[var(--ink-primary)]"
                  />
                  <span className="leading-snug">
                    我已阅读并同意{' '}
                    <a
                      href={termsUrl}
                      target="_blank"
                      rel="noreferrer"
                      onClick={(e) => e.stopPropagation()}
                      className="font-medium text-[var(--ink-primary)] underline decoration-[var(--border-strong)] underline-offset-2 transition-colors hover:text-[var(--accent)] hover:decoration-[var(--accent)]"
                    >
                      服务协议
                    </a>{' '}
                    与{' '}
                    <a
                      href={privacyUrl}
                      target="_blank"
                      rel="noreferrer"
                      onClick={(e) => e.stopPropagation()}
                      className="font-medium text-[var(--ink-primary)] underline decoration-[var(--border-strong)] underline-offset-2 transition-colors hover:text-[var(--accent)] hover:decoration-[var(--accent)]"
                    >
                      隐私政策
                    </a>
                  </span>
                </label>

                <button
                  type="button"
                  onClick={() => setTermsOpen((v) => !v)}
                  aria-expanded={termsOpen}
                  className="t-sm inline-flex shrink-0 items-center gap-0.5 font-medium text-[var(--ink-muted)] transition-colors hover:text-[var(--ink-primary)]"
                >
                  <span>须知</span>
                  <ChevronDown
                    className={`h-3.5 w-3.5 transition-transform duration-150 ${
                      termsOpen ? 'rotate-180' : ''
                    }`}
                  />
                </button>
              </div>

              {termsOpen && (
                <div className="tb-animate-slide-up overflow-hidden">
                  <div className="t-sm mt-2 max-h-40 space-y-1.5 overflow-y-auto rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2.5 leading-relaxed text-[var(--ink-secondary)]">
                    <p>
                      <strong className="font-medium text-[var(--ink-primary)]">1. 隐私与数据：</strong>
                      兔贝为个人独立维护项目，不出售或向第三方共享未公开数据；请勿存放账号密码、隐私证件、商业机密或支付信息。
                    </p>
                    <p>
                      <strong className="font-medium text-[var(--ink-primary)]">2. 合规使用：</strong>
                      仅用于学习交流与轻量化创意验证，严禁发布违法违规、侵权、钓鱼诈骗或危害网络安全的内容。
                    </p>
                    <p>
                      <strong className="font-medium text-[var(--ink-primary)]">3. 违规处置：</strong>
                      发现违规将立即下架并封禁账号，欢迎通过应用右下角「反馈」渠道举报。
                    </p>
                    <p>
                      <strong className="font-medium text-[var(--ink-primary)]">4. 免责声明：</strong>
                      平台仅提供中立技术托管服务，使用者对其发布及应用内产生的内容独立承担责任。
                    </p>
                  </div>
                </div>
              )}
            </div>
          )}

          {error && (
            <div className="t-sm flex items-start gap-2 rounded-xl border border-rose-200/90 bg-rose-50/80 px-3 py-2 text-[var(--danger)]">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
              <span>{error}</span>
            </div>
          )}
        </div>

        {/* Submit CTA */}
        <button
          type="submit"
          disabled={submitting || (mode === 'register' && !acceptedTerms)}
          className="t-body mt-5 inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--ink-primary)] py-2.5 font-medium text-white shadow-sm transition-all ease-studio hover:opacity-92 active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-45"
        >
          {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
          <span>{isSandboxAuth && mode === 'login' && !submitting ? '登录并继续授权' : submitLabel}</span>
        </button>

        {/* Footer switch hint */}
        {registrationAllowed && (
          <p className="t-sm mt-3.5 text-center text-[var(--ink-muted)]">
            {mode === 'login' ? (
              <>
                还没有账号？{' '}
                <button
                  type="button"
                  onClick={() => switchMode('register')}
                  className="font-medium text-[var(--ink-primary)] hover:text-[var(--accent)] hover:underline"
                >
                  立即注册
                </button>
              </>
            ) : (
              <>
                已有账号？{' '}
                <button
                  type="button"
                  onClick={() => switchMode('login')}
                  className="font-medium text-[var(--ink-primary)] hover:text-[var(--accent)] hover:underline"
                >
                  直接登录
                </button>
              </>
            )}
          </p>
        )}
          </>
        )}
      </form>
    </div>
  );
};
