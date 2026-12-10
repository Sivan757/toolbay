---
name: toolbay
description: Build, publish, version, and manage single-HTML or static micro-apps and their online KV/table data on 兔贝 ToolBay using the toolbay CLI with OAuth2 login.
---

# 兔贝 ToolBay Skill

Build self-contained HTML or static frontend micro-apps, deploy them to **兔贝 ToolBay**, and persist online KV / structured table data with zero custom backend code.

## 1. Install CLI & Authenticate (OAuth2)

Install the CLI directly from this 兔贝 ToolBay instance (no manual token copy-pasting):

```bash
npm install -g https://toolbay.kapukapu.cn/downloads/toolbay-cli.tgz
```

Authenticate via browser OAuth2 (PKCE):

```bash
toolbay login --server https://toolbay.kapukapu.cn
```

- On desktop: opens `{server}/oauth/authorize` in the user's browser; ask the user to click **确认授权** (or sign in first if needed).
- In headless / SSH environments without a local browser, add `--device` (`toolbay login --server https://toolbay.kapukapu.cn --device`) and show the user the verification URL + one-time code.
- Check current login status anytime:

```bash
toolbay whoami --json
```

Install this skill file into local AI agent directories if needed:

```bash
toolbay skill install --agent all
```

## 2. Building Micro-Apps (`window.ToolBay` SDK & Sandbox Auto-Favicon)

Every HTML page served by 兔贝 ToolBay's isolated sandbox automatically injects `window.ToolBay` and strict CSP headers, as well as a default **auto-favicon** (`/_sdk/favicon.png` + `/favicon.ico` fallback, with `/_sdk/logo.png` also available for brand badges) when the HTML does not declare its own icon. Do **not** add `<script src="/_sdk/toolbay.js">` manually and do **not** invent backend APIs.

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

// Sandbox user auth (cookieless-safe identity for personalized or owner-bound flows)
const user = await ToolBay.auth.getUser(); // -> { id, email, name, ... } | null
if (!user) ToolBay.auth.login();           // or ToolBay.auth.login('/?tab=publish')
await ToolBay.auth.logout();

// Owner-bound immutable package / asset releases (.zip / .tar.gz / .tgz)
await ToolBay.blobs.upload('eslint-helper', '1.2.0', archiveFile);
const manifest = await ToolBay.blobs.versions('eslint-helper'); // public GET /_blobs/{slug}/{pkg}/versions.json
const packages = await ToolBay.blobs.list();
await ToolBay.blobs.remove('eslint-helper', '1.0.0');

