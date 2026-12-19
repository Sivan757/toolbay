# Declarative App APIs, Per-App MCP, OpenAPI 3.1 & Signed Webhooks (`api-mcp-webhooks`)

Read this guide when exposing an app as an AI-ready backend service (`toolbay.api.json`, OpenAPI 3.1, `/mcp/{slug}`), performing filtered queries / optimistic concurrency writes (`409 Conflict`), or subscribing to HMAC-signed outbound webhooks.

## 1. Declaring `toolbay.api.json`

Declare up to `128 KiB` of structured API actions via any of three channels:
1. **Inline in HTML**: `<script type="application/toolbay-api+json">{ ... }</script>` in `index.html`.
2. **Bundled in ZIP / folder deploy**: place `toolbay.api.json` at the bundle root.
3. **Explicit CLI / REST**: pass `--api-spec ./toolbay.api.json` to `toolbay deploy`, or manage live via `toolbay api spec set|get|rm <slug>`.

### Authoritative `toolbay.api.json` Schema

- Top-level fields: `version` (string, e.g. `"1"`), `title`, `description`, `actions` (**array** of action objects).
- Action fields (`actions[]`):
  - `name`: identifier (`^[a-z][a-z0-9_]{0,63}$`, unique)
  - `title`, `description`
  - `kind`: `list_rows` | `get_row` | `create_row` | `update_row` | `delete_row` | `get_kv` | `set_kv`
  - `table` (required for `*_row` kinds), `key` (optional fixed key for `*_kv` kinds), `id_param` (defaults to `"id"`)
  - `defaults` (object merged before caller params on create/update)
  - `fixed` (object forced after caller params — e.g. locking `status: "approved"` or `status: "in_progress"`)
  - `expect` (object precondition validated atomically before mutating in `update_row`/`delete_row` — mismatch returns `409 Conflict`)
  - `allow_expected_updated` (boolean; `expected_updated` timestamp lock on `update_row`)
  - `params` (array of `{ name, type, description?, required?, enum?, default? }` where `type` is `string | number | integer | boolean | object | array`) or standard JSON Schema `input_schema`

Example `toolbay.api.json`:

```json
{
  "version": "1",
  "title": "Team Lunch Orders API",
  "description": "Typed API for AI agents to inspect and approve lunch orders",
  "actions": [
    {
      "name": "list_pending_orders",
      "title": "List Pending Orders",
      "description": "Query lunch orders waiting for approval",
      "kind": "list_rows",
      "table": "orders",
      "fixed": { "status": "pending" },
      "params": [
        { "name": "q", "type": "string", "description": "Optional search keyword" },
        { "name": "limit", "type": "integer", "default": 50 }
      ]
    },
    {
      "name": "approve_order",
      "title": "Approve Order",
      "description": "Atomically approve a pending lunch order",
      "kind": "update_row",
      "table": "orders",
      "allow_expected_updated": true,
      "expect": { "status": "pending" },
      "fixed": { "status": "approved" },
      "params": [
        { "name": "id", "type": "string", "description": "Order row ID", "required": true },
        { "name": "reviewer", "type": "string", "description": "Reviewer name" }
      ]
    }
  ]
}
```

## 2. Query Filtering & Optimistic Concurrency Control

- **Filtered & Paginated Table Queries** (`toolbay data query` / `GET /api/v2/apps/{slug}/tables/{table}`, SQLite `json_extract` pushdown):
  - `where=<field:value>` (repeatable or comma-separated, e.g. `--where status:pending,paid:true`)
  - `q=<search>` (case-insensitive substring match across row JSON)
  - `sort=-created|created|-updated|updated`
  - `limit=<n>` and `offset=<n>` (response includes `total`)
