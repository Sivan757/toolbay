import fs from 'node:fs/promises';
import path from 'node:path';
import { buildToolURL, ToolBayClient } from '../api.mjs';
import { inspectBundleAssets, loadProjectManifest } from '../manifest.mjs';
import { captureURLThumbnail } from '../thumbnail.mjs';
import { extractZipToDirectory } from '../zip.mjs';
import { outJSON, parseBoolFlag, parseWaitMsFlag, requireToken, resolveThumbnailPathFlag, validateTableAclFlag } from '../args.mjs';

async function handle_deploy({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const targetPath = positionals[1];
  if (!targetPath) throw new Error('Usage: toolbay deploy <file-or-dir> [--slug <slug>]');
  const manifest = await loadProjectManifest(targetPath);
  const m = manifest?.values || {};

  const slug = typeof flags.slug === 'string' && flags.slug.trim() ? flags.slug.trim() : m.slug || '';
  if (!slug) {
    throw new Error('--slug is required (or specify "slug" in optional toolbay.json)');
  }
  if (flags.passcode !== undefined) {
    if (typeof flags.passcode !== 'string' || flags.passcode.length < 4 || flags.passcode.length > 32) {
      throw new Error('--passcode must be 4-32 characters');
    }
  }
  const visibility = typeof flags.visibility === 'string' ? flags.visibility : m.visibility || '';
  if (visibility && visibility !== 'public' && visibility !== 'private') {
    throw new Error('--visibility must be public or private');
  }

  const client = new ToolBayClient(server, cfg.token);
  const deployOpts = {
    slug,
    name: typeof flags.name === 'string' ? flags.name : m.name || '',
    desc: typeof flags.desc === 'string' ? flags.desc : m.desc || '',
    category: typeof flags.category === 'string' ? flags.category : m.category || '',
    changelog: typeof flags.changelog === 'string' ? flags.changelog : '',
    visibility,
  };
  if (flags['allow-cdn'] !== undefined) {
    deployOpts.allowCdn = parseBoolFlag(flags['allow-cdn'], '--allow-cdn');
  } else if (m.allowCdn !== undefined) {
    deployOpts.allowCdn = m.allowCdn;
  }
  if (flags.workspace !== undefined) {
    if (typeof flags.workspace !== 'string' || !flags.workspace.trim()) {
      throw new Error('--workspace requires a workspace slug');
    }
    deployOpts.workspace = flags.workspace.trim();
  }
  if (flags['workspace-id'] !== undefined) {
    if (typeof flags['workspace-id'] !== 'string' || !flags['workspace-id'].trim()) {
      throw new Error('--workspace-id requires a workspace ID');
    }
    deployOpts.workspaceId = flags['workspace-id'].trim();
  }
  if (typeof flags.passcode === 'string') {
    deployOpts.passcode = flags.passcode;
  }
  if (flags['allow-index'] !== undefined) {
    deployOpts.allowIndex = parseBoolFlag(flags['allow-index'], '--allow-index');
  } else if (m.allowIndex !== undefined) {
    deployOpts.allowIndex = m.allowIndex;
  }
  if (flags['table-acl'] !== undefined) {
    deployOpts.tableAcl = validateTableAclFlag(flags['table-acl']);
  } else if (m.tableAcl !== undefined) {
    deployOpts.tableAcl = m.tableAcl;
  }
  if (flags['kv-readonly'] !== undefined) {
    deployOpts.kvReadOnly = parseBoolFlag(flags['kv-readonly'], '--kv-readonly');
  } else if (m.kvReadOnly !== undefined) {
    deployOpts.kvReadOnly = m.kvReadOnly;
  }
  if (flags['cross-origin-isolated'] !== undefined) {
    deployOpts.crossOriginIsolated = parseBoolFlag(
      flags['cross-origin-isolated'],
      '--cross-origin-isolated'
    );
  } else if (m.crossOriginIsolated !== undefined) {
    deployOpts.crossOriginIsolated = m.crossOriginIsolated;
  }
  if (flags['allow-microphone'] !== undefined) {
    deployOpts.allowMicrophone = parseBoolFlag(
      flags['allow-microphone'],
      '--allow-microphone'
    );
  } else if (m.allowMicrophone !== undefined) {
    deployOpts.allowMicrophone = m.allowMicrophone;
  }
  if (flags['proxy-allow'] !== undefined) {
    if (typeof flags['proxy-allow'] !== 'string' || !flags['proxy-allow'].trim()) {
      throw new Error('--proxy-allow requires a pattern (e.g. api.github.com/repos/*) or none');
    }
    deployOpts.proxyAllow = flags['proxy-allow'].trim();
  } else if (m.proxyAllow !== undefined) {
    deployOpts.proxyAllow = m.proxyAllow;
  }
  if (flags['og-image'] !== undefined) {
    if (typeof flags['og-image'] !== 'string' || !flags['og-image'].trim()) {
      throw new Error('--og-image requires a file path');
    }
    deployOpts.ogImage = flags['og-image'];
  }
  const thumbPath = resolveThumbnailPathFlag(flags);
  if (thumbPath && (flags['no-thumbnail'] || flags['auto-thumbnail'])) {
    throw new Error('Cannot combine --thumbnail with --no-thumbnail or --auto-thumbnail');
  }
  if (flags['no-thumbnail'] && flags['auto-thumbnail']) {
    throw new Error('Cannot combine --no-thumbnail and --auto-thumbnail');
  }
  if (thumbPath) {
    deployOpts.thumbnail = thumbPath;
  }
  const waitMs = parseWaitMsFlag(flags.wait, 2500);
  if (flags['api-spec'] !== undefined) {
    if (typeof flags['api-spec'] !== 'string' || !flags['api-spec'].trim()) {
      throw new Error('--api-spec requires a JSON file path');
    }
    const specRaw = await fs.readFile(path.resolve(flags['api-spec']), 'utf8');
    try {
      JSON.parse(specRaw);
    } catch (err) {
      throw new Error(`Invalid --api-spec JSON (${flags['api-spec']}): ${err.message}`);
    }
    deployOpts.apiSpec = specRaw;
  } else if (m.apiSpec !== undefined) {
    deployOpts.apiSpec = m.apiSpec;
  }
  const assetTips = await inspectBundleAssets(targetPath).catch(() => []);
  const [pubCfg, deployed] = await Promise.all([
    client.getPublicConfig().catch(() => null),
    client.deploy(targetPath, deployOpts),
  ]);
  const sandboxURL = buildToolURL(pubCfg, deployed.tool, 0, server);
  const pinnedURL = buildToolURL(pubCfg, deployed.version || deployed.tool, deployed.version.version, server);

  const syncedFunctions = [];
  const syncedWorkflows = [];
  if (!flags['no-sync']) {
    if (Array.isArray(m.functions) && m.functions.length > 0) {
      const existingRes = await client.listFunctions(deployed.tool.slug);
      const existingList = existingRes?.items || [];
      for (const spec of m.functions) {
        const match = existingList.find((x) => x.route === spec.route || x.name === spec.name);
        if (match) {
          const updated = await client.updateFunction(deployed.tool.slug, match.id, spec);
          const fn = updated?.function || updated || match;
          syncedFunctions.push({ action: 'updated', id: fn.id || match.id, name: fn.name || spec.name, route: fn.route || spec.route });
        } else {
          const created = await client.createFunction(deployed.tool.slug, spec);
          const fn = created?.function || created || {};
          syncedFunctions.push({ action: 'created', id: fn.id || '', name: fn.name || spec.name, route: fn.route || spec.route });
        }
      }
    }
    if (Array.isArray(m.workflows) && m.workflows.length > 0) {
      const existingRes = await client.listWorkflows(deployed.tool.slug);
      const existingList = existingRes?.items || [];
      for (const spec of m.workflows) {
        const match = existingList.find((x) => x.name === spec.name);
        if (match) {
          const updated = await client.updateWorkflow(deployed.tool.slug, match.id, spec);
          const wf = updated?.workflow || updated || match;
          syncedWorkflows.push({ action: 'updated', id: wf.id || match.id, name: wf.name || spec.name });
        } else {
          const created = await client.createWorkflow(deployed.tool.slug, spec);
          const wf = created?.workflow || created || {};
          syncedWorkflows.push({ action: 'created', id: wf.id || '', name: wf.name || spec.name });
        }
      }
    }
  }

  let thumbnailCaptured;
  let thumbnailWarning = '';
  const hasPasscode = Boolean(deployed.tool?.has_passcode) || flags.passcode !== undefined;
  const shouldAutoCapture =
    !thumbPath &&
    !flags['no-thumbnail'] &&
    !hasPasscode &&
    (Boolean(flags['auto-thumbnail']) ||
      (!process.env.CI && process.env.TOOLBAY_NO_AUTO_THUMBNAIL !== '1'));

  if (shouldAutoCapture) {
    const cap = await captureURLThumbnail(sandboxURL, {
      chromePath: typeof flags.chrome === 'string' ? flags.chrome : '',
      waitMs,
    });
    if (cap.ok) {
      try {
        const up = await client.uploadThumbnail(
          deployed.tool.slug,
          { buffer: cap.buffer, filename: cap.filename, mime: cap.mime },
          { version: deployed.version.version }
        );
        if (up?.tool) {
          deployed.tool = up.tool;
        }
        thumbnailCaptured = true;
      } catch (upErr) {
        thumbnailCaptured = false;
        thumbnailWarning = upErr instanceof Error ? upErr.message : String(upErr);
      }
    } else {
      thumbnailCaptured = false;
      if (flags['auto-thumbnail'] || cap.reason !== 'no_chrome') {
        thumbnailWarning = cap.message;
      }
    }
  }

  if (flags.json) {
    const jsonOut = { ...deployed, sandbox_url: sandboxURL, pinned_url: pinnedURL };
    if (thumbnailCaptured !== undefined) {
      jsonOut.thumbnail_captured = thumbnailCaptured;
      if (thumbnailWarning) {
        jsonOut.thumbnail_warning = thumbnailWarning;
      }
    }
    if (assetTips.length > 0) {
      jsonOut.asset_tips = assetTips;
    }
    if (syncedFunctions.length > 0) {
      jsonOut.synced_functions = syncedFunctions;
    }
    if (syncedWorkflows.length > 0) {
      jsonOut.synced_workflows = syncedWorkflows;
    }
    outJSON(jsonOut);
  } else {
    console.log(`发布成功：${deployed.tool.name} (${deployed.tool.slug} v${deployed.version.version})`);
    console.log(`访问地址：${sandboxURL}`);
    console.log(`固定版本：${pinnedURL}`);
    if (syncedFunctions.length > 0) {
      console.log(`同步请求函数（${syncedFunctions.length} 个）：`);
      for (const sf of syncedFunctions) {
        console.log(`  - [${sf.action}] ${sf.name} (${sf.route})`);
      }
    }
    if (syncedWorkflows.length > 0) {
      console.log(`同步持久化工作流（${syncedWorkflows.length} 个）：`);
      for (const sw of syncedWorkflows) {
        console.log(`  - [${sw.action}] ${sw.name}`);
      }
    }
    if (thumbPath) {
      console.log(`卡片缩略图：已上传并缓存 (${path.basename(thumbPath)})`);
    } else if (thumbnailCaptured === true) {
      console.log('卡片缩略图：已自动截取并缓存');
    } else if (thumbnailWarning) {
      console.log(`卡片缩略图：跳过自动截图（${thumbnailWarning}）`);
    }
    if (assetTips.length > 0) {
      console.log('资源优化建议（非阻塞）：');
      for (const tip of assetTips) {
        console.log(`  - ${tip.suggestion}`);
      }
    }
  }
  return;
}

async function handle_ls({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const client = new ToolBayClient(server, cfg.token);
  const scope = flags.mine ? 'mine' : 'all';
  if (flags.workspace === true) {
    throw new Error('--workspace requires a workspace ID or slug');
  }
  const workspace = typeof flags.workspace === 'string' ? flags.workspace.trim() : '';
  const [pubCfg, res] = await Promise.all([
    client.getPublicConfig().catch(() => null),
    client.listTools(scope, workspace),
  ]);
  if (flags.json) {
    outJSON(res);
    return;
  }
  for (const t of res.items || []) {
    const url = buildToolURL(pubCfg, t, 0, server);
    const wsBadge = t.workspace_slug ? ` @${t.workspace_slug}` : '';
    const statusBadge =
      t.lifecycle_status && t.lifecycle_status !== 'active' ? ` [${t.lifecycle_status}]` : '';
    console.log(
      `${t.slug.padEnd(20)} v${String(t.active_version).padEnd(3)} ${t.name}${wsBadge}${statusBadge}  ->  ${url}`
    );
  }
  return;
}

async function handle_versions({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const slug = positionals[1];
  if (!slug) throw new Error('Usage: toolbay versions <slug>');
  const client = new ToolBayClient(server, cfg.token);
  const res = await client.getTool(slug);
  if (flags.json) {
    outJSON(res);
    return;
  }
  for (const v of res.versions || []) {
    const pubInfo = v.published_by_name
      ? `  by=${v.published_by_name}${v.published_via ? `(${v.published_via})` : ''}`
      : '';
    console.log(`v${v.version}${v.is_active ? ' *' : ''}  ${v.created}${pubInfo}  ${v.changelog || ''}`);
  }
  return;
}

async function handle_rollback({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const slug = positionals[1];
  const ver = Number(positionals[2]);
  if (!slug || !Number.isInteger(ver) || ver <= 0) {
    throw new Error('Usage: toolbay rollback <slug> <version>');
  }
  const client = new ToolBayClient(server, cfg.token);
  const res = await client.activateVersion(slug, ver);
  if (flags.json) {
    outJSON(res);
  } else {
    console.log(`已将 ${slug} 线上版本切换为 v${res.tool.active_version}`);
  }
  return;
}

async function handle_pull({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const slug = positionals[1];
  if (!slug) {
    throw new Error('Usage: toolbay pull <slug> [-o <dir-or-file>] [--version <n>] [--zip] [--force] [--json]');
  }
  if (flags.version === true) {
    throw new Error('--version requires a positive integer');
  }
  let version = 0;
  if (flags.version !== undefined) {
    version = Number(flags.version);
    if (!Number.isInteger(version) || version <= 0) {
      throw new Error('--version must be a positive integer');
    }
  }
  if (flags.o === true || flags.output === true) {
    throw new Error('-o / --output requires a path');
  }
  const outArg =
    typeof flags.output === 'string' && flags.output.trim()
      ? flags.output.trim()
      : typeof flags.o === 'string' && flags.o.trim()
        ? flags.o.trim()
        : '';
  const force = Boolean(flags.force);
  const wantZip = Boolean(flags.zip) || outArg.toLowerCase().endsWith('.zip');

  const client = new ToolBayClient(server, cfg.token);
  const bundle = await client.pullBundle(slug, {
    version,
    format: wantZip ? 'zip' : 'auto',
  });

  const statMaybe = async (p) => {
    try {
      return await fs.stat(p);
    } catch (err) {
      if (err && err.code === 'ENOENT') return null;
      throw err;
    }
  };

  const assertWritableFile = async (filePath) => {
    const st = await statMaybe(filePath);
    if (!st) return;
    if (st.isDirectory()) {
      throw new Error(`Target path is a directory: ${filePath}`);
    }
    if (!force) {
      throw new Error(`Target file already exists: ${filePath} (pass --force to overwrite)`);
    }
  };

  const assertWritableDir = async (dirPath) => {
    const st = await statMaybe(dirPath);
    if (!st) return;
    if (!st.isDirectory()) {
      throw new Error(`Target path exists and is not a directory: ${dirPath}`);
    }
    if (!force) {
      const entries = await fs.readdir(dirPath);
      if (entries.length > 0) {
        throw new Error(`Target directory is not empty: ${dirPath} (pass --force to overwrite)`);
      }
    }
  };

  let mode = 'dir';
  let outputPath = '';
  let writtenFiles = [];

  if (wantZip) {
    mode = 'zip';
    if (outArg) {
      const resolved = path.resolve(outArg);
      const st = await statMaybe(resolved);
      outputPath = st && st.isDirectory() ? path.join(resolved, bundle.filename) : resolved;
    } else {
      outputPath = path.resolve(process.cwd(), bundle.filename);
    }
    await assertWritableFile(outputPath);
    await fs.mkdir(path.dirname(outputPath), { recursive: true });
    await fs.writeFile(outputPath, bundle.data);
    writtenFiles = [path.basename(outputPath)];
  } else if (!bundle.isZip) {
    const entryName = path.basename(bundle.entryFile || 'index.html') || 'index.html';
    const resolvedOut = outArg ? path.resolve(outArg) : '';
    const outStat = resolvedOut ? await statMaybe(resolvedOut) : null;
    const asFile =
      Boolean(resolvedOut) &&
      (/\.(html?|xhtml)$/i.test(resolvedOut) || Boolean(outStat && outStat.isFile()));
    if (asFile) {
      mode = 'file';
      outputPath = resolvedOut;
      await assertWritableFile(outputPath);
      await fs.mkdir(path.dirname(outputPath), { recursive: true });
      await fs.writeFile(outputPath, bundle.data);
      writtenFiles = [path.basename(outputPath)];
    } else {
      mode = 'dir';
      outputPath = resolvedOut || path.resolve(process.cwd(), slug);
      await assertWritableDir(outputPath);
      const entryDest = path.join(outputPath, entryName);
      await assertWritableFile(entryDest);
      await fs.mkdir(outputPath, { recursive: true });
      await fs.writeFile(entryDest, bundle.data);
      writtenFiles = [entryName];
    }
  } else {
    mode = 'dir';
    outputPath = outArg ? path.resolve(outArg) : path.resolve(process.cwd(), slug);
    await assertWritableDir(outputPath);
    writtenFiles = await extractZipToDirectory(bundle.data, outputPath);
  }

  if (flags.json) {
    outJSON({
      slug,
      version: bundle.version,
      source_type: bundle.sourceType,
      entry_file: bundle.entryFile,
      bundle_hash: bundle.bundleHash,
      mode,
      output: outputPath,
      file_count: writtenFiles.length,
      bytes: bundle.data.length,
      files: writtenFiles,
    });
  } else {
    const redeploySrc =
      mode === 'dir' && bundle.sourceType === 'html'
        ? path.join(outputPath, writtenFiles[0] || 'index.html')
        : outputPath;
    console.log(`已拉取 ${slug} v${bundle.version}（${bundle.sourceType}, ${writtenFiles.length} 个文件）-> ${outputPath}`);
    console.log(`修改后可直接发布：toolbay deploy ${redeploySrc} --slug ${slug} --changelog "你的更新说明"`);
  }
  return;
}

export const appsCommands = {
  'deploy': handle_deploy,
  'ls': handle_ls,
  'versions': handle_versions,
  'rollback': handle_rollback,
  'pull': handle_pull,
};