// Safe cached GitHub repo metadata proxy (requires --proxy-allow opt-in, e.g. api.github.com/repos/*)
const repo = await ToolBay.proxy.githubRepo('owner', 'repo'); // GET /_proxy/github/repos/{owner}/{repo}
```

### Runtime Quotas, Lifecycle & Custom Domains

- **Account & Version Quotas**: By default each member may create up to **5** micro-apps, and each micro-app keeps up to the latest **3** immutable versions (older non-active versions are pruned automatically while the live `active_version` is always protected). Inspect your active quota anytime via `toolbay whoami --json` (admins have unlimited quotas).
- **Per-Tool Data Quotas**: Up to **2,000** rows across tables and **200** KV keys per tool (max 2 MiB JSON per entry/row); upload bundles support up to **10 MiB** HTML or **20 MiB** / **200 files** ZIP.
- **Rate Limits**: Sandbox writes `60/min`, custom `track` events `120/min`, `feedback` `10/min`, passcode `/_unlock` `10/min`.
- **Graceful Sunset Lifecycle (`ToolBay.info().lifecycle`)**:
  - `active`: normal operation.
  - `archived`: read-only mode (`readOnly: true`, data writes blocked). Sandbox automatically injects an isolated Shadow DOM top banner showing the creator's `notice`, optional `redirectUrl`, and a `backupUrl` (`GET /_data/{slug}/backup`) export link.
  - `sunsetting`: read-only grace period (default `7` days, configurable `1..30` days). Sandbox renders the Shadow DOM top banner with the `sunsetAt` countdown/deadline, migration `redirectUrl`, and `GET /_data/{slug}/backup` export. Deleting an active/un-sunsetted tool via `DELETE /api/toolbay/tools/{slug}` returns `409` (`requires_sunset: true`) unless sunsetting is complete or `?force=true` is used.
  - `offline`: sandbox serves a `410 Gone` notice page with optional `notice`, `redirectUrl`, and remix action (if `allow_remix` is `true`).
- **Opt-In Remix (`allow_remix`)**: `allow_remix` defaults to `false`. Creators can opt in via `toolbay share <slug> --allow-remix true` or `toolbay lifecycle <slug> --allow-remix true`, enabling others to fork the bundle into a new tool via `toolbay remix`.
- **Fine-Grained Data ACLs (`tableAcl` & `kvReadOnly`) & Zero-Version CI Updates**:
  - Per-table ACL modes: `read_write` (default), `append_only` (sandbox visitors can insert rows, e.g. community `submissions`, without modifying/deleting existing rows), and `read_only` (sandbox read-only; creator/CI manages rows via Management API / `toolbay data add|update|rm`).
  - `kv_readonly` (`--kv-readonly true`): freezes sandbox `ToolBay.kv` writes so public visitors can read catalogs/configs safely while creators or CI pipelines push zero-version updates via `toolbay kv set <slug> catalog @catalog.json --json` without redeploying HTML bundles.
- **Sandbox Auth, Versioned Blob Hosting & Safe GitHub Proxy**:
  - `ToolBay.auth` (`getUser()`, `login(redirectPath?)`, `logout()`): lets sandboxed apps authenticate ToolBay users safely without exposing Studio session cookies.
  - `ToolBay.blobs` (`upload`, `versions`, `list`, `remove`): hosts owner-bound immutable `.zip`, `.tar.gz`, and `.tgz` package releases with public manifests at `GET /_blobs/{slug}/{pkg}/versions.json` (per-file and per-tool limits configurable via `TOOLBAY_MAX_BLOB_BYTES` and `TOOLBAY_MAX_BLOB_TOTAL_BYTES`).
  - `ToolBay.proxy.githubRepo(owner, repo)` (`GET /_proxy/github/repos/{owner}/{repo}`): safe cached GitHub repository metadata proxy (server-side optional `TOOLBAY_GITHUB_TOKEN`). Disabled by default; creators opt in per app via `--proxy-allow "api.github.com/repos/*"` (or `--proxy-allow none` to clear).
- **Automatic SEO & Public Discovery**:
  - Public, passcode-free, `active` tools with `allow_index: true` (default) are automatically included in `/sitemap.xml` and the server-rendered `/explore` topic hub, with `/robots.txt` guiding crawlers.
  - Hosted HTML responses automatically inject missing `<meta name="description">`, `<link rel="canonical">`, Open Graph (`og:*`) + Twitter Card meta tags, `WebApplication` JSON-LD structured data, and custom or dynamic social share cards (`--og-image <file.png|jpg>` or auto-generated `/_sdk/og/<slug>.png`).
  - Private, passcode-protected, preview (`?_tb_preview=1`), pinned version (`/v/<n>/`), `sunsetting`, and `offline` pages automatically receive `noindex` isolation (`X-Robots-Tag: noindex, nofollow` and `<meta name="robots" content="noindex, nofollow">`). Creators can also opt out anytime via `--allow-index false`.
- **Custom Domains & Official Built-In Micro-Apps**: Instances configured with `TOOLBAY_CUSTOM_DOMAINS` expose `custom_domains` in `GET /api/toolbay/public/config` (`{ "<host>": "<slug>" }`). `toolbay` CLI (`deploy`, `ls`, `share`, `remix`) resolves custom domain URLs automatically. Official single-word micro-apps include:
  - `home`: pure-showcase official homepage (bound to `www.toolbay.kapukapu.cn` when custom domains are configured).
  - `lab`: all-in-one interactive capability showcase (`lab.app.<domain>`).
  - `terms` & `privacy`: hosted legal/terms and privacy policy micro-apps.

> Tip for Agents: When generating interactive tools, wire `ToolBay.track('<action>', { ...props })` on 2–3 key user actions (e.g. `submit`, `vote`, `one_click_import`) so creators can inspect multi-dimensional funnels via `toolbay stats <slug> --event <action> --group-by <keys>`. For community catalogs or marketplaces, pair `--kv-readonly true` (for CI-updated `catalog` KV via `toolbay kv set ... @catalog.json`) with `--table-acl submissions:append_only` (for visitor submissions).

### SEO Best Practices for Public Tools

- Always pass a concise, descriptive `--desc` (API `description`) when deploying public tools so search snippets, `/explore` cards, and Open Graph previews accurately summarize what the micro-app does.
- Keep a semantic `<h1>` and meaningful visible text in the initial HTML document rather than rendering an empty skeleton, so search crawlers and social link previews understand the page immediately.

## 3. CLI Command Reference

```bash
# Deploy a single HTML file or static directory (directories are zipped automatically)
toolbay deploy ./index.html --slug team-lunch --name "团队午餐拼单" --desc "多人在线午餐点单与 AA 统计工具" --category "团队协作" --allow-index true --json
toolbay deploy ./dist --slug plugin-market --table-acl "submissions:append_only" --kv-readonly true --proxy-allow "api.github.com/repos/*" --og-image ./og.png --json
toolbay deploy ./dist --slug weekly-report --changelog "v2 polish" --visibility public --passcode 8899 --allow-index false --json

