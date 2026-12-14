import type { PublicConfig, ToolItem } from './types';

export interface ToolBayBootstrap {
  config?: PublicConfig;
  publicTools?: ToolItem[];
}

let cachedBootstrap: ToolBayBootstrap | null | undefined;

/**
 * Reads and caches the server-injected `<script id="__TOOLBAY_BOOTSTRAP__" type="application/json">` payload.
 */
export function getBootstrapData(): ToolBayBootstrap | null {
  if (cachedBootstrap !== undefined) {
    return cachedBootstrap;
  }
  if (typeof document === 'undefined') {
    cachedBootstrap = null;
    return cachedBootstrap;
  }
  const el = document.getElementById('__TOOLBAY_BOOTSTRAP__');
  const raw = el?.textContent?.trim();
  if (!raw) {
    cachedBootstrap = null;
    return cachedBootstrap;
  }
  try {
    const parsed = JSON.parse(raw) as unknown;
    cachedBootstrap = parsed && typeof parsed === 'object' ? (parsed as ToolBayBootstrap) : null;
  } catch {
    cachedBootstrap = null;
  }
  return cachedBootstrap;
}
