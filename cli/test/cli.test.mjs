import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import fs from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import zlib from 'node:zlib';
import { buildToolURL, ToolBayClient } from '../src/api.mjs';
import { clearConfig, loadConfig, saveConfig } from '../src/config.mjs';
import { detectThumbnailMime, MAX_THUMBNAIL_BYTES, readThumbnailBlob } from '../src/thumbnail.mjs';
import {
  buildStackComposeYAML,
  checkPortsAvailable,
  parseDotEnv,
  waitForHealth,
} from '../src/stack.mjs';
import { crc32, unzipBuffer, zipDirectory } from '../src/zip.mjs';

const CLI_BIN = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', 'bin', 'toolbay.mjs');

async function withMockCLI(t, handler) {
  const requests = [];
  const server = http.createServer((req, res) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      const rawBuf = Buffer.concat(chunks);
      const rawBody = rawBuf.toString('utf8');
      let json = null;
      if (rawBody) {
        try {
          json = JSON.parse(rawBody);
        } catch {
          json = null;
        }
      }
      const entry = { method: req.method, url: req.url, headers: req.headers, rawBody, rawBuf, json };
      requests.push(entry);
      handler(entry, res);
    });
  });

  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve) => server.close(resolve)));

  const addr = server.address();
  const baseUrl = `http://127.0.0.1:${addr.port}`;
  const tmpCfg = path.join(os.tmpdir(), `tb-cli-test-${process.pid}-${Math.random().toString(36).slice(2)}.json`);

  function runCLI(args, opts = {}) {
    return new Promise((resolve) => {
      execFile(
        process.execPath,
        [CLI_BIN, ...args],
        {
          cwd: opts.cwd || process.cwd(),
          env: {
            ...process.env,
            TOOLBAY_SERVER: baseUrl,
            TOOLBAY_TOKEN: 'tb_cli_test_tok',
            TOOLBAY_CONFIG_PATH: tmpCfg,
            TOOLBAY_NO_AUTO_THUMBNAIL: '1',
            ...(opts.env || {}),
          },
        },
        (error, stdout, stderr) => {
          resolve({
            code: error && typeof error.code === 'number' ? error.code : 0,
            stdout,
            stderr,
          });
        }
      );
    });
  }

  return { baseUrl, requests, runCLI };
}

test('zipDirectory produces valid ZIP with expected filenames', async () => {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-zip-'));
  try {
    await fs.writeFile(path.join(tmpDir, 'index.html'), '<h1>Hello</h1>', 'utf8');
    await fs.mkdir(path.join(tmpDir, 'assets'));
    await fs.writeFile(path.join(tmpDir, 'assets', 'app.js'), 'console.log(1);', 'utf8');
    // Ignored paths should be skipped
    await fs.mkdir(path.join(tmpDir, 'node_modules'));
    await fs.writeFile(path.join(tmpDir, 'node_modules', 'skip.js'), 'x', 'utf8');

    const buf = await zipDirectory(tmpDir);
    assert.equal(buf.readUInt32LE(0), 0x04034b50); // PK\x03\x04
    assert.ok(buf.includes(Buffer.from('index.html')));
    assert.ok(buf.includes(Buffer.from('assets/app.js')));
    assert.equal(buf.includes(Buffer.from('skip.js')), false);
    assert.equal(crc32(Buffer.from('123456789')), 0xcbf43926);
  } finally {
    await fs.rm(tmpDir, { recursive: true, force: true });
  }
});

test('config saveConfig, loadConfig, clearConfig', async () => {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-cfg-'));
  const cfgFile = path.join(tmpDir, 'nested', 'config.json');
  const prev = process.env.TOOLBAY_CONFIG_PATH;
  process.env.TOOLBAY_CONFIG_PATH = cfgFile;
  try {
    await saveConfig({
      server: 'https://toolbay.example.com/',
      token: 'tb_test_12345',
      user: { email: 'u@example.com' },
    });
    const loaded = await loadConfig();
    assert.equal(loaded.server, 'https://toolbay.example.com');
    assert.equal(loaded.token, 'tb_test_12345');
    assert.equal(loaded.user.email, 'u@example.com');

    await clearConfig();
    const afterClear = await loadConfig();
    assert.equal(afterClear.token, '');
  } finally {
    if (prev === undefined) delete process.env.TOOLBAY_CONFIG_PATH;
    else process.env.TOOLBAY_CONFIG_PATH = prev;
    await fs.rm(tmpDir, { recursive: true, force: true });
  }
});

test('buildToolURL handles wildcard domain and /t/ fallback', () => {
  assert.equal(
    buildToolURL(
      { sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn', sandbox_wildcard_scheme: 'https' },
      'team-lunch',
      0
    ),
    'https://team-lunch.app.toolbay.kapukapu.cn/'
  );
  assert.equal(
    buildToolURL(
      { sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn', sandbox_wildcard_scheme: 'https' },
      'team-lunch',
      2
    ),
    'https://team-lunch.app.toolbay.kapukapu.cn/v/2/'
  );
  assert.equal(
    buildToolURL({ sandbox_port: 6081, sandbox_base_url: '' }, 'team-lunch', 0, 'http://10.0.0.5:6080'),
    'http://10.0.0.5:6081/t/team-lunch/'
  );
});

test('buildToolURL prioritizes sorted custom_domains and server canonical_url DTOs', () => {
  const cfg = {
    custom_domains: {
      'https://z.toolbay.kapukapu.cn:8443/': 'home',
      'a.toolbay.kapukapu.cn': 'HOME',
    },
    sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn',
    sandbox_wildcard_scheme: 'https',
  };
  assert.equal(buildToolURL(cfg, 'home', 0), 'https://a.toolbay.kapukapu.cn/');
  assert.equal(buildToolURL(cfg, 'HOME', 3), 'https://a.toolbay.kapukapu.cn/v/3/');
  assert.equal(buildToolURL(cfg, 'Other-Tool', 0), 'https://other-tool.app.toolbay.kapukapu.cn/');
  assert.equal(
    buildToolURL(null, { slug: 'home', canonical_url: 'https://canonical.example/' }, 0),
    'https://canonical.example/'
  );
  assert.equal(
    buildToolURL(null, { tool_slug: 'home', version: 4, canonical_url: 'https://canonical.example/v/4/' }, 4),
    'https://canonical.example/v/4/'
  );
});

test('ToolBayClient analytics, feedbackList, feedbackSetStatus, updateTool send expected requests', async (t) => {
  const origFetch = globalThis.fetch;
  const calls = [];
  t.after(() => {
    globalThis.fetch = origFetch;
  });

  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url, init });
    return new Response(JSON.stringify({ ok: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  };

  const client = new ToolBayClient('https://toolbay.example.com/', 'tb_secret_tok');

  await client.analytics('my-tool', 30);
  await client.feedbackList('my-tool', { version: 2, status: 'open' });
  await client.feedbackSetStatus('my-tool', 'fb_42', 'resolved');
  await client.updateTool('my-tool', { visibility: 'private', passcode: '', data_readonly: true });

  assert.equal(calls.length, 4);

  assert.equal(calls[0].url, 'https://toolbay.example.com/api/toolbay/tools/my-tool/analytics?days=30');
  assert.equal(new Headers(calls[0].init.headers).get('Authorization'), 'Bearer tb_secret_tok');

  assert.equal(
    calls[1].url,
    'https://toolbay.example.com/api/toolbay/tools/my-tool/feedback?version=2&status=open'
  );

  assert.equal(
    calls[2].url,
    'https://toolbay.example.com/api/toolbay/tools/my-tool/feedback/fb_42'
  );
  assert.equal(calls[2].init.method, 'PATCH');
  assert.deepEqual(JSON.parse(calls[2].init.body), { status: 'resolved' });
  assert.equal(new Headers(calls[2].init.headers).get('Content-Type'), 'application/json');

  assert.equal(calls[3].url, 'https://toolbay.example.com/api/toolbay/tools/my-tool');
  assert.equal(calls[3].init.method, 'PATCH');
  assert.deepEqual(JSON.parse(calls[3].init.body), {
    visibility: 'private',
    passcode: '',
    data_readonly: true,
  });
});

test('ToolBayClient deploy includes passcode in multipart FormData when provided', async (t) => {
  const origFetch = globalThis.fetch;
  const calls = [];
  t.after(() => {
    globalThis.fetch = origFetch;
  });

  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url, init });
    return new Response(JSON.stringify({ tool: { slug: 'demo' }, version: { version: 1 } }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  };

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-deploy-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  await fs.writeFile(htmlPath, '<h1>Demo</h1>', 'utf8');

  const client = new ToolBayClient('https://toolbay.example.com', 'tb_deploy_tok');

  await client.deploy(htmlPath, { slug: 'demo', passcode: '8899' });
  assert.equal(calls[0].url, 'https://toolbay.example.com/api/toolbay/tools/publish');
  assert.equal(calls[0].init.method, 'POST');
  assert.ok(calls[0].init.body instanceof FormData);
  assert.equal(calls[0].init.body.get('slug'), 'demo');
  assert.equal(calls[0].init.body.get('passcode'), '8899');
  assert.equal(new Headers(calls[0].init.headers).has('Content-Type'), false);

  await client.deploy(htmlPath, { slug: 'demo-open' });
  assert.equal(calls[1].init.body.get('slug'), 'demo-open');
  assert.equal(calls[1].init.body.has('passcode'), false);
});

test('ToolBayClient deploy appends allow_index when allowIndex is provided and omits it when absent', async (t) => {
  const origFetch = globalThis.fetch;
  const calls = [];
  t.after(() => {
    globalThis.fetch = origFetch;
  });

  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url, init });
    return new Response(JSON.stringify({ tool: { slug: 'demo' }, version: { version: 1 } }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  };

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-deploy-idx-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  await fs.writeFile(htmlPath, '<h1>Demo</h1>', 'utf8');

  const client = new ToolBayClient('https://toolbay.example.com', 'tb_deploy_tok');

  await client.deploy(htmlPath, { slug: 'demo-idx-true', allowIndex: true });
  assert.equal(calls[0].init.body.get('allow_index'), 'true');

  await client.deploy(htmlPath, { slug: 'demo-idx-false', allowIndex: false });
  assert.equal(calls[1].init.body.get('allow_index'), 'false');

  await client.deploy(htmlPath, { slug: 'demo-idx-omit' });
  assert.equal(calls[2].init.body.has('allow_index'), false);
});

test('CLI share supports --allow-remix true and false', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn', sandbox_wildcard_scheme: 'https' }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/demo-app') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          tool: { slug: 'demo-app', name: 'Demo App', visibility: 'public', allow_remix: req.json.allow_remix },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const enableRes = await runCLI(['share', 'demo-app', '--allow-remix', 'true']);
  assert.equal(enableRes.code, 0, enableRes.stderr);
  assert.match(enableRes.stdout, /allow_remix.*是/);
  const patch1 = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patch1.json, { allow_remix: true });

  requests.length = 0;
  const disableRes = await runCLI(['share', 'demo-app', '--allow-remix', 'false', '--json']);
  assert.equal(disableRes.code, 0, disableRes.stderr);
  const parsed = JSON.parse(disableRes.stdout);
  assert.equal(parsed.tool.allow_remix, false);
  const patch2 = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patch2.json, { allow_remix: false });

  const invalidRes = await runCLI(['share', 'demo-app', '--allow-remix', 'maybe']);
  assert.equal(invalidRes.code, 1);
  assert.match(invalidRes.stderr, /--allow-remix must be true or false/);
});

test('CLI share supports --allow-index true and false', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn', sandbox_wildcard_scheme: 'https' }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/demo-app') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          tool: { slug: 'demo-app', name: 'Demo App', visibility: 'public', allow_index: req.json.allow_index },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const enableRes = await runCLI(['share', 'demo-app', '--allow-index', 'true']);
  assert.equal(enableRes.code, 0, enableRes.stderr);
  assert.match(enableRes.stdout, /搜索引擎收录 \(allow_index\)：是/);
  const patch1 = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patch1.json, { allow_index: true });

  requests.length = 0;
  const disableRes = await runCLI(['share', 'demo-app', '--allow-index', 'false', '--json']);
  assert.equal(disableRes.code, 0, disableRes.stderr);
  const parsed = JSON.parse(disableRes.stdout);
  assert.equal(parsed.tool.allow_index, false);
  const patch2 = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patch2.json, { allow_index: false });

  const invalidRes = await runCLI(['share', 'demo-app', '--allow-index', 'maybe']);
  assert.equal(invalidRes.code, 1);
  assert.match(invalidRes.stderr, /--allow-index must be true or false/);
});

test('CLI lifecycle updates status, days, notice, redirect, and allow_remix', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/demo-app/lifecycle') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          tool: {
            slug: 'demo-app',
            name: 'Demo App',
            lifecycle_status: req.json.status,
            sunset_at: '2026-12-12T00:00:00Z',
            sunset_notice: req.json.sunset_notice,
            redirect_url: req.json.redirect_url,
            allow_remix: req.json.allow_remix,
          },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const res = await runCLI([
    'lifecycle',
    'demo-app',
    '--status',
    'sunsetting',
    '--days',
    '7',
    '--notice',
    'Moving to v2',
    '--redirect',
    'https://example.com',
    '--allow-remix',
    'true',
  ]);
  assert.equal(res.code, 0, res.stderr);
  assert.match(res.stdout, /demo-app.*sunsetting/);
  assert.match(res.stdout, /2026-12-12T00:00:00Z/);
  assert.match(res.stdout, /Moving to v2/);
  assert.match(res.stdout, /https:\/\/example\.com/);

  assert.equal(requests.length, 1);
  assert.deepEqual(requests[0].json, {
    status: 'sunsetting',
    grace_days: 7,
    sunset_notice: 'Moving to v2',
    redirect_url: 'https://example.com',
    allow_remix: true,
  });

  const badDays = await runCLI(['lifecycle', 'demo-app', '--status', 'sunsetting', '--days', '31']);
  assert.equal(badDays.code, 1);
  assert.match(badDays.stderr, /--days/);
});

test('CLI remix creates new tool and outputs sandbox_url', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn',
          sandbox_wildcard_scheme: 'https',
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/src-app/remix') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          tool: {
            slug: req.json.new_slug,
            name: req.json.name || 'Remixed App',
            visibility: req.json.visibility || 'private',
          },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const res = await runCLI([
    'remix',
    'src-app',
    '--slug',
    'dst-app',
    '--name',
    'Remixed',
    '--visibility',
    'public',
    '--json',
  ]);
  assert.equal(res.code, 0, res.stderr);
  const parsed = JSON.parse(res.stdout);
  assert.equal(parsed.tool.slug, 'dst-app');
  assert.equal(parsed.sandbox_url, 'https://dst-app.app.toolbay.kapukapu.cn/');
  const postReq = requests.find((r) => r.method === 'POST');
  assert.deepEqual(postReq.json, { new_slug: 'dst-app', name: 'Remixed', visibility: 'public' });
});

test('CLI rm handles 409 sunset guard and --force deletion', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/demo-app') {
      res.writeHead(409, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          message: 'Tool must go through sunsetting period before deletion',
          requires_sunset: true,
        })
      );
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/demo-app?force=true') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    res.writeHead(404).end();
  });

  const guarded = await runCLI(['rm', 'demo-app']);
  assert.equal(guarded.code, 1);
  assert.match(guarded.stderr, /sunsetting/);
  assert.match(guarded.stderr, /--days 7/);
  assert.match(guarded.stderr, /--force/);

  const forced = await runCLI(['rm', 'demo-app', '--force', '--json']);
  assert.equal(forced.code, 0, forced.stderr);
  assert.deepEqual(JSON.parse(forced.stdout), { deleted: true });
  assert.equal(requests[1].url, '/api/toolbay/tools/demo-app?force=true');
});

test('CLI ls shows non-active lifecycle status badges', async (t) => {
  const { runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ custom_domains: { 'www.toolbay.kapukapu.cn': 'home' } }));
      return;
    }
    if (req.url.startsWith('/api/toolbay/tools')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            { slug: 'home', active_version: 1, name: 'Home', lifecycle_status: 'active' },
            { slug: 'old-app', active_version: 2, name: 'Old App', lifecycle_status: 'sunsetting' },
          ],
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const res = await runCLI(['ls']);
  assert.equal(res.code, 0, res.stderr);
  assert.match(res.stdout, /home\s+v1\s+Home\s+->\s+https:\/\/www\.toolbay\.kapukapu\.cn\//);
  assert.doesNotMatch(res.stdout, /Home \[active\]/);
  assert.match(res.stdout, /old-app\s+v2\s+Old App \[sunsetting\]/);
});

test('ToolBayClient getAdminSystem, runAdminGC, downloadAdminBackup send expected requests', async (t) => {
  const origFetch = globalThis.fetch;
  const calls = [];
  t.after(() => {
    globalThis.fetch = origFetch;
  });

  const fakeDb = Buffer.from('SQLite format 3\0test-payload');
  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url, init });
    if (String(url).endsWith('/api/toolbay/admin/backup')) {
      return new Response(fakeDb, {
        status: 200,
        headers: {
          'Content-Type': 'application/octet-stream',
          'Content-Disposition': 'attachment; filename="toolbay-backup-20261209-120000.db"',
        },
      });
    }
    return new Response(JSON.stringify({ ok: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  };

  const client = new ToolBayClient('https://toolbay.example.com/', 'tb_admin_tok');

  await client.getAdminSystem();
  await client.runAdminGC();
  await client.runAdminGC(15);
  const backup = await client.downloadAdminBackup();

  assert.equal(calls.length, 4);
  assert.equal(calls[0].url, 'https://toolbay.example.com/api/toolbay/admin/system');
  assert.equal(new Headers(calls[0].init.headers).get('Authorization'), 'Bearer tb_admin_tok');

  assert.equal(calls[1].url, 'https://toolbay.example.com/api/toolbay/admin/gc');
  assert.equal(calls[1].init.method, 'POST');
  assert.equal(calls[1].init.body, undefined);

  assert.equal(
    calls[2].url,
    'https://toolbay.example.com/api/toolbay/admin/gc?min_age_minutes=15'
  );
  assert.equal(calls[2].init.method, 'POST');
  assert.deepEqual(JSON.parse(calls[2].init.body), { min_age_minutes: 15 });

  assert.equal(calls[3].url, 'https://toolbay.example.com/api/toolbay/admin/backup');
  assert.equal(backup.filename, 'toolbay-backup-20261209-120000.db');
  assert.deepEqual(backup.data, fakeDb);
});

test('CLI admin status prints human-readable summary and supports --json', async (t) => {
  const payload = {
    version: '0.4.0',
    database_bytes: 2 * 1024 * 1024,
    cas_blob_count: 14,
    cas_total_bytes: 512 * 1024,
    pending_analytics_count: 3,
    tool_count: 8,
    version_count: 19,
    user_count: 5,
    last_gc: {
      ran_at: '2026-12-09T05:00:00Z',
      scanned: 20,
      deleted: 2,
      reclaimed_bytes: 4096,
      retained_bytes: 512 * 1024,
    },
  };
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/admin/system') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(payload));
      return;
    }
    res.writeHead(404).end();
  });

  const textRes = await runCLI(['admin', 'status']);
  assert.equal(textRes.code, 0, textRes.stderr);
  assert.match(textRes.stdout, /v0\.4\.0/);
  assert.match(textRes.stdout, /2\.00 MB/);
  assert.match(textRes.stdout, /14 个 \(512\.0 KB\)/);
  assert.match(textRes.stdout, /3 条/);
  assert.match(textRes.stdout, /8 个应用 \/ 19 个版本 \/ 5 个用户/);
  assert.match(textRes.stdout, /2026-12-09T05:00:00Z/);

  const jsonRes = await runCLI(['admin', 'status', '--json']);
  assert.equal(jsonRes.code, 0, jsonRes.stderr);
  assert.deepEqual(JSON.parse(jsonRes.stdout), payload);
  assert.equal(requests.length, 2);
});

