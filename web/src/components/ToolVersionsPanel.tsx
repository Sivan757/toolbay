import React from 'react';
import { AlertTriangle, Download, Plus, RotateCcw } from 'lucide-react';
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
    <div className="tb-animate-slide-up mx-auto max-w-4xl px-4 py-8 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-3 pb-4">
        <div>
          <h2 className="t-heading">版本历史</h2>
          <p className="t-body mt-1 text-[var(--ink-secondary)]">
            每次发布都会生成不可变快照。回滚或切换版本时，工具的在线表格数据会完整保留。
          </p>
        </div>
        <button
          type="button"
          onClick={onPublishNewVersion}
          className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-2 font-medium text-white"
        >
          <Plus className="h-4 w-4" /> 发布新版本
        </button>
      </div>

      <div className="divide-y divide-[var(--border-hairline)] rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        {versions.map((v, idx) => (
          <div
            key={v.id}
            style={{ '--tb-enter-delay': `${Math.min(idx * 40, 200)}ms` } as React.CSSProperties}
            className="tb-animate-slide-up flex flex-wrap items-center justify-between gap-4 px-5 py-4"
          >
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2.5">
                <span className="t-heading t-num">v{v.version}</span>
                {v.is_active && (
                  <span className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--ok)]">
                    <span className="h-2 w-2 rounded-full bg-[var(--ok)]" />
                    当前线上
                  </span>
                )}
                <span className="t-sm t-num text-[var(--ink-muted)]">
                  {v.file_count} 个文件 · {(v.total_bytes / 1024).toFixed(1)} KB · #{v.bundle_hash.slice(0, 8)}
                  {v.views_total !== undefined && ` · 浏览 ${v.views_total}`}
                </span>
                {v.has_thumbnail && (
                  <span className="t-sm rounded-md bg-[var(--mint-soft)] px-2 py-0.5 font-medium text-[var(--ok)]">
                    含缩略图
                  </span>
                )}
                {(v.open_feedback_count || 0) > 0 && (
                  <button
                    type="button"
                    onClick={() => onOpenFeedbackForVersion(v.version)}
                    className="t-sm t-num rounded-md bg-[var(--warn)]/12 px-2 py-0.5 font-medium text-[var(--warn)] hover:bg-[var(--warn)]/18"
                  >
                    {v.open_feedback_count} 条待处理反馈
                  </button>
                )}
              </div>
              <p className="t-body text-[var(--ink-secondary)]">{v.changelog}</p>
              {v.external_urls.length > 0 && (
                <p className="t-sm text-[var(--warn)]">
                  检测到 {v.external_urls.length} 处外部链接：{v.external_urls.slice(0, 2).join(', ')}
                </p>
              )}
              {v.security_warnings && v.security_warnings.length > 0 && (
                <p className="t-sm inline-flex flex-wrap items-center gap-1 text-[var(--danger)]">
                  <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
                  <span>
                    检测到 {v.security_warnings.length} 项安全提示：{v.security_warnings[0].message}
                  </span>
                </p>
              )}
              <div className="t-sm t-num flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[var(--ink-muted)]">
                <span>{v.created}</span>
                {v.published_by_name && (
                  <span>
                    发布人：{v.published_by_name}
                    {v.published_via ? ` · ${formatPublishVia(v.published_via)}` : ''}
                  </span>
                )}
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-2">
              {onDownloadVersion && (
                <button
                  type="button"
                  disabled={downloadingVersion === v.version}
                  onClick={() => onDownloadVersion(v.version)}
                  className="t-sm inline-flex items-center gap-1 rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] disabled:opacity-50"
                >
                  <Download className="h-3.5 w-3.5" />
                  {downloadingVersion === v.version ? '下载中...' : '下载源码'}
                </button>
              )}
              <button
                type="button"
                onClick={() => onPreviewVersion(v.version)}
                className="t-sm rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
              >
                预览
              </button>
              {!v.is_active && (
                <button
                  type="button"
                  onClick={() => onActivateVersion(v.version)}
                  className="t-sm inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                >
                  <RotateCcw className="h-3.5 w-3.5" /> 设为线上
                </button>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};
