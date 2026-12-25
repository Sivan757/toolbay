import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));

export const BOOLEAN_FLAGS = new Set([
  'version',
  'v',
  'help',
  'h',
  'device',
  'no-browser',
  'json',
  'allow-cdn',
  'mine',
  'clear-passcode',
  'clear-og-image',
  'clear-thumbnail',
  'auto-thumbnail',
  'no-thumbnail',
  'replace',
  'force',
  'force-env',
  'no-pull',
  'volumes',
  'follow',
  'f',
  'dry-run',
  'enable',
  'disable',
  'offline',
  'no-skill',
  'all',
  'mention-all',
  'zip',
  'no-sync',
  'clear-secret',
]);

export const REPEATABLE_FLAGS = new Set([
  'where',
  'table-where',
  'allow-host',
  'secret',
  'del-secret',
  'header',
  'query',
]);

export const VALID_TABLE_ACL_MODES = ['read_write', 'append_only', 'read_only'];
export const VALID_SORT_ORDERS = new Set(['-created', 'created', '-updated', 'updated']);
export const VALID_NOTIFY_CONDITION_KINDS = [
  'always',
  'kv_equals',
  'kv_contains_today_weekday',
  'kv_contains_tomorrow_weekday',
  'row_count_gt',
];
export const VALID_FUNCTION_AUTH_MODES = ['public', 'visitor', 'workspace', 'token'];
export const VALID_FUNCTION_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'];
export const VALID_CONNECTION_PROVIDER_TYPES = [
  'feishu_webhook',
  'generic_webhook',
  'feishu_app_bot',
  'upstream_mcp',
  'llm_provider',
  'external_http',
];
export const VALID_LLM_PROTOCOLS = ['openai_compatible', 'anthropic'];
export const VALID_MCP_AUTH_TYPES = ['none', 'bearer', 'header'];
export const VALID_HTTP_AUTH_TYPES = ['none', 'bearer', 'header', 'basic'];

function setFlag(flags, key, value) {
  if (REPEATABLE_FLAGS.has(key)) {
    if (!Array.isArray(flags[key])) {
      flags[key] = flags[key] !== undefined ? [flags[key]] : [];
    }
    flags[key].push(value);
  } else {
    flags[key] = value;
  }
}

export function parseArgs(argv) {
  const positionals = [];
  const flags = {};
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a.startsWith('--')) {
      const eq = a.indexOf('=');
      if (eq !== -1) {
        setFlag(flags, a.slice(2, eq), a.slice(eq + 1));
      } else {
        const key = a.slice(2);
        const next = argv[i + 1];
        if (key === 'version' && positionals.length > 0 && next !== undefined && /^\d+$/.test(next)) {
          setFlag(flags, key, next);
          i++;
        } else if (BOOLEAN_FLAGS.has(key)) {
          setFlag(flags, key, true);
        } else {
          if (next !== undefined && !next.startsWith('--') && !(next.startsWith('-') && next.length === 2)) {
            setFlag(flags, key, next);
            i++;
          } else {
            setFlag(flags, key, true);
          }
        }
      }
    } else if (a.startsWith('-') && a.length === 2) {
      const key = a.slice(1);
      if (BOOLEAN_FLAGS.has(key)) {
        setFlag(flags, key, true);
      } else {
        const next = argv[i + 1];
        if (next !== undefined && !next.startsWith('--') && !(next.startsWith('-') && next.length === 2)) {
          setFlag(flags, key, next);
          i++;
        } else {
          setFlag(flags, key, true);
        }
      }
    } else {
      positionals.push(a);
    }
  }
  return { positionals, flags };
}