test('CLI admin gc runs GC with optional --min-age-minutes and validates input', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'POST' && req.url.startsWith('/api/toolbay/admin/gc')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          scanned: 25,
          deleted: 4,
          reclaimed_bytes: 204800,
          retained_bytes: 1048576,
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const textRes = await runCLI(['admin', 'gc']);
  assert.equal(textRes.code, 0, textRes.stderr);
  assert.match(textRes.stdout, /扫描对象:\s+25/);
  assert.match(textRes.stdout, /删除孤立:\s+4/);
  assert.match(textRes.stdout, /200\.0 KB/);
  assert.match(textRes.stdout, /1\.00 MB/);
  assert.equal(requests[0].url, '/api/toolbay/admin/gc');

  const jsonRes = await runCLI(['admin', 'gc', '--min-age-minutes', '30', '--json']);
  assert.equal(jsonRes.code, 0, jsonRes.stderr);
  assert.deepEqual(JSON.parse(jsonRes.stdout), {
    scanned: 25,
    deleted: 4,
    reclaimed_bytes: 204800,
    retained_bytes: 1048576,
  });
  assert.equal(requests[1].url, '/api/toolbay/admin/gc?min_age_minutes=30');
  assert.deepEqual(requests[1].json, { min_age_minutes: 30 });

  const invalidRes = await runCLI(['admin', 'gc', '--min-age-minutes', '-5']);
  assert.equal(invalidRes.code, 1);
  assert.match(invalidRes.stderr, /--min-age-minutes must be a non-negative integer/);
});

test('CLI admin backup writes binary DB file using -o/--output or Content-Disposition filename', async (t) => {
  const fakeDb = Buffer.from([0x53, 0x51, 0x4c, 0x69, 0x74, 0x65, 0x20, 0x00, 0xff, 0x10]);
  const { runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/admin/backup') {
      res.writeHead(200, {
        'Content-Type': 'application/octet-stream',
        'Content-Disposition': 'attachment; filename="toolbay-backup-20261209-051839.db"',
      });
      res.end(fakeDb);
      return;
    }
    res.writeHead(404).end();
  });

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-backup-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });

  // Default filename from Content-Disposition in cwd
  const defaultRes = await runCLI(['admin', 'backup'], { cwd: tmpDir });
  assert.equal(defaultRes.code, 0, defaultRes.stderr);
  const expectedDefault = path.join(tmpDir, 'toolbay-backup-20261209-051839.db');
  assert.match(defaultRes.stdout, /toolbay-backup-20261209-051839\.db/);
  assert.deepEqual(await fs.readFile(expectedDefault), fakeDb);

  // Explicit -o path + --json
  const customPath = path.join(tmpDir, 'nested', 'manual.db');
  const customRes = await runCLI(['admin', 'backup', '-o', customPath, '--json']);
  assert.equal(customRes.code, 0, customRes.stderr);
  const parsed = JSON.parse(customRes.stdout);
  assert.equal(parsed.path, customPath);
  assert.equal(parsed.filename, 'manual.db');
  assert.equal(parsed.bytes, fakeDb.length);
  assert.deepEqual(await fs.readFile(customPath), fakeDb);

  // --output flag
  const outFlagPath = path.join(tmpDir, 'via-long-flag.db');
  const outFlagRes = await runCLI(['admin', 'backup', '--output', outFlagPath]);
  assert.equal(outFlagRes.code, 0, outFlagRes.stderr);
  assert.deepEqual(await fs.readFile(outFlagPath), fakeDb);
});

async function runStackCLI(args, opts = {}) {
  return new Promise((resolve) => {
    execFile(
      process.execPath,
      [CLI_BIN, ...args],
      {
        cwd: opts.cwd || process.cwd(),
        env: {
          ...process.env,
          TOOLBAY_TOKEN: '',
          TOOLBAY_CONFIG_PATH: path.join(os.tmpdir(), `tb-stack-noauth-${process.pid}.json`),
        },
      },
      (error, stdout, stderr) => {
        resolve({
          code: error && typeof error.code === 'number' ? error.code : 0,
          stdout,
          stderr,
        });
      }
    );
  });
}

test('CLI stack init and up --dry-run in stack mode generate compose and .env without auth', async (t) => {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-stack-init-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });

  const stackDir = path.join(tmpDir, 'my-stack');
  const initRes = await runStackCLI([
    'stack',
    'init',
    '--dir',
    stackDir,
    '--port',
    '7080',
    '--sandbox-port',
    '7081',
    '--pb-port',
    '8190',
    '--email',
    'ops@corp.local',
    '--toolbay-image',
    'registry.corp.local/toolbay:v0.4.2',
    '--pb-image',
    'registry.corp.local/pocketbase:0.25',
    '--json',
  ]);
  assert.equal(initRes.code, 0, initRes.stderr);
  const parsed = JSON.parse(initRes.stdout);
  assert.equal(parsed.action, 'init');
  assert.equal(parsed.mode, 'stack');
  assert.equal(parsed.envCreated, true);
  assert.deepEqual(parsed.ports, { studio: 7080, sandbox: 7081, pocketbase: 8190 });
  assert.equal(parsed.images.toolbay, 'registry.corp.local/toolbay:v0.4.2');
  assert.equal(parsed.images.pocketbase, 'registry.corp.local/pocketbase:0.25');
  assert.equal(parsed.credentials.email, 'ops@corp.local');
  assert.equal(parsed.credentials.password.length, 16);
  assert.equal(parsed.urls.studio, 'http://127.0.0.1:7080');
  assert.equal(parsed.urls.sandbox, 'http://127.0.0.1:7081');
  assert.equal(parsed.urls.pocketbaseAdmin, 'http://127.0.0.1:8190/_/');

  const composeRaw = await fs.readFile(path.join(stackDir, 'docker-compose.yml'), 'utf8');
  assert.match(composeRaw, /pocketbase:/);
  assert.match(composeRaw, /toolbay:/);
  assert.match(composeRaw, /TOOLBAY_AUTH_PB_URL:\s*http:\/\/pocketbase:8090/);
  assert.match(composeRaw, /PB_PORT:\s*"8090"/);
  assert.match(composeRaw, /\$\{PB_IMAGE:-registry\.corp\.local\/pocketbase:0\.25\}/);
  assert.match(composeRaw, /\$\{TOOLBAY_IMAGE:-registry\.corp\.local\/toolbay:v0\.4\.2\}/);
  assert.match(composeRaw, /\/api\/health/);
  assert.match(composeRaw, /\/api\/toolbay\/health/);
  assert.equal(composeRaw.includes('container_name'), false);

  const envRaw = await fs.readFile(path.join(stackDir, '.env'), 'utf8');
  const envMap = parseDotEnv(envRaw);
  assert.equal(envMap.TOOLBAY_PORT, '7080');
  assert.equal(envMap.TOOLBAY_SANDBOX_PORT, '7081');
  assert.equal(envMap.PB_PORT, '8190');
  assert.equal(envMap.TOOLBAY_ADMIN_EMAIL, 'ops@corp.local');
  assert.equal(envMap.PB_ADMIN_EMAIL, 'ops@corp.local');
  assert.equal(envMap.TOOLBAY_ADMIN_PASSWORD, parsed.credentials.password);
  assert.equal(envMap.PB_ADMIN_PASSWORD, parsed.credentials.password);
  assert.match(envMap.TOOLBAY_SECRET, /^[0-9a-f]{64}$/);

  const dryUpRes = await runStackCLI(['stack', 'up', '--dir', stackDir, '--dry-run', '--json']);
  assert.equal(dryUpRes.code, 0, dryUpRes.stderr);
  const upParsed = JSON.parse(dryUpRes.stdout);
  assert.equal(upParsed.action, 'up');
  assert.equal(upParsed.dryRun, true);
  assert.equal(upParsed.envCreated, false);
  assert.deepEqual(upParsed.ports, { studio: 7080, sandbox: 7081, pocketbase: 8190 });
  assert.equal(upParsed.credentials.password, parsed.credentials.password);

  const humanRes = await runStackCLI(['stack', 'up', '--dir', stackDir, '--dry-run']);
  assert.equal(humanRes.code, 0, humanRes.stderr);
  assert.match(humanRes.stdout, /\[dry-run\]/);
  assert.match(humanRes.stdout, /http:\/\/127\.0\.0\.1:7080/);
  assert.match(humanRes.stdout, /http:\/\/127\.0\.0\.1:7081/);
  assert.match(humanRes.stdout, /http:\/\/127\.0\.0\.1:8190\/_\//);
});

test('CLI stack up --mode standalone --dry-run --json omits pocketbase service', async (t) => {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-stack-standalone-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });

  const stackDir = path.join(tmpDir, 'standalone');
  const res = await runStackCLI([
    'stack',
    'up',
    '--dir',
    stackDir,
    '--mode',
    'standalone',
    '--password',
    'custom-pass-1234',
    '--dry-run',
    '--json',
  ]);
  assert.equal(res.code, 0, res.stderr);
  const parsed = JSON.parse(res.stdout);
  assert.equal(parsed.mode, 'standalone');
  assert.equal(parsed.ports.pocketbase, null);
  assert.equal(parsed.images.pocketbase, null);
  assert.equal(parsed.urls.pocketbaseAdmin, null);
  assert.equal(parsed.credentials.password, 'custom-pass-1234');

  const composeRaw = await fs.readFile(path.join(stackDir, 'docker-compose.yml'), 'utf8');
  assert.match(composeRaw, /toolbay:/);
  assert.equal(composeRaw.includes('pocketbase'), false);
  assert.equal(composeRaw.includes('TOOLBAY_AUTH_PB_URL'), false);
  assert.equal(composeRaw.includes('container_name'), false);
});

test('CLI stack preserves .env unless --force-env is passed', async (t) => {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-stack-env-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });

  const stackDir = path.join(tmpDir, 'persist');
  const first = JSON.parse(
    (await runStackCLI(['stack', 'init', '--dir', stackDir, '--port', '7780', '--json'])).stdout
  );
  const firstEnv = parseDotEnv(await fs.readFile(path.join(stackDir, '.env'), 'utf8'));

  // Second run without --force-env preserves .env and reflects existing config
  const second = JSON.parse(
    (await runStackCLI(['stack', 'up', '--dir', stackDir, '--port', '9999', '--dry-run', '--json'])).stdout
  );
  assert.equal(second.envCreated, false);
  assert.equal(second.ports.studio, 7780);
  const secondEnv = parseDotEnv(await fs.readFile(path.join(stackDir, '.env'), 'utf8'));
  assert.equal(secondEnv.TOOLBAY_SECRET, firstEnv.TOOLBAY_SECRET);
  assert.equal(secondEnv.TOOLBAY_ADMIN_PASSWORD, first.credentials.password);

  // Third run with --force-env regenerates .env and secrets
  const third = JSON.parse(
    (await runStackCLI(['stack', 'init', '--dir', stackDir, '--port', '9080', '--force-env', '--json'])).stdout
  );
  assert.equal(third.envCreated, true);
  assert.equal(third.ports.studio, 9080);
  const thirdEnv = parseDotEnv(await fs.readFile(path.join(stackDir, '.env'), 'utf8'));
  assert.notEqual(thirdEnv.TOOLBAY_SECRET, firstEnv.TOOLBAY_SECRET);
  assert.match(thirdEnv.TOOLBAY_SECRET, /^[0-9a-f]{64}$/);
});

test('CLI stack validates mode, port ranges, duplicate ports, and subcommands', async (t) => {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-stack-val-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });

  const badMode = await runStackCLI(['stack', 'init', '--dir', tmpDir, '--mode', 'cluster']);
  assert.equal(badMode.code, 1);
  assert.match(badMode.stderr, /--mode must be one of/);

  const badPortZero = await runStackCLI(['stack', 'init', '--dir', tmpDir, '--port', '0']);
  assert.equal(badPortZero.code, 1);
  assert.match(badPortZero.stderr, /1 and 65535/);

  const badPortHigh = await runStackCLI(['stack', 'init', '--dir', tmpDir, '--pb-port', '70000']);
  assert.equal(badPortHigh.code, 1);
  assert.match(badPortHigh.stderr, /1 and 65535/);

  const dupStudioPb = await runStackCLI(['stack', 'init', '--dir', tmpDir, '--port', '8090']);
  assert.equal(dupStudioPb.code, 1);
  assert.match(dupStudioPb.stderr, /must be different/);

  const dupStudioSandbox = await runStackCLI(['stack', 'init', '--dir', tmpDir, '--port', '6081']);
  assert.equal(dupStudioSandbox.code, 1);
  assert.match(dupStudioSandbox.stderr, /must be different/);

  const dupSandboxPb = await runStackCLI(['stack', 'init', '--dir', tmpDir, '--sandbox-port', '8090']);
  assert.equal(dupSandboxPb.code, 1);
  assert.match(dupSandboxPb.stderr, /must be different/);

  const helpSub = await runStackCLI(['stack', 'help']);
  assert.equal(helpSub.code, 0, helpSub.stderr);
  assert.match(helpSub.stdout, /toolbay stack up/);

  const helpFlag = await runStackCLI(['stack', '--help']);
  assert.equal(helpFlag.code, 0, helpFlag.stderr);
  assert.match(helpFlag.stdout, /toolbay stack up/);

  const missingSub = await runStackCLI(['stack']);
  assert.equal(missingSub.code, 1);
  assert.match(missingSub.stderr, /Usage: toolbay stack/);

  const invalidSub = await runStackCLI(['stack', 'bogus']);
  assert.equal(invalidSub.code, 1);
  assert.match(invalidSub.stderr, /Usage: toolbay stack/);
});

test('stack helpers: buildStackComposeYAML, waitForHealth, and checkPortsAvailable', async (t) => {
  const defaultYaml = buildStackComposeYAML();
  assert.match(defaultYaml, /\$\{PB_IMAGE:-ghcr\.io\/muchobien\/pocketbase:latest\}/);
  assert.match(defaultYaml, /\$\{TOOLBAY_IMAGE:-ghcr\.io\/sivan757\/toolbay:latest\}/);
  assert.throws(() => buildStackComposeYAML({ mode: 'invalid' }), /--mode/);

  let hits = 0;
  const srv = http.createServer((req, res) => {
    hits++;
    if (hits < 2) {
      res.writeHead(503).end('starting');
      return;
    }
    res.writeHead(200, { 'Content-Type': 'application/json' }).end('{"ok":true}');
  });
  await new Promise((resolve) => srv.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve) => srv.close(resolve)));
  const port = srv.address().port;

  const health = await waitForHealth(`http://127.0.0.1:${port}/api/toolbay/health`, 5000);
  assert.equal(health.ok, true);
  assert.ok(hits >= 2);

  await assert.rejects(
    () => checkPortsAvailable([port]),
    /already in use/
  );
});

const TINY_PNG = Buffer.from([
  0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
  0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
]);
const TINY_JPEG = Buffer.from([0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 0x4a, 0x46, 0x49, 0x46]);

test('ToolBayClient new methods: tableAcl, rows CRUD, OG image, tokens, and analytics opts', async (t) => {
  const origFetch = globalThis.fetch;
  const calls = [];
  t.after(() => {
    globalThis.fetch = origFetch;
  });

  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url, init });
    return new Response(JSON.stringify({ ok: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  };

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-api-new-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const jpgPath = path.join(tmpDir, 'cover.jpeg');
  const badPngPath = path.join(tmpDir, 'broken.png');
  await fs.writeFile(jpgPath, TINY_JPEG);
  await fs.writeFile(badPngPath, Buffer.from('not-a-png'));

  const client = new ToolBayClient('https://toolbay.example.com', 'tb_tok');

  await client.setTableACL('market', 'submissions', 'append_only');
  await client.addRow('market', 'plugins', { name: 'foo' });
  await client.updateRow('market', 'plugins', 'row_1', { name: 'bar' }, true);
  await client.deleteRow('market', 'plugins', 'row_1');
  await client.uploadOGImage('market', jpgPath);
  await client.deleteOGImage('market');
  await client.listTokens();
  await client.createToken({ name: 'ci-market', scopes: ['deploy', 'data:read'], slug: 'market', allowedSlugs: ['market'] });
  await client.deleteToken('tok_123');
  await client.analytics('market', 7, { event: 'one_click_import', groupBy: ['plugin', 'mode'], limit: 20 });

  assert.equal(calls[0].url, 'https://toolbay.example.com/api/toolbay/tools/market/table-acl');
  assert.equal(calls[0].init.method, 'PUT');
  assert.deepEqual(JSON.parse(calls[0].init.body), { table: 'submissions', mode: 'append_only' });

  assert.equal(calls[1].url, 'https://toolbay.example.com/api/v2/apps/market/tables/plugins');
  assert.equal(calls[1].init.method, 'POST');
  assert.deepEqual(JSON.parse(calls[1].init.body), { data: { name: 'foo' } });

  assert.equal(calls[2].url, 'https://toolbay.example.com/api/v2/apps/market/tables/plugins/row_1');
  assert.equal(calls[2].init.method, 'PATCH');
  assert.deepEqual(JSON.parse(calls[2].init.body), { data: { name: 'bar' }, replace: true });

  assert.equal(calls[3].url, 'https://toolbay.example.com/api/v2/apps/market/tables/plugins/row_1');
  assert.equal(calls[3].init.method, 'DELETE');

  assert.equal(calls[4].url, 'https://toolbay.example.com/api/toolbay/tools/market/og-image');
  assert.equal(calls[4].init.method, 'PUT');
  assert.ok(calls[4].init.body instanceof FormData);
  assert.equal(new Headers(calls[4].init.headers).has('Content-Type'), false);
  const uploadedFile = calls[4].init.body.get('file');
  assert.equal(uploadedFile.name, 'cover.jpeg');
  assert.equal(uploadedFile.type, 'image/jpeg');

  assert.equal(calls[5].url, 'https://toolbay.example.com/api/toolbay/tools/market/og-image');
  assert.equal(calls[5].init.method, 'DELETE');

  assert.equal(calls[6].url, 'https://toolbay.example.com/api/toolbay/tokens');
  assert.equal(calls[7].url, 'https://toolbay.example.com/api/toolbay/tokens');
  assert.equal(calls[7].init.method, 'POST');
  assert.deepEqual(JSON.parse(calls[7].init.body), {
    name: 'ci-market',
    scopes: ['deploy', 'data:read'],
    slug: 'market',
    allowed_slugs: ['market'],
  });
  assert.equal(calls[8].url, 'https://toolbay.example.com/api/toolbay/tokens/tok_123');
  assert.equal(calls[8].init.method, 'DELETE');

  const statsUrl = new URL(calls[9].url);
  assert.equal(statsUrl.pathname, '/api/toolbay/tools/market/analytics');
  assert.equal(statsUrl.searchParams.get('days'), '7');
  assert.equal(statsUrl.searchParams.get('event'), 'one_click_import');
  assert.equal(statsUrl.searchParams.get('group_by'), 'plugin,mode');
  assert.equal(statsUrl.searchParams.get('limit'), '20');

  await assert.rejects(() => client.uploadOGImage('market', badPngPath), /Invalid PNG file/);
});

