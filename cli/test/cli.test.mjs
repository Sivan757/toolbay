import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import fs from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { buildToolURL, ToolBayClient } from '../src/api.mjs';
import { clearConfig, loadConfig, saveConfig } from '../src/config.mjs';
import { crc32, zipDirectory } from '../src/zip.mjs';

const CLI_BIN = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', 'bin', 'toolbay.mjs');

async function withMockCLI(t, handler) {
  const requests = [];
  const server = http.createServer((req, res) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      const rawBody = Buffer.concat(chunks).toString('utf8');
      let json = null;
      if (rawBody) {
        try {
          json = JSON.parse(rawBody);
        } catch {
          json = null;
        }
      }
      const entry = { method: req.method, url: req.url, headers: req.headers, rawBody, json };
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

test('buildToolURL prioritizes custom_domains for root and versioned URLs', () => {
  const cfg = {
    custom_domains: { 'www.toolbay.kapukapu.cn': 'home' },
    sandbox_wildcard_domain: 'app.toolbay.kapukapu.cn',
    sandbox_wildcard_scheme: 'https',
  };
  assert.equal(buildToolURL(cfg, 'home', 0), 'https://www.toolbay.kapukapu.cn/');
  assert.equal(buildToolURL(cfg, 'HOME', 3), 'https://www.toolbay.kapukapu.cn/v/3/');
  assert.equal(buildToolURL(cfg, 'other-tool', 0), 'https://other-tool.app.toolbay.kapukapu.cn/');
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
