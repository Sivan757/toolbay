import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';

export const DEFAULT_SERVER = 'https://toolbay.kapukapu.cn';

export function getConfigPath() {
  if (process.env.TOOLBAY_CONFIG_PATH) {
    return path.resolve(process.env.TOOLBAY_CONFIG_PATH);
  }
  return path.join(os.homedir(), '.config', 'toolbay', 'config.json');
}

export function normalizeServerURL(raw) {
  const v = String(raw || '').trim();
  if (!v) return DEFAULT_SERVER;
  return v.replace(/\/+$/, '');
}

export async function loadConfig() {
  const cfgPath = getConfigPath();
  let stored = {};
  try {
    const raw = await fs.readFile(cfgPath, 'utf8');
    stored = JSON.parse(raw);
  } catch {
    stored = {};
  }
  return {
    server: normalizeServerURL(process.env.TOOLBAY_SERVER || stored.server || DEFAULT_SERVER),
    token: String(process.env.TOOLBAY_TOKEN || stored.token || ''),
    user: stored.user || null,
    configPath: cfgPath,
  };
}

export async function saveConfig(next) {
  const cfgPath = getConfigPath();
  await fs.mkdir(path.dirname(cfgPath), { recursive: true, mode: 0o700 });
  const payload = {
    server: normalizeServerURL(next.server),
    token: String(next.token || ''),
    user: next.user || null,
    updatedAt: new Date().toISOString(),
  };
  await fs.writeFile(cfgPath, `${JSON.stringify(payload, null, 2)}\n`, { mode: 0o600 });
  try {
    await fs.chmod(cfgPath, 0o600);
  } catch {
    // ignore on platforms without POSIX chmod
  }
  return cfgPath;
}

export async function clearConfig() {
  const cfgPath = getConfigPath();
  try {
    await fs.unlink(cfgPath);
  } catch {
    // ignore if missing
  }
  return cfgPath;
}
