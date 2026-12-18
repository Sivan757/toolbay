import fs from 'node:fs/promises';
import path from 'node:path';
import { ToolBayClient } from '../api.mjs';
import { outJSON, parseBoolFlag, parseJSONArg, requireToken } from '../args.mjs';

async function handle_api({ cmd, positionals, flags, cfg, server }) {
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

async function handle_webhook({ cmd, positionals, flags, cfg, server }) {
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

export const integrationsCommands = {
  'api': handle_api,
  'webhook': handle_webhook,
};
