import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { buildToolURL, ToolBayClient } from '../src/api.mjs';
import { clearConfig, loadConfig, saveConfig } from '../src/config.mjs';
import { crc32, zipDirectory } from '../src/zip.mjs';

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
