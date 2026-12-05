import { spawn } from 'node:child_process';
import crypto from 'node:crypto';
import http from 'node:http';
import os from 'node:os';

function base64Url(buf) {
  return buf.toString('base64').replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function openInBrowser(targetUrl) {
  try {
    if (process.platform === 'darwin') {
      spawn('open', [targetUrl], { stdio: 'ignore', detached: true }).unref();
      return true;
    }
    if (process.platform === 'win32') {
      spawn('cmd', ['/c', 'start', '', targetUrl], { stdio: 'ignore', detached: true }).unref();
      return true;
    }
    spawn('xdg-open', [targetUrl], { stdio: 'ignore', detached: true }).unref();
    return true;
  } catch {
    return false;
  }
}

export function defaultDeviceName() {
  return `${os.hostname() || 'terminal'} (${process.platform})`;
}

export async function loginWithPKCE({ server, deviceName = defaultDeviceName(), openBrowser = true }) {
  const verifier = base64Url(crypto.randomBytes(48));
  const challenge = base64Url(crypto.createHash('sha256').update(verifier).digest());
  const state = base64Url(crypto.randomBytes(16));
  const clientId = 'toolbay-cli';

  let resolveCallback;
  let rejectCallback;
  const callbackPromise = new Promise((resolve, reject) => {
    resolveCallback = resolve;
    rejectCallback = reject;
  });

  const srv = http.createServer((req, res) => {
    const reqUrl = new URL(req.url || '/', 'http://127.0.0.1');
    if (reqUrl.pathname !== '/callback') {
      res.writeHead(404);
      res.end('Not found');
      return;
    }
    const errParam = reqUrl.searchParams.get('error');
    if (errParam) {
      res.writeHead(400, { 'Content-Type': 'text/html; charset=utf-8' });
      res.end('<h3>授权已取消</h3><p>可以关闭此页面返回终端。</p>');
      rejectCallback(new Error(`Authorization denied: ${errParam}`));
      return;
    }
    const gotState = reqUrl.searchParams.get('state');
    const code = reqUrl.searchParams.get('code');
    if (!code || gotState !== state) {
      res.writeHead(400, { 'Content-Type': 'text/html; charset=utf-8' });
      res.end('<h3>授权校验失败</h3><p>state 或 code 无效，请回到终端重试。</p>');
      rejectCallback(new Error('Invalid OAuth callback state or missing code'));
      return;
    }
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(
      '<!doctype html><html><body style="font-family:-apple-system,sans-serif;background:#F8F8F6;color:#141413;padding:48px;text-align:center;"><h2>ToolBay CLI 已授权成功</h2><p>可以关闭此页面并返回终端或 AI 助手继续使用。</p></body></html>'
    );
    resolveCallback(code);
  });

  await new Promise((resolve, reject) => {
    srv.once('error', reject);
    srv.listen(0, '127.0.0.1', () => resolve());
  });

  const { port } = srv.address();
  const redirectUri = `http://127.0.0.1:${port}/callback`;
  const authUrl = new URL(`${server}/oauth/authorize`);
  authUrl.searchParams.set('client_id', clientId);
  authUrl.searchParams.set('redirect_uri', redirectUri);
  authUrl.searchParams.set('response_type', 'code');
  authUrl.searchParams.set('code_challenge', challenge);
  authUrl.searchParams.set('code_challenge_method', 'S256');
  authUrl.searchParams.set('state', state);
  authUrl.searchParams.set('device_name', deviceName);

  console.error(`\n请在浏览器中打开以下链接完成 ToolBay 授权：\n  ${authUrl.toString()}\n`);
  if (openBrowser) {
    openInBrowser(authUrl.toString());
  }

  const timer = setTimeout(() => {
    rejectCallback(new Error('OAuth2 login timed out after 180s. Try `toolbay login --device` instead.'));
  }, 180_000);

  let code;
  try {
    code = await callbackPromise;
  } finally {
    clearTimeout(timer);
    srv.close();
  }

  const tokenRes = await fetch(`${server}/api/toolbay/oauth/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      grant_type: 'authorization_code',
      client_id: clientId,
      code,
      redirect_uri: redirectUri,
      code_verifier: verifier,
    }),
  });
  const tokenJson = await tokenRes.json();
  if (!tokenRes.ok || !tokenJson.access_token) {
    throw new Error(tokenJson.error_description || tokenJson.error || 'Token exchange failed');
  }
  return {
    token: tokenJson.access_token,
    user: tokenJson.user || null,
  };
}

export async function loginWithDevice({ server, deviceName = defaultDeviceName(), openBrowser = true }) {
  const clientId = 'toolbay-cli';
  const startRes = await fetch(`${server}/api/toolbay/oauth/device/code`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ client_id: clientId, device_name: deviceName }),
  });
  const startJson = await startRes.json();
  if (!startRes.ok || !startJson.device_code) {
    throw new Error(startJson.message || startJson.error || 'Failed to start device login');
  }

  const uri = startJson.verification_uri_complete || startJson.verification_uri;
  console.error(`\n设备码：${startJson.user_code}`);
  console.error(`请在任意浏览器打开：${uri}\n并点击「确认授权」（等待确认中...）\n`);
  if (openBrowser && uri) {
    openInBrowser(uri);
  }

  const intervalMs = Math.max(1500, (Number(startJson.interval) || 2) * 1000);
  const deadline = Date.now() + (Number(startJson.expires_in) || 600) * 1000;

  while (Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, intervalMs));
    const pollRes = await fetch(`${server}/api/toolbay/oauth/token`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        grant_type: 'urn:ietf:params:oauth:grant-type:device_code',
        client_id: clientId,
        device_code: startJson.device_code,
      }),
    });
    const pollJson = await pollRes.json();
    if (pollRes.ok && pollJson.access_token) {
      return {
        token: pollJson.access_token,
        user: pollJson.user || null,
      };
    }
    if (pollJson.error === 'authorization_pending' || pollJson.error === 'slow_down') {
      continue;
    }
    throw new Error(pollJson.error_description || pollJson.error || 'Device authorization failed');
  }

  throw new Error('Device authorization timed out');
}
