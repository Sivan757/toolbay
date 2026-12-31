import fs from 'node:fs/promises';
import path from 'node:path';
import {
  VALID_FUNCTION_AUTH_MODES,
  VALID_FUNCTION_METHODS,
  formatBytes,
  parseProxyAllowFlag,
  validateTableAclFlag,
} from './args.mjs';

export const MANIFEST_FILENAME = 'toolbay.json';
export const ASSET_WARN_BYTES = 300 * 1024;

const IGNORED_NAMES = new Set(['.git', 'node_modules', '.DS_Store', 'Thumbs.db']);
const IMAGE_EXTENSIONS = new Set(['.png', '.jpg', '.jpeg', '.gif', '.bmp', '.webp', '.avif']);

async function statMaybe(filePath) {
  try {
    return await fs.stat(filePath);
  } catch (err) {
    if (err && err.code === 'ENOENT') return null;
    throw err;
  }
}

function assertBooleanField(raw, fieldName, manifestPath) {
  if (typeof raw !== 'boolean') {
    throw new Error(`Invalid toolbay.json (${manifestPath}): "${fieldName}" must be a boolean`);
  }
  return raw;
}

function assertStringField(raw, fieldName, manifestPath) {
  if (typeof raw !== 'string') {
    throw new Error(`Invalid toolbay.json (${manifestPath}): "${fieldName}" must be a string`);
  }
  return raw;
}

function normalizeProxyAllow(raw, manifestPath) {
  if (typeof raw === 'string') {
    const parsed = parseProxyAllowFlag(raw);
    return parsed.length === 0 ? 'none' : parsed.join(',');
  }
  if (Array.isArray(raw)) {
    const list = [];
    for (const item of raw) {
      if (typeof item !== 'string' || !item.trim()) {
        throw new Error(`Invalid toolbay.json (${manifestPath}): "proxy_allow" entries must be non-empty strings`);
      }
      list.push(item.trim());
    }
    return list.length === 0 ? 'none' : list.join(',');
  }
  throw new Error(`Invalid toolbay.json (${manifestPath}): "proxy_allow" must be a string or string array`);
}

function normalizeTableAcl(raw, manifestPath) {
  if (typeof raw === 'string') {
    return validateTableAclFlag(raw);
  }
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    return validateTableAclFlag(JSON.stringify(raw));
  }
  throw new Error(`Invalid toolbay.json (${manifestPath}): "table_acl" must be a string or object`);
}

async function normalizeApiSpec(raw, manifestDir, manifestPath) {
  if (typeof raw === 'string') {
    const trimmed = raw.trim();
    if (!trimmed) {
      throw new Error(`Invalid toolbay.json (${manifestPath}): "api_spec" path cannot be empty`);
    }
    const specPath = path.resolve(manifestDir, trimmed);
    const specRaw = await fs.readFile(specPath, 'utf8');
    try {
      JSON.parse(specRaw);
    } catch (err) {
      throw new Error(`Invalid api_spec referenced in toolbay.json (${specPath}): ${err.message}`);
    }
    return specRaw;
  }
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    return JSON.stringify(raw);
  }
  throw new Error(`Invalid toolbay.json (${manifestPath}): "api_spec" must be a file path string or JSON object`);
}

function assertPositiveIntField(raw, fieldName, manifestPath) {
  if (!Number.isInteger(raw) || raw <= 0) {
    throw new Error(`Invalid toolbay.json (${manifestPath}): "${fieldName}" must be a positive integer`);
  }
  return raw;
}

function assertStringArrayField(raw, fieldName, manifestPath) {
  if (!Array.isArray(raw)) {
    throw new Error(`Invalid toolbay.json (${manifestPath}): "${fieldName}" must be an array of strings`);
  }
  const out = [];
  for (const item of raw) {
    if (typeof item !== 'string' || !item.trim()) {
      throw new Error(`Invalid toolbay.json (${manifestPath}): "${fieldName}" entries must be non-empty strings`);
    }
    out.push(item.trim());
  }
  return out;
}

