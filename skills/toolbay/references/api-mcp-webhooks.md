# Declarative App APIs, OpenAPI 3.1, Per-App MCP & Notifications (`api-mcp-webhooks`)

Load this guide when exposing an app as an AI-ready backend (`toolbay.api.json`, OpenAPI 3.1, `/mcp/{slug}`), performing filtered table queries or optimistic concurrency updates (`409 Conflict`), creating reusable connections (`conn`), configuring scheduled/event notification rules (`notify`), or delivering HMAC-signed outbound events via `generic_webhook`.

## 1. Declaring `toolbay.api.json`

Declare up to `128 KiB` of typed API actions through any of three channels:
1. Inline in HTML: `<script type="application/toolbay-api+json">{ ... }</script>`.
2. Bundled at the root of a static directory or ZIP: `toolbay.api.json`.
3. CLI / REST: `--api-spec ./toolbay.api.json` on `toolbay deploy` (or `"api_spec"` in `toolbay.json`), or live via `toolbay api spec set|get|rm <slug>`.

### Schema

- Top-level: `version` (string, e.g. `"1"`), `title`, `description`, `actions` (**array**).
- Each item in `actions[]`:
  - `name`: `^[a-z][a-z0-9_]{0,63}$` (unique)
  - `title`, `description`
  - `kind`: `list_rows` | `get_row` | `create_row` | `update_row` | `delete_row` | `get_kv` | `set_kv` | `script`
  - For `kind: "script"`: `function` (tool function name/ID) **or** inline `script` (max `32 KiB`, mutually exclusive), plus optional `read_only` (default `false`; `true` checks `data:read`, `false` checks `data:write`), `allowed_hosts`, `timeout_seconds`, `memory_limit_mb`
  - Optional top-level `mcp_gateway`: `{ enabled, list_function?, call_function?, upstreams: [{ name, connection, prefix?, allow_tools?, deny_tools?, enabled? }] }` for remote Streamable HTTP MCP aggregation (see **`functions`** reference for full examples)
  - `table` (required for `*_row`), `key` (optional fixed key for `*_kv`), `id_param` (default `"id"`)
  - `defaults`: merged before caller params on create/update
  - `fixed`: enforced after caller params (e.g. locking `status: "approved"`)
  - `expect`: atomic precondition checked before `update_row`/`delete_row` (mismatch returns `409 Conflict`)
  - `allow_expected_updated`: boolean enabling `expected_updated` timestamp locking on `update_row`
  - `params`: array of `{ name, type, description?, required?, enum?, default? }` (`type`: `string | number | integer | boolean | object | array`) or JSON Schema `input_schema`

