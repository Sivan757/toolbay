# ToolBay (兔贝) Repository Agent Guidelines (`AGENTS.md`)

All AI coding agents working on **兔贝 ToolBay** MUST follow this guide.

## 1. Repository Architecture Map

| Directory / File | Responsibility |
| --- | --- |
| `cmd/toolbay/` & `internal/` | Go backend built on PocketBase (`v0.40.6`): schema (`internal/schema/`), core & lifecycle services (`internal/service/tools.go`, `lifecycle.go`), management REST API (`internal/api/management.go`), isolated sandbox server + runtime `/_data/` & `/_sdk/` APIs (`internal/api/sandbox.go`), sandbox SDK (`internal/api/sdk.js`), sandbox icon/logo assets (`internal/api/favicon.png`, `favicon.ico`, `brand-logo.png`), security scanner/CSP (`internal/scanner/`), official embedded apps (`internal/seed/demos/{home,lab,terms,privacy}.html`), MCP server (`internal/mcp/`). |
| `web/` | React 19 + Vite + Tailwind v4 Studio UI (`src/types.ts`, `src/api.ts`, `src/components/`, `src/App.tsx`, `public/{brand-logo.png,favicon*.png,favicon.ico,apple-touch-icon.png}`). Production builds compile into `internal/webui/dist/`. |
| `cli/` | Publishable zero-dependency Node ESM package (`toolbay-cli`): `package.json`, `bin/toolbay.mjs`, `src/*.mjs`, `test/*.test.mjs`, `README.md`. |
| `skills/toolbay/SKILL.md` | **Canonical Agent Skill source.** Never edit `cli/skills/toolbay/SKILL.md` or `internal/skills/SKILL.md` directly — always edit `skills/toolbay/SKILL.md` and sync via `./scripts/sync-cli.sh`. |
| `internal/skills/` | Go-embedded distribution copies (`SKILL.md`, `toolbay-cli.tgz`) served at `/skills/toolbay/SKILL.md` and `/downloads/toolbay-cli.tgz`. Synced ONLY via `./scripts/sync-cli.sh`. |
| `scripts/sync-cli.sh` | Copies `skills/toolbay/SKILL.md` to `cli/skills/toolbay/SKILL.md` & `internal/skills/SKILL.md`, and packs `cli/` into `internal/skills/toolbay-cli.tgz`. |
| `scripts/extract-release-notes.sh` | Validates bilingual (`English` + `中文`) release entries in `CHANGELOG.md` and extracts release notes for GitHub Releases. |
| `deploy/` | Dockerfiles, `.env.example`, `docker-compose.yml`, `Caddyfile.example`. |
| `.notebook/` *(local-only)* | Private local engineering notebook (`decisions.md`, `memory.md`, `mistakes.md`) ignored by `.gitignore` and `.dockerignore`. Created locally on demand if absent (`README.md` describes format). |

---

## 2. Local Engineering Notebook Protocol (`.notebook/`)

To avoid repeating mistakes and keep internal engineering context out of public user-facing surfaces:

1. **Read First (On Non-Trivial Changes / Deploys / Debugging)**:
   - Check if `.notebook/decisions.md`, `.notebook/memory.md`, or `.notebook/mistakes.md` exist in the workspace, and read them before editing architecture, deploy configs, public copy, or sandbox security logic.
2. **Record New Lessons**:
   - Whenever you make an important architectural/product decision, uncover a durable environment constraint, or resolve a non-trivial bug/regression, append a concise dated entry (`YYYY-MM-DD`) to `.notebook/decisions.md`, `.notebook/memory.md`, or `.notebook/mistakes.md`.
3. **Strict Isolation Rules**:
   - **Never commit `.notebook/`** (verify it remains git-ignored; never run `git add -f .notebook`).
   - **Never write secrets** (passwords, API tokens, Turnstile secrets, private keys) into `.notebook/`.
   - **Never leak internal notes to users**: keep engineering internals inside `.notebook/` — do not surface low-level architecture notes or internal caveats into `home.html`, legal pages (`terms`/`privacy`), or public UI copy.

---

## 3. Hard Rule: Feature, Web, SDK, CLI & Skill Synchronization

Whenever you add, extend, or modify ANY user-facing or developer-facing capability (for example: **Trace**, **KB / Knowledge Base**, **Storage / File Hosting**, Analytics, Feedback, Lifecycle/Remix, Custom Domains, Quotas, Sharing, Auth, Sandbox SDK methods, or new API routes), **do NOT consider the task complete until every applicable layer below is updated in the same change:**

1. **Backend & Runtime SDK (`internal/`, `internal/api/sdk.js`)**
   - Schema migrations (`internal/schema/schema.go`) and service logic (`internal/service/`).
   - Management endpoints (`internal/api/management.go`), Sandbox runtime endpoints (`internal/api/sandbox.go`), and `window.ToolBay` JS SDK helpers (`internal/api/sdk.js`).
   - Enforce security baselines (CSP directives, `Permissions-Policy`, `RequireManage`/`RequireAdmin`, IP rate limits, storage quotas, read-only/lifecycle guards, clean cascade deletion in `DeleteTool`).
2. **Studio Web UI (`web/`)**
   - Sync TypeScript contracts (`web/src/types.ts`, `web/src/api.ts`) and UI views (`CreatorConsoleView.tsx`, `ToolWorkspace.tsx`, `PublishSheet.tsx`, `AdminPanelView.tsx`, etc.).