- **Optimistic Locking** (`expected_updated` & `expect`):
  - Pass `--expected-updated <ts>` and/or `--expect '{"status":"pending"}'` to `toolbay data update` (or `PATCH .../data/tables/{table}/{id}` and semantic `update_row` actions).
  - Precondition or timestamp mismatches fail atomically with **HTTP `409 Conflict`** (`code: "conflict"`).

## 3. OpenAPI 3.1, REST Actions, Per-App MCP (`/mcp/{slug}`) & Global `/mcp`

- **OpenAPI 3.1 Spec**: `GET /api/v2/apps/{slug}/openapi.json` (`toolbay api openapi <slug>`) dynamically compiles all declared actions into OpenAPI `3.1.0`.
- **REST Semantic Actions**: `GET /api/v2/apps/{slug}/actions` and `POST /api/v2/apps/{slug}/actions/{action}` (`toolbay api actions <slug>`, `toolbay api call <slug> <action> --params '{...}'`).
- **Per-App MCP Endpoint (`/mcp/{slug}`)**: Dedicated Streamable HTTP MCP server at `POST /mcp/{slug}` projecting every `api_spec` action as a native MCP tool plus app-scoped fallback tools (`data_summary`, `query_table`, `add_row`, `update_row`, `delete_row`, `kv_get`, `kv_set`). Run `toolbay api mcp <slug>` to print ready-to-paste client JSON.
- **Upgraded Global `/mcp`**: Platform endpoint `POST /mcp` provides 12 tools (`toolbay_list_tools`, `toolbay_publish_html`, `toolbay_list_versions`, `toolbay_activate_version`, `toolbay_query_table`, `toolbay_add_row`, `toolbay_update_row`, `toolbay_delete_row`, `toolbay_kv_get`, `toolbay_kv_set`, `toolbay_call_app_action`, `toolbay_sdk_guide`), enforcing `actor.HasScope` and `AllowsSlug`.

```bash
toolbay api spec get team-lunch --json
toolbay api spec set team-lunch ./toolbay.api.json
toolbay api spec rm team-lunch
toolbay api openapi team-lunch --json
toolbay api actions team-lunch
toolbay api call team-lunch approve_order --params '{"id":"row_1","reviewer":"Alice"}'
toolbay api mcp team-lunch
```

## 4. Signed Outbound Webhooks (`generic_webhook` + `raw_event`)

- In v2.0, legacy per-tool `tb_webhooks` and `toolbay webhook` are physically removed and unified into reusable **Connections** (`generic_webhook`) + event-triggered **Notification Rules** (`toolbay notify`).
- Configure `--payload-mode raw_event` and `--hmac-secret <secret>` on a `generic_webhook` connection to receive raw domain event JSON (`{"id","event","tool","timestamp","data"}`) with `X-ToolBay-Event`, `X-ToolBay-Tool`, `X-ToolBay-Delivery`, `X-ToolBay-Timestamp`, and `X-ToolBay-Signature: sha256=<hex>` over `"<timestamp>.<rawBody>"`.
- **SSRF Guard**: By default (`TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=false`), loopback, link-local, RFC1918, CGNAT, ULA targets, and `3xx` redirects are blocked.

```bash
toolbay conn add --name "Orders Hook" --type generic_webhook --scope workspace --workspace <ws-id> \
                 --url https://hooks.example.com/toolbay --hmac-secret "<secret>" --payload-mode raw_event --json
toolbay notify add team-lunch --name "Order events" --conn <conn-id> \
                   --events row.created,action.executed --format text --title "Order event" --body "{{event.name}}" --json
```

- **Signature Verification**:

```js
import crypto from 'node:crypto';

export function verifyToolBayWebhook({ rawBody, timestamp, signatureHeader, secret }) {
  const expected =
    'sha256=' +
    crypto.createHmac('sha256', secret).update(`${timestamp}.${rawBody}`).digest('hex');
  const a = Buffer.from(expected, 'utf8');
  const b = Buffer.from(String(signatureHeader || ''), 'utf8');
  return a.length === b.length && crypto.timingSafeEqual(a, b);
}
```

