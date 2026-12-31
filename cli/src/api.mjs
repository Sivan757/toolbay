import fs from 'node:fs/promises';
import path from 'node:path';
import { detectThumbnailMime, readThumbnailBlob } from './thumbnail.mjs';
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

function detectOGImageMime(buf, filename) {
  const ext = path.extname(filename).toLowerCase();
  if (ext === '.png') {
    if (
      buf.length >= 8 &&
      buf[0] === 0x89 &&
      buf[1] === 0x50 &&
      buf[2] === 0x4e &&
      buf[3] === 0x47 &&
      buf[4] === 0x0d &&
      buf[5] === 0x0a &&
      buf[6] === 0x1a &&
      buf[7] === 0x0a
    ) {
      return 'image/png';
    }
    throw new Error(`Invalid PNG file: ${filename}`);
  }
  if (ext === '.jpg' || ext === '.jpeg') {
    if (buf.length >= 3 && buf[0] === 0xff && buf[1] === 0xd8 && buf[2] === 0xff) {
      return 'image/jpeg';
    }
    throw new Error(`Invalid JPEG file: ${filename}`);
  }
  throw new Error('OG image must be a .png, .jpg, or .jpeg file');
}

async function readOGImageBlob(filePath) {
  const absPath = path.resolve(filePath);
  const buf = await fs.readFile(absPath);
  const filename = path.basename(absPath);
  const mime = detectOGImageMime(buf, filename);
  return { blob: new Blob([buf], { type: mime }), filename };
}

function normalizeCustomDomainHost(rawHost) {
  let h = String(rawHost || '').trim().toLowerCase();
  if (h.startsWith('http://')) h = h.slice(7);
  else if (h.startsWith('https://')) h = h.slice(8);
  h = h.replace(/\/+$/, '');
  const colonIdx = h.lastIndexOf(':');
  if (colonIdx > 0 && !h.slice(colonIdx + 1).includes(']')) {
    h = h.slice(0, colonIdx);
  }
  return h.replace(/^\[|\]$/g, '');
}

function resolveDomainScheme(host, cfg) {
  const h = String(host || '').toLowerCase();
  if (h.startsWith('localhost') || h.startsWith('127.0.0.1') || h.endsWith('.local')) {
    return 'http';
  }
  if (cfg?.sandbox_wildcard_scheme) {
    return String(cfg.sandbox_wildcard_scheme).toLowerCase() === 'http' ? 'http' : 'https';
  }
  if (cfg?.studio_url && String(cfg.studio_url).toLowerCase().startsWith('http://')) {
    return 'http';
  }
  return 'https';
}

