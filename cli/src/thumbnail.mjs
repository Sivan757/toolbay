import { execFile, spawnSync } from 'node:child_process';
import fs from 'node:fs/promises';
import fsSync from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const MAX_THUMBNAIL_BYTES = 2 * 1024 * 1024;

function isPNG(buf) {
  return (
    buf.length >= 8 &&
    buf[0] === 0x89 &&
    buf[1] === 0x50 &&
    buf[2] === 0x4e &&
    buf[3] === 0x47 &&
    buf[4] === 0x0d &&
    buf[5] === 0x0a &&
    buf[6] === 0x1a &&
    buf[7] === 0x0a
  );
}

function isJPEG(buf) {
  return buf.length >= 3 && buf[0] === 0xff && buf[1] === 0xd8 && buf[2] === 0xff;
}

function isWebP(buf) {
  return (
    buf.length >= 12 &&
    buf.toString('ascii', 0, 4) === 'RIFF' &&
    buf.toString('ascii', 8, 12) === 'WEBP'
  );
}

export function detectThumbnailMime(buf, filename = '') {
  if (!Buffer.isBuffer(buf) || buf.length === 0) {
    throw new Error('Thumbnail image cannot be empty');
  }
  if (buf.length > MAX_THUMBNAIL_BYTES) {
    throw new Error(`Thumbnail image exceeds 2 MiB limit (${buf.length} bytes)`);
  }
  const ext = path.extname(filename).toLowerCase();
  if (ext === '.png') {
    if (isPNG(buf)) return 'image/png';
    throw new Error(`Invalid PNG file: ${filename}`);
  }
  if (ext === '.jpg' || ext === '.jpeg') {
    if (isJPEG(buf)) return 'image/jpeg';
    throw new Error(`Invalid JPEG file: ${filename}`);
  }
  if (ext === '.webp') {
    if (isWebP(buf)) return 'image/webp';
    throw new Error(`Invalid WebP file: ${filename}`);
  }
  if (ext !== '') {
    throw new Error('Thumbnail must be a .png, .jpg, .jpeg, or .webp file');
  }
  if (isPNG(buf)) return 'image/png';
  if (isJPEG(buf)) return 'image/jpeg';
  if (isWebP(buf)) return 'image/webp';
  throw new Error('Unsupported thumbnail format: expected PNG, JPEG, or WebP');
}

export async function readThumbnailBlob(filePath) {
  const absPath = path.resolve(filePath);
  const buf = await fs.readFile(absPath);
  const filename = path.basename(absPath);
  const mime = detectThumbnailMime(buf, filename);
  return { blob: new Blob([buf], { type: mime }), filename, mime, buffer: buf };
}

function getCandidateChromePaths(platform = process.platform) {
  if (platform === 'darwin') {
    return [
      '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
      '/Applications/Chromium.app/Contents/MacOS/Chromium',
      '/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge',
      '/Applications/Brave Browser.app/Contents/MacOS/Brave Browser',
      '/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary',
    ];
  }
  if (platform === 'win32') {
    return [
      path.join(process.env['ProgramFiles'] || 'C:\\Program Files', 'Google\\Chrome\\Application\\chrome.exe'),
      path.join(process.env['ProgramFiles(x86)'] || 'C:\\Program Files (x86)', 'Google\\Chrome\\Application\\chrome.exe'),
      path.join(process.env.LOCALAPPDATA || '', 'Google\\Chrome\\Application\\chrome.exe'),
      path.join(process.env['ProgramFiles(x86)'] || 'C:\\Program Files (x86)', 'Microsoft\\Edge\\Application\\msedge.exe'),
    ].filter(Boolean);
  }
  return [
    '/usr/bin/google-chrome',
    '/usr/bin/google-chrome-stable',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
    '/snap/bin/chromium',
    '/usr/local/bin/chromium',
  ];
}

export function findLocalChrome(explicitPath = '') {
  const explicit = String(explicitPath || '').trim();
  if (explicit) {
    return fsSync.existsSync(explicit) ? explicit : '';
  }
  for (const envVar of [process.env.TOOLBAY_CHROME_PATH, process.env.CHROME_PATH]) {
    const p = String(envVar || '').trim();
    if (p && fsSync.existsSync(p)) {
      return p;
    }
  }
  for (const candidate of getCandidateChromePaths()) {
    if (fsSync.existsSync(candidate)) {
      return candidate;
    }
  }
  const locator = process.platform === 'win32' ? 'where' : 'which';
  for (const binName of ['google-chrome', 'chromium', 'chromium-browser', 'msedge']) {
    const res = spawnSync(locator, [binName], { encoding: 'utf8' });
    if (res.status === 0 && res.stdout) {
      const first = res.stdout.split(/\r?\n/).map((s) => s.trim()).find(Boolean);
      if (first && fsSync.existsSync(first)) {
        return first;
      }
    }
  }
  return '';
}

function withPreviewQuery(targetURL) {
  const u = new URL(targetURL);
  if (!u.searchParams.has('_tb_preview')) {
    u.searchParams.set('_tb_preview', '1');
  }
  return u.toString();
}

function runConverter(bin, args, timeoutMs = 10000) {
  return new Promise((resolve) => {
    execFile(bin, args, { timeout: timeoutMs, killSignal: 'SIGKILL' }, (err) => {
      resolve(!err);
    });
  });
}

