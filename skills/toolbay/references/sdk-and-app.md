# Stacks, Sandbox SDK, Wasm, Quotas, SEO & Deployment (`sdk-and-app`)

Load this guide when scaffolding or building micro-apps, choosing frontend frameworks or WebAssembly modes, configuring `toolbay.json`, calling `window.ToolBay`, managing quotas/SEO/thumbnails, or deploying and pulling sources.

## 1. AI Architecture Decision Tree & Stack Matrix

Default to the lightest layer (keep simple apps zero-backend). **ToolBay enforces security capability boundaries, not framework restrictions.** Default strict CSP blocks unapproved external origins, not bundled JavaScript, CSS, fonts, icons, or WebAssembly served from the app's own bundle.

| Layer | When to Use | Primitives | `--template` |
|---|---|---|---|
| **L0 UI/Wasm** | Tools, charts, browser Wasm | HTML or Vite+React (`base:'./'`) | `html`, `react` |
| **L1 Data/API** | Boards, forms, CRUD MCP | `ToolBay.kv`/`table`/`auth`/`blobs`, `toolbay.api.json` | `spa-crud` |
| **L2 Sync Job** | Periodic HTTP sync + alerts | `toolbay job` + `notify` | `sync-dashboard` |
| **L3 `/_fn`/Stream/MCP** | Secret proxy, LLM SSE, webhook HMAC, remote MCP hub | `/_fn`, `ctx.crypto`/`conn`/`proxyStream`, `kind:"script"`, `mcp_gateway` | `ai-chat`, `webhook-bot`, `mcp-hub` |
| **L4 Workflow** | Multi-hour sleep/approval (0 RAM) | `toolbay wf` (`step.run`/`sleep`/`waitForEvent`) | `sync-dashboard` |
| **Tier 2 External** | `stdio` MCPHub (`npx`/`uvx`), Playwright, Python, FFmpeg, WS | Host externally; bridge via `conn` (`upstream_mcp`/`llm_provider`/`external_http`) | `mcp-hub`, `ai-chat` |

### Audience-First UX Conventions

Many ToolBay creators and end users are everyday non-technical users (comfortable with Office Word/Excel/PPT and conversational AI assistants like Doubao). When generating apps for them:
- Write visible UI copy in plain, friendly Chinese — avoid exposing technical jargon such as `KV`, `CRUD`, `JSON`, `API`, `SDK`, `Webhook`, `Slug`, or `CSP`.
- Default to clean form/table layouts with one-click CSV/Excel export when collecting records.
- Persist collected data automatically via `ToolBay.table(...)` so users can immediately view and export submissions from their ToolBay workspace.

### Detailed 2-Tier Stack Matrix

| App Profile | Recommended Stack | Build Rules | Scaffold & Deploy |
|---|---|---|---|
| Simple single-screen utility | Single self-contained `index.html` (inline CSS + JS) | Zero external CDNs; semantic `<h1>` and visible initial content | `toolbay init <slug> --template html`<br>`toolbay deploy ./index.html` |
| Multi-view, rich UI, charts, or Wasm app | **Vite + React 19 (or Vue / Svelte) + Tailwind CSS + Lucide / chart libs** | `base: './'` in `vite.config.ts`; hash routing (`#/path`); bundle assets locally; compress images to WebP `<= 150 KB` | `toolbay init <slug>`<br>`npm run build && toolbay deploy ./dist` |
| Collaborative CRUD board / form (L1 zero-function) | Self-contained HTML + `ToolBay.table` + `toolbay.api.json` | Declarative CRUD + optimistic locking (`409 Conflict`) | `toolbay init <slug> --template spa-crud`<br>`toolbay deploy ./index.html` |
| Streaming AI assistant (L3 `proxyStream` + `conn`) | HTML + `functions/chat.js` + `ToolBay.fn.stream` | Uses `ctx.conn('corp-llm')` (zero leaked API keys, 0 idle Wasm RAM) | `toolbay init <slug> --template ai-chat`<br>`toolbay deploy ./index.html` |
| Inbound webhook bot (L3 `ctx.crypto`) | HTML + `functions/webhook.js` (`auth_mode: "public"`) | HMAC-SHA256 verification + `webhook_events` table | `toolbay init <slug> --template webhook-bot`<br>`toolbay deploy ./index.html` |
| Remote Streamable HTTP MCP Hub (L3 `mcp_gateway`) | HTML + `functions/gateway.js` + `toolbay.api.json` | `mcp_gateway` + `kind: "script"` + `upstream_mcp` `conn` | `toolbay init <slug> --template mcp-hub`<br>`toolbay deploy ./index.html` |
| Scheduled sync + durable approval (L2 + L4) | HTML + `jobs/sync.js` + `workflows/approval.js` | Scheduled sync + `notify` alerts + durable `step.sleep`/`waitForEvent` | `toolbay init <slug> --template sync-dashboard`<br>`toolbay deploy ./index.html` |