async function resolveDeclarativeScript(entry, label, manifestDir, manifestPath) {
  const hasFile = entry.script_file !== undefined;
  const hasInline = entry.script !== undefined;
  if (hasFile && hasInline) {
    throw new Error(
      `Invalid toolbay.json (${manifestPath}): ${label} cannot specify both "script_file" and "script"`
    );
  }
  if (!hasFile && !hasInline) {
    throw new Error(
      `Invalid toolbay.json (${manifestPath}): ${label} requires either "script_file" or "script"`
    );
  }
  if (hasFile) {
    const rel = assertStringField(entry.script_file, `${label}.script_file`, manifestPath).trim();
    if (!rel) {
      throw new Error(`Invalid toolbay.json (${manifestPath}): ${label}.script_file cannot be empty`);
    }
    return fs.readFile(path.resolve(manifestDir, rel), 'utf8');
  }
  const inline = assertStringField(entry.script, `${label}.script`, manifestPath);
  if (!inline.trim()) {
    throw new Error(`Invalid toolbay.json (${manifestPath}): ${label}.script cannot be empty`);
  }
  return inline;
}

async function normalizeFunctionsManifest(raw, manifestDir, manifestPath) {
  if (!Array.isArray(raw)) {
    throw new Error(`Invalid toolbay.json (${manifestPath}): "functions" must be an array`);
  }
  const out = [];
  for (let i = 0; i < raw.length; i++) {
    const entry = raw[i];
    const label = `functions[${i}]`;
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) {
      throw new Error(`Invalid toolbay.json (${manifestPath}): ${label} must be an object`);
    }
    const name = assertStringField(entry.name, `${label}.name`, manifestPath).trim();
    if (!name) {
      throw new Error(`Invalid toolbay.json (${manifestPath}): ${label}.name cannot be empty`);
    }
    const route = assertStringField(entry.route, `${label}.route`, manifestPath).trim();
    if (!route.startsWith('/') || route.length > 128) {
      throw new Error(
        `Invalid toolbay.json (${manifestPath}): ${label}.route must start with "/" and be <= 128 chars`
      );
    }
    const script = await resolveDeclarativeScript(entry, label, manifestDir, manifestPath);
    const item = { name, route, script };
    if (entry.description !== undefined) {
      item.description = assertStringField(entry.description, `${label}.description`, manifestPath);
    }
    if (entry.enabled !== undefined) {
      item.enabled = assertBooleanField(entry.enabled, `${label}.enabled`, manifestPath);
    }
    if (entry.methods !== undefined) {
      const methods = assertStringArrayField(entry.methods, `${label}.methods`, manifestPath).map((m) =>
        m.toUpperCase()
      );
      if (methods.length === 0) {
        throw new Error(`Invalid toolbay.json (${manifestPath}): ${label}.methods cannot be empty`);
      }
      for (const m of methods) {
        if (!VALID_FUNCTION_METHODS.includes(m)) {
          throw new Error(
            `Invalid toolbay.json (${manifestPath}): ${label}.methods contains invalid method "${m}"`
          );
        }
      }
      item.methods = methods;
    }
    if (entry.auth_mode !== undefined) {
      const auth = assertStringField(entry.auth_mode, `${label}.auth_mode`, manifestPath).trim().toLowerCase();
      if (!VALID_FUNCTION_AUTH_MODES.includes(auth)) {
        throw new Error(
          `Invalid toolbay.json (${manifestPath}): ${label}.auth_mode must be one of ${VALID_FUNCTION_AUTH_MODES.join(', ')}`
        );
      }
      item.auth_mode = auth;
    }
    if (entry.allowed_hosts !== undefined) {
      item.allowed_hosts = assertStringArrayField(entry.allowed_hosts, `${label}.allowed_hosts`, manifestPath);
    }
    if (entry.timeout_seconds !== undefined) {
      item.timeout_seconds = assertPositiveIntField(entry.timeout_seconds, `${label}.timeout_seconds`, manifestPath);
    }
    if (entry.memory_limit_mb !== undefined) {
      item.memory_limit_mb = assertPositiveIntField(entry.memory_limit_mb, `${label}.memory_limit_mb`, manifestPath);
    }
    if (entry.max_http_requests !== undefined) {
      item.max_http_requests = assertPositiveIntField(
        entry.max_http_requests,
        `${label}.max_http_requests`,
        manifestPath
      );
    }
    if (entry.rate_limit_rpm !== undefined) {
      item.rate_limit_rpm = assertPositiveIntField(entry.rate_limit_rpm, `${label}.rate_limit_rpm`, manifestPath);
    }
    if (entry.debug_logs !== undefined) {
      item.debug_logs = assertBooleanField(entry.debug_logs, `${label}.debug_logs`, manifestPath);
    }
    out.push(item);
  }
  return out;
}

