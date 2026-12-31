import React from 'react';
import {
  AlertTriangle,
  Clock,
  Download,
  ExternalLink,
  Eye,
  FileCode2,
  Hash,
  MessageSquareText,
  Plus,
  RotateCcw,
  User,
} from 'lucide-react';
import { formatFeedbackTime } from '../feedbackHelpers';
import type { VersionItem } from '../types';

interface ToolVersionsPanelProps {
  versions: VersionItem[];
  onPublishNewVersion: () => void;
  onPreviewVersion: (version: number) => void;
  onActivateVersion: (version: number) => void;
  onOpenFeedbackForVersion: (version: number) => void;
  onDownloadVersion?: (version: number) => void;
  downloadingVersion?: number | null;
}

function formatPublishVia(via?: string): string {
  if (!via) return '';
  if (via === 'web') return '网页端';
  if (via === 'seed') return '系统内置';
  if (via === 'token') return 'API 令牌';
  return via;
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 1024) return `${Math.max(0, bytes)} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export const ToolVersionsPanel: React.FC<ToolVersionsPanelProps> = ({
  versions,
  onPublishNewVersion,
  onPreviewVersion,
  onActivateVersion,
  onOpenFeedbackForVersion,
  onDownloadVersion,
  downloadingVersion = null,
}) => {
  return (
    <div className="tb-animate-slide-up mx-auto max-w-4xl px-4 py-6 sm:px-6 sm:py-8">
      <div className="flex flex-wrap items-start justify-between gap-3 pb-5 sm:items-end">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="t-heading">版本历史</h2>
            <span className="t-sm t-num rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
              共 {versions.length} 个快照
            </span>
          </div>
          <p className="t-sm mt-1 text-[var(--ink-secondary)]">
            每次发布都会生成不可变快照。回滚或切换版本时，工具的在线表格数据会完整保留。
          </p>
        </div>
        <button
          type="button"
          onClick={onPublishNewVersion}
          className="t-sm inline-flex items-center gap-1.5 rounded-xl bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
        >
          <Plus className="h-4 w-4" /> 发布新版本
        </button>
      </div>

      {versions.length === 0 ? (
        <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-6 py-14 text-center">
          <p className="t-heading">暂无版本记录</p>
          <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
            发布第一个版本后，历史快照与回滚入口会显示在这里。
          </p>
        </div>
      ) : (
        <div className="relative space-y-3 sm:space-y-4">
          {/* Vertical timeline rail on sm+ */}
          {versions.length > 1 && (
            <div
              aria-hidden="true"
              className="pointer-events-none absolute bottom-6 left-[11px] top-6 hidden w-px bg-[var(--border-hairline)] sm:block"
            />
          )}

          {versions.map((v, idx) => (
            <div
              key={v.id}
              style={{ '--tb-enter-delay': `${Math.min(idx * 40, 200)}ms` } as React.CSSProperties}
              className="tb-animate-slide-up relative flex items-start gap-3 sm:gap-4"
            >
              {/* Timeline node */}
              <div
                aria-hidden="true"
                className="relative z-10 mt-6 hidden h-6 w-6 shrink-0 items-center justify-center sm:flex"
              >
                <span
                  className={`block rounded-full ${
                    v.is_active
                      ? 'h-3 w-3 bg-[var(--ok)] ring-4 ring-[var(--mint-soft)]'
                      : 'h-2.5 w-2.5 border-2 border-[var(--border-strong)] bg-[var(--bg-surface)]'
                  }`}
                />
              </div>

              {/* Snapshot card */}
              <div
                className={`min-w-0 flex-1 rounded-2xl border p-4 transition-colors ease-studio sm:p-5 ${
                  v.is_active
                    ? 'border-[var(--ok)]/35 bg-[var(--bg-surface)] shadow-[0_1px_2px_rgba(15,118,110,0.06)]'
                    : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] hover:border-[var(--border-strong)]'
                }`}
              >
                <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                  <div className="min-w-0 flex-1 space-y-2.5">
                    {/* Top row: version number + status badges */}
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="t-heading t-num font-semibold">v{v.version}</span>
                      {v.is_active && (
                        <span className="t-sm inline-flex items-center gap-1.5 rounded-full bg-[var(--mint-soft)] px-2.5 py-0.5 font-medium text-[var(--ok)]">
                          <span className="h-2 w-2 rounded-full bg-[var(--ok)]" />
                          当前线上
                        </span>
                      )}
                      {v.has_thumbnail && (
                        <span className="t-sm rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          含缩略图
                        </span>
                      )}
                      {(v.open_feedback_count || 0) > 0 && (
                        <button
                          type="button"
                          onClick={() => onOpenFeedbackForVersion(v.version)}
                          className="t-sm t-num inline-flex items-center gap-1 rounded-md bg-[var(--warn)]/12 px-2 py-0.5 font-medium text-[var(--warn)] transition-colors ease-studio hover:bg-[var(--warn)]/18"
                        >
                          <MessageSquareText className="h-3.5 w-3.5" />
                          {v.open_feedback_count} 条待处理反馈
                        </button>
                      )}
                    </div>

                    {/* Changelog */}
                    <p className="t-body break-words text-[var(--ink-primary)]">{v.changelog}</p>

                    {/* Warnings if any */}
                    {v.external_urls.length > 0 && (
                      <p className="t-sm inline-flex flex-wrap items-start gap-1.5 rounded-lg bg-[var(--amber-soft)] px-2.5 py-1.5 text-[var(--warn)]">
                        <ExternalLink className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                        <span className="break-all">
                          检测到 {v.external_urls.length} 处外部链接：
                          {v.external_urls.slice(0, 2).join(', ')}
                        </span>
                      </p>
                    )}
                    {v.security_warnings && v.security_warnings.length > 0 && (
                      <p className="t-sm inline-flex flex-wrap items-start gap-1.5 rounded-lg bg-[var(--danger)]/8 px-2.5 py-1.5 text-[var(--danger)]">
                        <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                        <span>
                          检测到 {v.security_warnings.length} 项安全提示：
                          {v.security_warnings[0].message}
                        </span>
                      </p>
                    )}

                    {/* Grouped metadata chips */}
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="t-sm t-num inline-flex items-center gap-1 rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                        <FileCode2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                        {v.file_count} 个文件 · {formatBytes(v.total_bytes)}
                      </span>
                      <span className="t-sm t-mono t-num inline-flex items-center gap-1 rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                        <Hash className="h-3 w-3 text-[var(--ink-muted)]" />
                        {v.bundle_hash.slice(0, 8)}
                      </span>
                      {v.views_total !== undefined && (
                        <span className="t-sm t-num inline-flex items-center gap-1 rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          <Eye className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
                          浏览 {v.views_total.toLocaleString()}
                        </span>
                      )}
                      <span
                        title={v.created}
                        className="t-sm t-num inline-flex items-center gap-1 rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-muted)]"
                      >
                        <Clock className="h-3.5 w-3.5" />
                        {formatFeedbackTime(v.created)}
                      </span>
                      {v.published_by_name && (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-muted)]">
                          <User className="h-3.5 w-3.5" />
                          {v.published_by_name}
                          {v.published_via ? ` · ${formatPublishVia(v.published_via)}` : ''}
                        </span>
                      )}
                    </div>
                  </div>

                  {/* Responsive action buttons */}
                  <div className="flex shrink-0 flex-wrap items-center gap-2 border-t border-[var(--border-hairline)] pt-3 lg:border-t-0 lg:pt-0">
                    {onDownloadVersion && (
                      <button
                        type="button"
                        disabled={downloadingVersion === v.version}
                        onClick={() => onDownloadVersion(v.version)}
                        className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                      >
                        <Download className="h-3.5 w-3.5" />
                        {downloadingVersion === v.version ? '下载中...' : '下载源码'}
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => onPreviewVersion(v.version)}
                      className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
                    >
                      <Eye className="h-3.5 w-3.5" /> 预览
                    </button>
                    {!v.is_active && (
                      <button
                        type="button"
                        onClick={() => onActivateVersion(v.version)}
                        className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                      >
                        <RotateCcw className="h-3.5 w-3.5" /> 设为线上
                      </button>
                    )}
                  </div>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};