# List tools, immutable versions, sharing, remix, proxy allowlist, custom OG image & search indexing permissions
toolbay ls --json
toolbay ls --mine --json
toolbay versions team-lunch --json
toolbay rollback team-lunch 1 --json
toolbay share team-lunch --visibility private --passcode 8899 --json
toolbay share team-lunch --visibility public --clear-passcode --readonly false --kv-readonly true --allow-remix true --allow-index true --json
toolbay share plugin-market --proxy-allow "api.github.com/repos/*" --json
toolbay share plugin-market --proxy-allow none --json
toolbay share team-lunch --og-image ./cover.jpg --json
toolbay share team-lunch --clear-og-image --json

# Graceful Sunset lifecycle (active | archived | sunsetting | offline), remix & delete
toolbay lifecycle team-lunch --status archived --notice "已归档为只读演示，可导出数据备份" --allow-remix true --json
toolbay lifecycle team-lunch --status sunsetting --days 7 --notice "将于 7 天后下线，请尽快导出数据或迁移" --redirect "https://example.com/new" --json
toolbay lifecycle team-lunch --status offline --notice "已下线" --redirect "https://example.com/new" --json
toolbay lifecycle team-lunch --status active --json
toolbay remix team-lunch --slug team-lunch-v2 --name "团队午餐 2.0" --visibility private --json
toolbay rm team-lunch --json              # returns 409 with sunset hint if delete guard triggers
toolbay rm team-lunch --force --json      # force immediate deletion

# Analytics (with optional event & group-by property breakdown) & user feedback management
toolbay stats team-lunch --days 7 --json
toolbay stats plugin-market --days 7 --event one_click_import --group-by plugin,mode --limit 50 --json
toolbay feedback team-lunch --status open --json
toolbay feedback team-lunch --version 2 --status all --json
toolbay feedback resolve team-lunch <id> --json
toolbay feedback reopen team-lunch <id> --json

# Table ACLs & online tool data CRUD (supports inline JSON or @file.json)
toolbay table acl plugin-market --json
toolbay table acl plugin-market submissions append_only --json
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --limit 100 --json
toolbay data add plugin-market plugins @row.json --json
toolbay data update plugin-market plugins <id> '{"status":"approved"}' [--replace] --json
toolbay data rm plugin-market plugins <id> --json
toolbay data export team-lunch orders --format csv -o orders.csv
toolbay kv get team-lunch notice
toolbay kv set team-lunch notice '{"text":"11:45 cutoff"}'
toolbay kv set plugin-market catalog @catalog.json --json

