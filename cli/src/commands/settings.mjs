import path from 'node:path';
import { buildToolURL, ToolBayClient } from '../api.mjs';
import { captureURLThumbnail } from '../thumbnail.mjs';
import { formatBytes, outJSON, parseBoolFlag, parseOptionalVersionFlag, parseProxyAllowFlag, parseWaitMsFlag, requireToken, resolveThumbnailPathFlag } from '../args.mjs';

async function handle_share({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const slug = positionals[1];
  if (!slug) {
    throw new Error(
      'Usage: toolbay share <slug> [--visibility public|private] [--passcode <code>] [--clear-passcode] [--readonly true|false] [--kv-readonly true|false] [--allow-remix true|false] [--allow-index true|false] [--cross-origin-isolated true|false] [--allow-microphone true|false] [--proxy-allow <patterns|none>] [--og-image <file>] [--clear-og-image] [--thumbnail <file>] [--clear-thumbnail] [--json]'
    );
  }
  if (flags.passcode !== undefined && flags['clear-passcode']) {
    throw new Error('Cannot combine --passcode and --clear-passcode');
  }
  if (flags['og-image'] !== undefined && flags['clear-og-image']) {
    throw new Error('Cannot combine --og-image and --clear-og-image');
  }
  const thumbImagePath = resolveThumbnailPathFlag(flags);
  const clearThumbImage = Boolean(flags['clear-thumbnail']);
  if (thumbImagePath && clearThumbImage) {
    throw new Error('Cannot combine --thumbnail and --clear-thumbnail');
  }
  const patch = {};
  if (flags.visibility !== undefined) {
    if (flags.visibility !== 'public' && flags.visibility !== 'private') {
      throw new Error('--visibility must be public or private');
    }
    patch.visibility = flags.visibility;
  }
  if (flags['clear-passcode']) {
    patch.passcode = '';
  } else if (flags.passcode !== undefined) {
    if (typeof flags.passcode !== 'string' || flags.passcode.length < 4 || flags.passcode.length > 32) {
      throw new Error('--passcode must be 4-32 characters');
    }
    patch.passcode = flags.passcode;
  }
  if (flags.readonly !== undefined) {
    patch.data_readonly = parseBoolFlag(flags.readonly, '--readonly');
  }
  if (flags['kv-readonly'] !== undefined) {
    patch.kv_readonly = parseBoolFlag(flags['kv-readonly'], '--kv-readonly');
  }
  if (flags['allow-remix'] !== undefined) {
    patch.allow_remix = parseBoolFlag(flags['allow-remix'], '--allow-remix');
  }
  if (flags['allow-index'] !== undefined) {
    patch.allow_index = parseBoolFlag(flags['allow-index'], '--allow-index');
  }
  if (flags['cross-origin-isolated'] !== undefined) {
    patch.cross_origin_isolated = parseBoolFlag(
      flags['cross-origin-isolated'],
      '--cross-origin-isolated'
    );
  }
  if (flags['allow-microphone'] !== undefined) {
    patch.allow_microphone = parseBoolFlag(
      flags['allow-microphone'],
      '--allow-microphone'
    );
  }
  if (flags['proxy-allow'] !== undefined) {
    patch.proxy_allow = parseProxyAllowFlag(flags['proxy-allow']);
  }
  if (flags.workspace !== undefined) {
    if (typeof flags.workspace !== 'string' || !flags.workspace.trim()) {
      throw new Error('--workspace requires a target workspace ID');
    }
    patch.workspace_id = flags.workspace.trim();
  }
  let ogImagePath = '';
  if (flags['og-image'] !== undefined) {
    if (typeof flags['og-image'] !== 'string' || !flags['og-image'].trim()) {
      throw new Error('--og-image requires a file path');
    }
    ogImagePath = flags['og-image'];
  }
  const clearOgImage = Boolean(flags['clear-og-image']);
  const hasPatch = Object.keys(patch).length > 0;
  if (!hasPatch && !ogImagePath && !clearOgImage && !thumbImagePath && !clearThumbImage) {
    throw new Error(
      'Specify at least one option: --visibility, --workspace, --passcode, --clear-passcode, --readonly, --kv-readonly, --allow-remix, --allow-index, --cross-origin-isolated, --allow-microphone, --proxy-allow, --og-image, --clear-og-image, --thumbnail, or --clear-thumbnail'
    );
  }
  const client = new ToolBayClient(server, cfg.token);
  const pubCfgPromise = client.getPublicConfig().catch(() => null);
  let res = null;
  let ogRes = null;
  let thumbRes = null;
  if (hasPatch) {
    res = await client.updateTool(slug, patch);
  }
  if (ogImagePath) {
    ogRes = await client.uploadOGImage(slug, ogImagePath);
  } else if (clearOgImage) {
    ogRes = await client.deleteOGImage(slug);
  }
  if (thumbImagePath) {
    thumbRes = await client.uploadThumbnail(slug, thumbImagePath);
  } else if (clearThumbImage) {
    thumbRes = await client.deleteThumbnail(slug);
  }
  const pubCfg = await pubCfgPromise;
  const tool = thumbRes?.tool || ogRes?.tool || res?.tool || res || ogRes || thumbRes || {};
  const sandboxURL = buildToolURL(pubCfg, tool.slug ? tool : slug, 0, server);
  if (flags.json) {
    const out = {
      ...(res && typeof res === 'object' ? res : {}),
      ...(ogRes && typeof ogRes === 'object' ? ogRes : {}),
      ...(thumbRes && typeof thumbRes === 'object' ? thumbRes : {}),
      sandbox_url: sandboxURL,
    };
    if (res?.tool || ogRes?.tool || thumbRes?.tool) {
      out.tool = { ...(res?.tool || {}), ...(ogRes?.tool || {}), ...(thumbRes?.tool || {}) };
    }
    outJSON(out);
  } else {
    const hasPasscode =
      typeof tool.has_passcode === 'boolean'
        ? tool.has_passcode
        : patch.passcode !== undefined
          ? Boolean(patch.passcode)
          : false;
    console.log(`分享设置已更新：${tool.name || slug} (${tool.slug || slug})`);
    if (tool.visibility !== undefined) console.log(`可见性：${tool.visibility}`);
    if (hasPatch || typeof tool.has_passcode === 'boolean') {
      console.log(`访问口令：${hasPasscode ? '已开启' : '未设置'}`);
    }
    if (tool.data_readonly !== undefined) console.log(`数据只读：${tool.data_readonly ? '是' : '否'}`);
    if (patch.kv_readonly !== undefined || tool.kv_readonly !== undefined) {
      const kvReadOnly =
        tool.kv_readonly !== undefined ? Boolean(tool.kv_readonly) : Boolean(patch.kv_readonly);
      console.log(`KV 只读 (kv_readonly)：${kvReadOnly ? '是' : '否'}`);
    }
    if (patch.allow_remix !== undefined || tool.allow_remix !== undefined) {
      const allowRemix =
        tool.allow_remix !== undefined ? Boolean(tool.allow_remix) : Boolean(patch.allow_remix);
      console.log(`允许二创 (allow_remix)：${allowRemix ? '是' : '否'}`);
    }
    if (patch.allow_index !== undefined || tool.allow_index !== undefined) {
      const allowIndex =
        tool.allow_index !== undefined ? Boolean(tool.allow_index) : Boolean(patch.allow_index);
      console.log(`搜索引擎收录 (allow_index)：${allowIndex ? '是' : '否'}`);
    }
    if (patch.cross_origin_isolated !== undefined || tool.cross_origin_isolated !== undefined) {
      const isolated =
        tool.cross_origin_isolated !== undefined
          ? Boolean(tool.cross_origin_isolated)
          : Boolean(patch.cross_origin_isolated);
      console.log(`跨源隔离 (cross_origin_isolated)：${isolated ? '是' : '否'}`);
    }
    if (patch.allow_microphone !== undefined || tool.allow_microphone !== undefined) {
      const micAllowed =
        tool.allow_microphone !== undefined
          ? Boolean(tool.allow_microphone)
          : Boolean(patch.allow_microphone);
      console.log(`允许使用麦克风 (allow_microphone)：${micAllowed ? '是' : '否'}`);
    }
    if (patch.proxy_allow !== undefined || Array.isArray(tool.proxy_allow)) {
      const allowList = Array.isArray(tool.proxy_allow) ? tool.proxy_allow : patch.proxy_allow;
      console.log(
        `代理白名单 (proxy_allow)：${allowList.length > 0 ? allowList.join(', ') : '(已清空)'}`
      );
    }
    if (ogImagePath) {
      console.log(`分享封面图 (og_image)：已上传 (${path.basename(ogImagePath)})`);
    } else if (clearOgImage) {
      console.log('分享封面图 (og_image)：已清除');
    }
    if (thumbImagePath) {
      console.log(`卡片缩略图 (thumbnail)：已上传 (${path.basename(thumbImagePath)})`);
    } else if (clearThumbImage) {
      console.log('卡片缩略图 (thumbnail)：已清除');
    }
    console.log(`访问地址：${sandboxURL}`);
  }
  return;
}

async function handle_thumb({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sub = positionals[1];
  const slug = positionals[2];
  const version = parseOptionalVersionFlag(flags);
  const client = new ToolBayClient(server, cfg.token);

  if (sub === 'set') {
    const filePath = positionals[3];
    if (!slug || !filePath) {
      throw new Error('Usage: toolbay thumbnail set <slug> <file> [--version <n>] [--json]');
    }
    const res = await client.uploadThumbnail(slug, filePath, { version });
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(
        `卡片缩略图已更新：${res.tool?.name || slug} (${slug}${version > 0 ? ` v${version}` : ''}) · tag=${res.tool?.thumbnail_tag || '-'}`
      );
    }
    return;
  }

  if (sub === 'capture') {
    if (!slug) {
      throw new Error('Usage: toolbay thumbnail capture <slug> [--version <n>] [--wait <ms>] [--chrome <path>] [--json]');
    }
    const waitMs = parseWaitMsFlag(flags.wait, 2500);
    const pubCfg = await client.getPublicConfig().catch(() => null);
    const targetURL = buildToolURL(pubCfg, slug, version, server);
    const cap = await captureURLThumbnail(targetURL, {
      chromePath: typeof flags.chrome === 'string' ? flags.chrome : '',
      waitMs,
    });
    if (!cap.ok) {
      throw new Error(cap.message || 'Thumbnail capture failed');
    }
    const res = await client.uploadThumbnail(
      slug,
      { buffer: cap.buffer, filename: cap.filename, mime: cap.mime },
      { version }
    );
    if (flags.json) {
      outJSON({
        ...res,
        captured_url: targetURL,
        bytes: cap.buffer.length,
      });
    } else {
      console.log(
        `已截取并缓存缩略图：${res.tool?.name || slug} (${slug}${version > 0 ? ` v${version}` : ''}, ${formatBytes(cap.buffer.length)})`
      );
    }
    return;
  }

  if (sub === 'rm' || sub === 'clear') {
    if (!slug) {
      throw new Error('Usage: toolbay thumbnail rm <slug> [--version <n>] [--json]');
    }
    const res = await client.deleteThumbnail(slug, { version });
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`卡片缩略图已恢复默认：${res.tool?.name || slug} (${slug}${version > 0 ? ` v${version}` : ''})`);
    }
    return;
  }

  throw new Error(
    'Usage: toolbay thumbnail <set <slug> <file> | capture <slug> | rm <slug>> [--version <n>] [--wait <ms>] [--chrome <path>] [--json]'
  );
}

