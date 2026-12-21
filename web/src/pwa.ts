import { useEffect, useState } from 'react';

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed'; platform: string }>;
}

const STUDIO_PWA_WARM_URLS = [
  '/manifest.webmanifest',
  '/pwa-192x192.png',
  '/apple-touch-icon.png',
  '/favicon-32x32.png',
  '/favicon-64x64.png',
  '/favicon.ico',
];

let deferredPrompt: BeforeInstallPromptEvent | null = null;
let isInstalling = false;
let pwaWarmed = false;
const listeners = new Set<() => void>();

function notifyListeners() {
  listeners.forEach((fn) => fn());
}

function warmStudioPWAAssets() {
  if (pwaWarmed || typeof window === 'undefined' || typeof fetch !== 'function') return;
  pwaWarmed = true;
  const runWarm = () => {
    void Promise.allSettled(
      STUDIO_PWA_WARM_URLS.map((url) =>
        fetch(url, { credentials: 'same-origin' }).catch(() => undefined)
      )
    );
  };
  const scheduleWarm = () => {
    const ric = (
      window as unknown as {
        requestIdleCallback?: (cb: () => void, opts?: { timeout?: number }) => number;
      }
    ).requestIdleCallback;
    window.setTimeout(() => {
      if (typeof ric === 'function') {
        ric(runWarm, { timeout: 4000 });
      } else {
        runWarm();
      }
    }, 3000);
  };
  if (document.readyState === 'complete') {
    scheduleWarm();
  } else {
    window.addEventListener('load', scheduleWarm, { once: true });
  }
}

export function isStandaloneMode(): boolean {
  if (typeof window === 'undefined') return false;
  const nav = window.navigator as Navigator & { standalone?: boolean };
  return (
    window.matchMedia('(display-mode: standalone)').matches ||
    Boolean(nav.standalone)
  );
}

let pwaInitialized = false;

export function registerStudioPWA() {
  if (typeof window === 'undefined' || pwaInitialized) return;
  pwaInitialized = true;

  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault();
    deferredPrompt = e as BeforeInstallPromptEvent;
    notifyListeners();
    warmStudioPWAAssets();
  });

  window.addEventListener('appinstalled', () => {
    deferredPrompt = null;
    isInstalling = false;
    notifyListeners();
  });

  if (
    'serviceWorker' in navigator &&
    (window.isSecureContext ||
      window.location.hostname === 'localhost' ||
      window.location.hostname === '127.0.0.1')
  ) {
    window.addEventListener('load', () => {
      navigator.serviceWorker
        .register('/sw.js', { scope: '/' })
        .catch(() => {
          // Non-blocking: ignore SW registration failures in restricted environments
        });
    });
  }
}

export function usePWAInstall() {
  const [state, setState] = useState(() => ({
    canInstall: Boolean(deferredPrompt) && !isStandaloneMode(),
    installing: isInstalling,
  }));

  useEffect(() => {
    const sync = () => {
      setState({
        canInstall: Boolean(deferredPrompt) && !isStandaloneMode(),
        installing: isInstalling,
      });
    };
    listeners.add(sync);
    sync();
    return () => {
      listeners.delete(sync);
    };
  }, []);

  const promptInstall = async (): Promise<'accepted' | 'dismissed' | 'unavailable'> => {
    if (!deferredPrompt || isInstalling) return 'unavailable';
    const promptEvent = deferredPrompt;
    isInstalling = true;
    notifyListeners();
    try {
      await promptEvent.prompt();
      const choice = await promptEvent.userChoice;
      return choice.outcome;
    } catch {
      return 'unavailable';
    } finally {
      deferredPrompt = null;
      isInstalling = false;
      notifyListeners();
    }
  };

  return { canInstall: state.canInstall, installing: state.installing, promptInstall };
}
