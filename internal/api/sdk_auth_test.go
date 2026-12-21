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
