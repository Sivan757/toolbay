# toolbay-cli

Official zero-dependency CLI and Agent Skill installer for [ToolBay](https://github.com/Sivan757/toolbay) micro-app hosting, immutable versioning, workspace storage/RBAC, declarative APIs, MCP endpoints, and online KV/table data.

## Install

```bash
# From npm
npm install -g toolbay-cli

# Directly from any running ToolBay instance (intranet-safe)
npm install -g https://toolbay.kapukapu.cn/downloads/toolbay-cli.tgz
```

## Progressive Skill & Self-Upgrade

```bash
toolbay skill install --agent all      # installs lean SKILL.md + references/*.md
toolbay skill list --json              # list online/offline topic modules
toolbay skill show sdk-and-app         # fetch topic guide (ends with [toolbay:skill] end of guide)
toolbay upgrade                        # upgrade CLI + refresh local skills
toolbay whoami --json                  # includes cli_version, server_version, update_available
```

## Authenticate

```bash
toolbay login --server https://toolbay.kapukapu.cn
# Headless / SSH device flow:
toolbay login --server https://toolbay.kapukapu.cn --device
```

## Scaffold & Deploy Micro-Apps

ToolBay enforces security capability boundaries, not framework restrictions. Bundled React, Vue, Svelte, Tailwind CSS, icon/chart libraries, and WebAssembly built into `./dist` run offline/intranet-safe with zero external CDNs under default strict CSP.

```bash
# Scaffold React 19 + Vite + Tailwind + Lucide starter (default, includes src/toolbay.d.ts)
toolbay init team-dashboard --name "Team Dashboard"

# Scaffold single-file HTML starter or any of the 5 AI-first golden templates
toolbay init quick-calc --template html --dir ./calc
toolbay init team-board --template spa-crud
toolbay init corp-ai --template ai-chat
toolbay init feishu-bot --template webhook-bot
toolbay init corp-mcphub --template mcp-hub
toolbay init ops-sync --template sync-dashboard

# Deploy (reads optional toolbay.json including declarative functions/workflows unless --no-sync; CLI flags override)
toolbay deploy ./dist
toolbay deploy ./index.html --slug team-lunch --workspace zealwon --name "Team Lunch" --allow-index true
toolbay deploy ./dist --slug plugin-market --table-acl "submissions:append_only" --kv-readonly true \
  --proxy-allow "api.github.com/repos/*" --og-image ./og.png --thumbnail ./thumb.webp --api-spec ./toolbay.api.json
toolbay deploy ./dist --slug wasm-studio --cross-origin-isolated true --no-thumbnail
```

- Single-threaded Wasm works out of the box. Enable `--cross-origin-isolated true` only when an app needs `SharedArrayBuffer` / Wasm threads (emits COOP/COEP headers, which can restrict cross-origin iframe embedding and non-CORP external media).
- When deploying a directory bundle, any image over `300 KB` emits a non-blocking WebP optimization tip (`asset_tips` in `--json`). Target compressed WebP images `<= 150 KB`.
- Supported optional `toolbay.json` fields: `slug`, `name`, `desc`/`description`, `category`, `visibility`, `allow_cdn`, `allow_index`, `table_acl`, `kv_readonly`, `proxy_allow`, `cross_origin_isolated`, `allow_microphone`, `api_spec`, `functions`, `workflows`.

## Manage Apps, Versions, Thumbnails & Sharing

```bash
toolbay ls --json
toolbay ls --mine --workspace zealwon --json
toolbay pull team-dashboard                 # unpacks bundle into ./team-dashboard/
toolbay pull team-lunch -o ./meal.html --version 2 --force
toolbay pull team-dashboard --zip -o ./team-dashboard.zip
toolbay versions team-dashboard
toolbay rollback team-dashboard 1
toolbay rename old-slug new-slug            # 301 redirects old slug to new slug

toolbay share team-dashboard --visibility public --clear-passcode --readonly false --kv-readonly true \
  --allow-remix true --allow-index true --cross-origin-isolated false
toolbay share plugin-market --proxy-allow "api.github.com/repos/*"
toolbay share plugin-market --proxy-allow none
toolbay share team-dashboard --og-image ./cover.jpg --thumbnail ./card.webp
toolbay thumbnail capture team-dashboard --version 2 --wait 2500
toolbay thumbnail set team-dashboard ./card.webp --version 2
toolbay thumbnail rm team-dashboard --version 2

# Lifecycle, remix & delete
toolbay lifecycle team-lunch --status archived --notice "Read-only archive" --allow-remix true
toolbay lifecycle team-lunch --status sunsetting --days 7 --notice "Retiring in 7 days" --redirect "https://example.com/new"
toolbay lifecycle team-lunch --status offline --notice "Retired" --redirect "https://example.com/new"
toolbay lifecycle team-lunch --status active
toolbay remix team-lunch --slug team-lunch-v2 --name "Team Lunch v2" --visibility private --json
toolbay rm team-lunch                       # triggers 409 sunset guard unless sunsetting or --force
toolbay rm team-lunch --force
```

## Data, Analytics & Feedback Loop

```bash
toolbay table acl plugin-market --json
toolbay table acl plugin-market submissions append_only --json
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --where status:open,paid:false --q noodles --sort -created --limit 50 --offset 0 --json
toolbay data add plugin-market plugins @row.json --json
toolbay data update plugin-market plugins <id> '{"status":"approved"}' --expect '{"status":"pending"}' --expected-updated <ts> --json
toolbay data rm plugin-market plugins <id> --json
toolbay data export team-lunch orders --format csv -o orders.csv
toolbay kv get team-lunch notice
toolbay kv set plugin-market catalog @catalog.json --json

toolbay stats team-lunch --days 7
toolbay stats plugin-market --days 7 --event one_click_import --group-by plugin,mode --limit 50
toolbay feedback team-lunch --status open --json
toolbay feedback resolve team-lunch <id>
toolbay feedback reopen team-lunch <id>
```

## Declarative APIs, OpenAPI 3.1, MCP & Signed Outbound Events

```bash
toolbay api spec get team-lunch --json
toolbay api spec set team-lunch ./toolbay.api.json
toolbay api spec rm team-lunch
toolbay api openapi team-lunch --json
toolbay api actions team-lunch
toolbay api call team-lunch approve_order --params '{"id":"row_1"}'
toolbay api mcp team-lunch

# Reusable connections (feishu_webhook | generic_webhook | upstream_mcp | llm_provider | external_http)
toolbay conn ls --scope workspace --workspace <ws-id> --json
toolbay conn add --name "Alerts" --type feishu_webhook --scope workspace --workspace <ws-id> \
  --url "https://open.feishu.cn/open-apis/bot/v2/hook/..." --secret "<optional-sign-secret>" --json
toolbay conn add --name "Orders Hook" --type generic_webhook --scope workspace --workspace <ws-id> \
  --url https://hooks.example.com/toolbay --hmac-secret "<secret>" --payload-mode raw_event --json
toolbay conn add --name corp-llm --type llm_provider --scope workspace --workspace <ws-id> \
  --url https://api.openai.com/v1 --api-key "<sk-...>" --model gpt-4o-mini --protocol openai_compatible --json
toolbay conn add --name corp-mcp --type upstream_mcp --scope workspace --workspace <ws-id> \
  --url https://mcp.corp.example.com/mcp --auth-type bearer --bearer-token "<tok>" --json
toolbay conn add --name corp-erp --type external_http --scope workspace --workspace <ws-id> \
  --url https://erp.corp.example.com/api --auth-type header --auth-header-name X-API-Key --auth-header-value "<key>" --json
toolbay conn test <conn-id> --json
toolbay conn toggle <conn-id> --disable --json
toolbay conn rm <conn-id> --json

# Scheduled cron & event notification rules + delivery logs
toolbay notify ls meal --json
toolbay notify add meal --name "Daily Reminder" --conn <conn-id> \
  --cron "0 17 * * *" --tz Asia/Shanghai --format card \
  --title "Reminder for {{tomorrow.date}} ({{tomorrow.weekday}})" \
  --body "Current sign-ups: {{table.count}}" \
  --link "{{app.url}}" --link-text "Open App" \
  --kv-keys config,defaults --table orders --table-where "day:{{tomorrow.date}}" --table-limit 10 \
  --condition '{"kind":"kv_contains_tomorrow_weekday","key":"config","path":"days"}' --json
toolbay notify add team-lunch --name "Order events" --conn <conn-id> \
  --events row.created,action.executed --format text --title "Order event" --body "{{trigger.event}}" --json
toolbay notify test meal <rule-id> --json
toolbay notify logs meal --rule <rule-id> --limit 20 --json
toolbay notify toggle meal <rule-id> --disable --json
toolbay notify rm meal <rule-id> --json

# Sandboxed scheduled JS jobs (Wazero + QuickJS WebAssembly, hard memory & time caps)
toolbay job ls meal --json
toolbay job add meal --name "Sync Lunch Orders" --cron "0 15 * * 0,1,3" --tz Asia/Shanghai \
  --script ./sync_lunch.js --allow-host zealwon.example.com --secret "zealwon_code=<secret>" --json
toolbay job run meal <job-id> --dry-run --json
toolbay job logs meal <job-id> --limit 20 --json
toolbay job update meal <job-id> --allow-host zealwon.example.com --del-secret old_key --json
toolbay job toggle meal <job-id> --disable --json
toolbay job rm meal <job-id> --json

# Request functions (/_fn/{slug}/*) with ctx.crypto, ctx.conn(name) & zero-copy ctx.proxyStream
toolbay fn caps corp-ai --json
toolbay fn ls corp-ai --json
toolbay fn add corp-ai --name chat --route /chat --methods POST --auth visitor \
  --script ./functions/chat.js --timeout 15 --memory 32 --rpm 30 --json
toolbay fn test corp-ai <fn-id> --method POST --data '{"messages":[{"role":"user","content":"hi"}]}' --dry-run --json
toolbay fn logs corp-ai [fn-id] --status error --limit 50 --json
toolbay fn update corp-ai <fn-id> --debug-logs true --del-secret old_key --json
toolbay fn toggle corp-ai <fn-id> --disable --json
toolbay fn rm corp-ai <fn-id> --json

# Durable SQLite workflows (step.run / step.sleep / step.waitForEvent, 0 idle RAM)
toolbay wf caps ops-sync --json
toolbay wf ls ops-sync --json
toolbay wf add ops-sync --name approval --script ./workflows/approval.js --timeout 30 --json
toolbay wf run ops-sync <wf-id> --input '{"order_id":"ord_1"}' --json
toolbay wf runs ops-sync <wf-id> [run-id] --limit 30 --json
toolbay wf signal ops-sync --event approve:ord_1 --payload '{"approved":true}' --json
toolbay wf cancel ops-sync <wf-id> <run-id> --json
toolbay wf toggle ops-sync <wf-id> --disable --json
toolbay wf rm ops-sync <wf-id> --json
```

## Workspaces, Storage, Quotas, Tokens, Blobs & Admin

```bash
toolbay ws ls [--all] --json
toolbay ws create --slug zealwon --name "Zealwon Team" --json
toolbay ws show zealwon --json
toolbay ws storage zealwon --json
toolbay ws update zealwon --name "Zealwon Core" --desc "Internal tools" --json
toolbay ws quota zealwon --max-tools 20 --max-versions 10 --max-blob-bytes 52428800 --json
toolbay ws private-hosts get zealwon --json
toolbay ws private-hosts set zealwon --hosts git.corp.local,jira.corp.local --json
toolbay ws rm zealwon --json
toolbay ws members zealwon --json
toolbay ws member add zealwon --email bob@example.com --role developer --json
toolbay ws member role zealwon <user-id> --role admin --json
toolbay ws member rm zealwon <user-id> --json

toolbay token ls --json
toolbay token ls --all --json   # 平台管理员查看全站用户令牌
toolbay token create --name "ci-market" --slug plugin-market --scope deploy,data:read --json
toolbay token revoke <id> --json

toolbay blobs ls plugin-market --json
toolbay blobs rm plugin-market eslint-helper 1.0.0 --json

toolbay admin status --json
toolbay admin runtime-stats --hours 24 --json
toolbay admin gc --min-age-minutes 60 --json
toolbay admin backup -o ./toolbay-backup.db --json
toolbay admin oidc ls --json
toolbay admin oidc test <provider-id> --json
toolbay admin oidc rm <provider-id> --json
```

## Self-Hosted Docker Stack (`toolbay stack`)

```bash
toolbay stack up --dir ./toolbay-stack
toolbay stack init --dir ./toolbay-stack --port 6080 --sandbox-port 6081 --pb-port 8090
toolbay stack up --dir ./toolbay-standalone --mode standalone
toolbay stack up --dir ./toolbay-stack \
  --toolbay-image registry.corp.local/toolbay:latest \
  --pb-image registry.corp.local/pocketbase:latest
toolbay stack status --dir ./toolbay-stack --json
toolbay stack logs --dir ./toolbay-stack -f
toolbay stack stop|restart|upgrade|down --dir ./toolbay-stack [--volumes] [--no-pull] [--json]
```

## `window.ToolBay` SDK Reference

Run `toolbay sdk` to print the quick reference matching the bundled runtime:

- `ToolBay.info()` — `{ slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview, apiBase, fnBase, blobsBase, proxyBase, proxyAllow, pwa, lifecycle }`
- `ToolBay.fn` — `call(route, opts?)`, `stream(route, opts?)` (`/_fn/{slug}{route}` JSON/text & SSE/Streamable HTTP helpers)
- `ToolBay.kv` — `get(key)`, `set(key, value)`, `del(key)`, `list()`
- `ToolBay.table(name)` — `list(limit?)`, `add(obj)`, `update(id, patch)`, `remove(id)`, `clear()`, `exportUrl('csv'|'json')`
- `ToolBay.track(event, props?)` — record interaction events with structured properties
- `ToolBay.feedback({ kind, rating, content, contact })` — submit versioned user feedback
- `ToolBay.auth` — `getUser(opts?)`, `prompt(opts?)`, `login(opts?)`, `dismissPrompt()`, `onChange(cb)`, `logout()`
- `ToolBay.blobs` — `upload(file, { packageId, version, changelog?, description? })`, `versions(packageId)`, `list()`, `remove(packageId, version)`
- `ToolBay.proxy.githubRepo(owner, repo, subPath?)` — cached GitHub metadata proxy (`--proxy-allow`)
- `ToolBay.pwa` — `isStandalone()`, `canInstall()`, `promptInstall()`, `onInstallable(cb)`