Static asset caching & MIME guarantees on the sandbox runtime:
- `.wasm` files are served with `Content-Type: application/wasm`.
- Active URLs serve `.wasm` and content-hashed `assets/*` with `Cache-Control: public, max-age=86400, stale-while-revalidate=604800` (HTML stays `no-store`; pinned `/v/{n}/` stays `immutable`).
- Keep images optimized (`<= 150 KB` WebP recommended). `toolbay deploy` prints a non-blocking tip when any image in a directory bundle exceeds `300 KB` (`asset_tips` in `--json`).

## 2. WebAssembly & Cross-Origin Isolation

- **Single-threaded Wasm** works out of the box under default settings with no extra flags.
- **Multithreaded Wasm / `SharedArrayBuffer`** requires cross-origin isolation. Enable it opt-in per app with `--cross-origin-isolated true` (or `"cross_origin_isolated": true` in `toolbay.json`, or `toolbay share <slug> --cross-origin-isolated true`):
  - Only when `cross_origin_isolated` is `true`, live unlocked responses emit:
    - `Cross-Origin-Opener-Policy: same-origin`
    - `Cross-Origin-Embedder-Policy: require-corp`
  - **Tradeoffs**: Enabling COOP/COEP can break cross-origin iframe embedding and block external cross-origin images/resources that do not send `Cross-Origin-Resource-Policy: cross-origin` (or CORS headers). Keep it `false` (default) unless the app actually needs `SharedArrayBuffer` / Wasm threads, and open standalone tabs when previewing isolated apps inside an iframe shell.

### Optional Microphone Access (`allow_microphone`)

By default, sandbox responses deny microphone access (`Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=()`). For opt-in voice recording or dictation apps, enable `allow_microphone` with `--allow-microphone true` on `deploy`/`share` (or `"allow_microphone": true` in `toolbay.json`). Unlocked live responses then emit `microphone=(self)`, while passcode gates and offline `410` pages continue to deny microphone access.

## 3. Optional `toolbay.json` Manifest

`toolbay.json` is optional—zero-config deploys work with CLI flags alone. When present in the entry file's directory, the target bundle directory, or the parent directory of a build output directory (e.g. `./toolbay.json` when running `toolbay deploy ./dist`), `toolbay deploy` loads defaults for:

```json
{
  "slug": "team-dashboard",
  "name": "Team Dashboard",
  "description": "Weekly metrics and action tracker",
  "category": "协作",
  "visibility": "private",
  "allow_cdn": false,
  "allow_index": true,
  "table_acl": { "submissions": "append_only" },
  "kv_readonly": false,
  "proxy_allow": ["api.github.com/repos/*"],
  "cross_origin_isolated": false,
  "allow_microphone": false,
  "api_spec": "./toolbay.api.json",
  "functions": [
    {
      "name": "chat",
      "route": "/chat",
      "methods": ["POST"],
      "auth_mode": "visitor",
      "script_file": "./functions/chat.js",
      "timeout_seconds": 15,
      "rate_limit_rpm": 30
    }
  ],
  "workflows": [
    {
      "name": "approval",
      "script_file": "./workflows/approval.js",
      "timeout_seconds": 30
    }
  ]
}
```

Precedence: **explicit CLI flags always override `toolbay.json`** (including explicit `false` values such as `--allow-index false` or `--cross-origin-isolated false`, and `--proxy-allow none`). `desc` and `description` are both accepted; `api_spec` accepts either a relative JSON path or an inline object; `functions` and `workflows` are declaratively upserted after publish unless `--no-sync` is passed (never store secrets in `toolbay.json`). Canonical `category` values are `效率`, `协作`, `创意`, `互动`, and `官方` (legacy aliases normalize automatically; custom labels group under `其他` in Explore).

## 4. Sandbox Runtime & `window.ToolBay` SDK

