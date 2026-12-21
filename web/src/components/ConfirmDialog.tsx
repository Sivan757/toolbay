import React, { useId } from 'react';
import { ModalDialog } from './ModalDialog';

interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  danger?: boolean;
  loading?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export const ConfirmDialog: React.FC<ConfirmDialogProps> = ({
  open,
  title,
  description,
  confirmLabel = '确认',
  danger = false,
  loading = false,
  onCancel,
  onConfirm,
}) => {
  const titleId = useId();

  return (
    <ModalDialog
      open={open}
      onClose={onCancel}
      lightDismiss={!loading}
      preventClose={loading}
      ariaLabelledBy={titleId}
      className="w-full max-w-md p-6"
    >
      <h3 id={titleId} className="t-heading">
        {title}
      </h3>
      <p className="t-body mt-2 text-[var(--ink-secondary)]">{description}</p>
      <div className="mt-6 flex items-center justify-end gap-2.5">
        <button
          type="button"
          autoFocus
          disabled={loading}
          onClick={onCancel}
          className="t-sm rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] disabled:opacity-50"
        >
          取消
        </button>
        <button
          type="button"
          disabled={loading}
          onClick={onConfirm}
          className={`t-sm rounded-lg px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50 ${
            danger ? 'bg-[var(--danger)]' : 'bg-[var(--ink-primary)]'
          }`}
        >
          {loading ? '处理中...' : confirmLabel}
        </button>
      </div>
    </ModalDialog>
  );
};
