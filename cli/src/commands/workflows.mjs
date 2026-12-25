import { ToolBayClient } from '../api.mjs';
import {
  outJSON,
  parseBoolFlag,
  parseJSONArg,
  parsePositiveIntFlag,
  parseSecretsFlags,
  readScriptArg,
  requireToken,
  splitList,
} from '../args.mjs';

async function handle_wf({ positionals, flags, cfg, server }) {
  requireToken(cfg);
  const client = new ToolBayClient(server, cfg.token);
  const sub = positionals[1];
  const slug = positionals[2];

  if ((sub === 'caps' || sub === 'capabilities') && slug) {
    const res = await client.getWorkflowCapabilities(slug);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const c = res.capabilities || res;
    console.log(`持久化工作流能力与配额 (${slug}) [profile=${c.runtime_profile || 'strict'}]`);
    console.log(`  启用状态: ${c.enabled ? 'enabled' : 'disabled'}`);
    console.log(`  配额上限: 每应用 ${c.max_per_tool ?? '-'} 个 · 并发 ${c.max_concurrent ?? '-'} · 单次步数 <= ${c.max_steps_per_run ?? '-'} · 最长休眠 ${c.max_sleep_days ?? '-'} 天`);
    console.log(`  资源上限: 超时 ${c.max_timeout_seconds ?? '-'}s · 内存 ${c.max_memory_mb ?? '-'} MiB · 脚本 ${c.max_script_bytes ?? '-'} B`);
    return;
  }

  if ((sub === 'ls' || sub === 'list') && slug) {
    const res = await client.listWorkflows(slug);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const items = res.items || [];
    if (items.length === 0) {
      console.log(`暂无持久化工作流 (${slug})`);
      return;
    }
    console.log(`持久化工作流 (${slug}，共 ${items.length} 个)：`);
    for (const wf of items) {
      const state = wf.enabled ? 'on' : 'off';
      const status = wf.last_status || 'never';
      const lastRun = wf.last_run_at ? `  last=${wf.last_run_at}` : '';
      console.log(`  ${wf.id}  [${state}/${status}]  ${wf.name}${lastRun}`);
    }
    return;
  }

  if ((sub === 'show' || sub === 'get') && slug && positionals[3]) {
    const id = positionals[3];
    const res = await client.getWorkflow(slug, id);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const wf = res.workflow || res;
    console.log(`${wf.name} (${wf.id}) @ ${slug}`);
    console.log(`  State:  ${wf.enabled ? 'enabled' : 'disabled'} · Last: ${wf.last_status || 'never'}`);
    console.log(`  Limits: timeout=${wf.timeout_seconds ?? '-'}s · memory=${wf.memory_limit_mb ?? '-'}MB · max_http=${wf.max_http_requests ?? '-'}`);
    console.log(`  Hosts:  ${Array.isArray(wf.allowed_hosts) && wf.allowed_hosts.length > 0 ? wf.allowed_hosts.join(', ') : '(deny-all)'}`);
    if (wf.last_error) console.log(`  Error:  ${wf.last_error}`);
    return;
  }

  if ((sub === 'add' || sub === 'create') && slug) {
    const name = typeof flags.name === 'string' ? flags.name.trim() : '';
    const script = await readScriptArg(flags);
    if (!name || !script) {
      throw new Error(
        'Usage: toolbay wf add <slug> --name <name> (--script <file|-> | --code "<js>") [--allow-host <h1,h2>] [--secret K=V] [--timeout <sec>] [--memory <mb>] [--max-http <n>] [--desc <text>] [--disable] [--json]'
      );
    }
    const payload = {
      name,
      script,
      enabled: !flags.disable,
    };
    const desc =
      typeof flags.desc === 'string'
        ? flags.desc
        : typeof flags.description === 'string'
          ? flags.description
          : '';
    if (desc) payload.description = desc;
    if (flags['allow-host'] !== undefined) {
      const raw = String(flags['allow-host']).trim().toLowerCase();
      payload.allowed_hosts = raw === 'none' || raw === '' ? [] : splitList(flags['allow-host']);
    }
    if (flags.secret !== undefined) {
      payload.secrets = parseSecretsFlags(flags.secret);
    }
    if (flags.timeout !== undefined) {
      payload.timeout_seconds = parsePositiveIntFlag(flags.timeout, '--timeout');
    }
    if (flags.memory !== undefined) {
      payload.memory_limit_mb = parsePositiveIntFlag(flags.memory, '--memory');
    }
    if (flags['max-http'] !== undefined) {
      payload.max_http_requests = parsePositiveIntFlag(flags['max-http'], '--max-http');
    }

    const res = await client.createWorkflow(slug, payload);
    if (flags.json) {
      outJSON(res);
    } else {
      const wf = res.workflow || res;
      console.log(`已创建持久化工作流: ${wf.id} (${wf.name})`);
    }
    return;
  }

  if (sub === 'update' && slug && positionals[3]) {
    const id = positionals[3];
    const patch = {};
    if (typeof flags.name === 'string') patch.name = flags.name.trim();
    if (typeof flags.desc === 'string') patch.description = flags.desc;
    else if (typeof flags.description === 'string') patch.description = flags.description;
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
    if (flags.timeout !== undefined) {
      patch.timeout_seconds = parsePositiveIntFlag(flags.timeout, '--timeout');
    }
    if (flags.memory !== undefined) {
      patch.memory_limit_mb = parsePositiveIntFlag(flags.memory, '--memory');
    }
    if (flags['max-http'] !== undefined) {
      patch.max_http_requests = parsePositiveIntFlag(flags['max-http'], '--max-http');
    }
    if (flags.enable && flags.disable) {
      throw new Error('Cannot combine --enable and --disable');
    }
    if (flags.enable) patch.enabled = true;
    if (flags.disable) patch.enabled = false;
    if (flags.enabled !== undefined) patch.enabled = parseBoolFlag(flags.enabled, '--enabled');

    if (Object.keys(patch).length === 0) {
      throw new Error('Specify at least one field to update');
    }
    const res = await client.updateWorkflow(slug, id, patch);
    if (flags.json) {
      outJSON(res);
    } else {
      const wf = res.workflow || res;
      console.log(`已更新持久化工作流: ${wf.id} (${wf.name})`);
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
    else {
      throw new Error('Usage: toolbay wf toggle <slug> <wf-id> (--enable|--disable|--enabled true|false) [--json]');
    }
    const res = await client.updateWorkflow(slug, id, { enabled });
    if (flags.json) {
      outJSON(res);
    } else {
      const wf = res.workflow || res;
      console.log(`已${enabled ? '启用' : '停用'}持久化工作流: ${wf.id || id}`);
    }
    return;
  }

  if (sub === 'run' && slug && positionals[3]) {
    const id = positionals[3];
    const reqBody = {};
    const inputArg = flags.input !== undefined ? flags.input : flags.data;
    if (inputArg !== undefined) {
      if (typeof inputArg !== 'string' || !inputArg.trim()) {
        throw new Error('--input requires a JSON value or @file.json');
      }
      reqBody.input = await parseJSONArg(inputArg);
    }
    const res = await client.runWorkflow(slug, id, reqBody);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const r = res.run || res;
    console.log(`已触发工作流实例: ${r.id} [${r.status}] steps=${r.steps_completed ?? 0}`);
    if (r.wake_at) console.log(`  唤醒时间: ${r.wake_at}`);
    if (r.waiting_event_key) console.log(`  等待事件: ${r.waiting_event_key}`);
    if (r.output_json !== undefined && r.output_json !== null) {
      console.log('Output:', JSON.stringify(r.output_json, null, 2));
    }
    if (r.error) console.log(`Error: ${r.error}`);
    return;
  }

  if (sub === 'runs' && slug && positionals[3]) {
    const id = positionals[3];
    const runId = positionals[4];
    if (runId) {
      const res = await client.getWorkflowRun(slug, id, runId);
      if (flags.json) {
        outJSON(res);
        return;
      }
      const r = res.run || {};
      const steps = Array.isArray(res.steps) ? res.steps : [];
      console.log(`工作流运行详情: ${r.id || runId} [${r.status || '-'}] steps=${r.steps_completed ?? steps.length}`);
      if (r.wake_at) console.log(`  wake_at: ${r.wake_at}`);
      if (r.waiting_event_key) console.log(`  waiting_event_key: ${r.waiting_event_key}`);
      if (r.error) console.log(`  error: ${r.error}`);
      if (steps.length > 0) {
        console.log('  Steps:');
        for (const st of steps) {
          const extra = st.event_key
            ? ` event=${st.event_key}`
            : st.wake_at
              ? ` wake=${st.wake_at}`
              : '';
          const err = st.error ? ` err=${st.error}` : '';
          console.log(
            `    - ${st.step_key}  [${st.kind}/${st.status}]  ${st.duration_ms ?? 0}ms  attempts=${st.attempts ?? 1}${extra}${err}`
          );
        }
      }
      return;
    }

    const limit =
      flags.limit !== undefined ? parsePositiveIntFlag(flags.limit, '--limit', { min: 1, max: 200 }) : 30;
    const res = await client.listWorkflowRuns(slug, id, limit);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const items = res.items || [];
    if (items.length === 0) {
      console.log(`暂无工作流运行记录 (${slug}/${id})`);
      return;
    }
    for (const r of items) {
      const extra = r.waiting_event_key
        ? `  wait=${r.waiting_event_key}`
        : r.wake_at
          ? `  wake=${r.wake_at}`
          : '';
      const err = r.error ? `  err=${r.error}` : '';
      console.log(
        `${r.created || '-'}  ${r.id}  [${r.status}]  steps=${r.steps_completed ?? 0}${extra}${err}`
      );
    }
    return;
  }

  if (sub === 'cancel' && slug && positionals[3] && positionals[4]) {
    const id = positionals[3];
    const runId = positionals[4];
    const res = await client.cancelWorkflowRun(slug, id, runId);
    if (flags.json) {
      outJSON(res);
    } else {
      const r = res.run || res;
      console.log(`已取消工作流实例: ${r.id || runId} [${r.status || 'cancelled'}]`);
    }
    return;
  }

  if (sub === 'signal' && slug) {
    const eventKey =
      typeof flags.event === 'string' && flags.event.trim()
        ? flags.event.trim()
        : typeof flags['event-key'] === 'string' && flags['event-key'].trim()
          ? flags['event-key'].trim()
          : positionals[3]
            ? String(positionals[3]).trim()
            : '';
    if (!eventKey) {
      throw new Error(
        'Usage: toolbay wf signal <slug> (--event <event-key> | <event-key>) [--payload <json|@file>] [--run <run-id>] [--json]'
      );
    }
    const payload = { event_key: eventKey };
    const rawPayload = flags.payload !== undefined ? flags.payload : flags.data;
    if (rawPayload !== undefined) {
      if (typeof rawPayload !== 'string' || !rawPayload.trim()) {
        throw new Error('--payload requires a JSON value or @file.json');
      }
      payload.payload = await parseJSONArg(rawPayload);
    }
    const runId =
      typeof flags.run === 'string' && flags.run.trim()
        ? flags.run.trim()
        : typeof flags['run-id'] === 'string' && flags['run-id'].trim()
          ? flags['run-id'].trim()
          : '';
    if (runId) payload.run_id = runId;

    const res = await client.signalWorkflow(slug, payload);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已发送工作流信号 (${slug}): event=${eventKey} · 唤醒实例数=${res.matched ?? 0}`);
    }
    return;
  }

  if ((sub === 'rm' || sub === 'delete') && slug && positionals[3]) {
    const id = positionals[3];
    const res = await client.deleteWorkflow(slug, id);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已删除持久化工作流: ${id}`);
    }
    return;
  }

  throw new Error(
    'Usage:\n' +
      '  toolbay wf ls <slug> [--json]\n' +
      '  toolbay wf show <slug> <wf-id> [--json]\n' +
      '  toolbay wf caps <slug> [--json]\n' +
      '  toolbay wf add <slug> --name <name> (--script <file|-> | --code "<js>") [--allow-host <h1,h2>] [--secret K=V] [--timeout <sec>] [--memory <mb>] [--max-http <n>] [--desc <text>] [--disable] [--json]\n' +
      '  toolbay wf update <slug> <wf-id> [flags] [--json]\n' +
      '  toolbay wf toggle <slug> <wf-id> (--enable|--disable|--enabled true|false) [--json]\n' +
      '  toolbay wf run <slug> <wf-id> [--input <json|@file>] [--json]\n' +
      '  toolbay wf runs <slug> <wf-id> [run-id] [--limit <n>] [--json]\n' +
      '  toolbay wf cancel <slug> <wf-id> <run-id> [--json]\n' +
      '  toolbay wf signal <slug> --event <event-key> [--payload <json|@file>] [--run <run-id>] [--json]\n' +
      '  toolbay wf rm <slug> <wf-id> [--json]'
  );
}

export const workflowsCommands = Object.freeze({
  wf: handle_wf,
  workflow: handle_wf,
  workflows: handle_wf,
});