ToolBay automatically injects `window.ToolBay`, strict CSP headers, and a default favicon (`/_sdk/favicon.png`, `/favicon.ico`; `/_sdk/logo.png` is also available) when the HTML does not declare its own icon. Do **not** add `<script src="/_sdk/toolbay.js">` manually, avoid external CDNs unless `--allow-cdn` is explicitly needed, and never store secrets, credentials, or payment data in hosted apps.

`toolbay init <slug>` (React template) generates `src/toolbay.d.ts` with complete TypeScript definitions for `window.ToolBay`.

```js
// Runtime metadata, ACLs, and lifecycle state
const info = ToolBay.info();
// {
//   slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview,
//   apiBase, fnBase, blobsBase, proxyBase, proxyAllow, pwa,
//   lifecycle: { status, sunsetAt, notice, redirectUrl, allowRemix, backupUrl }
// }

// Request functions (/_fn/{slug}{route}) — JSON/text call & SSE/Streamable HTTP streaming
const reply = await ToolBay.fn.call('/status', { method: 'GET', query: { full: '1' } });
const stream = await ToolBay.fn.stream('/chat', {
  method: 'POST',
  json: { messages },
  onEvent(ev) { console.log(ev.event, ev.data); },
  onDone() { console.log('done'); },
});
// Or: for await (const ev of stream.events()) { ... }

// Key-value storage (namespaced to this app)
await ToolBay.kv.set('settings', { cutoff: '11:45', note: 'No onions' });
const settings = await ToolBay.kv.get('settings'); // null if missing
const allKV = await ToolBay.kv.list();             // [{ id, key, value, updated_by, updated }]
await ToolBay.kv.del('settings');

// Structured tables (auto-created on first write)
const orders = ToolBay.table('orders');
const created = await orders.add({ name: 'Alice', item: 'Noodles', price: 32 });
const rows = await orders.list(100);               // [{ id, table_name, data, created, updated }]
await orders.update(created.id, { paid: true });
await orders.remove(created.id);
await orders.clear();
const csvUrl = orders.exportUrl('csv');            // or 'json'
const backupUrl = info.lifecycle?.backupUrl;       // GET /_data/{slug}/backup

// Analytics events (wire 2–3 core actions with optional props for --group-by)
ToolBay.track('submit');
ToolBay.track('one_click_import', { plugin: 'eslint', mode: 'auto' });

// Versioned user feedback
await ToolBay.feedback({
  kind: 'idea',      // 'bug' | 'idea' | 'praise' | 'other'
  rating: 5,         // 0-5 (optional)
  content: 'CSV export is helpful; date filtering would be great.',
  contact: 'alice@example.com', // optional
});

// Sandbox user identity (Google One Tap top-right card + silent auto-login + COOP-safe popup/redirect)
const user = await ToolBay.auth.getUser();         // silent probe on unauth unless { prompt: false }
const offAuth = ToolBay.auth.onChange((nextUser) => { /* sync UI after One Tap / logout */ });
await ToolBay.auth.prompt({ showWhenSignedOut: false }); // non-throwing One Tap prompt
if (!user) await ToolBay.auth.login({ scopes: ['id', 'profile'], mode: 'onetap' }); // 'onetap' | 'popup' | 'redirect'
ToolBay.auth.dismissPrompt();
await ToolBay.auth.logout();

// Owner-bound immutable release archives (.zip / .tar.gz / .tgz)
await ToolBay.blobs.upload(archiveFile, {
  packageId: 'eslint-helper',
  version: '1.2.0',
  changelog: 'Initial release',
  description: 'Optional description',
});
const manifest = await ToolBay.blobs.versions('eslint-helper');
const packages = await ToolBay.blobs.list();
await ToolBay.blobs.remove('eslint-helper', '1.0.0');

// Cached GitHub metadata proxy (requires --proxy-allow api.github.com/repos/*)
const repo = await ToolBay.proxy.githubRepo('owner', 'repo');
const readme = await ToolBay.proxy.githubRepo('owner', 'repo', 'readme');

// PWA installability helpers
const installed = ToolBay.pwa.isStandalone();
if (ToolBay.pwa.canInstall()) {
  const { outcome } = await ToolBay.pwa.promptInstall(); // 'accepted' | 'dismissed' | 'unavailable'
}
const off = ToolBay.pwa.onInstallable((ready) => { /* toggle install button */ });
```

For public catalogs or submission boards, pair `--kv-readonly true` (CI updates via `toolbay kv set ... @catalog.json`) with `--table-acl submissions:append_only`.

