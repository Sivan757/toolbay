#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildToolURL, ToolBayClient } from '../src/api.mjs';
import { clearConfig, loadConfig, normalizeServerURL, saveConfig } from '../src/config.mjs';
import { loginWithDevice, loginWithPKCE } from '../src/oauth.mjs';
import {
  compareSemver,
  installSkill,
  readSkillContent,
  readSkillManifest,
  SKILL_SENTINEL,
} from '../src/skill.mjs';
import { runStackAction, VALID_STACK_ACTIONS } from '../src/stack.mjs';
import { captureURLThumbnail } from '../src/thumbnail.mjs';
import { extractZipToDirectory } from '../src/zip.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));

const BOOLEAN_FLAGS = new Set([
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
]);

const REPEATABLE_FLAGS = new Set(['where', 'table-where']);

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

function parseArgs(argv) {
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

function printHelp() {
  console.log(`ToolBay CLI

Usage:
  toolbay login [--server <url>] [--device] [--no-browser]
  toolbay logout
  toolbay whoami [--json]

  toolbay deploy <file-or-dir> --slug <slug> [--workspace <ws-slug>] [--name <title>]
                 [--desc <text>] [--category <cat>] [--changelog <text>]
                 [--visibility public|private] [--passcode <code>] [--allow-cdn]
                 [--allow-index true|false] [--table-acl <table:mode,...>]
                 [--kv-readonly true|false] [--proxy-allow <pattern|none>]
                 [--og-image <file>] [--thumbnail <file> | --auto-thumbnail | --no-thumbnail]
                 [--chrome <path>] [--wait <ms>] [--api-spec <file>] [--json]
  toolbay ls [--mine] [--workspace <ws-slug>] [--json]
  toolbay pull <slug> [-o <dir-or-file>] [--version <n>] [--zip] [--force] [--json]
  toolbay versions <slug> [--json]
  toolbay rollback <slug> <version> [--json]
  toolbay share <slug> [--visibility public|private] [--workspace <ws-id>]
                [--passcode <code>] [--clear-passcode] [--readonly true|false]
                [--kv-readonly true|false] [--allow-remix true|false]
                [--allow-index true|false] [--proxy-allow <patterns|none>]
                [--og-image <file>] [--clear-og-image]
                [--thumbnail <file>] [--clear-thumbnail] [--json]
  toolbay thumbnail set <slug> <file> [--version <n>] [--json]
  toolbay thumbnail capture <slug> [--version <n>] [--wait <ms>] [--chrome <path>] [--json]
  toolbay thumbnail rm <slug> [--version <n>] [--json]
  toolbay lifecycle <slug> --status active|archived|sunsetting|offline
                    [--days 7] [--notice "..."] [--redirect "https://..."]
                    [--allow-remix true|false] [--json]
  toolbay remix <source-slug> --slug <new-slug> [--name "..."] [--visibility private|public] [--json]
  toolbay rm <slug> [--force] [--json]

  toolbay stats <slug> [--days 7|30] [--event <name>] [--group-by <k1,k2>] [--limit <n>] [--json]
  toolbay feedback <slug> [--version <n>] [--status open|resolved|all] [--json]
  toolbay feedback resolve <slug> <id> [--json]
  toolbay feedback reopen <slug> <id> [--json]

  toolbay table acl <slug> [--json]
  toolbay table acl <slug> <table> <read_write|append_only|read_only> [--json]

  toolbay data summary <slug> [--json]
  toolbay data query <slug> <table> [--where <k:v>] [--q <search>]
                     [--sort <-created|created|-updated|updated>]
                     [--limit <n>] [--offset <n>] [--json]
  toolbay data add <slug> <table> <json|@file.json> [--json]
  toolbay data update <slug> <table> <id> <json|@file.json> [--replace]
                      [--expect <json|@file.json>] [--expected-updated <ts>] [--json]
  toolbay data rm <slug> <table> <id> [--json]
  toolbay data export <slug> <table> [--format csv|json] [-o <file>]
  toolbay kv get|set|del <slug> <key> [value|@file.json] [--json]

  toolbay api spec get <slug> [--json]
  toolbay api spec set <slug> <file> [--json]
  toolbay api spec rm <slug> [--json]
  toolbay api openapi <slug> [--json]
  toolbay api actions <slug> [--json]
  toolbay api call <slug> <action> [--params <json|@file>] [--json]
  toolbay api mcp <slug> [--json]

  toolbay webhook ls <slug> [--json]
  toolbay webhook add <slug> --url <url> [--events <e1,e2>] [--description <text>] [--json]
  toolbay webhook toggle <slug> <id> (--enable|--disable|--enabled true|false) [--json]
  toolbay webhook test <slug> <id> [--json]
  toolbay webhook rm <slug> <id> [--json]

  toolbay ws|workspaces ls [--all] [--json]
  toolbay ws|workspaces create --slug <slug> --name <name> [--desc <text>] [--json]
  toolbay ws|workspaces show <ws-slug> [--json]
  toolbay ws|workspaces update <ws-slug> [--name <name>] [--desc <text>] [--json]
  toolbay ws|workspaces rm <ws-slug> [--json]
  toolbay ws|workspaces members <ws-slug> [--json]
  toolbay ws|workspaces member add <ws-slug> (--email <email>|--user-id <id>) --role <owner|admin|developer|viewer> [--json]
  toolbay ws|workspaces member role <ws-slug> <user-id> --role <owner|admin|developer|viewer> [--json]
  toolbay ws|workspaces member rm <ws-slug> <user-id> [--json]

  toolbay conn|connections ls [--scope user|workspace|platform] [--workspace <ws-id>] [--json]
  toolbay conn|connections add --name <name> --type <feishu_webhook|generic_webhook>
                               --scope <user|workspace|platform> [--workspace <ws-id>]
                               --url <url> [--secret <secret>] [--desc <text>] [--disable] [--json]
  toolbay conn|connections toggle <id> (--enable|--disable|--enabled true|false) [--json]
  toolbay conn|connections test <id> [--json]
  toolbay conn|connections rm <id> [--json]

  toolbay notify ls <slug> [--json]
  toolbay notify add <slug> --name <name> --conn <conn-id>
                     (--cron "<5-field>" [--tz Asia/Shanghai] | --events <e1,e2>)
                     [--format card|text|markdown] --title <title> --body <body>
                     [--link <url>] [--link-text <label>] [--mention-all]
                     [--kv-keys <k1,k2>] [--table <name>] [--table-where <k:v|json>] [--table-limit <n>]
                     [--condition <json|@file>] [--desc <text>] [--disable] [--json]
                     # conditions: always | kv_equals | kv_contains_today_weekday | kv_contains_tomorrow_weekday | row_count_gt
                     # date placeholders: {{now.date}}, {{now.weekday}}, {{tomorrow.date}}, {{tomorrow.weekday}} (also in --table-where)
  toolbay notify toggle <slug> <rule-id> (--enable|--disable|--enabled true|false) [--json]
  toolbay notify test <slug> <rule-id> [--json]
  toolbay notify logs <slug> [--rule <rule-id>] [--limit <n>] [--json]
  toolbay notify rm <slug> <rule-id> [--json]

  toolbay token ls [--json]
  toolbay token create [--name "..."] [--slug <slug>] [--scope <s1,s2>] [--json]
  toolbay token revoke <id> [--json]

  toolbay blobs ls <slug> [--json]
  toolbay blobs rm <slug> <packageId> <version> [--json]

  toolbay admin status [--json]
  toolbay admin gc [--min-age-minutes <n>] [--json]
  toolbay admin backup [-o, --output <file>] [--json]
  toolbay admin oidc ls [--json]
  toolbay admin oidc test <id> [--json]
  toolbay admin oidc rm <id> [--json]

  toolbay stack <up|init|status|logs|stop|restart|upgrade|down>
                [--dir ./toolbay-stack] [--mode stack|standalone]
                [--port 6080] [--sandbox-port 6081] [--pb-port 8090]
                [--email <email>] [--password <pass>]
                [--toolbay-image <img>] [--pb-image <img>]
                [--force-env] [--no-pull] [--volumes] [-f|--follow] [--dry-run] [--json]

  toolbay sdk
  toolbay skill install [--agent all|claude|cursor|codex|antigravity] [--target <dir>] [--offline] [--json]
  toolbay skill show [topic] [--offline]
  toolbay skill list [--offline] [--json]
  toolbay upgrade [--server <url>] [--dry-run] [--no-skill] [--json]
`);
}

function printStackHelp() {
  console.log(`ToolBay Stack (Self-Hosted Docker Compose Orchestrator)

Usage:
  toolbay stack up [options]       Initialize .env + docker-compose.yml, pull & start services
  toolbay stack init [options]     Generate .env + docker-compose.yml without starting Docker
  toolbay stack status [options]   Inspect container state and health endpoints
  toolbay stack logs [options]     Tail compose service logs (-f/--follow, --tail <n>)
  toolbay stack stop [options]     Stop running stack containers
  toolbay stack restart [options]  Restart stack containers
  toolbay stack upgrade [options]  Pull latest images, recreate containers, and wait for health
  toolbay stack down [options]     Stop and remove stack containers (add --volumes to wipe data)

Options:
  --dir <path>             Target stack directory (default: ./toolbay-stack)
  --mode <mode>            stack (PocketBase + ToolBay, default) | standalone (ToolBay only)
  --port <n>               Studio / API port (default: 6080)
  --sandbox-port <n>       Isolated sandbox port (default: 6081)
  --pb-port <n>            PocketBase port in stack mode (default: 8090)
  --email <email>          Initial admin email (default: admin@toolbay.local)
  --password <pass>        Initial admin password (auto-generated if omitted)
  --toolbay-image <image>  Custom ToolBay image (default: ghcr.io/sivan757/toolbay:latest)
  --pb-image <image>       Custom PocketBase image (default: ghcr.io/muchobien/pocketbase:latest)
  --force-env              Regenerate .env even if it already exists
  --no-pull                Skip docker compose pull during "up"
  --volumes                Remove named volumes during "down"
  -f, --follow             Follow log output during "logs"
  --tail <n>               Number of lines to show from the end of logs (default: 100)
  --dry-run                Write .env and docker-compose.yml without invoking Docker
  --json                   Output structured JSON
`);
}

function printSDKGuide() {
  console.log(`window.ToolBay SDK (auto-injected into hosted HTML pages):

  ToolBay.info()                                             -> { slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview, apiBase, lifecycle }
    lifecycle: { status, sunsetAt, notice, redirectUrl, allowRemix, backupUrl }
    Backup export (archived/sunsetting): GET /_data/{slug}/backup (also ToolBay.info().lifecycle.backupUrl)
  await ToolBay.kv.get(key)                                  -> any | null
  await ToolBay.kv.set(key, value)                           -> value
  await ToolBay.kv.del(key)                                  -> { deleted: true }
  await ToolBay.kv.list()                                    -> [{ id, key, value, updated_by, updated }]
  await ToolBay.table(name).list(limit?)                     -> [{ id, table_name, data, created, updated }]
  await ToolBay.table(name).add(rowObj)                      -> { id, ... }
  await ToolBay.table(name).update(id, patch)                -> { id, ... }
  await ToolBay.table(name).remove(id)                       -> { deleted: true }
  ToolBay.table(name).exportUrl('csv'|'json')                -> URL string
  ToolBay.track(event, props?)                               -> send custom analytics event (with optional props)
  await ToolBay.feedback({ kind, rating, content, contact }) -> kind: 'bug'|'idea'|'praise'|'other'

  await ToolBay.auth.getUser()                               -> { id, name, handle, avatar } | null
  ToolBay.auth.login(redirectPath?)                          -> redirect / start ToolBay login flow (supports OIDC/Feishu SSO)
  await ToolBay.auth.logout()                                -> clear sandbox auth session

  await ToolBay.blobs.upload(packageId, version, file)       -> upload owner-bound immutable .zip/.tar.gz/.tgz release
  await ToolBay.blobs.versions(packageId)                    -> public manifest (GET /_blobs/{slug}/{pkg}/versions.json)
  await ToolBay.blobs.list()                                 -> list hosted packages and releases for this tool
  await ToolBay.blobs.remove(packageId, version)             -> delete release (owner-authenticated)

  await ToolBay.proxy.githubRepo(owner, repo)                -> safe cached GitHub repo info (GET /_proxy/github/repos/{owner}/{repo}; requires --proxy-allow)

  ToolBay.pwa.isStandalone()                                 -> true when launched as an installed PWA
  ToolBay.pwa.canInstall()                                   -> true when browser install prompt is available
  await ToolBay.pwa.promptInstall()                          -> trigger install prompt -> { outcome: 'accepted'|'dismissed'|'unavailable' }
  ToolBay.pwa.onInstallable(cb)                              -> subscribe to install readiness; returns unsubscribe fn
`);
}

const VALID_TABLE_ACL_MODES = ['read_write', 'append_only', 'read_only'];
const VALID_SORT_ORDERS = new Set(['-created', 'created', '-updated', 'updated']);
const VALID_NOTIFY_CONDITION_KINDS = [
  'always',
  'kv_equals',
  'kv_contains_today_weekday',
  'kv_contains_tomorrow_weekday',
  'row_count_gt',
];

function parseWhereFlags(raw) {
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

function parseTableWhereFlags(raw) {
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

function validateTableAclFlag(raw) {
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

async function parseJSONArg(raw, { requireObject = false, fallbackString = false } = {}) {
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

function requireToken(cfg) {
  if (!cfg.token) {
    throw new Error(`Not logged in. Run: toolbay login --server ${cfg.server}`);
  }
}

function parseBoolFlag(val, flagName) {
  if (val === true || val === 'true') return true;
  if (val === false || val === 'false') return false;
  throw new Error(`${flagName} must be true or false`);
}

function parseWaitMsFlag(raw, fallback = 2500) {
  if (raw === undefined) return fallback;
  const n = Number(raw);
  if (!Number.isInteger(n) || n < 0 || n > 30000) {
    throw new Error('--wait must be an integer between 0 and 30000 (ms)');
  }
  return n;
}

function parseOptionalVersionFlag(flags) {
  if (flags.version === undefined) return 0;
  const n = Number(flags.version);
  if (!Number.isInteger(n) || n <= 0) {
    throw new Error('--version must be a positive integer');
  }
  return n;
}

function resolveThumbnailPathFlag(flags) {
  const raw = flags.thumbnail !== undefined ? flags.thumbnail : flags.thumb;
  if (raw === undefined) return '';
  if (typeof raw !== 'string' || !raw.trim()) {
    throw new Error('--thumbnail requires a file path');
  }
  return raw;
}

function outJSON(obj) {
  console.log(JSON.stringify(obj, null, 2));
}

function formatBytes(bytes) {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '-';
  if (bytes === 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function parseProxyAllowFlag(raw) {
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

function formatBlobOwner(pkg) {
  if (!pkg || typeof pkg !== 'object') return '-';
  if (pkg.owner && typeof pkg.owner === 'object') {
    return pkg.owner.email || pkg.owner.name || pkg.owner.id || '-';
  }
  return pkg.owner_email || pkg.owner_name || pkg.owner || pkg.owner_id || '-';
}

async function readCliVersion() {
  const pkg = JSON.parse(await fs.readFile(path.resolve(__dirname, '..', 'package.json'), 'utf8'));
  return pkg.version;
}

async function main() {
  const { positionals, flags } = parseArgs(process.argv.slice(2));
  const cmd = positionals[0];
  if (!cmd && (flags.version || flags.v)) {
    console.log(await readCliVersion());
    return;
  }
  if (!cmd || flags.help || flags.h) {
    if (cmd === 'stack') {
      printStackHelp();
    } else {
      printHelp();
    }
    return;
  }

  const cfg = await loadConfig();
  const server = normalizeServerURL(flags.server || cfg.server);

  switch (cmd) {
    case 'login': {
      const openBrowser = !flags['no-browser'];
      const result = flags.device
        ? await loginWithDevice({ server, openBrowser })
        : await loginWithPKCE({ server, openBrowser });
      const savedPath = await saveConfig({ server, token: result.token, user: result.user });
      if (flags.json) {
        outJSON({ server, user: result.user, configPath: savedPath });
      } else {
        const who = result.user ? `${result.user.name || result.user.email} (${result.user.email})` : 'authenticated';
        console.log(`登录成功：${who}`);
        console.log(`服务地址：${server}`);
        console.log(`凭证已保存：${savedPath}`);
      }
      return;
    }

    case 'logout': {
      const removed = await clearConfig();
      console.log(`已退出登录并清理配置：${removed}`);
      return;
    }

    case 'whoami': {
      requireToken(cfg);
      const client = new ToolBayClient(server, cfg.token);
      const [me, health, cliVersion] = await Promise.all([
        client.me(),
        client.health().catch(() => null),
        readCliVersion(),
      ]);
      const serverVersion = health?.version || '';
      const updateAvailable = compareSemver(serverVersion, cliVersion) > 0;
      if (flags.json) {
        outJSON({
          server,
          ...me,
          cli_version: cliVersion,
          ...(serverVersion ? { server_version: serverVersion } : {}),
          update_available: updateAvailable,
        });
      } else {
        console.log(`${me.user.name} <${me.user.email || '-'}> [${me.user.role}] @ ${server}`);
        if (Array.isArray(me.workspaces) && me.workspaces.length > 0) {
          const wsSummary = me.workspaces
            .map((w) => `${w.slug}(${w.my_role || w.kind || 'member'})`)
            .join(', ');
          console.log(`工作空间：${wsSummary}`);
        }
        if (me.quota) {
          if (me.quota.is_unlimited) {
            console.log(`配额：不限（管理员 · 当前已有 ${me.quota.used_tools} 个应用）`);
          } else {
            const maxT = me.quota.max_tools > 0 ? me.quota.max_tools : '不限';
            const maxV = me.quota.max_versions > 0 ? me.quota.max_versions : '不限';
            console.log(`配额：已用 ${me.quota.used_tools} / ${maxT} 个应用，单应用保留最新 ${maxV} 版`);
          }
        }
        if (serverVersion) {
          console.log(`CLI：v${cliVersion} · Server：${serverVersion}`);
        } else {
          console.log(`CLI：v${cliVersion}`);
        }
        if (updateAvailable) {
          console.log(`提示：服务端版本（${serverVersion}）高于本地 CLI（v${cliVersion}），可运行 toolbay upgrade 同步升级。`);
        }
      }
      return;
    }

    case 'deploy': {
      requireToken(cfg);
      const targetPath = positionals[1];
      if (!targetPath) throw new Error('Usage: toolbay deploy <file-or-dir> --slug <slug>');
      if (!flags.slug || typeof flags.slug !== 'string') {
        throw new Error('--slug is required (lowercase letters, digits, hyphens)');
      }
      if (flags.passcode !== undefined) {
        if (typeof flags.passcode !== 'string' || flags.passcode.length < 4 || flags.passcode.length > 32) {
          throw new Error('--passcode must be 4-32 characters');
        }
      }
      const client = new ToolBayClient(server, cfg.token);
      const deployOpts = {
        slug: flags.slug,
        name: typeof flags.name === 'string' ? flags.name : '',
        desc: typeof flags.desc === 'string' ? flags.desc : '',
        category: typeof flags.category === 'string' ? flags.category : '',
        changelog: typeof flags.changelog === 'string' ? flags.changelog : '',
        visibility: typeof flags.visibility === 'string' ? flags.visibility : '',
        allowCdn: Boolean(flags['allow-cdn']),
      };
      if (flags.workspace !== undefined) {
        if (typeof flags.workspace !== 'string' || !flags.workspace.trim()) {
          throw new Error('--workspace requires a workspace slug');
        }
        deployOpts.workspace = flags.workspace.trim();
      }
      if (flags['workspace-id'] !== undefined) {
        if (typeof flags['workspace-id'] !== 'string' || !flags['workspace-id'].trim()) {
          throw new Error('--workspace-id requires a workspace ID');
        }
        deployOpts.workspaceId = flags['workspace-id'].trim();
      }
      if (typeof flags.passcode === 'string') {
        deployOpts.passcode = flags.passcode;
      }
      if (flags['allow-index'] !== undefined) {
        deployOpts.allowIndex = parseBoolFlag(flags['allow-index'], '--allow-index');
      }
      if (flags['table-acl'] !== undefined) {
        deployOpts.tableAcl = validateTableAclFlag(flags['table-acl']);
      }
      if (flags['kv-readonly'] !== undefined) {
        deployOpts.kvReadOnly = parseBoolFlag(flags['kv-readonly'], '--kv-readonly');
      }
      if (flags['proxy-allow'] !== undefined) {
        if (typeof flags['proxy-allow'] !== 'string' || !flags['proxy-allow'].trim()) {
          throw new Error('--proxy-allow requires a pattern (e.g. api.github.com/repos/*) or none');
        }
        deployOpts.proxyAllow = flags['proxy-allow'].trim();
      }
      if (flags['og-image'] !== undefined) {
        if (typeof flags['og-image'] !== 'string' || !flags['og-image'].trim()) {
          throw new Error('--og-image requires a file path');
        }
        deployOpts.ogImage = flags['og-image'];
      }
      const thumbPath = resolveThumbnailPathFlag(flags);
      if (thumbPath && (flags['no-thumbnail'] || flags['auto-thumbnail'])) {
        throw new Error('Cannot combine --thumbnail with --no-thumbnail or --auto-thumbnail');
      }
      if (flags['no-thumbnail'] && flags['auto-thumbnail']) {
        throw new Error('Cannot combine --no-thumbnail and --auto-thumbnail');
      }
      if (thumbPath) {
        deployOpts.thumbnail = thumbPath;
      }
      const waitMs = parseWaitMsFlag(flags.wait, 2500);
      if (flags['api-spec'] !== undefined) {
        if (typeof flags['api-spec'] !== 'string' || !flags['api-spec'].trim()) {
          throw new Error('--api-spec requires a JSON file path');
        }
        const specRaw = await fs.readFile(path.resolve(flags['api-spec']), 'utf8');
        try {
          JSON.parse(specRaw);
        } catch (err) {
          throw new Error(`Invalid --api-spec JSON (${flags['api-spec']}): ${err.message}`);
        }
        deployOpts.apiSpec = specRaw;
      }
      const [pubCfg, deployed] = await Promise.all([
        client.getPublicConfig().catch(() => null),
        client.deploy(targetPath, deployOpts),
      ]);
      const sandboxURL = buildToolURL(pubCfg, deployed.tool, 0, server);
      const pinnedURL = buildToolURL(pubCfg, deployed.version || deployed.tool, deployed.version.version, server);

      let thumbnailCaptured;
      let thumbnailWarning = '';
      const hasPasscode = Boolean(deployed.tool?.has_passcode) || flags.passcode !== undefined;
      const shouldAutoCapture =
        !thumbPath &&
        !flags['no-thumbnail'] &&
        !hasPasscode &&
        (Boolean(flags['auto-thumbnail']) ||
          (!process.env.CI && process.env.TOOLBAY_NO_AUTO_THUMBNAIL !== '1'));

      if (shouldAutoCapture) {
        const cap = await captureURLThumbnail(sandboxURL, {
          chromePath: typeof flags.chrome === 'string' ? flags.chrome : '',
          waitMs,
        });
        if (cap.ok) {
          try {
            const up = await client.uploadThumbnail(
              deployed.tool.slug,
              { buffer: cap.buffer, filename: cap.filename, mime: cap.mime },
              { version: deployed.version.version }
            );
            if (up?.tool) {
              deployed.tool = up.tool;
            }
            thumbnailCaptured = true;
          } catch (upErr) {
            thumbnailCaptured = false;
            thumbnailWarning = upErr instanceof Error ? upErr.message : String(upErr);
          }
        } else {
          thumbnailCaptured = false;
          if (flags['auto-thumbnail'] || cap.reason !== 'no_chrome') {
            thumbnailWarning = cap.message;
          }
        }
      }

      if (flags.json) {
        const jsonOut = { ...deployed, sandbox_url: sandboxURL, pinned_url: pinnedURL };
        if (thumbnailCaptured !== undefined) {
          jsonOut.thumbnail_captured = thumbnailCaptured;
          if (thumbnailWarning) {
            jsonOut.thumbnail_warning = thumbnailWarning;
          }
        }
        outJSON(jsonOut);
      } else {
        console.log(`发布成功：${deployed.tool.name} (${deployed.tool.slug} v${deployed.version.version})`);
        console.log(`访问地址：${sandboxURL}`);
        console.log(`固定版本：${pinnedURL}`);
        if (thumbPath) {
          console.log(`卡片缩略图：已上传并缓存 (${path.basename(thumbPath)})`);
        } else if (thumbnailCaptured === true) {
          console.log('卡片缩略图：已自动截取并缓存');
        } else if (thumbnailWarning) {
          console.log(`卡片缩略图：跳过自动截图（${thumbnailWarning}）`);
        }
      }
      return;
    }

    case 'ls': {
      requireToken(cfg);
      const client = new ToolBayClient(server, cfg.token);
      const scope = flags.mine ? 'mine' : 'all';
      if (flags.workspace === true) {
        throw new Error('--workspace requires a workspace ID or slug');
      }
      const workspace = typeof flags.workspace === 'string' ? flags.workspace.trim() : '';
      const [pubCfg, res] = await Promise.all([
        client.getPublicConfig().catch(() => null),
        client.listTools(scope, workspace),
      ]);
      if (flags.json) {
        outJSON(res);
        return;
      }
      for (const t of res.items || []) {
        const url = buildToolURL(pubCfg, t, 0, server);
        const wsBadge = t.workspace_slug ? ` @${t.workspace_slug}` : '';
        const statusBadge =
          t.lifecycle_status && t.lifecycle_status !== 'active' ? ` [${t.lifecycle_status}]` : '';
        console.log(
          `${t.slug.padEnd(20)} v${String(t.active_version).padEnd(3)} ${t.name}${wsBadge}${statusBadge}  ->  ${url}`
        );
      }
      return;
    }

    case 'versions': {
      requireToken(cfg);
      const slug = positionals[1];
      if (!slug) throw new Error('Usage: toolbay versions <slug>');
      const client = new ToolBayClient(server, cfg.token);
      const res = await client.getTool(slug);
      if (flags.json) {
        outJSON(res);
        return;
      }
      for (const v of res.versions || []) {
        console.log(`v${v.version}${v.is_active ? ' *' : ''}  ${v.created}  ${v.changelog || ''}`);
      }
      return;
    }

    case 'rollback': {
      requireToken(cfg);
      const slug = positionals[1];
      const ver = Number(positionals[2]);
      if (!slug || !Number.isInteger(ver) || ver <= 0) {
        throw new Error('Usage: toolbay rollback <slug> <version>');
      }
      const client = new ToolBayClient(server, cfg.token);
      const res = await client.activateVersion(slug, ver);
      if (flags.json) {
        outJSON(res);
      } else {
        console.log(`已将 ${slug} 线上版本切换为 v${res.tool.active_version}`);
      }
      return;
    }

    case 'pull': {
      requireToken(cfg);
      const slug = positionals[1];
      if (!slug) {
        throw new Error('Usage: toolbay pull <slug> [-o <dir-or-file>] [--version <n>] [--zip] [--force] [--json]');
      }
      if (flags.version === true) {
        throw new Error('--version requires a positive integer');
      }
      let version = 0;
      if (flags.version !== undefined) {
        version = Number(flags.version);
        if (!Number.isInteger(version) || version <= 0) {
          throw new Error('--version must be a positive integer');
        }
      }
      if (flags.o === true || flags.output === true) {
        throw new Error('-o / --output requires a path');
      }
      const outArg =
        typeof flags.output === 'string' && flags.output.trim()
          ? flags.output.trim()
          : typeof flags.o === 'string' && flags.o.trim()
            ? flags.o.trim()
            : '';
      const force = Boolean(flags.force);
      const wantZip = Boolean(flags.zip) || outArg.toLowerCase().endsWith('.zip');

      const client = new ToolBayClient(server, cfg.token);
      const bundle = await client.pullBundle(slug, {
        version,
        format: wantZip ? 'zip' : 'auto',
      });

      const statMaybe = async (p) => {
        try {
          return await fs.stat(p);
        } catch (err) {
          if (err && err.code === 'ENOENT') return null;
          throw err;
        }
      };

      const assertWritableFile = async (filePath) => {
        const st = await statMaybe(filePath);
        if (!st) return;
        if (st.isDirectory()) {
          throw new Error(`Target path is a directory: ${filePath}`);
        }
        if (!force) {
          throw new Error(`Target file already exists: ${filePath} (pass --force to overwrite)`);
        }
      };

      const assertWritableDir = async (dirPath) => {
        const st = await statMaybe(dirPath);
        if (!st) return;
        if (!st.isDirectory()) {
          throw new Error(`Target path exists and is not a directory: ${dirPath}`);
        }
        if (!force) {
          const entries = await fs.readdir(dirPath);
          if (entries.length > 0) {
            throw new Error(`Target directory is not empty: ${dirPath} (pass --force to overwrite)`);
          }
        }
      };

      let mode = 'dir';
      let outputPath = '';
      let writtenFiles = [];

      if (wantZip) {
        mode = 'zip';
        if (outArg) {
          const resolved = path.resolve(outArg);
          const st = await statMaybe(resolved);
          outputPath = st && st.isDirectory() ? path.join(resolved, bundle.filename) : resolved;
        } else {
          outputPath = path.resolve(process.cwd(), bundle.filename);
        }
        await assertWritableFile(outputPath);
        await fs.mkdir(path.dirname(outputPath), { recursive: true });
        await fs.writeFile(outputPath, bundle.data);
        writtenFiles = [path.basename(outputPath)];
      } else if (!bundle.isZip) {
        const entryName = path.basename(bundle.entryFile || 'index.html') || 'index.html';
        const resolvedOut = outArg ? path.resolve(outArg) : '';
        const outStat = resolvedOut ? await statMaybe(resolvedOut) : null;
        const asFile =
          Boolean(resolvedOut) &&
          (/\.(html?|xhtml)$/i.test(resolvedOut) || Boolean(outStat && outStat.isFile()));
        if (asFile) {
          mode = 'file';
          outputPath = resolvedOut;
          await assertWritableFile(outputPath);
          await fs.mkdir(path.dirname(outputPath), { recursive: true });
          await fs.writeFile(outputPath, bundle.data);
          writtenFiles = [path.basename(outputPath)];
        } else {
          mode = 'dir';
          outputPath = resolvedOut || path.resolve(process.cwd(), slug);
          await assertWritableDir(outputPath);
          const entryDest = path.join(outputPath, entryName);
          await assertWritableFile(entryDest);
          await fs.mkdir(outputPath, { recursive: true });
          await fs.writeFile(entryDest, bundle.data);
          writtenFiles = [entryName];
        }
      } else {
        mode = 'dir';
        outputPath = outArg ? path.resolve(outArg) : path.resolve(process.cwd(), slug);
        await assertWritableDir(outputPath);
        writtenFiles = await extractZipToDirectory(bundle.data, outputPath);
      }

      if (flags.json) {
        outJSON({
          slug,
          version: bundle.version,
          source_type: bundle.sourceType,
          entry_file: bundle.entryFile,
          bundle_hash: bundle.bundleHash,
          mode,
          output: outputPath,
          file_count: writtenFiles.length,
          bytes: bundle.data.length,
          files: writtenFiles,
        });
      } else {
        const redeploySrc =
          mode === 'dir' && bundle.sourceType === 'html'
            ? path.join(outputPath, writtenFiles[0] || 'index.html')
            : outputPath;
        console.log(`已拉取 ${slug} v${bundle.version}（${bundle.sourceType}, ${writtenFiles.length} 个文件）-> ${outputPath}`);
        console.log(`修改后可直接发布：toolbay deploy ${redeploySrc} --slug ${slug} --changelog "你的更新说明"`);
      }
      return;
    }

    case 'share': {
      requireToken(cfg);
      const slug = positionals[1];
      if (!slug) {
        throw new Error(
          'Usage: toolbay share <slug> [--visibility public|private] [--passcode <code>] [--clear-passcode] [--readonly true|false] [--kv-readonly true|false] [--allow-remix true|false] [--allow-index true|false] [--proxy-allow <patterns|none>] [--og-image <file>] [--clear-og-image] [--thumbnail <file>] [--clear-thumbnail] [--json]'
        );
      }
      if (flags.passcode !== undefined && flags['clear-passcode']) {
        throw new Error('Cannot combine --passcode and --clear-passcode');
      }
      if (flags['og-image'] !== undefined && flags['clear-og-image']) {
        throw new Error('Cannot combine --og-image and --clear-og-image');
      }
      const thumbImagePath = resolveThumbnailPathFlag(flags);
      const clearThumbImage = Boolean(flags['clear-thumbnail']);
      if (thumbImagePath && clearThumbImage) {
        throw new Error('Cannot combine --thumbnail and --clear-thumbnail');
      }
      const patch = {};
      if (flags.visibility !== undefined) {
        if (flags.visibility !== 'public' && flags.visibility !== 'private') {
          throw new Error('--visibility must be public or private');
        }
        patch.visibility = flags.visibility;
      }
      if (flags['clear-passcode']) {
        patch.passcode = '';
      } else if (flags.passcode !== undefined) {
        if (typeof flags.passcode !== 'string' || flags.passcode.length < 4 || flags.passcode.length > 32) {
          throw new Error('--passcode must be 4-32 characters');
        }
        patch.passcode = flags.passcode;
      }
      if (flags.readonly !== undefined) {
        patch.data_readonly = parseBoolFlag(flags.readonly, '--readonly');
      }
      if (flags['kv-readonly'] !== undefined) {
        patch.kv_readonly = parseBoolFlag(flags['kv-readonly'], '--kv-readonly');
      }
      if (flags['allow-remix'] !== undefined) {
        patch.allow_remix = parseBoolFlag(flags['allow-remix'], '--allow-remix');
      }
      if (flags['allow-index'] !== undefined) {
        patch.allow_index = parseBoolFlag(flags['allow-index'], '--allow-index');
      }
      if (flags['proxy-allow'] !== undefined) {
        patch.proxy_allow = parseProxyAllowFlag(flags['proxy-allow']);
      }
      if (flags.workspace !== undefined) {
        if (typeof flags.workspace !== 'string' || !flags.workspace.trim()) {
          throw new Error('--workspace requires a target workspace ID');
        }
        patch.workspace_id = flags.workspace.trim();
      }
      let ogImagePath = '';
      if (flags['og-image'] !== undefined) {
        if (typeof flags['og-image'] !== 'string' || !flags['og-image'].trim()) {
          throw new Error('--og-image requires a file path');
        }
        ogImagePath = flags['og-image'];
      }
      const clearOgImage = Boolean(flags['clear-og-image']);
      const hasPatch = Object.keys(patch).length > 0;
      if (!hasPatch && !ogImagePath && !clearOgImage && !thumbImagePath && !clearThumbImage) {
        throw new Error(
          'Specify at least one option: --visibility, --workspace, --passcode, --clear-passcode, --readonly, --kv-readonly, --allow-remix, --allow-index, --proxy-allow, --og-image, --clear-og-image, --thumbnail, or --clear-thumbnail'
        );
      }
      const client = new ToolBayClient(server, cfg.token);
      const pubCfgPromise = client.getPublicConfig().catch(() => null);
      let res = null;
      let ogRes = null;
      let thumbRes = null;
      if (hasPatch) {
        res = await client.updateTool(slug, patch);
      }
      if (ogImagePath) {
        ogRes = await client.uploadOGImage(slug, ogImagePath);
      } else if (clearOgImage) {
        ogRes = await client.deleteOGImage(slug);
      }
      if (thumbImagePath) {
        thumbRes = await client.uploadThumbnail(slug, thumbImagePath);
      } else if (clearThumbImage) {
        thumbRes = await client.deleteThumbnail(slug);
      }
      const pubCfg = await pubCfgPromise;
      const tool = thumbRes?.tool || ogRes?.tool || res?.tool || res || ogRes || thumbRes || {};
      const sandboxURL = buildToolURL(pubCfg, tool.slug ? tool : slug, 0, server);
      if (flags.json) {
        const out = {
          ...(res && typeof res === 'object' ? res : {}),
          ...(ogRes && typeof ogRes === 'object' ? ogRes : {}),
          ...(thumbRes && typeof thumbRes === 'object' ? thumbRes : {}),
          sandbox_url: sandboxURL,
        };
        if (res?.tool || ogRes?.tool || thumbRes?.tool) {
          out.tool = { ...(res?.tool || {}), ...(ogRes?.tool || {}), ...(thumbRes?.tool || {}) };
        }
        outJSON(out);
      } else {
        const hasPasscode =
          typeof tool.has_passcode === 'boolean'
            ? tool.has_passcode
            : patch.passcode !== undefined
              ? Boolean(patch.passcode)
              : false;
        console.log(`分享设置已更新：${tool.name || slug} (${tool.slug || slug})`);
        if (tool.visibility !== undefined) console.log(`可见性：${tool.visibility}`);
        if (hasPatch || typeof tool.has_passcode === 'boolean') {
          console.log(`访问口令：${hasPasscode ? '已开启' : '未设置'}`);
        }
        if (tool.data_readonly !== undefined) console.log(`数据只读：${tool.data_readonly ? '是' : '否'}`);
        if (patch.kv_readonly !== undefined || tool.kv_readonly !== undefined) {
          const kvReadOnly =
            tool.kv_readonly !== undefined ? Boolean(tool.kv_readonly) : Boolean(patch.kv_readonly);
          console.log(`KV 只读 (kv_readonly)：${kvReadOnly ? '是' : '否'}`);
        }
        if (patch.allow_remix !== undefined || tool.allow_remix !== undefined) {
          const allowRemix =
            tool.allow_remix !== undefined ? Boolean(tool.allow_remix) : Boolean(patch.allow_remix);
          console.log(`允许二创 (allow_remix)：${allowRemix ? '是' : '否'}`);
        }
        if (patch.allow_index !== undefined || tool.allow_index !== undefined) {
          const allowIndex =
            tool.allow_index !== undefined ? Boolean(tool.allow_index) : Boolean(patch.allow_index);
          console.log(`搜索引擎收录 (allow_index)：${allowIndex ? '是' : '否'}`);
        }
        if (patch.proxy_allow !== undefined || Array.isArray(tool.proxy_allow)) {
          const allowList = Array.isArray(tool.proxy_allow) ? tool.proxy_allow : patch.proxy_allow;
          console.log(
            `代理白名单 (proxy_allow)：${allowList.length > 0 ? allowList.join(', ') : '(已清空)'}`
          );
        }
        if (ogImagePath) {
          console.log(`分享封面图 (og_image)：已上传 (${path.basename(ogImagePath)})`);
        } else if (clearOgImage) {
          console.log('分享封面图 (og_image)：已清除');
        }
        if (thumbImagePath) {
          console.log(`卡片缩略图 (thumbnail)：已上传 (${path.basename(thumbImagePath)})`);
        } else if (clearThumbImage) {
          console.log('卡片缩略图 (thumbnail)：已清除');
        }
        console.log(`访问地址：${sandboxURL}`);
      }
      return;
    }

    case 'thumb':
    case 'thumbnail': {
      requireToken(cfg);
      const sub = positionals[1];
      const slug = positionals[2];
      const version = parseOptionalVersionFlag(flags);
      const client = new ToolBayClient(server, cfg.token);

      if (sub === 'set') {
        const filePath = positionals[3];
        if (!slug || !filePath) {
          throw new Error('Usage: toolbay thumbnail set <slug> <file> [--version <n>] [--json]');
        }
        const res = await client.uploadThumbnail(slug, filePath, { version });
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(
            `卡片缩略图已更新：${res.tool?.name || slug} (${slug}${version > 0 ? ` v${version}` : ''}) · tag=${res.tool?.thumbnail_tag || '-'}`
          );
        }
        return;
      }

      if (sub === 'capture') {
        if (!slug) {
          throw new Error('Usage: toolbay thumbnail capture <slug> [--version <n>] [--wait <ms>] [--chrome <path>] [--json]');
        }
        const waitMs = parseWaitMsFlag(flags.wait, 2500);
        const pubCfg = await client.getPublicConfig().catch(() => null);
        const targetURL = buildToolURL(pubCfg, slug, version, server);
        const cap = await captureURLThumbnail(targetURL, {
          chromePath: typeof flags.chrome === 'string' ? flags.chrome : '',
          waitMs,
        });
        if (!cap.ok) {
          throw new Error(cap.message || 'Thumbnail capture failed');
        }
        const res = await client.uploadThumbnail(
          slug,
          { buffer: cap.buffer, filename: cap.filename, mime: cap.mime },
          { version }
        );
        if (flags.json) {
          outJSON({
            ...res,
            captured_url: targetURL,
            bytes: cap.buffer.length,
          });
        } else {
          console.log(
            `已截取并缓存缩略图：${res.tool?.name || slug} (${slug}${version > 0 ? ` v${version}` : ''}, ${formatBytes(cap.buffer.length)})`
          );
        }
        return;
      }

      if (sub === 'rm' || sub === 'clear') {
        if (!slug) {
          throw new Error('Usage: toolbay thumbnail rm <slug> [--version <n>] [--json]');
        }
        const res = await client.deleteThumbnail(slug, { version });
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`卡片缩略图已恢复默认：${res.tool?.name || slug} (${slug}${version > 0 ? ` v${version}` : ''})`);
        }
        return;
      }

      throw new Error(
        'Usage: toolbay thumbnail <set <slug> <file> | capture <slug> | rm <slug>> [--version <n>] [--wait <ms>] [--chrome <path>] [--json]'
      );
    }

    case 'lifecycle': {
      requireToken(cfg);
      const slug = positionals[1];
      if (!slug) {
        throw new Error(
          'Usage: toolbay lifecycle <slug> --status active|archived|sunsetting|offline [--days 7] [--notice "..."] [--redirect "https://..."] [--allow-remix true|false] [--json]'
        );
      }
      const validStatuses = ['active', 'archived', 'sunsetting', 'offline'];
      if (typeof flags.status !== 'string' || !validStatuses.includes(flags.status)) {
        throw new Error('--status is required and must be one of: active, archived, sunsetting, offline');
      }
      const payload = { status: flags.status };
      if (flags.days !== undefined) {
        const days = Number(flags.days);
        if (!Number.isInteger(days) || days < 1 || days > 30) {
          throw new Error('--days must be a positive integer between 1 and 30');
        }
        payload.grace_days = days;
      }
      if (flags.notice !== undefined) {
        if (typeof flags.notice !== 'string') {
          throw new Error('--notice must be a string');
        }
        payload.sunset_notice = flags.notice;
      }
      if (flags.redirect !== undefined) {
        if (typeof flags.redirect !== 'string') {
          throw new Error('--redirect must be a URL string');
        }
        payload.redirect_url = flags.redirect;
      }
      if (flags['allow-remix'] !== undefined) {
        payload.allow_remix = parseBoolFlag(flags['allow-remix'], '--allow-remix');
      }
      const client = new ToolBayClient(server, cfg.token);
      const res = await client.setLifecycle(slug, payload);
      if (flags.json) {
        outJSON(res);
      } else {
        const tool = res?.tool || res || {};
        const nextStatus = tool.lifecycle_status || payload.status;
        console.log(`生命周期已更新：${tool.name || slug} (${tool.slug || slug}) -> ${nextStatus}`);
        if (tool.sunset_at) console.log(`计划下线时间：${tool.sunset_at}`);
        if (tool.sunset_notice || payload.sunset_notice) {
          console.log(`公告说明：${tool.sunset_notice ?? payload.sunset_notice}`);
        }
        if (tool.redirect_url || payload.redirect_url) {
          console.log(`迁移地址：${tool.redirect_url ?? payload.redirect_url}`);
        }
        if (tool.allow_remix !== undefined || payload.allow_remix !== undefined) {
          const allowRemix =
            tool.allow_remix !== undefined ? Boolean(tool.allow_remix) : Boolean(payload.allow_remix);
          console.log(`允许二创 (allow_remix)：${allowRemix ? '是' : '否'}`);
        }
      }
      return;
    }

    case 'remix': {
      requireToken(cfg);
      const sourceSlug = positionals[1];
      if (!sourceSlug) {
        throw new Error(
          'Usage: toolbay remix <source-slug> --slug <new-slug> [--name "..."] [--visibility private|public] [--json]'
        );
      }
      if (!flags.slug || typeof flags.slug !== 'string') {
        throw new Error('--slug is required (lowercase letters, digits, hyphens)');
      }
      const payload = { new_slug: flags.slug };
      if (flags.name !== undefined) {
        if (typeof flags.name !== 'string') {
          throw new Error('--name must be a string');
        }
        if (flags.name) payload.name = flags.name;
      }
      if (flags.visibility !== undefined) {
        if (flags.visibility !== 'public' && flags.visibility !== 'private') {
          throw new Error('--visibility must be public or private');
        }
        payload.visibility = flags.visibility;
      }
      const client = new ToolBayClient(server, cfg.token);
      const [pubCfg, res] = await Promise.all([
        client.getPublicConfig().catch(() => null),
        client.remix(sourceSlug, payload),
      ]);
      const newSlug = res?.tool?.slug || flags.slug;
      const newName = res?.tool?.name || flags.name || newSlug;
      const sandboxURL = buildToolURL(pubCfg, res?.tool || newSlug, 0, server);
      if (flags.json) {
        outJSON({ ...res, sandbox_url: sandboxURL });
      } else {
        console.log(`二创成功：${newName} (${newSlug})  <-  ${sourceSlug}`);
        console.log(`访问地址：${sandboxURL}`);
      }
      return;
    }

    case 'rm': {
      requireToken(cfg);
      const slug = positionals[1];
      if (!slug) {
        throw new Error('Usage: toolbay rm <slug> [--force] [--json]');
      }
      const client = new ToolBayClient(server, cfg.token);
      try {
        const res = await client.deleteTool(slug, { force: Boolean(flags.force) });
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已删除应用：${slug}`);
        }
      } catch (err) {
        if (err && (err.status === 409 || err.requiresSunset)) {
          throw new Error(
            `${err.message}\n提示：请先进入 7 天日落公示期：toolbay lifecycle ${slug} --status sunsetting --days 7\n或使用 --force 强制立即删除：toolbay rm ${slug} --force`
          );
        }
        throw err;
      }
      return;
    }

    case 'stats': {
      requireToken(cfg);
      const slug = positionals[1];
      if (!slug) {
        throw new Error(
          'Usage: toolbay stats <slug> [--days 7|30] [--event <name>] [--group-by <k1,k2>] [--limit <n>] [--json]'
        );
      }
      let days = 7;
      if (flags.days !== undefined) {
        days = Number(flags.days);
        if (days !== 7 && days !== 30) {
          throw new Error('--days must be 7 or 30');
        }
      }
      const analyticsOpts = {};
      if (flags.event !== undefined) {
        if (typeof flags.event !== 'string' || !flags.event.trim()) {
          throw new Error('--event requires an event name');
        }
        analyticsOpts.event = flags.event.trim();
      }
      if (flags['group-by'] !== undefined) {
        if (typeof flags['group-by'] !== 'string' || !flags['group-by'].trim()) {
          throw new Error('--group-by requires comma-separated property keys');
        }
        analyticsOpts.groupBy = flags['group-by'].trim();
      }
      if (flags.limit !== undefined) {
        if (flags.limit === true || flags.limit === '') {
          throw new Error('--limit must be a positive integer');
        }
        const limitNum = Number(flags.limit);
        if (!Number.isInteger(limitNum) || limitNum <= 0) {
          throw new Error('--limit must be a positive integer');
        }
        analyticsOpts.limit = limitNum;
      }
      const client = new ToolBayClient(server, cfg.token);
      const res = await client.analytics(slug, days, analyticsOpts);
      if (flags.json) {
        outJSON(res);
        return;
      }
      const totals = res.totals || {};
      console.log(`统计概览：${res.slug || slug}（最近 ${res.days || days} 天）`);
      console.log(`  PV (views):        ${totals.views ?? 0}`);
      console.log(`  UV (uv):           ${totals.uv ?? 0}`);
      console.log(`  交互 (interactions): ${totals.interactions ?? 0}`);
      console.log(`  数据写入:          ${totals.data_writes ?? 0}`);
      console.log(`  自定义事件:        ${totals.custom_events ?? 0}`);
      if (Array.isArray(res.versions) && res.versions.length > 0) {
        console.log('\n版本分布：');
        for (const v of res.versions) {
          console.log(
            `  v${v.version}  PV ${v.views ?? 0}  UV ${v.uv ?? 0}  交互 ${v.interactions ?? 0}  反馈 ${v.feedback_count ?? 0} (待处理 ${v.open_feedback_count ?? 0})`
          );
        }
      }
      if (Array.isArray(res.events) && res.events.length > 0) {
        console.log('\n热门自定义事件：');
        for (const ev of res.events) {
          console.log(`  ${String(ev.event_name).padEnd(24)} ${ev.count ?? 0}`);
        }
      }
      if (Array.isArray(res.available_prop_keys) && res.available_prop_keys.length > 0) {
        console.log(`\n可用属性维度：${res.available_prop_keys.join(', ')}`);
      }
      if (Array.isArray(res.breakdown) && res.breakdown.length > 0) {
        console.log('\n维度拆解 (breakdown)：');
        for (const row of res.breakdown) {
          const dimsObj = row.dims || row.dimensions || row.props || row.values;
          let label;
          if (dimsObj && typeof dimsObj === 'object') {
            label = Object.entries(dimsObj)
              .map(([k, v]) => `${k}=${v}`)
              .join(', ');
          } else if (row.key !== undefined) {
            label = String(row.key);
          } else {
            label = Object.entries(row)
              .filter(([k]) => k !== 'count' && k !== 'uv')
              .map(([k, v]) => `${k}=${v}`)
              .join(', ');
          }
          const uvPart = row.uv !== undefined ? ` (UV ${row.uv})` : '';
          console.log(`  ${(label || '(empty)').padEnd(32)} ${row.count ?? 0}${uvPart}`);
        }
      }
      return;
    }

    case 'feedback': {
      requireToken(cfg);
      const sub = positionals[1];
      const client = new ToolBayClient(server, cfg.token);
      if (sub === 'resolve' || sub === 'reopen') {
        const slug = positionals[2];
        const id = positionals[3];
        if (!slug || !id) {
          throw new Error(`Usage: toolbay feedback ${sub} <slug> <id> [--json]`);
        }
        const status = sub === 'resolve' ? 'resolved' : 'open';
        const res = await client.feedbackSetStatus(slug, id, status);
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已将 ${slug} 的反馈 #${id} 标记为 ${status}`);
        }
        return;
      }

      const slug = positionals[1];
      if (!slug) {
        throw new Error(
          'Usage: toolbay feedback <slug> [--version <n>] [--status open|resolved|all] [--json]'
        );
      }
      let version = 0;
      if (flags.version !== undefined) {
        version = Number(flags.version);
        if (!Number.isInteger(version) || version < 0) {
          throw new Error('--version must be a non-negative integer');
        }
      }
      const status = typeof flags.status === 'string' ? flags.status : 'all';
      if (!['all', 'open', 'resolved'].includes(status)) {
        throw new Error('--status must be one of: all, open, resolved');
      }
      const res = await client.feedbackList(slug, { version, status });
      if (flags.json) {
        outJSON(res);
        return;
      }
      const counts = res.counts || {};
      const items = res.items || [];
      console.log(
        `反馈列表：${slug}（共 ${counts.total ?? items.length} 条，待处理 ${counts.open ?? 0}，已解决 ${counts.resolved ?? 0}）`
      );
      if (items.length === 0) {
        console.log('  暂无匹配反馈');
      } else {
        for (const item of items) {
          const rating = item.rating ? ` ★${item.rating}` : '';
          const ver = item.version ? `v${item.version}` : 'v?';
          const contact = item.contact ? `  联系: ${item.contact}` : '';
          console.log(
            `  [${item.status}] #${item.id} (${ver}, ${item.kind || 'feedback'}${rating}) ${item.created || ''}`
          );
          console.log(`    ${item.content || ''}${contact}`);
        }
      }
      return;
    }

    case 'table': {
      requireToken(cfg);
      const sub = positionals[1];
      const slug = positionals[2];
      if (sub !== 'acl' || !slug) {
        throw new Error('Usage: toolbay table acl <slug> [table read_write|append_only|read_only] [--json]');
      }
      const table = positionals[3];
      const mode = positionals[4];
      const client = new ToolBayClient(server, cfg.token);
      if (!table && !mode) {
        const res = await client.getTool(slug);
        const tool = res?.tool || res || {};
        const tableAcl = tool.table_acl || {};
        const kvReadOnly = Boolean(tool.kv_readonly);
        if (flags.json) {
          outJSON({ slug: tool.slug || slug, kv_readonly: kvReadOnly, table_acl: tableAcl });
        } else {
          console.log(`数据权限配置：${tool.name || slug} (${tool.slug || slug})`);
          console.log(`  kv_readonly: ${kvReadOnly ? 'true' : 'false'}`);
          const entries = Object.entries(tableAcl);
          if (entries.length === 0) {
            console.log('  table_acl:   (默认 read_write)');
          } else {
            console.log('  table_acl:');
            for (const [tbl, m] of entries) {
              console.log(`    ${tbl.padEnd(20)} ${m}`);
            }
          }
        }
        return;
      }
      if (!table || !mode) {
        throw new Error('Usage: toolbay table acl <slug> <table> <read_write|append_only|read_only> [--json]');
      }
      if (!VALID_TABLE_ACL_MODES.includes(mode)) {
        throw new Error(
          `Invalid table ACL mode "${mode}". Must be one of: ${VALID_TABLE_ACL_MODES.join(', ')}`
        );
      }
      const res = await client.setTableACL(slug, table, mode);
      if (flags.json) {
        outJSON(res);
      } else {
        console.log(`已更新表权限：${slug}.${table} -> ${mode}`);
      }
      return;
    }

    case 'data': {
      requireToken(cfg);
      const sub = positionals[1];
      const slug = positionals[2];
      const client = new ToolBayClient(server, cfg.token);
      if (sub === 'summary' && slug) {
        const res = await client.dataSummary(slug);
        outJSON(res);
        return;
      }
      if (sub === 'query' && slug && positionals[3]) {
        const queryOpts = {};
        if (flags.where !== undefined) {
          queryOpts.where = parseWhereFlags(flags.where);
        }
        if (flags.q !== undefined) {
          if (typeof flags.q !== 'string' || !flags.q.trim()) {
            throw new Error('--q requires a search query');
          }
          queryOpts.q = flags.q.trim();
        }
        if (flags.sort !== undefined) {
          if (typeof flags.sort !== 'string' || !VALID_SORT_ORDERS.has(flags.sort.trim())) {
            throw new Error('--sort must be one of: -created, created, -updated, updated');
          }
          queryOpts.sort = flags.sort.trim();
        }
        if (flags.limit !== undefined) {
          if (flags.limit === true || flags.limit === '') {
            throw new Error('--limit must be a positive integer');
          }
          const limitNum = Number(flags.limit);
          if (!Number.isInteger(limitNum) || limitNum <= 0) {
            throw new Error('--limit must be a positive integer');
          }
          queryOpts.limit = limitNum;
        } else {
          queryOpts.limit = 100;
        }
        if (flags.offset !== undefined) {
          if (flags.offset === true || flags.offset === '') {
            throw new Error('--offset must be a non-negative integer');
          }
          const offsetNum = Number(flags.offset);
          if (!Number.isInteger(offsetNum) || offsetNum < 0) {
            throw new Error('--offset must be a non-negative integer');
          }
          queryOpts.offset = offsetNum;
        }
        const res = await client.queryTable(slug, positionals[3], queryOpts);
        outJSON(res);
        return;
      }
      if (sub === 'add' && slug && positionals[3] && positionals[4] !== undefined) {
        const data = await parseJSONArg(positionals[4], { requireObject: true });
        const res = await client.addRow(slug, positionals[3], data);
        outJSON(res);
        return;
      }
      if (sub === 'update' && slug && positionals[3] && positionals[4] && positionals[5] !== undefined) {
        const data = await parseJSONArg(positionals[5], { requireObject: true });
        const updateOpts = { replace: Boolean(flags.replace) };
        if (flags.expect !== undefined) {
          if (typeof flags.expect !== 'string' || !flags.expect.trim()) {
            throw new Error('--expect requires a JSON object or @file.json');
          }
          updateOpts.expect = await parseJSONArg(flags.expect, { requireObject: true });
        }
        if (flags['expected-updated'] !== undefined) {
          if (typeof flags['expected-updated'] !== 'string' || !flags['expected-updated'].trim()) {
            throw new Error('--expected-updated requires a timestamp string');
          }
          updateOpts.expectedUpdated = flags['expected-updated'].trim();
        }
        try {
          const res = await client.updateRow(slug, positionals[3], positionals[4], data, updateOpts);
          outJSON(res);
        } catch (err) {
          if (err && err.status === 409) {
            throw new Error(`Conflict (HTTP 409): ${err.message}`);
          }
          throw err;
        }
        return;
      }
      if (sub === 'rm' && slug && positionals[3] && positionals[4]) {
        const res = await client.deleteRow(slug, positionals[3], positionals[4]);
        outJSON(res);
        return;
      }
      if (sub === 'export' && slug && positionals[3]) {
        const fmt = flags.format === 'json' ? 'json' : 'csv';
        const buf = await client.exportTable(slug, positionals[3], fmt);
        if (typeof flags.o === 'string' && flags.o) {
          await fs.writeFile(path.resolve(flags.o), buf);
          console.error(`Saved to ${flags.o}`);
        } else {
          process.stdout.write(buf);
        }
        return;
      }
      throw new Error('Usage: toolbay data <summary|query|add|update|rm|export> <slug> [table] [options]');
    }

    case 'kv': {
      requireToken(cfg);
      const sub = positionals[1];
      const slug = positionals[2];
      const key = positionals[3];
      const client = new ToolBayClient(server, cfg.token);
      if (sub === 'get' && slug && key) {
        const sum = await client.dataSummary(slug);
        const found = (sum.kv || []).find((x) => x.key === key);
        outJSON(found ? found.value : null);
        return;
      }
      if (sub === 'set' && slug && key && positionals[4] !== undefined) {
        const val = await parseJSONArg(positionals[4], { fallbackString: true });
        const res = await client.setKV(slug, key, val);
        outJSON(res);
        return;
      }
      if (sub === 'del' && slug && key) {
        const res = await client.delKV(slug, key);
        outJSON(res);
        return;
      }
      throw new Error('Usage: toolbay kv <get|set|del> <slug> <key> [value|@file.json]');
    }

    case 'api': {
      const sub = positionals[1];
      if (sub === 'mcp') {
        const slug = positionals[2];
        if (!slug) {
          throw new Error('Usage: toolbay api mcp <slug> [--json]');
        }
        const mcpURL = `${server}/mcp/${encodeURIComponent(slug)}`;
        const snippet = {
          mcpServers: {
            [`toolbay-${slug}`]: {
              type: 'http',
              url: mcpURL,
              headers: {
                Authorization: 'Bearer tb_your_token_here',
              },
            },
          },
        };
        if (flags.json) {
          outJSON({ slug, mcp_url: mcpURL, ...snippet });
        } else {
          console.log(`Per-App MCP Endpoint: ${mcpURL}`);
          console.log('\nMCP Client Config:');
          console.log(JSON.stringify(snippet, null, 2));
        }
        return;
      }

      requireToken(cfg);
      const client = new ToolBayClient(server, cfg.token);

      if (sub === 'spec') {
        const action = positionals[2];
        const slug = positionals[3];
        if (action === 'get' && slug) {
          const res = await client.getAppAPISpec(slug);
          outJSON(res);
          return;
        }
        if (action === 'set' && slug && positionals[4]) {
          const specPath = path.resolve(positionals[4]);
          const rawSpec = await fs.readFile(specPath, 'utf8');
          try {
            JSON.parse(rawSpec);
          } catch (err) {
            throw new Error(`Invalid JSON in ${positionals[4]}: ${err.message}`);
          }
          const res = await client.setAppAPISpec(slug, rawSpec);
          if (flags.json) {
            outJSON(res);
          } else {
            console.log(`已更新 ${slug} 的 App API 声明 (${path.basename(specPath)})`);
          }
          return;
        }
        if (action === 'rm' && slug) {
          const res = await client.deleteAppAPISpec(slug);
          if (flags.json) {
            outJSON(res);
          } else {
            console.log(`已删除 ${slug} 的 App API 声明`);
          }
          return;
        }
        throw new Error(
          'Usage:\n  toolbay api spec get <slug> [--json]\n  toolbay api spec set <slug> <file> [--json]\n  toolbay api spec rm <slug> [--json]'
        );
      }

      if (sub === 'openapi') {
        const slug = positionals[2];
        if (!slug) throw new Error('Usage: toolbay api openapi <slug> [--json]');
        const res = await client.getAppOpenAPI(slug);
        outJSON(res);
        return;
      }

      if (sub === 'actions') {
        const slug = positionals[2];
        if (!slug) throw new Error('Usage: toolbay api actions <slug> [--json]');
        const res = await client.listAppActions(slug);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const actions = Array.isArray(res) ? res : res?.actions || res?.items || [];
        if (actions.length === 0) {
          console.log(`暂无语义化 Action (${slug})`);
          return;
        }
        console.log(`语义化 Actions (${slug}，共 ${actions.length} 个)：`);
        for (const act of actions) {
          if (typeof act === 'string') {
            console.log(`  - ${act}`);
            continue;
          }
          const name = act.name || act.id || '-';
          const desc = act.description || act.summary || '';
          const endpoint = act.path || `/api/apps/${slug}/actions/${name}`;
          console.log(`  ${String(name).padEnd(24)} POST ${endpoint}${desc ? `  — ${desc}` : ''}`);
        }
        return;
      }

      if (sub === 'call') {
        const slug = positionals[2];
        const action = positionals[3];
        if (!slug || !action) {
          throw new Error('Usage: toolbay api call <slug> <action> [--params <json|@file>] [--json]');
        }
        let params = {};
        if (flags.params !== undefined) {
          if (typeof flags.params !== 'string' || !flags.params.trim()) {
            throw new Error('--params requires a JSON object or @file.json');
          }
          params = await parseJSONArg(flags.params, { requireObject: true });
        } else if (positionals[4] !== undefined) {
          params = await parseJSONArg(positionals[4], { requireObject: true });
        }
        try {
          const res = await client.callAppAction(slug, action, params);
          outJSON(res);
        } catch (err) {
          if (err && err.status === 409) {
            const detail = err.data?.code ? ` [${err.data.code}]` : '';
            throw new Error(`HTTP 409 Conflict${detail}: ${err.message}`);
          }
          throw err;
        }
        return;
      }

      throw new Error(
        'Usage:\n  toolbay api spec <get|set|rm> <slug> [file] [--json]\n  toolbay api openapi <slug> [--json]\n  toolbay api actions <slug> [--json]\n  toolbay api call <slug> <action> [--params <json|@file>] [--json]\n  toolbay api mcp <slug> [--json]'
      );
    }

    case 'webhook': {
      requireToken(cfg);
      const sub = positionals[1];
      const slug = positionals[2];
      const client = new ToolBayClient(server, cfg.token);

      if (sub === 'ls' && slug) {
        const res = await client.listWebhooks(slug);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const items = Array.isArray(res) ? res : res?.items || res?.webhooks || [];
        if (items.length === 0) {
          console.log(`暂无 Webhook (${slug})`);
          return;
        }
        console.log(`Webhooks (${slug}，共 ${items.length} 个)：`);
        for (const wh of items) {
          const state = wh.enabled === false ? 'disabled' : 'enabled';
          const events = Array.isArray(wh.events) && wh.events.length > 0 ? wh.events.join(',') : '*';
          const desc = wh.description ? `  — ${wh.description}` : '';
          console.log(`  ${wh.id}  [${state}]  ${wh.url}  events=[${events}]${desc}`);
          const deliveries = wh.recent_deliveries || wh.deliveries || [];
          for (const d of deliveries.slice(0, 5)) {
            const st = d.status_code ?? d.status ?? (d.success ? '200' : 'err');
            const dur = d.duration_ms !== undefined ? ` (${d.duration_ms}ms)` : '';
            const ts = d.created || d.delivered_at || '';
            const errText = d.error ? `  err=${d.error}` : '';
            console.log(`    · ${d.event || '-'} -> ${st}${dur} ${ts}${errText}`);
          }
        }
        return;
      }

      if (sub === 'add' && slug) {
        if (typeof flags.url !== 'string' || !flags.url.trim()) {
          throw new Error('--url is required');
        }
        const payload = { url: flags.url.trim() };
        if (flags.events !== undefined) {
          if (typeof flags.events !== 'string' || !flags.events.trim()) {
            throw new Error('--events requires comma-separated event names');
          }
          const evs = flags.events
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean);
          if (evs.length === 0) {
            throw new Error('--events requires at least one event name');
          }
          payload.events = evs;
        }
        if (flags.description !== undefined) {
          if (typeof flags.description !== 'string') {
            throw new Error('--description must be a string');
          }
          payload.description = flags.description;
        }
        const res = await client.createWebhook(slug, payload);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const wh = res?.webhook || res || {};
        const secret = res?.secret || res?.signing_secret || wh.secret || '';
        const events = Array.isArray(wh.events) && wh.events.length > 0 ? wh.events.join(', ') : '*';
        console.log(`已创建 Webhook：${wh.id || '-'} (${slug})`);
        console.log(`  URL:    ${wh.url || payload.url}`);
        console.log(`  Events: ${events}`);
        if (wh.description || payload.description) {
          console.log(`  描述:   ${wh.description || payload.description}`);
        }
        if (secret) {
          console.log('');
          console.log(`SIGNING SECRET: ${secret}`);
          console.log('警告：此签名密钥 (whsec_...) 仅在创建时显示这一次，请立即妥善保存，之后将无法再次查看！');
        }
        return;
      }

      if (sub === 'toggle' && slug && positionals[3]) {
        const id = positionals[3];
        if (flags.enable && flags.disable) {
          throw new Error('Cannot combine --enable and --disable');
        }
        let enabled;
        if (flags.enable) {
          enabled = true;
        } else if (flags.disable) {
          enabled = false;
        } else if (flags.enabled !== undefined) {
          enabled = parseBoolFlag(flags.enabled, '--enabled');
        } else {
          throw new Error('Specify --enable, --disable, or --enabled true|false');
        }
        const res = await client.updateWebhook(slug, id, { enabled });
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已${enabled ? '启用' : '停用'} Webhook：${id} (${slug})`);
        }
        return;
      }

      if (sub === 'test' && slug && positionals[3]) {
        const id = positionals[3];
        const res = await client.testWebhook(slug, id);
        if (flags.json) {
          outJSON(res);
        } else {
          const statusCode = res?.status_code ?? res?.status ?? '-';
          const ok =
            res?.success ??
            res?.ok ??
            (typeof statusCode === 'number' && statusCode >= 200 && statusCode < 300);
          const dur = res?.duration_ms !== undefined ? `  duration=${res.duration_ms}ms` : '';
          console.log(
            `Webhook 测试投递 (${id}): ${ok ? 'SUCCESS' : 'FAILED'}  status=${statusCode}${dur}`
          );
          if (res?.error) {
            console.log(`  error: ${res.error}`);
          }
        }
        return;
      }

      if (sub === 'rm' && slug && positionals[3]) {
        const id = positionals[3];
        const res = await client.deleteWebhook(slug, id);
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已删除 Webhook：${id} (${slug})`);
        }
        return;
      }

      throw new Error(
        'Usage:\n  toolbay webhook ls <slug> [--json]\n  toolbay webhook add <slug> --url <url> [--events <e1,e2>] [--description <text>] [--json]\n  toolbay webhook toggle <slug> <id> --enable|--disable|--enabled true|false [--json]\n  toolbay webhook test <slug> <id> [--json]\n  toolbay webhook rm <slug> <id> [--json]'
      );
    }

    case 'ws':
    case 'workspace':
    case 'workspaces': {
      requireToken(cfg);
      const sub = positionals[1];
      const client = new ToolBayClient(server, cfg.token);

      if (sub === 'ls' || sub === 'list') {
        const res = await client.listWorkspaces({ all: Boolean(flags.all) });
        if (flags.json) {
          outJSON(res);
          return;
        }
        const items = res.items || [];
        if (items.length === 0) {
          console.log('暂无工作空间');
          return;
        }
        for (const ws of items) {
          const role = ws.my_role ? ` role=${ws.my_role}` : '';
          const counts =
            ws.tool_count !== undefined || ws.member_count !== undefined
              ? `  apps=${ws.tool_count ?? 0} members=${ws.member_count ?? 0}`
              : '';
          const sys = ws.is_system ? ' [system]' : '';
          console.log(
            `${ws.slug.padEnd(22)} ${String(ws.kind || 'team').padEnd(9)} ${ws.name}${sys}${role}${counts}  (id=${ws.id})`
          );
        }
        return;
      }

      if (sub === 'create') {
        const slug = typeof flags.slug === 'string' ? flags.slug.trim() : '';
        const name = typeof flags.name === 'string' ? flags.name.trim() : '';
        if (!slug || !name) {
          throw new Error(
            'Usage: toolbay ws create --slug <slug> --name <name> [--desc <text>] [--json]'
          );
        }
        const desc =
          typeof flags.desc === 'string'
            ? flags.desc.trim()
            : typeof flags.description === 'string'
              ? flags.description.trim()
              : '';
        const payload = { slug, name };
        if (desc) payload.description = desc;
        const res = await client.createWorkspace(payload);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const ws = res.workspace || res;
        console.log(`已创建工作空间：${ws.name} (${ws.slug}, id=${ws.id})`);
        return;
      }

      if (sub === 'show' || sub === 'get') {
        const target = positionals[2];
        if (!target) throw new Error('Usage: toolbay ws show <id-or-slug> [--json]');
        const res = await client.getWorkspace(target);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const ws = res.workspace || res;
        console.log(`${ws.name} (${ws.slug}) [${ws.kind || 'team'}]`);
        console.log(`  ID:     ${ws.id}`);
        if (ws.my_role) console.log(`  角色:   ${ws.my_role}`);
        if (ws.description) console.log(`  描述:   ${ws.description}`);
        console.log(`  成员数: ${ws.member_count ?? '-'} · 应用数: ${ws.tool_count ?? '-'}`);
        return;
      }

      if (sub === 'update') {
        const target = positionals[2];
        if (!target) {
          throw new Error('Usage: toolbay ws update <id-or-slug> [--name <name>] [--desc <text>] [--json]');
        }
        const patch = {};
        if (typeof flags.name === 'string' && flags.name.trim()) patch.name = flags.name.trim();
        if (typeof flags.desc === 'string') patch.description = flags.desc.trim();
        else if (typeof flags.description === 'string') patch.description = flags.description.trim();
        if (Object.keys(patch).length === 0) {
          throw new Error('Specify --name and/or --desc to update workspace');
        }
        const res = await client.updateWorkspace(target, patch);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const ws = res.workspace || res;
        console.log(`已更新工作空间：${ws.name} (${ws.slug})`);
        return;
      }

      if (sub === 'rm' || sub === 'delete') {
        const target = positionals[2];
        if (!target) throw new Error('Usage: toolbay ws rm <id-or-slug> [--json]');
        const res = await client.deleteWorkspace(target);
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已删除工作空间：${target}`);
        }
        return;
      }

      if (sub === 'members' && positionals[2] && !['add', 'role', 'rm'].includes(positionals[2])) {
        const wsTarget = positionals[2];
        const res = await client.listWorkspaceMembers(wsTarget);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const items = res.items || [];
        if (items.length === 0) {
          console.log(`工作空间 ${wsTarget} 暂无成员`);
          return;
        }
        for (const m of items) {
          console.log(
            `${String(m.role || '').padEnd(10)} ${m.name || m.email || m.user_id} <${m.email || '-'}>  (user_id=${m.user_id})`
          );
        }
        return;
      }

      if (sub === 'member' || (sub === 'members' && ['add', 'role', 'rm'].includes(positionals[2]))) {
        const action = positionals[2];
        const wsTarget = positionals[3];
        const validRoles = ['owner', 'admin', 'developer', 'viewer'];

        if (action === 'add' && wsTarget) {
          const email = typeof flags.email === 'string' ? flags.email.trim() : '';
          const userId = typeof flags['user-id'] === 'string' ? flags['user-id'].trim() : '';
          const role = typeof flags.role === 'string' ? flags.role.trim().toLowerCase() : 'developer';
          if (!email && !userId) {
            throw new Error(
              'Usage: toolbay ws member add <ws-slug> (--email <email> | --user-id <id>) --role <owner|admin|developer|viewer> [--json]'
            );
          }
          if (!validRoles.includes(role)) {
            throw new Error(`Invalid --role "${role}". Expected one of: ${validRoles.join(', ')}`);
          }
          const payload = { role };
          if (email) payload.email = email;
          if (userId) payload.user_id = userId;
          const res = await client.addWorkspaceMember(wsTarget, payload);
          if (flags.json) {
            outJSON(res);
            return;
          }
          const m = res.member || res;
          console.log(
            `已添加成员到 ${wsTarget}：${m.name || m.email || m.user_id} [${m.role}]`
          );
          return;
        }

        if (action === 'role' && wsTarget && positionals[4]) {
          const userId = positionals[4];
          const role = typeof flags.role === 'string' ? flags.role.trim().toLowerCase() : '';
          if (!validRoles.includes(role)) {
            throw new Error(`Invalid --role "${role}". Expected one of: ${validRoles.join(', ')}`);
          }
          const res = await client.updateWorkspaceMember(wsTarget, userId, role);
          if (flags.json) {
            outJSON(res);
            return;
          }
          const m = res.member || res;
          console.log(`已更新成员角色 (${wsTarget})：${m.user_id || userId} -> ${m.role || role}`);
          return;
        }

        if (action === 'rm' && wsTarget && positionals[4]) {
          const userId = positionals[4];
          const res = await client.removeWorkspaceMember(wsTarget, userId);
          if (flags.json) {
            outJSON(res);
          } else {
            console.log(`已从 ${wsTarget} 移除成员：${userId}`);
          }
          return;
        }
      }

      throw new Error(
        'Usage:\n  toolbay ws ls [--all] [--json]\n  toolbay ws create --slug <slug> --name <name> [--desc <text>] [--json]\n  toolbay ws show <ws-slug> [--json]\n  toolbay ws update <ws-slug> [--name <name>] [--desc <text>] [--json]\n  toolbay ws rm <ws-slug> [--json]\n  toolbay ws members <ws-slug> [--json]\n  toolbay ws member add <ws-slug> (--email <email>|--user-id <id>) --role <owner|admin|developer|viewer> [--json]\n  toolbay ws member role <ws-slug> <user-id> --role <owner|admin|developer|viewer> [--json]\n  toolbay ws member rm <ws-slug> <user-id> [--json]'
      );
    }

    case 'conn':
    case 'connection':
    case 'connections': {
      requireToken(cfg);
      const sub = positionals[1];
      const client = new ToolBayClient(server, cfg.token);
      const validScopes = ['user', 'workspace', 'platform'];
      const validProviders = ['feishu_webhook', 'generic_webhook', 'feishu_app_bot'];

      if (sub === 'ls' || sub === 'list') {
        const scopeVal = typeof flags.scope === 'string' ? flags.scope.trim().toLowerCase() : '';
        if (scopeVal && !validScopes.includes(scopeVal)) {
          throw new Error(`Invalid --scope "${scopeVal}". Expected one of: ${validScopes.join(', ')}`);
        }
        const wsId =
          typeof flags['workspace-id'] === 'string'
            ? flags['workspace-id'].trim()
            : typeof flags.workspace === 'string'
              ? flags.workspace.trim()
              : '';
        const res = await client.listConnections({ scope: scopeVal, workspaceId: wsId });
        if (flags.json) {
          outJSON(res);
          return;
        }
        const items = res.items || [];
        if (items.length === 0) {
          console.log('暂无通知连接器');
          return;
        }
        for (const c of items) {
          const state = c.enabled === false ? 'disabled' : 'enabled';
          const preview = c.config_preview?.url_masked ? `  ${c.config_preview.url_masked}` : '';
          const wsPart = c.workspace_id ? ` ws=${c.workspace_id}` : '';
          console.log(
            `${c.id}  [${state}]  ${c.provider_type}  scope=${c.scope}${wsPart}  ${c.name}${preview}`
          );
        }
        return;
      }

      if (sub === 'add' || sub === 'create') {
        const name = typeof flags.name === 'string' ? flags.name.trim() : '';
        const providerType = typeof flags.type === 'string' ? flags.type.trim().toLowerCase() : '';
        const scopeVal =
          typeof flags.scope === 'string' ? flags.scope.trim().toLowerCase() : 'user';
        const urlVal = typeof flags.url === 'string' ? flags.url.trim() : '';
        const secretVal = typeof flags.secret === 'string' ? flags.secret.trim() : '';
        const wsId =
          typeof flags['workspace-id'] === 'string'
            ? flags['workspace-id'].trim()
            : typeof flags.workspace === 'string'
              ? flags.workspace.trim()
              : '';
        const desc =
          typeof flags.desc === 'string'
            ? flags.desc.trim()
            : typeof flags.description === 'string'
              ? flags.description.trim()
              : '';

        if (!name || !providerType) {
          throw new Error(
            'Usage: toolbay conn add --name <name> --type <feishu_webhook|generic_webhook> --scope <user|workspace|platform> [--workspace <ws-id>] --url <url> [--secret <sec>] [--desc <text>] [--json]'
          );
        }
        if (!validProviders.includes(providerType)) {
          throw new Error(
            `Invalid --type "${providerType}". Expected one of: ${validProviders.join(', ')}`
          );
        }
        if (!validScopes.includes(scopeVal)) {
          throw new Error(
            `Invalid --scope "${scopeVal}". Expected one of: ${validScopes.join(', ')}`
          );
        }
        if (scopeVal === 'workspace' && !wsId) {
          throw new Error('--workspace <ws-id> is required when --scope workspace');
        }

        let configObj;
        if (providerType === 'feishu_webhook') {
          if (!urlVal) throw new Error('--url <feishu-webhook-url> is required for feishu_webhook');
          configObj = { webhook_url: urlVal };
          if (secretVal) configObj.sign_secret = secretVal;
        } else if (providerType === 'generic_webhook') {
          if (!urlVal) throw new Error('--url <webhook-url> is required for generic_webhook');
          configObj = { url: urlVal };
          if (secretVal) configObj.secret = secretVal;
        } else {
          configObj = {};
          if (urlVal) configObj.url = urlVal;
        }

        const payload = {
          name,
          scope: scopeVal,
          provider_type: providerType,
          config: configObj,
          enabled: !flags.disable,
        };
        if (desc) payload.description = desc;
        if (wsId) payload.workspace_id = wsId;

        const res = await client.createConnection(payload);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const c = res.connection || res;
        console.log(`已创建通知连接器：${c.name} (${c.id})`);
        console.log(`  类型: ${c.provider_type} · 作用域: ${c.scope}`);
        if (c.config_preview?.url_masked) {
          console.log(`  目标: ${c.config_preview.url_masked}`);
        }
        return;
      }

      if (sub === 'toggle' && positionals[2]) {
        const id = positionals[2];
        if (flags.enable && flags.disable) {
          throw new Error('Cannot combine --enable and --disable');
        }
        let enabled;
        if (flags.enable) enabled = true;
        else if (flags.disable) enabled = false;
        else if (flags.enabled !== undefined) enabled = parseBoolFlag(flags.enabled, '--enabled');
        else throw new Error('Specify --enable, --disable, or --enabled true|false');

        const res = await client.updateConnection(id, { enabled });
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已${enabled ? '启用' : '停用'}通知连接器：${id}`);
        }
        return;
      }

      if (sub === 'test' && positionals[2]) {
        const id = positionals[2];
        const res = await client.testConnection(id);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const d = res.delivery || res;
        const status = d?.status || (d?.status_code >= 200 && d?.status_code < 300 ? 'success' : 'failed');
        console.log(
          `连接器测试发送 (${id}): ${String(status).toUpperCase()}  status=${d?.status_code ?? '-'}  duration=${d?.duration_ms ?? '-'}ms`
        );
        if (d?.error) console.log(`  error: ${d.error}`);
        return;
      }

      if ((sub === 'rm' || sub === 'delete') && positionals[2]) {
        const id = positionals[2];
        const res = await client.deleteConnection(id);
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已删除通知连接器：${id}`);
        }
        return;
      }

      throw new Error(
        'Usage:\n  toolbay conn ls [--scope user|workspace|platform] [--workspace <ws-id>] [--json]\n  toolbay conn add --name <name> --type <feishu_webhook|generic_webhook> --scope <user|workspace|platform> [--workspace <ws-id>] --url <url> [--secret <sec>] [--desc <text>] [--disable] [--json]\n  toolbay conn toggle <id> --enable|--disable|--enabled true|false [--json]\n  toolbay conn test <id> [--json]\n  toolbay conn rm <id> [--json]'
      );
    }

    case 'notify':
    case 'notification':
    case 'notifications': {
      requireToken(cfg);
      const sub = positionals[1];
      const slug = positionals[2];
      const client = new ToolBayClient(server, cfg.token);

      if ((sub === 'ls' || sub === 'list') && slug) {
        const res = await client.listNotifyRules(slug);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const rules = res.rules || res.items || [];
        if (rules.length === 0) {
          console.log(`暂无通知规则 (${slug})`);
          return;
        }
        console.log(`通知规则 (${slug}, 共 ${rules.length} 条):`);
        for (const r of rules) {
          const state = r.enabled === false ? 'disabled' : 'enabled';
          const trigger =
            r.trigger_type === 'cron'
              ? `cron="${r.cron_expr}" (${r.timezone || 'Asia/Shanghai'})`
              : `events=${Array.isArray(r.events) ? r.events.join(',') : '*'}`;
          const next = r.next_run_at ? `  next=${r.next_run_at}` : '';
          const last = r.last_status ? `  last=${r.last_status}` : '';
          console.log(
            `  ${r.id}  [${state}]  ${r.name}  conn=${r.connection_name || r.connection_id}  ${trigger}${next}${last}`
          );
        }
        return;
      }

      if ((sub === 'add' || sub === 'create') && slug) {
        const name = typeof flags.name === 'string' ? flags.name.trim() : '';
        const connId =
          typeof flags.conn === 'string'
            ? flags.conn.trim()
            : typeof flags.connection === 'string'
              ? flags.connection.trim()
              : '';
        const cronExpr = typeof flags.cron === 'string' ? flags.cron.trim() : '';
        const rawEvents = typeof flags.events === 'string' ? flags.events.trim() : '';
        const title = typeof flags.title === 'string' ? flags.title.trim() : '';
        const body = typeof flags.body === 'string' ? flags.body : '';
        const format =
          typeof flags.format === 'string' ? flags.format.trim().toLowerCase() : 'card';
        const validFormats = ['card', 'text', 'markdown'];

        if (!name || !connId) {
          throw new Error(
            'Usage: toolbay notify add <slug> --name <name> --conn <conn-id> (--cron "<5-field>" [--tz Asia/Shanghai] | --events <e1,e2>) [--format card|text|markdown] --title <title> --body <body> [--link <url>] [--link-text <label>] [--mention-all] [--kv-keys <k1,k2>] [--table <name>] [--table-where <k:v|json>] [--table-limit <n>] [--condition <json|@file>] [--json]'
          );
        }
        if ((cronExpr && rawEvents) || (!cronExpr && !rawEvents)) {
          throw new Error('Specify exactly one trigger: either --cron "<5-field>" or --events <e1,e2>');
        }
        if (!validFormats.includes(format)) {
          throw new Error(
            `Invalid --format "${format}". Expected one of: ${validFormats.join(', ')}`
          );
        }
        if (!title && !body) {
          throw new Error('At least --title or --body is required for notification template');
        }

        const template = { format, title, body };
        const linkUrl =
          typeof flags.link === 'string'
            ? flags.link.trim()
            : typeof flags['link-url'] === 'string'
              ? flags['link-url'].trim()
              : '';
        if (linkUrl) template.link_url = linkUrl;
        if (typeof flags['link-text'] === 'string' && flags['link-text'].trim()) {
          template.link_text = flags['link-text'].trim();
        }
        if (flags['mention-all']) {
          template.mention_all = true;
        }

        const payload = {
          name,
          connection_id: connId,
          enabled: !flags.disable,
          trigger_type: cronExpr ? 'cron' : 'event',
          template,
        };
        const desc =
          typeof flags.desc === 'string'
            ? flags.desc.trim()
            : typeof flags.description === 'string'
              ? flags.description.trim()
              : '';
        if (desc) payload.description = desc;

        if (cronExpr) {
          payload.cron_expr = cronExpr;
          const tz =
            typeof flags.tz === 'string' && flags.tz.trim()
              ? flags.tz.trim()
              : typeof flags.timezone === 'string' && flags.timezone.trim()
                ? flags.timezone.trim()
                : 'Asia/Shanghai';
          payload.timezone = tz;
        } else {
          payload.events = rawEvents
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean);
          const filter = {};
          if (typeof flags['table-filter'] === 'string' && flags['table-filter'].trim()) {
            filter.table_name = flags['table-filter'].trim();
          }
          if (typeof flags['key-filter'] === 'string' && flags['key-filter'].trim()) {
            filter.key = flags['key-filter'].trim();
          }
          if (Object.keys(filter).length > 0) payload.event_filter = filter;
        }

        const dataCtx = {};
        if (typeof flags['kv-keys'] === 'string' && flags['kv-keys'].trim()) {
          dataCtx.kv_keys = flags['kv-keys']
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean);
        }
        const tableWhere = parseTableWhereFlags(flags['table-where']);
        if (tableWhere && !(typeof flags.table === 'string' && flags.table.trim())) {
          throw new Error('--table-where requires --table <name>');
        }
        if (typeof flags.table === 'string' && flags.table.trim()) {
          const tableSpec = { table: flags.table.trim() };
          if (tableWhere) {
            tableSpec.where = tableWhere;
          }
          if (flags['table-limit'] !== undefined) {
            const lim = Number(flags['table-limit']);
            if (!Number.isInteger(lim) || lim <= 0 || lim > 20) {
              throw new Error('--table-limit must be an integer between 1 and 20');
            }
            tableSpec.limit = lim;
          }
          dataCtx.table_summary = tableSpec;
        }
        if (Object.keys(dataCtx).length > 0) {
          payload.data_context = dataCtx;
        }

        if (flags.condition !== undefined) {
          if (typeof flags.condition !== 'string' || !flags.condition.trim()) {
            throw new Error('--condition requires a JSON object or @file.json');
          }
          const condObj = await parseJSONArg(flags.condition, { requireObject: true });
          if (condObj.kind !== undefined) {
            const kind = String(condObj.kind).trim().toLowerCase();
            if (kind && !VALID_NOTIFY_CONDITION_KINDS.includes(kind)) {
              throw new Error(
                `Invalid --condition kind "${condObj.kind}". Expected one of: ${VALID_NOTIFY_CONDITION_KINDS.join(', ')}`
              );
            }
          }
          payload.condition = condObj;
        }

        const res = await client.createNotifyRule(slug, payload);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const r = res.rule || res;
        console.log(`已创建通知规则：${r.name || name} (${r.id || '-'}) @ ${slug}`);
        if (r.trigger_type === 'cron') {
          console.log(`  定时: ${r.cron_expr} (${r.timezone || 'Asia/Shanghai'})`);
          if (r.next_run_at) console.log(`  下次执行: ${r.next_run_at}`);
        } else {
          console.log(`  事件: ${Array.isArray(r.events) ? r.events.join(', ') : rawEvents}`);
        }
        return;
      }

      if (sub === 'toggle' && slug && positionals[3]) {
        const id = positionals[3];
        if (flags.enable && flags.disable) {
          throw new Error('Cannot combine --enable and --disable');
        }
        let enabled;
        if (flags.enable) enabled = true;
        else if (flags.disable) enabled = false;
        else if (flags.enabled !== undefined) enabled = parseBoolFlag(flags.enabled, '--enabled');
        else throw new Error('Specify --enable, --disable, or --enabled true|false');

        const res = await client.updateNotifyRule(slug, id, { enabled });
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已${enabled ? '启用' : '停用'}通知规则：${id} (${slug})`);
        }
        return;
      }

      if (sub === 'test' && slug && positionals[3]) {
        const id = positionals[3];
        const res = await client.testNotifyRule(slug, id);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const d = res.delivery || res;
        console.log(
          `通知规则测试投递 (${id}): ${String(d?.status || '-').toUpperCase()}  status=${d?.status_code ?? '-'}  duration=${d?.duration_ms ?? '-'}ms`
        );
        if (d?.rendered_title) console.log(`  标题: ${d.rendered_title}`);
        if (d?.error) console.log(`  错误: ${d.error}`);
        return;
      }

      if (sub === 'logs' && slug) {
        const ruleId = typeof flags.rule === 'string' ? flags.rule.trim() : '';
        let limit = 0;
        if (flags.limit !== undefined) {
          const n = Number(flags.limit);
          if (!Number.isInteger(n) || n <= 0) {
            throw new Error('--limit must be a positive integer');
          }
          limit = n;
        }
        const res = await client.listNotifyDeliveries(slug, { ruleId, limit });
        if (flags.json) {
          outJSON(res);
          return;
        }
        const items = res.items || [];
        if (items.length === 0) {
          console.log(`暂无通知投递日志 (${slug})`);
          return;
        }
        for (const d of items) {
          const errPart = d.error ? `  err="${d.error}"` : '';
          console.log(
            `${d.created || '-'}  [${String(d.status || '-').toUpperCase()}]  ${d.trigger_source}  http=${d.status_code ?? 0}  ${d.duration_ms ?? 0}ms  rule=${d.rule_id || '-'}${errPart}`
          );
        }
        return;
      }

      if ((sub === 'rm' || sub === 'delete') && slug && positionals[3]) {
        const id = positionals[3];
        const res = await client.deleteNotifyRule(slug, id);
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已删除通知规则：${id} (${slug})`);
        }
        return;
      }

      throw new Error(
        'Usage:\n  toolbay notify ls <slug> [--json]\n  toolbay notify add <slug> --name <name> --conn <conn-id> (--cron "<5-field>" [--tz Asia/Shanghai] | --events <e1,e2>) [--format card|text|markdown] --title <title> --body <body> [--link <url>] [--link-text <label>] [--mention-all] [--kv-keys <k1,k2>] [--table <name>] [--table-where <k:v|json>] [--table-limit <n>] [--condition <json|@file>] [--json]\n  toolbay notify toggle <slug> <rule-id> --enable|--disable|--enabled true|false [--json]\n  toolbay notify test <slug> <rule-id> [--json]\n  toolbay notify logs <slug> [--rule <rule-id>] [--limit <n>] [--json]\n  toolbay notify rm <slug> <rule-id> [--json]'
      );
    }

    case 'token': {
      requireToken(cfg);
      const sub = positionals[1];
      const client = new ToolBayClient(server, cfg.token);
      if (sub === 'ls') {
        const res = await client.listTokens();
        if (flags.json) {
          outJSON(res);
          return;
        }
        const items = res.items || [];
        if (items.length === 0) {
          console.log('暂无 API Token');
          return;
        }
        for (const tok of items) {
          const scopes = Array.isArray(tok.scopes) && tok.scopes.length > 0 ? tok.scopes.join(',') : '-';
          const slugInfo = tok.slug
            ? ` slug=${tok.slug}`
            : Array.isArray(tok.allowed_slugs) && tok.allowed_slugs.length > 0
              ? ` slugs=${tok.allowed_slugs.join(',')}`
              : '';
          const lastUsed = tok.last_used_at ? `  最近使用: ${tok.last_used_at}` : '';
          console.log(`${tok.id}  ${tok.token_prefix || '-'}  ${tok.name}  [${scopes}]${slugInfo}${lastUsed}`);
        }
        return;
      }
      if (sub === 'create') {
        if (flags.name === true) throw new Error('--name requires a token name');
        if (flags.slug === true) throw new Error('--slug requires a tool slug');
        if (flags.scope === true || flags.scopes === true) {
          throw new Error('--scope requires comma-separated scopes');
        }
        const slugVal = typeof flags.slug === 'string' ? flags.slug.trim() : '';
        let name = typeof flags.name === 'string' ? flags.name.trim() : '';
        if (!name) {
          if (slugVal) {
            name = `ci-${slugVal}`;
          } else {
            throw new Error('--name is required (or provide --slug <slug> to default to ci-<slug>)');
          }
        }
        const rawScope =
          typeof flags.scope === 'string'
            ? flags.scope
            : typeof flags.scopes === 'string'
              ? flags.scopes
              : '';
        const scopes = rawScope
          ? rawScope
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean)
          : undefined;
        const tokenOpts = { name };
        if (scopes && scopes.length > 0) tokenOpts.scopes = scopes;
        if (slugVal) {
          tokenOpts.slug = slugVal;
          tokenOpts.allowedSlugs = [slugVal];
        }
        const res = await client.createToken(tokenOpts);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const tok = res.token || {};
        console.log(`已创建 API Token：${tok.name || name} (id: ${tok.id || '-'})`);
        if (Array.isArray(tok.scopes)) {
          console.log(`权限范围 (scopes)：${tok.scopes.join(', ')}`);
        }
        if (tok.slug || (Array.isArray(tok.allowed_slugs) && tok.allowed_slugs.length > 0)) {
          console.log(`限定应用 (slug)：${tok.slug || tok.allowed_slugs.join(', ')}`);
        }
        console.log('');
        console.log(`TOKEN: ${res.raw_token}`);
        console.log('警告：此完整 Token 仅在创建时显示这一次，请立即妥善保存，之后将无法再次查看！');
        return;
      }
      if (sub === 'revoke') {
        const id = positionals[2];
        if (!id) {
          throw new Error('Usage: toolbay token revoke <id> [--json]');
        }
        const res = await client.deleteToken(id);
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已吊销 API Token：${id}`);
        }
        return;
      }
      throw new Error('Usage: toolbay token <ls|create|revoke> [options]');
    }

    case 'blobs': {
      requireToken(cfg);
      const sub = positionals[1];
      const slug = positionals[2];
      const client = new ToolBayClient(server, cfg.token);

      if (sub === 'ls' && slug) {
        const res = await client.listBlobs(slug);
        if (flags.json) {
          outJSON(res);
          return;
        }
        const items = Array.isArray(res) ? res : res?.items || res?.packages || res?.blobs || [];
        if (items.length === 0) {
          console.log(`暂无发布包 (${slug})`);
          return;
        }
        const totalPart =
          typeof res?.total_bytes === 'number' ? `，总计 ${formatBytes(res.total_bytes)}` : '';
        console.log(`发布包列表：${res?.slug || slug}（共 ${items.length} 个包${totalPart}）`);
        for (const pkg of items) {
          const pkgId = pkg.package_id || pkg.package || pkg.id || '-';
          const versions = Array.isArray(pkg.versions)
            ? pkg.versions
            : Array.isArray(pkg.releases)
              ? pkg.releases
              : [];
          const owner = formatBlobOwner(pkg);
          const latest = pkg.latest || pkg.latest_version || versions[0]?.version || '-';
          const count = pkg.release_count ?? pkg.count ?? versions.length;
          const rawSize =
            pkg.total_bytes ??
            pkg.size_bytes ??
            pkg.bytes ??
            pkg.size ??
            versions.reduce(
              (sum, v) => sum + (Number(v?.size_bytes ?? v?.bytes ?? v?.size ?? 0) || 0),
              0
            );
          const sizeLabel = typeof rawSize === 'number' ? formatBytes(rawSize) : '-';
          console.log(
            `  ${pkgId}  owner=${owner}  latest=${latest}  releases=${count}  size=${sizeLabel}`
          );
          if (pkg.versions_url) {
            console.log(`    manifest: ${pkg.versions_url}`);
          }
          for (const v of versions) {
            if (typeof v === 'string') {
              console.log(`    - ${v}`);
              continue;
            }
            const ver = v.version || v.tag || '-';
            const vBytes = v.size_bytes ?? v.bytes ?? v.size;
            const vSize = typeof vBytes === 'number' ? ` (${formatBytes(vBytes)})` : '';
            const dl = v.download_url || v.url || '';
            const dlPart = dl ? `  ->  ${dl}` : '';
            console.log(`    - ${ver}${vSize}${dlPart}`);
          }
        }
        return;
      }

      if (sub === 'rm' && slug && positionals[3] && positionals[4]) {
        const packageId = positionals[3];
        const version = positionals[4];
        const res = await client.deleteBlob(slug, packageId, version);
        if (flags.json) {
          outJSON(res);
        } else {
          console.log(`已删除发布包版本：${slug}/${packageId}@${version}`);
        }
        return;
      }

      throw new Error(
        'Usage:\n  toolbay blobs ls <slug> [--json]\n  toolbay blobs rm <slug> <packageId> <version> [--json]'
      );
    }

    case 'admin': {
      requireToken(cfg);
      const sub = positionals[1];
      const client = new ToolBayClient(server, cfg.token);

      if (sub === 'status') {
        const res = await client.getAdminSystem();
        if (flags.json) {
          outJSON(res);
          return;
        }
        const ver = res.version ? (String(res.version).startsWith('v') ? res.version : `v${res.version}`) : '-';
        console.log(`系统状态（ToolBay ${ver}）`);
        console.log(`  数据库大小:        ${formatBytes(res.database_bytes)} (${res.database_bytes ?? 0} B)`);
        console.log(`  静态资源对象:      ${res.cas_blob_count ?? 0} 个 (${formatBytes(res.cas_total_bytes)})`);
        console.log(`  待写入访问队列:    ${res.pending_analytics_count ?? 0} 条`);
        console.log(`  应用 / 版本 / 用户: ${res.tool_count ?? 0} 个应用 / ${res.version_count ?? 0} 个版本 / ${res.user_count ?? 0} 个用户`);
        if (res.last_gc?.ran_at) {
          console.log(`  最近存储清理:      ${res.last_gc.ran_at} (清理 ${res.last_gc.deleted ?? 0} 个，释放 ${formatBytes(res.last_gc.reclaimed_bytes)})`);
        }
        return;
      }

      if (sub === 'gc') {
        let minAgeMinutes;
        if (flags['min-age-minutes'] !== undefined) {
          if (flags['min-age-minutes'] === true || flags['min-age-minutes'] === '') {
            throw new Error('--min-age-minutes must be a non-negative integer');
          }
          const n = Number(flags['min-age-minutes']);
          if (!Number.isInteger(n) || n < 0) {
            throw new Error('--min-age-minutes must be a non-negative integer');
          }
          minAgeMinutes = n;
        }
        const res = await client.runAdminGC(minAgeMinutes);
        if (flags.json) {
          outJSON(res);
          return;
        }
        console.log('孤立存储清理完成：');
        console.log(`  扫描对象:  ${res.scanned ?? 0}`);
        console.log(`  删除孤立:  ${res.deleted ?? 0}`);
        console.log(`  释放空间:  ${formatBytes(res.reclaimed_bytes)} (${res.reclaimed_bytes ?? 0} B)`);
        console.log(`  保留空间:  ${formatBytes(res.retained_bytes)} (${res.retained_bytes ?? 0} B)`);
        return;
      }

      if (sub === 'backup') {
        if (flags.o === true || flags.output === true) {
          throw new Error('-o / --output requires a file path');
        }
        const outArg =
          typeof flags.output === 'string' && flags.output
            ? flags.output
            : typeof flags.o === 'string' && flags.o
              ? flags.o
              : '';
        const { data, filename } = await client.downloadAdminBackup();
        const targetFile = outArg ? path.resolve(outArg) : path.resolve(process.cwd(), filename);
        await fs.mkdir(path.dirname(targetFile), { recursive: true });
        await fs.writeFile(targetFile, data);
        if (flags.json) {
          outJSON({ path: targetFile, filename: path.basename(targetFile), bytes: data.length });
        } else {
          console.log(`已保存数据库备份：${targetFile} (${formatBytes(data.length)}, ${data.length} bytes)`);
        }
        return;
      }

      if (sub === 'oidc') {
        const action = positionals[2];
        if (action === 'ls' || action === 'list') {
          const res = await client.listAdminOIDCProviders();
          if (flags.json) {
            outJSON(res);
            return;
          }
          const items = res.items || [];
          if (items.length === 0) {
            console.log('暂无 OIDC / OAuth2 登录提供商');
            return;
          }
          for (const p of items) {
            const state = p.enabled ? 'enabled' : 'disabled';
            const src = p.source ? ` [${p.source}]` : '';
            console.log(
              `${p.id}  [${state}]  ${p.slug} (${p.provider_type})${src}  ${p.name}  issuer=${p.issuer_url || '-'}`
            );
            if (p.callback_url) {
              console.log(`    callback: ${p.callback_url}`);
            }
          }
          return;
        }

        if (action === 'test' && positionals[3]) {
          const id = positionals[3];
          const res = await client.testAdminOIDCProvider(id);
          if (flags.json) {
            outJSON(res);
            return;
          }
          console.log(`OIDC 连通性测试 (${id}): ${res.ok ? 'OK' : 'FAILED'}`);
          if (res.issuer) console.log(`  Issuer: ${res.issuer}`);
          if (res.error) console.log(`  Error:  ${res.error}`);
          return;
        }

        if ((action === 'rm' || action === 'delete') && positionals[3]) {
          const id = positionals[3];
          const res = await client.deleteAdminOIDCProvider(id);
          if (flags.json) {
            outJSON(res);
          } else {
            console.log(`已删除 OIDC 提供商：${id}`);
          }
          return;
        }

        throw new Error(
          'Usage:\n  toolbay admin oidc ls [--json]\n  toolbay admin oidc test <id> [--json]\n  toolbay admin oidc rm <id> [--json]'
        );
      }

      throw new Error('Usage: toolbay admin <status|gc|backup|oidc> [options]');
    }

    case 'stack': {
      const sub = positionals[1];
      if (sub === 'help') {
        printStackHelp();
        return;
      }
      if (!sub || !VALID_STACK_ACTIONS.includes(sub)) {
        throw new Error('Usage: toolbay stack <up|init|status|logs|stop|restart|upgrade|down> [options]');
      }

      const stringFlags = [
        ['dir', '--dir'],
        ['mode', '--mode'],
        ['email', '--email'],
        ['password', '--password'],
        ['toolbay-image', '--toolbay-image'],
        ['pb-image', '--pb-image'],
        ['tail', '--tail'],
      ];
      for (const [key, label] of stringFlags) {
        if (flags[key] === true) {
          throw new Error(`${label} requires a value`);
        }
      }

      const stackOpts = {
        dir: typeof flags.dir === 'string' ? flags.dir : undefined,
        mode: typeof flags.mode === 'string' ? flags.mode : undefined,
        port: flags.port,
        sandboxPort: flags['sandbox-port'],
        pbPort: flags['pb-port'],
        email: typeof flags.email === 'string' ? flags.email : undefined,
        password: typeof flags.password === 'string' ? flags.password : undefined,
        toolbayImage: typeof flags['toolbay-image'] === 'string' ? flags['toolbay-image'] : undefined,
        pbImage: typeof flags['pb-image'] === 'string' ? flags['pb-image'] : undefined,
        forceEnv: Boolean(flags['force-env']),
        noPull: Boolean(flags['no-pull']),
        volumes: Boolean(flags.volumes),
        follow: Boolean(flags.follow || flags.f),
        tail: typeof flags.tail === 'string' ? flags.tail : undefined,
        dryRun: Boolean(flags['dry-run']),
        json: Boolean(flags.json),
      };

      const res = await runStackAction(sub, stackOpts);
      if (flags.json) {
        outJSON(res);
        return;
      }

      if (sub === 'init' || sub === 'up') {
        const prefix = res.dryRun ? '[dry-run] ' : '';
        const verb = sub === 'init' || res.dryRun ? '配置已生成' : '服务已启动';
        console.log(`${prefix}ToolBay (${res.mode}) ${verb}：`);
        console.log(`  目录：          ${res.dir}`);
        console.log(`  Compose 文件：  ${res.composePath}`);
        console.log(`  环境文件 (.env)：${res.envPath} (${res.envCreated ? '新创建' : '已保留现有配置'})`);
        console.log(`  Studio 地址：   ${res.urls.studio}`);
        console.log(`  Sandbox 地址：  ${res.urls.sandbox}`);
        console.log(`  示例首页 / Lab：${res.urls.sandboxHome}  |  ${res.urls.sandboxLab}`);
        if (res.urls.pocketbaseAdmin) {
          console.log(`  PocketBase 管理：${res.urls.pocketbaseAdmin}`);
        }
        if (res.credentials?.email) {
          console.log(`  管理员邮箱：    ${res.credentials.email}`);
        }
        if (res.envCreated && res.credentials?.password) {
          console.log(`  初始管理员密码：${res.credentials.password}`);
        } else if (!res.envCreated) {
          console.log('  管理员密码：    (沿用现有 .env 中的配置)');
        }
        if (sub === 'init' || res.dryRun) {
          console.log(`\n下一步：toolbay stack up --dir ${JSON.stringify(res.dir)}`);
        } else {
          console.log(`\n下一步：toolbay login --server ${res.urls.studio}`);
          console.log(`常用运维：toolbay stack status --dir ${JSON.stringify(res.dir)} | logs -f | down`);
        }
        return;
      }

      if (sub === 'status') {
        console.log(`ToolBay Stack 状态 (${res.mode}) @ ${res.dir}`);
        console.log(`  Studio 地址：    ${res.urls.studio}  [${res.health.studio?.ok ? 'healthy' : 'unreachable'}]`);
        console.log(`  Sandbox 地址：   ${res.urls.sandbox}`);
        if (res.urls.pocketbaseAdmin) {
          console.log(
            `  PocketBase 管理：${res.urls.pocketbaseAdmin}  [${res.health.pocketbase?.ok ? 'healthy' : 'unreachable'}]`
          );
        }
        if (Array.isArray(res.containers) && res.containers.length > 0) {
          console.log('\n容器列表：');
          for (const c of res.containers) {
            const name = c.Service || c.Name || 'service';
            const state = c.State || c.Status || '-';
            const health = c.Health ? ` (${c.Health})` : '';
            console.log(`  ${String(name).padEnd(14)} ${state}${health}`);
          }
        } else if (res.raw) {
          console.log(`\n${res.raw}`);
        } else {
          console.log('\n暂无运行中的容器。');
        }
        return;
      }

      if (sub === 'upgrade') {
        console.log(`ToolBay (${res.mode}) 升级完成 @ ${res.dir}`);
        console.log(`  Studio 地址：   ${res.urls.studio}`);
        console.log(`  Sandbox 地址：  ${res.urls.sandbox}`);
        return;
      }

      if (sub === 'stop') {
        console.log(`已停止 ToolBay Stack：${res.dir}`);
        return;
      }

      if (sub === 'restart') {
        console.log(`已重启 ToolBay Stack：${res.dir}`);
        return;
      }

      if (sub === 'down') {
        console.log(`已关闭并移除 ToolBay Stack 容器${res.volumes ? '及数据卷' : ''}：${res.dir}`);
        return;
      }

      return;
    }

    case 'sdk': {
      printSDKGuide();
      return;
    }

    case 'skill': {
      const sub = positionals[1] || 'show';
      const offline = Boolean(flags.offline);
      if (sub === 'install') {
        const installed = await installSkill({
          server: offline ? '' : server,
          agent: typeof flags.agent === 'string' ? flags.agent : 'all',
          target: typeof flags.target === 'string' ? flags.target : '',
          offline,
        });
        if (flags.json) {
          outJSON({ installed });
        } else {
          console.log('已安装 ToolBay Progressive Skill（含 references/*.md）：');
          for (const p of installed) console.log(`  - ${p}`);
        }
        return;
      }
      if (sub === 'list' || sub === 'ls') {
        const manifest = await readSkillManifest(offline ? '' : server, { offline });
        if (flags.json) {
          outJSON(manifest);
        } else {
          console.log(`ToolBay Skill (${manifest.entry_url})`);
          for (const topic of manifest.topics || []) {
            console.log(`  - ${topic.id.padEnd(20)} ${topic.when}`);
            console.log(`    ${topic.url}`);
          }
        }
        return;
      }
      if (sub === 'show') {
        const topic = positionals[2] || '';
        const content = await readSkillContent(offline ? '' : server, topic, { offline });
        process.stdout.write(content.endsWith('\n') ? content : `${content}\n`);
        if (!content.includes(SKILL_SENTINEL)) {
          process.stdout.write(`\n${SKILL_SENTINEL}\n`);
        }
        return;
      }
      throw new Error('Usage: toolbay skill <install|list|show [topic]>');
    }

    case 'upgrade': {
      const cliVersion = await readCliVersion();
      const client = new ToolBayClient(server);
      const health = await client.health().catch(() => null);
      const serverVersion = health?.version || '';
      const updateAvailable = compareSemver(serverVersion, cliVersion) > 0;
      const tarballUrl = `${server.replace(/\/+$/, '')}/downloads/toolbay-cli.tgz`;
      const npmCmd = `npm install -g ${tarballUrl}`;

      if (flags['dry-run']) {
        const payload = {
          server,
          cli_version: cliVersion,
          ...(serverVersion ? { server_version: serverVersion } : {}),
          update_available: updateAvailable,
          tarball_url: tarballUrl,
          command: npmCmd,
          dry_run: true,
        };
        if (flags.json) {
          outJSON(payload);
        } else {
          console.log(`[dry-run] 当前 CLI: v${cliVersion}${serverVersion ? ` · 服务端: ${serverVersion}` : ''}`);
          console.log(`[dry-run] 执行命令: ${npmCmd}`);
        }
        return;
      }

      const npmBin = process.platform === 'win32' ? 'npm.cmd' : 'npm';
      const run = spawnSync(npmBin, ['install', '-g', tarballUrl], { stdio: flags.json ? 'pipe' : 'inherit' });
      if (run.error) {
        throw run.error;
      }
      if (run.status !== 0) {
        const stderr = run.stderr ? run.stderr.toString('utf8').trim() : '';
        throw new Error(stderr || `npm install -g exited with status ${run.status}`);
      }

      let installedSkills = [];
      if (!flags['no-skill']) {
        installedSkills = await installSkill({ server, agent: 'all' });
      }
      if (flags.json) {
        outJSON({
          upgraded: true,
          server,
          cli_version: cliVersion,
          ...(serverVersion ? { server_version: serverVersion } : {}),
          tarball_url: tarballUrl,
          installed_skills: installedSkills,
        });
      } else {
        console.log(`已从 ${tarballUrl} 升级 toolbay-cli。`);
        if (installedSkills.length > 0) {
          console.log('已同步刷新本地 Skill 与 references/*.md。');
        }
      }
      return;
    }

    default:
      throw new Error(`Unknown command "${cmd}". Run "toolbay --help" for usage.`);
  }
}

main().catch((err) => {
  console.error(`Error: ${err instanceof Error ? err.message : String(err)}`);
  process.exit(1);
});
