---
name: toolbay
description: Build, publish, version, and manage single-HTML or static micro-apps and their online KV/table data, declarative APIs, MCP endpoints, and webhooks on 兔贝 ToolBay using the toolbay CLI with OAuth2 login.
metadata:
  bootstrap: "true"
  progressive_disclosure: "true"
---

# 兔贝 ToolBay Skill

Build self-contained HTML or static frontend micro-apps, deploy them to **兔贝 ToolBay**, and persist online KV/table data, declarative REST/MCP APIs, or signed webhooks with zero backend boilerplate.

## 1. Preflight & Freshness Check

Always verify CLI availability, authentication, and version parity first:

```bash
toolbay whoami --json
```

If `toolbay` is missing, unauthenticated, fails with `Unknown command`, or reports `"update_available": true`, load **`install-and-auth`** before continuing (`toolbay upgrade` updates the CLI and local skills in one step).

## 2. Golden Path (Build & Deploy a Micro-App)

1. Build a self-contained `index.html` (or static `dist/`) using auto-injected `window.ToolBay` (`kv`, `table`, `track`, `feedback`). Do **not** add `<script src="/_sdk/toolbay.js">` manually, avoid external CDNs unless `--allow-cdn` is requested, and never store sensitive credentials or secrets.
2. Wire `ToolBay.track('<action>', { ...props })` on 2–3 key user actions when building interactive tools.
3. Deploy and return `sandbox_url` directly to the user:

```bash
toolbay deploy ./index.html --slug <kebab-case-slug> --name "<Title>" --desc "<1-sentence summary>" --json
```

## 3. Progressive References (Load Only What You Need)

| Topic | Read Only When... | Local Reference | Online URL / Dynamic CLI |
|---|---|---|---|
| `install-and-auth` | CLI missing, unauthenticated, `Unknown command`, CLI outdated, or CI tokens needed | [install-and-auth.md](references/install-and-auth.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/install-and-auth.md`<br>`toolbay skill show install-and-auth` |
| `sdk-and-app` | Writing `window.ToolBay` JS (`kv`, `table`, `auth`, `blobs`, `proxy`), quotas, SEO, versions | [sdk-and-app.md](references/sdk-and-app.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/sdk-and-app.md`<br>`toolbay skill show sdk-and-app` |
| `api-mcp-webhooks` | Exposing `toolbay.api.json`, OpenAPI 3.1, `/mcp/{slug}`, query/optimistic locks, or webhooks | [api-mcp-webhooks.md](references/api-mcp-webhooks.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/api-mcp-webhooks.md`<br>`toolbay skill show api-mcp-webhooks` |
| `ops-lifecycle-stack` | Table ACLs / `kv_readonly`, sunset/remix, feedback loop, `--group-by` stats, `admin`, or `stack` | [ops-lifecycle-stack.md](references/ops-lifecycle-stack.md) | `https://toolbay.kapukapu.cn/skills/toolbay/references/ops-lifecycle-stack.md`<br>`toolbay skill show ops-lifecycle-stack` |

## 4. Dynamic Fetch & Truncation Guard

- `toolbay skill show <topic>` fetches the latest guide from your configured ToolBay server first (falling back to bundled docs offline; pass `--offline` to force bundled) and ends with `[toolbay:skill] end of guide`.
- If that sentinel line is missing, stdout was truncated: redirect to a temporary file and read in parts (`toolbay skill show <topic> > "$TMPDIR/toolbay-guide.md"`).
- Inspect all live topics and hashes via `toolbay skill list --json` (or `https://toolbay.kapukapu.cn/skills/toolbay/manifest.json`), and refresh local agent skill files anytime with `toolbay skill install --agent all`.
