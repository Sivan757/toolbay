import fs from 'node:fs/promises';
import path from 'node:path';
import { ToolBayClient } from '../api.mjs';
import { outJSON, parseBoolFlag, requireToken } from '../args.mjs';

function splitList(raw) {
  const arr = Array.isArray(raw) ? raw : raw ? [raw] : [];
  const out = [];
  for (const item of arr) {
    for (const part of String(item).split(',')) {
      const s = part.trim();
      if (s) out.push(s);
    }
  }
  return out;
}

function parseSecretsFlags(raw) {
  const arr = Array.isArray(raw) ? raw : raw ? [raw] : [];
  const out = {};
  for (const item of arr) {
    const str = String(item);
    const idx = str.indexOf('=');
    if (idx <= 0) {
      throw new Error(`Invalid --secret "${str}". Expected KEY=VALUE.`);
    }
    out[str.slice(0, idx).trim()] = str.slice(idx + 1);
  }
  return out;
}

async function readScriptArg(flags) {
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

async function handle_job({ positionals, flags, cfg, server }) {
  requireToken(cfg);
  const client = new ToolBayClient(server, cfg.token);
  const sub = positionals[1];
  const slug = positionals[2];

  if (sub === 'ls' && slug) {
    const res = await client.listJobs(slug);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const items = res.items || [];
    if (items.length === 0) {
      console.log(`暂无受控定时脚本 (${slug})`);
      return;
    }
    console.log(`受控定时脚本 (${slug}，共 ${items.length} 个)：`);
    for (const j of items) {
      const status = j.last_status || 'never';
      const state = j.enabled ? 'on' : 'off';
      console.log(
        `  ${j.id}  [${state}/${status}]  ${j.cron_expr} (${j.timezone})  ${j.name}`
      );
    }
    return;
  }

  if (sub === 'add' && slug) {
    const name = typeof flags.name === 'string' ? flags.name.trim() : '';
    const cronExpr = typeof flags.cron === 'string' ? flags.cron.trim() : '';
    const script = await readScriptArg(flags);
    if (!name || !cronExpr || !script) {
      throw new Error(
        'Usage: toolbay job add <slug> --name <name> --cron "<5-field>" (--script <file|-> | --code "<js>") [--tz Asia/Shanghai] [--allow-host <h1,h2>] [--secret K=V] [--timeout <sec>] [--memory <mb>] [--max-http <n>] [--desc <text>] [--disable] [--json]'
      );
    }
    const payload = {
      name,
      description: typeof flags.desc === 'string' ? flags.desc : '',
      enabled: !flags.disable,
      cron_expr: cronExpr,
      timezone: typeof flags.tz === 'string' && flags.tz.trim() ? flags.tz.trim() : 'Asia/Shanghai',
      script,
      allowed_hosts: splitList(flags['allow-host']),
      secrets: parseSecretsFlags(flags.secret),
    };
    if (flags.timeout !== undefined) payload.timeout_seconds = Number(flags.timeout);
    if (flags.memory !== undefined) payload.memory_limit_mb = Number(flags.memory);
    if (flags['max-http'] !== undefined) payload.max_http_requests = Number(flags['max-http']);

    const res = await client.createJob(slug, payload);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已创建定时脚本: ${res.job.id} (${res.job.name})  下次执行: ${res.job.next_run_at || '-'}`);
    }
    return;
  }

  if (sub === 'update' && slug && positionals[3]) {
    const id = positionals[3];
    const patch = {};
    if (typeof flags.name === 'string') patch.name = flags.name.trim();
    if (typeof flags.desc === 'string') patch.description = flags.desc;
    if (typeof flags.cron === 'string') patch.cron_expr = flags.cron.trim();
    if (typeof flags.tz === 'string') patch.timezone = flags.tz.trim();
    const script = await readScriptArg(flags);
    if (script !== undefined) patch.script = script;
    if (flags['allow-host'] !== undefined) {
      const raw = String(flags['allow-host']).trim().toLowerCase();
      patch.allowed_hosts = raw === 'none' || raw === '' ? [] : splitList(flags['allow-host']);
    }
    if (flags.secret !== undefined) {
      patch.secrets = parseSecretsFlags(flags.secret);
    }
    if (flags['del-secret'] !== undefined) {
      patch.delete_secrets = splitList(flags['del-secret']);
    }
    if (flags.timeout !== undefined) patch.timeout_seconds = Number(flags.timeout);
    if (flags.memory !== undefined) patch.memory_limit_mb = Number(flags.memory);
    if (flags['max-http'] !== undefined) patch.max_http_requests = Number(flags['max-http']);
    if (flags.enable) patch.enabled = true;
    if (flags.disable) patch.enabled = false;
    if (flags.enabled !== undefined) patch.enabled = parseBoolFlag(flags.enabled, '--enabled');

    const res = await client.updateJob(slug, id, patch);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已更新定时脚本: ${res.job.id} (${res.job.name})`);
    }
    return;
  }

  if (sub === 'toggle' && slug && positionals[3]) {
    const id = positionals[3];
    let enabled;
    if (flags.enable) enabled = true;
    else if (flags.disable) enabled = false;
    else if (flags.enabled !== undefined) enabled = parseBoolFlag(flags.enabled, '--enabled');
    else throw new Error('Usage: toolbay job toggle <slug> <job-id> (--enable|--disable|--enabled true|false) [--json]');
    const res = await client.updateJob(slug, id, { enabled });
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已${enabled ? '启用' : '暂停'}定时脚本: ${res.job.id}`);
    }
    return;
  }

  if (sub === 'run' && slug && positionals[3]) {
    const id = positionals[3];
    const dryRun = Boolean(flags['dry-run']);
    const res = await client.runJob(slug, id, dryRun);
    if (flags.json) {
      outJSON(res);
    } else {
      const r = res.run;
      console.log(
        `[${r.status}]${r.dry_run ? ' (dry-run)' : ''} 耗时 ${r.duration_ms}ms · 峰值内存 ${r.memory_peak_kb} KB · HTTP ${r.http_requests} 次`
      );
      if (r.error) console.log(`Error: ${r.error}`);
      if (r.result_json !== undefined && r.result_json !== null) {
        console.log('Result:', JSON.stringify(r.result_json, null, 2));
      }
      if (r.logs) console.log('Logs:\n' + r.logs);
    }
    return;
  }

  if (sub === 'logs' && slug && positionals[3]) {
    const id = positionals[3];
    const limit = flags.limit !== undefined ? Number(flags.limit) : 20;
    const res = await client.listJobRuns(slug, id, limit);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const items = res.items || [];
    if (items.length === 0) {
      console.log(`暂无运行记录 (${slug}/${id})`);
      return;
    }
    for (const r of items) {
      console.log(
        `${r.created}  [${r.status}]  ${r.trigger_source}${r.dry_run ? '/dry' : ''}  ${r.duration_ms}ms  ${r.memory_peak_kb}KB  http=${r.http_requests}${r.error ? `  err=${r.error}` : ''}`
      );
    }
    return;
  }

  if (sub === 'rm' && slug && positionals[3]) {
    const id = positionals[3];
    const res = await client.deleteJob(slug, id);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已删除定时脚本: ${id}`);
    }
    return;
  }

  throw new Error(
    'Usage:\n  toolbay job ls <slug> [--json]\n  toolbay job add <slug> --name <name> --cron "<5-field>" (--script <file|-> | --code "<js>") [--tz Asia/Shanghai] [--allow-host <h1,h2>] [--secret K=V] [--json]\n  toolbay job update <slug> <job-id> [flags] [--json]\n  toolbay job toggle <slug> <job-id> (--enable|--disable|--enabled true|false) [--json]\n  toolbay job run <slug> <job-id> [--dry-run] [--json]\n  toolbay job logs <slug> <job-id> [--limit <n>] [--json]\n  toolbay job rm <slug> <job-id> [--json]'
  );
}

export const jobsCommands = Object.freeze({
  job: handle_job,
  jobs: handle_job,
});
