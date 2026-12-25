import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const BUNDLED_SKILL_DIR = path.resolve(__dirname, '..', 'skills', 'toolbay');
const REPO_SKILL_DIR = path.resolve(__dirname, '..', '..', 'skills', 'toolbay');
const BUNDLED_SKILL_PATH = path.join(BUNDLED_SKILL_DIR, 'SKILL.md');

export const SKILL_SENTINEL = '[toolbay:skill] end of guide';

export const SKILL_TOPICS = [
  {
    id: 'install-and-auth',
    file: 'references/install-and-auth.md',
    title: 'Install, Login (OIDC/OAuth2), Upgrade & Scoped Tokens',
    when: 'CLI missing, unauthenticated, OIDC/Feishu login, unknown command, outdated CLI, or scoped CI tokens needed',
    aliases: ['install', 'auth', 'login', 'oidc', 'sso', 'upgrade', 'token'],
  },
  {
    id: 'sdk-and-app',
    file: 'references/sdk-and-app.md',
    title: 'Stacks, Sandbox SDK, Wasm, Quotas, SEO & Deployment',
    when: 'Choosing single-HTML vs Vite/React/Tailwind, writing window.ToolBay JS, configuring toolbay.json or cross-origin isolation, checking quotas/SEO, or deploying',
    aliases: ['sdk', 'app', 'deploy', 'seo', 'init', 'wasm'],
  },
  {
    id: 'api-mcp-webhooks',
    file: 'references/api-mcp-webhooks.md',
    title: 'Declarative App APIs, OpenAPI 3.1, Per-App MCP & Notifications',
    when: 'Exposing toolbay.api.json, OpenAPI 3.1, /mcp/{slug}, 409 locks, reusable connections, cron/event notifications, or HMAC-signed generic_webhook delivery',
    aliases: ['api', 'mcp', 'webhook', 'webhooks', 'openapi', 'notify', 'notifications', 'conn', 'connections', 'cron'],
  },
  {
    id: 'jobs',
    file: 'references/jobs.md',
    title: 'Sandboxed Scheduled Jobs (Wasm/QuickJS)',
    when: 'Registering, testing, or managing sandboxed scheduled JS sync scripts with hard memory limits, allowed_hosts, secrets, and toolbay job CLI',
    aliases: ['job', 'jobs', 'schedule', 'scheduler', 'quickjs', 'sync'],
  },
  {
    id: 'functions',
    file: 'references/functions.md',
    title: 'Request Functions (/_fn), Streaming Proxy, Script MCP & Durable Workflows',
    when: 'Building backend request functions (/_fn), SSE/LLM streaming via ctx.proxyStream, ctx.conn(name) connectors, kind:"script" MCP actions, remote mcp_gateway, or durable workflows (toolbay fn / wf)',
    aliases: ['fn', 'function', 'functions', 'wf', 'workflow', 'workflows', 'stream', 'proxystream', 'mcphub', 'gateway'],
  },
  {
    id: 'ops-lifecycle-stack',
    file: 'references/ops-lifecycle-stack.md',
    title: 'Workspaces, Storage, Lifecycle, Feedback Loop & Self-Hosting',
    when: 'Managing workspaces/members/quotas/storage, table ACLs, sunset/remix, feedback loop, --group-by stats, admin/oidc, or toolbay stack',
    aliases: ['ops', 'lifecycle', 'acl', 'admin', 'stack', 'sunset', 'blobs', 'ws', 'workspace', 'workspaces', 'storage'],
  },
];

function parseSemverTuple(raw) {
  const m = String(raw || '')
    .trim()
    .match(/^v?(\d+)\.(\d+)\.(\d+)/i);
  if (!m) return null;
  return [Number(m[1]), Number(m[2]), Number(m[3])];
}

export function compareSemver(a, b) {
  const pa = parseSemverTuple(a);
  const pb = parseSemverTuple(b);
  if (!pa || !pb) return 0;
  for (let i = 0; i < 3; i++) {
    if (pa[i] > pb[i]) return 1;
    if (pa[i] < pb[i]) return -1;
  }
  return 0;
}