test('CLI table acl lists permissions, updates mode, and rejects invalid mode', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/market') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          tool: {
            slug: 'market',
            name: 'Plugin Market',
            kv_readonly: true,
            table_acl: { submissions: 'append_only', catalog: 'read_only' },
          },
        })
      );
      return;
    }
    if (req.method === 'PUT' && req.url === '/api/toolbay/tools/market/table-acl') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          slug: 'market',
          table_acl: { [req.json.table]: req.json.mode },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const listText = await runCLI(['table', 'acl', 'market']);
  assert.equal(listText.code, 0, listText.stderr);
  assert.match(listText.stdout, /kv_readonly:\s*true/);
  assert.match(listText.stdout, /submissions\s+append_only/);
  assert.match(listText.stdout, /catalog\s+read_only/);

  const listJson = await runCLI(['table', 'acl', 'market', '--json']);
  assert.equal(listJson.code, 0, listJson.stderr);
  assert.deepEqual(JSON.parse(listJson.stdout), {
    slug: 'market',
    kv_readonly: true,
    table_acl: { submissions: 'append_only', catalog: 'read_only' },
  });

  const setRes = await runCLI(['table', 'acl', 'market', 'submissions', 'append_only', '--json']);
  assert.equal(setRes.code, 0, setRes.stderr);
  assert.deepEqual(JSON.parse(setRes.stdout), {
    slug: 'market',
    table_acl: { submissions: 'append_only' },
  });
  const putReq = requests.find((r) => r.method === 'PUT');
  assert.deepEqual(putReq.json, { table: 'submissions', mode: 'append_only' });

  const badMode = await runCLI(['table', 'acl', 'market', 'submissions', 'write_only']);
  assert.equal(badMode.code, 1);
  assert.match(badMode.stderr, /Invalid table ACL mode/);
});

test('CLI data add, update --replace, rm, and kv set @file.json', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'POST' && req.url === '/api/v2/apps/market/tables/plugins') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ id: 'row_1', table_name: 'plugins', data: req.json.data }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/v2/apps/market/tables/plugins/row_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          id: 'row_1',
          table_name: 'plugins',
          data: req.json.data,
          replace: req.json.replace,
        })
      );
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/v2/apps/market/tables/plugins/row_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    if (req.method === 'PUT' && req.url === '/api/v2/apps/market/kv/catalog') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ key: 'catalog', value: req.json.value }));
      return;
    }
    res.writeHead(404).end();
  });

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-data-cli-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const rowFile = path.join(tmpDir, 'row.json');
  const catalogFile = path.join(tmpDir, 'catalog.json');
  await fs.writeFile(rowFile, JSON.stringify({ name: 'lint-helper', version: '1.0.0' }), 'utf8');
  await fs.writeFile(catalogFile, JSON.stringify([{ id: 'p1', title: 'Plugin 1' }]), 'utf8');

  const addRes = await runCLI(['data', 'add', 'market', 'plugins', `@${rowFile}`, '--json']);
  assert.equal(addRes.code, 0, addRes.stderr);
  assert.deepEqual(JSON.parse(addRes.stdout).data, { name: 'lint-helper', version: '1.0.0' });

  const updRes = await runCLI([
    'data',
    'update',
    'market',
    'plugins',
    'row_1',
    '{"name":"lint-helper","version":"2.0.0"}',
    '--replace',
    '--json',
  ]);
  assert.equal(updRes.code, 0, updRes.stderr);
  assert.equal(JSON.parse(updRes.stdout).replace, true);
  const patchReq = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patchReq.json, { data: { name: 'lint-helper', version: '2.0.0' }, replace: true });

  const rmRes = await runCLI(['data', 'rm', 'market', 'plugins', 'row_1', '--json']);
  assert.equal(rmRes.code, 0, rmRes.stderr);
  assert.deepEqual(JSON.parse(rmRes.stdout), { deleted: true });

  const kvRes = await runCLI(['kv', 'set', 'market', 'catalog', `@${catalogFile}`, '--json']);
  assert.equal(kvRes.code, 0, kvRes.stderr);
  assert.deepEqual(JSON.parse(kvRes.stdout).value, [{ id: 'p1', title: 'Plugin 1' }]);
});

test('CLI stats supports --event, --group-by, --limit and prints breakdown & available_prop_keys', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url.startsWith('/api/toolbay/tools/market/analytics')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          slug: 'market',
          days: 7,
          totals: { views: 100, uv: 42, interactions: 20, data_writes: 5, custom_events: 18 },
          available_prop_keys: ['plugin', 'mode', 'source'],
          breakdown: [
            { dims: { plugin: 'eslint', mode: 'auto' }, count: 12, uv: 9 },
            { dims: { plugin: 'prettier', mode: 'manual' }, count: 6 },
          ],
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const textRes = await runCLI([
    'stats',
    'market',
    '--event',
    'one_click_import',
    '--group-by',
    'plugin,mode',
    '--limit',
    '20',
  ]);
  assert.equal(textRes.code, 0, textRes.stderr);
  assert.match(textRes.stdout, /plugin, mode, source/);
  assert.match(textRes.stdout, /plugin=eslint, mode=auto\s+12 \(UV 9\)/);
  assert.match(textRes.stdout, /plugin=prettier, mode=manual\s+6/);

  const parsedUrl = new URL(`http://127.0.0.1${requests[0].url}`);
  assert.equal(parsedUrl.searchParams.get('days'), '7');
  assert.equal(parsedUrl.searchParams.get('event'), 'one_click_import');
  assert.equal(parsedUrl.searchParams.get('group_by'), 'plugin,mode');
  assert.equal(parsedUrl.searchParams.get('limit'), '20');
});

test('CLI token ls, create --slug --scope, and revoke', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && (req.url === '/api/toolbay/tokens' || req.url === '/api/toolbay/tokens?all=true')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      const items = [
        {
          id: 'tok_1',
          name: 'ci-market',
          token_prefix: 'tb_abc',
          owner_id: 'u_self',
          owner_name: 'Sivan',
          scopes: ['deploy', 'data:read'],
          allowed_slugs: ['market'],
          last_used_at: '2026-12-10T01:00:00Z',
        },
      ];
      if (req.url.includes('all=true')) {
        items.push({
          id: 'tok_other',
          name: 'CLI · peer',
          token_prefix: 'tb_oth',
          owner_id: 'u_peer',
          owner_name: 'Peer',
          scopes: ['deploy', 'read'],
          allowed_slugs: [],
          last_used_at: '2026-12-21T01:00:00Z',
        });
      }
      res.end(JSON.stringify({ items }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/market') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          tool: { slug: 'market', name: 'Market', active_version: 2 },
          versions: [
            {
              version: 2,
              is_active: true,
              created: '2026-12-21T10:00:00Z',
              changelog: 'cli deploy',
              published_by_name: 'Peer',
              published_via: 'CLI · peer',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tokens') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          raw_token: 'tb_secret_once_999',
          token: {
            id: 'tok_2',
            name: req.json.name,
            token_prefix: 'tb_sec',
            scopes: req.json.scopes,
            slug: req.json.slug,
            allowed_slugs: req.json.allowed_slugs,
          },
        })
      );
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tokens/tok_2') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    res.writeHead(404).end();
  });

  const lsRes = await runCLI(['token', 'ls']);
  assert.equal(lsRes.code, 0, lsRes.stderr);
  assert.match(lsRes.stdout, /tok_1\s+tb_abc\s+ci-market\s+\[deploy,data:read\]\s+slugs=market/);
  assert.doesNotMatch(lsRes.stdout, /tok_other/);

  const lsAllRes = await runCLI(['token', 'ls', '--all']);
  assert.equal(lsAllRes.code, 0, lsAllRes.stderr);
  assert.match(lsAllRes.stdout, /tok_other\s+tb_oth\s+CLI · peer.*owner=Peer/);

  const verRes = await runCLI(['versions', 'market']);
  assert.equal(verRes.code, 0, verRes.stderr);
  assert.match(verRes.stdout, /v2 \*.*by=Peer\(CLI · peer\)\s+cli deploy/);

  const createRes = await runCLI(['token', 'create', '--slug', 'market', '--scope', 'deploy,data:read']);
  assert.equal(createRes.code, 0, createRes.stderr);
  assert.match(createRes.stdout, /ci-market/);
  assert.match(createRes.stdout, /tb_secret_once_999/);
  assert.match(createRes.stdout, /仅在创建时显示这一次/);
  const postReq = requests.find((r) => r.method === 'POST');
  assert.deepEqual(postReq.json, {
    name: 'ci-market',
    scopes: ['deploy', 'data:read'],
    slug: 'market',
    allowed_slugs: ['market'],
  });

  const revokeRes = await runCLI(['token', 'revoke', 'tok_2', '--json']);
  assert.equal(revokeRes.code, 0, revokeRes.stderr);
  assert.deepEqual(JSON.parse(revokeRes.stdout), { deleted: true });
});

test('CLI deploy and share support --table-acl, --kv-readonly, --og-image, and --clear-og-image', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn', sandbox_wildcard_scheme: 'https' }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/publish') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'market', name: 'Market' }, version: { version: 1 } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/market') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'market', name: 'Market', kv_readonly: req.json.kv_readonly } }));
      return;
    }
    if (req.method === 'PUT' && req.url === '/api/toolbay/tools/market/og-image') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'market', name: 'Market', has_custom_og_image: true } }));
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/market/og-image') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    res.writeHead(404).end();
  });

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-og-cli-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  const pngPath = path.join(tmpDir, 'og.png');
  await fs.writeFile(htmlPath, '<h1>Market</h1>', 'utf8');
  await fs.writeFile(pngPath, TINY_PNG);

  const deployRes = await runCLI([
    'deploy',
    htmlPath,
    '--slug',
    'market',
    '--table-acl',
    'submissions:append_only',
    '--kv-readonly',
    'true',
    '--og-image',
    pngPath,
    '--json',
  ]);
  assert.equal(deployRes.code, 0, deployRes.stderr);
  const pubReq = requests.find((r) => r.url === '/api/toolbay/tools/publish');
  assert.match(pubReq.rawBody, /name="table_acl"[\s\S]*submissions:append_only/);
  assert.match(pubReq.rawBody, /name="kv_readonly"[\s\S]*true/);
  assert.match(pubReq.rawBody, /name="og_image"; filename="og\.png"/);
  assert.match(pubReq.rawBody, /Content-Type: image\/png/);

  requests.length = 0;
  const shareUpRes = await runCLI([
    'share',
    'market',
    '--kv-readonly',
    'true',
    '--og-image',
    pngPath,
  ]);
  assert.equal(shareUpRes.code, 0, shareUpRes.stderr);
  assert.match(shareUpRes.stdout, /KV 只读 \(kv_readonly\)：是/);
  assert.match(shareUpRes.stdout, /分享封面图 \(og_image\)：已上传 \(og\.png\)/);
  const patchReq = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patchReq.json, { kv_readonly: true });
  const ogPutReq = requests.find((r) => r.method === 'PUT' && r.url === '/api/toolbay/tools/market/og-image');
  assert.ok(ogPutReq);
  assert.match(ogPutReq.rawBody, /name="file"; filename="og\.png"/);

  requests.length = 0;
  const shareClearRes = await runCLI(['share', 'market', '--clear-og-image', '--json']);
  assert.equal(shareClearRes.code, 0, shareClearRes.stderr);
  assert.equal(JSON.parse(shareClearRes.stdout).deleted, true);
  assert.ok(requests.some((r) => r.method === 'DELETE' && r.url === '/api/toolbay/tools/market/og-image'));
});

test('ToolBayClient listBlobs, deleteBlob, and deploy with proxyAllow send expected requests', async (t) => {
  const origFetch = globalThis.fetch;
  const calls = [];
  t.after(() => {
    globalThis.fetch = origFetch;
  });

  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url, init });
    return new Response(JSON.stringify({ ok: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  };

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-blobs-api-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  await fs.writeFile(htmlPath, '<h1>Market</h1>', 'utf8');

  const client = new ToolBayClient('https://toolbay.example.com', 'tb_blob_tok');

  await client.listBlobs('plugin-market');
  await client.deleteBlob('plugin-market', '@acme/lint', '1.2.0');
  await client.deploy(htmlPath, { slug: 'plugin-market', proxyAllow: 'api.github.com/repos/*' });
  await client.deploy(htmlPath, { slug: 'plain-app' });

  assert.equal(calls.length, 4);
  assert.equal(calls[0].url, 'https://toolbay.example.com/api/toolbay/tools/plugin-market/blobs');
  assert.equal(calls[0].init.method, undefined);

  assert.equal(
    calls[1].url,
    'https://toolbay.example.com/api/toolbay/tools/plugin-market/blobs/%40acme%2Flint/1.2.0'
  );
  assert.equal(calls[1].init.method, 'DELETE');

  assert.equal(calls[2].url, 'https://toolbay.example.com/api/toolbay/tools/publish');
  assert.equal(calls[2].init.body.get('proxy_allow'), 'api.github.com/repos/*');

  assert.equal(calls[3].init.body.has('proxy_allow'), false);
});

test('CLI blobs ls and blobs rm print package details, support --json, and validate args', async (t) => {
  const blobsPayload = {
    total_bytes: 3072,
    items: [
      {
        package_id: 'eslint-helper',
        owner_id: 'usr_1',
        owner_name: 'Alice',
        latest: '1.2.0',
        release_count: 2,
        total_bytes: 3072,
        versions: [
          {
            version: '1.2.0',
            size: 2048,
            url: 'https://plugin-market.app.toolbay.kapukapu.cn/_blobs/plugin-market/eslint-helper/1.2.0.zip',
          },
          {
            version: '1.0.0',
            size: 1024,
            url: 'https://plugin-market.app.toolbay.kapukapu.cn/_blobs/plugin-market/eslint-helper/1.0.0.tar.gz',
          },
        ],
      },
    ],
  };

  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/plugin-market/blobs') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(blobsPayload));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/empty-app/blobs') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ total_bytes: 0, items: [] }));
      return;
    }
    if (
      req.method === 'DELETE' &&
      req.url === '/api/toolbay/tools/plugin-market/blobs/eslint-helper/1.0.0'
    ) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true, package_id: 'eslint-helper', version: '1.0.0' }));
      return;
    }
    res.writeHead(404).end();
  });

  const lsRes = await runCLI(['blobs', 'ls', 'plugin-market']);
  assert.equal(lsRes.code, 0, lsRes.stderr);
  assert.match(lsRes.stdout, /总计 3\.0 KB/);
  assert.match(lsRes.stdout, /eslint-helper/);
  assert.match(lsRes.stdout, /owner=Alice/);
  assert.match(lsRes.stdout, /latest=1\.2\.0/);
  assert.match(lsRes.stdout, /releases=2/);
  assert.match(lsRes.stdout, /size=3\.0 KB/);
  assert.match(lsRes.stdout, /1\.2\.0 \(2\.0 KB\)/);
  assert.match(lsRes.stdout, /_blobs\/plugin-market\/eslint-helper\/1\.2\.0\.zip/);
  assert.match(lsRes.stdout, /_blobs\/plugin-market\/eslint-helper\/1\.0\.0\.tar\.gz/);

  const lsJsonRes = await runCLI(['blobs', 'ls', 'plugin-market', '--json']);
  assert.equal(lsJsonRes.code, 0, lsJsonRes.stderr);
  assert.deepEqual(JSON.parse(lsJsonRes.stdout), blobsPayload);

  const emptyRes = await runCLI(['blobs', 'ls', 'empty-app']);
  assert.equal(emptyRes.code, 0, emptyRes.stderr);
  assert.match(emptyRes.stdout, /暂无发布包/);

  const rmRes = await runCLI(['blobs', 'rm', 'plugin-market', 'eslint-helper', '1.0.0']);
  assert.equal(rmRes.code, 0, rmRes.stderr);
  assert.match(rmRes.stdout, /plugin-market\/eslint-helper@1\.0\.0/);

  const rmJsonRes = await runCLI(['blobs', 'rm', 'plugin-market', 'eslint-helper', '1.0.0', '--json']);
  assert.equal(rmJsonRes.code, 0, rmJsonRes.stderr);
  assert.deepEqual(JSON.parse(rmJsonRes.stdout), {
    deleted: true,
    package_id: 'eslint-helper',
    version: '1.0.0',
  });

  const badUsage = await runCLI(['blobs', 'rm', 'plugin-market', 'eslint-helper']);
  assert.equal(badUsage.code, 1);
  assert.match(badUsage.stderr, /Usage:/);
  assert.equal(
    requests.filter((r) => r.method === 'DELETE').length,
    2
  );
});

test('CLI deploy and share support --proxy-allow patterns and none', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn',
          sandbox_wildcard_scheme: 'https',
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/publish') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'gh-explorer', name: 'GH Explorer' }, version: { version: 1 } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/gh-explorer') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          tool: { slug: 'gh-explorer', name: 'GH Explorer', proxy_allow: req.json.proxy_allow },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-proxy-cli-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  await fs.writeFile(htmlPath, '<h1>GH Explorer</h1>', 'utf8');

  const deployRes = await runCLI([
    'deploy',
    htmlPath,
    '--slug',
    'gh-explorer',
    '--proxy-allow',
    'api.github.com/repos/*',
    '--json',
  ]);
  assert.equal(deployRes.code, 0, deployRes.stderr);
  const pubReq = requests.find((r) => r.url === '/api/toolbay/tools/publish');
  assert.match(pubReq.rawBody, /name="proxy_allow"[\s\S]*api\.github\.com\/repos\/\*/);

  requests.length = 0;
  const shareSetRes = await runCLI([
    'share',
    'gh-explorer',
    '--proxy-allow',
    'api.github.com/repos/*',
  ]);
  assert.equal(shareSetRes.code, 0, shareSetRes.stderr);
  assert.match(shareSetRes.stdout, /代理白名单 \(proxy_allow\)：api\.github\.com\/repos\/\*/);
  const patchSet = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patchSet.json, { proxy_allow: ['api.github.com/repos/*'] });

  requests.length = 0;
  const shareMultiRes = await runCLI([
    'share',
    'gh-explorer',
    '--proxy-allow',
    'api.github.com/repos/foo/*, api.github.com/repos/bar/*',
    '--json',
  ]);
  assert.equal(shareMultiRes.code, 0, shareMultiRes.stderr);
  const patchMulti = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patchMulti.json, {
    proxy_allow: ['api.github.com/repos/foo/*', 'api.github.com/repos/bar/*'],
  });

  requests.length = 0;
  const shareNoneRes = await runCLI(['share', 'gh-explorer', '--proxy-allow', 'none', '--json']);
  assert.equal(shareNoneRes.code, 0, shareNoneRes.stderr);
  assert.deepEqual(JSON.parse(shareNoneRes.stdout).tool.proxy_allow, []);
  const patchNone = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patchNone.json, { proxy_allow: [] });

  requests.length = 0;
  const shareOffRes = await runCLI(['share', 'gh-explorer', '--proxy-allow', 'off']);
  assert.equal(shareOffRes.code, 0, shareOffRes.stderr);
  assert.match(shareOffRes.stdout, /\(已清空\)/);
  assert.deepEqual(requests.find((r) => r.method === 'PATCH').json, { proxy_allow: [] });

  const invalidRes = await runCLI(['share', 'gh-explorer', '--proxy-allow']);
  assert.equal(invalidRes.code, 1);
  assert.match(invalidRes.stderr, /--proxy-allow requires/);
});

