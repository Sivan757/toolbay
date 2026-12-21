import fs from 'node:fs/promises';
import path from 'node:path';
import { formatBytes, parseProxyAllowFlag, validateTableAclFlag } from './args.mjs';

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
  if (parsed.api_spec !== undefined) {
    values.apiSpec = await normalizeApiSpec(parsed.api_spec, manifestDir, manifestPath);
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