export function parseWhereFlags(raw) {
  if (raw === undefined) return [];
  const items = Array.isArray(raw) ? raw : [raw];
  const out = [];
  for (const item of items) {
    if (typeof item !== 'string' || !item.trim()) {
      throw new Error('--where requires a <key:value> filter');
    }
    for (const part of item.split(',')) {
      const trimmed = part.trim();
      if (!trimmed) continue;
      const colon = trimmed.indexOf(':');
      if (colon <= 0 || colon === trimmed.length - 1) {
        throw new Error(`Invalid --where filter "${trimmed}". Expected <key:value>`);
      }
      out.push(trimmed);
    }
  }
  return out;
}

export function parseTableWhereFlags(raw) {
  if (raw === undefined) return null;
  const items = Array.isArray(raw) ? raw : [raw];
  const out = {};
  for (const item of items) {
    if (typeof item !== 'string' || !item.trim()) {
      throw new Error('--table-where requires <key:value>, <key=value>, or a JSON object');
    }
    const trimmedItem = item.trim();
    if (trimmedItem.startsWith('{')) {
      let parsed;
      try {
        parsed = JSON.parse(trimmedItem);
      } catch (err) {
        throw new Error(`Invalid --table-where JSON: ${err.message}`);
      }
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        throw new Error('--table-where JSON must be an object mapping field names to string values');
      }
      for (const [k, v] of Object.entries(parsed)) {
        const nk = k.trim();
        const nv = String(v ?? '').trim();
        if (!nk || !nv) {
          throw new Error(`Invalid --table-where entry "${k}"`);
        }
        out[nk] = nv;
      }
      continue;
    }
    for (const part of trimmedItem.split(',')) {
      const trimmed = part.trim();
      if (!trimmed) continue;
      const eqIdx = trimmed.indexOf('=');
      const colonIdx = trimmed.indexOf(':');
      const sepIdx = eqIdx > 0 && (colonIdx === -1 || eqIdx < colonIdx) ? eqIdx : colonIdx;
      if (sepIdx <= 0 || sepIdx === trimmed.length - 1) {
        throw new Error(
          `Invalid --table-where filter "${trimmed}". Expected <key:value>, <key=value>, or JSON object`
        );
      }
      const k = trimmed.slice(0, sepIdx).trim();
      const v = trimmed.slice(sepIdx + 1).trim();
      if (!k || !v) {
        throw new Error(
          `Invalid --table-where filter "${trimmed}". Expected <key:value>, <key=value>, or JSON object`
        );
      }
      out[k] = v;
    }
  }
  return Object.keys(out).length > 0 ? out : null;
}

export function validateTableAclFlag(raw) {
  if (typeof raw !== 'string' || !raw.trim()) {
    throw new Error('--table-acl requires a value like table:append_only');
  }
  const trimmed = raw.trim();
  if (trimmed.startsWith('{')) {
    let parsed;
    try {
      parsed = JSON.parse(trimmed);
    } catch (err) {
      throw new Error(`Invalid --table-acl JSON: ${err.message}`);
    }
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error('--table-acl JSON must be an object mapping table names to modes');
    }
    for (const [tbl, mode] of Object.entries(parsed)) {
      if (!tbl || !VALID_TABLE_ACL_MODES.includes(mode)) {
        throw new Error(
          `Invalid table ACL mode "${mode}" for "${tbl}". Must be one of: ${VALID_TABLE_ACL_MODES.join(', ')}`
        );
      }
    }
    return trimmed;
  }
  for (const part of trimmed.split(',')) {
    const entry = part.trim();
    if (!entry) continue;
    const colon = entry.indexOf(':');
    if (colon <= 0 || colon === entry.length - 1) {
      throw new Error(
        `Invalid --table-acl entry "${entry}". Expected <table:mode> where mode is ${VALID_TABLE_ACL_MODES.join('|')}`
      );
    }
    const mode = entry.slice(colon + 1).trim();
    if (!VALID_TABLE_ACL_MODES.includes(mode)) {
      throw new Error(
        `Invalid table ACL mode "${mode}". Must be one of: ${VALID_TABLE_ACL_MODES.join(', ')}`
      );
    }
  }
  return trimmed;
}

