import { ToolBayClient } from '../api.mjs';
import { clearConfig, saveConfig } from '../config.mjs';
import { loginWithDevice, loginWithPKCE } from '../oauth.mjs';
import { compareSemver } from '../skill.mjs';
import { outJSON, readCliVersion, requireToken } from '../args.mjs';

async function handle_login({ cmd, positionals, flags, cfg, server }) {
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

async function handle_logout({ cmd, positionals, flags, cfg, server }) {
  const removed = await clearConfig();
  console.log(`已退出登录并清理配置：${removed}`);
  return;
}

async function handle_whoami({ cmd, positionals, flags, cfg, server }) {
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

async function handle_token({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const client = new ToolBayClient(server, cfg.token);
  if (sub === 'ls') {
    const res = await client.listTokens({ all: Boolean(flags.all) });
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
      const ownerInfo =
        flags.all && (tok.owner_name || tok.owner_id)
          ? `  owner=${tok.owner_name || tok.owner_id}`
          : '';
      const lastUsed = tok.last_used_at ? `  最近使用: ${tok.last_used_at}` : '';
      console.log(`${tok.id}  ${tok.token_prefix || '-'}  ${tok.name}  [${scopes}]${slugInfo}${ownerInfo}${lastUsed}`);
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

export const authCommands = {
  'login': handle_login,
  'logout': handle_logout,
  'whoami': handle_whoami,
  'token': handle_token,
};