test('ToolBayClient Plan B & Webhooks methods send expected requests', async (t) => {
  const origFetch = globalThis.fetch;
  const calls = [];
  t.after(() => {
    globalThis.fetch = origFetch;
  });

  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url, init });
    return new Response(JSON.stringify({ ok: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  };

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-planb-api-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  await fs.writeFile(htmlPath, '<h1>Orders</h1>', 'utf8');

  const client = new ToolBayClient('https://toolbay.example.com/', 'tb_planb_tok');

  await client.queryTable('orders-app', 'orders', {
    where: ['status:open', 'paid:false'],
    q: 'noodles',
    sort: '-created',
    limit: 25,
    offset: 50,
  });
  await client.updateRow(
    'orders-app',
    'orders',
    'row_9',
    { status: 'approved' },
    {
      replace: false,
      expectedUpdated: '2026-12-10T10:00:00Z',
      expect: { status: 'pending' },
    }
  );
  await client.deploy(htmlPath, {
    slug: 'orders-app',
    apiSpec: JSON.stringify({ version: 1, actions: { approve: { table: 'orders' } } }),
  });
  await client.getAppAPISpec('orders-app');
  await client.setAppAPISpec('orders-app', '{"version":1,"actions":{}}');
  await client.deleteAppAPISpec('orders-app');
  await client.getAppOpenAPI('orders-app');
  await client.listAppActions('orders-app');
  await client.callAppAction('orders-app', 'approve_order', { id: 'row_9' });

  assert.equal(calls.length, 9);

  const queryUrl = new URL(calls[0].url);
  assert.equal(queryUrl.pathname, '/api/v2/apps/orders-app/tables/orders');
  assert.deepEqual(queryUrl.searchParams.getAll('where'), ['status:open', 'paid:false']);
  assert.equal(queryUrl.searchParams.get('q'), 'noodles');
  assert.equal(queryUrl.searchParams.get('sort'), '-created');
  assert.equal(queryUrl.searchParams.get('limit'), '25');
  assert.equal(queryUrl.searchParams.get('offset'), '50');

  assert.equal(calls[1].url, 'https://toolbay.example.com/api/v2/apps/orders-app/tables/orders/row_9');
  assert.equal(calls[1].init.method, 'PATCH');
  assert.deepEqual(JSON.parse(calls[1].init.body), {
    data: { status: 'approved' },
    replace: false,
    expected_updated: '2026-12-10T10:00:00Z',
    expect: { status: 'pending' },
  });

  assert.equal(calls[2].url, 'https://toolbay.example.com/api/toolbay/tools/publish');
  assert.equal(
    calls[2].init.body.get('api_spec'),
    JSON.stringify({ version: 1, actions: { approve: { table: 'orders' } } })
  );

  assert.equal(calls[3].url, 'https://toolbay.example.com/api/toolbay/tools/orders-app/api-spec');
  assert.equal(calls[4].url, 'https://toolbay.example.com/api/toolbay/tools/orders-app/api-spec');
  assert.equal(calls[4].init.method, 'PUT');
  assert.equal(calls[4].init.body, '{"version":1,"actions":{}}');
  assert.equal(calls[5].url, 'https://toolbay.example.com/api/toolbay/tools/orders-app/api-spec');
  assert.equal(calls[5].init.method, 'DELETE');

  assert.equal(calls[6].url, 'https://toolbay.example.com/api/v2/apps/orders-app/openapi.json');
  assert.equal(calls[7].url, 'https://toolbay.example.com/api/v2/apps/orders-app/actions');
  assert.equal(calls[8].url, 'https://toolbay.example.com/api/v2/apps/orders-app/actions/approve_order');
  assert.equal(calls[8].init.method, 'POST');
  assert.deepEqual(JSON.parse(calls[8].init.body), { id: 'row_9' });
});

test('CLI data query supports --where, --q, --sort, --limit, --offset and data update supports --expect & --expected-updated', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url.startsWith('/api/v2/apps/orders-app/tables/orders')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ items: [{ id: 'row_1', data: { status: 'open' } }], total: 1 }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/v2/apps/orders-app/tables/orders/row_1') {
      if (req.json.expected_updated === 'stale-ts') {
        res.writeHead(409, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify({ error: 'row modified concurrently', code: 'conflict' }));
        return;
      }
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ id: 'row_1', data: req.json.data, updated: '2026-12-10T12:00:00Z' }));
      return;
    }
    res.writeHead(404).end();
  });

  const qRes = await runCLI([
    'data',
    'query',
    'orders-app',
    'orders',
    '--where',
    'status:open',
    '--where',
    'priority:high,paid:false',
    '--q',
    'lunch',
    '--sort',
    '-created',
    '--limit',
    '20',
    '--offset',
    '40',
    '--json',
  ]);
  assert.equal(qRes.code, 0, qRes.stderr);
  assert.equal(JSON.parse(qRes.stdout).total, 1);

  const parsedUrl = new URL(`http://127.0.0.1${requests[0].url}`);
  assert.deepEqual(parsedUrl.searchParams.getAll('where'), [
    'status:open',
    'priority:high',
    'paid:false',
  ]);
  assert.equal(parsedUrl.searchParams.get('q'), 'lunch');
  assert.equal(parsedUrl.searchParams.get('sort'), '-created');
  assert.equal(parsedUrl.searchParams.get('limit'), '20');
  assert.equal(parsedUrl.searchParams.get('offset'), '40');

  const badSort = await runCLI(['data', 'query', 'orders-app', 'orders', '--sort', 'random']);
  assert.equal(badSort.code, 1);
  assert.match(badSort.stderr, /--sort must be one of/);

  const badWhere = await runCLI(['data', 'query', 'orders-app', 'orders', '--where', 'invalid']);
  assert.equal(badWhere.code, 1);
  assert.match(badWhere.stderr, /Invalid --where/);

  const updRes = await runCLI([
    'data',
    'update',
    'orders-app',
    'orders',
    'row_1',
    '{"status":"approved"}',
    '--expect',
    '{"status":"open"}',
    '--expected-updated',
    '2026-12-10T10:00:00Z',
    '--json',
  ]);
  assert.equal(updRes.code, 0, updRes.stderr);
  assert.equal(JSON.parse(updRes.stdout).data.status, 'approved');
  const patchReq = requests.find((r) => r.method === 'PATCH');
  assert.deepEqual(patchReq.json, {
    data: { status: 'approved' },
    replace: false,
    expect: { status: 'open' },
    expected_updated: '2026-12-10T10:00:00Z',
  });

  const conflictRes = await runCLI([
    'data',
    'update',
    'orders-app',
    'orders',
    'row_1',
    '{"status":"approved"}',
    '--expected-updated',
    'stale-ts',
  ]);
  assert.equal(conflictRes.code, 1);
  assert.match(conflictRes.stderr, /409/);
});

test('CLI deploy --api-spec and toolbay api subcommands work as expected', async (t) => {
  const sampleSpec = {
    version: 1,
    tables: { orders: { schema: { status: { type: 'string' } } } },
    actions: {
      approve_order: {
        description: 'Approve pending order',
        table: 'orders',
        op: 'update',
      },
    },
  };

  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn', sandbox_wildcard_scheme: 'https' }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/publish') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'orders-app', name: 'Orders' }, version: { version: 1 } }));
      return;
    }
    if (req.method === 'PUT' && req.url === '/api/toolbay/tools/orders-app/api-spec') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ ok: true, spec: req.json }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/orders-app/api-spec') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(sampleSpec));
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/orders-app/api-spec') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/v2/apps/orders-app/openapi.json') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ openapi: '3.1.0', info: { title: 'Orders', version: '1.0.0' } }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/v2/apps/orders-app/actions') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          actions: [{ name: 'approve_order', description: 'Approve pending order' }],
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/v2/apps/orders-app/actions/approve_order') {
      if (req.json.id === 'conflict_row') {
        res.writeHead(409, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify({ error: 'expectation mismatch: status is already approved', code: 'precondition_failed' }));
        return;
      }
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ ok: true, id: req.json.id, status: 'approved' }));
      return;
    }
    res.writeHead(404).end();
  });

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-api-cmd-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  const specPath = path.join(tmpDir, 'toolbay.api.json');
  const paramsPath = path.join(tmpDir, 'params.json');
  await fs.writeFile(htmlPath, '<h1>Orders</h1>', 'utf8');
  await fs.writeFile(specPath, JSON.stringify(sampleSpec), 'utf8');
  await fs.writeFile(paramsPath, JSON.stringify({ id: 'row_7' }), 'utf8');

  const depRes = await runCLI(['deploy', htmlPath, '--slug', 'orders-app', '--api-spec', specPath, '--json']);
  assert.equal(depRes.code, 0, depRes.stderr);
  const pubReq = requests.find((r) => r.url === '/api/toolbay/tools/publish');
  assert.match(pubReq.rawBody, /name="api_spec"/);
  assert.match(pubReq.rawBody, /approve_order/);

  const setRes = await runCLI(['api', 'spec', 'set', 'orders-app', specPath]);
  assert.equal(setRes.code, 0, setRes.stderr);
  assert.match(setRes.stdout, /已更新 orders-app 的 App API 声明/);
  const putSpecReq = requests.find((r) => r.method === 'PUT' && r.url === '/api/toolbay/tools/orders-app/api-spec');
  assert.deepEqual(putSpecReq.json, sampleSpec);

  const getRes = await runCLI(['api', 'spec', 'get', 'orders-app']);
  assert.equal(getRes.code, 0, getRes.stderr);
  assert.deepEqual(JSON.parse(getRes.stdout), sampleSpec);

  const openapiRes = await runCLI(['api', 'openapi', 'orders-app']);
  assert.equal(openapiRes.code, 0, openapiRes.stderr);
  assert.equal(JSON.parse(openapiRes.stdout).openapi, '3.1.0');

  const actionsRes = await runCLI(['api', 'actions', 'orders-app']);
  assert.equal(actionsRes.code, 0, actionsRes.stderr);
  assert.match(actionsRes.stdout, /approve_order/);
  assert.match(actionsRes.stdout, /POST \/api\/v2\/apps\/orders-app\/actions\/approve_order/);

  const callRes = await runCLI(['api', 'call', 'orders-app', 'approve_order', '--params', `@${paramsPath}`]);
  assert.equal(callRes.code, 0, callRes.stderr);
  assert.deepEqual(JSON.parse(callRes.stdout), { ok: true, id: 'row_7', status: 'approved' });

  const conflictCall = await runCLI([
    'api',
    'call',
    'orders-app',
    'approve_order',
    '--params',
    '{"id":"conflict_row"}',
  ]);
  assert.equal(conflictCall.code, 1);
  assert.match(conflictCall.stderr, /HTTP 409 Conflict/);
  assert.match(conflictCall.stderr, /precondition_failed/);

  const mcpRes = await runCLI(['api', 'mcp', 'orders-app', '--json']);
  assert.equal(mcpRes.code, 0, mcpRes.stderr);
  const mcpJson = JSON.parse(mcpRes.stdout);
  assert.match(mcpJson.mcp_url, /\/mcp\/orders-app$/);
  assert.equal(mcpJson.mcpServers['toolbay-orders-app'].url, mcpJson.mcp_url);

  const rmRes = await runCLI(['api', 'spec', 'rm', 'orders-app', '--json']);
  assert.equal(rmRes.code, 0, rmRes.stderr);
  assert.deepEqual(JSON.parse(rmRes.stdout), { deleted: true });
});

test('CLI legacy webhook command is removed and conn add supports generic_webhook raw_event + hmac-secret', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'POST' && req.url === '/api/toolbay/connections') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          connection: {
            id: 'conn_raw_1',
            name: req.json.name,
            scope: req.json.scope,
            provider_type: req.json.provider_type,
            config_preview: { url_masked: 'https://hooks.example.com/•••', payload_mode: req.json.config.payload_mode, has_hmac_secret: true },
          },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  const legacyRes = await runCLI(['webhook', 'ls', 'orders-app']);
  assert.notEqual(legacyRes.code, 0, 'legacy webhook subcommand must be removed');

  const addConnRes = await runCLI([
    'conn', 'add',
    '--name', 'Orders Raw Hook',
    '--type', 'generic_webhook',
    '--scope', 'workspace',
    '--workspace', 'ws_1',
    '--url', 'https://hooks.example.com/raw',
    '--hmac-secret', 'whsec_v2_test_123',
    '--payload-mode', 'raw_event',
    '--json',
  ]);
  assert.equal(addConnRes.code, 0, addConnRes.stderr);
  const postConn = requests.find((r) => r.method === 'POST' && r.url === '/api/toolbay/connections');
  assert.equal(postConn.json.provider_type, 'generic_webhook');
  assert.equal(postConn.json.config.hmac_secret, 'whsec_v2_test_123');
  assert.equal(postConn.json.config.payload_mode, 'raw_event');
});


import {
  SKILL_SENTINEL,
  compareSemver,
  installSkill,
  readSkillContent,
  resolveSkillTopic,
} from '../src/skill.mjs';

test('progressive skill helpers support aliases, online fetch, offline fallback, and semver checks', async (t) => {
  assert.equal(compareSemver('v0.8.0', '0.7.0'), 1);
  assert.equal(compareSemver('v0.7.0', '0.7.0'), 0);
  assert.equal(compareSemver('v0.6.9', '0.7.0'), -1);
  assert.equal(compareSemver('dev', '0.7.0'), 0);

  assert.equal(resolveSkillTopic(''), '');
  assert.equal(resolveSkillTopic('api'), 'api-mcp-webhooks');
  assert.equal(resolveSkillTopic('sdk-and-app.md'), 'sdk-and-app');
  assert.equal(resolveSkillTopic('unknown-topic'), null);

  const { baseUrl } = await withMockCLI(t, async (req, res) => {
    if (req.url === '/skills/toolbay/SKILL.md') {
      res.writeHead(200, { 'Content-Type': 'text/markdown' });
      res.end('# Live Entry @ http://mock.toolbay.test\n');
      return;
    }
    if (req.url === '/skills/toolbay/references/api-mcp-webhooks.md') {
      res.writeHead(200, { 'Content-Type': 'text/markdown' });
      res.end('# Live API Reference\n');
      return;
    }
    res.writeHead(404).end();
  });

  const liveEntry = await readSkillContent(baseUrl);
  assert.match(liveEntry, /Live Entry/);

  const liveRef = await readSkillContent(baseUrl, 'api');
  assert.match(liveRef, /Live API Reference/);

  const offlineRef = await readSkillContent('https://custom.example.internal', 'install', { offline: true });
  assert.match(offlineRef, /https:\/\/custom\.example\.internal\/downloads\/toolbay-cli\.tgz/);

  const tmpSkillDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-skill-install-'));
  t.after(async () => {
    await fs.rm(tmpSkillDir, { recursive: true, force: true });
  });
  const installed = await installSkill({ server: 'https://custom.example.internal', target: tmpSkillDir, offline: true });
  assert.equal(installed.length, 1);
  const targetDir = path.dirname(installed[0]);
  const entryText = await fs.readFile(installed[0], 'utf8');
  assert.match(entryText, /progressive_disclosure: "true"/);
  const apiRefInstalled = await fs.readFile(path.join(targetDir, 'references', 'api-mcp-webhooks.md'), 'utf8');
  assert.match(apiRefInstalled, /toolbay\.api\.json/);
});

test('CLI skill show/list, whoami version check, and upgrade --dry-run work cleanly', async (t) => {
  const { runCLI } = await withMockCLI(t, async (req, res) => {
    if (req.url === '/api/toolbay/me') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ user: { name: 'Tester', email: 't@example.com', role: 'user' } }));
      return;
    }
    if (req.url === '/api/toolbay/health') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ status: 'ok', version: 'v9.9.9' }));
      return;
    }
    res.writeHead(404).end();
  });

  const showRes = await runCLI(['skill', 'show', 'api', '--offline']);
  assert.equal(showRes.code, 0, showRes.stderr);
  assert.match(showRes.stdout, /toolbay\.api\.json/);
  assert.ok(showRes.stdout.trimEnd().endsWith(SKILL_SENTINEL));

  const listRes = await runCLI(['skill', 'list', '--offline', '--json']);
  assert.equal(listRes.code, 0, listRes.stderr);
  const manifest = JSON.parse(listRes.stdout);
  assert.equal(manifest.topics.length, 6);
  assert.ok(manifest.topics.some((topic) => topic.id === 'functions'));

  const whoamiRes = await runCLI(['whoami', '--json']);
  assert.equal(whoamiRes.code, 0, whoamiRes.stderr);
  const me = JSON.parse(whoamiRes.stdout);
  assert.equal(me.server_version, 'v9.9.9');
  assert.equal(me.update_available, true);

  const upgradeRes = await runCLI(['upgrade', '--dry-run', '--json']);
  assert.equal(upgradeRes.code, 0, upgradeRes.stderr);
  const up = JSON.parse(upgradeRes.stdout);
  assert.equal(up.dry_run, true);
  assert.equal(up.update_available, true);
  assert.match(up.tarball_url, /\/downloads\/toolbay-cli\.tgz$/);
});

const TINY_WEBP = Buffer.from('UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=', 'base64');

test('thumbnail helper validates PNG/JPEG/WebP, rejects invalid files, and enforces size limit', async (t) => {
  assert.equal(detectThumbnailMime(TINY_PNG, 'shot.png'), 'image/png');
  assert.equal(detectThumbnailMime(TINY_JPEG, 'shot.jpg'), 'image/jpeg');
  assert.equal(detectThumbnailMime(TINY_WEBP, 'shot.webp'), 'image/webp');
  assert.throws(() => detectThumbnailMime(Buffer.from('<svg></svg>'), 'bad.svg'), /png.*webp/i);
  assert.throws(() => detectThumbnailMime(Buffer.from('not-webp'), 'fake.webp'), /Invalid WebP/);
  assert.throws(() => detectThumbnailMime(Buffer.alloc(MAX_THUMBNAIL_BYTES + 1), 'huge.png'), /2 MiB/);

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-thumb-helper-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const webpPath = path.join(tmpDir, 'card.webp');
  await fs.writeFile(webpPath, TINY_WEBP);
  const loaded = await readThumbnailBlob(webpPath);
  assert.equal(loaded.mime, 'image/webp');
  assert.equal(loaded.filename, 'card.webp');
});

