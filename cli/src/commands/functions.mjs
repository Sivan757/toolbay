import { ToolBayClient } from '../api.mjs';
import {
  VALID_FUNCTION_AUTH_MODES,
  VALID_FUNCTION_METHODS,
  outJSON,
  parseBoolFlag,
  parseHeaderFlags,
  parseJSONArg,
  parseKeyValueFlags,
  parsePositiveIntFlag,
  parseSecretsFlags,
  readScriptArg,
  requireToken,
  splitList,
} from '../args.mjs';

function parseMethodsFlag(raw) {
  const list = splitList(raw).map((m) => m.toUpperCase());
  if (list.length === 0) {
    throw new Error(`--methods requires one or more of: ${VALID_FUNCTION_METHODS.join(', ')}`);
  }
  const deduped = [];
  for (const m of list) {
    if (!VALID_FUNCTION_METHODS.includes(m)) {
      throw new Error(
        `Invalid HTTP method "${m}" in --methods. Expected subset of: ${VALID_FUNCTION_METHODS.join(', ')}`
      );
    }
    if (!deduped.includes(m)) deduped.push(m);
  }
  return deduped;
}

function parseAuthModeFlag(raw) {
  const val = String(raw || '').trim().toLowerCase();
  if (!VALID_FUNCTION_AUTH_MODES.includes(val)) {
    throw new Error(
      `Invalid --auth "${raw}". Expected one of: ${VALID_FUNCTION_AUTH_MODES.join(', ')}`
    );
  }
  return val;
}

function normalizeRouteFlag(raw) {
  const route = String(raw || '').trim();
  if (!route || !route.startsWith('/') || route.length > 128) {
    throw new Error('--route must start with "/" and be at most 128 characters');
  }
  return route;
}

