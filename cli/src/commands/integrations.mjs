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
      const endpoint = act.path || `/api/v2/apps/${slug}/actions/${name}`;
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

export const integrationsCommands = {
  'api': handle_api,
};
