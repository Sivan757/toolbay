import React from 'react';
import { AlertCircle, Camera, Check, Loader2 } from 'lucide-react';
import type { ThumbnailCaptureStatus } from '../useAutoThumbnailCapture';

interface CaptureThumbnailButtonProps {
  status: ThumbnailCaptureStatus;
  onClick: () => void;
}

export const CaptureThumbnailButton: React.FC<CaptureThumbnailButtonProps> = ({
  status,
  onClick,
}) => {
  const isCapturing = status === 'capturing';
  const isSuccess = status === 'success';
  const isError = status === 'error';

  const title = isCapturing
    ? '正在截取预览图...'
    : isSuccess
      ? '预览图已更新'
      : isError
        ? '截图失败，点击重试'
        : '重截预览图';

  const stateClass = isSuccess
    ? 'border-[var(--ok)]/40 bg-[var(--mint-soft)] text-[var(--ok)]'
    : isError
      ? 'border-[var(--danger)]/40 bg-[#FFF1F2] text-[var(--danger)]'
      : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]';

  return (
    <button
      type="button"
      disabled={isCapturing}
      onClick={onClick}
      title={title}
      aria-label="重截预览图"
      aria-busy={isCapturing}
      data-capture-status={status}
      className={`inline-flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-lg border transition-colors ease-studio disabled:cursor-wait disabled:opacity-70 ${stateClass}`}
    >
      {isCapturing ? (
        <Loader2 className="h-4 w-4 animate-spin" />
      ) : isSuccess ? (
        <Check className="h-4 w-4" />
      ) : isError ? (
        <AlertCircle className="h-4 w-4" />
      ) : (
        <Camera className="h-4 w-4" />
      )}
    </button>
  );
};
