import React, { useEffect, useRef } from 'react';

export interface ModalDialogProps {
  open: boolean;
  onClose: () => void;
  lightDismiss?: boolean;
  preventClose?: boolean;
  ariaLabelledBy?: string;
  ariaLabel?: string;
  className?: string;
  children: React.ReactNode;
}

export const ModalDialog: React.FC<ModalDialogProps> = ({
  open,
  onClose,
  lightDismiss = false,
  preventClose = false,
  ariaLabelledBy,
  ariaLabel,
  className = '',
  children,
}) => {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const onCloseRef = useRef(onClose);
  const preventCloseRef = useRef(preventClose);
  const suppressCloseRef = useRef(false);
  const pressedBackdropRef = useRef(false);

  onCloseRef.current = onClose;
  preventCloseRef.current = preventClose;

  useEffect(() => {
    const el = dialogRef.current;
    if (!open || !el) return;

    suppressCloseRef.current = false;
    if (!el.open) {
      el.showModal();
    }

    return () => {
      suppressCloseRef.current = true;
      if (el.open) {
        el.close();
      }
    };
  }, [open]);

  useEffect(() => {
    const el = dialogRef.current;
    if (!open || !el) return;

    const handleCancel = (e: Event) => {
      if (preventCloseRef.current) {
        e.preventDefault();
      }
    };

    const handleClose = () => {
      el.returnValue = '';
      if (!suppressCloseRef.current && !el.open) {
        onCloseRef.current();
      }
    };

    el.addEventListener('cancel', handleCancel);
    el.addEventListener('close', handleClose);
    return () => {
      el.removeEventListener('cancel', handleCancel);
      el.removeEventListener('close', handleClose);
    };
  }, [open]);

  useEffect(() => {
    const el = dialogRef.current;
    if (!open || !el || !lightDismiss) return;
    if (typeof HTMLDialogElement !== 'undefined' && 'closedBy' in HTMLDialogElement.prototype) {
      return;
    }

    const isOutside = (e: PointerEvent) => {
      const rect = el.getBoundingClientRect();
      return (
        e.clientX < rect.left ||
        e.clientX > rect.right ||
        e.clientY < rect.top ||
        e.clientY > rect.bottom
      );
    };

    const onPointerDown = (e: PointerEvent) => {
      pressedBackdropRef.current = e.target === el && isOutside(e);
    };

    const onPointerUp = (e: PointerEvent) => {
      const shouldClose = pressedBackdropRef.current && e.target === el && isOutside(e);
      pressedBackdropRef.current = false;
      if (shouldClose && !preventCloseRef.current && el.open) {
        el.close();
      }
    };

    el.addEventListener('pointerdown', onPointerDown);
    el.addEventListener('pointerup', onPointerUp);
    return () => {
      el.removeEventListener('pointerdown', onPointerDown);
      el.removeEventListener('pointerup', onPointerUp);
    };
  }, [open, lightDismiss]);

  if (!open) return null;

  const extraAttrs: Record<string, unknown> = {
    closedby: lightDismiss ? 'any' : 'closerequest',
  };

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={ariaLabelledBy}
      aria-label={ariaLabel}
      className={`tb-modal-dialog tb-animate-dialog-in ${className}`.trim()}
      {...extraAttrs}
    >
      {children}
    </dialog>
  );
};
