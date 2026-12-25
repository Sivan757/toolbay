# 兔贝 ToolBay

**Open-source, self-hosted micro-app publishing platform, isolated sandbox runtime, and AI-native data cloud — packed into a single binary or single container.**

[![CI](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml/badge.svg)](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Sivan757/toolbay)](https://github.com/Sivan757/toolbay/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Sivan757/toolbay)](go.mod)
[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io%2Fsivan757%2Ftoolbay-blue?logo=docker)](https://github.com/Sivan757/toolbay/pkgs/container/toolbay)

[中文文档](README_zh.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Releasing](RELEASING.md) · [Code of Conduct](CODE_OF_CONDUCT.md) · [Security](SECURITY.md) · [License](LICENSE)

---

**兔贝 ToolBay** turns a single HTML file, a static `dist/` bundle, or AI-generated code into a live, versioned web app in seconds — complete with an isolated cookieless sandbox, zero-backend KV & structured table storage, built-in analytics, and an AI-native CLI + Agent Skill workflow. Built on [PocketBase](https://pocketbase.io/) (MIT) and pure-Go SQLite (`CGO_ENABLED=0`), it runs cleanly on a single node with zero external database dependencies.

## Why ToolBay?

- **Instant 1-HTML / ZIP Publishing**: Drag and drop a `.html` file or `.zip` bundle (automatically strips single-root `dist/` folders with Zip-Slip path traversal protection), paste raw HTML, or deploy straight from your terminal with `toolbay deploy`.
- **Immutable CAS Versions, Source Pull & Safe Rollbacks**: Every release is deduplicated by SHA-256 in a Content-Addressed Store (CAS). Preview any historical version independently, pull clean un-injected source bundles via `toolbay pull` or the Version History UI, and roll back live traffic instantly without touching persisted app data.
- **Dual-Origin Isolated Sandbox (`:6080` + `:6081`)**: Management Studio & user sessions live on `:6080`, while hosted apps execute on `:6081` (or per-app wildcard subdomains `https://{slug}.app.<domain>/`) with strict CSP (`connect-src 'self'`) and automatic `window.ToolBay` SDK + fallback favicon injection.
- **Zero-Backend KV, Structured Tables & Optimistic Locking**: Hosted apps persist state via `ToolBay.kv` and `ToolBay.table(name)` with automatic owner-scoped / tool-scoped HMAC tokens (`/_data/{slug}/*`), Studio Data Hub grid editing, filtered/sorted queries (`where`, `q`, `sort`, `offset`), optimistic concurrency (`expected_updated`, `expect` returning `409 Conflict`), and CSV/JSON/full-backup export.
- **Declarative App APIs, Programmable MCP (`kind: "script"`) & Remote `mcp_gateway`**: Turn any micro-app into an agent-ready backend via `toolbay.api.json` (embedded `<script type="application/toolbay-api+json">`, ZIP root, or `--api-spec`). Automatically generates OpenAPI 3.1 (`/api/v2/apps/{slug}/openapi.json`), REST actions (`/api/v2/apps/{slug}/actions/{action}`), and dedicated per-app Streamable HTTP MCP endpoints (`/mcp/{slug}`) supporting declarative CRUD, custom `kind: "script"` actions, and remote Streamable HTTP `mcp_gateway` aggregation.
- **Request Functions (`/_fn`), Zero-Copy Streaming Proxy & Durable Workflows**: Run isolated per-request QuickJS/Wasm backend functions (`/_fn/{slug}/*`, prewarmed ~15–20ms startup, `public`/`visitor`/`workspace`/`token` auth, `ctx.crypto` HMAC verification) in a realtime pool decoupled from scheduled jobs; hand off LLM SSE and Streamable HTTP streams to Go's zero-copy `StreamProxy` via `ctx.proxyStream` so Wasm memory drops to `0` during long streams; inject encrypted workspace/platform credentials (`llm_provider`, `upstream_mcp`, `external_http`) safely via `ctx.conn(name)`; and run restart-safe multi-step workflows (`step.run`/`step.sleep`/`step.waitForEvent`) with zero idle RAM.
- **Dual Runtime Profiles (`strict` vs `intranet`) & Two-Tier Private Host Grants**: Switch cleanly between public-safe (`strict`) and enterprise self-hosted (`intranet`) defaults via `TOOLBAY_RUNTIME_PROFILE`, enforce per-workspace private host subsets (`workspace_grants ∩ platform_pool`) with hard-blocked cloud metadata/loopback targets, and monitor job/function/workflow error rates via `toolbay admin runtime-stats`.
- **Explicit Workspaces & Team RBAC**: Organize apps under an explicit `Platform -> Workspace -> Member -> App` hierarchy (`personal` and `team` workspaces with `owner`, `admin`, `developer`, `viewer` roles), keeping globally unique app slugs and seamless migration of existing apps.
- **Platform OIDC & Feishu OAuth2 Login**: Configure generic OIDC providers (e.g. Logto, Keycloak — full Discovery + ES256/ES384/ES512/RS*/EdDSA JWKS + PKCE `S256`) and Feishu OAuth2 via Admin UI or environment bootstrap; login strictly handles identity + profile/avatar sync (`ToolBay.auth.getUser()` exposes `{ id, name, handle, avatar }`).
- **Reusable Notification Channels & Cron/Event Rules**: Define encrypted, reusable Connections (`user` / `workspace` / `platform` scopes — Feishu custom group bot webhook with HMAC signing & interactive cards, generic webhook, extensible to Feishu app bot) and attach timezone-aware 5-field Cron or Event notification rules with safe `{{...}}` templates, optional KV/table summaries, synchronous test send, delivery logs, and default-deny SSRF protection.
- **Signed Outbound Webhooks**: Subscribe external workflows to `row.*`, `kv.updated`, `action.executed`, and `feedback.created` events with HMAC-SHA256 signatures (`X-ToolBay-Signature: sha256=<hex>` over `<timestamp>.<rawBody>`), delivery history, synchronous test pings, and built-in SSRF protection.
- **Sandbox Auth, Versioned Blob Hosting & Safe GitHub Proxy**: Built-in sandbox identity helpers (`ToolBay.auth` with avatar passthrough), owner-bound immutable `.zip`/`.tar.gz`/`.tgz` package releases (`ToolBay.blobs`, public `/_blobs/{slug}/{pkg}/versions.json`, `toolbay blobs ls|rm`), and an opt-in cached GitHub metadata proxy (`ToolBay.proxy.githubRepo`, gated by `--proxy-allow`).
- **Controlled Sharing & Graceful Sunset**: Support `public` or `private` (link-only) visibility, `4–32` char passcodes, data read-only mode, opt-in remixing (`allow_remix`), and a 4-stage lifecycle (`active`, `archived`, `sunsetting`, `offline`) with Shadow DOM notices and `409` delete protection.
- **Built-in Analytics & Versioned Feedback**: Automatic PV/UV tracking, custom `ToolBay.track(event)` funnels, and version-scoped `ToolBay.feedback()` workflows (`open` / `resolved`).
- **AI-Native CLI (`v0.14.0`), 5 Golden Templates, Progressive Skill & MCP**: First-class zero-dependency `toolbay` CLI with browser OAuth2 PKCE / headless `--device` flow, 5 AI-first ready-to-deploy templates (`spa-crud`, `ai-chat`, `webhook-bot`, `mcp-hub`, `sync-dashboard`), declarative `toolbay.json` function/workflow sync, canonical progressive Agent Skill (`SKILL.md` + `references/*.md`) for Claude Code / Cursor / Codex / Antigravity, and Streamable HTTP MCP servers (`/mcp` and `/mcp/{slug}`).
- **Built-in SEO, Cached Thumbnails & Social Discovery**: Per-app `allow_index` controls, prioritized `canonical`, dynamic `1200×630` PNG/SVG Open Graph cards (`/_sdk/og/{slug}.png`), version-cached CAS card thumbnails (`PNG`/`JPG`/`WebP` with `immutable` caching, local CLI Chrome auto-capture, and on-demand live card preview), `/robots.txt`, dynamic `/sitemap.xml`, server-rendered `/explore` topic hub, and strict `noindex` isolation for private or sunsetting apps.
- **Built-in PWA Support (Studio & Micro-Apps)**: Both ToolBay Studio and every hosted micro-app automatically ship web app manifests (`manifest.webmanifest`), Service Workers (`sw.js`) with offline fallback, adaptive/maskable icons, CSP `worker-src`/`manifest-src` support, and the `ToolBay.pwa` install helper API (`isStandalone()`, `canInstall()`, `promptInstall()`, `onInstallable()`).
- **Production Single-Node Ops**: Batched analytics writes, CAS orphan garbage collection, SQLite `VACUUM INTO` hot backups (`toolbay admin status|gc|backup` and Admin Web UI **系统存储与维护**), plus built-in PoW / Cloudflare Turnstile anti-spam and optional invite-only quotas.

---

## Micro-App Boundary Charter & Architecture Overview

ToolBay is an **AI-native micro-app platform** built on a single Go binary + SQLite — not a container/K8s PaaS. An app fits natively inside ToolBay when it passes three tests: (1) short-lived compute (`<= 30s` request / `<= 120s` job) or single-request streaming, (2) 100% externalized state (`KV`/`Table`/`Blobs`/`Secrets`), and (3) Web/HTTP/JSON/MCP orchestration with zero OS subprocess execution.

| Layer | Capability | Typical Apps |
| :--- | :--- | :--- |
| **`L0` Static / Browser Wasm** | Zero-backend HTML or Vite/React/Tailwind + browser Wasm (`--cross-origin-isolated` opt-in) | Calculators, charts, local PDF/media tools, internal handbooks |
| **`L1` Data + Declarative API** | `ToolBay.kv`/`table`/`auth`/`blobs` + `toolbay.api.json` + `/mcp/{slug}` (`spa-crud`) | Team boards, forms, catalogs, submission/approval workflows |
| **`L2` Scheduled Sync** | Isolated Wazero/QuickJS cron scripts (`toolbay job`) + `notify` cards (`sync-dashboard`) | Periodic external HTTP sync, scheduled reports, anomaly alerts |
| **`L3` Request Functions & Stream Proxy** | `/_fn/{slug}/*`, `ctx.crypto`, `ctx.conn(name)`, zero-copy Go `ctx.proxyStream`, `kind: "script"` MCP & `mcp_gateway` (`ai-chat`, `webhook-bot`, `mcp-hub`) | Streaming AI assistants, Feishu/GitHub webhook bots, remote Streamable HTTP MCP hubs |
| **`L4` Durable Workflows** | SQLite step journal (`step.run` / `step.sleep` / `step.waitForEvent`, 0 idle RAM) (`toolbay wf`) | Multi-hour delayed follow-ups, human-approval flows |
| **Outside Sandbox (`Tier 2` External)** | Host separately and bridge via `conn` (`upstream_mcp`, `llm_provider`, `external_http`) | Local `stdio` MCPHub (`npx`/`uvx`), Playwright, Python/ML, FFmpeg, persistent WebSockets |

```mermaid
flowchart LR
    Creator["Creator / AI Agent<br/>(Browser, toolbay CLI, MCP)"] -->|":6080 HTTPS / HTTP"| Console["Control Plane (:6080)<br/>Studio UI · Auth & OAuth2 · Management API · /mcp · /mcp/{slug}"]
    Viewer["End User / Webhook<br/>(Browser, Feishu, GitHub)"] -->|":6081 or *.app.domain"| Sandbox["Isolated Sandbox (:6081)<br/>Cookieless App Runtime · /_sdk/ · /_data/{slug}/* · /_fn/{slug}/*"]
    Console --> Store["/pb_data<br/>SQLite (data.db) + CAS Blobs (cas/)"]
    Sandbox --> Store
```

| Port | Role | Key Routes |
| :--- | :--- | :--- |
| **`6080`** | **Control Plane & Studio** | `/` (ToolBay Studio), `/_/` (PocketBase Admin), `/api/toolbay/*`, `/api/v2/apps/{slug}/*`, `/mcp`, `/mcp/{slug}`, `/skills/toolbay/SKILL.md`, `/downloads/toolbay-cli.tgz` |
| **`6081`** | **Cookieless Sandbox Runtime** | `/t/{slug}/`, `/t/{slug}/v/{version}/`, custom/wildcard domains, `/_sdk/toolbay.js`, `/_sdk/favicon.png`, `/_sdk/logo.png`, `/_data/{slug}/*`, `/_fn/{slug}/*` |

All metadata, structured tables, analytics, and immutable static assets live inside a single persistent directory (`TOOLBAY_DATA_DIR`, default `./pb_data` or `/pb_data` in Docker).

---

## Quick Start

### Option 1: One-Click Launch (PocketBase + ToolBay) *(Recommended)*

Spin up the full dual-container stack (**PocketBase** auth backend + **ToolBay** Studio & Sandbox) with auto-generated secrets, health checks, and port conflict detection using any of the three methods below:

**1. Zero-Clone One-Click Script** (macOS & Linux, no `git clone` required):

```bash
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash
```

Pass custom ports, standalone mode, or private/intranet registry mirror images with `-s --`:

```bash
# Override images for intranet mirrors and customize ports
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash -s -- \
  --pb-image registry.example.com/mirror/pocketbase:latest \
  --toolbay-image registry.example.com/mirror/toolbay:latest \
  --port 6080 --sandbox-port 6081 --pb-port 8090

# Manage lifecycle locally (status | logs | stop | restart | upgrade | down)
./scripts/up.sh status --dir ./toolbay-stack
./scripts/up.sh upgrade --dir ./toolbay-stack
```

**2. Via `toolbay` CLI**:

```bash
npm install -g toolbay-cli
toolbay stack up
# Also: toolbay stack status | logs | upgrade | stop | down
```

**3. Via `docker-compose.pb.yml` (Cloned Repository)**:

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay

cp deploy/.env.example .env
# Edit .env and set a strong TOOLBAY_ADMIN_PASSWORD

docker compose -f docker-compose.pb.yml up -d
# Or using Makefile shortcuts: make up-stack / make status-stack / make down-stack
```

Once running, open:
- **ToolBay Studio**: `http://localhost:6080`
- **Built-in Showcase Apps (Sandbox)**: `http://localhost:6081/t/home/` and `http://localhost:6081/t/lab/`
- **PocketBase Admin**: `http://localhost:8090/_/`

> **Tip**: Prefer a single-container deployment without an external PocketBase container? Pass `--mode standalone` to `scripts/up.sh` / `toolbay stack up`, or use Option 2 below.

### Option 2: Standalone Docker Compose / Docker Run

Run ToolBay standalone with its built-in SQLite auth using the root [`docker-compose.yml`](docker-compose.yml):

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay

cp deploy/.env.example .env
# Edit .env and set a strong TOOLBAY_ADMIN_PASSWORD

docker compose up -d
```

Or pull and run directly with Docker:

```bash
docker run -d \
  --name toolbay \
  -p 6080:6080 \
  -p 6081:6081 \
  -e TOOLBAY_ADMIN_EMAIL=admin@toolbay.local \
  -e TOOLBAY_ADMIN_PASSWORD=change-me-strong-password \
  -v toolbay_data:/pb_data \
  ghcr.io/sivan757/toolbay:latest
```

Once running, open:
- **ToolBay Studio**: `http://localhost:6080`
- **PocketBase Admin**: `http://localhost:6080/_/`
- **Built-in Showcase Apps**: `http://localhost:6081/t/home/` and `http://localhost:6081/t/lab/`

For production TLS and wildcard subdomain origin isolation (`https://{slug}.app.tools.example.com`), see [`deploy/Caddyfile.example`](deploy/Caddyfile.example) and [`deploy/docker-compose.yml`](deploy/docker-compose.yml).

### Option 3: Prebuilt Binary

Download the prebuilt archive for your platform from [GitHub Releases](https://github.com/Sivan757/toolbay/releases), extract it, and run:

```bash
export TOOLBAY_ADMIN_EMAIL=admin@toolbay.local
export TOOLBAY_ADMIN_PASSWORD=change-me-strong-password
export TOOLBAY_DATA_DIR=./pb_data

./toolbay
```

ToolBay starts the Control Plane on `:6080` and the Sandbox Runtime on `:6081` automatically.

### Option 4: Build from Source

Requires Go (see [`go.mod`](go.mod)) and Node.js `>= 18`:

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay

# Build using Makefile (syncs CLI/Skill, builds web/, compiles binary)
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

### Option 5: AI Agent CLI & `/toolbay` Skill

Install `toolbay-cli` globally from npm or directly from your running ToolBay server (works in air-gapped intranets):

```bash
# Install from npm
npm install -g toolbay-cli

# Or install directly from your self-hosted ToolBay instance
npm install -g https://<your-host>/downloads/toolbay-cli.tgz

# Authenticate via browser OAuth2 (PKCE) — or add --device in headless/SSH terminals
toolbay login --server https://<your-host>

# Install the /toolbay Skill into Claude Code, Cursor, Codex, and Antigravity
toolbay skill install --agent all

# Deploy a single HTML file or build directory (and pull clean source later to iterate)
toolbay deploy ./dist --slug weekly-report --name "Weekly Report" --passcode 8899
toolbay pull weekly-report -o ./weekly-report-src
```

---

## `window.ToolBay` Runtime SDK

Hosted HTML pages do not need any `<script>` tag or backend boilerplate — the sandbox injects `window.ToolBay` and a default favicon automatically:

```js
// 1. Runtime & lifecycle context
const info = ToolBay.info();
// { slug, toolName, version, readOnly, preview, apiBase, lifecycle }

// 2. Key-Value storage (tool-scoped)
await ToolBay.kv.set('settings', { cutoff: '11:45' });
const settings = await ToolBay.kv.get('settings');

// 3. Structured Table CRUD + CSV/JSON export
const orders = ToolBay.table('orders');
const row = await orders.add({ member: 'Alice', item: 'Noodles', price: 32 });
const rows = await orders.list(100);
await orders.update(row.id, { paid: true });
await orders.remove(row.id);
window.open(orders.exportUrl('csv'), '_blank');

// 4. Custom analytics & versioned feedback
ToolBay.track('submit');
await ToolBay.feedback({ kind: 'idea', rating: 5, content: 'Add date filter' });

// 5. Request Functions (/_fn/{slug}/*) & zero-copy SSE / Streamable HTTP streaming
const status = await ToolBay.fn.call('/gateway/status', { method: 'GET' });
await ToolBay.fn.stream('/chat', {
  json: { messages: [{ role: 'user', content: 'Hello!' }] },
  onEvent: (ev) => console.log(ev.data),
});

// 6. Sandbox auth (includes avatar synced from OIDC/Feishu), versioned blob releases & safe cached GitHub proxy
const user = await ToolBay.auth.getUser(); // { id, name, handle, avatar } | null
await ToolBay.blobs.upload('my-pkg', '1.0.0', archiveFile);
const versions = await ToolBay.blobs.versions('my-pkg');
const repo = await ToolBay.proxy.githubRepo('Sivan757', 'toolbay'); // requires --proxy-allow
```

<details>
<summary>Optional MCP Server Setup (<code>POST /mcp</code> &amp; Per-App <code>POST /mcp/{slug}</code>)</summary>

ToolBay exposes both a global Streamable HTTP JSON-RPC 2.0 MCP endpoint at `/mcp` (supporting read, write, and action tools) and dedicated per-app semantic MCP endpoints at `/mcp/{slug}` (generated from `toolbay.api.json` and app tables; run `toolbay api mcp <slug>` for a ready-to-paste snippet):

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

## Configuration Reference

All settings are configured via environment variables (see [`internal/config/config.go`](internal/config/config.go) and [`deploy/.env.example`](deploy/.env.example)):

| Variable | Default | Description |
| :--- | :--- | :--- |
| `TOOLBAY_PORT` | `6080` | Control Plane HTTP port (Studio UI, REST API, `/_/` admin, `/mcp`). |
| `TOOLBAY_SANDBOX_PORT` | `6081` | Isolated Sandbox HTTP port for hosted micro-apps and `/_data/*`. |
| `TOOLBAY_SANDBOX_BASE_URL` | `""` | Explicit public sandbox base URL (e.g. `https://sandbox.example.com`). |
| `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` | `""` | Wildcard domain for per-app origin isolation (`https://{slug}.<domain>/`). |
| `TOOLBAY_STUDIO_URL` | `""` | Public Studio URL; auto-derived when `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` starts with `app.`. |
| `TOOLBAY_AUTH_PB_URL` | `""` | Optional external PocketBase URL for shared user auth; uses built-in local users if empty. |
| `TOOLBAY_DATA_DIR` | `./pb_data` | Persistent storage path for SQLite (`data.db`) and CAS blobs (`cas/`). Container default: `/pb_data`. |
| `TOOLBAY_ADMIN_EMAIL` | `admin@toolbay.local` | Initial PocketBase superuser & default ToolBay admin email. |
| `TOOLBAY_ADMIN_PASSWORD` | *(dev fallback)* | Initial admin password. **Always set a strong password in production.** |
| `TOOLBAY_SECRET` | *(auto-generated)* | HMAC signing secret; auto-generated and saved in `<TOOLBAY_DATA_DIR>/.toolbay_secret` if empty. |
| `TOOLBAY_SEED_DEMOS` | `true` | Seed built-in micro-apps (`home`, `lab`, `terms`, `privacy`) on first bootstrap. |
| `TOOLBAY_MAX_TOOLS_PER_USER` | `5` | Default micro-app quota per user (`0` = unlimited; overridable in Admin UI). |
| `TOOLBAY_MAX_VERSIONS_PER_TOOL` | `3` | Retained immutable versions per micro-app (`0` = unlimited; active version always preserved). |
| `TOOLBAY_REQUIRE_INVITE` | `false` | Require an invite code during user registration (`true` / `false`). |
| `TOOLBAY_TURNSTILE_SITE_KEY` | `""` | Cloudflare Turnstile site key; built-in PoW challenge is used when unset. |
| `TOOLBAY_TURNSTILE_SECRET_KEY` | `""` | Cloudflare Turnstile secret key (must be set together with `TOOLBAY_TURNSTILE_SITE_KEY`). |
| `TOOLBAY_CUSTOM_DOMAINS` | `""` | Comma-separated `host=slug` mappings to bind custom domains directly to specific apps. |
| `TOOLBAY_GITHUB_TOKEN` | `""` | Optional GitHub Personal Access Token to raise rate limits for `GET /_proxy/github/repos/{owner}/{repo}`. |
| `TOOLBAY_MAX_BLOB_BYTES` | `15728640` *(15 MiB)* | Optional max archive size in bytes per `ToolBay.blobs` release upload. |
| `TOOLBAY_MAX_BLOB_TOTAL_BYTES` | `209715200` *(200 MiB)* | Optional total `ToolBay.blobs` storage cap in bytes per tool. |
| `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS` | `false` | Allow outbound webhooks & user notification connections to target loopback/private/RFC1918 IPs (`false` enforces SSRF protection; does not block platform OIDC IdPs). |
| `TOOLBAY_OIDC_SLUG` | `oidc` | Env-bootstrapped OIDC/OAuth2 provider slug (callback URI: `{TOOLBAY_STUDIO_URL}/api/toolbay/auth/oidc/{slug}/callback`). |
| `TOOLBAY_OIDC_NAME` | `SSO 登录` | Display label for the env-bootstrapped SSO button. |
| `TOOLBAY_OIDC_TYPE` | `oidc` | Provider protocol: `oidc` (generic OIDC Discovery/JWKS, e.g. Logto) or `feishu` (Feishu OAuth2). |
| `TOOLBAY_OIDC_ISSUER` | `""` | OIDC Issuer URL (e.g. `https://sso.example.com/oidc`). Triggers env bootstrap when paired with Client ID/Secret. |
| `TOOLBAY_OIDC_CLIENT_ID` | `""` | OIDC / Feishu OAuth2 Client ID / App ID. |
| `TOOLBAY_OIDC_CLIENT_SECRET` | `""` | OIDC / Feishu OAuth2 Client Secret / App Secret (stored encrypted via AES-256-GCM derived from `TOOLBAY_SECRET`). |
| `TOOLBAY_OIDC_SCOPES` | `openid profile email` | Space-separated OAuth2/OIDC scopes. |
| `TOOLBAY_OIDC_AUTO_REGISTER` | `true` | Automatically provision user profile & personal workspace on first external login. |
| `TOOLBAY_OIDC_AUTO_LINK_EMAIL` | `true` | Automatically link to an existing user when IdP returns a verified email (`email_verified=true`). |
| `TOOLBAY_OIDC_ADMIN_EMAILS` | `""` | Comma-separated email allowlist granted `platform_admin` on OIDC login. |
| `TOOLBAY_OIDC_ADMIN_ROLES` | `""` | Comma-separated OIDC `roles` claim values granted `platform_admin` on login. |
| `TOOLBAY_OIDC_PROVIDERS_JSON` | `""` | Optional JSON array to bootstrap multiple OIDC/Feishu providers simultaneously. |
| `TOOLBAY_DISABLE_PASSWORD_LOGIN` | `false` | Hide standard email/password form in Studio UI and show only OIDC login buttons. |
| `TOOLBAY_SESSION_TTL_HOURS` | `168` | Studio Session JWT lifetime in hours (default 7 days). |
| `TOOLBAY_NOTIFY_TICK_SECONDS` | `15` | Cron notification scheduler polling interval in seconds (`5..60`). |
| `TOOLBAY_RUNTIME_PROFILE` | `strict` | Runtime policy profile: `strict` (public default) or `intranet` (relaxed quotas & workspace `developer` script access). |
| `TOOLBAY_JOBS_ENABLED` | `true` | Enable sandboxed scheduled JS jobs (`wazero` + QuickJS WebAssembly). |
| `TOOLBAY_JOBS_MIN_INTERVAL_MINUTES` | `15` *(intranet: `1`)* | Minimum allowed interval between consecutive cron triggers. |
| `TOOLBAY_JOBS_MAX_CONCURRENT` | `2` *(intranet: `4`)* | Maximum concurrent job executions across the server. |
| `TOOLBAY_JOBS_MAX_MEMORY_MB` | `32` | Hard Wasm linear memory ceiling per job run in MiB (`16..256`). |
| `TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS` | `120` | Hard timeout ceiling per job run in seconds (`10..300`; default `60`). |
| `TOOLBAY_JOBS_MAX_PER_TOOL` | `3` *(intranet: `10`)* | Maximum scheduled jobs per micro-app. |
| `TOOLBAY_JOBS_TICK_SECONDS` | `15` | Scheduled jobs cron polling interval in seconds (`5..60`). |
| `TOOLBAY_FN_ENABLED` | `true` | Enable request-triggered functions (`/_fn/{slug}/*`) and `kind: "script"` MCP actions. |
| `TOOLBAY_FN_MAX_CONCURRENT` | `8` *(intranet: `16`)* | Realtime function concurrency pool size (physically isolated from jobs/workflows). |
| `TOOLBAY_FN_MAX_MEMORY_MB` | `32` *(intranet: `64`)* | Hard Wasm linear memory ceiling per function call in MiB. |
| `TOOLBAY_FN_MAX_TIMEOUT_SECONDS` | `30` *(intranet: `60`)* | Hard timeout ceiling per function call in seconds (default `15`). |
| `TOOLBAY_FN_MAX_PER_TOOL` | `10` *(intranet: `30`)* | Maximum request functions per micro-app. |
| `TOOLBAY_STREAM_IDLE_TIMEOUT_SECONDS` | `60` | Idle read timeout for Go-host zero-copy `ctx.proxyStream` streams. |
| `TOOLBAY_STREAM_MAX_DURATION_SECONDS` | `300` | Hard max wall-clock duration for Go-host zero-copy `ctx.proxyStream` streams. |
| `TOOLBAY_WORKFLOW_ENABLED` | `true` | Enable SQLite-durable workflows (`step.run`/`step.sleep`/`step.waitForEvent`). |
| `TOOLBAY_WORKFLOW_MAX_PER_TOOL` | `5` *(intranet: `20`)* | Maximum durable workflows per micro-app. |
| `TOOLBAY_WORKFLOW_MAX_CONCURRENT` | `2` *(intranet: `4`)* | Maximum concurrent workflow step executions. |

> Intranet host authorization uses a two-tier model: platform admins maintain the global private host pool in **Admin Panel → Platform Settings** (`platform_private_host_allowlist` / `jobs_private_host_allowlist`) and grant per-workspace subsets via `toolbay ws private-hosts set`. Cloud metadata (`169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254`, `100.100.100.200`, `metadata.google.internal`) and loopback targets are always hard-blocked.

---

## Backup & Maintenance

ToolBay v0.4+ ships built-in single-node storage inspection, orphan cleanup, and safe hot backups without stopping the server:

```bash
# Inspect SQLite size, CAS blob count/footprint, and pending analytics queue
toolbay admin status --json

# Run CAS orphan garbage collection (removes unreferenced blobs safely)
toolbay admin gc --json

# Create a consistent SQLite hot backup via VACUUM INTO
toolbay admin backup --json
```

Administrators can also trigger status checks, CAS GC, and hot backups directly from the Studio Admin Panel under **系统存储与维护** (System Storage & Maintenance), or back up the entire `TOOLBAY_DATA_DIR` directory at rest.

---

## Project Documentation

- [中文文档 (Chinese README)](README_zh.md)
- [Contributing Guide](CONTRIBUTING.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)
- [Release & Versioning Policy](RELEASING.md)
- [Security Policy](SECURITY.md)
- [Product Roadmap](ROADMAP.md)
- [Architecture Decision Records (ADRs)](docs/adr/README.md)
- [Bilingual Changelog (English / 中文)](CHANGELOG.md)

## License

[MIT](LICENSE)
