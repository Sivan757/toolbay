import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const BUNDLED_SKILL_PATH = path.resolve(__dirname, '..', 'skills', 'toolbay', 'SKILL.md');

export async function readSkillContent(server = '') {
  if (server) {
    try {
      const res = await fetch(`${server.replace(/\/+$/, '')}/skills/toolbay/SKILL.md`);
      if (res.ok) {
        return await res.text();
      }
    } catch {
      // fall back to bundled copy
    }
  }
  const raw = await fs.readFile(BUNDLED_SKILL_PATH, 'utf8');
  if (server) {
    return raw.replaceAll('https://toolbay.kapukapu.cn', server.replace(/\/+$/, ''));
  }
  return raw;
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

export async function installSkill({ server = '', agent = 'all', target = '' }) {
  const content = await readSkillContent(server);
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
    await fs.mkdir(path.dirname(item.dest), { recursive: true });
    await fs.writeFile(item.dest, content, 'utf8');
    installed.push(item.dest);
  }

  // Always install at least to ~/.agents/skills/toolbay/SKILL.md if none of the known dirs exist yet
  if (installed.length === 0) {
    const fallback = path.join(os.homedir(), '.agents', 'skills', 'toolbay', 'SKILL.md');
    await fs.mkdir(path.dirname(fallback), { recursive: true });
    await fs.writeFile(fallback, content, 'utf8');
    installed.push(fallback);
  }

  return installed;
}