async function handle_lifecycle({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const slug = positionals[1];
  if (!slug) {
    throw new Error(
      'Usage: toolbay lifecycle <slug> --status active|archived|sunsetting|offline [--days 7] [--notice "..."] [--redirect "https://..."] [--allow-remix true|false] [--json]'
    );
  }
  const validStatuses = ['active', 'archived', 'sunsetting', 'offline'];
  if (typeof flags.status !== 'string' || !validStatuses.includes(flags.status)) {
    throw new Error('--status is required and must be one of: active, archived, sunsetting, offline');
  }
  const payload = { status: flags.status };
  if (flags.days !== undefined) {
    const days = Number(flags.days);
    if (!Number.isInteger(days) || days < 1 || days > 30) {
      throw new Error('--days must be a positive integer between 1 and 30');
    }
    payload.grace_days = days;
  }
  if (flags.notice !== undefined) {
    if (typeof flags.notice !== 'string') {
      throw new Error('--notice must be a string');
    }
    payload.sunset_notice = flags.notice;
  }
  if (flags.redirect !== undefined) {
    if (typeof flags.redirect !== 'string') {
      throw new Error('--redirect must be a URL string');
    }
    payload.redirect_url = flags.redirect;
  }
  if (flags['allow-remix'] !== undefined) {
    payload.allow_remix = parseBoolFlag(flags['allow-remix'], '--allow-remix');
  }
  const client = new ToolBayClient(server, cfg.token);
  const res = await client.setLifecycle(slug, payload);
  if (flags.json) {
    outJSON(res);
  } else {
    const tool = res?.tool || res || {};
    const nextStatus = tool.lifecycle_status || payload.status;
    console.log(`生命周期已更新：${tool.name || slug} (${tool.slug || slug}) -> ${nextStatus}`);
    if (tool.sunset_at) console.log(`计划下线时间：${tool.sunset_at}`);
    if (tool.sunset_notice || payload.sunset_notice) {
      console.log(`公告说明：${tool.sunset_notice ?? payload.sunset_notice}`);
    }
    if (tool.redirect_url || payload.redirect_url) {
      console.log(`迁移地址：${tool.redirect_url ?? payload.redirect_url}`);
    }
    if (tool.allow_remix !== undefined || payload.allow_remix !== undefined) {
      const allowRemix =
        tool.allow_remix !== undefined ? Boolean(tool.allow_remix) : Boolean(payload.allow_remix);
      console.log(`允许二创 (allow_remix)：${allowRemix ? '是' : '否'}`);
    }
  }
  return;
}

async function handle_remix({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const sourceSlug = positionals[1];
  if (!sourceSlug) {
    throw new Error(
      'Usage: toolbay remix <source-slug> --slug <new-slug> [--name "..."] [--visibility private|public] [--json]'
    );
  }
  if (!flags.slug || typeof flags.slug !== 'string') {
    throw new Error('--slug is required (lowercase letters, digits, hyphens)');
  }
  const payload = { new_slug: flags.slug };
  if (flags.name !== undefined) {
    if (typeof flags.name !== 'string') {
      throw new Error('--name must be a string');
    }
    if (flags.name) payload.name = flags.name;
  }
  if (flags.visibility !== undefined) {
    if (flags.visibility !== 'public' && flags.visibility !== 'private') {
      throw new Error('--visibility must be public or private');
    }
    payload.visibility = flags.visibility;
  }
  const client = new ToolBayClient(server, cfg.token);
  const [pubCfg, res] = await Promise.all([
    client.getPublicConfig().catch(() => null),
    client.remix(sourceSlug, payload),
  ]);
  const newSlug = res?.tool?.slug || flags.slug;
  const newName = res?.tool?.name || flags.name || newSlug;
  const sandboxURL = buildToolURL(pubCfg, res?.tool || newSlug, 0, server);
  if (flags.json) {
    outJSON({ ...res, sandbox_url: sandboxURL });
  } else {
    console.log(`二创成功：${newName} (${newSlug})  <-  ${sourceSlug}`);
    console.log(`访问地址：${sandboxURL}`);
  }
  return;
}

async function handle_rm({ cmd, positionals, flags, cfg, server }) {
  requireToken(cfg);
  const slug = positionals[1];
  if (!slug) {
    throw new Error('Usage: toolbay rm <slug> [--force] [--json]');
  }
  const client = new ToolBayClient(server, cfg.token);
  try {
    const res = await client.deleteTool(slug, { force: Boolean(flags.force) });
    if (flags.json) {
      outJSON(res);
    } else {
      console.log(`已删除应用：${slug}`);
    }
  } catch (err) {
    if (err && (err.status === 409 || err.requiresSunset)) {
      throw new Error(
        `${err.message}\n提示：请先进入 7 天日落公示期：toolbay lifecycle ${slug} --status sunsetting --days 7\n或使用 --force 强制立即删除：toolbay rm ${slug} --force`
      );
    }
    throw err;
  }
  return;
}

async function handle_rename({ positionals, flags, cfg, server }) {
  requireToken(cfg);
  const oldSlug = positionals[1];
  const newSlug = positionals[2] || (typeof flags.slug === 'string' ? flags.slug : '');
  if (!oldSlug || !newSlug) {
    throw new Error('Usage: toolbay rename <old-slug> <new-slug> [--json]');
  }
  const client = new ToolBayClient(server, cfg.token);
  const res = await client.renameTool(oldSlug, newSlug);
  if (flags.json) {
    outJSON(res);
    return;
  }
  console.log(`已将微应用路径 ${oldSlug} 更改为 ${res?.new_slug || newSlug}（旧直链已自动启用 301 重定向）`);
}

export const settingsCommands = {
  'share': handle_share,
  'thumb': handle_thumb,
  'thumbnail': handle_thumb,
  'lifecycle': handle_lifecycle,
  'rename': handle_rename,
  'remix': handle_remix,
  'rm': handle_rm,
};
