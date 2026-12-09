import fs from 'node:fs/promises';
import path from 'node:path';
import { zipDirectory } from './zip.mjs';

function defaultBackupFilename() {
  const now = new Date();
  const pad = (n) => String(n).padStart(2, '0');
  const y = now.getFullYear();
  const m = pad(now.getMonth() + 1);
  const d = pad(now.getDate());
  const hh = pad(now.getHours());
  const mm = pad(now.getMinutes());
  const ss = pad(now.getSeconds());
  return `toolbay-backup-${y}${m}${d}-${hh}${mm}${ss}.db`;
}

function parseContentDispositionFilename(header, fallback) {
  if (!header) return fallback;
  const utf8Match = header.match(/filename\*\s*=\s*UTF-8''([^;\r\n]+)/i);
  if (utf8Match?.[1]) {
    try {
      const decoded = decodeURIComponent(utf8Match[1].trim().replace(/^["']|["']$/g, ''));
      const clean = path.basename(decoded);
      if (clean) return clean;
    } catch {
      // ignore decode failure
    }
  }
  const plainMatch = header.match(/filename\s*=\s*"([^"]+)"|filename\s*=\s*([^;\r\n]+)/i);
  const raw = (plainMatch?.[1] || plainMatch?.[2] || '').trim().replace(/^["']|["']$/g, '');
  const clean = raw ? path.basename(raw) : '';
  return clean || fallback;
}

export function buildToolURL(cfg, slug, version = 0, fallbackServer = '') {
  if (cfg?.custom_domains && typeof cfg.custom_domains === 'object') {
    const target = String(slug || '').toLowerCase();
    for (const [host, mappedSlug] of Object.entries(cfg.custom_domains)) {
      if (typeof mappedSlug === 'string' && mappedSlug.toLowerCase() === target) {
        const scheme = cfg.sandbox_wildcard_scheme || 'https';
        const origin = `${scheme}://${host}`;
        return version > 0 ? `${origin}/v/${version}/` : `${origin}/`;
      }
    }
  }
  if (cfg?.sandbox_wildcard_domain) {
    const scheme = cfg.sandbox_wildcard_scheme || 'https';
    const origin = `${scheme}://${encodeURIComponent(slug)}.${cfg.sandbox_wildcard_domain}`;
    return version > 0 ? `${origin}/v/${version}/` : `${origin}/`;
  }
  let base = cfg?.sandbox_base_url || '';
  if (!base && fallbackServer) {
    const u = new URL(fallbackServer);
    const port = cfg?.sandbox_port || 6081;
    base = `${u.protocol}//${u.hostname}:${port}`;
  }
  return version > 0
    ? `${base}/t/${encodeURIComponent(slug)}/v/${version}/`
    : `${base}/t/${encodeURIComponent(slug)}/`;
}

export class ToolBayClient {
  constructor(server, token = '') {
    this.server = server.replace(/\/+$/, '');
    this.token = token;
  }

  async request(apiPath, init = {}) {
    const headers = new Headers(init.headers || {});
    if (this.token && !headers.has('Authorization')) {
      headers.set('Authorization', `Bearer ${this.token}`);
    }
    if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    const res = await fetch(`${this.server}${apiPath}`, { ...init, headers });
    const text = await res.text();
    let parsed = null;
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
    if (!res.ok) {
      const msg = (parsed && (parsed.message || parsed.error)) || res.statusText || `HTTP ${res.status}`;
      const err = new Error(msg);
      err.status = res.status;
      if (parsed && typeof parsed === 'object') {
        if (parsed.code !== undefined) err.code = parsed.code;
        err.requiresSunset = Boolean(parsed.requires_sunset);
        if (parsed.sunset_at !== undefined) err.sunsetAt = parsed.sunset_at;
        err.data = parsed;
      }
      throw err;
    }
    return parsed;
  }

  getPublicConfig() {
    return this.request('/api/toolbay/public/config');
  }

  me() {
    return this.request('/api/toolbay/me');
  }

  listTools(scope = 'all') {
    return this.request(`/api/toolbay/tools?scope=${encodeURIComponent(scope)}`);
  }

  getTool(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}`);
  }

  updateTool(slug, patch) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  }

  setLifecycle(slug, payload) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/lifecycle`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  remix(sourceSlug, payload) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(sourceSlug)}/remix`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  deleteTool(slug, { force = false } = {}) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}${force ? '?force=true' : ''}`,
      { method: 'DELETE' }
    );
  }

  analytics(slug, days = 7) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/analytics?days=${encodeURIComponent(days)}`
    );
  }

  feedbackList(slug, { version = 0, status = 'all' } = {}) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/feedback?version=${encodeURIComponent(version)}&status=${encodeURIComponent(status)}`
    );
  }

  feedbackSetStatus(slug, id, status) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/feedback/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify({ status }),
      }
    );
  }

  activateVersion(slug, version) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/versions/${version}/activate`, {
      method: 'POST',
    });
  }

  dataSummary(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/data/summary`);
  }

  listRows(slug, table, limit = 100) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/data/tables/${encodeURIComponent(table)}?limit=${limit}`
    );
  }

  async exportTable(slug, table, format = 'csv') {
    const res = await fetch(
      `${this.server}/api/toolbay/tools/${encodeURIComponent(slug)}/data/export/${encodeURIComponent(table)}?format=${encodeURIComponent(format)}`,
      { headers: this.token ? { Authorization: `Bearer ${this.token}` } : {} }
    );
    if (!res.ok) {
      throw new Error(`Export failed (${res.status})`);
    }
    return Buffer.from(await res.arrayBuffer());
  }

  setKV(slug, key, value) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/data/kv/${encodeURIComponent(key)}`,
      {
        method: 'PUT',
        body: JSON.stringify({ value }),
      }
    );
  }

  delKV(slug, key) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/data/kv/${encodeURIComponent(key)}`,
      { method: 'DELETE' }
    );
  }

  getAdminSystem() {
    return this.request('/api/toolbay/admin/system');
  }

  runAdminGC(minAgeMinutes) {
    const hasAge =
      minAgeMinutes !== undefined && minAgeMinutes !== null && minAgeMinutes !== '';
    const qs = hasAge ? `?min_age_minutes=${encodeURIComponent(minAgeMinutes)}` : '';
    return this.request(`/api/toolbay/admin/gc${qs}`, {
      method: 'POST',
      ...(hasAge ? { body: JSON.stringify({ min_age_minutes: Number(minAgeMinutes) }) } : {}),
    });
  }

  async downloadAdminBackup() {
    const res = await fetch(`${this.server}/api/toolbay/admin/backup`, {
      headers: this.token ? { Authorization: `Bearer ${this.token}` } : {},
    });
    if (!res.ok) {
      const text = await res.text().catch(() => '');
      let parsed = null;
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = null;
      }
      const msg =
        (parsed && (parsed.message || parsed.error)) || res.statusText || `HTTP ${res.status}`;
      const err = new Error(msg);
      err.status = res.status;
      if (parsed && typeof parsed === 'object') {
        if (parsed.code !== undefined) err.code = parsed.code;
        err.data = parsed;
      }
      throw err;
    }
    const filename = parseContentDispositionFilename(
      res.headers.get('content-disposition'),
      defaultBackupFilename()
    );
    const data = Buffer.from(await res.arrayBuffer());
    return { data, filename };
  }

  async deploy(targetPath, opts) {
    const absPath = path.resolve(targetPath);
    const stat = await fs.stat(absPath);
    const form = new FormData();
    form.set('slug', opts.slug);
    if (opts.name) form.set('name', opts.name);
    if (opts.desc) form.set('description', opts.desc);
    if (opts.category) form.set('category', opts.category);
    if (opts.changelog) form.set('changelog', opts.changelog);
    if (opts.visibility) form.set('visibility', opts.visibility);
    if (opts.passcode !== undefined) form.set('passcode', String(opts.passcode));
    if (opts.allowCdn) form.set('allow_external_cdn', 'true');
    if (opts.strictCsp === false) form.set('strict_csp', 'false');
    if (opts.allowIndex !== undefined) form.append('allow_index', String(Boolean(opts.allowIndex)));

    if (stat.isDirectory()) {
      const zipBuf = await zipDirectory(absPath);
      form.set('file', new Blob([zipBuf], { type: 'application/zip' }), `${opts.slug}.zip`);
    } else {
      const buf = await fs.readFile(absPath);
      const fname = path.basename(absPath);
      const mime = fname.toLowerCase().endsWith('.zip') ? 'application/zip' : 'text/html';
      form.set('file', new Blob([buf], { type: mime }), fname);
    }

    return this.request('/api/toolbay/tools/publish', {
      method: 'POST',
      body: form,
    });
  }
}