```json
{
  "version": "1",
  "title": "Team Lunch Orders API",
  "description": "Typed API for inspecting and approving lunch orders",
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

## 2. Filtered Queries & Optimistic Concurrency

- **Table Query (`GET /api/v2/apps/{slug}/tables/{table}` / `toolbay data query`)**:
  - `--where <field:value>` (repeatable or comma-separated, e.g. `--where status:pending,paid:true`)
  - `--q <search>` (case-insensitive substring match across row JSON)
  - `--sort -created|created|-updated|updated`
  - `--limit <n>` and `--offset <n>` (response includes `total`)
- **Optimistic Locking**:
  - Pass `--expected-updated <ts>` and/or `--expect '{"status":"pending"}'` to `toolbay data update` (or `PATCH /api/v2/apps/{slug}/tables/{table}/{id}` and `update_row` actions).
  - Precondition or timestamp mismatches fail atomically with **HTTP `409 Conflict`** (`code: "conflict"`).

## 3. OpenAPI 3.1, REST Actions, Per-App MCP (`/mcp/{slug}`) & Global `/mcp`

- **OpenAPI 3.1**: `GET /api/v2/apps/{slug}/openapi.json` (`toolbay api openapi <slug>`). `kind: "script"` actions are emitted under `/api/v2/apps/{slug}/actions/{action}` with `x-toolbay-kind: "script"` and `x-toolbay-read-only`.
- **Semantic REST Actions**: `GET /api/v2/apps/{slug}/actions` and `POST /api/v2/apps/{slug}/actions/{action}`.
- **Per-App MCP (`POST /mcp/{slug}`)**: Streamable HTTP MCP server exposing every declared action (including `kind: "script"`), aggregated `mcp_gateway` upstream tools when enabled, plus app-scoped fallback tools (`data_summary`, `query_table`, `add_row`, `update_row`, `delete_row`, `kv_get`, `kv_set`). Run `toolbay api mcp <slug>` for ready-to-paste client JSON.
- **Global MCP (`POST /mcp`)**: Exposes `toolbay_list_tools`, `toolbay_publish_html`, `toolbay_list_versions`, `toolbay_activate_version`, `toolbay_query_table`, `toolbay_add_row`, `toolbay_update_row`, `toolbay_delete_row`, `toolbay_kv_get`, `toolbay_kv_set`, `toolbay_call_app_action`, and `toolbay_sdk_guide`, enforcing token scopes and slug allowlists.

```bash
toolbay api spec get team-lunch --json
toolbay api spec set team-lunch ./toolbay.api.json
toolbay api spec rm team-lunch
toolbay api openapi team-lunch --json
toolbay api actions team-lunch
toolbay api call team-lunch approve_order --params '{"id":"row_1","reviewer":"Alice"}'
toolbay api mcp team-lunch
```

## 4. Reusable Connections (`conn`) & Notification Rules (`notify`)

Connections (`user` | `workspace` | `platform` scopes) store AES-256-GCM encrypted destination credentials and enforce SSRF protection (loopback, link-local, RFC1918, CGNAT, ULA, and `3xx` redirects are blocked unless `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=true`). Rules bind a connection to either a 5-field IANA `cron` schedule or domain `events`.

- **Provider Types (`--type`)**:
  - **Notifications / Webhooks**: `feishu_webhook` (interactive cards, sign secret, `--mention-all`), `generic_webhook` (JSON delivery with `--payload-mode rendered|raw_event` and optional `--hmac-secret`), and reserved `feishu_app_bot`.
  - **Runtime External Connectors (`ctx.conn(name)` / `mcp_gateway`)**:
    - `upstream_mcp`: remote Streamable HTTP MCP or external Tier-2 `stdio` MCPHub bridge (`endpoint_url`, `auth_type: none|bearer|header`, `bearer_token`, `auth_header_name`/`auth_header_value`, `headers`).
    - `llm_provider`: enterprise LLM gateway (`base_url`, `api_key`, `default_model`, `protocol: openai_compatible|anthropic`, `headers`).
    - `external_http`: internal/external REST backend (`base_url`, `auth_type: none|bearer|header|basic`, `bearer_token`, `auth_header_name`/`auth_header_value`, `username`/`password`, `headers`).
  - All secret fields are encrypted via AES-256-GCM (`secretbox`) and never returned to the frontend, CLI, or QuickJS sandbox — only masked `config_preview` metadata is exposed. Workspace/user connections enforce `workspace_grants ∩ platform_pool`; platform connections enforce `platform_pool` + hard-blocked metadata/loopback targets.
- **Template Placeholders**: `{{app.slug}}`, `{{app.name}}`, `{{app.url}}`, `{{now.date}}`, `{{now.time}}`, `{{now.weekday}}`, `{{now.iso}}`, `{{tomorrow.date}}`, `{{tomorrow.weekday}}`, `{{trigger.type}}`, `{{trigger.event}}`, `{{kv.<key>}}`, `{{table.count}}`, `{{table.summary}}`.
- **Dynamic Table Filters (`--table-where`)**: Interpolate `{{now.date}}` and `{{tomorrow.date}}` in the rule's timezone (e.g. `--table orders --table-where "day:{{tomorrow.date}}"`).
- **Conditions (`--condition`)**: `always`, `kv_equals`, `kv_contains_today_weekday`, `kv_contains_tomorrow_weekday`, `row_count_gt`.

```bash
# Runtime external connectors for ctx.conn(name) & mcp_gateway (secrets stay in Go host)
toolbay conn add --name corp-llm --type llm_provider --scope workspace --workspace <ws-id> \
  --url https://api.openai.com/v1 --api-key "<sk-...>" --model gpt-4o-mini --protocol openai_compatible --json
