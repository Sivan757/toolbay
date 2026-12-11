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

- **Filtered & Paginated Table Queries** (`toolbay data query` / `GET /api/toolbay/tools/{slug}/data/tables/{table}`):
  - `where=<field:value>` (repeatable or comma-separated, e.g. `--where status:pending,paid:true`)
  - `q=<search>` (case-insensitive substring match across row JSON)
  - `sort=-created|created|-updated|updated`
  - `limit=<n>` and `offset=<n>` (response includes `total`)
- **Optimistic Locking** (`expected_updated` & `expect`):
  - Pass `--expected-updated <ts>` and/or `--expect '{"status":"pending"}'` to `toolbay data update` (or `PATCH .../data/tables/{table}/{id}` and semantic `update_row` actions).
  - Precondition or timestamp mismatches fail atomically with **HTTP `409 Conflict`** (`code: "conflict"`).

## 3. OpenAPI 3.1, REST Actions, Per-App MCP (`/mcp/{slug}`) & Global `/mcp`

- **OpenAPI 3.1 Spec**: `GET /api/apps/{slug}/openapi.json` (`toolbay api openapi <slug>`) dynamically compiles all declared actions into OpenAPI `3.1.0`.
- **REST Semantic Actions**: `GET /api/apps/{slug}/actions` and `POST /api/apps/{slug}/actions/{action}` (`toolbay api actions <slug>`, `toolbay api call <slug> <action> --params '{...}'`).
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

## 4. Signed Outbound Webhooks (`HMAC-SHA256`)

- **Events**: `row.created`, `row.updated`, `row.deleted`, `kv.updated`, `action.executed`, `feedback.created`, `*` (plus synchronous `webhook.test`; max 5 webhooks per tool; 50 recent delivery logs kept per tool).
- **SSRF Guard**: By default (`TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=false`), loopback, link-local, RFC1918, CGNAT, ULA targets, and `3xx` redirects are blocked.
- **CLI Management**:

```bash
toolbay webhook add team-lunch --url https://hooks.example.com/toolbay --events row.created,action.executed --description "Order alerts"
# Save the one-time whsec_... signing secret printed on creation!
toolbay webhook ls team-lunch
toolbay webhook test team-lunch <id>
toolbay webhook toggle team-lunch <id> --disable   # or --enable
toolbay webhook rm team-lunch <id>
```

- **Signature Verification**: Headers include `X-ToolBay-Event`, `X-ToolBay-Tool`, `X-ToolBay-Delivery`, `X-ToolBay-Timestamp` (Unix seconds), and `X-ToolBay-Signature: sha256=<hex>` over `"<timestamp>.<rawBody>"`:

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
