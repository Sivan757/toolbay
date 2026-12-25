---
name: toolbay
description: Build, scaffold, publish, version, and operate micro-apps, workspaces, KV/table data, REST/MCP APIs, request functions (/_fn), streaming proxies, durable workflows, and notifications on 兔贝 ToolBay via toolbay CLI.
metadata:
  bootstrap: "true"
  progressive_disclosure: "true"
---

# 兔贝 ToolBay Skill

Single Go binary + SQLite micro-app platform enforcing security boundaries, not framework restrictions. Bundled React/Vue/Svelte/Tailwind/Wasm in `./dist` run offline/intranet-safe under strict CSP.

## 1. Preflight

```bash
toolbay whoami --json
```

If missing, unauthenticated, `Unknown command`, or `"update_available": true`, read **`install-and-auth`** (`toolbay upgrade` updates CLI + skills).

## 2. AI Architecture Decision Tree

Default to the lightest layer (keep simple apps zero-backend):

| Layer | When to Use | Primitives | `--template` |
|---|---|---|---|
| **L0 UI/Wasm** | Tools, charts, browser Wasm | HTML or Vite+React (`base:'./'`) | `html`, `react` |
| **L1 Data/API** | Boards, forms, CRUD MCP | `ToolBay.kv`/`table`/`auth`/`blobs`, `toolbay.api.json` | `spa-crud` |
| **L2 Sync Job** | Periodic HTTP sync + alerts | `toolbay job` + `notify` | `sync-dashboard` |
| **L3 `/_fn`/Stream/MCP** | Secret proxy, LLM SSE, webhook HMAC, remote MCP hub | `/_fn`, `ctx.crypto`/`conn`/`proxyStream`, `kind:"script"`, `mcp_gateway` | `ai-chat`, `webhook-bot`, `mcp-hub` |
| **L4 Workflow** | Multi-hour sleep/approval (0 RAM) | `toolbay wf` (`step.run`/`sleep`/`waitForEvent`) | `sync-dashboard` |
| **Tier 2 External** | `stdio` MCPHub (`npx`/`uvx`), Playwright, Python, FFmpeg, WS | Host externally; bridge via `conn` (`upstream_mcp`/`llm_provider`/`external_http`) | `mcp-hub`, `ai-chat` |

- Use auto-injected `window.ToolBay` (`kv`, `table`, `fn`, `auth`, `blobs`, `proxy`, `pwa`, `track`, `feedback`); never add `<script src="/_sdk/toolbay.js">` or embed secrets.
- `toolbay.json` is optional (auto-syncs `functions`/`workflows` unless `--no-sync`; flags override):

```bash
toolbay deploy ./dist --slug <slug> --name "<Title>" --desc "<summary>" --json
```

Return `sandbox_url` to the user.

## 3. References (Load On Demand)

| Topic | Read When | URL (`toolbay skill show <topic>`) |
|---|---|---|
| `install-and-auth` | Install, OIDC/Feishu login, upgrade, tokens | https://toolbay.kapukapu.cn/skills/toolbay/references/install-and-auth.md |
| `sdk-and-app` | Stacks, templates, `toolbay.json`, `window.ToolBay`, Wasm, SEO | https://toolbay.kapukapu.cn/skills/toolbay/references/sdk-and-app.md |
| `functions` | `/_fn`, `ctx.*`/`proxyStream`/`conn`, `ToolBay.fn`, `kind:"script"`, `mcp_gateway`, `wf` | https://toolbay.kapukapu.cn/skills/toolbay/references/functions.md |
| `api-mcp-webhooks` | `toolbay.api.json`, OpenAPI 3.1, `/mcp/{slug}`, `conn`, `notify`, HMAC | https://toolbay.kapukapu.cn/skills/toolbay/references/api-mcp-webhooks.md |
| `jobs` | Scheduled QuickJS jobs, `strict`/`intranet` profiles, allowlists, `toolbay job` | https://toolbay.kapukapu.cn/skills/toolbay/references/jobs.md |
| `ops-lifecycle-stack` | Workspaces, `ws private-hosts`/`storage`, ACLs, sunset, `admin runtime-stats`, `stack` | https://toolbay.kapukapu.cn/skills/toolbay/references/ops-lifecycle-stack.md |

## 4. Truncation Guard

`toolbay skill show <topic>` ends with `[toolbay:skill] end of guide`. List: `toolbay skill list --json`; install: `toolbay skill install --agent all`.
