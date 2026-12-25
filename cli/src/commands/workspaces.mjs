import { ToolBayClient } from '../api.mjs';
import {
  VALID_CONNECTION_PROVIDER_TYPES,
  VALID_HTTP_AUTH_TYPES,
  VALID_LLM_PROTOCOLS,
  VALID_MCP_AUTH_TYPES,
  VALID_NOTIFY_CONDITION_KINDS,
  firstStringFlag,
  formatBytes,
  outJSON,
  parseBoolFlag,
  parseHeaderFlags,
  parseJSONArg,
  parseTableWhereFlags,
  requireToken,
  splitList,
} from '../args.mjs';

async function handle_ws({ cmd, positionals, flags, cfg, server }) {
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

  if (sub === 'storage') {
    const wsTarget = positionals[2];
    if (!wsTarget) {
      throw new Error('Usage: toolbay ws storage <ws-slug> [--json]');
    }
    const res = await client.getWorkspaceStorage(wsTarget);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const totals = res.totals || {};
    const quotas = res.quotas || {};
    const apps = Array.isArray(res.apps) ? res.apps : [];
    const tokens = Array.isArray(res.bindings?.api_tokens) ? res.bindings.api_tokens : [];
    const rules = Array.isArray(res.bindings?.notify_rules) ? res.bindings.notify_rules : [];
    const fmtLimit = (v) => (!v || v < 0 ? 'unlimited' : String(v));

    console.log(`${res.workspace_name || wsTarget} (${res.workspace_slug || wsTarget}) storage`);
    console.log(
      `  Total: ${formatBytes(totals.total_bytes ?? 0)}  (CAS=${formatBytes(totals.cas_bytes ?? 0)}, KV=${formatBytes(totals.kv_bytes ?? 0)}, rows=${formatBytes(totals.rows_bytes ?? 0)}, blobs=${formatBytes(totals.blob_bytes ?? 0)}, thumbnails=${formatBytes(totals.thumbnail_bytes ?? 0)})`
    );
    console.log(
      `  Counts: apps=${totals.tool_count ?? 0}, versions=${totals.version_count ?? 0}, rows=${totals.row_count ?? 0}, kv=${totals.kv_count ?? 0}, blobs=${totals.blob_count ?? 0}`
    );
    console.log(
      `  Quotas: max_tools=${fmtLimit(quotas.max_tools)}, max_versions=${fmtLimit(quotas.max_versions)}, max_blob_bytes=${formatBytes(quotas.max_blob_bytes ?? 0)}`
    );
    if (quotas.write_pause_hint) {
      console.log('  Note: writes paused for limit/read-only apps; reads remain available.');
    }
    if (apps.length > 0) {
      console.log('  Apps:');
      for (const app of apps) {
        const ro = app.data_readonly || app.kv_readonly ? ' [ro]' : '';
        console.log(
          `    ${String(app.slug || '').padEnd(24)} ${formatBytes(app.total_bytes ?? 0).padStart(10)}  v${app.active_version ?? 0} (${app.version_count ?? 0} vers)${ro}`
        );
      }
    }
    console.log(`  Bindings: api_tokens=${tokens.length}, notify_rules=${rules.length}`);
    return;
  }

  if (sub === 'quota' && positionals[2]) {
    const wsTarget = positionals[2];
    const patch = {};
    if (flags['max-tools'] !== undefined) {
      const n = Number(flags['max-tools']);
      if (!Number.isInteger(n) || n < -1) throw new Error('--max-tools must be an integer >= -1');
      patch.max_tools = n;
    }
    if (flags['max-versions'] !== undefined) {
      const n = Number(flags['max-versions']);
      if (!Number.isInteger(n) || n < -1) throw new Error('--max-versions must be an integer >= -1');
      patch.max_versions = n;
    }
    if (flags['max-blob-bytes'] !== undefined) {
      const n = Number(flags['max-blob-bytes']);
      if (!Number.isInteger(n) || n < 0) throw new Error('--max-blob-bytes must be an integer >= 0');
      patch.max_blob_bytes = n;
    }
    if (Object.keys(patch).length === 0) {
      throw new Error('Usage: toolbay ws quota <ws-id-or-slug> [--max-tools <n>] [--max-versions <n>] [--max-blob-bytes <n>] [--json]');
    }
    const res = await client.updateWorkspaceQuota(wsTarget, patch);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const w = res.workspace || res;
    console.log(`已更新工作空间配额 (${w.slug || wsTarget})：max_tools=${w.max_tools ?? 0}, max_versions=${w.max_versions ?? 0}, max_blob_bytes=${w.max_blob_bytes ?? 0}`);
    return;
  }

  if (sub === 'private-hosts') {
    const action = positionals[2];
    const wsTarget = positionals[3];

    if (action === 'get' && wsTarget) {
      const res = await client.getWorkspacePrivateHosts(wsTarget);
      if (flags.json) {
        outJSON(res);
        return;
      }
      const grants = Array.isArray(res.private_hosts) ? res.private_hosts : [];
      const effective = Array.isArray(res.effective_hosts) ? res.effective_hosts : [];
      console.log(`工作空间内网主机白名单 (${res.workspace_slug || wsTarget}, id=${res.workspace_id || '-'})`);
      console.log(`  已授权主机 (private_hosts):   ${grants.length > 0 ? grants.join(', ') : '(空)'}`);
      console.log(`  实际生效 (effective_hosts):   ${effective.length > 0 ? effective.join(', ') : '(空)'}`);
      if (Array.isArray(res.platform_pool)) {
        console.log(`  平台内网池 (platform_pool):   ${res.platform_pool.length > 0 ? res.platform_pool.join(', ') : '(空)'}`);
      }
      return;
    }

    if (action === 'set' && wsTarget) {
      const rawHostsFlag = flags.hosts !== undefined ? flags.hosts : flags['allow-host'];
      const positionalHosts = positionals.slice(4);
      let hosts;
      if (rawHostsFlag !== undefined) {
        const s = String(rawHostsFlag).trim().toLowerCase();
        hosts = s === 'none' || s === '' ? [] : splitList(rawHostsFlag);
      } else if (positionalHosts.length > 0) {
        if (positionalHosts.length === 1 && positionalHosts[0].trim().toLowerCase() === 'none') {
          hosts = [];
        } else {
          hosts = splitList(positionalHosts);
        }
      } else {
        throw new Error(
          'Usage: toolbay ws private-hosts set <ws-id-or-slug> (--hosts <h1,h2|none> | <h1,h2|none>) [--json]'
        );
      }
      const res = await client.setWorkspacePrivateHosts(wsTarget, hosts);
      if (flags.json) {
        outJSON(res);
        return;
      }
      const grants = Array.isArray(res.private_hosts) ? res.private_hosts : hosts;
      const effective = Array.isArray(res.effective_hosts) ? res.effective_hosts : grants;
      console.log(`已更新工作空间内网主机白名单 (${res.workspace_slug || wsTarget})：`);
      console.log(`  已授权: ${grants.length > 0 ? grants.join(', ') : '(空)'}`);
      console.log(`  生效集: ${effective.length > 0 ? effective.join(', ') : '(空)'}`);
      return;
    }

    throw new Error(
      'Usage:\n  toolbay ws private-hosts get <ws-id-or-slug> [--json]\n  toolbay ws private-hosts set <ws-id-or-slug> (--hosts <h1,h2|none> | <h1,h2|none>) [--json]'
    );
  }

  throw new Error(
    'Usage:\n  toolbay ws ls [--all] [--json]\n  toolbay ws create --slug <slug> --name <name> [--desc <text>] [--json]\n  toolbay ws show <ws-slug> [--json]\n  toolbay ws storage <ws-slug> [--json]\n  toolbay ws update <ws-slug> [--name <name>] [--desc <text>] [--json]\n  toolbay ws quota <ws-slug> [--max-tools <n>] [--max-versions <n>] [--max-blob-bytes <n>] [--json]\n  toolbay ws private-hosts get <ws-slug> [--json]\n  toolbay ws private-hosts set <ws-slug> --hosts <h1,h2|none> [--json]\n  toolbay ws rm <ws-slug> [--json]\n  toolbay ws members <ws-slug> [--json]\n  toolbay ws member add <ws-slug> (--email <email>|--user-id <id>) --role <owner|admin|developer|viewer> [--json]\n  toolbay ws member role <ws-slug> <user-id> --role <owner|admin|developer|viewer> [--json]\n  toolbay ws member rm <ws-slug> <user-id> [--json]'
  );
}