test('CLI deploy --thumbnail, --auto-thumbnail, share --thumbnail, and toolbay thumbnail set|capture|rm work cleanly', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn', sandbox_wildcard_scheme: 'https' }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/publish') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({
        tool: { slug: 'thumb-cli', name: 'Thumb CLI', has_passcode: false, has_custom_thumbnail: true, thumbnail_tag: 'abcd1234' },
        version: { version: 2, has_thumbnail: true },
      }));
      return;
    }
    if (req.method === 'PUT' && req.url.startsWith('/api/toolbay/tools/thumb-cli/thumbnail')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({
        tool: { slug: 'thumb-cli', name: 'Thumb CLI', has_custom_thumbnail: true, thumbnail_tag: 'cap56789' },
      }));
      return;
    }
    if (req.method === 'DELETE' && req.url.startsWith('/api/toolbay/tools/thumb-cli/thumbnail')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({
        tool: { slug: 'thumb-cli', name: 'Thumb CLI', has_custom_thumbnail: false },
      }));
      return;
    }
    res.writeHead(404).end();
  });

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-thumb-cli-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  const webpPath = path.join(tmpDir, 'card.webp');
  const mockChrome = path.join(tmpDir, 'mock-chrome.mjs');
  await fs.writeFile(htmlPath, '<h1>Thumb CLI</h1>', 'utf8');
  await fs.writeFile(webpPath, TINY_WEBP);
  await fs.writeFile(
    mockChrome,
    `#!${process.execPath}
import fs from 'node:fs';
const shotArg = process.argv.find((a) => a.startsWith('--screenshot='));
if (!shotArg) process.exit(2);
const outFile = shotArg.slice('--screenshot='.length);
const png = Buffer.from(${JSON.stringify(Array.from(TINY_PNG))});
fs.writeFileSync(outFile, png);
`,
    { mode: 0o755 }
  );

  // 1. deploy --thumbnail <webp>
  const deployExplicit = await runCLI(['deploy', htmlPath, '--slug', 'thumb-cli', '--thumbnail', webpPath, '--json']);
  assert.equal(deployExplicit.code, 0, deployExplicit.stderr);
  const pubReq = requests.find((r) => r.url === '/api/toolbay/tools/publish');
  assert.match(pubReq.rawBody, /name="thumbnail"; filename="card\.webp"/);
  assert.match(pubReq.rawBody, /Content-Type: image\/webp/);
  const explicitJson = JSON.parse(deployExplicit.stdout);
  assert.equal(explicitJson.tool.thumbnail_tag, 'abcd1234');

  // 2. deploy --auto-thumbnail with mock Chrome
  requests.length = 0;
  const deployAuto = await runCLI(
    ['deploy', htmlPath, '--slug', 'thumb-cli', '--auto-thumbnail', '--wait', '10', '--json'],
    { env: { TOOLBAY_NO_AUTO_THUMBNAIL: '0', TOOLBAY_CHROME_PATH: mockChrome } }
  );
  assert.equal(deployAuto.code, 0, deployAuto.stderr);
  const autoJson = JSON.parse(deployAuto.stdout);
  assert.equal(autoJson.thumbnail_captured, true);
  assert.equal(autoJson.tool.thumbnail_tag, 'cap56789');
  assert.ok(requests.some((r) => r.method === 'PUT' && r.url === '/api/toolbay/tools/thumb-cli/thumbnail?version=2'));

  // 3. share --thumbnail and --clear-thumbnail
  requests.length = 0;
  const shareThumb = await runCLI(['share', 'thumb-cli', '--thumbnail', webpPath, '--json']);
  assert.equal(shareThumb.code, 0, shareThumb.stderr);
  assert.ok(requests.some((r) => r.method === 'PUT' && r.url === '/api/toolbay/tools/thumb-cli/thumbnail'));

  requests.length = 0;
  const shareClear = await runCLI(['share', 'thumb-cli', '--clear-thumbnail', '--json']);
  assert.equal(shareClear.code, 0, shareClear.stderr);
  assert.ok(requests.some((r) => r.method === 'DELETE' && r.url === '/api/toolbay/tools/thumb-cli/thumbnail'));

  // 4. toolbay thumbnail set|capture|rm with --version 2
  requests.length = 0;
  const setRes = await runCLI(['thumbnail', 'set', 'thumb-cli', webpPath, '--version', '2', '--json']);
  assert.equal(setRes.code, 0, setRes.stderr);
  assert.ok(requests.some((r) => r.method === 'PUT' && r.url === '/api/toolbay/tools/thumb-cli/thumbnail?version=2'));

  requests.length = 0;
  const capRes = await runCLI(['thumbnail', 'capture', 'thumb-cli', '--version', '2', '--chrome', mockChrome, '--wait', '0', '--json']);
  assert.equal(capRes.code, 0, capRes.stderr);
  const capJson = JSON.parse(capRes.stdout);
  assert.equal(capJson.captured_url, 'https://thumb-cli.app.toolbay.kapukapu.cn/v/2/');
  assert.equal(capJson.bytes, TINY_PNG.length);

  requests.length = 0;
  const rmRes = await runCLI(['thumbnail', 'rm', 'thumb-cli', '--version', '2', '--json']);
  assert.equal(rmRes.code, 0, rmRes.stderr);
  assert.ok(requests.some((r) => r.method === 'DELETE' && r.url === '/api/toolbay/tools/thumb-cli/thumbnail?version=2'));
});

test('CLI workspaces (ws / workspaces) CRUD, member management, and --workspace deploy/ls/share', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_base_url: 'https://toolbay-app.example.com' }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/workspaces') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            { id: 'ws_1', slug: 'zealwon', name: 'Zealwon 团队', kind: 'team', my_role: 'owner', member_count: 3, tool_count: 2 },
          ],
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/workspaces?all=true') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ items: [{ id: 'ws_sys', slug: 'official', name: '兔贝官方', kind: 'team', is_system: true }] }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/workspaces') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ workspace: { id: 'ws_2', slug: req.json.slug, name: req.json.name, description: req.json.description || '', kind: 'team' } }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/workspaces/zealwon/members') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ items: [{ id: 'm1', user_id: 'usr_1', email: 'alice@example.com', name: 'Alice', role: 'owner' }] }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/workspaces/zealwon/members') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ member: { id: 'm2', user_id: 'usr_2', email: req.json.email, name: 'Bob', role: req.json.role } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/workspaces/zealwon/members/usr_2') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ member: { id: 'm2', user_id: 'usr_2', role: req.json.role } }));
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/workspaces/zealwon/members/usr_2') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/publish') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'meal', name: '拼好饭', workspace_id: 'ws_1', workspace_slug: 'zealwon' }, version: { version: 3 } }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools?scope=all&workspace_id=zealwon') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ items: [{ slug: 'meal', name: '拼好饭', active_version: 3, workspace_slug: 'zealwon' }] }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/meal') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'meal', name: '拼好饭', workspace_id: req.json.workspace_id } }));
      return;
    }
    res.writeHead(404).end();
  });

  const lsWs = await runCLI(['ws', 'ls']);
  assert.equal(lsWs.code, 0, lsWs.stderr);
  assert.match(lsWs.stdout, /zealwon/);

  const lsAll = await runCLI(['workspaces', 'ls', '--all', '--json']);
  assert.equal(lsAll.code, 0, lsAll.stderr);
  assert.equal(JSON.parse(lsAll.stdout).items[0].slug, 'official');

  const createWs = await runCLI(['workspaces', 'create', '--slug', 'team-a', '--name', 'Team A', '--desc', 'Core apps', '--json']);
  assert.equal(createWs.code, 0, createWs.stderr);
  assert.equal(JSON.parse(createWs.stdout).workspace.slug, 'team-a');

  const members = await runCLI(['ws', 'members', 'zealwon', '--json']);
  assert.equal(members.code, 0, members.stderr);
  assert.equal(JSON.parse(members.stdout).items[0].email, 'alice@example.com');

  const addMember = await runCLI(['ws', 'member', 'add', 'zealwon', '--email', 'bob@example.com', '--role', 'developer', '--json']);
  assert.equal(addMember.code, 0, addMember.stderr);
  assert.equal(JSON.parse(addMember.stdout).member.role, 'developer');

  const roleUpdate = await runCLI(['ws', 'member', 'role', 'zealwon', 'usr_2', '--role', 'admin', '--json']);
  assert.equal(roleUpdate.code, 0, roleUpdate.stderr);
  assert.equal(JSON.parse(roleUpdate.stdout).member.role, 'admin');

  const rmMember = await runCLI(['ws', 'member', 'rm', 'zealwon', 'usr_2', '--json']);
  assert.equal(rmMember.code, 0, rmMember.stderr);
  assert.equal(JSON.parse(rmMember.stdout).deleted, true);

  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-ws-deploy-'));
  t.after(async () => {
    await fs.rm(tmpDir, { recursive: true, force: true });
  });
  const htmlPath = path.join(tmpDir, 'index.html');
  await fs.writeFile(htmlPath, '<h1>Meal</h1>', 'utf8');

  const deployRes = await runCLI(['deploy', htmlPath, '--slug', 'meal', '--workspace', 'zealwon', '--json']);
  assert.equal(deployRes.code, 0, deployRes.stderr);
  const pubReq = requests.find((r) => r.method === 'POST' && r.url === '/api/toolbay/tools/publish');
  assert.match(pubReq.rawBody, /name="workspace_slug"\r\n\r\nzealwon/);

  const lsFiltered = await runCLI(['ls', '--workspace', 'zealwon']);
  assert.equal(lsFiltered.code, 0, lsFiltered.stderr);
  assert.match(lsFiltered.stdout, /@zealwon/);

  const moveRes = await runCLI(['share', 'meal', '--workspace', 'ws_1', '--json']);
  assert.equal(moveRes.code, 0, moveRes.stderr);
  assert.equal(JSON.parse(moveRes.stdout).tool.workspace_id, 'ws_1');
});

test('CLI connections (conn / connections), notify rules (cron & event), and admin oidc work end-to-end', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/connections?scope=workspace&workspace_id=ws_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            {
              id: 'conn_1',
              name: '拼好饭通知群',
              scope: 'workspace',
              workspace_id: 'ws_1',
              provider_type: 'feishu_webhook',
              enabled: true,
              config_preview: { url_masked: 'https://open.feishu.cn/open-apis/bot/v2/hook/••••1234', has_sign_secret: true },
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/connections') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          connection: {
            id: 'conn_1',
            name: req.json.name,
            scope: req.json.scope,
            provider_type: req.json.provider_type,
            enabled: req.json.enabled,
            config_preview: { url_masked: 'https://open.feishu.cn/open-apis/bot/v2/hook/••••1234' },
          },
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/connections/conn_1/test') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ delivery: { id: 'del_c1', status: 'success', status_code: 200, duration_ms: 85 } }));
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/connections/conn_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/meal/notifications/rules') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          rules: [
            {
              id: 'rule_1',
              name: '拼好饭点餐提醒',
              connection_id: 'conn_1',
              connection_name: '拼好饭通知群',
              enabled: true,
              trigger_type: 'cron',
              cron_expr: '30 10 * * 1,2,4',
              timezone: 'Asia/Shanghai',
              next_run_at: '2026-12-17T02:30:00Z',
              last_status: 'ok',
            },
          ],
          deliveries: [],
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/meal/notifications/rules') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ rule: { id: 'rule_1', ...req.json, next_run_at: '2026-12-17T02:30:00Z' } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/meal/notifications/rules/rule_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ rule: { id: 'rule_1', enabled: req.json.enabled } }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/meal/notifications/rules/rule_1/test') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          delivery: {
            id: 'del_r1',
            rule_id: 'rule_1',
            status: 'success',
            status_code: 200,
            duration_ms: 112,
            rendered_title: '🍱 拼好饭提醒 · 周二',
          },
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/meal/notifications/deliveries?rule_id=rule_1&limit=10') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            {
              id: 'del_r1',
              rule_id: 'rule_1',
              trigger_source: 'manual_test',
              status: 'success',
              status_code: 200,
              duration_ms: 112,
              created: '2026-12-15T08:30:00Z',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/meal/notifications/rules/rule_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/admin/oidc/providers') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            {
              id: 'oidc_1',
              slug: 'logto',
              name: 'Zealwon SSO',
              provider_type: 'oidc',
              enabled: true,
              issuer_url: 'https://sso.example.com/oidc',
              source: 'env',
              callback_url: 'https://toolbay.example.com/api/toolbay/auth/oidc/logto/callback',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/admin/oidc/providers/oidc_1/test') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ ok: true, issuer: 'https://sso.example.com/oidc' }));
      return;
    }
    res.writeHead(404).end();
  });

  // Connections
  const connAdd = await runCLI([
    'conn',
    'add',
    '--name',
    '拼好饭通知群',
    '--type',
    'feishu_webhook',
    '--scope',
    'workspace',
    '--workspace',
    'ws_1',
    '--url',
    'https://open.feishu.cn/open-apis/bot/v2/hook/test-1234',
    '--secret',
    'sign_sec_abc',
    '--json',
  ]);
  assert.equal(connAdd.code, 0, connAdd.stderr);
  const connReq = requests.find((r) => r.method === 'POST' && r.url === '/api/toolbay/connections');
  assert.deepEqual(connReq.json.config, {
    webhook_url: 'https://open.feishu.cn/open-apis/bot/v2/hook/test-1234',
    sign_secret: 'sign_sec_abc',
  });
  assert.equal(connReq.json.workspace_id, 'ws_1');

  const connLs = await runCLI(['connections', 'ls', '--scope', 'workspace', '--workspace', 'ws_1']);
  assert.equal(connLs.code, 0, connLs.stderr);
  assert.match(connLs.stdout, /feishu_webhook/);

  const connTest = await runCLI(['conn', 'test', 'conn_1']);
  assert.equal(connTest.code, 0, connTest.stderr);
  assert.match(connTest.stdout, /SUCCESS/);

  // Notify Cron Rule (meal)
  const notifyAdd = await runCLI([
    'notify',
    'add',
    'meal',
    '--name',
    '拼好饭点餐提醒',
    '--conn',
    'conn_1',
    '--cron',
    '30 10 * * 1,2,4',
    '--tz',
    'Asia/Shanghai',
    '--format',
    'card',
    '--title',
    '🍱 拼好饭提醒 · {{now.weekday}}',
    '--body',
    '今天记得点餐！当前已登记：{{table.count}} 条',
    '--link',
    'https://toolbay-app.platform.zealwon.com/t/meal/',
    '--link-text',
    '立即打开拼好饭',
    '--mention-all',
    '--kv-keys',
    'config',
    '--table',
    'orders',
    '--table-limit',
    '5',
    '--condition',
    '{"kind":"kv_contains_today_weekday","key":"config","path":"days"}',
    '--json',
  ]);
  assert.equal(notifyAdd.code, 0, notifyAdd.stderr);
  const ruleReq = requests.find((r) => r.method === 'POST' && r.url === '/api/toolbay/tools/meal/notifications/rules');
  assert.equal(ruleReq.json.trigger_type, 'cron');
  assert.equal(ruleReq.json.cron_expr, '30 10 * * 1,2,4');
  assert.equal(ruleReq.json.timezone, 'Asia/Shanghai');
  assert.equal(ruleReq.json.template.mention_all, true);
  assert.deepEqual(ruleReq.json.data_context, {
    kv_keys: ['config'],
    table_summary: { table: 'orders', limit: 5 },
  });
  assert.deepEqual(ruleReq.json.condition, {
    kind: 'kv_contains_today_weekday',
    key: 'config',
    path: 'days',
  });

  const notifyLs = await runCLI(['notify', 'ls', 'meal']);
  assert.equal(notifyLs.code, 0, notifyLs.stderr);
  assert.match(notifyLs.stdout, /30 10 \* \* 1,2,4/);

  const notifyToggle = await runCLI(['notify', 'toggle', 'meal', 'rule_1', '--disable', '--json']);
  assert.equal(notifyToggle.code, 0, notifyToggle.stderr);
  assert.equal(JSON.parse(notifyToggle.stdout).rule.enabled, false);

  const notifyTest = await runCLI(['notify', 'test', 'meal', 'rule_1']);
  assert.equal(notifyTest.code, 0, notifyTest.stderr);
  assert.match(notifyTest.stdout, /SUCCESS/);

  const notifyLogs = await runCLI(['notify', 'logs', 'meal', '--rule', 'rule_1', '--limit', '10']);
  assert.equal(notifyLogs.code, 0, notifyLogs.stderr);
  assert.match(notifyLogs.stdout, /manual_test/);

  const notifyRm = await runCLI(['notify', 'rm', 'meal', 'rule_1', '--json']);
  assert.equal(notifyRm.code, 0, notifyRm.stderr);
  assert.equal(JSON.parse(notifyRm.stdout).deleted, true);

  const connRm = await runCLI(['conn', 'rm', 'conn_1', '--json']);
  assert.equal(connRm.code, 0, connRm.stderr);
  assert.equal(JSON.parse(connRm.stdout).deleted, true);

  // Admin OIDC
  const oidcLs = await runCLI(['admin', 'oidc', 'ls']);
  assert.equal(oidcLs.code, 0, oidcLs.stderr);
  assert.match(oidcLs.stdout, /logto \(oidc\)/);

  const oidcTest = await runCLI(['admin', 'oidc', 'test', 'oidc_1', '--json']);
  assert.equal(oidcTest.code, 0, oidcTest.stderr);
  assert.equal(JSON.parse(oidcTest.stdout).ok, true);

  // Validation: mutually exclusive --cron and --events
  const badTrigger = await runCLI([
    'notify',
    'add',
    'meal',
    '--name',
    'bad',
    '--conn',
    'conn_1',
    '--cron',
    '0 9 * * *',
    '--events',
    'row.created',
    '--title',
    't',
    '--body',
    'b',
  ]);
  assert.equal(badTrigger.code, 1);
  assert.match(badTrigger.stderr, /either --cron.*or --events/i);

  // Day-before reminder: kv_contains_tomorrow_weekday + --table-where with {{tomorrow.date}} + {{tomorrow.weekday}}
  const notifyTomorrow = await runCLI([
    'notify',
    'add',
    'meal',
    '--name',
    '拼好饭提前一天预点提醒',
    '--conn',
    'conn_1',
    '--cron',
    '0 17 * * *',
    '--tz',
    'Asia/Shanghai',
    '--format',
    'card',
    '--title',
    '🍱 拼好饭预点提醒 · 明天 {{tomorrow.date}}（{{tomorrow.weekday}}）',
    '--body',
    '明天是点餐日，当前已预点：{{table.count}} 人',
    '--link',
    '{{app.url}}',
    '--link-text',
    '去点明天的饭',
    '--kv-keys',
    'config,defaults',
    '--table',
    'orders',
    '--table-where',
    'day:{{tomorrow.date}}',
    '--table-limit',
    '10',
    '--condition',
    '{"kind":"kv_contains_tomorrow_weekday","key":"config","path":"days"}',
    '--disable',
    '--json',
  ]);
  assert.equal(notifyTomorrow.code, 0, notifyTomorrow.stderr);
  const tomorrowReqs = requests.filter(
    (r) => r.method === 'POST' && r.url === '/api/toolbay/tools/meal/notifications/rules'
  );
  const tomorrowReq = tomorrowReqs[tomorrowReqs.length - 1];
  assert.equal(tomorrowReq.json.enabled, false);
  assert.equal(tomorrowReq.json.cron_expr, '0 17 * * *');
  assert.equal(tomorrowReq.json.template.mention_all, undefined);
  assert.deepEqual(tomorrowReq.json.data_context, {
    kv_keys: ['config', 'defaults'],
    table_summary: {
      table: 'orders',
      where: { day: '{{tomorrow.date}}' },
      limit: 10,
    },
  });
  assert.deepEqual(tomorrowReq.json.condition, {
    kind: 'kv_contains_tomorrow_weekday',
    key: 'config',
    path: 'days',
  });

  // Validation: invalid --condition kind and --table-where without --table
  const badCond = await runCLI([
    'notify',
    'add',
    'meal',
    '--name',
    'bad-cond',
    '--conn',
    'conn_1',
    '--cron',
    '0 17 * * *',
    '--title',
    't',
    '--body',
    'b',
    '--condition',
    '{"kind":"unknown_kind"}',
  ]);
  assert.equal(badCond.code, 1);
  assert.match(badCond.stderr, /kv_contains_tomorrow_weekday/);

  const badTableWhere = await runCLI([
    'notify',
    'add',
    'meal',
    '--name',
    'bad-where',
    '--conn',
    'conn_1',
    '--cron',
    '0 17 * * *',
    '--title',
    't',
    '--body',
    'b',
    '--table-where',
    'day:{{tomorrow.date}}',
  ]);
  assert.equal(badTableWhere.code, 1);
  assert.match(badTableWhere.stderr, /--table-where requires --table/);
});