export function buildToolURL(cfg, slugOrTool, version = 0, fallbackServer = '') {
  if (slugOrTool && typeof slugOrTool === 'object') {
    if (slugOrTool.canonical_url) {
      const dtoVer = Number(slugOrTool.version || 0);
      if ((!version || version <= 0) && !dtoVer) {
        return slugOrTool.canonical_url;
      }
      if (version > 0 && dtoVer === version) {
        return slugOrTool.canonical_url;
      }
    }
  }
  const rawSlug =
    slugOrTool && typeof slugOrTool === 'object'
      ? slugOrTool.slug || slugOrTool.tool_slug || ''
      : slugOrTool;
  const normSlug = String(rawSlug || '').trim().toLowerCase();

  if (cfg?.custom_domains && typeof cfg.custom_domains === 'object') {
    const matchedHosts = Object.entries(cfg.custom_domains)
      .filter(([, mappedSlug]) => typeof mappedSlug === 'string' && mappedSlug.trim().toLowerCase() === normSlug)
      .map(([rawHost]) => normalizeCustomDomainHost(rawHost))
      .filter(Boolean)
      .sort();
    if (matchedHosts.length > 0) {
      const host = matchedHosts[0];
      const scheme = resolveDomainScheme(host, cfg);
      const origin = `${scheme}://${host}`;
      return version > 0 ? `${origin}/v/${version}/` : `${origin}/`;
    }
  }
  if (cfg?.sandbox_wildcard_domain) {
    const domain = normalizeCustomDomainHost(cfg.sandbox_wildcard_domain);
    const scheme = resolveDomainScheme(domain, cfg);
    const origin = `${scheme}://${encodeURIComponent(normSlug)}.${domain}`;
    return version > 0 ? `${origin}/v/${version}/` : `${origin}/`;
  }
  let base = String(cfg?.sandbox_base_url || '').replace(/\/+$/, '');
  if (!base && fallbackServer) {
    const u = new URL(fallbackServer);
    const port = cfg?.sandbox_port || 6081;
    base = `${u.protocol}//${u.hostname}:${port}`;
  }
  return version > 0
    ? `${base}/t/${encodeURIComponent(normSlug)}/v/${version}/`
    : `${base}/t/${encodeURIComponent(normSlug)}/`;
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

  health() {
    return this.request('/api/toolbay/health');
  }

  me() {
    return this.request('/api/toolbay/me');
  }

  listTools(scope = 'all', workspace = '') {
    const params = new URLSearchParams();
    params.set('scope', scope);
    if (workspace && String(workspace).trim()) {
      params.set('workspace_id', String(workspace).trim());
    }
    return this.request(`/api/toolbay/tools?${params.toString()}`);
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

  renameTool(oldSlug, newSlug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(oldSlug)}/rename`, {
      method: 'POST',
      body: JSON.stringify({ new_slug: newSlug }),
    });
  }

  analytics(slug, days = 7, opts = {}) {
    const params = new URLSearchParams();
    params.set('days', String(days));
    if (opts && typeof opts === 'object') {
      if (opts.event !== undefined && opts.event !== '') {
        params.set('event', String(opts.event));
      }
      const gb = opts.groupBy ?? opts.group_by;
      if (gb !== undefined && gb !== null) {
        const val = Array.isArray(gb)
          ? gb.map((s) => String(s).trim()).filter(Boolean).join(',')
          : String(gb).trim();
        if (val) params.set('group_by', val);
      }
      if (opts.limit !== undefined && opts.limit !== null && opts.limit !== '') {
        params.set('limit', String(opts.limit));
      }
    }
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/analytics?${params.toString()}`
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

  async pullBundle(slug, { version = 0, format = 'auto' } = {}) {
    const params = new URLSearchParams();
    if (format && format !== 'auto') {
      params.set('format', String(format));
    }
    const qs = params.toString();
    const apiPath =
      version > 0
        ? `/api/toolbay/tools/${encodeURIComponent(slug)}/versions/${version}/bundle${qs ? `?${qs}` : ''}`
        : `/api/toolbay/tools/${encodeURIComponent(slug)}/bundle${qs ? `?${qs}` : ''}`;

    const res = await fetch(`${this.server}${apiPath}`, {
      headers: this.token ? { Authorization: `Bearer ${this.token}` } : {},
    });
    if (!res.ok) {
      const text = await res.text();
      let parsed = null;
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = null;
      }
      const msg = (parsed && (parsed.message || parsed.error)) || res.statusText || `HTTP ${res.status}`;
      const err = new Error(msg);
      err.status = res.status;
      if (parsed && typeof parsed === 'object') {
        if (parsed.code !== undefined) err.code = parsed.code;
        err.data = parsed;
      }
      throw err;
    }

    const contentType = res.headers.get('content-type') || '';
    const isZip = contentType.toLowerCase().includes('zip') || format === 'zip';
    const verHeader = Number.parseInt(res.headers.get('x-toolbay-version') || '', 10);
    const resolvedVersion = Number.isFinite(verHeader) && verHeader > 0 ? verHeader : version || 1;
    const defaultExt = isZip ? 'zip' : 'html';
    const filename = parseContentDispositionFilename(
      res.headers.get('content-disposition'),
      `${slug}-v${resolvedVersion}.${defaultExt}`
    );
    const fileCountHeader = Number.parseInt(res.headers.get('x-toolbay-file-count') || '', 10);

    return {
      data: Buffer.from(await res.arrayBuffer()),
      filename,
      contentType,
      isZip,
      version: resolvedVersion,
      sourceType: res.headers.get('x-toolbay-source-type') || (isZip ? 'zip' : 'html'),
      entryFile: res.headers.get('x-toolbay-entry-file') || 'index.html',
      bundleHash: res.headers.get('x-toolbay-bundle-hash') || '',
      fileCount: Number.isFinite(fileCountHeader) && fileCountHeader > 0 ? fileCountHeader : 1,
    };
  }

  dataSummary(slug) {
    return this.request(`/api/v2/apps/${encodeURIComponent(slug)}/summary`);
  }

  listRows(slug, table, limit = 100) {
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}?limit=${limit}`
    );
  }

  queryTable(slug, table, opts = {}) {
    const params = new URLSearchParams();
    if (opts && typeof opts === 'object') {
      if (opts.where !== undefined && opts.where !== null) {
        const whereList = Array.isArray(opts.where) ? opts.where : [opts.where];
        for (const w of whereList) {
          const s = String(w).trim();
          if (s) params.append('where', s);
        }
      }
      if (opts.q !== undefined && opts.q !== null && String(opts.q) !== '') {
        params.set('q', String(opts.q));
      }
      if (opts.sort !== undefined && opts.sort !== null && String(opts.sort) !== '') {
        params.set('sort', String(opts.sort));
      }
      if (opts.limit !== undefined && opts.limit !== null && opts.limit !== '') {
        params.set('limit', String(opts.limit));
      }
      if (opts.offset !== undefined && opts.offset !== null && opts.offset !== '') {
        params.set('offset', String(opts.offset));
      }
    }
    const qs = params.toString();
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}${qs ? `?${qs}` : ''}`
    );
  }

  async exportTable(slug, table, format = 'csv') {
    const res = await fetch(
      `${this.server}/api/v2/apps/${encodeURIComponent(slug)}/export/${encodeURIComponent(table)}?format=${encodeURIComponent(format)}`,
      { headers: this.token ? { Authorization: `Bearer ${this.token}` } : {} }
    );
    if (!res.ok) {
      throw new Error(`Export failed (${res.status})`);
    }
    return Buffer.from(await res.arrayBuffer());
  }

  setKV(slug, key, value) {
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/kv/${encodeURIComponent(key)}`,
      {
        method: 'PUT',
        body: JSON.stringify({ value }),
      }
    );
  }

  setTableACL(slug, table, mode) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/table-acl`, {
      method: 'PUT',
      body: JSON.stringify({ table, mode }),
    });
  }

  addRow(slug, table, data) {
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}`,
      {
        method: 'POST',
        body: JSON.stringify({ data }),
      }
    );
  }

  updateRow(slug, table, id, bodyOrData, opts = false) {
    let payload;
    if (
      opts === false &&
      bodyOrData &&
      typeof bodyOrData === 'object' &&
      !Array.isArray(bodyOrData) &&
      bodyOrData.data &&
      typeof bodyOrData.data === 'object' &&
      !Array.isArray(bodyOrData.data) &&
      ('expected_updated' in bodyOrData || 'expectedUpdated' in bodyOrData || 'expect' in bodyOrData)
    ) {
      payload = {
        data: bodyOrData.data,
        replace: Boolean(bodyOrData.replace),
      };
      const expectedUpdated = bodyOrData.expectedUpdated ?? bodyOrData.expected_updated;
      if (expectedUpdated !== undefined && expectedUpdated !== null && expectedUpdated !== '') {
        payload.expected_updated = String(expectedUpdated);
      }
      if (bodyOrData.expect !== undefined && bodyOrData.expect !== null) {
        payload.expect = bodyOrData.expect;
      }
    } else {
      const options = typeof opts === 'boolean' ? { replace: opts } : opts || {};
      payload = {
        data: bodyOrData,
        replace: Boolean(options.replace),
      };
      const expectedUpdated = options.expectedUpdated ?? options.expected_updated;
      if (expectedUpdated !== undefined && expectedUpdated !== null && expectedUpdated !== '') {
        payload.expected_updated = String(expectedUpdated);
      }
      if (options.expect !== undefined && options.expect !== null) {
        payload.expect = options.expect;
      }
    }
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(payload),
      }
    );
  }

  deleteRow(slug, table, id) {
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    );
  }

  async uploadOGImage(slug, filePath) {
    const form = new FormData();
    const { blob, filename } = await readOGImageBlob(filePath);
    form.append('file', blob, filename);
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/og-image`, {
      method: 'PUT',
      body: form,
    });
  }

  deleteOGImage(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/og-image`, {
      method: 'DELETE',
    });
  }

  async uploadThumbnail(slug, fileOrData, { version = 0 } = {}) {
    const form = new FormData();
    if (typeof fileOrData === 'string') {
      const { blob, filename } = await readThumbnailBlob(fileOrData);
      form.append('file', blob, filename);
    } else if (fileOrData && Buffer.isBuffer(fileOrData.buffer)) {
      const filename = fileOrData.filename || 'thumbnail.png';
      const mime = fileOrData.mime || detectThumbnailMime(fileOrData.buffer, filename);
      form.append('file', new Blob([fileOrData.buffer], { type: mime }), filename);
    } else {
      throw new Error('Invalid thumbnail input: expected file path or { buffer, filename, mime }');
    }
    const qs = Number.isInteger(version) && version > 0 ? `?version=${version}` : '';
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/thumbnail${qs}`, {
      method: 'PUT',
      body: form,
    });
  }

  deleteThumbnail(slug, { version = 0 } = {}) {
    const qs = Number.isInteger(version) && version > 0 ? `?version=${version}` : '';
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/thumbnail${qs}`, {
      method: 'DELETE',
    });
  }

  listBlobs(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/blobs`);
  }

  deleteBlob(slug, packageId, version) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/blobs/${encodeURIComponent(packageId)}/${encodeURIComponent(version)}`,
      { method: 'DELETE' }
    );
  }

  getAppAPISpec(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/api-spec`);
  }

  setAppAPISpec(slug, rawJSON) {
    const body = typeof rawJSON === 'string' ? rawJSON : JSON.stringify(rawJSON);
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/api-spec`, {
      method: 'PUT',
      body,
    });
  }

  deleteAppAPISpec(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/api-spec`, {
      method: 'DELETE',
    });
  }

  getAppOpenAPI(slug) {
    return this.request(`/api/v2/apps/${encodeURIComponent(slug)}/openapi.json`);
  }

  listAppActions(slug) {
    return this.request(`/api/v2/apps/${encodeURIComponent(slug)}/actions`);
  }

  callAppAction(slug, action, params = {}) {
    const body = typeof params === 'string' ? params : JSON.stringify(params ?? {});
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/actions/${encodeURIComponent(action)}`,
      {
        method: 'POST',
        body,
      }
    );
  }

  listTokens({ all = false } = {}) {
    return this.request(`/api/toolbay/tokens${all ? '?all=true' : ''}`);
  }

  createToken({ name, scopes, slug, allowedSlugs } = {}) {
    const payload = { name };
    if (scopes !== undefined) payload.scopes = scopes;
    if (slug) payload.slug = slug;
    if (allowedSlugs !== undefined) payload.allowed_slugs = allowedSlugs;
    return this.request('/api/toolbay/tokens', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  deleteToken(id) {
    return this.request(`/api/toolbay/tokens/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  }

  delKV(slug, key) {
    return this.request(
      `/api/v2/apps/${encodeURIComponent(slug)}/kv/${encodeURIComponent(key)}`,
      { method: 'DELETE' }
    );
  }

  listPublicOIDCProviders() {
    return this.request('/api/toolbay/auth/oidc/providers');
  }

  listAuthIdentities() {
    return this.request('/api/toolbay/auth/identities');
  }

  listAdminOIDCProviders() {
    return this.request('/api/toolbay/admin/oidc/providers');
  }

  createAdminOIDCProvider(payload) {
    return this.request('/api/toolbay/admin/oidc/providers', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateAdminOIDCProvider(id, patch) {
    return this.request(`/api/toolbay/admin/oidc/providers/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  }

  deleteAdminOIDCProvider(id) {
    return this.request(`/api/toolbay/admin/oidc/providers/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  }

  testAdminOIDCProvider(id) {
    return this.request(`/api/toolbay/admin/oidc/providers/${encodeURIComponent(id)}/test`, {
      method: 'POST',
    });
  }

  listWorkspaces({ all = false } = {}) {
    return this.request(`/api/toolbay/workspaces${all ? '?all=true' : ''}`);
  }

  createWorkspace(payload) {
    return this.request('/api/toolbay/workspaces', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  getWorkspace(idOrSlug) {
    return this.request(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}`);
  }

  getWorkspaceStorage(idOrSlug) {
    return this.request(`/api/v2/workspaces/${encodeURIComponent(idOrSlug)}/storage`);
  }

  updateWorkspace(idOrSlug, patch) {
    return this.request(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  }

  deleteWorkspace(idOrSlug) {
    return this.request(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}`, {
      method: 'DELETE',
    });
  }

  updateWorkspaceQuota(idOrSlug, patch) {
    return this.request(`/api/toolbay/admin/workspaces/${encodeURIComponent(idOrSlug)}/quota`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  }

  getWorkspacePrivateHosts(idOrSlug) {
    return this.request(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/private-hosts`
    );
  }

  setWorkspacePrivateHosts(idOrSlug, privateHosts) {
    return this.request(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/private-hosts`,
      {
        method: 'PUT',
        body: JSON.stringify({ private_hosts: privateHosts }),
      }
    );
  }

  listWorkspaceMembers(idOrSlug) {
    return this.request(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members`);
  }

  addWorkspaceMember(idOrSlug, payload) {
    return this.request(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateWorkspaceMember(idOrSlug, userId, role) {
    return this.request(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members/${encodeURIComponent(userId)}`,
      {
        method: 'PATCH',
        body: JSON.stringify({ role }),
      }
    );
  }

  removeWorkspaceMember(idOrSlug, userId) {
    return this.request(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members/${encodeURIComponent(userId)}`,
      { method: 'DELETE' }
    );
  }

  listConnections({ scope = '', workspaceId = '' } = {}) {
    const params = new URLSearchParams();
    if (scope && String(scope).trim()) {
      params.set('scope', String(scope).trim());
    }
    if (workspaceId && String(workspaceId).trim()) {
      params.set('workspace_id', String(workspaceId).trim());
    }
    const qs = params.toString();
    return this.request(`/api/toolbay/connections${qs ? `?${qs}` : ''}`);
  }

  createConnection(payload) {
    return this.request('/api/toolbay/connections', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateConnection(id, patch) {
    return this.request(`/api/toolbay/connections/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  }

  deleteConnection(id) {
    return this.request(`/api/toolbay/connections/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  }

  testConnection(id) {
    return this.request(`/api/toolbay/connections/${encodeURIComponent(id)}/test`, {
      method: 'POST',
    });
  }

  listNotifyRules(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules`);
  }

  createNotifyRule(slug, payload) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateNotifyRule(slug, id, patch) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }
    );
  }

  deleteNotifyRule(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    );
  }

  testNotifyRule(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules/${encodeURIComponent(id)}/test`,
      { method: 'POST' }
    );
  }

  listNotifyDeliveries(slug, { ruleId = '', limit = 0 } = {}) {
    const params = new URLSearchParams();
    if (ruleId && String(ruleId).trim()) {
      params.set('rule_id', String(ruleId).trim());
    }
    if (Number.isInteger(limit) && limit > 0) {
      params.set('limit', String(limit));
    }
    const qs = params.toString();
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/deliveries${qs ? `?${qs}` : ''}`
    );
  }

  listJobs(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/jobs`);
  }

  getJob(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(id)}`
    );
  }

  createJob(slug, payload) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/jobs`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateJob(slug, id, patch) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }
    );
  }

  deleteJob(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    );
  }

  runJob(slug, id, dryRun = false) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(id)}/run`,
      {
        method: 'POST',
        body: JSON.stringify({ dry_run: Boolean(dryRun) }),
      }
    );
  }

  listJobRuns(slug, id, limit = 20) {
    const qs = Number.isInteger(limit) && limit > 0 ? `?limit=${encodeURIComponent(limit)}` : '';
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(id)}/runs${qs}`
    );
  }

  getFunctionCapabilities(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/functions/capabilities`);
  }

  listFunctions(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/functions`);
  }

  getFunction(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(id)}`
    );
  }

  createFunction(slug, payload) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/functions`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateFunction(slug, id, patch) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }
    );
  }

  deleteFunction(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    );
  }

  testFunction(slug, id, payload = {}) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(id)}/test`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    );
  }

  listFunctionLogs(slug, id = '', { limit = 50, functionId = '', status = '' } = {}) {
    const params = new URLSearchParams();
    if (Number.isInteger(limit) && limit > 0) {
      params.set('limit', String(limit));
    }
    if (id && String(id).trim()) {
      const qs = params.toString();
      return this.request(
        `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(String(id).trim())}/logs${qs ? `?${qs}` : ''}`
      );
    }
    if (functionId && String(functionId).trim()) {
      params.set('function_id', String(functionId).trim());
    }
    if (status && String(status).trim()) {
      params.set('status', String(status).trim());
    }
    const qs = params.toString();
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/logs${qs ? `?${qs}` : ''}`
    );
  }

  getWorkflowCapabilities(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/capabilities`);
  }

  listWorkflows(slug) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/workflows`);
  }

  getWorkflow(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(id)}`
    );
  }

  createWorkflow(slug, payload) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/workflows`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateWorkflow(slug, id, patch) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }
    );
  }

  deleteWorkflow(slug, id) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    );
  }

  runWorkflow(slug, id, payload = {}) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(id)}/run`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    );
  }

  listWorkflowRuns(slug, id, limit = 30) {
    const qs = Number.isInteger(limit) && limit > 0 ? `?limit=${encodeURIComponent(limit)}` : '';
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(id)}/runs${qs}`
    );
  }

  getWorkflowRun(slug, id, runId) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(id)}/runs/${encodeURIComponent(runId)}`
    );
  }

  cancelWorkflowRun(slug, id, runId) {
    return this.request(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(id)}/runs/${encodeURIComponent(runId)}/cancel`,
      { method: 'POST' }
    );
  }

  signalWorkflow(slug, payload) {
    return this.request(`/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/signal`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  getAdminSystem() {
    return this.request('/api/toolbay/admin/system');
  }

  getAdminRuntimeStats({ hours } = {}) {
    const qs = Number.isInteger(hours) && hours > 0 ? `?hours=${encodeURIComponent(hours)}` : '';
    return this.request(`/api/toolbay/admin/runtime-stats${qs}`);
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
    if (opts.workspaceId) form.set('workspace_id', String(opts.workspaceId).trim());
    if (opts.workspace) form.set('workspace_slug', String(opts.workspace).trim());
    if (opts.passcode !== undefined) form.set('passcode', String(opts.passcode));
    if (opts.allowCdn !== undefined) form.set('allow_external_cdn', String(Boolean(opts.allowCdn)));
    if (opts.strictCsp === false) form.set('strict_csp', 'false');
    if (opts.allowIndex !== undefined) form.append('allow_index', String(Boolean(opts.allowIndex)));
    if (opts.tableAcl !== undefined && opts.tableAcl !== '') {
      form.append('table_acl', String(opts.tableAcl));
    }
    if (opts.kvReadOnly !== undefined) {
      form.append('kv_readonly', String(Boolean(opts.kvReadOnly)));
    }
    if (opts.crossOriginIsolated !== undefined) {
      form.append('cross_origin_isolated', String(Boolean(opts.crossOriginIsolated)));
    }
    if (opts.allowMicrophone !== undefined) {
      form.append('allow_microphone', String(Boolean(opts.allowMicrophone)));
    }
    if (opts.proxyAllow !== undefined && opts.proxyAllow !== null && opts.proxyAllow !== '') {
      form.append('proxy_allow', String(opts.proxyAllow));
    }
    if (opts.apiSpec !== undefined && opts.apiSpec !== null && opts.apiSpec !== '') {
      const rawSpec = typeof opts.apiSpec === 'string' ? opts.apiSpec : JSON.stringify(opts.apiSpec);
      form.set('api_spec', rawSpec);
    }
    if (opts.ogImage) {
      const { blob, filename } = await readOGImageBlob(opts.ogImage);
      form.append('og_image', blob, filename);
    }
    if (opts.thumbnail) {
      const { blob, filename } = await readThumbnailBlob(opts.thumbnail);
      form.append('thumbnail', blob, filename);
    }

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