## 5. Quotas, Limits & SEO

- **Workspace & Account Quotas**: Default limits are **5** apps per member and **3** immutable versions per app (active version protected). Check active quotas via `toolbay whoami --json` or `toolbay ws storage <ws-slug> --json`.
- **Per-App Data Quotas**: Up to **2,000** rows across tables and **200** KV keys per app (max `2 MiB` JSON per entry/row); upload limits are `10 MiB` single HTML or `20 MiB` / `200` files ZIP.
- **Rate Limits**: Sandbox writes `60/min`, `track` `120/min`, `feedback` `10/min`, passcode unlock `10/min`.
- **Blob Hosting Quotas**: Immutable `.zip`/`.tar.gz`/`.tgz` archives (`<= 500` files, `<= 60 MiB` unpacked), default `15 MiB` per archive and `200 MiB` per app (`TOOLBAY_MAX_BLOB_BYTES`, `TOOLBAY_MAX_BLOB_TOTAL_BYTES`).
- **SEO & Discovery**: Public, passcode-free, `active` apps with `allow_index: true` appear in `/sitemap.xml` and `/explore`. Missing `<meta name="description">`, canonical link, Open Graph/Twitter tags, and `WebApplication` JSON-LD are auto-injected. Private, passcode-protected, preview (`?_tb_preview=1`), pinned (`/v/<n>/`), `sunsetting`, and `offline` pages emit `noindex`.
- **Card Thumbnails**: Gallery cards render cached versioned images (`PNG`/`JPEG`/`WebP`, `<= 2 MiB`; PNG/JPEG `> 120 KB` are auto-optimized server-side). `ToolDTO` exposes `has_current_thumbnail` and optional `thumbnail_version` (omitted when `false`). Manage via `--thumbnail`, `--no-thumbnail`, or `toolbay thumbnail set|capture|rm`.
- **Custom Domains**: Instances defining `TOOLBAY_CUSTOM_DOMAINS` expose `custom_domains` in `/api/toolbay/public/config`; CLI URL builders resolve them automatically.

## 6. Scaffold, Deploy, Pull, Rename, Thumbnails & Sharing CLI

```bash
# Scaffold React (default), single-file HTML, or one of the 5 AI-first golden templates
toolbay init team-dashboard --name "Team Dashboard" --json
toolbay init quick-calc --template html --dir ./calc --json
toolbay init team-board --template spa-crud --json
toolbay init corp-ai --template ai-chat --json
toolbay init feishu-bot --template webhook-bot --json
toolbay init corp-mcphub --template mcp-hub --json
toolbay init ops-sync --template sync-dashboard --json

# Deploy (reads optional toolbay.json; explicit flags override it)
toolbay deploy ./dist --json
toolbay deploy ./dist --slug plugin-market --workspace zealwon --table-acl "submissions:append_only" \
  --kv-readonly true --proxy-allow "api.github.com/repos/*" --og-image ./og.png --thumbnail ./thumb.webp \
  --api-spec ./toolbay.api.json --json
toolbay deploy ./dist --slug wasm-studio --cross-origin-isolated true --no-thumbnail --json

# Pull un-injected source files (auto-unpacks ZIP bundles; refuses non-empty targets without --force)
toolbay pull team-dashboard --json
toolbay pull team-dashboard -o ./dashboard.html --force --json
toolbay pull plugin-market --version 2 -o ./plugin-src --json
toolbay pull plugin-market --zip -o ./plugin-market.zip --json

# List, inspect versions, rollback, rename (301 redirect from old slug), share, and manage thumbnails
toolbay ls --mine --workspace zealwon --json
toolbay versions team-dashboard --json
toolbay rollback team-dashboard 1 --json
toolbay rename old-slug new-slug --json
toolbay share team-dashboard --visibility private --passcode 8899 --json
toolbay share wasm-studio --cross-origin-isolated false --allow-index true --json
toolbay share voice-notes --allow-microphone true --json
toolbay share plugin-market --proxy-allow "api.github.com/repos/*" --json
toolbay share plugin-market --proxy-allow none --json
toolbay share team-dashboard --og-image ./cover.jpg --thumbnail ./card.webp --json
toolbay thumbnail set team-dashboard ./card.webp --version 2 --json
toolbay thumbnail capture team-dashboard --version 2 --wait 2500 --json
toolbay thumbnail rm team-dashboard --version 2 --json
```