async function optimizeCapturedThumbnail(tmpDir, pngPath, rawBuf) {
  if (!Buffer.isBuffer(rawBuf) || rawBuf.length <= 65536) {
    return { buffer: rawBuf, mime: 'image/png', filename: 'thumbnail.png' };
  }
  const outWebp = path.join(tmpDir, 'opt.webp');
  const outJpg = path.join(tmpDir, 'opt.jpg');
  const candidates = [
    { bin: 'cwebp', args: ['-q', '82', '-resize', '960', '0', pngPath, '-o', outWebp], out: outWebp, filename: 'thumbnail.webp' },
    { bin: '/opt/homebrew/bin/cwebp', args: ['-q', '82', '-resize', '960', '0', pngPath, '-o', outWebp], out: outWebp, filename: 'thumbnail.webp' },
    { bin: 'magick', args: [pngPath, '-resize', '960x600>', '-quality', '82', outWebp], out: outWebp, filename: 'thumbnail.webp' },
    { bin: '/opt/homebrew/bin/magick', args: [pngPath, '-resize', '960x600>', '-quality', '82', outWebp], out: outWebp, filename: 'thumbnail.webp' },
    ...(process.platform === 'darwin'
      ? [{ bin: '/usr/bin/sips', args: ['-s', 'format', 'jpeg', '-s', 'formatOptions', '82', '--resampleWidth', '960', pngPath, '--out', outJpg], out: outJpg, filename: 'thumbnail.jpg' }]
      : []),
  ];
  for (const c of candidates) {
    const ok = await runConverter(c.bin, c.args);
    if (!ok) continue;
    try {
      const optBuf = await fs.readFile(c.out);
      const mime = detectThumbnailMime(optBuf, c.filename);
      if (optBuf.length > 0 && optBuf.length < rawBuf.length) {
        return { buffer: optBuf, mime, filename: c.filename };
      }
    } catch {
      // Fall back to next converter or raw PNG
    }
  }
  return { buffer: rawBuf, mime: 'image/png', filename: 'thumbnail.png' };
}

export async function captureURLThumbnail(targetURL, opts = {}) {
  const width = Number.isFinite(opts.width) && opts.width > 0 ? Math.round(opts.width) : 1120;
  const height = Number.isFinite(opts.height) && opts.height > 0 ? Math.round(opts.height) : 700;
  const waitMs = Number.isFinite(opts.waitMs) && opts.waitMs >= 0 ? Math.round(opts.waitMs) : 2500;
  const timeoutMs = Number.isFinite(opts.timeoutMs) && opts.timeoutMs > 0 ? Math.round(opts.timeoutMs) : 15000;

  const chromePath = findLocalChrome(opts.chromePath);
  if (!chromePath) {
    return {
      ok: false,
      reason: 'no_chrome',
      message: '未检测到本地 Chrome/Chromium 浏览器，请设置 --chrome 或 TOOLBAY_CHROME_PATH，或使用 --thumbnail <file> 手动上传',
    };
  }

  let previewURL;
  try {
    previewURL = withPreviewQuery(targetURL);
  } catch (err) {
    return {
      ok: false,
      reason: 'invalid_url',
      message: `Invalid preview URL (${targetURL}): ${err.message}`,
    };
  }

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-thumb-cap-'));
  const profileDir = path.join(tmpDir, 'profile');
  const outFile = path.join(tmpDir, 'shot.png');

  try {
    await fs.mkdir(profileDir, { recursive: true });
    const args = [
      '--headless=new',
      '--disable-gpu',
      '--hide-scrollbars',
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-background-networking',
      '--disable-sync',
      '--metrics-recording-only',
      '--mute-audio',
      '--force-device-scale-factor=1',
      `--window-size=${width},${height}`,
      `--user-data-dir=${profileDir}`,
      `--screenshot=${outFile}`,
    ];
    if (waitMs > 0) {
      args.push(`--virtual-time-budget=${waitMs}`);
    }
    if (process.platform === 'linux' && typeof process.getuid === 'function' && process.getuid() === 0) {
      args.push('--no-sandbox');
    }
    args.push(previewURL);

    await new Promise((resolve, reject) => {
      execFile(
        chromePath,
        args,
        { timeout: timeoutMs, killSignal: 'SIGKILL', maxBuffer: 1024 * 1024 },
        (err, _stdout, stderr) => {
          if (err) {
            const detail = stderr ? String(stderr).trim() : '';
            reject(new Error(detail || err.message));
            return;
          }
          resolve();
        }
      );
    });

    const rawBuf = await fs.readFile(outFile);
    detectThumbnailMime(rawBuf, 'thumbnail.png');
    const optimized = await optimizeCapturedThumbnail(tmpDir, outFile, rawBuf);
    return {
      ok: true,
      buffer: optimized.buffer,
      mime: optimized.mime,
      filename: optimized.filename,
      chromePath,
    };
  } catch (err) {
    return {
      ok: false,
      reason: 'capture_failed',
      message: err instanceof Error ? err.message : String(err),
      chromePath,
    };
  } finally {
    await fs.rm(tmpDir, { recursive: true, force: true }).catch(() => undefined);
  }
}
