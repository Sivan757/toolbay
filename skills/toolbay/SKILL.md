---
name: toolbay
description: Build, publish, version, and operate micro-apps, data tables, APIs/MCP, functions, workflows, and notifications on 兔贝 ToolBay via toolbay CLI.
metadata:
  bootstrap: "true"
  progressive_disclosure: "true"
---

# 兔贝 ToolBay Skill

Single Go binary + SQLite micro-app platform enforcing security boundaries, not framework restrictions.

## 1. Preflight & Deploy

```bash
toolbay whoami --json
```

If missing, unauthenticated, `Unknown command`, or `"update_available": true`, read `install-and-auth`.

- Default to the lightest layer (`L0`–`L4` decision tree & plain-Chinese UX rules in `sdk-and-app`).
- Use auto-injected `window.ToolBay`; never add `<script src="/_sdk/toolbay.js">` or embed secrets.

```bash
toolbay deploy ./dist --slug <slug> --name "<Title>" --desc "<summary>" --json
```

Return `sandbox_url` to the user.

## 2. References (Load On Demand)

| Topic | Read When | URL (`toolbay skill show <topic>`) |
|---|---|---|
| `install-and-auth` | Install, login, upgrade, tokens | https://toolbay.kapukapu.cn/skills/toolbay/references/install-and-auth.md |
| `sdk-and-app` | Architecture tree, stacks, SDK, `toolbay.json`, Wasm | https://toolbay.kapukapu.cn/skills/toolbay/references/sdk-and-app.md |
| `functions` | `/_fn`, `proxyStream`, `ctx.conn`, `mcp_gateway`, `wf` | https://toolbay.kapukapu.cn/skills/toolbay/references/functions.md |
| `api-mcp-webhooks` | `toolbay.api.json`, OpenAPI, `/mcp/{slug}`, `notify` | https://toolbay.kapukapu.cn/skills/toolbay/references/api-mcp-webhooks.md |
| `jobs` | Scheduled QuickJS jobs, allowlists, `toolbay job` | https://toolbay.kapukapu.cn/skills/toolbay/references/jobs.md |
| `ops-lifecycle-stack` | Workspaces, storage, ACLs, sunset, admin, `stack` | https://toolbay.kapukapu.cn/skills/toolbay/references/ops-lifecycle-stack.md |

## 3. Truncation Guard

`toolbay skill show <topic>` ends with `[toolbay:skill] end of guide`. List: `toolbay skill list --json`; install: `toolbay skill install --agent all`.
