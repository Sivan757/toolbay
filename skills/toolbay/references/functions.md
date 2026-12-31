# Request Functions (`/_fn`), Streaming Proxy, Script MCP & Durable Workflows (`functions`)

Load this guide when building server-side request functions (`/_fn`), zero-copy LLM/MCP streaming (`ctx.proxyStream`), host-managed secret connectors (`ctx.conn`), programmable `kind: "script"` MCP actions, remote Streamable HTTP `mcp_gateway` hubs, or SQLite-durable workflows (`toolbay wf`).

## 1. Request Functions (`/_fn`) & Security Model

Each request function executes in a brand-new, prewarmed **Wazero + QuickJS WebAssembly** instance (~15–20ms warm startup) in a dedicated realtime pool physically isolated from background jobs/workflows:

- **Sandbox Routes (`:6081`)**:
  - Path mode: `/_fn/{slug}/{route...}`
  - Wildcard / custom-domain host mode: `/_fn/{route...}` (always pinned to the host's `slug`; never cross-app)
  - Matching: exact `/path` first, then longest prefix wildcard `/prefix/*` (wildcard suffix exposed in `ctx.req.params["*"]`). Routes must start with `/` and be `<= 128` chars. Offline tools reject `/_fn/*`.
- **HTTP Methods**: non-empty subset of `GET`, `POST`, `PUT`, `PATCH`, `DELETE` (default `["POST"]`).
- **Auth Modes (`auth_mode`, default `visitor`)**:
  - `public`: no ToolBay auth (for external inbound webhooks verified via `ctx.crypto` HMAC).
  - `visitor`: requires valid `tb_vauth_<slug>` sandbox visitor cookie (populates `ctx.req.visitor`).
  - `workspace`: requires ToolBay Bearer JWT or API token belonging to the tool's workspace (populates `ctx.req.actor`).
  - `token`: requires `Authorization: Bearer tb_...` or `X-ToolBay-API-Key: tb_...` with tool access + `data:read` (GET/HEAD) or `data:write`/`deploy` (mutating). Sandbox embed `X-ToolBay-Token` is never accepted as an API token.
- **Profile Limits & RBAC (`TOOLBAY_RUNTIME_PROFILE`)**:
  - `strict` (default): Platform Admin + workspace `owner`/`admin`; `10` functions/tool, `8` concurrent, `15s` default / `30s` max timeout, `32 MiB` memory, `32 KiB` script, `60` default / `600` max RPM, `10` `allowed_hosts`, `20` secrets, `25` HTTP calls.
  - `intranet`: Platform Admin + workspace `owner`/`admin`/`developer`; `30` functions/tool, `16` concurrent, `60s` max timeout, `64 MiB` memory, `64 KiB` script.
- **Async Batched Logs**: Error, slow, or `debug_logs: true` invocations flush every `5s` in a single SQLite batch (bounded `200` rows/tool) so high-QPS traffic never causes SQLite write-lock contention. Status enum: `ok | error | timeout | oom | streamed`.

## 2. Sandbox `ctx.*` Primitives

All `jobs` primitives (`ctx.kv`, `ctx.table`, `ctx.secret`, `ctx.http`, `ctx.log`, `ctx.time`, `ctx.sleep`) plus:

```js
// 1. Incoming request metadata (read-only, host-verified identity)
ctx.req.method        // 'GET' | 'POST' | ...
ctx.req.path          // matched path
ctx.req.params        // { '*': 'tail/path' } for /prefix/*
ctx.req.query         // Record<string, string>
ctx.req.headers       // lowercased header map
ctx.req.text          // raw UTF-8 body string
ctx.req.json()        // parsed JSON body or null
ctx.req.bodyBytes     // body length in bytes
ctx.req.visitor       // { id, name, handle, avatar } | null (auth_mode: visitor)
ctx.req.actor         // { id, email, name, role, token_name } | null (workspace/token)

// Return HTTP response object:
return { status: 200, headers: { 'X-Custom': '1' }, json: { ok: true } };
// or { status: 200, text: 'plain text' } / { status: 200, body: '...' }

// 2. Cryptographic helpers (Webhook HMAC verification & IDs)
ctx.crypto.sha256(str)                     // lowercase hex
ctx.crypto.hmacSha256(secret, data)        // lowercase hex
ctx.crypto.hmacSha1(secret, data)          // lowercase hex
ctx.crypto.timingSafeEqual(a, b)           // constant-time boolean
ctx.crypto.randomUUID()                    // RFC 4122 UUID v4
ctx.crypto.base64Encode(str)
ctx.crypto.base64Decode(b64)

// 3. Host-managed encrypted connections (zero raw secrets exposed to QuickJS)
// Resolution order: workspace -> platform -> personal-workspace owner (never cross-workspace).
// Enforces relative-path origin pinning under base_url/endpoint_url; script headers cannot override AuthHeaders.
const llm = ctx.conn('corp-llm');
// Safe metadata: llm.name, llm.provider_type, llm.base_url, llm.endpoint_url, llm.default_model, llm.protocol
const resp = llm.request('/models', { method: 'GET' });
// Binary multipart upload (up to 2 MiB, e.g. ASR /audio/transcriptions; max timeout 25s):
// const tr = asr.post('/audio/transcriptions', {
//   timeoutMs: 25000,
//   multipart: [
//     { name: 'model', value: asr.default_model || 'qwen-asr' },
//     { name: 'file', filename: 'clip.m4a', contentType: 'audio/mp4', dataBase64: audioB64 },
//   ],
// });
return llm.proxyStream('/chat/completions', {
  method: 'POST',
  json: { model: llm.default_model || 'gpt-4o-mini', stream: true, messages },
  idleTimeoutMs: 60000,
});

// 4. Direct two-stage zero-copy streaming (Wasm instance is destroyed BEFORE Go streams bytes)
// Target URL must match allowed_hosts + SSRF + workspace_grants ∩ platform_pool.
// Go bypasses gzip buffering, emits X-Accel-Buffering: no, and extends write deadline up to 300s.
return ctx.proxyStream({
  url: 'https://api.example.com/v1/stream',
  method: 'POST',
  headers: { Authorization: 'Bearer ' + ctx.secret('api_key') },
  json: { prompt: 'hello', stream: true },
  timeoutMs: 300000,
  idleTimeoutMs: 60000,
  mode: 'sse', // 'sse' | 'streamable_http' | 'raw'
});
```

> Dry-run testing (`POST /functions/{id}/test` / `toolbay fn test`) never leaks raw auth headers: `result.stream_directive` contains redacted metadata only (`{ url, method, mode, header_names, timeout_ms, idle_timeout_ms }`).

## 3. Frontend SDK (`window.ToolBay.fn`)

`ToolBay.info().fnBase` returns the same-origin `/_fn/{slug}` prefix.

```js
// Standard JSON or text request
const status = await ToolBay.fn.call('/gateway/status', {
  method: 'GET',
  query: { verbose: '1' },
});

// Streaming SSE / Streamable HTTP consumption
const handle = await ToolBay.fn.stream('/chat', {
  method: 'POST',
  json: { messages },
  onEvent(ev) {
    // ev = { event, data, id }
    if (ev.data && ev.data !== '[DONE]') console.log(ev.data);
  },
  onChunk(chunk) { /* raw text chunk */ },
  onDone() { /* stream closed */ },
});
// Alternatively iterate async generator without callbacks:
// for await (const ev of handle.events()) { ... }
// Or collect entire text: const full = await handle.text();
```

## 4. Programmable MCP (`kind: "script"`) & Remote `mcphub` (`mcp_gateway`)

Extend `toolbay.api.json` with `kind: "script"` actions (exposed in OpenAPI 3.1 with `x-toolbay-kind: "script"` & `x-toolbay-read-only`, `/api/v2/apps/{slug}/actions/{action}`, and `/mcp/{slug}`):

```json
{
  "version": "1",
  "title": "Remote MCP Hub",
  "mcp_gateway": {
    "enabled": true,
    "list_function": "optional-fn-name",
    "call_function": "optional-fn-name",
    "upstreams": [
      {
        "name": "jira",
        "connection": "corp-jira-mcp",
        "prefix": "jira_",
        "allow_tools": ["search_issues", "get_issue"],
        "deny_tools": [],
        "enabled": true
      }
    ]
  },
  "actions": [
    {
      "name": "summarize_tickets",
      "title": "Summarize Tickets",
      "description": "Call upstream API via script function",
      "kind": "script",
      "function": "gateway",
      "read_only": true,
      "params": [{ "name": "project", "type": "string", "required": true }]
    }
  ]
}
```

- `kind: "script"` requires either `function` (tool function name/ID) **or** inline `script` (max `32 KiB`), never both; optional `read_only` (default `false`; `true` checks `data:read`, `false` checks `data:write`), `allowed_hosts`, `timeout_seconds`, `memory_limit_mb`.
- **Boundary rule for `mcphub`**: Remote **Streamable HTTP MCP** servers and OpenAPI aggregation run natively inside ToolBay via `mcp_gateway` + `upstream_mcp` connections. Local **`stdio` MCP** servers (`npx`/`uvx` subprocesses) run externally (Tier 2) and connect into ToolBay through an `upstream_mcp` connection.

## 5. Durable Workflows (`toolbay wf`)

SQLite-journaled multi-step workflows survive binary restarts and consume **0 idle RAM** while sleeping or waiting for external approval signals:

```js
// Inside a workflow script (plus standard ctx.* APIs):
const order = step.run('prepare', () => {
  return ctx.table('orders').add({ status: 'pending', created_at: ctx.time.nowISO() });
});

// Persists wake_at in SQLite and immediately destroys the Wasm instance
step.sleep('wait_1h', 60 * 60 * 1000);

// Suspends until toolbay wf signal / POST /workflows/signal matches event_key (returns payload or null on timeout)
const decision = step.waitForEvent('approval', 'approve:' + order.id, 24 * 60 * 60 * 1000);

return step.run('finalize', () => {
  const next = decision && decision.approved ? 'approved' : 'expired';
  ctx.table('orders').update(order.id, { status: next });
  return { order_id: order.id, status: next };
});
```

- **Run `status`**: `pending | running | sleeping | waiting_event | succeeded | failed | cancelled`.
- **Step `kind`**: `run | sleep | wait_event`; **Step `status`**: `running | sleeping | waiting_event | succeeded | failed | timed_out`.
- **Limits**: `strict`: `5` workflows/tool, `2` concurrent; `intranet`: `20` workflows/tool, `4` concurrent; max `50` steps/run, max `30` sleep days.

## 6. Declarative `toolbay.json` Sync & CLI Commands

Declare `functions[]` and/or `workflows[]` in `toolbay.json` (using `script_file` or inline `script`; never store secrets in `toolbay.json`). `toolbay deploy` automatically creates/updates them unless `--no-sync` is passed:

```json
{
  "slug": "ai-assistant",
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
      "name": "approval-flow",
      "script_file": "./workflows/approval.js",
      "timeout_seconds": 30
    }
  ]
}
```

```bash
# Request functions (toolbay fn | functions)
toolbay fn caps <slug> --json
toolbay fn ls <slug> --json
toolbay fn add <slug> --name chat --route /chat --methods POST --auth visitor \
  --script ./functions/chat.js --allow-host api.example.com --secret "api_key=..." \
  --timeout 15 --memory 32 --rpm 60 --json
toolbay fn update <slug> <fn-id> --script ./functions/chat.js --del-secret old_key --debug-logs true --json
toolbay fn toggle <slug> <fn-id> --disable --json
toolbay fn test <slug> <fn-id> --method POST --path /chat --query debug=1 --header "X-Test: 1" \
  --data '{"messages":[{"role":"user","content":"hi"}]}' --dry-run --json
toolbay fn logs <slug> [fn-id] --status error --limit 50 --json
toolbay fn rm <slug> <fn-id> --json

# Durable workflows (toolbay wf | workflows)
toolbay wf caps <slug> --json
toolbay wf ls <slug> --json
toolbay wf add <slug> --name approval --script ./workflows/approval.js --timeout 30 --json
toolbay wf update <slug> <wf-id> --script ./workflows/approval.js --json
toolbay wf toggle <slug> <wf-id> --disable --json
toolbay wf run <slug> <wf-id> --input '{"order_id":"ord_1"}' --json
toolbay wf runs <slug> <wf-id> [run-id] --limit 30 --json
toolbay wf cancel <slug> <wf-id> <run-id> --json
toolbay wf signal <slug> --event approve:ord_1 --payload '{"approved":true}' [--run <run-id>] --json
toolbay wf rm <slug> <wf-id> --json
```
