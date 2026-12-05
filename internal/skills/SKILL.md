---
name: toolbay
description: Build, publish, version, and manage single-HTML or static micro-apps and their online KV/table data on ToolBay using the toolbay CLI with OAuth2 login.
---

# ToolBay Skill

Build self-contained HTML or static frontend micro-apps, deploy them to ToolBay, and persist online KV / structured table data with zero custom backend code.

## 1. Install CLI & Authenticate (OAuth2)

Install the CLI directly from this ToolBay instance (no manual token copy-pasting):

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

## 2. Building Micro-Apps (`window.ToolBay` SDK)

Every HTML page served by ToolBay's isolated sandbox automatically injects `window.ToolBay` and strict CSP headers. Do **not** add `<script src="/_sdk/toolbay.js">` manually and do **not** invent backend APIs.

Rules for generated micro-apps:
1. Prefer a single self-contained `index.html` (inline CSS + vanilla JS) or a pre-built static folder (`dist/`) with `index.html`.
2. Avoid external CDN dependencies unless explicitly requested (`--allow-cdn`), so tools work reliably in enterprise intranets.
3. Never store sensitive credentials, personal IDs, or payment secrets in hosted micro-apps (ToolBay is an indie platform for learning & idea prototyping; violations are taken down immediately).
4. Use `window.ToolBay` for all persistence:

```js
// Inspect runtime context
const info = ToolBay.info(); // { slug, toolName, version, readOnly, preview, apiBase }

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

// Direct CSV / JSON download URL
const csvUrl = orders.exportUrl('csv'); // or 'json'

// Custom analytics events (wire 2-3 key user actions such as 'submit', 'vote', 'export')
ToolBay.track('submit');
ToolBay.track('export');

// Built-in user feedback submission (optional in-app trigger; sandbox also provides feedback widget)
await ToolBay.feedback({
  kind: 'idea',      // 'bug' | 'idea' | 'praise' | 'other'
  rating: 5,         // 0-5 (optional)
  content: '导出 CSV 按钮很顺手，希望能支持筛选日期',
  contact: 'alice@example.com', // optional
});
```

### Runtime Quotas & Limits

- **Account & Version Quotas**: By default each member may create up to **5** micro-apps, and each micro-app keeps up to the latest **3** immutable versions (older non-active versions are pruned automatically while the live `active_version` is always protected). Inspect your active quota anytime via `toolbay whoami --json` (admins have unlimited quotas).
- **Per-Tool Data Quotas**: Up to **2,000** rows across tables and **200** KV keys per tool (max 2 MiB JSON per entry/row); upload bundles support up to **10 MiB** HTML or **20 MiB** / **200 files** ZIP.
- **Rate Limits**: Sandbox writes `60/min`, custom `track` events `120/min`, `feedback` `10/min`, passcode `/_unlock` `10/min`.

> Tip for Agents: When generating interactive tools, wire `ToolBay.track('<action>')` on 2–3 key user actions (e.g. `submit`, `vote`, `export`) so creators can inspect usage funnels via `toolbay stats <slug>`.

## 3. CLI Command Reference

```bash
# Deploy a single HTML file or static directory (directories are zipped automatically)
toolbay deploy ./index.html --slug team-lunch --name "团队午餐拼单" --category "团队协作" --json
toolbay deploy ./dist --slug weekly-report --changelog "v2 polish" --visibility public --passcode 8899 --json

# List tools, immutable versions & sharing settings
toolbay ls --json
toolbay ls --mine --json
toolbay versions team-lunch --json
toolbay rollback team-lunch 1 --json
toolbay share team-lunch --visibility private --passcode 8899 --json
toolbay share team-lunch --visibility public --clear-passcode --readonly false --json

# Analytics & user feedback management
toolbay stats team-lunch --days 7 --json
toolbay feedback team-lunch --status open --json
toolbay feedback team-lunch --version 2 --status all --json
toolbay feedback resolve team-lunch <id> --json
toolbay feedback reopen team-lunch <id> --json

# Inspect & export online tool data
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --limit 100 --json
toolbay data export team-lunch orders --format csv -o orders.csv
toolbay kv get team-lunch notice
toolbay kv set team-lunch notice '{"text":"11:45 cutoff"}'

# Print SDK quick reference or install local skill
toolbay sdk
toolbay skill install --agent claude   # all | claude | cursor | codex | antigravity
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
