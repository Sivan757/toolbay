<div align="center">

<img src="web/public/brand-logo.png" alt="兔贝 ToolBay" width="96" height="96" />

# 兔贝 ToolBay

**AI builds a micro-app in 1 minute. ToolBay turns it into a live hosted team app in 1 command.**

*Single Go binary + SQLite with built-in data, auth, streaming AI proxy, webhooks, MCP, and durable workflows — not a heavy K8s PaaS, not a toy static host.*

[![CI](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml/badge.svg)](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Sivan757/toolbay)](https://github.com/Sivan757/toolbay/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Sivan757/toolbay)](go.mod)
[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io%2Fsivan757%2Ftoolbay-blue?logo=docker)](https://github.com/Sivan757/toolbay/pkgs/container/toolbay)

[**Live Demo**](https://toolbay.kapukapu.cn) · [**60s Quickstart**](#60-second-quickstart) · [**5-Min Templates**](#what-you-can-build-in-5-minutes) · [**AI Agent Setup**](#ai-coding-agent-integration) · [**CLI Docs**](cli/README.md) · [**中文文档**](README_zh.md)

</div>

---

## Why ToolBay?

AI coding agents can generate a polished team tool, AI assistant, or approval board in **30 seconds**. Turning that code into something your team can actually use — with isolated hosting, persistence, team SSO, hidden LLM API keys, streaming SSE, HMAC webhook verification, scheduled jobs, and MCP endpoints — still takes **2 days** of boilerplate and infrastructure glue.

**兔贝 ToolBay** closes that last mile in **one Go binary (`CGO_ENABLED=0`) + SQLite**, built on [PocketBase](https://pocketbase.io/) (MIT). Drop a single HTML file, a Vite/React `dist/` bundle, or run `toolbay deploy` from your terminal or AI agent to ship an isolated, versioned, team-ready micro-app immediately.

| Dimension | Static Hosting *(Pages / Static CDN)* | **兔贝 ToolBay** *(Micro-App Platform)* | Full Container PaaS *(Coolify / K8s)* |
| :--- | :--- | :--- | :--- |
| **Sweet Spot** | Public docs & marketing sites | **AI-generated & internal team micro-apps (`L0–L4`)** | Long-running microservices, Python/ML, stateful clusters |
| **Deploy & Ops Footprint** | Zero-ops static files | **Single Go binary + SQLite (`60s` self-host)** | Docker builds, ingress, DBs, container orchestration |
| **Built-in Data & Auth** | External BaaS required | **Auto-injected `ToolBay.kv` / `table` / `auth` / `blobs` + OIDC & Feishu SSO** | Bring & wire your own DB, auth, and migrations |
| **Secret Proxy & LLM Streaming** | Not supported (keys leak in client) | **Host-encrypted `ctx.conn` + zero-copy Go `proxyStream` (`0` idle Wasm RAM)** | Custom backend API + reverse proxy tuning |
| **Webhooks, Cron & Workflows** | Needs separate worker service | **Built-in `/_fn` (`ctx.crypto`), scheduled JS jobs, Feishu/Webhook cards & SQLite workflows** | Separate queue, scheduler & worker containers |
| **AI Agent & MCP Native** | Manual deploy scripts | **Progressive `SKILL.md`, 5 golden templates, OpenAPI 3.1, `/mcp` & per-app `/mcp/{slug}`** | Manual CI/CD + custom MCP servers |
| **Intranet & Isolation** | Cloud-only or manual reverse proxy | **Dual-origin cookieless sandbox, zero-CDN CSP, `strict`/`intranet` profiles & workspace host grants** | Full VPC/network policy engineering |

---

## What You Can Build in 5 Minutes

Start from scratch with React/Vite (`toolbay init <slug>`) or single-file HTML (`--template html`), or launch any of the **5 AI-first golden templates** (`toolbay-cli@0.14.0`). Each golden template ships ready-to-deploy UI + `toolbay.json` so one `toolbay deploy ./index.html` publishes the app and declaratively syncs its API spec, functions, and workflows.

| Use Case | Layer | Template | Built-in Primitives Included |
| :--- | :--- | :--- | :--- |
| **Team Lunch / Approval & Submission Board** | `L1` | `spa-crud` | `ToolBay.table`, `ToolBay.auth`, passcode & table ACL sharing, CSV export, auto OpenAPI 3.1 + `/mcp/{slug}` |
| **Internal Streaming AI Assistant** | `L3` | `ai-chat` | `ToolBay.fn.stream`, encrypted `ctx.conn('corp-llm')` (keys never reach browser), Go zero-copy `proxyStream` |
| **Feishu / GitHub Real-Time Webhook Bot** | `L3` | `webhook-bot` | Public `/_fn/{slug}/hook` endpoint, `ctx.crypto` HMAC-SHA256 verification, event persistence & card replies |
| **Remote Streamable HTTP MCP Hub** | `L3` | `mcp-hub` | `mcp_gateway` upstream aggregation, `kind: "script"` MCP actions, `upstream_mcp` connector, unified `/mcp/{slug}` |
| **Scheduled Sync Dashboard & Approval Flow** | `L2 + L4` | `sync-dashboard` | Sandboxed cron sync (`toolbay job`), Feishu/Webhook failure alerts (`toolbay notify`), durable `step.sleep` / `step.waitForEvent` workflows |
| **Zero-CDN Offline & Browser Wasm Tools** | `L0` | `html` / `react` | Self-contained HTML or React 19 + Vite + Tailwind + Wasm (`--cross-origin-isolated` opt-in), offline PWA install |

```bash
# 1. Collaborative CRUD board + instant OpenAPI 3.1 & /mcp/team-board
toolbay init team-board --template spa-crud && cd team-board && toolbay deploy ./index.html

# 2. Streaming AI assistant (register workspace LLM key once via `toolbay conn add --type llm_provider`)
toolbay init team-ai --template ai-chat && cd team-ai && toolbay deploy ./index.html

# 3. HMAC-verified Feishu / GitHub webhook bot (set secret via `toolbay fn update`)
toolbay init feishu-bot --template webhook-bot && cd feishu-bot && toolbay deploy ./index.html

# 4. Unified remote MCP Hub (register upstream MCP via `toolbay conn add --type upstream_mcp`)
toolbay init team-mcphub --template mcp-hub && cd team-mcphub && toolbay deploy ./index.html

# 5. Scheduled sync dashboard + SQLite-durable approval workflow
toolbay init ops-sync --template sync-dashboard && cd ops-sync && toolbay deploy ./index.html
```

> **Note**: Need a multi-view React/Vue/Svelte or WebAssembly app? Run `toolbay init my-app && cd my-app && npm install && npm run build && toolbay deploy ./dist`. Bundled assets run completely offline and intranet-safe with zero external CDNs under default strict CSP.

---

## 60-Second Quickstart

### Option 1: Zero-Clone One-Click Stack *(Recommended)*

Launch **PocketBase + ToolBay** with auto-generated strong secrets, port-conflict checks, and health verification (macOS & Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash
```

Pass `--mode standalone` for single-container SQLite auth, or override images for intranet registries via `-s --`:

```bash
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash -s -- \
  --mode standalone --port 6080 --sandbox-port 6081
# Manage locally: ./scripts/up.sh status|logs|stop|restart|upgrade|down --dir ./toolbay-stack
```

### Option 2: One Command via `toolbay` CLI

```bash
npm install -g toolbay-cli
toolbay stack up
# Lifecycle: toolbay stack status | logs -f | upgrade | stop | down
```

### Option 3: Single-Container Docker Run

```bash
docker run -d \
  --name toolbay \
  -p 6080:6080 -p 6081:6081 \
  -e TOOLBAY_ADMIN_EMAIL=admin@toolbay.local \
  -e TOOLBAY_ADMIN_PASSWORD=change-me-strong-password \
  -v toolbay_data:/pb_data \
  ghcr.io/sivan757/toolbay:latest
```

Once running, open:
- **ToolBay Studio**: `http://localhost:6080`
- **Built-in Showcase Apps (Sandbox)**: `http://localhost:6081/t/home/` and `http://localhost:6081/t/lab/`
- **PocketBase Admin**: `http://localhost:8090/_/` *(stack mode)* or `http://localhost:6080/_/` *(standalone)*

<details>
<summary>More Installation Options: Cloned Docker Compose, Production TLS / Wildcard Domains, Prebuilt Binary &amp; Build from Source</summary>

#### Cloned Repository (`docker-compose.pb.yml` or Standalone `docker-compose.yml`)

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay
cp deploy/.env.example .env
# Edit .env and set a strong TOOLBAY_ADMIN_PASSWORD

docker compose -f docker-compose.pb.yml up -d   # PocketBase + ToolBay (or: make up-stack)
# Or standalone single container:
docker compose up -d
```

For production HTTPS and per-app wildcard subdomain origin isolation (`https://{slug}.app.tools.example.com`), see [`deploy/Caddyfile.example`](deploy/Caddyfile.example) and [`deploy/docker-compose.yml`](deploy/docker-compose.yml).

#### Prebuilt Binary

Download the archive for your OS/arch from [GitHub Releases](https://github.com/Sivan757/toolbay/releases), extract it, and run:

```bash
export TOOLBAY_ADMIN_EMAIL=admin@toolbay.local
export TOOLBAY_ADMIN_PASSWORD=change-me-strong-password
export TOOLBAY_DATA_DIR=./pb_data
./toolbay
```

#### Build from Source (Go & Node.js `>= 18`)

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay

# Full-stack build via Makefile (syncs CLI/Skill, builds web/, compiles Go binary)
make build
./build/toolbay
```

Or step-by-step without `make`:

```bash
./scripts/sync-cli.sh
(cd web && npm install && npm run build)
git checkout -- internal/webui/dist/.gitkeep
CGO_ENABLED=0 go build -ldflags="-s -w" -o build/toolbay ./cmd/toolbay
./build/toolbay
```

</details>

---

## AI Coding Agent Integration

ToolBay is built from day one for **Claude Code**, **Cursor**, **Codex**, and **Antigravity**. Its canonical progressive Agent Skill (`SKILL.md` + on-demand `references/*.md`) keeps agent context lean while giving AI full command over scaffolding, deployment, data, functions, workflows, and MCP.

### 1. Install CLI & Progressive Skill (1 Minute)

```bash
# Install from npm — or directly from your self-hosted ToolBay server (air-gapped/intranet-safe):
npm install -g toolbay-cli
# npm install -g https://<your-host>/downloads/toolbay-cli.tgz

# Authenticate via browser OAuth2 (PKCE) — add --device for SSH/headless terminals
toolbay login --server https://<your-host>

# Install progressive /toolbay Skill into Claude Code, Cursor, Codex, and Antigravity
toolbay skill install --agent all
```

### 2. Or Onboard Any AI Coding Agent in One Prompt

Paste this directly into Claude Code, Cursor, Codex, or Antigravity:

> Read `https://<your-host>/skills/toolbay/SKILL.md` (or run `toolbay skill show sdk-and-app`). Build a team standup tracker using `ToolBay.table`, add a Feishu daily summary rule, deploy it to ToolBay via `toolbay deploy`, and return the live sandbox URL.

*(Want to try on the official demo first? Replace `<your-host>` with `toolbay.kapukapu.cn`.)*

### 3. Connect Agents via Streamable HTTP MCP (`POST /mcp` & `POST /mcp/{slug}`)

<details>
<summary>MCP Client Configuration (Global <code>/mcp</code> &amp; Per-App <code>/mcp/{slug}</code>)</summary>

ToolBay exposes a global Streamable HTTP JSON-RPC 2.0 MCP server at `/mcp` (app lifecycle, KV/table CRUD, action invocation) plus dedicated per-app semantic MCP endpoints at `/mcp/{slug}` (generated from `toolbay.api.json`, `kind: "script"` actions, and `mcp_gateway` upstreams). Run `toolbay api mcp <slug>` for a ready-to-paste per-app config:

```json
{
  "mcpServers": {
    "toolbay": {
      "type": "http",
      "url": "http://localhost:6080/mcp",
      "headers": {
        "Authorization": "Bearer tb_your_token_here"
      }
    }
  }
}
```

</details>

---

## Architecture & Capabilities

### Micro-App Boundary Charter (`L0–L4` + External `Tier 2`)

ToolBay stays fast, safe, and single-binary by maintaining a clear runtime boundary. An app fits natively inside ToolBay when it satisfies three tests: **(1)** short-lived compute (`<= 30s` request / `<= 120s` job) or single-request streaming, **(2)** 100% externalized state (`KV` / `Table` / `Blobs` / `Secrets`), and **(3)** Web / HTTP / JSON / MCP orchestration with zero OS subprocess execution.

| Layer | Platform Primitives | Typical Micro-Apps |
| :--- | :--- | :--- |
| **`L0` Static / Browser Wasm** | Single HTML or Vite/React/Tailwind + browser Wasm (`--cross-origin-isolated` opt-in) | Calculators, charts, local PDF/media tools, internal handbooks |
| **`L1` Data + Declarative API** | `ToolBay.kv` / `table` / `auth` / `blobs` + `toolbay.api.json` + `/mcp/{slug}` (`spa-crud`) | Team boards, forms, catalogs, submission/approval workflows |
| **`L2` Scheduled Sync** | Isolated Wazero/QuickJS cron scripts (`toolbay job`) + `notify` cards (`sync-dashboard`) | External HTTP sync, daily digest cards, anomaly alerts |
| **`L3` Request Functions & Stream Proxy** | `/_fn/{slug}/*`, `ctx.crypto`, `ctx.conn(name)`, Go `ctx.proxyStream`, `kind: "script"` MCP & `mcp_gateway` (`ai-chat`, `webhook-bot`, `mcp-hub`) | Streaming AI assistants, Feishu/GitHub webhook bots, remote Streamable HTTP MCP hubs |
| **`L4` Durable Workflows** | SQLite step journal (`step.run` / `step.sleep` / `step.waitForEvent`, `0` idle RAM) (`toolbay wf`) | Multi-hour delayed follow-ups, human-approval pipelines |
| **`Tier 2` External Services** | Host externally and bridge credentials & auth via `conn` (`upstream_mcp` / `llm_provider` / `external_http`) | Local `stdio` MCPHub (`npx`/`uvx`), Playwright, Python/ML, FFmpeg, persistent WebSockets |

### System Topology

```mermaid
flowchart LR
    Creator["Creator / AI Agent<br/>(Browser, toolbay CLI, MCP Client)"] -->|":6080 HTTPS / HTTP"| Control["Control Plane (:6080)<br/>Studio UI · OIDC/Feishu Auth · Management API · /mcp · /mcp/{slug}"]
    Viewer["End User / Webhook<br/>(Browser, Feishu, GitHub)"] -->|":6081 or *.app.domain"| Sandbox["Isolated Sandbox (:6081)<br/>Cookieless App Runtime · /_sdk/ · /_data/{slug}/* · /_fn/{slug}/*"]
    Sandbox -->|"ctx.conn + zero-copy proxyStream"| Upstream["External / Intranet Services<br/>(LLM Gateways, Upstream MCP, REST APIs)"]
    Control --> Store["/pb_data<br/>SQLite (data.db) + CAS Blobs (cas/)"]
    Sandbox --> Store
```

| Port | Role | Key Routes |
| :--- | :--- | :--- |
| **`6080`** | **Control Plane & Studio** | `/` (ToolBay Studio), `/_/` (PocketBase Admin), `/api/toolbay/*`, `/api/v2/apps/{slug}/*`, `/mcp`, `/mcp/{slug}`, `/skills/toolbay/SKILL.md`, `/downloads/toolbay-cli.tgz` |
| **`6081`** | **Cookieless Sandbox Runtime** | `/t/{slug}/`, `/t/{slug}/v/{version}/`, custom/wildcard domains, `/_sdk/toolbay.js`, `/_sdk/favicon.png`, `/_sdk/logo.png`, `/_data/{slug}/*`, `/_fn/{slug}/*` |

### Core Capabilities

- **Instant Publishing, Immutable CAS Versions & PWA**: Deploy a `.html` file, `.zip` bundle (auto-strips single-root `dist/` with Zip-Slip protection), or directory via Studio or `toolbay deploy`. SHA-256 Content-Addressed Storage powers independent version previews, clean un-injected `toolbay pull`, instant rollbacks without touching app data, built-in PWA (`manifest.webmanifest`, `sw.js`, `ToolBay.pwa`), plus full SEO (`allow_index`, `1200×630` dynamic OG cards, version-cached CAS thumbnails, `/sitemap.xml`, `/explore`).
- **Dual-Origin Isolated Sandbox & Zero-Backend Data Cloud**: Studio sessions stay on `:6080`, while apps run cookieless on `:6081` or wildcard `https://{slug}.app.<domain>/` with strict CSP (`connect-src 'self'`), auto-injected `window.ToolBay` SDK, tool-scoped KV & structured tables, table ACLs (`read_write` / `append_only` / `read_only`), filtered/sorted queries, optimistic concurrency (`409 Conflict`), versioned immutable blob releases (`ToolBay.blobs`), cached GitHub proxy (`--proxy-allow`), PV/UV analytics, and versioned feedback.
- **Request Functions (`/_fn`), Zero-Copy Streaming & Durable Workflows**: Execute isolated per-request **Wazero + QuickJS** WebAssembly functions (~15–20ms warm startup, realtime pool decoupled from background jobs) with `public` / `visitor` / `workspace` / `token` auth and `ctx.crypto` HMAC verification; inject encrypted host connectors (`ctx.conn`) without exposing raw keys to scripts; hand off SSE & Streamable HTTP responses to Go's zero-copy `StreamProxy` via `ctx.proxyStream` (`0` Wasm RAM during long streams); and run restart-safe scheduled JS jobs (`toolbay job`) and SQLite-journaled durable workflows (`toolbay wf`, `0` idle RAM).
- **Declarative APIs, OpenAPI 3.1, Programmable MCP & Notifications**: Ship `toolbay.api.json` to auto-generate OpenAPI 3.1, semantic REST actions, and per-app `/mcp/{slug}` supporting CRUD, `kind: "script"` actions, and remote Streamable HTTP `mcp_gateway` aggregation. Attach encrypted reusable connections (`user` / `workspace` / `platform`) for Feishu interactive cards, HMAC-SHA256 signed outbound webhooks (`X-ToolBay-Signature`), timezone-aware Cron schedules, and domain event rules with built-in SSRF protection.
- **Workspaces, Enterprise SSO & Intranet Governance**: Organize teams with `Platform -> Workspace -> Member -> App` RBAC (`owner`, `admin`, `developer`, `viewer`), generic OIDC (Logto, Keycloak, PKCE `S256`) and Feishu OAuth2 login, `strict` vs `intranet` runtime profiles (`TOOLBAY_RUNTIME_PROFILE`), two-tier private host allowlists (`workspace_grants ∩ platform_pool`) with hard-blocked cloud metadata/loopback targets, passcode sharing, opt-in remixing, and a 4-stage lifecycle (`active`, `archived`, `sunsetting`, `offline`) with `409` delete protection.
- **Single-Node Production Ops**: Everything persists inside one `TOOLBAY_DATA_DIR` directory with batched analytics & function logs, weak-ETag & pre-gzipped delivery optimization, built-in PoW / Cloudflare Turnstile anti-spam, invite-mode adaptive registration bursts, API token owner isolation & admin audit, plus online `VACUUM INTO` hot backups and CAS orphan garbage collection.

---

## `window.ToolBay` Runtime SDK

Hosted HTML pages need zero `<script>` boilerplate — the sandbox injects `window.ToolBay` and a fallback favicon automatically (`toolbay init <slug>` also generates `src/toolbay.d.ts`, and `toolbay sdk` prints the full reference):

```js
// 1. Runtime & lifecycle context
const info = ToolBay.info();
// { slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview, apiBase, fnBase, blobsBase, proxyBase, proxyAllow, pwa, lifecycle }

// 2. Key-Value storage & structured tables (with CSV/JSON export)
await ToolBay.kv.set('settings', { cutoff: '11:45' });
const orders = ToolBay.table('orders');
const row = await orders.add({ member: 'Alice', item: 'Noodles', price: 32 });
const rows = await orders.list(100);
await orders.update(row.id, { paid: true });
window.open(orders.exportUrl('csv'), '_blank');

// 3. Request Functions (/_fn/{slug}/*) & zero-copy SSE / Streamable HTTP streaming
const status = await ToolBay.fn.call('/gateway/status', { method: 'GET' });
await ToolBay.fn.stream('/chat', {
  json: { messages: [{ role: 'user', content: 'Hello!' }] },
  onEvent: (ev) => console.log(ev.data),
});

// 4. Sandbox auth, immutable blob releases, GitHub proxy, PWA, analytics & feedback
const user = await ToolBay.auth.getUser(); // { id, name, handle, avatar } | null
await ToolBay.blobs.upload(archiveFile, { packageId: 'my-pkg', version: '1.0.0' });
const versions = await ToolBay.blobs.versions('my-pkg');
const repo = await ToolBay.proxy.githubRepo('Sivan757', 'toolbay'); // requires --proxy-allow
ToolBay.track('submit', { mode: 'quick' });
await ToolBay.feedback({ kind: 'idea', rating: 5, content: 'Add date filter' });
```

---

## Operations & Configuration

ToolBay includes zero-downtime single-node inspection, runtime telemetry, CAS garbage collection, and SQLite hot backups (also available in Studio Admin Panel under **系统存储与维护**):

```bash
toolbay admin status --json                 # SQLite size, CAS blobs & pending analytics queue
toolbay admin runtime-stats --hours 24      # Jobs, functions & workflows volume / error leaderboard
toolbay admin gc --json                     # Safe CAS orphan garbage collection
toolbay admin backup -o ./backup.db --json  # Consistent SQLite VACUUM INTO hot backup
```

<details>
<summary>Complete Environment Variable Reference (100% parity with <code>deploy/.env.example</code> &amp; <code>internal/config/config.go</code>)</summary>

All settings are configured via environment variables (template: [`deploy/.env.example`](deploy/.env.example), source: [`internal/config/config.go`](internal/config/config.go)):

#### Core, Ports & Domains

| Variable | Default | Description |
| :--- | :--- | :--- |
| `TOOLBAY_PORT` | `6080` | Control Plane HTTP port (Studio UI, REST API, `/_/` admin, `/mcp`). |
| `TOOLBAY_SANDBOX_PORT` | `6081` | Isolated Sandbox HTTP port for hosted micro-apps, `/_data/*`, and `/_fn/*`. |
| `TOOLBAY_SANDBOX_BASE_URL` | `""` | Explicit public sandbox base URL (e.g. `https://sandbox.example.com`). |
| `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` | `""` | Wildcard domain for per-app origin isolation (`https://{slug}.<domain>/`, supports custom port). |
| `TOOLBAY_STUDIO_URL` | `""` | Public Studio URL (used for deterministic OIDC callback URLs; auto-derived when wildcard starts with `app.`). |
| `TOOLBAY_CUSTOM_DOMAINS` | `""` | Comma-separated `host=slug` mappings binding custom domains directly to specific apps. |
| `TOOLBAY_DATA_DIR` | `./pb_data` | Persistent storage directory for SQLite (`data.db`) and CAS blobs (`cas/`). Container default: `/pb_data`. |
| `TOOLBAY_SEED_DEMOS` | `true` | Seed built-in micro-apps (`home`, `lab`, `terms`, `privacy`) on first bootstrap. |

#### Authentication, OIDC / Feishu SSO & Anti-Spam

| Variable | Default | Description |
| :--- | :--- | :--- |
| `TOOLBAY_AUTH_PB_URL` | `""` | Optional external PocketBase URL for shared user auth; uses built-in local `users` table if empty. |
| `TOOLBAY_ADMIN_EMAIL` | `admin@toolbay.local` | Initial PocketBase superuser & default ToolBay admin email. |
| `TOOLBAY_ADMIN_PASSWORD` | *(dev fallback)* | Initial admin password. **Always set a strong password in production.** |
| `TOOLBAY_SECRET` | *(auto-generated)* | HMAC & AES-256-GCM master secret; auto-generated in `<TOOLBAY_DATA_DIR>/.toolbay_secret` if empty. |
| `TOOLBAY_REQUIRE_INVITE` | `false` | Require an invite code during user registration (`true` / `false`). |
| `TOOLBAY_REGISTER_IP_PER_HOUR` | `0` | Optional per-IP registration rate override (`0` = auto: open `3/h`, invite-only `15/h`). |
| `TOOLBAY_REGISTER_IP_BURST` | `0` | Optional per-IP registration burst override (`0` = auto: open `2`, invite-only `8`). |
| `TOOLBAY_REGISTER_GLOBAL_PER_HOUR` | `0` | Optional global registration rate override (`0` = auto: open `20/h`, invite-only `120/h`). |
| `TOOLBAY_REGISTER_GLOBAL_BURST` | `0` | Optional global registration burst override (`0` = auto: open `8`, invite-only `40`). |
| `TOOLBAY_TURNSTILE_SITE_KEY` | `""` | Cloudflare Turnstile site key; built-in PoW challenge is used automatically when unset or unreachable. |
| `TOOLBAY_TURNSTILE_SECRET_KEY` | `""` | Cloudflare Turnstile secret key (must be set together with `TOOLBAY_TURNSTILE_SITE_KEY`). |
| `TOOLBAY_OIDC_SLUG` | `oidc` | Env-bootstrapped OIDC/OAuth2 provider slug (callback: `{TOOLBAY_STUDIO_URL}/api/toolbay/auth/oidc/{slug}/callback`). |
| `TOOLBAY_OIDC_NAME` | `SSO 登录` | Display label for the env-bootstrapped SSO login button. |
| `TOOLBAY_OIDC_TYPE` | `oidc` | Provider protocol: `oidc` (generic Discovery/JWKS, e.g. Logto/Keycloak) or `feishu` (Feishu OAuth2). |
| `TOOLBAY_OIDC_ISSUER` | `""` | OIDC Issuer URL (e.g. `https://sso.example.com/oidc`). Triggers idempotent bootstrap with Client ID/Secret. |
| `TOOLBAY_OIDC_CLIENT_ID` | `""` | OIDC / Feishu OAuth2 Client ID / App ID. |
| `TOOLBAY_OIDC_CLIENT_SECRET` | `""` | OIDC / Feishu OAuth2 Client Secret / App Secret (stored encrypted with AES-256-GCM). |
| `TOOLBAY_OIDC_SCOPES` | `openid profile email` | Space-separated OAuth2/OIDC scopes. |
| `TOOLBAY_OIDC_AUTO_REGISTER` | `true` | Automatically provision user profile & personal workspace on first external login. |
| `TOOLBAY_OIDC_AUTO_LINK_EMAIL` | `true` | Automatically link to an existing account when IdP returns a verified email (`email_verified=true`). |
| `TOOLBAY_OIDC_ADMIN_EMAILS` | `""` | Comma-separated email allowlist granted `platform_admin` on OIDC login. |
| `TOOLBAY_OIDC_ADMIN_ROLES` | `""` | Comma-separated OIDC `roles` claim values granted `platform_admin` on login. |
| `TOOLBAY_OIDC_PROVIDERS_JSON` | `""` | Optional JSON array to bootstrap multiple OIDC/Feishu providers simultaneously. |
| `TOOLBAY_DISABLE_PASSWORD_LOGIN` | `false` | Hide email/password form in Studio UI and display only OIDC/SSO buttons. |
| `TOOLBAY_SESSION_TTL_HOURS` | `168` | Studio Session JWT lifetime in hours (default 7 days). |

#### Quotas, Blobs, Notifications & Proxy

| Variable | Default | Description |
| :--- | :--- | :--- |
| `TOOLBAY_MAX_TOOLS_PER_USER` | `5` | Default micro-app quota per user (`0` = unlimited; overridable in Admin UI). |
| `TOOLBAY_MAX_VERSIONS_PER_TOOL` | `3` | Retained immutable versions per micro-app (`0` = unlimited; active version always preserved). |
| `TOOLBAY_GITHUB_TOKEN` | `""` | Optional GitHub Personal Access Token to raise rate limits for `GET /_proxy/github/repos/{owner}/{repo}`. |
| `TOOLBAY_MAX_BLOB_BYTES` | `15728640` *(15 MiB)* | Max archive size in bytes per `ToolBay.blobs` release upload. |
| `TOOLBAY_MAX_BLOB_TOTAL_BYTES` | `209715200` *(200 MiB)* | Total `ToolBay.blobs` storage cap in bytes per tool. |
| `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS` | `false` | Allow outbound webhooks & user notification connectors to target loopback/private/RFC1918 IPs (`false` enforces SSRF protection). |
| `TOOLBAY_NOTIFY_TICK_SECONDS` | `15` | Cron notification scheduler polling interval in seconds (`5..60`). |

#### Runtime Profiles, Scheduled Jobs, Request Functions, Streaming & Workflows

| Variable | Default (`strict`) | `intranet` Profile | Description |
| :--- | :--- | :--- | :--- |
| `TOOLBAY_RUNTIME_PROFILE` | `strict` | `intranet` | Policy preset (`strict`: public defaults, `owner`/`admin` script RBAC; `intranet`: relaxed quotas, allows workspace `developer`). |
| `TOOLBAY_JOBS_ENABLED` | `true` | `true` | Enable sandboxed scheduled JS jobs (`wazero` + QuickJS WebAssembly). |
| `TOOLBAY_JOBS_MIN_INTERVAL_MINUTES` | `15` | `1` | Minimum allowed interval between consecutive cron triggers (`1..1440`). |
| `TOOLBAY_JOBS_MAX_CONCURRENT` | `2` | `4` | Maximum concurrent job executions across the server (`1..16`). |
| `TOOLBAY_JOBS_MAX_MEMORY_MB` | `32` | `32` | Hard Wasm linear memory ceiling per job run in MiB (`16..256`). |
| `TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS` | `120` | `120` | Hard timeout ceiling per job run in seconds (`10..300`; per-job default `60`). |
| `TOOLBAY_JOBS_MAX_PER_TOOL` | `3` | `10` | Maximum scheduled jobs per micro-app (`1..50`). |
| `TOOLBAY_JOBS_TICK_SECONDS` | `15` | `15` | Scheduled jobs cron polling interval in seconds (`5..60`). |
| `TOOLBAY_FN_ENABLED` | `true` | `true` | Enable request functions (`/_fn/{slug}/*`) and `kind: "script"` MCP actions. |
| `TOOLBAY_FN_MAX_CONCURRENT` | `8` | `16` | Realtime function concurrency pool size (`1..64`, physically isolated from jobs/workflows). |
| `TOOLBAY_FN_MAX_MEMORY_MB` | `32` | `64` | Hard Wasm linear memory ceiling per function call in MiB (`16..256`). |
| `TOOLBAY_FN_MAX_TIMEOUT_SECONDS` | `30` | `60` | Hard timeout ceiling per function call in seconds (`1..120`; per-fn default `15`). |
| `TOOLBAY_FN_MAX_PER_TOOL` | `10` | `30` | Maximum request functions per micro-app (`1..100`). |
| `TOOLBAY_STREAM_IDLE_TIMEOUT_SECONDS` | `60` | `60` | Idle read timeout for Go-host zero-copy `ctx.proxyStream` streams (`5..300`). |
| `TOOLBAY_STREAM_MAX_DURATION_SECONDS` | `300` | `300` | Hard max wall-clock duration for Go-host zero-copy `ctx.proxyStream` streams (`10..1800`). |
| `TOOLBAY_WORKFLOW_ENABLED` | `true` | `true` | Enable SQLite-durable workflows (`step.run` / `step.sleep` / `step.waitForEvent`). |
| `TOOLBAY_WORKFLOW_MAX_PER_TOOL` | `5` | `20` | Maximum durable workflows per micro-app (`1..100`). |
| `TOOLBAY_WORKFLOW_MAX_CONCURRENT` | `2` | `4` | Maximum concurrent workflow step executions (`1..32`). |

> **Two-Tier Private Host Allowlist**: Platform admins maintain the global intranet host pool in **Admin Panel → Platform Settings** (`platform_private_host_allowlist`) and assign per-workspace subsets via `toolbay ws private-hosts set` (enforcing `workspace_grants ∩ platform_pool`). Cloud metadata (`169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254`, `100.100.100.200`, `metadata.google.internal`, `metadata.goog`) and loopback targets are permanently hard-blocked.

</details>

---

## Documentation & License

- [中文文档 (Chinese README)](README_zh.md)
- [CLI Reference (`toolbay-cli`)](cli/README.md) · [Canonical Agent Skill (`SKILL.md`)](skills/toolbay/SKILL.md)
- [Product Roadmap](ROADMAP.md) · [Bilingual Changelog (English / 中文)](CHANGELOG.md)
- [Architecture Decision Records (ADRs)](docs/adr/README.md)
- [Contributing](CONTRIBUTING.md) · [Releasing](RELEASING.md) · [Security Policy](SECURITY.md) · [Code of Conduct](CODE_OF_CONDUCT.md)

Released under the [MIT License](LICENSE).