async function normalizeWorkflowsManifest(raw, manifestDir, manifestPath) {
  if (!Array.isArray(raw)) {
    throw new Error(`Invalid toolbay.json (${manifestPath}): "workflows" must be an array`);
  }
  const out = [];
  for (let i = 0; i < raw.length; i++) {
    const entry = raw[i];
    const label = `workflows[${i}]`;
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) {
      throw new Error(`Invalid toolbay.json (${manifestPath}): ${label} must be an object`);
    }
    const name = assertStringField(entry.name, `${label}.name`, manifestPath).trim();
    if (!name) {
      throw new Error(`Invalid toolbay.json (${manifestPath}): ${label}.name cannot be empty`);
    }
    const script = await resolveDeclarativeScript(entry, label, manifestDir, manifestPath);
    const item = { name, script };
    if (entry.description !== undefined) {
      item.description = assertStringField(entry.description, `${label}.description`, manifestPath);
    }
    if (entry.enabled !== undefined) {
      item.enabled = assertBooleanField(entry.enabled, `${label}.enabled`, manifestPath);
    }
    if (entry.allowed_hosts !== undefined) {
      item.allowed_hosts = assertStringArrayField(entry.allowed_hosts, `${label}.allowed_hosts`, manifestPath);
    }
    if (entry.timeout_seconds !== undefined) {
      item.timeout_seconds = assertPositiveIntField(entry.timeout_seconds, `${label}.timeout_seconds`, manifestPath);
    }
    if (entry.memory_limit_mb !== undefined) {
      item.memory_limit_mb = assertPositiveIntField(entry.memory_limit_mb, `${label}.memory_limit_mb`, manifestPath);
    }
    if (entry.max_http_requests !== undefined) {
      item.max_http_requests = assertPositiveIntField(
        entry.max_http_requests,
        `${label}.max_http_requests`,
        manifestPath
      );
    }
    out.push(item);
  }
  return out;
}

async function findManifestPath(targetPath) {
  const absPath = path.resolve(targetPath);
  const st = await statMaybe(absPath);
  if (!st) return null;

  const candidates = st.isDirectory()
    ? [path.join(absPath, MANIFEST_FILENAME), path.join(path.dirname(absPath), MANIFEST_FILENAME)]
    : [path.join(path.dirname(absPath), MANIFEST_FILENAME)];

  const seen = new Set();
  for (const candidate of candidates) {
    if (seen.has(candidate)) continue;
    seen.add(candidate);
    const cst = await statMaybe(candidate);
    if (cst && cst.isFile()) return candidate;
  }
  return null;
}

/**
 * Loads optional toolbay.json from the target directory (or its parent for built dirs like ./dist)
 * or from the parent directory of an entry file. Returns null when absent.
 */