# Scoped Personal API Tokens (recommended for CI/CD)
toolbay token ls --json
toolbay token create --slug plugin-market --scope deploy,data:read --json
toolbay token revoke <id> --json

# Hosted immutable Blob releases (.zip / .tar.gz / .tgz)
toolbay blobs ls plugin-market --json
toolbay blobs rm plugin-market eslint-helper 1.0.0 --json

# Print SDK quick reference or install local skill
toolbay sdk
toolbay skill install --agent claude   # all | claude | cursor | codex | antigravity

# Admin system health, orphan storage GC & database backup (requires is_admin: true)
toolbay admin status --json                           # GET /api/toolbay/admin/system
toolbay admin gc [--min-age-minutes 60] --json        # POST /api/toolbay/admin/gc
toolbay admin backup [-o ./toolbay-backup.db] --json  # GET /api/toolbay/admin/backup

# Self-hosted Docker Compose stack orchestration (no login required)
toolbay stack up [--dir ./toolbay-stack] [--mode stack|standalone] [--port 6080] [--sandbox-port 6081] [--pb-port 8090] [--json]
toolbay stack init --dir ./toolbay-stack [--email admin@toolbay.local] [--password <pass>] [--force-env] [--dry-run] [--json]
toolbay stack up --toolbay-image registry.corp.local/toolbay:latest --pb-image registry.corp.local/pocketbase:latest
toolbay stack status --dir ./toolbay-stack --json
toolbay stack logs --dir ./toolbay-stack -f
toolbay stack stop|restart|upgrade|down --dir ./toolbay-stack [--volumes] [--no-pull] [--json]
```

## 4. Recommended Agent Workflow

1. Run `toolbay whoami --json`. If unauthenticated, run `toolbay login --server https://toolbay.kapukapu.cn` and instruct the user to approve the browser prompt (or pass `--device` if headless).
2. Create a clean self-contained HTML app (or static `dist/` bundle) using `window.ToolBay` for persistence, and wire `ToolBay.track(...)` on 2–3 key user actions (`submit`, `vote`, `export`, etc.).
3. Deploy with `toolbay deploy <path> --slug <kebab-case-slug> --name "<Title>" --json` (optionally add `--passcode <code>` or `--visibility private`).
4. Return the deployed `sandbox_url` directly to the user so they can open and share it immediately.

## 5. Agent 反馈闭环迭代流

When iterating on an existing tool based on user feedback:

1. Fetch unresolved feedback: `toolbay feedback <slug> --status open --json` (optionally `--version <n>`), and check usage with `toolbay stats <slug> --days 7 --json`.
2. Fix the issue or implement the requested improvement in the local HTML/static bundle.
3. Publish the updated version: `toolbay deploy <path> --slug <slug> --changelog "<fix summary>" --json`.
4. Mark addressed feedback items as resolved: `toolbay feedback resolve <slug> <id> --json`.

## 6. Graceful Sunset & Remix Workflow

- **Archive / Sunset before removing shared tools**:
  1. Freeze writes and surface a Shadow DOM backup banner: `toolbay lifecycle <slug> --status archived --notice "..." --allow-remix true --json` (or `--status sunsetting --days 7 --redirect "https://..."`).
  2. Users can inspect `ToolBay.info().lifecycle` and export full JSON backups from `GET /_data/{slug}/backup` (`ToolBay.info().lifecycle.backupUrl`).
  3. Take offline with a `410 Gone` page (`--status offline`) or delete once sunsetting completes (`toolbay rm <slug>`; `409` delete guard protects active tools unless `--force` is passed).
- **Remix an opt-in tool**:
  1. Creator enables remixing: `toolbay share <source-slug> --allow-remix true`.
  2. Fork to a new slug: `toolbay remix <source-slug> --slug <new-slug> --name "<Title>" --visibility private --json`.
