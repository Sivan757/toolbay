# Sandbox SDK (`window.ToolBay`), Quotas, SEO & Deployment (`sdk-and-app`)

Read this guide when authoring or modifying micro-app HTML/JS, inspecting limits/quotas, configuring sharing/SEO metadata, or rolling back versions.

## 1. Sandbox Runtime & `window.ToolBay` SDK

Every HTML page served by 兔贝 ToolBay's isolated sandbox automatically injects `window.ToolBay`, strict CSP headers, and a default **auto-favicon** (`/_sdk/favicon.png` + `/favicon.ico` fallback, with `/_sdk/logo.png` also available for brand badges) when the HTML does not declare its own icon. Do **not** add `<script src="/_sdk/toolbay.js">` manually and do **not** invent backend APIs.

Rules for generated micro-apps:
1. Prefer a single self-contained `index.html` (inline CSS + vanilla JS) or a pre-built static folder (`dist/`) with `index.html`.
2. Avoid external CDN dependencies unless explicitly requested (`--allow-cdn`), so tools work reliably in enterprise intranets.
3. Never store sensitive credentials, personal IDs, or payment secrets in hosted micro-apps (兔贝 ToolBay is an indie platform for learning & idea prototyping; violations are taken down immediately).
4. Use `window.ToolBay` for all persistence:

```js
// Inspect runtime context (includes ACL & lifecycle metadata)
const info = ToolBay.info();
// {
//   slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview, apiBase,
//   lifecycle: { status, sunsetAt, notice, redirectUrl, allowRemix, backupUrl }
// }

// Key-value storage (namespaced to this tool)
await ToolBay.kv.set('settings', { cutoff: '11:45', note: 'Extra cilantro?' });
const settings = await ToolBay.kv.get('settings');
const allKV = await ToolBay.kv.list();
await ToolBay.kv.del('settings');

// Structured table CRUD (tables are auto-created on first write)
const orders = ToolBay.table('orders');
const created = await orders.add({ name: 'Alice', item: 'Noodles', price: 32 });
const rows = await orders.list(100); // -> [{ id, table_name, data, created, updated }]
await orders.update(created.id, { paid: true });
await orders.remove(created.id);

// Direct CSV / JSON download URL & full backup export (KV + all tables)
const csvUrl = orders.exportUrl('csv'); // or 'json'
const backupUrl = info.lifecycle?.backupUrl; // GET /_data/{slug}/backup

// Custom analytics events (wire 2-3 key user actions with optional props for --group-by funnels)
ToolBay.track('submit');
ToolBay.track('one_click_import', { plugin: 'eslint', mode: 'auto' });

// Built-in user feedback submission (optional in-app trigger; sandbox also provides feedback widget)
await ToolBay.feedback({
  kind: 'idea',      // 'bug' | 'idea' | 'praise' | 'other'
  rating: 5,         // 0-5 (optional)
  content: '导出 CSV 按钮很顺手，希望能支持筛选日期',
  contact: 'alice@example.com', // optional
});

// Sandbox user auth (cookieless-safe identity; includes OIDC/Feishu-synced avatar, never leaks Studio cookies or emails)
const user = await ToolBay.auth.getUser(); // -> { id, name, handle, avatar } | null
if (!user) ToolBay.auth.login();           // or ToolBay.auth.login('/?tab=publish')
await ToolBay.auth.logout();

// Owner-bound immutable package / asset releases (.zip / .tar.gz / .tgz)
await ToolBay.blobs.upload('eslint-helper', '1.2.0', archiveFile);
const manifest = await ToolBay.blobs.versions('eslint-helper'); // public GET /_blobs/{slug}/{pkg}/versions.json
const packages = await ToolBay.blobs.list();
await ToolBay.blobs.remove('eslint-helper', '1.0.0');

// Safe cached GitHub repo metadata proxy (requires --proxy-allow opt-in, e.g. api.github.com/repos/*)
const repo = await ToolBay.proxy.githubRepo('owner', 'repo'); // GET /_proxy/github/repos/{owner}/{repo}

// Built-in PWA support (auto-generated manifest.webmanifest + sw.js + install prompt helper)
const isInstalled = ToolBay.pwa.isStandalone();
if (ToolBay.pwa.canInstall()) {
  const { outcome } = await ToolBay.pwa.promptInstall(); // 'accepted' | 'dismissed' | 'unavailable'
}
const off = ToolBay.pwa.onInstallable((ready) => { /* toggle custom install button */ });
```

> Tip: For community catalogs or marketplaces, pair `--kv-readonly true` (for CI-updated `catalog` KV via `toolbay kv set ... @catalog.json`) with `--table-acl submissions:append_only` (for visitor submissions).

## 2. Quotas, Rate Limits & Built-In Domains

