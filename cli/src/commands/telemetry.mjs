import { ToolBayClient } from '../api.mjs';
import { outJSON, requireToken } from '../args.mjs';

async function handle_stats({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const slug = positionals[1];
  if (!slug) {
    throw new Error(
      'Usage: toolbay stats <slug> [--days 7|30] [--event <name>] [--group-by <k1,k2>] [--limit <n>] [--json]'
    );
  }
  let days = 7;
  if (flags.days !== undefined) {
    days = Number(flags.days);
    if (days !== 7 && days !== 30) {
      throw new Error('--days must be 7 or 30');
    }
  }
  const analyticsOpts = {};
  if (flags.event !== undefined) {
    if (typeof flags.event !== 'string' || !flags.event.trim()) {
      throw new Error('--event requires an event name');
    }
    analyticsOpts.event = flags.event.trim();
  }
  if (flags['group-by'] !== undefined) {
    if (typeof flags['group-by'] !== 'string' || !flags['group-by'].trim()) {
      throw new Error('--group-by requires comma-separated property keys');
    }
    analyticsOpts.groupBy = flags['group-by'].trim();
  }
  if (flags.limit !== undefined) {
    if (flags.limit === true || flags.limit === '') {
      throw new Error('--limit must be a positive integer');
    }
    const limitNum = Number(flags.limit);
    if (!Number.isInteger(limitNum) || limitNum <= 0) {
      throw new Error('--limit must be a positive integer');
    }
    analyticsOpts.limit = limitNum;
  }
  const client = new ToolBayClient(server, cfg.token);
  const res = await client.analytics(slug, days, analyticsOpts);
  if (flags.json) {
    outJSON(res);
    return;
  }
  const totals = res.totals || {};
  console.log(`统计概览：${res.slug || slug}（最近 ${res.days || days} 天）`);
  console.log(`  PV (views):        ${totals.views ?? 0}`);
  console.log(`  UV (uv):           ${totals.uv ?? 0}`);
  console.log(`  交互 (interactions): ${totals.interactions ?? 0}`);
  console.log(`  数据写入:          ${totals.data_writes ?? 0}`);
  console.log(`  自定义事件:        ${totals.custom_events ?? 0}`);
  if (Array.isArray(res.versions) && res.versions.length > 0) {
    console.log('\n版本分布：');
    for (const v of res.versions) {
      console.log(
        `  v${v.version}  PV ${v.views ?? 0}  UV ${v.uv ?? 0}  交互 ${v.interactions ?? 0}  反馈 ${v.feedback_count ?? 0} (待处理 ${v.open_feedback_count ?? 0})`
      );
    }
  }
  if (Array.isArray(res.events) && res.events.length > 0) {
    console.log('\n热门自定义事件：');
    for (const ev of res.events) {
      console.log(`  ${String(ev.event_name).padEnd(24)} ${ev.count ?? 0}`);
    }
  }
  if (Array.isArray(res.available_prop_keys) && res.available_prop_keys.length > 0) {
    console.log(`\n可用属性维度：${res.available_prop_keys.join(', ')}`);
  }
  if (Array.isArray(res.breakdown) && res.breakdown.length > 0) {
    console.log('\n维度拆解 (breakdown)：');
    for (const row of res.breakdown) {
      const dimsObj = row.dims || row.dimensions || row.props || row.values;
      let label;
      if (dimsObj && typeof dimsObj === 'object') {
        label = Object.entries(dimsObj)
          .map(([k, v]) => `${k}=${v}`)
          .join(', ');
      } else if (row.key !== undefined) {
        label = String(row.key);
      } else {
        label = Object.entries(row)
          .filter(([k]) => k !== 'count' && k !== 'uv')
          .map(([k, v]) => `${k}=${v}`)
          .join(', ');
      }
      const uvPart = row.uv !== undefined ? ` (UV ${row.uv})` : '';
      console.log(`  ${(label || '(empty)').padEnd(32)} ${row.count ?? 0}${uvPart}`);
    }
  }
  return;
}

async function handle_feedback({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const client = new ToolBayClient(server, cfg.token);
  if (sub === 'resolve' || sub === 'reopen') {
    const slug = positionals[2];
    const id = positionals[3];
    if (!slug || !id) {
      throw new Error(`Usage: toolbay feedback ${sub} <slug> <id> [--json]`);
    }
    const status = sub === 'resolve' ? 'resolved' : 'open';
    const res = await client.feedbackSetStatus(slug, id, status);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已将 ${slug} 的反馈 #${id} 标记为 ${status}`);
    }
    return;
  }

  const slug = positionals[1];
  if (!slug) {
    throw new Error(
      'Usage: toolbay feedback <slug> [--version <n>] [--status open|resolved|all] [--json]'
    );
  }
  let version = 0;
  if (flags.version !== undefined) {
    version = Number(flags.version);
    if (!Number.isInteger(version) || version < 0) {
      throw new Error('--version must be a non-negative integer');
    }
  }
  const status = typeof flags.status === 'string' ? flags.status : 'all';
  if (!['all', 'open', 'resolved'].includes(status)) {
    throw new Error('--status must be one of: all, open, resolved');
  }
  const res = await client.feedbackList(slug, { version, status });
  if (flags.json) {
    outJSON(res);
    return;
  }
  const counts = res.counts || {};
  const items = res.items || [];
  console.log(
    `反馈列表：${slug}（共 ${counts.total ?? items.length} 条，待处理 ${counts.open ?? 0}，已解决 ${counts.resolved ?? 0}）`
  );
  if (items.length === 0) {
    console.log('  暂无匹配反馈');
  } else {
    for (const item of items) {
      const rating = item.rating ? ` ★${item.rating}` : '';
      const ver = item.version ? `v${item.version}` : 'v?';
      const contact = item.contact ? `  联系: ${item.contact}` : '';
      console.log(
        `  [${item.status}] #${item.id} (${ver}, ${item.kind || 'feedback'}${rating}) ${item.created || ''}`
      );
      console.log(`    ${item.content || ''}${contact}`);
    }
  }
  return;
}

export const telemetryCommands = {
  'stats': handle_stats,
  'feedback': handle_feedback,
};