toolbay conn add --name corp-mcp --type upstream_mcp --scope workspace --workspace <ws-id> \
  --url https://mcp.corp.example.com/mcp --auth-type bearer --bearer-token "<tok>" --json
toolbay conn add --name corp-erp --type external_http --scope workspace --workspace <ws-id> \
  --url https://erp.corp.example.com/api --auth-type header --auth-header-name X-API-Key --auth-header-value "<key>" --json

# Feishu group bot connection + scheduled card reminder
toolbay conn add --name "Ops Alerts" --type feishu_webhook --scope workspace --workspace <ws-id> \
  --url "https://open.feishu.cn/open-apis/bot/v2/hook/..." --secret "<optional-sign-secret>" --json
toolbay conn test <conn-id> --json

toolbay notify add meal --name "Daily Order Reminder" --conn <conn-id> \
  --cron "0 17 * * *" --tz Asia/Shanghai --format card \
  --title "Order reminder for {{tomorrow.date}} ({{tomorrow.weekday}})" \
  --body "Current sign-ups: {{table.count}}" \
  --link "{{app.url}}" --link-text "Open App" \
  --kv-keys config,defaults --table orders --table-where "day:{{tomorrow.date}}" --table-limit 10 \
  --condition '{"kind":"kv_contains_tomorrow_weekday","key":"config","path":"days"}' --json

# Event-driven notification rule + logs
toolbay notify add meal --name "New Feedback" --conn <conn-id> \
  --events feedback.created --format text \
  --title "New feedback" --body "{{app.name}}: {{app.url}}" --json
toolbay notify ls meal --json
toolbay notify test meal <rule-id> --json
toolbay notify logs meal --rule <rule-id> --limit 20 --json
toolbay notify toggle meal <rule-id> --disable --json
toolbay notify rm meal <rule-id> --json
```

## 5. HMAC-Signed Outbound Events (`generic_webhook` + `raw_event`)

To deliver raw domain event JSON (`{"id","event","tool","timestamp","data"}`) with HMAC signatures, create a `generic_webhook` connection using `--payload-mode raw_event` and `--hmac-secret <secret>`, then attach an event rule with `toolbay notify add`.

Outbound requests include `X-ToolBay-Event`, `X-ToolBay-Tool`, `X-ToolBay-Delivery`, `X-ToolBay-Timestamp`, and `X-ToolBay-Signature: sha256=<hex>` computed over `"<timestamp>.<rawBody>"`:

```bash
toolbay conn add --name "Orders Hook" --type generic_webhook --scope workspace --workspace <ws-id> \
  --url https://hooks.example.com/toolbay --hmac-secret "<secret>" --payload-mode raw_event --json
toolbay notify add team-lunch --name "Order events" --conn <conn-id> \
  --events row.created,action.executed --format text --title "Order event" --body "{{trigger.event}}" --json
```

```js
import crypto from 'node:crypto';

export function verifySignature({ rawBody, timestamp, signatureHeader, secret }) {
  const expected =
    'sha256=' +
    crypto.createHmac('sha256', secret).update(`${timestamp}.${rawBody}`).digest('hex');
  const a = Buffer.from(expected, 'utf8');
  const b = Buffer.from(String(signatureHeader || ''), 'utf8');
  return a.length === b.length && crypto.timingSafeEqual(a, b);
}
```
