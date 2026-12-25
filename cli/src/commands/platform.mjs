import { spawnSync } from 'node:child_process';
import fs from 'node:fs/promises';
import path from 'node:path';
import { ToolBayClient } from '../api.mjs';
import { compareSemver, installSkill, readSkillContent, readSkillManifest, SKILL_SENTINEL } from '../skill.mjs';
import { runStackAction, VALID_STACK_ACTIONS } from '../stack.mjs';
import { formatBytes, outJSON, parsePositiveIntFlag, readCliVersion, requireToken } from '../args.mjs';
import { printSDKGuide, printStackHelp } from '../help.mjs';

async function handle_admin({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const client = new ToolBayClient(server, cfg.token);

  if (sub === 'status') {
    const res = await client.getAdminSystem();
    if (flags.json) {
      outJSON(res);
      return;
    }
    const ver = res.version ? (String(res.version).startsWith('v') ? res.version : `v${res.version}`) : '-';
    console.log(`系统状态（ToolBay ${ver}）`);
    console.log(`  数据库大小:        ${formatBytes(res.database_bytes)} (${res.database_bytes ?? 0} B)`);
    console.log(`  静态资源对象:      ${res.cas_blob_count ?? 0} 个 (${formatBytes(res.cas_total_bytes)})`);
    console.log(`  待写入访问队列:    ${res.pending_analytics_count ?? 0} 条`);
    console.log(`  应用 / 版本 / 用户: ${res.tool_count ?? 0} 个应用 / ${res.version_count ?? 0} 个版本 / ${res.user_count ?? 0} 个用户`);
    if (res.last_gc?.ran_at) {
      console.log(`  最近存储清理:      ${res.last_gc.ran_at} (清理 ${res.last_gc.deleted ?? 0} 个，释放 ${formatBytes(res.last_gc.reclaimed_bytes)})`);
    }
    return;
  }

  if (sub === 'gc') {
    let minAgeMinutes;
    if (flags['min-age-minutes'] !== undefined) {
      if (flags['min-age-minutes'] === true || flags['min-age-minutes'] === '') {
        throw new Error('--min-age-minutes must be a non-negative integer');
      }
      const n = Number(flags['min-age-minutes']);
      if (!Number.isInteger(n) || n < 0) {
        throw new Error('--min-age-minutes must be a non-negative integer');
      }
      minAgeMinutes = n;
    }
    const res = await client.runAdminGC(minAgeMinutes);
    if (flags.json) {
      outJSON(res);
      return;
    }
    console.log('孤立存储清理完成：');
    console.log(`  扫描对象:  ${res.scanned ?? 0}`);
    console.log(`  删除孤立:  ${res.deleted ?? 0}`);
    console.log(`  释放空间:  ${formatBytes(res.reclaimed_bytes)} (${res.reclaimed_bytes ?? 0} B)`);
    console.log(`  保留空间:  ${formatBytes(res.retained_bytes)} (${res.retained_bytes ?? 0} B)`);
    return;
  }

  if (sub === 'backup') {
    if (flags.o === true || flags.output === true) {
      throw new Error('-o / --output requires a file path');
    }
    const outArg =
      typeof flags.output === 'string' && flags.output
        ? flags.output
        : typeof flags.o === 'string' && flags.o
          ? flags.o
          : '';
    const { data, filename } = await client.downloadAdminBackup();
    const targetFile = outArg ? path.resolve(outArg) : path.resolve(process.cwd(), filename);
    await fs.mkdir(path.dirname(targetFile), { recursive: true });
    await fs.writeFile(targetFile, data);
    if (flags.json) {
      outJSON({ path: targetFile, filename: path.basename(targetFile), bytes: data.length });
    } else {
      console.log(`已保存数据库备份：${targetFile} (${formatBytes(data.length)}, ${data.length} bytes)`);
    }
    return;
  }

  if (sub === 'oidc') {
    const action = positionals[2];
    if (action === 'ls' || action === 'list') {
      const res = await client.listAdminOIDCProviders();
      if (flags.json) {
        outJSON(res);
        return;
      }
      const items = res.items || [];
      if (items.length === 0) {
        console.log('暂无 OIDC / OAuth2 登录提供商');
        return;
      }
      for (const p of items) {
        const state = p.enabled ? 'enabled' : 'disabled';
        const src = p.source ? ` [${p.source}]` : '';
        console.log(
          `${p.id}  [${state}]  ${p.slug} (${p.provider_type})${src}  ${p.name}  issuer=${p.issuer_url || '-'}`
        );
        if (p.callback_url) {
          console.log(`    callback: ${p.callback_url}`);
        }
      }
      return;
    }

    if (action === 'test' && positionals[3]) {
      const id = positionals[3];
      const res = await client.testAdminOIDCProvider(id);
      if (flags.json) {
        outJSON(res);
        return;
      }
      console.log(`OIDC 连通性测试 (${id}): ${res.ok ? 'OK' : 'FAILED'}`);
      if (res.issuer) console.log(`  Issuer: ${res.issuer}`);
      if (res.error) console.log(`  Error:  ${res.error}`);
      return;
    }

    if ((action === 'rm' || action === 'delete') && positionals[3]) {
      const id = positionals[3];
      const res = await client.deleteAdminOIDCProvider(id);
      if (flags.json) {
        outJSON(res);
      } else {
        console.log(`已删除 OIDC 提供商：${id}`);
      }
      return;
    }

    throw new Error(
      'Usage:\n  toolbay admin oidc ls [--json]\n  toolbay admin oidc test <id> [--json]\n  toolbay admin oidc rm <id> [--json]'
    );
  }

  if (sub === 'runtime-stats') {
    let hours;
    if (flags.hours !== undefined) {
      hours = parsePositiveIntFlag(flags.hours, '--hours', { min: 1, max: 720 });
    }
    const res = await client.getAdminRuntimeStats({ hours });
    if (flags.json) {
      outJSON(res);
      return;
    }
    const jobs = res.jobs || {};
    const fns = res.functions || {};
    const wfs = res.workflows || {};
    const fmtRate = (r) => (typeof r === 'number' ? `${(r * 100).toFixed(1)}%` : '-');
    console.log(
      `运行时健康与遥测 [profile=${res.runtime_profile || 'strict'}, window=${res.window_hours ?? hours ?? 24}h]`
    );
    console.log(
      `  Scheduled Jobs: total=${jobs.total_runs ?? 0}  ok=${jobs.success_runs ?? 0}  failed=${jobs.failed_runs ?? 0}  timeout=${jobs.timeout_runs ?? 0}  oom=${jobs.oom_runs ?? 0}  err_rate=${fmtRate(jobs.error_rate)}`
    );
    if (Array.isArray(jobs.top_failing) && jobs.top_failing.length > 0) {
      console.log('    Top failing jobs:');
      for (const j of jobs.top_failing) {
        console.log(
          `      - ${j.tool_slug}/${j.name} (${j.job_id}): errors=${j.error_runs ?? 0} timeout=${j.timeout_runs ?? 0} oom=${j.oom_runs ?? 0} avg=${j.avg_duration_ms ?? 0}ms${j.last_error ? ` err="${j.last_error}"` : ''}`
        );
      }
    }
    console.log(
      `  Functions:      total=${fns.total_logs ?? 0}  ok=${fns.ok_count ?? 0}  streamed=${fns.streamed_count ?? 0}  err=${fns.error_count ?? 0}  timeout=${fns.timeout_count ?? 0}  oom=${fns.oom_count ?? 0}  err_rate=${fmtRate(fns.error_rate)}`
    );
    if (Array.isArray(fns.top_failing) && fns.top_failing.length > 0) {
      console.log('    Top failing functions:');
      for (const f of fns.top_failing) {
        console.log(
          `      - ${f.tool_slug}${f.route || ''} (${f.name}): errors=${f.error_count ?? 0} timeout=${f.timeout_count ?? 0} oom=${f.oom_count ?? 0} avg=${f.avg_duration_ms ?? 0}ms${f.last_error ? ` err="${f.last_error}"` : ''}`
        );
      }
    }
    console.log(
      `  Workflows:      total=${wfs.total_runs ?? 0}  running=${wfs.running_runs ?? 0}  sleeping=${wfs.sleeping_runs ?? 0}  waiting=${wfs.waiting_event_runs ?? 0}  succeeded=${wfs.succeeded_runs ?? 0}  failed=${wfs.failed_runs ?? 0}`
    );
    return;
  }

  throw new Error('Usage: toolbay admin <status|runtime-stats|gc|backup|oidc> [options]');
}

async function handle_stack({ cmd, positionals, flags, cfg, server }) {
  const sub = positionals[1];
  if (sub === 'help') {
    printStackHelp();
    return;
  }
  if (!sub || !VALID_STACK_ACTIONS.includes(sub)) {
    throw new Error('Usage: toolbay stack <up|init|status|logs|stop|restart|upgrade|down> [options]');
  }

  const stringFlags = [
    ['dir', '--dir'],
    ['mode', '--mode'],
    ['email', '--email'],
    ['password', '--password'],
    ['toolbay-image', '--toolbay-image'],
    ['pb-image', '--pb-image'],
    ['tail', '--tail'],
  ];
  for (const [key, label] of stringFlags) {
    if (flags[key] === true) {
      throw new Error(`${label} requires a value`);
    }
  }

  const stackOpts = {
    dir: typeof flags.dir === 'string' ? flags.dir : undefined,
    mode: typeof flags.mode === 'string' ? flags.mode : undefined,
    port: flags.port,
    sandboxPort: flags['sandbox-port'],
    pbPort: flags['pb-port'],
    email: typeof flags.email === 'string' ? flags.email : undefined,
    password: typeof flags.password === 'string' ? flags.password : undefined,
    toolbayImage: typeof flags['toolbay-image'] === 'string' ? flags['toolbay-image'] : undefined,
    pbImage: typeof flags['pb-image'] === 'string' ? flags['pb-image'] : undefined,
    forceEnv: Boolean(flags['force-env']),
    noPull: Boolean(flags['no-pull']),
    volumes: Boolean(flags.volumes),
    follow: Boolean(flags.follow || flags.f),
    tail: typeof flags.tail === 'string' ? flags.tail : undefined,
    dryRun: Boolean(flags['dry-run']),
    json: Boolean(flags.json),
  };

  const res = await runStackAction(sub, stackOpts);
  if (flags.json) {
    outJSON(res);
    return;
  }

  if (sub === 'init' || sub === 'up') {
    const prefix = res.dryRun ? '[dry-run] ' : '';
    const verb = sub === 'init' || res.dryRun ? '配置已生成' : '服务已启动';
    console.log(`${prefix}ToolBay (${res.mode}) ${verb}：`);
    console.log(`  目录：          ${res.dir}`);
    console.log(`  Compose 文件：  ${res.composePath}`);
    console.log(`  环境文件 (.env)：${res.envPath} (${res.envCreated ? '新创建' : '已保留现有配置'})`);
    console.log(`  Studio 地址：   ${res.urls.studio}`);
    console.log(`  Sandbox 地址：  ${res.urls.sandbox}`);
    console.log(`  示例首页 / Lab：${res.urls.sandboxHome}  |  ${res.urls.sandboxLab}`);
    if (res.urls.pocketbaseAdmin) {
      console.log(`  PocketBase 管理：${res.urls.pocketbaseAdmin}`);
    }
    if (res.credentials?.email) {
      console.log(`  管理员邮箱：    ${res.credentials.email}`);
    }
    if (res.envCreated && res.credentials?.password) {
      console.log(`  初始管理员密码：${res.credentials.password}`);
    } else if (!res.envCreated) {
      console.log('  管理员密码：    (沿用现有 .env 中的配置)');
    }
    if (sub === 'init' || res.dryRun) {
      console.log(`\n下一步：toolbay stack up --dir ${JSON.stringify(res.dir)}`);
    } else {
      console.log(`\n下一步：toolbay login --server ${res.urls.studio}`);
      console.log(`常用运维：toolbay stack status --dir ${JSON.stringify(res.dir)} | logs -f | down`);
    }
    return;
  }

  if (sub === 'status') {
    console.log(`ToolBay Stack 状态 (${res.mode}) @ ${res.dir}`);
    console.log(`  Studio 地址：    ${res.urls.studio}  [${res.health.studio?.ok ? 'healthy' : 'unreachable'}]`);
    console.log(`  Sandbox 地址：   ${res.urls.sandbox}`);
    if (res.urls.pocketbaseAdmin) {
      console.log(
        `  PocketBase 管理：${res.urls.pocketbaseAdmin}  [${res.health.pocketbase?.ok ? 'healthy' : 'unreachable'}]`
      );
    }
    if (Array.isArray(res.containers) && res.containers.length > 0) {
      console.log('\n容器列表：');
      for (const c of res.containers) {
        const name = c.Service || c.Name || 'service';
        const state = c.State || c.Status || '-';
        const health = c.Health ? ` (${c.Health})` : '';
        console.log(`  ${String(name).padEnd(14)} ${state}${health}`);
      }
    } else if (res.raw) {
      console.log(`\n${res.raw}`);
    } else {
      console.log('\n暂无运行中的容器。');
    }
    return;
  }

  if (sub === 'upgrade') {
    console.log(`ToolBay (${res.mode}) 升级完成 @ ${res.dir}`);
    console.log(`  Studio 地址：   ${res.urls.studio}`);
    console.log(`  Sandbox 地址：  ${res.urls.sandbox}`);
    return;
  }

  if (sub === 'stop') {
    console.log(`已停止 ToolBay Stack：${res.dir}`);
    return;
  }

  if (sub === 'restart') {
    console.log(`已重启 ToolBay Stack：${res.dir}`);
    return;
  }

  if (sub === 'down') {
    console.log(`已关闭并移除 ToolBay Stack 容器${res.volumes ? '及数据卷' : ''}：${res.dir}`);
    return;
  }

  return;
}

async function handle_sdk({ cmd, positionals, flags, cfg, server }) {
  printSDKGuide();
  return;
}

async function handle_skill({ cmd, positionals, flags, cfg, server }) {
  const sub = positionals[1] || 'show';
  const offline = Boolean(flags.offline);
  if (sub === 'install') {
    const installed = await installSkill({
      server: offline ? '' : server,
      agent: typeof flags.agent === 'string' ? flags.agent : 'all',
      target: typeof flags.target === 'string' ? flags.target : '',
      offline,
    });
    if (flags.json) {
      outJSON({ installed });
    } else {
      console.log('已安装 ToolBay Progressive Skill（含 references/*.md）：');
      for (const p of installed) console.log(`  - ${p}`);
    }
    return;
  }
  if (sub === 'list' || sub === 'ls') {
    const manifest = await readSkillManifest(offline ? '' : server, { offline });
    if (flags.json) {
      outJSON(manifest);
    } else {
      console.log(`ToolBay Skill (${manifest.entry_url})`);
      for (const topic of manifest.topics || []) {
        console.log(`  - ${topic.id.padEnd(20)} ${topic.when}`);
        console.log(`    ${topic.url}`);
      }
    }
    return;
  }
  if (sub === 'show') {
    const topic = positionals[2] || '';
    const content = await readSkillContent(offline ? '' : server, topic, { offline });
    process.stdout.write(content.endsWith('\n') ? content : `${content}\n`);
    if (!content.includes(SKILL_SENTINEL)) {
      process.stdout.write(`\n${SKILL_SENTINEL}\n`);
    }
    return;
  }
  throw new Error('Usage: toolbay skill <install|list|show [topic]>');
}

async function handle_upgrade({ cmd, positionals, flags, cfg, server }) {
  const cliVersion = await readCliVersion();
  const client = new ToolBayClient(server);
  const health = await client.health().catch(() => null);
  const serverVersion = health?.version || '';
  const updateAvailable = compareSemver(serverVersion, cliVersion) > 0;
  const tarballUrl = `${server.replace(/\/+$/, '')}/downloads/toolbay-cli.tgz`;
  const npmCmd = `npm install -g ${tarballUrl}`;

  if (flags['dry-run']) {
    const payload = {
      server,
      cli_version: cliVersion,
      ...(serverVersion ? { server_version: serverVersion } : {}),
      update_available: updateAvailable,
      tarball_url: tarballUrl,
      command: npmCmd,
      dry_run: true,
    };
    if (flags.json) {
      outJSON(payload);
    } else {
      console.log(`[dry-run] 当前 CLI: v${cliVersion}${serverVersion ? ` · 服务端: ${serverVersion}` : ''}`);
      console.log(`[dry-run] 执行命令: ${npmCmd}`);
    }
    return;
  }

  const npmBin = process.platform === 'win32' ? 'npm.cmd' : 'npm';
  const run = spawnSync(npmBin, ['install', '-g', tarballUrl], { stdio: flags.json ? 'pipe' : 'inherit' });
  if (run.error) {
    throw run.error;
  }
  if (run.status !== 0) {
    const stderr = run.stderr ? run.stderr.toString('utf8').trim() : '';
    throw new Error(stderr || `npm install -g exited with status ${run.status}`);
  }

  let installedSkills = [];
  if (!flags['no-skill']) {
    installedSkills = await installSkill({ server, agent: 'all' });
  }
  if (flags.json) {
    outJSON({
      upgraded: true,
      server,
      cli_version: cliVersion,
      ...(serverVersion ? { server_version: serverVersion } : {}),
      tarball_url: tarballUrl,
      installed_skills: installedSkills,
    });
  } else {
    console.log(`已从 ${tarballUrl} 升级 toolbay-cli。`);
    if (installedSkills.length > 0) {
      console.log('已同步刷新本地 Skill 与 references/*.md。');
    }
  }
  return;
}

export const platformCommands = {
  'admin': handle_admin,
  'stack': handle_stack,
  'sdk': handle_sdk,
  'skill': handle_skill,
  'upgrade': handle_upgrade,
};
