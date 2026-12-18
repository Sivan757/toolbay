import fs from 'node:fs/promises';
import path from 'node:path';
import { ToolBayClient } from '../api.mjs';
import { VALID_SORT_ORDERS, VALID_TABLE_ACL_MODES, formatBlobOwner, formatBytes, outJSON, parseJSONArg, parseWhereFlags, requireToken } from '../args.mjs';

async function handle_table({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const slug = positionals[2];
  if (sub !== 'acl' || !slug) {
    throw new Error('Usage: toolbay table acl <slug> [table read_write|append_only|read_only] [--json]');
  }
  const table = positionals[3];
  const mode = positionals[4];
  const client = new ToolBayClient(server, cfg.token);
  if (!table && !mode) {
    const res = await client.getTool(slug);
    const tool = res?.tool || res || {};
    const tableAcl = tool.table_acl || {};
    const kvReadOnly = Boolean(tool.kv_readonly);
    if (flags.json) {
      outJSON({ slug: tool.slug || slug, kv_readonly: kvReadOnly, table_acl: tableAcl });
    } else {
      console.log(`数据权限配置：${tool.name || slug} (${tool.slug || slug})`);
      console.log(`  kv_readonly: ${kvReadOnly ? 'true' : 'false'}`);
      const entries = Object.entries(tableAcl);
      if (entries.length === 0) {
        console.log('  table_acl:   (默认 read_write)');
      } else {
        console.log('  table_acl:');
        for (const [tbl, m] of entries) {
          console.log(`    ${tbl.padEnd(20)} ${m}`);
        }
      }
    }
    return;
  }
  if (!table || !mode) {
    throw new Error('Usage: toolbay table acl <slug> <table> <read_write|append_only|read_only> [--json]');
  }
  if (!VALID_TABLE_ACL_MODES.includes(mode)) {
    throw new Error(
      `Invalid table ACL mode "${mode}". Must be one of: ${VALID_TABLE_ACL_MODES.join(', ')}`
    );
  }
  const res = await client.setTableACL(slug, table, mode);
  if (flags.json) {
    outJSON(res);
  } else {
    console.log(`已更新表权限：${slug}.${table} -> ${mode}`);
  }
  return;
}

async function handle_data({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const slug = positionals[2];
  const client = new ToolBayClient(server, cfg.token);
  if (sub === 'summary' && slug) {
    const res = await client.dataSummary(slug);
    outJSON(res);
    return;
  }
  if (sub === 'query' && slug && positionals[3]) {
    const queryOpts = {};
    if (flags.where !== undefined) {
      queryOpts.where = parseWhereFlags(flags.where);
    }
    if (flags.q !== undefined) {
      if (typeof flags.q !== 'string' || !flags.q.trim()) {
        throw new Error('--q requires a search query');
      }
      queryOpts.q = flags.q.trim();
    }
    if (flags.sort !== undefined) {
      if (typeof flags.sort !== 'string' || !VALID_SORT_ORDERS.has(flags.sort.trim())) {
        throw new Error('--sort must be one of: -created, created, -updated, updated');
      }
      queryOpts.sort = flags.sort.trim();
    }
    if (flags.limit !== undefined) {
      if (flags.limit === true || flags.limit === '') {
        throw new Error('--limit must be a positive integer');
      }
      const limitNum = Number(flags.limit);
      if (!Number.isInteger(limitNum) || limitNum <= 0) {
        throw new Error('--limit must be a positive integer');
      }
      queryOpts.limit = limitNum;
    } else {
      queryOpts.limit = 100;
    }
    if (flags.offset !== undefined) {
      if (flags.offset === true || flags.offset === '') {
        throw new Error('--offset must be a non-negative integer');
      }
      const offsetNum = Number(flags.offset);
      if (!Number.isInteger(offsetNum) || offsetNum < 0) {
        throw new Error('--offset must be a non-negative integer');
      }
      queryOpts.offset = offsetNum;
    }
    const res = await client.queryTable(slug, positionals[3], queryOpts);
    outJSON(res);
    return;
  }
  if (sub === 'add' && slug && positionals[3] && positionals[4] !== undefined) {
    const data = await parseJSONArg(positionals[4], { requireObject: true });
    const res = await client.addRow(slug, positionals[3], data);
    outJSON(res);
    return;
  }
  if (sub === 'update' && slug && positionals[3] && positionals[4] && positionals[5] !== undefined) {
    const data = await parseJSONArg(positionals[5], { requireObject: true });
    const updateOpts = { replace: Boolean(flags.replace) };
    if (flags.expect !== undefined) {
      if (typeof flags.expect !== 'string' || !flags.expect.trim()) {
        throw new Error('--expect requires a JSON object or @file.json');
      }
      updateOpts.expect = await parseJSONArg(flags.expect, { requireObject: true });
    }
    if (flags['expected-updated'] !== undefined) {
      if (typeof flags['expected-updated'] !== 'string' || !flags['expected-updated'].trim()) {
        throw new Error('--expected-updated requires a timestamp string');
      }
      updateOpts.expectedUpdated = flags['expected-updated'].trim();
    }
    try {
      const res = await client.updateRow(slug, positionals[3], positionals[4], data, updateOpts);
      outJSON(res);
    } catch (err) {
      if (err && err.status === 409) {
        throw new Error(`Conflict (HTTP 409): ${err.message}`);
      }
      throw err;
    }
    return;
  }
  if (sub === 'rm' && slug && positionals[3] && positionals[4]) {
    const res = await client.deleteRow(slug, positionals[3], positionals[4]);
    outJSON(res);
    return;
  }
  if (sub === 'export' && slug && positionals[3]) {
    const fmt = flags.format === 'json' ? 'json' : 'csv';
    const buf = await client.exportTable(slug, positionals[3], fmt);
    if (typeof flags.o === 'string' && flags.o) {
      await fs.writeFile(path.resolve(flags.o), buf);
      console.error(`Saved to ${flags.o}`);
    } else {
      process.stdout.write(buf);
    }
    return;
  }
  throw new Error('Usage: toolbay data <summary|query|add|update|rm|export> <slug> [table] [options]');
}

async function handle_kv({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const slug = positionals[2];
  const key = positionals[3];
  const client = new ToolBayClient(server, cfg.token);
  if (sub === 'get' && slug && key) {
    const sum = await client.dataSummary(slug);
    const found = (sum.kv || []).find((x) => x.key === key);
    outJSON(found ? found.value : null);
    return;
  }
  if (sub === 'set' && slug && key && positionals[4] !== undefined) {
    const val = await parseJSONArg(positionals[4], { fallbackString: true });
    const res = await client.setKV(slug, key, val);
    outJSON(res);
    return;
  }
  if (sub === 'del' && slug && key) {
    const res = await client.delKV(slug, key);
    outJSON(res);
    return;
  }
  throw new Error('Usage: toolbay kv <get|set|del> <slug> <key> [value|@file.json]');
}

async function handle_blobs({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const slug = positionals[2];
  const client = new ToolBayClient(server, cfg.token);

  if (sub === 'ls' && slug) {
    const res = await client.listBlobs(slug);
    if (flags.json) {
      outJSON(res);
      return;
    }
    const items = Array.isArray(res) ? res : res?.items || res?.packages || res?.blobs || [];
    if (items.length === 0) {
      console.log(`暂无发布包 (${slug})`);
      return;
    }
    const totalPart =
      typeof res?.total_bytes === 'number' ? `，总计 ${formatBytes(res.total_bytes)}` : '';
    console.log(`发布包列表：${res?.slug || slug}（共 ${items.length} 个包${totalPart}）`);
    for (const pkg of items) {
      const pkgId = pkg.package_id || pkg.package || pkg.id || '-';
      const versions = Array.isArray(pkg.versions)
        ? pkg.versions
        : Array.isArray(pkg.releases)
          ? pkg.releases
          : [];
      const owner = formatBlobOwner(pkg);
      const latest = pkg.latest || pkg.latest_version || versions[0]?.version || '-';
      const count = pkg.release_count ?? pkg.count ?? versions.length;
      const rawSize =
        pkg.total_bytes ??
        pkg.size_bytes ??
        pkg.bytes ??
        pkg.size ??
        versions.reduce(
          (sum, v) => sum + (Number(v?.size_bytes ?? v?.bytes ?? v?.size ?? 0) || 0),
          0
        );
      const sizeLabel = typeof rawSize === 'number' ? formatBytes(rawSize) : '-';
      console.log(
        `  ${pkgId}  owner=${owner}  latest=${latest}  releases=${count}  size=${sizeLabel}`
      );
      if (pkg.versions_url) {
        console.log(`    manifest: ${pkg.versions_url}`);
      }
      for (const v of versions) {
        if (typeof v === 'string') {
          console.log(`    - ${v}`);
          continue;
        }
        const ver = v.version || v.tag || '-';
        const vBytes = v.size_bytes ?? v.bytes ?? v.size;
        const vSize = typeof vBytes === 'number' ? ` (${formatBytes(vBytes)})` : '';
        const dl = v.download_url || v.url || '';
        const dlPart = dl ? `  ->  ${dl}` : '';
        console.log(`    - ${ver}${vSize}${dlPart}`);
      }
    }
    return;
  }

  if (sub === 'rm' && slug && positionals[3] && positionals[4]) {
    const packageId = positionals[3];
    const version = positionals[4];
    const res = await client.deleteBlob(slug, packageId, version);
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已删除发布包版本：${slug}/${packageId}@${version}`);
    }
    return;
  }

  throw new Error(
    'Usage:\n  toolbay blobs ls <slug> [--json]\n  toolbay blobs rm <slug> <packageId> <version> [--json]'
  );
}

export const dataCommands = {
  'table': handle_table,
  'data': handle_data,
  'kv': handle_kv,
  'blobs': handle_blobs,
};