export async function loadProjectManifest(targetPath) {
  const manifestPath = await findManifestPath(targetPath);
  if (!manifestPath) return null;

  const rawText = await fs.readFile(manifestPath, 'utf8');
  let parsed;
  try {
    parsed = JSON.parse(rawText);
  } catch (err) {
    throw new Error(`Invalid toolbay.json (${manifestPath}): ${err.message}`);
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error(`Invalid toolbay.json (${manifestPath}): root value must be a JSON object`);
  }

  const manifestDir = path.dirname(manifestPath);
  const values = {};

  if (parsed.slug !== undefined) {
    values.slug = assertStringField(parsed.slug, 'slug', manifestPath).trim();
  }
  if (parsed.name !== undefined) {
    values.name = assertStringField(parsed.name, 'name', manifestPath);
  }
  if (parsed.desc !== undefined) {
    values.desc = assertStringField(parsed.desc, 'desc', manifestPath);
  } else if (parsed.description !== undefined) {
    values.desc = assertStringField(parsed.description, 'description', manifestPath);
  }
  if (parsed.category !== undefined) {
    values.category = assertStringField(parsed.category, 'category', manifestPath);
  }
  if (parsed.visibility !== undefined) {
    const vis = assertStringField(parsed.visibility, 'visibility', manifestPath).trim();
    if (vis && vis !== 'public' && vis !== 'private') {
      throw new Error(`Invalid toolbay.json (${manifestPath}): "visibility" must be "public" or "private"`);
    }
    if (vis) values.visibility = vis;
  }
  if (parsed.allow_cdn !== undefined) {
    values.allowCdn = assertBooleanField(parsed.allow_cdn, 'allow_cdn', manifestPath);
  }
  if (parsed.allow_index !== undefined) {
    values.allowIndex = assertBooleanField(parsed.allow_index, 'allow_index', manifestPath);
  }
  if (parsed.table_acl !== undefined) {
    values.tableAcl = normalizeTableAcl(parsed.table_acl, manifestPath);
  }
  if (parsed.kv_readonly !== undefined) {
    values.kvReadOnly = assertBooleanField(parsed.kv_readonly, 'kv_readonly', manifestPath);
  }
  if (parsed.proxy_allow !== undefined) {
    values.proxyAllow = normalizeProxyAllow(parsed.proxy_allow, manifestPath);
  }
  if (parsed.cross_origin_isolated !== undefined) {
    values.crossOriginIsolated = assertBooleanField(
      parsed.cross_origin_isolated,
      'cross_origin_isolated',
      manifestPath
    );
  }
  if (parsed.allow_microphone !== undefined) {
    values.allowMicrophone = assertBooleanField(
      parsed.allow_microphone,
      'allow_microphone',
      manifestPath
    );
  }
  if (parsed.api_spec !== undefined) {
    values.apiSpec = await normalizeApiSpec(parsed.api_spec, manifestDir, manifestPath);
  }
  if (parsed.functions !== undefined) {
    values.functions = await normalizeFunctionsManifest(parsed.functions, manifestDir, manifestPath);
  }
  if (parsed.workflows !== undefined) {
    values.workflows = await normalizeWorkflowsManifest(parsed.workflows, manifestDir, manifestPath);
  }

  return { path: manifestPath, values };
}

async function scanImageAssets(rootDir, currentDir, warnBytes, tips) {
  const entries = await fs.readdir(currentDir, { withFileTypes: true });
  entries.sort((a, b) => a.name.localeCompare(b.name));
  for (const entry of entries) {
    if (IGNORED_NAMES.has(entry.name)) continue;
    const full = path.join(currentDir, entry.name);
    if (entry.isDirectory()) {
      await scanImageAssets(rootDir, full, warnBytes, tips);
    } else if (entry.isFile()) {
      const ext = path.extname(entry.name).toLowerCase();
      if (!IMAGE_EXTENSIONS.has(ext)) continue;
      const st = await statMaybe(full);
      if (!st || st.size <= warnBytes) continue;
      const rel = path.relative(rootDir, full).split(path.sep).join('/');
      tips.push({
        path: rel,
        bytes: st.size,
        suggestion:
          ext === '.webp'
            ? `Image ${rel} is ${formatBytes(st.size)}; resize or compress to <= 150 KB for faster load.`
            : `Image ${rel} is ${formatBytes(st.size)}; convert to WebP (target <= 150 KB) for faster load.`,
      });
    }
  }
}

/**
 * Inspects a directory bundle for oversized image files (> warnBytes) and returns non-blocking tips.
 */
export async function inspectBundleAssets(targetPath, { warnBytes = ASSET_WARN_BYTES } = {}) {
  const absPath = path.resolve(targetPath);
  const st = await statMaybe(absPath);
  if (!st || !st.isDirectory()) return [];

  const tips = [];
  await scanImageAssets(absPath, absPath, warnBytes, tips);
  return tips;
}