3. **CLI (`cli/`)**
   - Mirror the capability in `cli/src/api.mjs` and `cli/bin/toolbay.mjs` (both human-readable output and `--json` mode).
   - Update `printHelp()`, `printSDKGuide()`, and `cli/README.md` with exact flags, return fields, and enum values.
   - Add or update unit tests in `cli/test/cli.test.mjs`.
   - Bump `cli/package.json` patch/minor version whenever CLI commands, flags, or SDK methods change.
4. **Canonical Progressive Agent Skill (`skills/toolbay/SKILL.md` + `references/*.md`)**
   - Keep `skills/toolbay/SKILL.md` as an ultra-lean bootstrap index (~2 KB, routing table + golden path + truncation sentinel) and place detailed feature reference modules in `skills/toolbay/references/*.md` (`install-and-auth`, `sdk-and-app`, `api-mcp-webhooks`, `ops-lifecycle-stack`) so AI agents only load context needed for the current task (locally or live via `/skills/toolbay/references/{name}.md` & `toolbay skill show <topic>`).
   - Update the matching reference file (and routing table in `skills/toolbay/SKILL.md` if adding a topic) with:
     - Exact `window.ToolBay.*` method signatures, parameter shapes, and valid enum values.
     - New/updated `toolbay ...` CLI commands, flags, and `--json` examples.
     - Updated quotas, size/rate limits, or runtime constraints (e.g., max tools, max versions, max file/row/KV limits).
     - Updated Agent workflow steps if AI coding agents should use the capability automatically (for example: storing assets via `ToolBay.storage`, logging traces, querying KB, or wiring `ToolBay.track()`).
5. **Rebuild & Sync Embedded Distribution (`./scripts/sync-cli.sh`)**
   - Always run `./scripts/sync-cli.sh` before compiling Go or committing so `/skills/toolbay/SKILL.md`, `/skills/toolbay/references/*.md`, `/skills/toolbay/manifest.json`, and `/downloads/toolbay-cli.tgz` inside the binary stay in parity with `skills/` and `cli/`.
6. **Repository Docs, Config Templates & Bilingual Changelog**
   - Update `README.md`, `README_zh.md`, and `deploy/.env.example` when adding new environment variables or major capabilities.
   - Update `CHANGELOG.md` with **both `### English` and `### 中文`** subsections for any release or user-facing milestone (per `RELEASING.md`), and keep both languages parity-checked.

---

## 4. Mandatory Holistic Pre-Done Audit

Before committing, deploying, or reporting a task as complete, perform this whole-project consistency check:

1. **Cross-Layer Contract & Enum Parity Check**:
   - Verify URL paths, JSON request/response keys, query params, enums (e.g. `visibility`, `feedback.kind`, `lifecycle_status`, `quota`, `allow_index`), and limits match identically across Go (`internal/api/`, `internal/service/`), Sandbox SDK (`internal/api/sdk.js`), Frontend (`web/src/types.ts`, `web/src/api.ts`), CLI (`cli/src/api.mjs`, `cli/bin/toolbay.mjs`), and Skill docs (`skills/toolbay/SKILL.md`).
2. **All Build & Test Gates Must Pass (`exit 0`)**:
   ```bash
   ./scripts/sync-cli.sh
   ./scripts/extract-release-notes.sh --check
   (cd web && npm run build)
   git checkout -- internal/webui/dist/.gitkeep
   (cd cli && npm test)
   go vet ./...
   go test -race -count=1 ./...
   ```
3. **Clean Workspace Hygiene**:
   - Check `git status` before committing: confirm `.notebook/`, `.env`, credentials, private keys, and `*.tsbuildinfo` files are NOT tracked/staged, and confirm `internal/webui/dist/.gitkeep` was not deleted by Vite's build step.

---

## 5. Operational, Brand & Copy Guardrails

- **Brand & Aesthetic System**: Brand identity is **兔贝 ToolBay** (`兔贝官方`). Follow the **Notion × Arc** warm porcelain palette (`#FAF8F5` canvas, `#FFFFFF` cards, `#E8E4DC` hairlines, `#171615` primary ink, `#2347E5` cobalt, `#F26430` coral, `#10B981` mint), minimum `13px` (`.t-sm`) typography, and verify desktop (`1440×900`) and mobile (`390×844`) layouts have zero horizontal overflow. Use the sculpted studio logo assets (`brand-logo.png` / `/_sdk/logo.png`, never crude hand-drawn SVG brand marks).
- **User-First Public Copy**: Public pages (`home.html`, `terms.html`, `privacy.html`, auth/landing copy) must speak clearly from the user's perspective without exposing internal architecture/security jargon or using `"窥视"`.
- **Official Demo Sandbox Invariants**: `internal/seed/demos/*.html` must contain zero literal `http://`/`https://` URLs and pass `internal/scanner` with `0` warnings.
- **Deployment & Host Isolation**: Preserve environment-specific remote compose overrides (`extra_hosts`) when deploying; keep private server/infrastructure specifics inside git-ignored `.notebook/memory.md` and never disturb unrelated co-hosted services or expose `auth_pb_host`, API tokens, Turnstile secrets, or passwords in public responses or logs.
