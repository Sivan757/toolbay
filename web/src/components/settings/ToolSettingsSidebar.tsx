import React from 'react';
import { Archive, Camera, Clock, Image as ImageIcon, RotateCcw, ShieldCheck, Trash2, Upload } from 'lucide-react';
import { buildToolThumbnailURL } from '../../api';
import type { ToolSettingsPanelController } from './useToolSettingsPanelController';

export const ToolSettingsSidebar: React.FC<{ ctrl: ToolSettingsPanelController }> = ({ ctrl }) => {
  const { slug, tool, isAdmin, onOpenPreview, thumbUploading, thumbDeleting, privateThumbPreview, ogUploading, ogDeleting, lifecycleSaving, sunsetPanelOpen, setSunsetPanelOpen, graceDays, setGraceDays, sunsetNotice, setSunsetNotice, redirectUrl, setRedirectUrl, sunsetAllowRemix, setSunsetAllowRemix, setConfirmDeleteOpen, setDeleteForce, lifecycleStatus, sunsetDate, handleSetLifecycle, handleStartSunset, effectiveThumbTag, handleUploadThumbnail, handleDeleteThumbnail, handleUploadOGImage, handleDeleteOGImage } = ctrl;
  return (
    <>
      <div className="space-y-4">
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="t-heading flex items-center gap-2">
              <ImageIcon className="h-4 w-4 text-[var(--accent)]" />
              广场卡片缩略图
            </h3>
            <span
              className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                tool.has_custom_thumbnail
                  ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                  : tool.has_custom_og_image
                    ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
              }`}
            >
              {tool.has_custom_thumbnail
                ? '已缓存缩略图'
                : tool.has_custom_og_image
                  ? '复用分享封面'
                  : '默认静态预览'}
            </span>
          </div>
          <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
            支持 PNG / JPG / WebP（≤ 2 MB），发布新版本或使用 CLI{' '}
            <code className="t-mono">toolbay thumbnail capture</code> 可随时刷新。
          </p>
          {effectiveThumbTag && (tool.visibility !== 'private' || privateThumbPreview) && (
            <div className="mt-3 aspect-[16/10] w-full overflow-hidden rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)]">
              <img
                src={
                  tool.visibility === 'private'
                    ? privateThumbPreview
                    : buildToolThumbnailURL(slug, effectiveThumbTag)
                }
                alt={`${tool.name} 卡片缩略图`}
                className="block h-full w-full object-cover object-top"
              />
            </div>
          )}
          {tool.has_custom_thumbnail && tool.thumbnail_tag && (
            <p className="t-sm t-mono mt-1.5 text-[var(--ink-muted)]">
              缩略图标识：{tool.thumbnail_tag}
            </p>
          )}
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <label className="t-sm inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]">
              <Upload className="h-4 w-4 text-[var(--ink-secondary)]" />
              {thumbUploading ? '上传中...' : tool.has_custom_thumbnail ? '更换缩略图' : '上传缩略图'}
              <input
                type="file"
                accept="image/webp,image/png,image/jpeg,.webp,.png,.jpg,.jpeg"
                disabled={thumbUploading || thumbDeleting}
                onChange={(e) => void handleUploadThumbnail(e)}
                className="sr-only"
              />
            </label>
            {onOpenPreview && !tool.has_passcode && (
              <button
                type="button"
                onClick={onOpenPreview}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
              >
                <Camera className="h-4 w-4 text-[var(--ink-secondary)]" />
                重截预览图
              </button>
            )}
            {tool.has_custom_thumbnail && (
              <button
                type="button"
                disabled={thumbUploading || thumbDeleting}
                onClick={() => void handleDeleteThumbnail()}
                className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
              >
                {thumbDeleting ? '恢复中...' : '恢复默认'}
              </button>
            )}
          </div>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="t-heading flex items-center gap-2">
              <ImageIcon className="h-4 w-4 text-[var(--accent)]" />
              社交分享封面图
            </h3>
            <span
              className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                tool.has_custom_og_image
                  ? 'bg-[var(--mint-soft)] text-[var(--ok)]'
                  : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
              }`}
            >
              {tool.has_custom_og_image ? '已自定义封面' : '默认自动封面'}
            </span>
          </div>
          <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
            用于微信、飞书、Slack 等链接分享卡片预览（支持 PNG / JPG，大小不超过 2 MB）。
          </p>
          {tool.has_custom_og_image && tool.og_image_tag && (
            <p className="t-sm t-mono mt-1.5 text-[var(--ink-muted)]">
              封面标识：{tool.og_image_tag}
            </p>
          )}
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <label className="t-sm inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]">
              <Upload className="h-4 w-4 text-[var(--ink-secondary)]" />
              {ogUploading ? '上传中...' : tool.has_custom_og_image ? '更换封面图' : '上传封面图'}
              <input
                type="file"
                accept="image/png,image/jpeg,.png,.jpg,.jpeg"
                disabled={ogUploading || ogDeleting}
                onChange={(e) => void handleUploadOGImage(e)}
                className="sr-only"
              />
            </label>
            {tool.has_custom_og_image && (
              <button
                type="button"
                disabled={ogUploading || ogDeleting}
                onClick={() => void handleDeleteOGImage()}
                className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-50"
              >
                {ogDeleting ? '重置中...' : '恢复默认'}
              </button>
            )}
          </div>
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <h3 className="t-heading">外部链接检查</h3>
          {tool.external_urls && tool.external_urls.length > 0 ? (
            <ul className="t-sm t-mono mt-3 space-y-1.5 break-all text-[var(--warn)]">
              {tool.external_urls.map((u) => (
                <li key={u}>{u}</li>
              ))}
            </ul>
          ) : (
            <p className="t-body mt-2 text-[var(--ok)]">
              无外部链接依赖，支持独立离线运行。
            </p>
          )}
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <h3 className="t-heading">安全检查</h3>
          {tool.security_warnings && tool.security_warnings.length > 0 ? (
            <ul className="mt-3 space-y-2.5">
              {tool.security_warnings.map((w, idx) => (
                <li
                  key={`${w.code}-${idx}`}
                  className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-3"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={`t-sm rounded px-1.5 py-0.5 font-medium ${
                        w.severity === 'high'
                          ? 'bg-[var(--danger)]/10 text-[var(--danger)]'
                          : 'bg-[var(--warn)]/12 text-[var(--warn)]'
                      }`}
                    >
                      {w.severity === 'high' ? '高风险' : '中风险'}
                    </span>
                    <span className="t-sm t-mono text-[var(--ink-secondary)]">{w.code}</span>
                    {w.file && (
                      <span className="t-sm t-mono text-[var(--ink-muted)]">{w.file}</span>
                    )}
                  </div>
                  <p className="t-sm mt-1.5 text-[var(--ink-primary)]">{w.message}</p>
                </li>
              ))}
            </ul>
          ) : (
            <p className="t-body mt-2 inline-flex items-center gap-1.5 text-[var(--ok)]">
              <ShieldCheck className="h-4 w-4 shrink-0" />
              安全检查通过，未发现异常风险。
            </p>
          )}
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="t-heading">应用状态与下线</h3>
            <span
              className={`t-sm rounded-md px-2 py-0.5 font-medium ${
                lifecycleStatus === 'active'
                  ? 'bg-[var(--ok)]/10 text-[var(--ok)]'
                  : lifecycleStatus === 'archived'
                    ? 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                    : lifecycleStatus === 'sunsetting'
                      ? 'bg-[var(--warn)]/12 text-[var(--warn)]'
                      : 'bg-[var(--danger)]/10 text-[var(--danger)]'
              }`}
            >
              {lifecycleStatus === 'active'
                ? '正常运行'
                : lifecycleStatus === 'archived'
                  ? '只读归档'
                  : lifecycleStatus === 'sunsetting'
                    ? `计划下线中${sunsetDate ? `（${sunsetDate}）` : ''}`
                    : '已下线'}
            </span>
          </div>

          <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
            应用不再维护时，可转为只读归档或提前发布下线公告，方便用户导出数据。
          </p>

          <div className="mt-4 flex flex-wrap items-center gap-2">
            {lifecycleStatus === 'active' ? (
              <button
                type="button"
                disabled={lifecycleSaving}
                onClick={() => void handleSetLifecycle('archived')}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
              >
                <Archive className="h-4 w-4 text-[var(--ink-secondary)]" />
                转为只读归档
              </button>
            ) : (
              <button
                type="button"
                disabled={lifecycleSaving}
                onClick={() => void handleSetLifecycle('active')}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
              >
                <RotateCcw className="h-4 w-4" />
                恢复正常运行
              </button>
            )}

            <button
              type="button"
              disabled={lifecycleSaving}
              onClick={() => setSunsetPanelOpen((v) => !v)}
              className={`t-sm inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 font-medium transition-colors ease-studio disabled:opacity-50 ${
                sunsetPanelOpen
                  ? 'border-[var(--warn)]/40 bg-[var(--warn)]/10 text-[var(--warn)]'
                  : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]'
              }`}
            >
              <Clock className="h-4 w-4" />
              {sunsetPanelOpen ? '收起计划下线' : '计划下线公告'}
            </button>
          </div>

          {sunsetPanelOpen && (
            <form
              onSubmit={handleStartSunset}
              className="mt-4 space-y-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4"
            >
              <div className="t-sm font-semibold text-[var(--ink-primary)]">
                计划下线公告
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                  过渡天数（1-30 天）
                </label>
                <input
                  type="number"
                  min={1}
                  max={30}
                  required
                  value={graceDays}
                  onChange={(e) => setGraceDays(Number(e.target.value))}
                  className="t-body t-num w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                  下线公告（展示给访客）
                </label>
                <textarea
                  rows={3}
                  value={sunsetNotice}
                  onChange={(e) => setSunsetNotice(e.target.value)}
                  placeholder="例如：已迁移至新版本，请各位用户于下线前导出数据备份"
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div>
                <label className="t-sm mb-1 block font-medium text-[var(--ink-secondary)]">
                  迁移跳转链接（可选）
                </label>
                <input
                  type="url"
                  value={redirectUrl}
                  onChange={(e) => setRedirectUrl(e.target.value)}
                  placeholder="https://..."
                  className="t-body t-mono w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 focus:border-[var(--accent)] focus:outline-none"
                />
              </div>

              <div className="flex items-center justify-between gap-3 py-1">
                <span className="t-sm font-medium text-[var(--ink-primary)]">
                  允许访客在下线前一键复刻（默认关闭）
                </span>
                <button
                  type="button"
                  role="switch"
                  aria-checked={sunsetAllowRemix}
                  aria-label="允许访客在下线前一键复刻"
                  onClick={() => setSunsetAllowRemix((v) => !v)}
                  className="tb-switch"
                >
                  <span className="tb-switch-thumb" />
                </button>
              </div>

              <div className="flex items-center justify-end gap-2 pt-1">
                <button
                  type="button"
                  disabled={lifecycleSaving}
                  onClick={() => setSunsetPanelOpen(false)}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={lifecycleSaving}
                  className="t-sm rounded-lg bg-[var(--warn)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
                >
                  {lifecycleSaving ? '提交中...' : '开启计划下线'}
                </button>
              </div>
            </form>
          )}
        </div>

        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-5">
          <h3 className="t-heading text-[var(--danger)]">删除工具</h3>
          <p className="t-sm mt-1.5 text-[var(--ink-secondary)]">
            将永久删除此工具的全部历史版本、KV 配置以及在线表格数据。
          </p>
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setDeleteForce(false);
                setConfirmDeleteOpen(true);
              }}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--danger)]/40 px-3.5 py-2 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/5"
            >
              <Trash2 className="h-4 w-4" /> 永久删除工具
            </button>
            {isAdmin && (
              <button
                type="button"
                onClick={() => {
                  setDeleteForce(true);
                  setConfirmDeleteOpen(true);
                }}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--danger)]/10 px-3 py-2 font-medium text-[var(--danger)] transition-colors ease-studio hover:bg-[var(--danger)]/15"
              >
                强制立即删除（管理员）
              </button>
            )}
          </div>
        </div>
      </div>
    </>
  );
};