function buildCustomZip(entries) {
  const localParts = [];
  const centralParts = [];
  let offset = 0;

  for (const item of entries) {
    const raw = Buffer.isBuffer(item.data) ? item.data : Buffer.from(item.data, 'utf8');
    const method = item.method ?? 8;
    const payload = method === 0 ? raw : zlib.deflateRawSync(raw);
    const crc = item.crc ?? crc32(raw);
    const nameBuf = Buffer.from(item.name, 'utf8');
    const dataDesc = Boolean(item.dataDescriptor);
    const gpFlag = 0x0800 | (dataDesc ? 0x0008 : 0);

    const lfh = Buffer.alloc(30);
    lfh.writeUInt32LE(0x04034b50, 0);
    lfh.writeUInt16LE(20, 4);
    lfh.writeUInt16LE(gpFlag, 6);
    lfh.writeUInt16LE(method, 8);
    lfh.writeUInt32LE(dataDesc ? 0 : crc, 14);
    lfh.writeUInt32LE(dataDesc ? 0 : payload.length, 18);
    lfh.writeUInt32LE(dataDesc ? 0 : raw.length, 22);
    lfh.writeUInt16LE(nameBuf.length, 26);
    lfh.writeUInt16LE(0, 28);

    const ddBuf = dataDesc ? Buffer.alloc(16) : Buffer.alloc(0);
    if (dataDesc) {
      ddBuf.writeUInt32LE(0x08074b50, 0);
      ddBuf.writeUInt32LE(crc, 4);
      ddBuf.writeUInt32LE(payload.length, 8);
      ddBuf.writeUInt32LE(raw.length, 12);
    }

    localParts.push(lfh, nameBuf, payload, ddBuf);

    const cdh = Buffer.alloc(46);
    cdh.writeUInt32LE(0x02014b50, 0);
    cdh.writeUInt16LE(20, 4);
    cdh.writeUInt16LE(20, 6);
    cdh.writeUInt16LE(gpFlag, 8);
    cdh.writeUInt16LE(method, 10);
    cdh.writeUInt32LE(crc, 16);
    cdh.writeUInt32LE(payload.length, 20);
    cdh.writeUInt32LE(raw.length, 24);
    cdh.writeUInt16LE(nameBuf.length, 28);
    cdh.writeUInt32LE(offset, 42);

    centralParts.push(cdh, nameBuf);
    offset += lfh.length + nameBuf.length + payload.length + ddBuf.length;
  }

  const centralDir = Buffer.concat(centralParts);
  const eocd = Buffer.alloc(22);
  eocd.writeUInt32LE(0x06054b50, 0);
  eocd.writeUInt16LE(entries.length, 8);
  eocd.writeUInt16LE(entries.length, 10);
  eocd.writeUInt32LE(centralDir.length, 12);
  eocd.writeUInt32LE(offset, 16);
  return Buffer.concat([...localParts, centralDir, eocd]);
}

test('unzipBuffer handles Store, Deflate, Go-style data descriptors, and rejects bad CRC / traversal', async () => {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-unzip-'));
  try {
    await fs.writeFile(path.join(tmpDir, 'index.html'), '<h1>Meal</h1>', 'utf8');
    await fs.mkdir(path.join(tmpDir, 'assets'));
    await fs.writeFile(path.join(tmpDir, 'assets', 'app.js'), 'console.log("ok");', 'utf8');

    const zipped = await zipDirectory(tmpDir);
    const entries = unzipBuffer(zipped);
    const entryMap = Object.fromEntries(entries.map((e) => [e.path, e.data.toString('utf8')]));
    assert.deepEqual(entryMap, {
      'index.html': '<h1>Meal</h1>',
      'assets/app.js': 'console.log("ok");',
    });

    // Data descriptor archive (zeroed LFH sizes/CRC, Store + Deflate)
    const ddZip = buildCustomZip([
      { name: 'dir/', data: '', method: 0 },
      { name: 'index.html', data: '<!doctype html><body>DD</body>', method: 8, dataDescriptor: true },
      { name: 'data.json', data: '{"ok":true}', method: 0, dataDescriptor: true },
    ]);
    const ddMap = Object.fromEntries(unzipBuffer(ddZip).map((e) => [e.path, e.data.toString('utf8')]));
    assert.deepEqual(ddMap, {
      'index.html': '<!doctype html><body>DD</body>',
      'data.json': '{"ok":true}',
    });

    // CRC mismatch rejected
    const badCrcZip = buildCustomZip([{ name: 'index.html', data: 'hello', crc: 0x12345678 }]);
    assert.throws(() => unzipBuffer(badCrcZip), /CRC32 mismatch/);

    // Traversal rejected
    const evilZip = buildCustomZip([{ name: '../evil.txt', data: 'pwn' }]);
    assert.throws(() => unzipBuffer(evilZip), /traversal/i);
  } finally {
    await fs.rm(tmpDir, { recursive: true, force: true });
  }
});

test('toolbay pull supports single-HTML, multi-file ZIP extraction, --version, --zip, and overwrite protection', async (t) => {
  const rawHTML = '<!doctype html><html><body><h1>拼好饭 Raw</h1></body></html>';
  const multiDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-pull-src-'));
  t.after(() => fs.rm(multiDir, { recursive: true, force: true }));
  await fs.writeFile(path.join(multiDir, 'index.html'), '<html><body>Multi v2</body></html>', 'utf8');
  await fs.mkdir(path.join(multiDir, 'css'));
  await fs.writeFile(path.join(multiDir, 'css', 'site.css'), 'body{color:#111}', 'utf8');
  const multiZip = await zipDirectory(multiDir);
  const singleAsZip = buildCustomZip([{ name: 'index.html', data: rawHTML, method: 8, dataDescriptor: true }]);

  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/meal/bundle') {
      res.writeHead(200, {
        'Content-Type': 'text/html; charset=utf-8',
        'Content-Disposition': 'attachment; filename="meal-v31.html"',
        'X-ToolBay-Version': '31',
        'X-ToolBay-Source-Type': 'html',
        'X-ToolBay-Entry-File': 'index.html',
        'X-ToolBay-Bundle-Hash': 'hashv31',
        'X-ToolBay-File-Count': '1',
      });
      res.end(rawHTML);
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/meal/bundle?format=zip') {
      res.writeHead(200, {
        'Content-Type': 'application/zip',
        'Content-Disposition': 'attachment; filename="meal-v31.zip"',
        'X-ToolBay-Version': '31',
        'X-ToolBay-Source-Type': 'html',
        'X-ToolBay-Entry-File': 'index.html',
        'X-ToolBay-Bundle-Hash': 'hashv31',
        'X-ToolBay-File-Count': '1',
      });
      res.end(singleAsZip);
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/portal/versions/2/bundle') {
      res.writeHead(200, {
        'Content-Type': 'application/zip',
        'Content-Disposition': 'attachment; filename="portal-v2.zip"',
        'X-ToolBay-Version': '2',
        'X-ToolBay-Source-Type': 'zip',
        'X-ToolBay-Entry-File': 'index.html',
        'X-ToolBay-Bundle-Hash': 'hashv2',
        'X-ToolBay-File-Count': '2',
      });
      res.end(multiZip);
      return;
    }
    res.writeHead(404, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ message: `unhandled ${req.method} ${req.url}` }));
  });

  const workDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-pull-work-'));
  t.after(() => fs.rm(workDir, { recursive: true, force: true }));

  // 1. Default single-HTML pull writes ./meal/index.html
  const pullHtml = await runCLI(['pull', 'meal', '--json'], { cwd: workDir });
  assert.equal(pullHtml.code, 0, pullHtml.stderr);
  const parsedHtml = JSON.parse(pullHtml.stdout);
  assert.equal(parsedHtml.slug, 'meal');
  assert.equal(parsedHtml.version, 31);
  assert.equal(parsedHtml.mode, 'dir');
  assert.deepEqual(parsedHtml.files, ['index.html']);
  assert.equal(await fs.readFile(path.join(workDir, 'meal', 'index.html'), 'utf8'), rawHTML);

  // 2. Non-empty target directory blocked unless --force
  const blockedDir = await runCLI(['pull', 'meal'], { cwd: workDir });
  assert.equal(blockedDir.code, 1);
  assert.match(blockedDir.stderr, /--force/);

  const forcedDir = await runCLI(['pull', 'meal', '--force'], { cwd: workDir });
  assert.equal(forcedDir.code, 0, forcedDir.stderr);
  assert.match(forcedDir.stdout, /toolbay deploy/);

  // 3. Single-HTML explicit -o file.html + overwrite protection
  const customFile = path.join(workDir, 'custom-meal.html');
  const pullFile = await runCLI(['pull', 'meal', '-o', customFile, '--json'], { cwd: workDir });
  assert.equal(pullFile.code, 0, pullFile.stderr);
  assert.equal(JSON.parse(pullFile.stdout).mode, 'file');
  assert.equal(await fs.readFile(customFile, 'utf8'), rawHTML);

  const blockedFile = await runCLI(['pull', 'meal', '-o', customFile], { cwd: workDir });
  assert.equal(blockedFile.code, 1);
  assert.match(blockedFile.stderr, /--force/);

  // 4. Multi-file ZIP extraction with --version 2
  const portalOut = path.join(workDir, 'portal-src');
  const pullMulti = await runCLI(['pull', 'portal', '--version', '2', '-o', portalOut, '--json'], { cwd: workDir });
  assert.equal(pullMulti.code, 0, pullMulti.stderr);
  const parsedMulti = JSON.parse(pullMulti.stdout);
  assert.equal(parsedMulti.version, 2);
  assert.equal(parsedMulti.source_type, 'zip');
  assert.deepEqual(parsedMulti.files, ['css/site.css', 'index.html']);
  assert.equal(await fs.readFile(path.join(portalOut, 'css', 'site.css'), 'utf8'), 'body{color:#111}');

  // 5. --zip raw archive download
  const zipOut = path.join(workDir, 'meal.zip');
  const pullRawZip = await runCLI(['pull', 'meal', '--zip', '-o', zipOut, '--json'], { cwd: workDir });
  assert.equal(pullRawZip.code, 0, pullRawZip.stderr);
  assert.equal(JSON.parse(pullRawZip.stdout).mode, 'zip');
  const savedZipBytes = await fs.readFile(zipOut);
  assert.equal(unzipBuffer(savedZipBytes)[0].data.toString('utf8'), rawHTML);

  // 6. Help text advertises toolbay pull
  const helpRes = await runCLI(['--help']);
  assert.equal(helpRes.code, 0);
  assert.match(helpRes.stdout, /toolbay pull <slug>/);
  assert.ok(requests.some((r) => r.url === '/api/toolbay/tools/meal/bundle?format=zip'));
});

test('CLI ws quota updates workspace max_tools, max_versions, and max_blob_bytes', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'PATCH' && req.url === '/api/toolbay/admin/workspaces/zealwon/quota') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ workspace: { id: 'ws_1', slug: 'zealwon', ...req.json } }));
      return;
    }
    res.writeHead(404).end();
  });
  const r = await runCLI(['ws', 'quota', 'zealwon', '--max-tools', '20', '--max-versions', '10', '--max-blob-bytes', '52428800', '--json']);
  assert.equal(r.code, 0, r.stderr);
  const hit = requests.find((x) => x.method === 'PATCH' && x.url === '/api/toolbay/admin/workspaces/zealwon/quota');
  assert.deepEqual(hit.json, { max_tools: 20, max_versions: 10, max_blob_bytes: 52428800 });
});

test('CLI rename changes micro-app slug via POST /tools/{slug}/rename', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/old-app/rename') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ old_slug: 'old-app', new_slug: req.json.new_slug, tool: { slug: req.json.new_slug } }));
      return;
    }
    res.writeHead(404).end();
  });
  const r = await runCLI(['rename', 'old-app', 'new-app', '--json']);
  assert.equal(r.code, 0, r.stderr);
  assert.equal(JSON.parse(r.stdout).new_slug, 'new-app');
  const hit = requests.find((x) => x.method === 'POST' && x.url === '/api/toolbay/tools/old-app/rename');
  assert.deepEqual(hit.json, { new_slug: 'new-app' });
});

test('CLI generated contract client (api.gen.mjs) stays aligned with openapi.v2.json', async () => {
  const gen = await import('../src/api.gen.mjs');
  assert.equal(gen.OPENAPI_V2_VERSION, '2.0.0');
  assert.equal(gen.API_V2_OPERATIONS.queryAppTable.path, '/api/v2/apps/{slug}/tables/{table}');
  assert.equal(gen.API_V2_OPERATIONS.hotEditVersion.path, '/api/v2/tools/{slug}/versions/{version}/files');
  assert.equal(gen.API_V2_OPERATIONS.renameTool.path, '/api/toolbay/tools/{slug}/rename');
  assert.equal(gen.API_V2_OPERATIONS.updateWorkspaceQuota.path, '/api/toolbay/admin/workspaces/{id}/quota');
  const recorded = [];
  const methods = gen.createGeneratedCLIMethods((p, init) => { recorded.push({ p, init }); return Promise.resolve({ ok: true }); });
  await methods.queryAppTable({ slug: 'demo', table: 'orders' }, { where: 'status:open', limit: 20 });
  assert.equal(recorded[0].p, '/api/v2/apps/demo/tables/orders?where=status%3Aopen&limit=20');
  assert.equal(recorded[0].init.method, 'GET');
});

test('toolbay init scaffolds react and html templates and guards non-empty directories', async (t) => {
  const { runCLI } = await withMockCLI(t, (_req, res) => {
    res.writeHead(404).end();
  });
  const workDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-init-'));
  t.after(() => fs.rm(workDir, { recursive: true, force: true }));

  // 1. Default react template
  const reactRes = await runCLI(['init', 'team-board', '--name', 'Team Board', '--json'], { cwd: workDir });
  assert.equal(reactRes.code, 0, reactRes.stderr);
  const reactInfo = JSON.parse(reactRes.stdout);
  assert.equal(reactInfo.template, 'react');
  assert.equal(reactInfo.slug, 'team-board');
  assert.equal(reactInfo.name, 'Team Board');
  const reactDir = path.join(workDir, 'team-board');
  for (const rel of [
    'package.json',
    'vite.config.ts',
    'tsconfig.json',
    'index.html',
    'toolbay.json',
    'README.md',
    'src/main.tsx',
    'src/App.tsx',
    'src/index.css',
    'src/toolbay.d.ts',
  ]) {
    const content = await fs.readFile(path.join(reactDir, rel), 'utf8');
    assert.ok(content.length > 0, `expected ${rel} to be non-empty`);
    if (rel === 'vite.config.ts') assert.match(content, /base:\s*'\.\/'/);
    if (rel === 'index.html' || rel.startsWith('src/')) {
      assert.equal(/https?:\/\//.test(content), false, `${rel} must not contain external CDN URLs`);
    }
  }
  const reactPkg = JSON.parse(await fs.readFile(path.join(reactDir, 'package.json'), 'utf8'));
  assert.equal(reactPkg.dependencies.react, '^19.0.0');
  assert.ok(reactPkg.dependencies['lucide-react']);
  const reactManifest = JSON.parse(await fs.readFile(path.join(reactDir, 'toolbay.json'), 'utf8'));
  assert.equal(reactManifest.slug, 'team-board');
  assert.equal(reactManifest.name, 'Team Board');
  const dts = await fs.readFile(path.join(reactDir, 'src/toolbay.d.ts'), 'utf8');
  assert.match(dts, /blobs:\s*\{[\s\S]*upload\(file:/);
  assert.match(dts, /clear\(\):/);
  assert.match(dts, /prompt\(opts\?: ToolBayAuthPromptOptions\)/);
  assert.match(dts, /dismissPrompt\(\): void/);
  assert.match(dts, /onChange\(cb:/);

  // 2. HTML template into custom --dir
  const htmlDir = path.join(workDir, 'custom-calc');
  const htmlRes = await runCLI(['init', 'quick-calc', '--template', 'html', '--dir', htmlDir, '--json'], { cwd: workDir });
  assert.equal(htmlRes.code, 0, htmlRes.stderr);
  const htmlInfo = JSON.parse(htmlRes.stdout);
  assert.equal(htmlInfo.template, 'html');
  assert.deepEqual(htmlInfo.files, ['README.md', 'index.html', 'toolbay.json']);
  const htmlBody = await fs.readFile(path.join(htmlDir, 'index.html'), 'utf8');
  assert.equal(/https?:\/\//.test(htmlBody), false);

  // 3. Refuse non-empty target directory
  const refuseRes = await runCLI(['init', 'quick-calc', '--dir', htmlDir], { cwd: workDir });
  assert.equal(refuseRes.code, 1);
  assert.match(refuseRes.stderr, /not empty/i);

  // 4. Reject invalid slug / template
  const badSlug = await runCLI(['init', 'Bad_Slug'], { cwd: workDir });
  assert.equal(badSlug.code, 1);
  const badTpl = await runCLI(['init', 'valid-slug', '--template', 'svelte'], { cwd: workDir });
  assert.equal(badTpl.code, 1);
  assert.match(badTpl.stderr, /react, html, spa-crud/i);
});

test('toolbay deploy loads optional toolbay.json with CLI override precedence and emits non-blocking image tips', async (t) => {
  const publishRequests = [];
  const { runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_base_url: 'http://127.0.0.1:6081' }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/publish') {
      publishRequests.push(req.rawBody);
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'manifest-app', name: 'Manifest App' }, version: { version: 1 } }));
      return;
    }
    res.writeHead(404).end();
  });

  const projDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-manifest-'));
  t.after(() => fs.rm(projDir, { recursive: true, force: true }));
  const distDir = path.join(projDir, 'dist');
  await fs.mkdir(path.join(distDir, 'img'), { recursive: true });
  await fs.writeFile(path.join(distDir, 'index.html'), '<h1>Hello</h1>', 'utf8');
  await fs.writeFile(path.join(projDir, 'toolbay.api.json'), JSON.stringify({ version: '1', actions: [] }), 'utf8');
  await fs.writeFile(
    path.join(projDir, 'toolbay.json'),
    JSON.stringify({
      slug: 'manifest-app',
      name: 'Manifest App',
      description: 'From manifest',
      category: 'Tools',
      visibility: 'public',
      allow_cdn: true,
      allow_index: true,
      table_acl: { submissions: 'append_only' },
      kv_readonly: true,
      proxy_allow: ['api.github.com/repos/*'],
      cross_origin_isolated: true,
      allow_microphone: true,
      api_spec: './toolbay.api.json',
    }),
    'utf8'
  );
  // Add an oversized image (> 300 KB) to verify non-blocking WebP tip
  await fs.writeFile(path.join(distDir, 'img', 'hero.png'), Buffer.alloc(320 * 1024, 1));
  // Add a small image (<= 300 KB) which should NOT trigger a tip
  await fs.writeFile(path.join(distDir, 'img', 'small.webp'), Buffer.alloc(120 * 1024, 1));

  const fieldValue = (raw, name) => {
    const m = raw.match(new RegExp(`name="${name}"\\r\\n\\r\\n([\\s\\S]*?)\\r\\n--`));
    return m ? m[1] : undefined;
  };

  // 1. Deploy ./dist reads ../toolbay.json and succeeds with non-blocking asset_tips
  const r1 = await runCLI(['deploy', distDir, '--json']);
  assert.equal(r1.code, 0, r1.stderr);
  const out1 = JSON.parse(r1.stdout);
  assert.ok(Array.isArray(out1.asset_tips));
  assert.equal(out1.asset_tips.length, 1);
  assert.equal(out1.asset_tips[0].path, 'img/hero.png');
  assert.match(out1.asset_tips[0].suggestion, /WebP/i);

  const body1 = publishRequests[0];
  assert.equal(fieldValue(body1, 'slug'), 'manifest-app');
  assert.equal(fieldValue(body1, 'name'), 'Manifest App');
  assert.equal(fieldValue(body1, 'description'), 'From manifest');
  assert.equal(fieldValue(body1, 'category'), 'Tools');
  assert.equal(fieldValue(body1, 'visibility'), 'public');
  assert.equal(fieldValue(body1, 'allow_external_cdn'), 'true');
  assert.equal(fieldValue(body1, 'allow_index'), 'true');
  assert.equal(fieldValue(body1, 'table_acl'), '{"submissions":"append_only"}');
  assert.equal(fieldValue(body1, 'kv_readonly'), 'true');
  assert.equal(fieldValue(body1, 'proxy_allow'), 'api.github.com/repos/*');
  assert.equal(fieldValue(body1, 'cross_origin_isolated'), 'true');
  assert.equal(fieldValue(body1, 'allow_microphone'), 'true');
  assert.equal(fieldValue(body1, 'api_spec'), '{"version":"1","actions":[]}');

  // 2. Explicit CLI flags override toolbay.json (including false / none)
  const r2 = await runCLI([
    'deploy',
    distDir,
    '--slug', 'override-app',
    '--name', 'CLI Name',
    '--allow-index', 'false',
    '--kv-readonly', 'false',
    '--cross-origin-isolated', 'false',
    '--allow-microphone', 'false',
    '--proxy-allow', 'none',
  ]);
  assert.equal(r2.code, 0, r2.stderr);
  assert.match(r2.stdout, /WebP/);
  assert.match(r2.stdout, /img\/hero\.png/);

  const body2 = publishRequests[1];
  assert.equal(fieldValue(body2, 'slug'), 'override-app');
  assert.equal(fieldValue(body2, 'name'), 'CLI Name');
  assert.equal(fieldValue(body2, 'allow_index'), 'false');
  assert.equal(fieldValue(body2, 'kv_readonly'), 'false');
  assert.equal(fieldValue(body2, 'cross_origin_isolated'), 'false');
  assert.equal(fieldValue(body2, 'allow_microphone'), 'false');
  assert.equal(fieldValue(body2, 'proxy_allow'), 'none');

  // 3. Remove oversized image -> no asset_tips
  await fs.rm(path.join(distDir, 'img', 'hero.png'));
  const r3 = await runCLI(['deploy', distDir, '--json']);
  assert.equal(r3.code, 0, r3.stderr);
  assert.equal(JSON.parse(r3.stdout).asset_tips, undefined);

  // 4. Invalid toolbay.json fails cleanly
  await fs.writeFile(path.join(projDir, 'toolbay.json'), '{not-json', 'utf8');
  const rBad = await runCLI(['deploy', distDir]);
  assert.equal(rBad.code, 1);
  assert.match(rBad.stderr, /Invalid toolbay\.json/);

  // 5. Missing toolbay.json and missing --slug fails cleanly
  await fs.rm(path.join(projDir, 'toolbay.json'));
  const rNoSlug = await runCLI(['deploy', distDir]);
  assert.equal(rNoSlug.code, 1);
  assert.match(rNoSlug.stderr, /--slug is required/);
});