async function handle_conn({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const client = new ToolBayClient(server, cfg.token);
  const validScopes = ['user', 'workspace', 'platform'];
  const validProviders = VALID_CONNECTION_PROVIDER_TYPES;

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
      console.log('暂无连接器');
      return;
    }
    for (const c of items) {
      const state = c.enabled === false ? 'disabled' : 'enabled';
      const maskedTarget =
        c.config_preview?.url_masked ||
        c.config_preview?.endpoint_url_masked ||
        c.config_preview?.base_url_masked ||
        '';
      const preview = maskedTarget ? `  ${maskedTarget}` : '';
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
    const urlVal =
      firstStringFlag(flags.url) ||
      firstStringFlag(flags['endpoint-url']) ||
      firstStringFlag(flags['base-url']);
    const secretVal = firstStringFlag(flags.secret);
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
        'Usage: toolbay conn add --name <name> --type <feishu_webhook|generic_webhook|upstream_mcp|llm_provider|external_http> --scope <user|workspace|platform> [--workspace <ws-id>] --url <url> [options] [--json]'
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

    let extraHeaders;
    if (flags.headers !== undefined) {
      if (typeof flags.headers !== 'string' || !flags.headers.trim()) {
        throw new Error('--headers requires a JSON object or @file.json');
      }
      extraHeaders = await parseJSONArg(flags.headers, { requireObject: true });
    }
    if (flags.header !== undefined) {
      extraHeaders = { ...(extraHeaders || {}), ...parseHeaderFlags(flags.header, '--header') };
    }

    let configObj;
    if (providerType === 'feishu_webhook') {
      if (!urlVal) throw new Error('--url <feishu-webhook-url> is required for feishu_webhook');
      configObj = { webhook_url: urlVal };
      if (secretVal) configObj.sign_secret = secretVal;
    } else if (providerType === 'generic_webhook') {
      if (!urlVal) throw new Error('--url <webhook-url> is required for generic_webhook');
      configObj = { url: urlVal };
      const hmacSecretVal = typeof flags['hmac-secret'] === 'string' ? flags['hmac-secret'].trim() : secretVal;
      if (hmacSecretVal) {
        configObj.hmac_secret = hmacSecretVal;
        configObj.secret = hmacSecretVal;
      }
      const payloadModeVal = typeof flags['payload-mode'] === 'string' ? flags['payload-mode'].trim() : '';
      if (payloadModeVal) {
        if (payloadModeVal !== 'rendered' && payloadModeVal !== 'raw_event') {
          throw new Error('--payload-mode must be rendered or raw_event');
        }
        configObj.payload_mode = payloadModeVal;
      }
    } else if (providerType === 'upstream_mcp') {
      if (!urlVal) throw new Error('--url <endpoint-url> is required for upstream_mcp');
      configObj = { endpoint_url: urlVal };
      const bearerTok = firstStringFlag(flags['bearer-token']) || firstStringFlag(flags.token);
      const authHeaderName = firstStringFlag(flags['auth-header-name']);
      const authHeaderVal = firstStringFlag(flags['auth-header-value']);
      let authType = firstStringFlag(flags['auth-type']).toLowerCase();
      if (!authType) {
        if (authHeaderName) authType = 'header';
        else if (bearerTok || secretVal) authType = 'bearer';
        else authType = 'none';
      }
      if (!VALID_MCP_AUTH_TYPES.includes(authType)) {
        throw new Error(
          `Invalid --auth-type "${authType}" for upstream_mcp. Expected one of: ${VALID_MCP_AUTH_TYPES.join(', ')}`
        );
      }
      configObj.auth_type = authType;
      if (authType === 'bearer') {
        const tok = bearerTok || secretVal;
        if (tok) configObj.bearer_token = tok;
      } else if (authType === 'header') {
        if (authHeaderName) configObj.auth_header_name = authHeaderName;
        const val = authHeaderVal || secretVal;
        if (val) configObj.auth_header_value = val;
      }
      if (extraHeaders && Object.keys(extraHeaders).length > 0) configObj.headers = extraHeaders;
    } else if (providerType === 'llm_provider') {
      if (!urlVal) throw new Error('--url <base-url> is required for llm_provider');
      const apiKey = firstStringFlag(flags['api-key']) || secretVal;
      if (!apiKey) throw new Error('--api-key <key> (or --secret <key>) is required for llm_provider');
      configObj = { base_url: urlVal, api_key: apiKey };
      const modelVal = firstStringFlag(flags.model) || firstStringFlag(flags['default-model']);
      if (modelVal) configObj.default_model = modelVal;
      const protocolVal = firstStringFlag(flags.protocol).toLowerCase();
      if (protocolVal) {
        if (!VALID_LLM_PROTOCOLS.includes(protocolVal)) {
          throw new Error(
            `Invalid --protocol "${protocolVal}". Expected one of: ${VALID_LLM_PROTOCOLS.join(', ')}`
          );
        }
        configObj.protocol = protocolVal;
      }
      if (extraHeaders && Object.keys(extraHeaders).length > 0) configObj.headers = extraHeaders;
    } else if (providerType === 'external_http') {
      if (!urlVal) throw new Error('--url <base-url> is required for external_http');
      configObj = { base_url: urlVal };
      const bearerTok = firstStringFlag(flags['bearer-token']) || firstStringFlag(flags.token);
      const authHeaderName = firstStringFlag(flags['auth-header-name']);
      const authHeaderVal = firstStringFlag(flags['auth-header-value']);
      const username = firstStringFlag(flags.username);
      const password = firstStringFlag(flags.password);
      let authType = firstStringFlag(flags['auth-type']).toLowerCase();
      if (!authType) {
        if (username || password) authType = 'basic';
        else if (authHeaderName) authType = 'header';
        else if (bearerTok || secretVal) authType = 'bearer';
        else authType = 'none';
      }
      if (!VALID_HTTP_AUTH_TYPES.includes(authType)) {
        throw new Error(
          `Invalid --auth-type "${authType}" for external_http. Expected one of: ${VALID_HTTP_AUTH_TYPES.join(', ')}`
        );
      }
      configObj.auth_type = authType;
      if (authType === 'bearer') {
        const tok = bearerTok || secretVal;
        if (tok) configObj.bearer_token = tok;
      } else if (authType === 'header') {
        if (authHeaderName) configObj.auth_header_name = authHeaderName;
        const val = authHeaderVal || secretVal;
        if (val) configObj.auth_header_value = val;
      } else if (authType === 'basic') {
        if (username) configObj.username = username;
        if (password || secretVal) configObj.password = password || secretVal;
      }
      if (extraHeaders && Object.keys(extraHeaders).length > 0) configObj.headers = extraHeaders;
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
    console.log(`已创建连接器：${c.name} (${c.id})`);
    console.log(`  类型: ${c.provider_type} · 作用域: ${c.scope}`);
    const maskedTarget =
      c.config_preview?.url_masked ||
      c.config_preview?.endpoint_url_masked ||
      c.config_preview?.base_url_masked ||
      '';
    if (maskedTarget) {
      console.log(`  目标: ${maskedTarget}`);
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
    'Usage:\n  toolbay conn ls [--scope user|workspace|platform] [--workspace <ws-id>] [--json]\n  toolbay conn add --name <name> --type <feishu_webhook|generic_webhook|upstream_mcp|llm_provider|external_http> --scope <user|workspace|platform> [--workspace <ws-id>] --url <url> [--secret <sec>] [--api-key <key>] [--model <m>] [--protocol openai_compatible|anthropic] [--auth-type none|bearer|header|basic] [--bearer-token <tok>] [--auth-header-name <k> --auth-header-value <v>] [--username <u> --password <p>] [--header "K: V"] [--desc <text>] [--disable] [--json]\n  toolbay conn toggle <id> --enable|--disable|--enabled true|false [--json]\n  toolbay conn test <id> [--json]\n  toolbay conn rm <id> [--json]'
  );
}

async function handle_notify({ cmd, positionals, flags, cfg, server }) {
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

export const workspacesCommands = {
  'ws': handle_ws,
  'workspace': handle_ws,
  'workspaces': handle_ws,
  'conn': handle_conn,
  'connection': handle_conn,
  'connections': handle_conn,
  'notify': handle_notify,
  'notification': handle_notify,
  'notifications': handle_notify,
};
