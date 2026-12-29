package api

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSDKAuthLoginOptionsAndBackwardCompatibility(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	tmpDir := t.TempDir()
	sdkPath := filepath.Join(tmpDir, "sdk.min.js")
	if err := os.WriteFile(sdkPath, sdkJS, 0o600); err != nil {
		t.Fatal(err)
	}

	harness := `
const fs = require('fs');
const vm = require('vm');
const assert = require('assert');
const sdkCode = fs.readFileSync(process.argv[1], 'utf8');

function runScenario(opts, mode) {
  let openedUrl = '';
  let messageHandler = null;
  let fetchCalls = [];
  const popup = { closed: false, close() { this.closed = true; } };
  const location = {
    origin: 'https://demo.apps.example.com',
    href: 'https://demo.apps.example.com/',
    pathname: '/',
    search: '',
    hash: ''
  };
  const sandbox = {
    __TOOLBAY_CTX__: {
      slug: 'demo',
      toolName: 'Demo',
      studioUrl: 'https://studio.example.com',
      apiBase: '/api/v2/apps/demo',
      token: 'tok-123'
    },
    location,
    screenX: 0,
    screenY: 0,
    outerWidth: 1280,
    outerHeight: 800,
    crypto: {
      getRandomValues(arr) {
        for (let i = 0; i < arr.length; i++) arr[i] = i + 1;
        return arr;
      }
    },
    URL,
    URLSearchParams,
    open(url) {
      openedUrl = url;
      if (mode === 'blocked') return null;
      return popup;
    },
    addEventListener(type, fn) {
      if (type === 'message') messageHandler = fn;
    },
    removeEventListener(type, fn) {
      if (type === 'message' && messageHandler === fn) messageHandler = null;
    },
    setTimeout() { return 1; },
    clearTimeout() {},
    setInterval() { return 2; },
    clearInterval() {},
    fetch(url, init) {
      fetchCalls.push({ url, init });
      return Promise.resolve({
        ok: true,
        status: 200,
        json: async () => ({ user: { id: 'u1', name: 'Alice' } })
      });
    }
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  sandbox.top = sandbox;
  vm.runInNewContext(sdkCode, sandbox);

  const loginPromise = opts === undefined ? sandbox.ToolBay.auth.login() : sandbox.ToolBay.auth.login(opts);
  const parsed = new URL(openedUrl);
  const state = parsed.searchParams.get('state');

  if (mode === 'blocked') {
    const redirected = new URL(location.href);
    return { parsed, redirected, loginPromise, fetchCalls, popup };
  }

  if (mode === 'approve') {
    messageHandler({
      origin: 'https://studio.example.com',
      data: { type: 'toolbay:auth-code', slug: 'demo', state, code: 'code-xyz' }
    });
  } else if (mode === 'deny') {
    messageHandler({
      origin: 'https://studio.example.com',
      data: { type: 'toolbay:auth-denied', slug: 'demo', state }
    });
  }
  return { parsed, loginPromise, fetchCalls, popup };
}

(async () => {
  // 1. Default call keeps exact backward-compatible URL (no scopes/prompt params)
  const s1 = runScenario(undefined, 'approve');
  assert.strictEqual(s1.parsed.pathname, '/oauth/sandbox');
  assert.strictEqual(s1.parsed.searchParams.get('slug'), 'demo');
  assert.strictEqual(s1.parsed.searchParams.get('origin'), 'https://demo.apps.example.com');
  assert.strictEqual(s1.parsed.searchParams.has('scopes'), false);
  assert.strictEqual(s1.parsed.searchParams.has('prompt'), false);
  const u1 = await s1.loginPromise;
  assert.deepStrictEqual(u1, { id: 'u1', name: 'Alice' });
  assert.strictEqual(s1.fetchCalls.length, 1);
  assert.strictEqual(s1.fetchCalls[0].url, '/api/v2/apps/demo/auth/exchange');
  assert.strictEqual(s1.popup.closed, true);

  // 2. Explicit scopes=['id'] and prompt='consent'
  const s2 = runScenario({ scopes: ['id'], prompt: 'consent' }, 'approve');
  assert.strictEqual(s2.parsed.searchParams.get('scopes'), 'id');
  assert.strictEqual(s2.parsed.searchParams.get('prompt'), 'consent');
  await s2.loginPromise;

  // 3. Explicit scopes=['profile'] normalizes to include 'id', deduplicates, filters unknowns
  const s3 = runScenario({ scopes: ['profile', 'email', 'profile'], prompt: 'auto' }, 'approve');
  assert.strictEqual(s3.parsed.searchParams.get('scopes'), 'id,profile');
  assert.strictEqual(s3.parsed.searchParams.get('prompt'), 'auto');
  await s3.loginPromise;

  // 4. Invalid prompt ignored
  const s4 = runScenario({ prompt: 'none', scopes: ['invalid'] }, 'approve');
  assert.strictEqual(s4.parsed.searchParams.has('scopes'), false);
  assert.strictEqual(s4.parsed.searchParams.has('prompt'), false);
  await s4.loginPromise;

  // 5. Blocked popup fallback preserves scopes & prompt along with return_url
  const s5 = runScenario({ scopes: ['id', 'profile'], prompt: 'consent' }, 'blocked');
  assert.strictEqual(s5.redirected.searchParams.get('scopes'), 'id,profile');
  assert.strictEqual(s5.redirected.searchParams.get('prompt'), 'consent');
  assert.strictEqual(s5.redirected.searchParams.get('return_url'), 'https://demo.apps.example.com/');

  // 6. toolbay:auth-denied rejects immediately
  const s6 = runScenario({ scopes: ['id'] }, 'deny');
  await assert.rejects(s6.loginPromise, /cancelled/);
  assert.strictEqual(s6.popup.closed, true);
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	cmd := exec.Command(nodeBin, "-e", harness, sdkPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sdk auth harness failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
}

func TestSDKOneTapAndCOOPResilience(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	tmpDir := t.TempDir()
	sdkPath := filepath.Join(tmpDir, "sdk.js")
	if err := os.WriteFile(sdkPath, sdkJS, 0o600); err != nil {
		t.Fatal(err)
	}

	harness := `
const fs = require('fs');
const vm = require('vm');
const assert = require('assert');
const sdkCode = fs.readFileSync(process.argv[1], 'utf8');

function makeElement(tag) {
  return {
    tagName: tag.toUpperCase(),
    id: '',
    className: '',
    textContent: '',
    innerHTML: '',
    style: {},
    children: [],
    parentNode: null,
    classList: {
      add(c) { this._set.add(c); },
      remove(c) { this._set.delete(c); },
      contains(c) { return this._set.has(c); },
      _set: new Set()
    },
    setAttribute(k, v) { this[k] = v; },
    getAttribute(k) { return this[k] || ''; },
    addEventListener() {},
    appendChild(child) {
      child.parentNode = this;
      this.children.push(child);
      if (!this.firstChild) this.firstChild = child;
      return child;
    },
    replaceChild(next, prev) {
      const idx = this.children.indexOf(prev);
      if (idx !== -1) this.children[idx] = next;
      next.parentNode = this;
      return prev;
    },
    attachShadow() {
      const sr = makeElement('shadow-root');
      this.shadowRoot = sr;
      return sr;
    }
  };
}

function createBrowserEnv(fetchImpl) {
  const listeners = {};
  const intervals = new Map();
  let nextId = 1;
  const body = makeElement('body');
  const storage = new Map();
  const popup = { closed: false, close() { this.closed = true; } };
  let openedUrl = '';

  const env = {
    __TOOLBAY_CTX__: {
      slug: 'demo',
      toolName: 'Demo App',
      studioUrl: 'https://studio.example.com',
      apiBase: '/api/v2/apps/demo',
      token: 'tok-123'
    },
    location: {
      origin: 'https://demo.apps.example.com',
      href: 'https://demo.apps.example.com/',
      pathname: '/',
      search: '',
      hash: ''
    },
    document: {
      readyState: 'complete',
      body,
      createElement: makeElement,
      addEventListener() {},
      removeEventListener() {},
      getElementById(id) {
        return body.children.find((c) => c.id === id) || null;
      },
      querySelectorAll() { return []; },
      querySelector() { return null; }
    },
    sessionStorage: {
      getItem(k) { return storage.has(k) ? storage.get(k) : null; },
      setItem(k, v) { storage.set(k, String(v)); },
      removeItem(k) { storage.delete(k); }
    },
    crypto: {
      getRandomValues(arr) {
        for (let i = 0; i < arr.length; i++) arr[i] = (i * 7 + 3) & 255;
        return arr;
      }
    },
    URL,
    URLSearchParams,
    screenX: 0,
    screenY: 0,
    outerWidth: 1280,
    outerHeight: 800,
    open(url) {
      openedUrl = url;
      return popup;
    },
    addEventListener(type, fn) {
      (listeners[type] = listeners[type] || []).push(fn);
    },
    removeEventListener(type, fn) {
      if (!listeners[type]) return;
      listeners[type] = listeners[type].filter((f) => f !== fn);
    },
    setTimeout() { return nextId++; },
    clearTimeout() {},
    setInterval(fn) {
      const id = nextId++;
      intervals.set(id, fn);
      return id;
    },
    clearInterval(id) {
      intervals.delete(id);
    },
    fetch: fetchImpl
  };
  env.window = env;
  env.self = env;
  env.top = env;
  vm.runInNewContext(sdkCode, env);

  return {
    env,
    popup,
    body,
    getOpenedUrl: () => openedUrl,
    emitMessage(data, origin = 'https://studio.example.com') {
      const list = (listeners.message || []).slice();
      for (const fn of list) fn({ origin, data });
    },
    async tickIntervals() {
      for (const fn of Array.from(intervals.values())) {
        fn();
      }
      await new Promise((r) => setImmediate(r));
      await new Promise((r) => setImmediate(r));
    },
    findOneTapIframe() {
      const host = body.children.find((c) => c.id === 'toolbay-onetap-root');
      if (!host || !host.shadowRoot) return null;
      const card = host.shadowRoot.children.find((c) => typeof c.className === 'string' && c.className.includes('ot-card'));
      if (!card) return null;
      return card.children.find((c) => c.tagName === 'IFRAME') || null;
    }
  };
}

(async () => {
  // 1. Popup mode with COOP: popup.closed flips true immediately, yet tx polling resolves user!
  let pollStep = 0;
  const b1 = createBrowserEnv((url) => {
    if (url.endsWith('/auth/tx')) {
      return Promise.resolve({ ok: true, status: 200, json: async () => ({ ok: true, expires_in: 300 }) });
    }
    if (url.endsWith('/auth/poll')) {
      pollStep += 1;
      if (pollStep === 1) {
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ status: 'pending' }) });
      }
      return Promise.resolve({ ok: true, status: 200, json: async () => ({ status: 'approved', user: { id: 'u-coop', name: 'COOP User' } }) });
    }
    throw new Error('unexpected fetch: ' + url);
  });
  const changes1 = [];
  b1.env.ToolBay.auth.onChange((u) => changes1.push(u));
  const pLogin = b1.env.ToolBay.auth.login({ mode: 'popup' });
  await new Promise((r) => setImmediate(r));
  b1.popup.closed = true; // Simulate external IdP COOP severing window.opener/popup.closed
  await b1.tickIntervals();
  await b1.tickIntervals();
  const coopUser = await pLogin;
  assert.deepStrictEqual(coopUser, { id: 'u-coop', name: 'COOP User' });
  assert.deepStrictEqual(changes1, [{ id: 'u-coop', name: 'COOP User' }]);
  assert.ok(new URL(b1.getOpenedUrl()).searchParams.get('tx'));

  // 2. getUser() passive probe silently logs in previously authorized user
  const b2 = createBrowserEnv((url) => {
    if (url.endsWith('/auth/me')) {
      return Promise.resolve({ ok: true, status: 200, json: async () => ({ user: null }) });
    }
    if (url.endsWith('/auth/exchange')) {
      return Promise.resolve({ ok: true, status: 200, json: async () => ({ user: { id: 'u-silent', name: 'Silent User' } }) });
    }
    if (url.endsWith('/auth/logout')) {
      return Promise.resolve({ ok: true, status: 200, json: async () => ({ ok: true }) });
    }
    throw new Error('unexpected fetch: ' + url);
  });
  const changes2 = [];
  b2.env.ToolBay.auth.onChange((u) => changes2.push(u));
  const pGet = b2.env.ToolBay.auth.getUser();
  await new Promise((r) => setImmediate(r));
  const probeFrame = b2.findOneTapIframe();
  assert.ok(probeFrame, 'expected hidden One Tap probe iframe');
  const probeState = new URL(probeFrame.src).searchParams.get('state');
  assert.strictEqual(new URL(probeFrame.src).pathname, '/oauth/sandbox-prompt');
  b2.emitMessage({ type: 'toolbay:auth-code', slug: 'demo', state: probeState, code: 'silent-code-1', mode: 'silent' });
  const silentUser = await pGet;
  assert.deepStrictEqual(silentUser, { id: 'u-silent', name: 'Silent User' });
  assert.deepStrictEqual(changes2, [{ id: 'u-silent', name: 'Silent User' }]);

  // 3. logout() notifies onChange(null) and sets session logout guard
  await b2.env.ToolBay.auth.logout();
  assert.deepStrictEqual(changes2[changes2.length - 1], null);
  assert.strictEqual(b2.env.sessionStorage.getItem('tb_auth_logged_out:demo'), '1');
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	cmd := exec.Command(nodeBin, "-e", harness, sdkPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sdk onetap/COOP harness failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
}