export function resolveSkillTopic(input = '') {
  const trimmed = String(input || '').trim().toLowerCase();
  if (!trimmed || trimmed === 'index' || trimmed === 'main' || trimmed === 'skill' || trimmed === 'skill.md') {
    return '';
  }
  const normalized = trimmed.replace(/^references\//, '').replace(/\.md$/, '');
  for (const topic of SKILL_TOPICS) {
    if (topic.id === normalized || topic.aliases.includes(normalized)) {
      return topic.id;
    }
  }
  return null;
}

function rewriteServerOrigin(raw, server) {
  const origin = String(server || '').trim().replace(/\/+$/, '');
  if (!origin) return raw;
  return raw.replaceAll('https://toolbay.kapukapu.cn', origin);
}

async function fetchTextWithTimeout(url, timeoutMs = 3000) {
  const signal = typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function'
    ? AbortSignal.timeout(timeoutMs)
    : undefined;
  const res = await fetch(url, signal ? { signal } : undefined);
  if (!res.ok) {
    throw new Error(`HTTP ${res.status}`);
  }
  return await res.text();
}

export async function readSkillContent(server = '', topic = '', opts = {}) {
  const resolved = resolveSkillTopic(topic);
  if (resolved === null) {
    const valid = SKILL_TOPICS.map((t) => t.id).join(', ');
    throw new Error(`Unknown skill topic "${topic}". Available topics: ${valid}`);
  }

  const origin = opts?.offline ? '' : String(server || '').trim().replace(/\/+$/, '');
  const relPath = resolved ? `references/${resolved}.md` : 'SKILL.md';

  if (origin) {
    try {
      return await fetchTextWithTimeout(`${origin}/skills/toolbay/${relPath}`);
    } catch {
      // fall back to bundled copy
    }
  }

  const localPath = resolved ? path.join(BUNDLED_SKILL_DIR, 'references', `${resolved}.md`) : BUNDLED_SKILL_PATH;
  let raw;
  try {
    raw = await fs.readFile(localPath, 'utf8');
  } catch (err) {
    if (err && err.code === 'ENOENT') {
      const repoPath = resolved
        ? path.join(REPO_SKILL_DIR, 'references', `${resolved}.md`)
        : path.join(REPO_SKILL_DIR, 'SKILL.md');
      raw = await fs.readFile(repoPath, 'utf8');
    } else {
      throw err;
    }
  }
  return rewriteServerOrigin(raw, server);
}

export async function readSkillManifest(server = '', opts = {}) {
  const origin = opts?.offline ? '' : String(server || '').trim().replace(/\/+$/, '');
  if (origin) {
    try {
      const signal = typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function'
        ? AbortSignal.timeout(3000)
        : undefined;
      const res = await fetch(`${origin}/skills/toolbay/manifest.json`, signal ? { signal } : undefined);
      if (res.ok) {
        return await res.json();
      }
    } catch {
      // fall back to local topic list
    }
  }

  const base = String(server || '').trim().replace(/\/+$/, '');
  return {
    name: 'toolbay',
    bootstrap: true,
    entry_url: base ? `${base}/skills/toolbay/SKILL.md` : '/skills/toolbay/SKILL.md',
    topics: SKILL_TOPICS.map((t) => ({
      id: t.id,
      file: t.file,
      title: t.title,
      when: t.when,
      url: base ? `${base}/skills/toolbay/${t.file}` : `/skills/toolbay/${t.file}`,
    })),
  };
}

export function resolveAgentTargets(agent = 'all', customTarget = '') {
  if (customTarget) {
    const abs = path.resolve(customTarget);
    const dest = abs.endsWith('.md') ? abs : path.join(abs, 'toolbay', 'SKILL.md');
    return [{ agent: 'custom', dest }];
  }

  const home = os.homedir();
  const candidates = [
    { agent: 'claude', dir: path.join(home, '.claude'), dest: path.join(home, '.claude', 'skills', 'toolbay', 'SKILL.md') },
    { agent: 'cursor', dir: path.join(home, '.cursor'), dest: path.join(home, '.cursor', 'skills', 'toolbay', 'SKILL.md') },
    { agent: 'codex', dir: path.join(home, '.codex'), dest: path.join(home, '.codex', 'skills', 'toolbay', 'SKILL.md') },
    {
      agent: 'antigravity',
      dir: path.join(home, '.gemini', 'antigravity-cli'),
      dest: path.join(home, '.gemini', 'antigravity-cli', 'skills', 'toolbay', 'SKILL.md'),
    },
  ];

  const key = String(agent || 'all').toLowerCase();
  if (key !== 'all') {
    const found = candidates.find((c) => c.agent === key);
    if (!found) {
      throw new Error(`Unsupported agent "${agent}". Expected one of: all, claude, cursor, codex, antigravity`);
    }
    return [found];
  }

  return candidates;
}

export async function installSkill({ server = '', agent = 'all', target = '', offline = false }) {
  const effectiveServer = offline ? '' : server;
  const entryContent = await readSkillContent(effectiveServer, '', { offline });
  const refContents = await Promise.all(
    SKILL_TOPICS.map(async (topic) => ({
      id: topic.id,
      content: await readSkillContent(effectiveServer, topic.id, { offline }),
    }))
  );

  const targets = resolveAgentTargets(agent, target);
  const installed = [];

  for (const item of targets) {
    if (!target && item.dir) {
      // Only install into agents whose root directory exists unless specifically requested
      try {
        await fs.access(item.dir);
      } catch {
        continue;
      }
    }
    const skillRoot = path.dirname(item.dest);
    const refsDir = path.join(skillRoot, 'references');
    await fs.mkdir(refsDir, { recursive: true });
    await fs.writeFile(item.dest, entryContent, 'utf8');
    for (const ref of refContents) {
      await fs.writeFile(path.join(refsDir, `${ref.id}.md`), ref.content, 'utf8');
    }
    installed.push(item.dest);
  }

  // Always install at least to ~/.agents/skills/toolbay/SKILL.md if none of the known dirs exist yet
  if (installed.length === 0) {
    const fallbackRoot = path.join(os.homedir(), '.agents', 'skills', 'toolbay');
    const fallback = path.join(fallbackRoot, 'SKILL.md');
    const refsDir = path.join(fallbackRoot, 'references');
    await fs.mkdir(refsDir, { recursive: true });
    await fs.writeFile(fallback, entryContent, 'utf8');
    for (const ref of refContents) {
      await fs.writeFile(path.join(refsDir, `${ref.id}.md`), ref.content, 'utf8');
    }
    installed.push(fallback);
  }

  return installed;
}