- **Account & Version Quotas**: By default each member may create up to **5** micro-apps, keeping up to **3** immutable versions per app (older non-active versions are pruned while `active_version` is protected). Check active quotas via `toolbay whoami --json` (admins have unlimited quotas).
- **Per-Tool Data Quotas**: Up to **2,000** rows across tables and **200** KV keys per tool (max 2 MiB JSON per entry/row); upload bundles support up to **10 MiB** HTML or **20 MiB** / **200 files** ZIP.
- **Rate Limits**: Sandbox writes `60/min`, custom `track` events `120/min`, `feedback` `10/min`, passcode `/_unlock` `10/min`.
- **Blob Hosting Quotas**: Owner-bound `.zip`/`.tar.gz`/`.tgz` releases (`<= 500` files, `<= 60 MiB` unpacked), default `15 MiB` per archive / `200 MiB` per tool (configurable via `TOOLBAY_MAX_BLOB_BYTES` and `TOOLBAY_MAX_BLOB_TOTAL_BYTES`).
- **Custom Domains & Built-In Official Apps**: Instances with `TOOLBAY_CUSTOM_DOMAINS` expose `custom_domains` in `GET /api/toolbay/public/config`. CLI URL builders resolve custom domain URLs automatically. Official single-word apps include:
  - `home`: official showcase homepage (`www.toolbay.kapukapu.cn` when configured).
  - `lab`: interactive capability showcase (`lab.app.<domain>`).
  - `terms` & `privacy`: hosted legal/terms and privacy policy micro-apps.

## 3. Automatic SEO, Discovery & Cached Card Thumbnails

- Public, passcode-free, `active` tools with `allow_index: true` (default) appear in `/sitemap.xml` and server-rendered `/explore`, with `/robots.txt` guiding crawlers.
- Hosted HTML automatically injects missing `<meta name="description">`, `<link rel="canonical">`, Open Graph (`og:*`) + Twitter Card tags, `WebApplication` JSON-LD, and custom or dynamic share cards (`--og-image <file.png|jpg>` or `/_sdk/og/<slug>.png`).
- **Cached Gallery Card Thumbnails**: Studio gallery cards render cached versioned images (`PNG`/`JPEG`/`WebP`, ≤ 2 MiB, `immutable` cached via CAS tag) or crisp static placeholders with an on-demand live preview toggle instead of running N background iframes. `toolbay deploy` automatically captures a screenshot when local Chrome/Chromium is available (pass `--no-thumbnail` to skip or `--thumbnail <file>` to upload explicitly), and `toolbay thumbnail set|capture|rm` manages thumbnails per active or specific version.
- Private, passcode-protected, preview (`?_tb_preview=1`), pinned version (`/v/<n>/`), `sunsetting`, and `offline` pages automatically emit `noindex` isolation (`X-Robots-Tag: noindex, nofollow` + meta robots). Creators can opt out via `--allow-index false`.
- **SEO Best Practices**: Always provide a concise `--desc`, keep a semantic `<h1>`, and include meaningful visible text in initial HTML rather than an empty skeleton.

## 4. Deploy, Pull Source, Versions, Thumbnails & Sharing CLI

```bash
# Deploy single HTML or static directory (optionally target an explicit workspace via --workspace)
toolbay deploy ./index.html --slug team-lunch --workspace zealwon --name "团队午餐拼单" --desc "多人在线午餐点单与 AA 统计工具" --category "团队协作" --allow-index true --json
toolbay deploy ./dist --slug plugin-market --table-acl "submissions:append_only" --kv-readonly true --proxy-allow "api.github.com/repos/*" --og-image ./og.png --thumbnail ./thumb.webp --api-spec ./toolbay.api.json --json
toolbay deploy ./dist --slug weekly-report --changelog "v2 polish" --visibility public --passcode 8899 --allow-index false --no-thumbnail --json

# Pull raw un-injected source files from any managed app (auto-unpacks multi-file bundles; refuses overwriting non-empty targets unless --force)
toolbay pull team-lunch --json
toolbay pull team-lunch -o ./team-lunch.html --force --json
toolbay pull plugin-market --version 2 -o ./plugin-src --json
toolbay pull plugin-market --zip -o ./plugin-market.zip --json

# List tools (optionally filtered by --workspace), immutable versions, rollback, thumbnails & sharing options
toolbay ls --json
toolbay ls --mine --workspace zealwon --json
toolbay versions team-lunch --json
toolbay rollback team-lunch 1 --json
toolbay share team-lunch --visibility private --passcode 8899 --json
toolbay share team-lunch --visibility public --clear-passcode --readonly false --kv-readonly true --allow-remix true --allow-index true --json
toolbay share plugin-market --proxy-allow "api.github.com/repos/*" --json
toolbay share plugin-market --proxy-allow none --json
toolbay share team-lunch --og-image ./cover.jpg --json
toolbay share team-lunch --clear-og-image --json
toolbay share team-lunch --thumbnail ./card.webp --json
toolbay share team-lunch --clear-thumbnail --json
toolbay thumbnail capture team-lunch --json
toolbay thumbnail set team-lunch ./card.png --version 2 --json
toolbay thumbnail rm team-lunch --json
```