export async function parseJSONArg(raw, { requireObject = false, fallbackString = false } = {}) {
  let text = raw;
  if (typeof raw === 'string' && raw.startsWith('@')) {
    const filePath = raw.slice(1);
    if (!filePath) {
      throw new Error('File path after "@" cannot be empty');
    }
    text = await fs.readFile(path.resolve(filePath), 'utf8');
  }
  let parsed;
  try {
    parsed = JSON.parse(text);
  } catch (err) {
    if (fallbackString) {
      return text;
    }
    throw new Error(`Invalid JSON payload: ${err.message}`);
  }
  if (requireObject && (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed))) {
    throw new Error('JSON payload must be an object');
  }
  return parsed;
}

export function requireToken(cfg) {
  if (!cfg.token) {
    throw new Error(`Not logged in. Run: toolbay login --server ${cfg.server}`);
  }
}

export function parseBoolFlag(val, flagName) {
  if (val === true || val === 'true') return true;
  if (val === false || val === 'false') return false;
  throw new Error(`${flagName} must be true or false`);
}

export function parseWaitMsFlag(raw, fallback = 2500) {
  if (raw === undefined) return fallback;
  const n = Number(raw);
  if (!Number.isInteger(n) || n < 0 || n > 30000) {
    throw new Error('--wait must be an integer between 0 and 30000 (ms)');
  }
  return n;
}

export function parseOptionalVersionFlag(flags) {
  if (flags.version === undefined) return 0;
  const n = Number(flags.version);
  if (!Number.isInteger(n) || n <= 0) {
    throw new Error('--version must be a positive integer');
  }
  return n;
}

export function resolveThumbnailPathFlag(flags) {
  const raw = flags.thumbnail !== undefined ? flags.thumbnail : flags.thumb;
  if (raw === undefined) return '';
  if (typeof raw !== 'string' || !raw.trim()) {
    throw new Error('--thumbnail requires a file path');
  }
  return raw;
}

export function outJSON(obj) {
  console.log(JSON.stringify(obj, null, 2));
}