test('toolbay share --cross-origin-isolated and toolbay ws storage match v2 contract', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_base_url: 'http://127.0.0.1:6081' }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/wasm-lab') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'wasm-lab', name: 'Wasm Lab', ...req.json } }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/v2/workspaces/zealwon/storage') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          workspace_id: 'ws_1',
          workspace_slug: 'zealwon',
          workspace_name: 'Zealwon Team',
          totals: {
            cas_bytes: 204800,
            kv_bytes: 2048,
            rows_bytes: 4096,
            blob_bytes: 0,
            thumbnail_bytes: 24576,
            total_bytes: 235520,
            tool_count: 2,
            version_count: 5,
            row_count: 12,
            kv_count: 4,
            blob_count: 0,
          },
          quotas: {
            max_tools: 0,
            max_versions: 10,
            max_blob_bytes: 15728640,
            is_unlimited: true,
            tools_limit_reached: false,
            write_pause_hint: true,
            readonly_app_count: 1,
          },
          apps: [
            {
              slug: 'wasm-lab',
              tool_id: 't_1',
              name: 'Wasm Lab',
              active_version: 2,
              version_count: 3,
              total_bytes: 200000,
              data_readonly: true,
              kv_readonly: false,
            },
          ],
          bindings: {
            api_tokens: [{ id: 'tok_1', name: 'ci' }],
            notify_rules: [{ id: 'rule_1', name: 'alerts' }],
          },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  // 1. share --cross-origin-isolated true
  const shareOn = await runCLI(['share', 'wasm-lab', '--cross-origin-isolated', 'true', '--json']);
  assert.equal(shareOn.code, 0, shareOn.stderr);
  assert.equal(JSON.parse(shareOn.stdout).tool.cross_origin_isolated, true);
  const patchOn = requests.find((x) => x.method === 'PATCH' && x.url === '/api/toolbay/tools/wasm-lab');
  assert.deepEqual(patchOn.json, { cross_origin_isolated: true });

  // 2. share --cross-origin-isolated false (human output)
  const shareOff = await runCLI(['share', 'wasm-lab', '--cross-origin-isolated', 'false']);
  assert.equal(shareOff.code, 0, shareOff.stderr);
  assert.match(shareOff.stdout, /cross_origin_isolated/);

  // 3. ws storage --json
  const wsJson = await runCLI(['ws', 'storage', 'zealwon', '--json']);
  assert.equal(wsJson.code, 0, wsJson.stderr);
  const parsed = JSON.parse(wsJson.stdout);
  assert.equal(parsed.workspace_slug, 'zealwon');
  assert.equal(parsed.totals.cas_bytes, 204800);
  assert.equal(parsed.bindings.api_tokens.length, 1);

  // 4. ws storage human output
  const wsText = await runCLI(['ws', 'storage', 'zealwon']);
  assert.equal(wsText.code, 0, wsText.stderr);
  assert.match(wsText.stdout, /Zealwon Team \(zealwon\) storage/);
  assert.match(wsText.stdout, /max_tools=unlimited/);
  assert.match(wsText.stdout, /writes paused/);
  assert.match(wsText.stdout, /wasm-lab/);
  assert.match(wsText.stdout, /api_tokens=1, notify_rules=1/);

  // 5. help output lists new commands/flags
  const helpRes = await runCLI(['--help']);
  assert.equal(helpRes.code, 0);
  assert.match(helpRes.stdout, /toolbay init <slug>/);
  assert.match(helpRes.stdout, /toolbay ws\|workspaces storage <ws-slug>/);
  assert.match(helpRes.stdout, /--cross-origin-isolated true\|false/);
  assert.match(helpRes.stdout, /toolbay job\|jobs ls <slug>/);
});

test('CLI job ls/add/update/toggle/run/logs/rm and jobs skill topic', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/meal/jobs') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          can_manage: true,
          items: [
            {
              id: 'job_1',
              name: 'Sync Lunch',
              enabled: true,
              cron_expr: '0 15 * * 0,1,3',
              timezone: 'Asia/Shanghai',
              last_status: 'ok',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/meal/jobs') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ job: { id: 'job_1', name: req.json.name, next_run_at: '2026-12-23T07:00:00Z' } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/meal/jobs/job_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ job: { id: 'job_1', name: req.json.name || 'Sync Lunch', enabled: req.json.enabled ?? true } }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/meal/jobs/job_1/run') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          run: {
            id: 'run_1',
            status: 'success',
            dry_run: Boolean(req.json.dry_run),
            duration_ms: 120,
            memory_peak_kb: 4096,
            http_requests: 3,
            logs: '[15:00:00] [INFO] ok\n',
            result_json: { ok: ['Alice'] },
          },
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url.startsWith('/api/toolbay/tools/meal/jobs/job_1/runs')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            {
              id: 'run_1',
              status: 'success',
              trigger_source: 'manual',
              dry_run: true,
              duration_ms: 120,
              memory_peak_kb: 4096,
              http_requests: 3,
              created: '2026-12-21T07:00:00Z',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/meal/jobs/job_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    res.writeHead(404).end();
  });

  const addRes = await runCLI([
    'job', 'add', 'meal',
    '--name', 'Sync Lunch',
    '--cron', '0 15 * * 0,1,3',
    '--tz', 'Asia/Shanghai',
    '--code', 'return { ok: true };',
    '--allow-host', 'zealwon.example.com',
    '--secret', 'zealwon_code=s3cr3t',
    '--json',
  ]);
  assert.equal(addRes.code, 0, addRes.stderr);
  const postReq = requests.find((r) => r.method === 'POST' && r.url.endsWith('/jobs'));
  assert.deepEqual(postReq.json.allowed_hosts, ['zealwon.example.com']);
  assert.deepEqual(postReq.json.secrets, { zealwon_code: 's3cr3t' });

  const lsRes = await runCLI(['job', 'ls', 'meal']);
  assert.equal(lsRes.code, 0, lsRes.stderr);
  assert.match(lsRes.stdout, /Sync Lunch/);

  const updRes = await runCLI(['job', 'update', 'meal', 'job_1', '--allow-host', 'none', '--del-secret', 'old', '--json']);
  assert.equal(updRes.code, 0, updRes.stderr);
  const patchReq = requests.find((r) => r.method === 'PATCH' && r.url.endsWith('/jobs/job_1'));
  assert.deepEqual(patchReq.json.allowed_hosts, []);
  assert.deepEqual(patchReq.json.delete_secrets, ['old']);

  const runRes = await runCLI(['job', 'run', 'meal', 'job_1', '--dry-run', '--json']);
  assert.equal(runRes.code, 0, runRes.stderr);
  assert.equal(JSON.parse(runRes.stdout).run.dry_run, true);

  const logsRes = await runCLI(['job', 'logs', 'meal', 'job_1', '--limit', '10']);
  assert.equal(logsRes.code, 0, logsRes.stderr);
  assert.match(logsRes.stdout, /manual\/dry/);

  const toggleRes = await runCLI(['job', 'toggle', 'meal', 'job_1', '--disable', '--json']);
  assert.equal(toggleRes.code, 0, toggleRes.stderr);

  const rmRes = await runCLI(['job', 'rm', 'meal', 'job_1', '--json']);
  assert.equal(rmRes.code, 0, rmRes.stderr);
  assert.equal(JSON.parse(rmRes.stdout).deleted, true);

  const skillRes = await runCLI(['skill', 'show', 'jobs', '--offline']);
  assert.equal(skillRes.code, 0, skillRes.stderr);
  assert.match(skillRes.stdout, /Sandboxed Scheduled Jobs/);
});

test('CLI fn ls/show/caps/add/update/toggle/test/logs/rm match Phase 1-3 contract', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/corp-ai/functions/capabilities') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          capabilities: {
            enabled: true,
            runtime_profile: 'intranet',
            max_concurrent: 16,
            max_memory_mb: 64,
            default_timeout_seconds: 15,
            max_timeout_seconds: 60,
            max_per_tool: 30,
            max_allowed_hosts: 10,
            max_secrets_per_function: 20,
            max_script_bytes: 65536,
            max_http_requests: 25,
            max_rate_limit_rpm: 600,
            stream_idle_timeout_seconds: 60,
            stream_max_duration_seconds: 300,
            has_private_allowlist: true,
            workspace_private_hosts: ['llm.corp.local'],
          },
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/corp-ai/functions') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          can_manage: true,
          items: [
            {
              id: 'fn_1',
              name: 'chat',
              route: '/chat',
              methods: ['POST'],
              auth_mode: 'visitor',
              enabled: true,
              last_status: 'streamed',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/corp-ai/functions/fn_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          function: {
            id: 'fn_1',
            name: 'chat',
            route: '/chat',
            methods: ['POST'],
            auth_mode: 'visitor',
            enabled: true,
            timeout_seconds: 15,
            memory_limit_mb: 32,
            rate_limit_rpm: 60,
            max_http_requests: 25,
            allowed_hosts: ['api.openai.com'],
            last_status: 'streamed',
            last_duration_ms: 18,
          },
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/corp-ai/functions') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ function: { id: 'fn_1', ...req.json } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/corp-ai/functions/fn_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ function: { id: 'fn_1', name: req.json.name || 'chat', ...req.json } }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/corp-ai/functions/fn_1/test') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          result: {
            status: 'streamed',
            http_status: 200,
            duration_ms: 17,
            memory_peak_kb: 3200,
            http_requests: 0,
            stream_directive: {
              url: 'https://api.openai.com/v1/chat/completions',
              method: 'POST',
              mode: 'sse',
              header_names: ['Authorization', 'Content-Type'],
              timeout_ms: 300000,
              idle_timeout_ms: 60000,
            },
            logs: '[INFO] ready\n',
          },
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url.startsWith('/api/toolbay/tools/corp-ai/functions/fn_1/logs')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            {
              id: 'log_1',
              function_id: 'fn_1',
              route: '/chat',
              method: 'POST',
              status: 'streamed',
              http_status: 200,
              duration_ms: 18,
              memory_peak_kb: 3100,
              streamed: true,
              created: '2026-12-25T10:00:00Z',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url.startsWith('/api/toolbay/tools/corp-ai/functions/logs')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [
            {
              id: 'log_err',
              function_id: 'fn_1',
              route: '/chat',
              method: 'POST',
              status: 'error',
              http_status: 500,
              duration_ms: 42,
              memory_peak_kb: 4000,
              streamed: false,
              error: 'upstream timeout',
              created: '2026-12-25T10:01:00Z',
            },
          ],
        })
      );
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/corp-ai/functions/fn_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    res.writeHead(404).end();
  });

  // caps
  const capsRes = await runCLI(['fn', 'caps', 'corp-ai']);
  assert.equal(capsRes.code, 0, capsRes.stderr);
  assert.match(capsRes.stdout, /profile=intranet/);
  assert.match(capsRes.stdout, /llm\.corp\.local/);

  // add with repeatable secrets & hosts + full flags
  const addRes = await runCLI([
    'fn', 'add', 'corp-ai',
    '--name', 'chat',
    '--route', '/chat',
    '--methods', 'post,get',
    '--auth', 'visitor',
    '--code', 'return { status: 200, json: { ok: true } };',
    '--allow-host', 'api.openai.com',
    '--allow-host', 'llm.corp.local',
    '--secret', 'k1=v1',
    '--secret', 'k2=v2',
    '--timeout', '20',
    '--memory', '32',
    '--max-http', '10',
    '--rpm', '60',
    '--debug-logs', 'true',
    '--json',
  ]);
  assert.equal(addRes.code, 0, addRes.stderr);
  const postReq = requests.find((r) => r.method === 'POST' && r.url.endsWith('/functions'));
  assert.deepEqual(postReq.json.methods, ['POST', 'GET']);
  assert.equal(postReq.json.auth_mode, 'visitor');
  assert.deepEqual(postReq.json.allowed_hosts, ['api.openai.com', 'llm.corp.local']);
  assert.deepEqual(postReq.json.secrets, { k1: 'v1', k2: 'v2' });
  assert.equal(postReq.json.timeout_seconds, 20);
  assert.equal(postReq.json.memory_limit_mb, 32);
  assert.equal(postReq.json.max_http_requests, 10);
  assert.equal(postReq.json.rate_limit_rpm, 60);
  assert.equal(postReq.json.debug_logs, true);

  // ls & show
  const lsRes = await runCLI(['fn', 'ls', 'corp-ai']);
  assert.equal(lsRes.code, 0, lsRes.stderr);
  assert.match(lsRes.stdout, /\/chat/);
  const showRes = await runCLI(['fn', 'show', 'corp-ai', 'fn_1']);
  assert.equal(showRes.code, 0, showRes.stderr);
  assert.match(showRes.stdout, /api\.openai\.com/);

  // update & toggle
  const updRes = await runCLI([
    'fn', 'update', 'corp-ai', 'fn_1',
    '--allow-host', 'none',
    '--del-secret', 'k1',
    '--debug-logs', 'false',
    '--json',
  ]);
  assert.equal(updRes.code, 0, updRes.stderr);
  const patchReq = requests.find((r) => r.method === 'PATCH' && r.url.endsWith('/functions/fn_1'));
  assert.deepEqual(patchReq.json.allowed_hosts, []);
  assert.deepEqual(patchReq.json.delete_secrets, ['k1']);
  assert.equal(patchReq.json.debug_logs, false);

  const toggleRes = await runCLI(['fn', 'toggle', 'corp-ai', 'fn_1', '--disable', '--json']);
  assert.equal(toggleRes.code, 0, toggleRes.stderr);

  // test with query, headers, json data, dry-run
  const testRes = await runCLI([
    'fn', 'test', 'corp-ai', 'fn_1',
    '--method', 'POST',
    '--path', '/chat',
    '--query', 'v=1',
    '--header', 'X-Trace: abc',
    '--data', '{"messages":[{"role":"user","content":"hi"}]}',
    '--dry-run',
  ]);
  assert.equal(testRes.code, 0, testRes.stderr);
  assert.match(testRes.stdout, /Stream Directive: POST https:\/\/api\.openai\.com\/v1\/chat\/completions/);
  const testReq = requests.find((r) => r.method === 'POST' && r.url.endsWith('/functions/fn_1/test'));
  assert.equal(testReq.json.method, 'POST');
  assert.deepEqual(testReq.json.query, { v: '1' });
  assert.deepEqual(testReq.json.headers, { 'X-Trace': 'abc' });
  assert.equal(testReq.json.dry_run, true);
  assert.equal(testReq.json.json.messages[0].content, 'hi');

  // logs (per-function & app-wide)
  const fnLogs = await runCLI(['fn', 'logs', 'corp-ai', 'fn_1', '--limit', '10']);
  assert.equal(fnLogs.code, 0, fnLogs.stderr);
  assert.match(fnLogs.stdout, /\[stream\]/);

  const appLogs = await runCLI(['fn', 'logs', 'corp-ai', '--status', 'error', '--limit', '20']);
  assert.equal(appLogs.code, 0, appLogs.stderr);
  assert.match(appLogs.stdout, /upstream timeout/);
  assert.ok(requests.some((r) => r.url === '/api/toolbay/tools/corp-ai/functions/logs?limit=20&status=error'));

  // rm
  const rmRes = await runCLI(['fn', 'rm', 'corp-ai', 'fn_1', '--json']);
  assert.equal(rmRes.code, 0, rmRes.stderr);
  assert.equal(JSON.parse(rmRes.stdout).deleted, true);

  // validation guards
  const badRoute = await runCLI(['fn', 'add', 'corp-ai', '--name', 'x', '--route', 'no-slash', '--code', 'return 1']);
  assert.equal(badRoute.code, 1);
  assert.match(badRoute.stderr, /must start with "\/"/);
  const badAuth = await runCLI(['fn', 'add', 'corp-ai', '--name', 'x', '--route', '/x', '--auth', 'root', '--code', 'return 1']);
  assert.equal(badAuth.code, 1);
  assert.match(badAuth.stderr, /public, visitor, workspace, token/);
});

