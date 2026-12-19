# toolbay-cli

Official zero-dependency CLI & Agent Skill installer for [ToolBay](https://github.com/Sivan757/toolbay) micro-app hosting, immutable versioning, and online KV/table data management.

## Install

From npm (once published):

```bash
npm install -g toolbay-cli
```

Or directly from any running ToolBay instance (works in air-gapped intranets):

```bash
npm install -g https://toolbay.kapukapu.cn/downloads/toolbay-cli.tgz
```

## Progressive Skill & Self-Upgrade

```bash
toolbay skill install --agent all      # installs lean SKILL.md + progressive references/*.md
toolbay skill list --json              # list online/offline topic modules
toolbay skill show api-mcp-webhooks    # fetch live topic guide (ends with [toolbay:skill] end of guide)
toolbay upgrade                        # upgrade CLI + refresh local skills from your server
toolbay whoami --json                  # includes cli_version, server_version, update_available
```

## Self-Hosted Docker Stack (`toolbay stack`)

Bootstrap and manage a local or intranet Docker Compose deployment (no login required):

```bash
# 1-command stack startup (PocketBase shared auth + ToolBay Studio/Sandbox)
toolbay stack up --dir ./toolbay-stack

# Generate .env + docker-compose.yml only (offline / review before starting)
toolbay stack init --dir ./toolbay-stack --port 6080 --sandbox-port 6081 --pb-port 8090

# Standalone ToolBay-only mode (uses built-in PocketBase users)
toolbay stack up --dir ./toolbay-standalone --mode standalone

# Intranet / private registry mirrors
toolbay stack up --dir ./toolbay-stack \
  --toolbay-image registry.corp.local/toolbay:latest \
  --pb-image registry.corp.local/pocketbase:latest

# Day-2 operations
toolbay stack status --dir ./toolbay-stack --json
toolbay stack logs --dir ./toolbay-stack -f
toolbay stack stop --dir ./toolbay-stack
toolbay stack restart --dir ./toolbay-stack
toolbay stack upgrade --dir ./toolbay-stack
toolbay stack down --dir ./toolbay-stack [--volumes]
```

Options: `--mode stack|standalone`, `--port <6080>`, `--sandbox-port <6081>`, `--pb-port <8090>`, `--email <admin@toolbay.local>`, `--password <pass>`, `--toolbay-image <img>`, `--pb-image <img>`, `--force-env`, `--no-pull`, `--volumes`, `-f|--follow`, `--dry-run`, `--json`.

## OAuth2 Login

```bash
toolbay login --server https://toolbay.kapukapu.cn
# Headless / SSH fallback:
toolbay login --server https://toolbay.kapukapu.cn --device
```

## Deploy & Manage Micro-Apps

```bash
# Deploy (optionally target a workspace or configure passcode, ACLs, proxy allowlist, OG image, cached card thumbnail, search indexing, or declarative API spec)
toolbay deploy ./index.html --slug team-lunch --workspace zealwon --name "团队午餐拼单" --allow-index true
toolbay deploy ./dist --slug plugin-market --table-acl "submissions:append_only" --kv-readonly true --proxy-allow "api.github.com/repos/*" --og-image ./og.png --thumbnail ./thumb.webp --api-spec ./toolbay.api.json
toolbay deploy ./dist --slug weekly-report --visibility private --passcode 8899 --allow-index false --no-thumbnail

# List, pull raw source, inspect versions, rollback, and configure sharing, remix, proxy allowlist, OG card, cached thumbnails & search indexing opt-in
toolbay ls --json
toolbay ls --workspace zealwon --json
toolbay pull team-lunch                 # saves clean un-injected index.html or unpacks bundle into ./team-lunch/
toolbay pull team-lunch -o ./meal.html --version 2 --force
toolbay pull team-lunch --zip -o ./team-lunch.zip
toolbay versions team-lunch
toolbay rollback team-lunch 1
toolbay share team-lunch --visibility public --clear-passcode --readonly false --kv-readonly true --allow-remix true --allow-index true
toolbay share plugin-market --proxy-allow "api.github.com/repos/*"
toolbay share plugin-market --proxy-allow none
toolbay share team-lunch --og-image ./cover.jpg
toolbay share team-lunch --clear-og-image
toolbay share team-lunch --thumbnail ./card.webp
toolbay share team-lunch --clear-thumbnail
toolbay thumbnail capture team-lunch        # capture live screenshot via local Chrome and cache per active/target version
toolbay thumbnail set team-lunch ./card.png --version 2
toolbay thumbnail rm team-lunch

# Graceful Sunset lifecycle, Remix & Delete
toolbay lifecycle team-lunch --status archived --notice "已归档只读，欢迎导出备份" --allow-remix true
toolbay lifecycle team-lunch --status sunsetting --days 7 --notice "将于 7 天后下线" --redirect "https://example.com/new"
toolbay lifecycle team-lunch --status offline --notice "已停止服务" --redirect "https://example.com/new"
toolbay lifecycle team-lunch --status active
toolbay remix team-lunch --slug team-lunch-v2 --name "团队午餐 2.0" --visibility private --json
toolbay rm team-lunch                  # triggers 409 sunset guard if active; suggests sunsetting or --force
toolbay rm team-lunch --force          # immediate deletion

# Analytics (with optional event/group-by breakdown) & feedback loop
toolbay stats team-lunch --days 7
toolbay stats plugin-market --days 7 --event one_click_import --group-by plugin,mode --limit 50
toolbay feedback team-lunch --status open --json
toolbay feedback resolve team-lunch <id>
toolbay feedback reopen team-lunch <id>

# Table ACLs, filtered table queries, optimistic locking CRUD (@file.json supported) & Agent skill
toolbay table acl plugin-market --json
toolbay table acl plugin-market submissions append_only --json
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --where status:open,paid:false --q noodles --sort -created --limit 50 --offset 0 --json
toolbay data add plugin-market plugins @row.json --json
toolbay data update plugin-market plugins <id> '{"status":"approved"}' [--replace] [--expect '{"status":"pending"}'] [--expected-updated <ts>] --json
toolbay data rm plugin-market plugins <id> --json
toolbay kv set plugin-market catalog @catalog.json --json
toolbay sdk
toolbay skill install --agent all

# Declarative App APIs, OpenAPI 3.1, semantic Actions & Per-App MCP (/mcp/{slug})
toolbay api spec get team-lunch --json
toolbay api spec set team-lunch ./toolbay.api.json
toolbay api spec rm team-lunch
toolbay api openapi team-lunch --json
toolbay api actions team-lunch
toolbay api call team-lunch approve_order --params '{"id":"row_1"}'
toolbay api mcp team-lunch

# Signed Raw-Event Webhooks (unified into Connections + Notify Rules)
toolbay conn add --name "Order alerts" --type generic_webhook --scope workspace --workspace <ws-id> \
                 --url https://hooks.example.com/toolbay --hmac-secret "<secret>" --payload-mode raw_event --json
toolbay notify add team-lunch --name "Order events" --conn <conn-id> \
                   --events row.created,action.executed --format text --title "Order event" --body "{{event.name}}" --json

# Explicit Workspaces & Team RBAC (owner | admin | developer | viewer)
toolbay ws ls --json                                      # alias: toolbay workspaces
toolbay ws create --slug zealwon --name "Zealwon Team" --json
toolbay ws members zealwon --json
toolbay ws member add zealwon --email bob@example.com --role developer --json
toolbay ws member role zealwon <user-id> --role admin --json
toolbay ws member rm zealwon <user-id> --json

# Reusable Notification Channels (Connections: user | workspace | platform)
toolbay conn ls --scope workspace --workspace <ws-id> --json   # alias: toolbay connections
toolbay conn add --name "拼好饭通知群" --type feishu_webhook --scope workspace --workspace <ws-id> \
                 --url "https://open.feishu.cn/open-apis/bot/v2/hook/..." --secret "<optional-sign-secret>" --json
toolbay conn test <conn-id> --json
toolbay conn rm <conn-id> --json

# Scheduled Cron & Event Notification Rules + Delivery Logs
# Supports {{now.date}}/{{now.weekday}}/{{tomorrow.date}}/{{tomorrow.weekday}}, --table-where date placeholders,
# and --condition kinds: always | kv_equals | kv_contains_today_weekday | kv_contains_tomorrow_weekday | row_count_gt
toolbay notify ls meal --json
toolbay notify add meal --name "拼好饭提前一天预点提醒" --conn <conn-id> \
                   --cron "0 17 * * *" --tz Asia/Shanghai --format card \
                   --title "🍱 拼好饭预点提醒 · 明天 {{tomorrow.date}}（{{tomorrow.weekday}}）" \
                   --body "明天是点餐日，请提前点好明天的菜～\n当前已预点：{{table.count}} 人" \
                   --link "{{app.url}}" --link-text "去点明天的饭" \
                   --kv-keys config,defaults --table orders --table-where "day:{{tomorrow.date}}" --table-limit 10 \
                   --condition '{"kind":"kv_contains_tomorrow_weekday","key":"config","path":"days"}' --json
toolbay notify test meal <rule-id> --json
toolbay notify logs meal --rule <rule-id> --limit 20 --json
toolbay notify toggle meal <rule-id> --disable --json
toolbay notify rm meal <rule-id> --json

# Scoped Personal API Tokens for CI/CD
toolbay token ls --json
toolbay token create --name "ci-market" --slug plugin-market --scope deploy,data:read --json
toolbay token revoke <id> --json

# Hosted immutable Blob releases (.zip / .tar.gz / .tgz)
toolbay blobs ls plugin-market --json
toolbay blobs rm plugin-market eslint-helper 1.0.0 --json

# Admin system health, storage GC, SQLite backup & OIDC providers (admin role required)
toolbay admin status --json
toolbay admin gc --min-age-minutes 60 --json
toolbay admin backup -o ./toolbay-backup.db --json
toolbay admin oidc ls --json
toolbay admin oidc test <provider-id> --json
```

## `window.ToolBay` Key SDK Additions

- `ToolBay.info()` — returns `{ slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview, apiBase, lifecycle }`, where `lifecycle` is `{ status, sunsetAt, notice, redirectUrl, allowRemix, backupUrl }`.
- Graceful Sunset & Backup: during `archived` / `sunsetting`, the sandbox enforces read-only mode, automatically renders a Shadow DOM top banner with notice / migration `redirectUrl` / export button, and exposes `GET /_data/{slug}/backup` (`ToolBay.info().lifecycle.backupUrl`). During `offline`, the sandbox serves a `410 Gone` notice page.
- Custom Domains: `custom_domains` from `/api/toolbay/public/config` (configured via `TOOLBAY_CUSTOM_DOMAINS`) is automatically honored by `toolbay ls`, `deploy`, `share`, and `remix`.
- `ToolBay.track(event, props?)` — record 2–3 key interaction events with optional structured dimension properties (e.g. `ToolBay.track('one_click_import', { plugin, mode })`) for multi-dimensional `toolbay stats --group-by` funnels.
- `await ToolBay.feedback({ kind, rating, content, contact })` — submit versioned user feedback viewable via `toolbay feedback`.
- `ToolBay.auth` (`getUser()`, `login(redirectPath?)`, `logout()`) — sandbox-aware user identity helpers (`await ToolBay.auth.getUser()` returns `{ id, name, handle, avatar }` or `null`, with profile avatars synced from Platform OIDC / Feishu OAuth2 login) without exposing Studio cookies to third-party scripts.
- `ToolBay.blobs` (`upload(packageId, version, file)`, `versions(packageId)`, `list()`, `remove(packageId, version)`) — owner-bound immutable `.zip` / `.tar.gz` / `.tgz` package release hosting with public `GET /_blobs/{slug}/{pkg}/versions.json` manifests and CLI inspection (`toolbay blobs ls|rm`).
- `await ToolBay.proxy.githubRepo(owner, repo)` — safe cached GitHub repository metadata proxy (`GET /_proxy/github/repos/{owner}/{repo}`) gated by per-app `proxy_allow` allowlists (`--proxy-allow api.github.com/repos/*` or `--proxy-allow none`).
- `ToolBay.pwa` (`isStandalone()`, `canInstall()`, `promptInstall()`, `onInstallable(cb)`) — built-in PWA installability helpers paired with auto-generated micro-app `manifest.webmanifest` and versioned `sw.js` offline caching.

## Agent 反馈闭环迭代流

```bash
toolbay feedback <slug> --status open --json   # 1. 拉取待处理反馈
# ... 修改本地 HTML / 静态构建产物 ...
toolbay deploy ./dist --slug <slug> --changelog "fix feedback" --json  # 2. 发布新版本
toolbay feedback resolve <slug> <id> --json    # 3. 标记反馈已解决
```
