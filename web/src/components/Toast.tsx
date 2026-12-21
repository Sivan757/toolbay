import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { Check, AlertCircle, Info, X } from 'lucide-react';

type ToastKind = 'success' | 'error' | 'info';

interface ToastItem {
  id: number;
  kind: ToastKind;
  message: string;
}

interface ToastContextValue {
  notify: (message: string, kind?: ToastKind) => void;
}

const ToastContext = createContext<ToastContextValue>({ notify: () => {} });

export function useToast() {
  return useContext(ToastContext);
}

const TOAST_STYLE: Record<ToastKind, string> = {
  success: 'border-white/10 bg-[#171615] text-white',
  error: 'border-[#881337] bg-[#9F1239] text-white',
  info: 'border-white/10 bg-[#171615] text-white',
};

export const ToastProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [items, setItems] = useState<ToastItem[]>([]);
  const timersRef = useRef<Map<number, number>>(new Map());
  const layerRef = useRef<HTMLDivElement>(null);

  const dismiss = useCallback((id: number) => {
    const timer = timersRef.current.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      timersRef.current.delete(id);
    }
    setItems((prev) => prev.filter((item) => item.id !== id));
  }, []);

  const notify = useCallback((message: string, kind: ToastKind = 'info') => {
    const id = Date.now() + Math.floor(Math.random() * 1000);
    setItems((prev) => [...prev.slice(-3), { id, kind, message }]);
    const duration = kind === 'error' ? 4500 : 3600;
    const timer = window.setTimeout(() => {
      timersRef.current.delete(id);
      setItems((prev) => prev.filter((item) => item.id !== id));
    }, duration);
    timersRef.current.set(id, timer);
  }, []);

  useEffect(() => {
    const timers = timersRef.current;
    return () => {
      timers.forEach((timer) => window.clearTimeout(timer));
      timers.clear();
    };
  }, []);

  useEffect(() => {
    const el = layerRef.current;
    if (!el || typeof el.showPopover !== 'function') return;

    if (items.length > 0) {
      el.setAttribute('popover', 'manual');
      try {
        if (el.matches(':popover-open')) {
          el.hidePopover();
        }
        el.showPopover();
      } catch {
        // Fallback to fixed z-[100] positioning if popover API is unavailable or blocked.
      }
    } else {
      try {
        if (el.matches(':popover-open')) {
          el.hidePopover();
        }
      } catch {
        // Ignore hide errors when not promoted.
      }
    }
  }, [items]);

  return (
    <ToastContext.Provider value={{ notify }}>
      {children}
      <div
        ref={layerRef}
        className="tb-toast-layer pointer-events-none fixed bottom-6 left-1/2 z-[100] flex w-[calc(100%-2rem)] max-w-sm -translate-x-1/2 flex-col items-center gap-2"
      >
        {items.map((item) => (
          <div
            key={item.id}
            role={item.kind === 'error' ? 'alert' : 'status'}
            aria-live={item.kind === 'error' ? 'assertive' : 'polite'}
            className={`tb-animate-toast-in pointer-events-auto flex max-w-full items-center gap-2.5 rounded-xl border px-4 py-2.5 shadow-xl ${TOAST_STYLE[item.kind]}`}
          >
            {item.kind === 'success' && (
              <Check className="h-4 w-4 shrink-0 text-[#34D399]" />
            )}
            {item.kind === 'error' && (
              <AlertCircle className="h-4 w-4 shrink-0 text-[#FECDD3]" />
            )}
            {item.kind === 'info' && (
              <Info className="h-4 w-4 shrink-0 text-[#93C5FD]" />
            )}
            <span className="t-sm font-medium text-white">{item.message}</span>
            <button
              type="button"
              onClick={() => dismiss(item.id)}
              aria-label="关闭提示"
              className="ml-1 shrink-0 rounded p-0.5 text-white/60 transition-colors ease-studio hover:text-white"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
};