test('CLI wf ls/show/caps/add/update/toggle/run/runs/cancel/signal/rm match Phase 4 contract', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/ops/workflows/capabilities') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          capabilities: {
            enabled: true,
            runtime_profile: 'strict',
            max_per_tool: 5,
            max_concurrent: 2,
            max_timeout_seconds: 60,
            max_memory_mb: 32,
            max_script_bytes: 32768,
            max_steps_per_run: 50,
            max_sleep_days: 30,
          },
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/ops/workflows') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          can_manage: true,
          items: [{ id: 'wf_1', name: 'approval', enabled: true, last_status: 'waiting_event', last_run_at: '2026-12-25T10:00:00Z' }],
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/ops/workflows/wf_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ workflow: { id: 'wf_1', name: 'approval', enabled: true, last_status: 'waiting_event', allowed_hosts: [] } }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/ops/workflows') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ workflow: { id: 'wf_1', ...req.json } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/ops/workflows/wf_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ workflow: { id: 'wf_1', name: req.json.name || 'approval', ...req.json } }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/ops/workflows/wf_1/run') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          run: { id: 'run_1', workflow_id: 'wf_1', status: 'waiting_event', steps_completed: 2, waiting_event_key: 'approve:ord_1' },
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url.startsWith('/api/toolbay/tools/ops/workflows/wf_1/runs/run_1')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          run: { id: 'run_1', status: 'waiting_event', steps_completed: 2, waiting_event_key: 'approve:ord_1' },
          steps: [
            { id: 'st_1', step_key: 'prepare', kind: 'run', status: 'succeeded', duration_ms: 12, attempts: 1 },
            { id: 'st_2', step_key: 'wait', kind: 'wait_event', status: 'waiting_event', event_key: 'approve:ord_1', duration_ms: 0, attempts: 1 },
          ],
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url.startsWith('/api/toolbay/tools/ops/workflows/wf_1/runs')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          items: [{ id: 'run_1', status: 'waiting_event', steps_completed: 2, waiting_event_key: 'approve:ord_1', created: '2026-12-25T10:00:00Z' }],
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/ops/workflows/wf_1/runs/run_1/cancel') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ run: { id: 'run_1', status: 'cancelled' } }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/ops/workflows/signal') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ matched: 1, resumed_runs: [{ id: 'run_1', status: 'succeeded' }] }));
      return;
    }
    if (req.method === 'DELETE' && req.url === '/api/toolbay/tools/ops/workflows/wf_1') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ deleted: true }));
      return;
    }
    res.writeHead(404).end();
  });

  const caps = await runCLI(['wf', 'caps', 'ops']);
  assert.equal(caps.code, 0, caps.stderr);
  assert.match(caps.stdout, /最长休眠 30 天/);

  const add = await runCLI([
    'wf', 'add', 'ops',
    '--name', 'approval',
    '--code', 'return step.run("ok", () => true);',
    '--timeout', '30',
    '--memory', '32',
    '--json',
  ]);
  assert.equal(add.code, 0, add.stderr);

  const ls = await runCLI(['wf', 'ls', 'ops']);
  assert.equal(ls.code, 0, ls.stderr);
  assert.match(ls.stdout, /waiting_event/);

  const show = await runCLI(['wf', 'show', 'ops', 'wf_1']);
  assert.equal(show.code, 0, show.stderr);

  const upd = await runCLI(['wf', 'update', 'ops', 'wf_1', '--del-secret', 'old', '--json']);
  assert.equal(upd.code, 0, upd.stderr);

  const tog = await runCLI(['wf', 'toggle', 'ops', 'wf_1', '--disable', '--json']);
  assert.equal(tog.code, 0, tog.stderr);

  const runRes = await runCLI(['wf', 'run', 'ops', 'wf_1', '--input', '{"order_id":"ord_1"}', '--json']);
  assert.equal(runRes.code, 0, runRes.stderr);
  assert.equal(JSON.parse(runRes.stdout).run.waiting_event_key, 'approve:ord_1');
  const runPost = requests.find((r) => r.method === 'POST' && r.url.endsWith('/workflows/wf_1/run'));
  assert.deepEqual(runPost.json, { input: { order_id: 'ord_1' } });

  const runsList = await runCLI(['wf', 'runs', 'ops', 'wf_1', '--limit', '10']);
  assert.equal(runsList.code, 0, runsList.stderr);
  assert.match(runsList.stdout, /wait=approve:ord_1/);

  const runDetail = await runCLI(['wf', 'runs', 'ops', 'wf_1', 'run_1']);
  assert.equal(runDetail.code, 0, runDetail.stderr);
  assert.match(runDetail.stdout, /prepare\s+\[run\/succeeded\]/);
  assert.match(runDetail.stdout, /event=approve:ord_1/);

  const sig = await runCLI([
    'wf', 'signal', 'ops',
    '--event', 'approve:ord_1',
    '--payload', '{"approved":true}',
    '--run', 'run_1',
    '--json',
  ]);
  assert.equal(sig.code, 0, sig.stderr);
  assert.equal(JSON.parse(sig.stdout).matched, 1);
  const sigReq = requests.find((r) => r.method === 'POST' && r.url.endsWith('/workflows/signal'));
  assert.deepEqual(sigReq.json, {
    event_key: 'approve:ord_1',
    payload: { approved: true },
    run_id: 'run_1',
  });

  const cancel = await runCLI(['wf', 'cancel', 'ops', 'wf_1', 'run_1', '--json']);
  assert.equal(cancel.code, 0, cancel.stderr);
  assert.equal(JSON.parse(cancel.stdout).run.status, 'cancelled');

  const rm = await runCLI(['wf', 'rm', 'ops', 'wf_1', '--json']);
  assert.equal(rm.code, 0, rm.stderr);
  assert.equal(JSON.parse(rm.stdout).deleted, true);
});

test('CLI conn add (upstream_mcp|llm_provider|external_http), ws private-hosts, and admin runtime-stats', async (t) => {
  const { requests, runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'POST' && req.url === '/api/toolbay/connections') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          connection: {
            id: 'conn_new',
            name: req.json.name,
            provider_type: req.json.provider_type,
            scope: req.json.scope,
            config_preview: {
              base_url_masked: 'https://api.example.com/...',
              endpoint_url_masked: 'https://mcp.example.com/...',
            },
          },
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/workspaces/zealwon/private-hosts') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          workspace_id: 'ws_1',
          workspace_slug: 'zealwon',
          private_hosts: ['git.corp.local'],
          effective_hosts: ['git.corp.local'],
          platform_pool: ['git.corp.local', 'jira.corp.local'],
          can_manage: true,
        })
      );
      return;
    }
    if (req.method === 'PUT' && req.url === '/api/toolbay/workspaces/zealwon/private-hosts') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          workspace_id: 'ws_1',
          workspace_slug: 'zealwon',
          private_hosts: req.json.private_hosts,
          effective_hosts: req.json.private_hosts,
        })
      );
      return;
    }
    if (req.method === 'GET' && req.url.startsWith('/api/toolbay/admin/runtime-stats')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({
          runtime_profile: 'intranet',
          window_hours: 48,
          generated_at: '2026-12-25T11:00:00Z',
          jobs: {
            total_runs: 20,
            success_runs: 19,
            failed_runs: 1,
            timeout_runs: 0,
            oom_runs: 0,
            error_rate: 0.05,
            top_failing: [
              { job_id: 'j1', name: 'sync', tool_slug: 'meal', total_runs: 5, error_runs: 1, timeout_runs: 0, oom_runs: 0, avg_duration_ms: 140, last_error: '502' },
            ],
          },
          functions: {
            total_logs: 100,
            ok_count: 80,
            streamed_count: 18,
            error_count: 2,
            timeout_count: 1,
            oom_count: 0,
            error_rate: 0.02,
            top_failing: [
              { function_id: 'f1', name: 'chat', route: '/chat', tool_slug: 'corp-ai', total_logs: 10, error_count: 2, timeout_count: 1, oom_count: 0, avg_duration_ms: 21, last_error: 'timeout' },
            ],
          },
          workflows: {
            total_runs: 6,
            running_runs: 0,
            sleeping_runs: 1,
            waiting_event_runs: 2,
            succeeded_runs: 3,
            failed_runs: 0,
          },
        })
      );
      return;
    }
    res.writeHead(404).end();
  });

  // 1. llm_provider
  const llmRes = await runCLI([
    'conn', 'add',
    '--name', 'corp-llm',
    '--type', 'llm_provider',
    '--scope', 'workspace',
    '--workspace', 'ws_1',
    '--url', 'https://api.openai.com/v1',
    '--api-key', 'sk-test-123',
    '--model', 'gpt-4o-mini',
    '--protocol', 'openai_compatible',
    '--header', 'X-Org: acme',
    '--json',
  ]);
  assert.equal(llmRes.code, 0, llmRes.stderr);
  const llmReq = requests.find((r) => r.json?.provider_type === 'llm_provider');
  assert.deepEqual(llmReq.json.config, {
    base_url: 'https://api.openai.com/v1',
    api_key: 'sk-test-123',
    default_model: 'gpt-4o-mini',
    protocol: 'openai_compatible',
    headers: { 'X-Org': 'acme' },
  });

  // 2. upstream_mcp
  const mcpRes = await runCLI([
    'conn', 'add',
    '--name', 'corp-mcp',
    '--type', 'upstream_mcp',
    '--scope', 'platform',
    '--url', 'https://mcp.corp.example.com/mcp',
    '--auth-type', 'bearer',
    '--bearer-token', 'tok_mcp',
    '--json',
  ]);
  assert.equal(mcpRes.code, 0, mcpRes.stderr);
  const mcpReq = requests.find((r) => r.json?.provider_type === 'upstream_mcp');
  assert.deepEqual(mcpReq.json.config, {
    endpoint_url: 'https://mcp.corp.example.com/mcp',
    auth_type: 'bearer',
    bearer_token: 'tok_mcp',
  });

  // 3. external_http with basic auth
  const httpRes = await runCLI([
    'conn', 'add',
    '--name', 'corp-erp',
    '--type', 'external_http',
    '--scope', 'workspace',
    '--workspace', 'ws_1',
    '--url', 'https://erp.corp.example.com',
    '--username', 'svc',
    '--password', 'pw123',
    '--json',
  ]);
  assert.equal(httpRes.code, 0, httpRes.stderr);
  const httpReq = requests.find((r) => r.json?.provider_type === 'external_http');
  assert.deepEqual(httpReq.json.config, {
    base_url: 'https://erp.corp.example.com',
    auth_type: 'basic',
    username: 'svc',
    password: 'pw123',
  });

  // 4. ws private-hosts get & set & clear
  const phGet = await runCLI(['ws', 'private-hosts', 'get', 'zealwon']);
  assert.equal(phGet.code, 0, phGet.stderr);
  assert.match(phGet.stdout, /git\.corp\.local/);
  assert.match(phGet.stdout, /jira\.corp\.local/);

  const phSet = await runCLI(['ws', 'private-hosts', 'set', 'zealwon', '--hosts', 'git.corp.local,jira.corp.local', '--json']);
  assert.equal(phSet.code, 0, phSet.stderr);
  assert.deepEqual(JSON.parse(phSet.stdout).private_hosts, ['git.corp.local', 'jira.corp.local']);

  const phClear = await runCLI(['ws', 'private-hosts', 'set', 'zealwon', '--hosts', 'none', '--json']);
  assert.equal(phClear.code, 0, phClear.stderr);
  assert.deepEqual(JSON.parse(phClear.stdout).private_hosts, []);

  // 5. admin runtime-stats
  const rsRes = await runCLI(['admin', 'runtime-stats', '--hours', '48']);
  assert.equal(rsRes.code, 0, rsRes.stderr);
  assert.match(rsRes.stdout, /profile=intranet, window=48h/);
  assert.match(rsRes.stdout, /meal\/sync/);
  assert.match(rsRes.stdout, /corp-ai\/chat/);
  assert.ok(requests.some((r) => r.url === '/api/toolbay/admin/runtime-stats?hours=48'));

  const badHours = await runCLI(['admin', 'runtime-stats', '--hours', '999']);
  assert.equal(badHours.code, 1);
  assert.match(badHours.stderr, /between 1 and 720/);
});

test('Phase 4 golden templates (5 templates) and declarative toolbay.json functions/workflows deploy sync', async (t) => {
  const createdFns = [];
  const updatedFns = [];
  const createdWfs = [];
  const { runCLI } = await withMockCLI(t, (req, res) => {
    if (req.method === 'GET' && req.url === '/api/toolbay/public/config') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ sandbox_base_url: 'http://127.0.0.1:6081' }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/publish') {
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ tool: { slug: 'demo-ai', name: 'Demo AI' }, version: { version: 1 } }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/demo-ai/functions') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ items: [{ id: 'fn_existing', name: 'existing', route: '/existing' }] }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/demo-ai/functions') {
      createdFns.push(req.json);
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ function: { id: 'fn_new', ...req.json } }));
      return;
    }
    if (req.method === 'PATCH' && req.url === '/api/toolbay/tools/demo-ai/functions/fn_existing') {
      updatedFns.push(req.json);
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ function: { id: 'fn_existing', ...req.json } }));
      return;
    }
    if (req.method === 'GET' && req.url === '/api/toolbay/tools/demo-ai/workflows') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ items: [] }));
      return;
    }
    if (req.method === 'POST' && req.url === '/api/toolbay/tools/demo-ai/workflows') {
      createdWfs.push(req.json);
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ workflow: { id: 'wf_new', ...req.json } }));
      return;
    }
    res.writeHead(404).end();
  });

  const workDir = await fs.mkdtemp(path.join(os.tmpdir(), 'tb-golden-'));
  t.after(() => fs.rm(workDir, { recursive: true, force: true }));

  const expectations = {
    'spa-crud': ['README.md', 'index.html', 'toolbay.api.json', 'toolbay.json'],
    'ai-chat': ['README.md', 'functions/chat.js', 'index.html', 'toolbay.json'],
    'webhook-bot': ['README.md', 'functions/webhook.js', 'index.html', 'toolbay.json'],
    'mcp-hub': ['README.md', 'functions/gateway.js', 'index.html', 'toolbay.api.json', 'toolbay.json'],
    'sync-dashboard': ['README.md', 'index.html', 'jobs/sync.js', 'toolbay.json', 'workflows/approval.js'],
  };

  for (const [tpl, expectedFiles] of Object.entries(expectations)) {
    const slug = `demo-${tpl}`;
    const res = await runCLI(['init', slug, '--template', tpl, '--json'], { cwd: workDir });
    assert.equal(res.code, 0, `${tpl}: ${res.stderr}`);
    const info = JSON.parse(res.stdout);
    assert.equal(info.template, tpl);
    assert.deepEqual(info.files, expectedFiles);
    const dir = path.join(workDir, slug);
    const html = await fs.readFile(path.join(dir, 'index.html'), 'utf8');
    assert.equal(/https?:\/\//.test(html), false, `${tpl}/index.html must not contain external URLs`);
    const manifest = JSON.parse(await fs.readFile(path.join(dir, 'toolbay.json'), 'utf8'));
    assert.equal(manifest.slug, slug);
  }

  // Verify mcp-hub toolbay.api.json has kind:"script" and mcp_gateway
  const mcpSpec = JSON.parse(await fs.readFile(path.join(workDir, 'demo-mcp-hub', 'toolbay.api.json'), 'utf8'));
  assert.equal(mcpSpec.mcp_gateway.enabled, true);
  assert.equal(mcpSpec.actions[0].kind, 'script');

  // Declarative deploy sync for functions (create + update) and workflows
  const syncDir = path.join(workDir, 'sync-app');
  await fs.mkdir(path.join(syncDir, 'functions'), { recursive: true });
  await fs.mkdir(path.join(syncDir, 'workflows'), { recursive: true });
  await fs.writeFile(path.join(syncDir, 'index.html'), '<h1>AI</h1>', 'utf8');
  await fs.writeFile(path.join(syncDir, 'functions', 'chat.js'), 'return { status: 200, json: { ok: 1 } };', 'utf8');
  await fs.writeFile(path.join(syncDir, 'workflows', 'flow.js'), 'return step.run("a", () => 1);', 'utf8');
  await fs.writeFile(
    path.join(syncDir, 'toolbay.json'),
    JSON.stringify({
      slug: 'demo-ai',
      name: 'Demo AI',
      functions: [
        { name: 'chat', route: '/chat', methods: ['POST'], auth_mode: 'visitor', script_file: './functions/chat.js' },
        { name: 'existing', route: '/existing', methods: ['GET'], auth_mode: 'public', script: 'return { status: 200 };' },
      ],
      workflows: [
        { name: 'approval', script_file: './workflows/flow.js', timeout_seconds: 30 },
      ],
    }),
    'utf8'
  );

  const depRes = await runCLI(['deploy', path.join(syncDir, 'index.html'), '--json']);
  assert.equal(depRes.code, 0, depRes.stderr);
  const depOut = JSON.parse(depRes.stdout);
  assert.equal(createdFns.length, 1);
  assert.equal(createdFns[0].route, '/chat');
  assert.equal(updatedFns.length, 1);
  assert.equal(updatedFns[0].route, '/existing');
  assert.equal(createdWfs.length, 1);
  assert.equal(createdWfs[0].name, 'approval');
  assert.equal(depOut.synced_functions.length, 2);
  assert.equal(depOut.synced_workflows.length, 1);

  // --no-sync skips declarative function/workflow sync
  const beforeFnCount = createdFns.length;
  const noSyncRes = await runCLI(['deploy', path.join(syncDir, 'index.html'), '--no-sync', '--json']);
  assert.equal(noSyncRes.code, 0, noSyncRes.stderr);
  assert.equal(createdFns.length, beforeFnCount);
  assert.equal(JSON.parse(noSyncRes.stdout).synced_functions, undefined);

  // New functions skill topic, lean SKILL.md <= 3500 bytes, SDK guide & help parity
  const fnSkill = await runCLI(['skill', 'show', 'functions', '--offline']);
  assert.equal(fnSkill.code, 0, fnSkill.stderr);
  assert.match(fnSkill.stdout, /ctx\.proxyStream/);
  assert.match(fnSkill.stdout, /step\.waitForEvent/);

  const canonSkill = await fs.readFile(path.resolve(path.dirname(CLI_BIN), '..', '..', 'skills', 'toolbay', 'SKILL.md'));
  assert.ok(canonSkill.length <= 3500, `SKILL.md must be <= 3500 bytes, got ${canonSkill.length}`);

  const sdkOut = await runCLI(['sdk']);
  assert.equal(sdkOut.code, 0, sdkOut.stderr);
  assert.match(sdkOut.stdout, /ToolBay\.fn\.call/);
  assert.match(sdkOut.stdout, /ToolBay\.fn\.stream/);
  assert.match(sdkOut.stdout, /fnBase/);

  const helpOut = await runCLI(['--help']);
  assert.equal(helpOut.code, 0, helpOut.stderr);
  assert.match(helpOut.stdout, /toolbay fn\|functions ls <slug>/);
  assert.match(helpOut.stdout, /toolbay wf\|workflows ls <slug>/);
  assert.match(helpOut.stdout, /toolbay ws\|workspaces private-hosts/);
  assert.match(helpOut.stdout, /toolbay admin runtime-stats/);
  assert.match(helpOut.stdout, /spa-crud\|ai-chat\|webhook-bot\|mcp-hub\|sync-dashboard/);
});