export function formatBytes(bytes) {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '-';
  if (bytes === 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export function parseProxyAllowFlag(raw) {
  if (typeof raw !== 'string' || !raw.trim()) {
    throw new Error('--proxy-allow requires comma-separated patterns (e.g. api.github.com/repos/*) or none');
  }
  const trimmed = raw.trim();
  const lower = trimmed.toLowerCase();
  if (lower === 'none' || lower === 'off' || lower === 'false') {
    return [];
  }
  const list = trimmed
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
  if (list.length === 0) {
    throw new Error('--proxy-allow requires comma-separated patterns or none');
  }
  return list;
}

export function formatBlobOwner(pkg) {
  if (!pkg || typeof pkg !== 'object') return '-';
  if (pkg.owner && typeof pkg.owner === 'object') {
    return pkg.owner.email || pkg.owner.name || pkg.owner.id || '-';
  }
  return pkg.owner_email || pkg.owner_name || pkg.owner || pkg.owner_id || '-';
}

export async function readCliVersion() {
  const pkg = JSON.parse(await fs.readFile(path.resolve(__dirname, '..', 'package.json'), 'utf8'));
  return pkg.version;
}

export function firstStringFlag(raw) {
  if (Array.isArray(raw)) {
    for (let i = raw.length - 1; i >= 0; i--) {
      if (typeof raw[i] === 'string') return raw[i].trim();
    }
    return '';
  }
  return typeof raw === 'string' ? raw.trim() : '';
}

export function splitList(raw) {
  const arr = Array.isArray(raw) ? raw : raw !== undefined && raw !== null && raw !== false ? [raw] : [];
  const out = [];
  for (const item of arr) {
    if (typeof item !== 'string') continue;
    for (const part of item.split(',')) {
      const s = part.trim();
      if (s) out.push(s);
    }
  }
  return out;
}

export function parseSecretsFlags(raw) {
  const arr = Array.isArray(raw) ? raw : raw ? [raw] : [];
  const out = {};
  for (const item of arr) {
    const str = String(item);
    const idx = str.indexOf('=');
    if (idx <= 0) {
      throw new Error(`Invalid --secret "${str}". Expected KEY=VALUE.`);
    }
    const key = str.slice(0, idx).trim();
    if (!key) {
      throw new Error(`Invalid --secret "${str}". Expected KEY=VALUE.`);
    }
    out[key] = str.slice(idx + 1);
  }
  return out;
}

export function parseKeyValueFlags(raw, flagName = '--query') {
  const arr = Array.isArray(raw) ? raw : raw ? [raw] : [];
  const out = {};
  for (const item of arr) {
    const str = String(item).trim();
    if (!str) continue;
    if (str.startsWith('{')) {
      let parsed;
      try {
        parsed = JSON.parse(str);
      } catch (err) {
        throw new Error(`Invalid ${flagName} JSON: ${err.message}`);
      }
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        throw new Error(`${flagName} JSON must be an object`);
      }
      for (const [k, v] of Object.entries(parsed)) {
        const nk = k.trim();
        if (!nk) throw new Error(`Invalid ${flagName} key`);
        out[nk] = String(v ?? '');
      }
      continue;
    }
    const eq = str.indexOf('=');
    if (eq <= 0) {
      throw new Error(`Invalid ${flagName} "${str}". Expected KEY=VALUE.`);
    }
    const k = str.slice(0, eq).trim();
    if (!k) throw new Error(`Invalid ${flagName} "${str}". Expected KEY=VALUE.`);
    out[k] = str.slice(eq + 1);
  }
  return out;
}

export function parseHeaderFlags(raw, flagName = '--header') {
  const arr = Array.isArray(raw) ? raw : raw ? [raw] : [];
  const out = {};
  for (const item of arr) {
    const str = String(item).trim();
    if (!str) continue;
    if (str.startsWith('{')) {
      let parsed;
      try {
        parsed = JSON.parse(str);
      } catch (err) {
        throw new Error(`Invalid ${flagName} JSON: ${err.message}`);
      }
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        throw new Error(`${flagName} JSON must be an object`);
      }
      for (const [k, v] of Object.entries(parsed)) {
        const nk = k.trim();
        if (!nk) throw new Error(`Invalid ${flagName} key`);
        out[nk] = String(v ?? '');
      }
      continue;
    }
    const colon = str.indexOf(':');
    const eq = str.indexOf('=');
    const sep = colon > 0 && (eq === -1 || colon < eq) ? colon : eq;
    if (sep <= 0) {
      throw new Error(`Invalid ${flagName} "${str}". Expected "Header-Name: value" or "Header-Name=value".`);
    }
    const k = str.slice(0, sep).trim();
    if (!k) {
      throw new Error(`Invalid ${flagName} "${str}". Expected "Header-Name: value".`);
    }
    out[k] = str.slice(sep + 1).trim();
  }
  return out;
}

export async function readScriptArg(flags) {
  if (typeof flags.code === 'string') {
    return flags.code;
  }
  if (typeof flags.script === 'string' && flags.script.trim()) {
    if (flags.script.trim() === '-') {
      const chunks = [];
      for await (const chunk of process.stdin) chunks.push(chunk);
      return Buffer.concat(chunks).toString('utf8');
    }
    return fs.readFile(path.resolve(flags.script), 'utf8');
  }
  return undefined;
}

export function parsePositiveIntFlag(raw, flagName, { min = 1, max = Number.MAX_SAFE_INTEGER } = {}) {
  if (raw === true || raw === '') {
    throw new Error(`${flagName} requires an integer value`);
  }
  const n = Number(raw);
  if (!Number.isInteger(n) || n < min || n > max) {
    const range = max < Number.MAX_SAFE_INTEGER ? ` between ${min} and ${max}` : ` >= ${min}`;
    throw new Error(`${flagName} must be an integer${range}`);
  }
  return n;
}