## 5. Reusable Notification Channels (`conn`) & Cron / Event Notification Rules (`notify`)

Separate from platform login and low-level `tb_webhooks`, ToolBay provides reusable **Connections** (`user` / `workspace` / `platform` scopes) and per-app **Notification Rules** (`cron` with IANA timezone + `event` triggers) with AES-256-GCM encrypted credentials, SSRF protection, safe `{{...}}` placeholders, optional read-only KV/table `data_context`, synchronous test send, and delivery logs.

- **Connection Types**: `feishu_webhook` (Feishu custom group bot with optional HMAC signing secret, interactive cards, and `--mention-all`), `generic_webhook` (JSON + optional `X-ToolBay-Signature`), and reserved `feishu_app_bot`.
- **Safe Template Placeholders**: `{{app.slug}}`, `{{app.name}}`, `{{app.url}}`, `{{now.date}}`, `{{now.time}}`, `{{now.weekday}}`, `{{now.iso}}`, `{{tomorrow.date}}`, `{{tomorrow.weekday}}`, `{{trigger.type}}`, `{{trigger.event}}`, `{{kv.<key>}}`, `{{table.count}}`, `{{table.summary}}`.
- **Dynamic Table Filters (`data_context.table_summary.where` / `--table-where`)**: String values in `where` safely interpolate `{{now.date}}` and `{{tomorrow.date}}` in the rule's timezone (e.g. `--table orders --table-where 'day:{{tomorrow.date}}'`), while static non-placeholder filters remain untouched.
- **Optional Conditions (`--condition`)**: `always`, `kv_equals`, `kv_contains_today_weekday` (e.g. `{"kind":"kv_contains_today_weekday","key":"config","path":"days"}`), `kv_contains_tomorrow_weekday` (day-before reminder matching `nowInTZ.AddDate(0,0,1).Weekday()`, e.g. `{"kind":"kv_contains_tomorrow_weekday","key":"config","path":"days"}`), `row_count_gt`.

```bash
# 1. Create & verify a reusable Feishu group bot connection (alias: toolbay connections)
toolbay conn add --name "拼好饭通知群" --type feishu_webhook --scope workspace --workspace <ws-id> \
                 --url "https://open.feishu.cn/open-apis/bot/v2/hook/..." --secret "<optional-sign-secret>" --json
toolbay conn ls --scope workspace --workspace <ws-id> --json
toolbay conn test <conn-id> --json

# 2. Bind a day-before scheduled cron rule (5-field cron + IANA timezone) with dynamic tomorrow filter & condition
toolbay notify add meal --name "拼好饭提前一天预点提醒" --conn <conn-id> \
                   --cron "0 17 * * *" --tz Asia/Shanghai --format card \
                   --title "🍱 拼好饭预点提醒 · 明天 {{tomorrow.date}}（{{tomorrow.weekday}}）" \
                   --body "明天是点餐日，请提前点好明天的菜～\n当前已预点：{{table.count}} 人" \
                   --link "{{app.url}}" --link-text "去点明天的饭" \
                   --kv-keys config,defaults --table orders --table-where "day:{{tomorrow.date}}" --table-limit 10 \
                   --condition '{"kind":"kv_contains_tomorrow_weekday","key":"config","path":"days"}' --json

# 3. Or bind an event-driven rule
toolbay notify add meal --name "新反馈提醒" --conn <conn-id> \
                   --events feedback.created --format text \
                   --title "收到新反馈" --body "{{app.name}} 收到新反馈：{{app.url}}" --json

# 4. Test synchronously, inspect delivery logs, toggle, or remove
toolbay notify ls meal --json
toolbay notify test meal <rule-id> --json
toolbay notify logs meal --rule <rule-id> --limit 20 --json
toolbay notify toggle meal <rule-id> --disable --json
toolbay notify rm meal <rule-id> --json
```
