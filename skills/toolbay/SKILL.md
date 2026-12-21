---
name: toolbay
description: Build, scaffold, publish, version, and operate static or bundled web micro-apps, workspaces, KV/table data, REST/MCP APIs, and notifications on 兔贝 ToolBay using the toolbay CLI.
metadata:
  bootstrap: "true"
  progressive_disclosure: "true"
---

# 兔贝 ToolBay Skill

**ToolBay enforces security capability boundaries, not framework restrictions.** Bundled React, Vue, Svelte, Tailwind CSS, icon/chart libraries, and WebAssembly in `./dist` run offline/intranet-safe with zero external CDNs under default strict CSP.

## 1. Preflight

```bash
toolbay whoami --json
```

If `toolbay` is missing, unauthenticated, fails with `Unknown command`, or reports `"update_available": true`, read **`install-and-auth`** (`toolbay upgrade` updates both CLI and skills).

## 2. Stack Matrix & Deploy

| Workload | Stack | Scaffold | Deploy |
|---|---|---|---|
| Simple single-screen utility | Single `index.html` | `toolbay init <slug> --template html` | `toolbay deploy ./index.html` |
| Multi-view, rich UI, charts, Wasm | Vite + React/Vue + Tailwind (`base: './'`, hash routing, WebP `<= 150 KB`) | `toolbay init <slug>` | `npm run build && toolbay deploy ./dist` |

- Persist state via auto-injected `window.ToolBay` (`kv`, `table`, `auth`, `blobs`, `proxy`, `pwa`, `track`, `feedback`). Do not add `<script src="/_sdk/toolbay.js">`, avoid external CDNs unless `--allow-cdn` is required, and never embed secrets.
- Track 2–3 core actions with `ToolBay.track('<action>', { ...props })`.
- `toolbay.json` is optional (CLI flags always override); zero-config deploys work with `--slug`:

```bash
toolbay deploy ./dist --slug <kebab-case-slug> --name "<Title>" --desc "<summary>" --json
```

Return `sandbox_url` directly to the user.

## 3. References (Load On Demand)

| Topic | When to Read | Local | Online / CLI |
|---|---|---|---|
| `install-and-auth` | Install, OAuth2/OIDC/Feishu login, upgrade, tokens | [install-and-auth.md](references/install-and-auth.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/install-and-auth.md`<br>`toolbay skill show install-and-auth` |
| `sdk-and-app` | Stacks, `toolbay.json`, `window.ToolBay`, Wasm/COOP-COEP, quotas, SEO, thumbnails | [sdk-and-app.md](references/sdk-and-app.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/sdk-and-app.md`<br>`toolbay skill show sdk-and-app` |
| `api-mcp-webhooks` | `toolbay.api.json`, OpenAPI 3.1, `/mcp/{slug}`, `conn` + `notify`, HMAC `generic_webhook` | [api-mcp-webhooks.md](references/api-mcp-webhooks.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/api-mcp-webhooks.md`<br>`toolbay skill show api-mcp-webhooks` |
| `jobs` | Sandboxed Wasm/QuickJS scheduled sync scripts (`ctx.*`), `allowed_hosts`, secrets, `toolbay job` | [jobs.md](references/jobs.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/jobs.md`<br>`toolbay skill show jobs` |
| `ops-lifecycle-stack` | Workspaces, `ws storage`/quotas, ACLs, `data query`, feedback, sunset, `admin`, `stack` | [ops-lifecycle-stack.md](references/ops-lifecycle-stack.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/ops-lifecycle-stack.md`<br>`toolbay skill show ops-lifecycle-stack` |

## 4. Truncation Guard

- `toolbay skill show <topic>` ends with `[toolbay:skill] end of guide`. If missing, redirect to a file and read in chunks.
- List topics with `toolbay skill list --json`; refresh installs with `toolbay skill install --agent all`.