async function handle_fn({ positionals, flags, cfg, server }) {
  requireToken(cfg);
  const client = new ToolBayClient(server, cfg.token);
  const sub = positionals[1];
  const slug = positionals[2];

  if ((sub === 'caps' || sub === 'capabilities') && slug) {
    const res = await client.getFunctionCapabilities(slug);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const c = res.capabilities || res;
    console.log(`请求函数能力与配额 (${slug}) [profile=${c.runtime_profile || 'strict'}]`);
    console.log(`  启用状态:     ${c.enabled ? 'enabled' : 'disabled'}`);
    console.log(`  应用配额:     最多 ${c.max_per_tool ?? '-'} 个函数 · 全局并发 ${c.max_concurrent ?? '-'}`);
    console.log(`  资源上限:     超时 ${c.default_timeout_seconds ?? '-'}s/${c.max_timeout_seconds ?? '-'}s · 内存 ${c.max_memory_mb ?? '-'} MiB · 脚本 ${c.max_script_bytes ?? '-'} B`);
    console.log(`  网络与流式:   允许主机 <= ${c.max_allowed_hosts ?? '-'} · HTTP <= ${c.max_http_requests ?? '-'} · RPM <= ${c.max_rate_limit_rpm ?? '-'} · 流式空闲 ${c.stream_idle_timeout_seconds ?? '-'}s / 最长 ${c.stream_max_duration_seconds ?? '-'}s`);
    if (Array.isArray(c.workspace_private_hosts) && c.workspace_private_hosts.length > 0) {
      console.log(`  工作区私网授权: ${c.workspace_private_hosts.join(', ')}`);
    }
    return;
  }

  if ((sub === 'ls' || sub === 'list') && slug) {
    const res = await client.listFunctions(slug);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const items = res.items || [];
    if (items.length === 0) {
      console.log(`暂无请求函数 (${slug})`);
      return;
    }
    console.log(`请求函数 (${slug}，共 ${items.length} 个)：`);
    for (const fn of items) {
      const state = fn.enabled ? 'on' : 'off';
      const status = fn.last_status || 'never';
      const methods = Array.isArray(fn.methods) && fn.methods.length > 0 ? fn.methods.join(',') : 'POST';
      console.log(
        `  ${fn.id}  [${state}/${status}]  ${methods.padEnd(11)} ${String(fn.route || '/').padEnd(20)} auth=${fn.auth_mode || 'visitor'}  ${fn.name}`
      );
    }
    return;
  }

  if ((sub === 'show' || sub === 'get') && slug && positionals[3]) {
    const id = positionals[3];
    const res = await client.getFunction(slug, id);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const fn = res.function || res;
    console.log(`${fn.name} (${fn.id}) @ ${slug}`);
    console.log(`  Route:    ${Array.isArray(fn.methods) ? fn.methods.join(',') : 'POST'} ${fn.route}`);
    console.log(`  Auth:     ${fn.auth_mode || 'visitor'} · State: ${fn.enabled ? 'enabled' : 'disabled'}`);
    console.log(`  Limits:   timeout=${fn.timeout_seconds ?? '-'}s · memory=${fn.memory_limit_mb ?? '-'}MB · rpm=${fn.rate_limit_rpm ?? '-'} · max_http=${fn.max_http_requests ?? '-'}`);
    console.log(`  Hosts:    ${Array.isArray(fn.allowed_hosts) && fn.allowed_hosts.length > 0 ? fn.allowed_hosts.join(', ') : '(deny-all)'}`);
    if (fn.last_status) {
      console.log(`  Last Run: ${fn.last_status} (${fn.last_duration_ms ?? 0}ms) @ ${fn.last_invoked_at || '-'}${fn.last_error ? ` · err=${fn.last_error}` : ''}`);
    }
    return;
  }

  if ((sub === 'add' || sub === 'create') && slug) {
    const name = typeof flags.name === 'string' ? flags.name.trim() : '';
    const rawRoute = typeof flags.route === 'string' ? flags.route.trim() : '';
    const script = await readScriptArg(flags);
    if (!name || !rawRoute || !script) {
      throw new Error(
        'Usage: toolbay fn add <slug> --name <name> --route </path> (--script <file|-> | --code "<js>") [--methods GET,POST] [--auth public|visitor|workspace|token] [--allow-host <h1,h2>] [--secret K=V] [--timeout <sec>] [--memory <mb>] [--max-http <n>] [--rpm <n>] [--debug-logs true|false] [--desc <text>] [--disable] [--json]'
      );
    }
    const route = normalizeRouteFlag(rawRoute);
    const payload = {
      name,
      route,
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
    if (flags.methods !== undefined) {
      payload.methods = parseMethodsFlag(flags.methods);
    }
    if (flags.auth !== undefined) {
      payload.auth_mode = parseAuthModeFlag(flags.auth);
    }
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
    if (flags.rpm !== undefined) {
      payload.rate_limit_rpm = parsePositiveIntFlag(flags.rpm, '--rpm');
    }
    if (flags['debug-logs'] !== undefined) {
      payload.debug_logs = parseBoolFlag(flags['debug-logs'], '--debug-logs');
    }

    const res = await client.createFunction(slug, payload);
    if (flags.json) {
      outJSON(res);
    } else {
      const fn = res.function || res;
      console.log(`已创建请求函数: ${fn.id} (${fn.name})  /_fn/${slug}${fn.route}  [${fn.auth_mode || 'visitor'}]`);
    }
    return;
  }

  if (sub === 'update' && slug && positionals[3]) {
    const id = positionals[3];
    const patch = {};
    if (typeof flags.name === 'string') patch.name = flags.name.trim();
    if (typeof flags.desc === 'string') patch.description = flags.desc;
    else if (typeof flags.description === 'string') patch.description = flags.description;
    if (typeof flags.route === 'string') patch.route = normalizeRouteFlag(flags.route);
    if (flags.methods !== undefined) patch.methods = parseMethodsFlag(flags.methods);
    if (flags.auth !== undefined) patch.auth_mode = parseAuthModeFlag(flags.auth);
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
    if (flags.rpm !== undefined) {
      patch.rate_limit_rpm = parsePositiveIntFlag(flags.rpm, '--rpm');
    }
    if (flags['debug-logs'] !== undefined) {
      patch.debug_logs = parseBoolFlag(flags['debug-logs'], '--debug-logs');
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
    const res = await client.updateFunction(slug, id, patch);
    if (flags.json) {
      outJSON(res);
    } else {
      const fn = res.function || res;
      console.log(`已更新请求函数: ${fn.id} (${fn.name})`);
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
      throw new Error('Usage: toolbay fn toggle <slug> <fn-id> (--enable|--disable|--enabled true|false) [--json]');
    }
    const res = await client.updateFunction(slug, id, { enabled });
    if (flags.json) {
      outJSON(res);
    } else {
      const fn = res.function || res;
      console.log(`已${enabled ? '启用' : '停用'}请求函数: ${fn.id || id}`);
    }
    return;
  }

  if (sub === 'test' && slug && positionals[3]) {
    const id = positionals[3];
    const reqBody = {};
    if (typeof flags.method === 'string' && flags.method.trim()) {
      const m = flags.method.trim().toUpperCase();
      if (!VALID_FUNCTION_METHODS.includes(m)) {
        throw new Error(`Invalid --method "${flags.method}". Expected one of: ${VALID_FUNCTION_METHODS.join(', ')}`);
      }
      reqBody.method = m;
    }
    if (typeof flags.path === 'string' && flags.path.trim()) {
      reqBody.path = flags.path.trim();
    }
    if (flags.query !== undefined) {
      reqBody.query = parseKeyValueFlags(flags.query, '--query');
    }
    if (flags.header !== undefined) {
      reqBody.headers = parseHeaderFlags(flags.header, '--header');
    }
    const jsonArg = flags.data !== undefined ? flags.data : flags.input;
    if (jsonArg !== undefined) {
      if (typeof jsonArg !== 'string' || !jsonArg.trim()) {
        throw new Error('--data / --input requires a JSON payload or @file.json');
      }
      reqBody.json = await parseJSONArg(jsonArg);
    } else if (typeof flags.body === 'string') {
      reqBody.body = flags.body;
    }
    if (flags['dry-run']) {
      reqBody.dry_run = true;
    }

    const res = await client.testFunction(slug, id, reqBody);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const r = res.result || res;
    console.log(
      `[${r.status || 'ok'}] HTTP ${r.http_status ?? 200} · 耗时 ${r.duration_ms ?? 0}ms · 峰值内存 ${r.memory_peak_kb ?? 0} KB · HTTP ${r.http_requests ?? 0} 次`
    );
    if (r.stream_directive) {
      const sd = r.stream_directive;
      console.log(
        `Stream Directive: ${sd.method || 'POST'} ${sd.url || '-'} (mode=${sd.mode || 'sse'}, idle=${sd.idle_timeout_ms ?? '-'}ms)`
      );
    }
    if (r.error) console.log(`Error: ${r.error}`);
    if (r.json !== undefined && r.json !== null) {
      console.log('JSON:', JSON.stringify(r.json, null, 2));
    } else if (r.body) {
      console.log('Body:\n' + r.body);
    }
    if (r.logs) console.log('Logs:\n' + r.logs);
    return;
  }

  if (sub === 'logs' && slug) {
    const id = positionals[3] || '';
    const limit =
      flags.limit !== undefined ? parsePositiveIntFlag(flags.limit, '--limit', { min: 1, max: 200 }) : 50;
    const functionId = typeof flags.function === 'string' ? flags.function.trim() : '';
    const status = typeof flags.status === 'string' ? flags.status.trim() : '';
    const res = await client.listFunctionLogs(slug, id, { limit, functionId, status });
    if (flags.json) {
      outJSON(res);
      return;
    }
    const items = res.items || [];
    if (items.length === 0) {
      console.log(`暂无函数调用日志 (${slug}${id ? `/${id}` : ''})`);
      return;
    }
    for (const row of items) {
      const streamTag = row.streamed ? ' [stream]' : '';
      const errPart = row.error ? `  err=${row.error}` : '';
      console.log(
        `${row.created || '-'}  [${row.status || '-'}]  ${row.method || 'POST'} ${row.route || '/'}  http=${row.http_status ?? 0}  ${row.duration_ms ?? 0}ms  ${row.memory_peak_kb ?? 0}KB${streamTag}${errPart}`
      );
    }
    return;
  }

  if ((sub === 'rm' || sub === 'delete') && slug && positionals[3]) {
    const id = positionals[3];
    const res = await client.deleteFunction(slug, id);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已删除请求函数: ${id}`);
    }
    return;
  }

  throw new Error(
    'Usage:\n' +
      '  toolbay fn ls <slug> [--json]\n' +
      '  toolbay fn show <slug> <fn-id> [--json]\n' +
      '  toolbay fn caps <slug> [--json]\n' +
      '  toolbay fn add <slug> --name <name> --route </path> (--script <file|-> | --code "<js>") [--methods GET,POST] [--auth public|visitor|workspace|token] [--allow-host <h1,h2>] [--secret K=V] [--timeout <sec>] [--memory <mb>] [--max-http <n>] [--rpm <n>] [--debug-logs true|false] [--desc <text>] [--disable] [--json]\n' +
      '  toolbay fn update <slug> <fn-id> [flags] [--json]\n' +
      '  toolbay fn toggle <slug> <fn-id> (--enable|--disable|--enabled true|false) [--json]\n' +
      '  toolbay fn test <slug> <fn-id> [--method POST] [--path </subpath>] [--query k=v] [--header K:V] [--data <json|@file> | --body <text>] [--dry-run] [--json]\n' +
      '  toolbay fn logs <slug> [fn-id] [--function <fn-id>] [--status <status>] [--limit <n>] [--json]\n' +
      '  toolbay fn rm <slug> <fn-id> [--json]'
  );
}

export const functionsCommands = Object.freeze({
  fn: handle_fn,
  function: handle_fn,
  functions: handle_fn,
});
