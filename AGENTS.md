# ToolBay Repository Agent Guidelines (`AGENTS.md`)

All AI coding agents working on ToolBay MUST follow this guide.

## 1. Repository Architecture Map

| Directory / File | Responsibility |
| --- | --- |
| `cmd/toolbay/` & `internal/` | Go backend built on PocketBase (`v0.40.6`): schema (`internal/schema/`), business logic (`internal/service/`), management REST API (`internal/api/management.go`), isolated sandbox server + runtime `/_data/` APIs (`internal/api/sandbox.go`), sandbox SDK (`internal/api/sdk.js`), security scanner/CSP (`internal/scanner/`), MCP server (`internal/mcp/`). |
| `web/` | React 19 + Vite + Tailwind v4 Studio UI (`src/types.ts`, `src/api.ts`, `src/components/`, `src/App.tsx`). Production builds compile into `internal/webui/dist/`. |
| `cli/` | Publishable zero-dependency Node ESM package (`toolbay-cli`): `package.json`, `bin/toolbay.mjs`, `src/*.mjs`, `test/*.test.mjs`, `README.md`. |
| `skills/toolbay/SKILL.md` | **Canonical Agent Skill source.** Never edit `cli/skills/toolbay/SKILL.md` or `internal/skills/SKILL.md` directly — always edit `skills/toolbay/SKILL.md` and sync via `./scripts/sync-cli.sh`. |
| `internal/skills/` | Go-embedded distribution copies (`SKILL.md`, `toolbay-cli.tgz`) served at `/skills/toolbay/SKILL.md` and `/downloads/toolbay-cli.tgz`. Synced ONLY via `./scripts/sync-cli.sh`. |
| `scripts/sync-cli.sh` | Copies `skills/toolbay/SKILL.md` to `cli/skills/toolbay/SKILL.md` & `internal/skills/SKILL.md`, and packs `cli/` into `internal/skills/toolbay-cli.tgz`. |
| `scripts/deploy-tencent.sh` | Runs `sync-cli.sh`, builds `web/`, cross-compiles `linux/amd64`, and deploys to `tencent-4c4g` while preserving remote `docker-compose.yml`. |
| `deploy/` | Dockerfiles, `.env.example`, `docker-compose.yml`, `Caddyfile.example`. |

---

## 2. Hard Rule: Feature, Web, SDK, CLI & Skill Synchronization

Whenever you add, extend, or modify ANY user-facing or developer-facing capability (for example: **Trace**, **KB / Knowledge Base**, **Storage / File Hosting**, Analytics, Feedback, Quotas, Sharing, Auth, Sandbox SDK methods, or new API routes), **do NOT consider the task complete until every applicable layer below is updated in the same change:**

1. **Backend & Runtime SDK (`internal/`, `internal/api/sdk.js`)**
   - Schema migrations (`internal/schema/schema.go`) and service logic (`internal/service/`).
   - Management endpoints (`internal/api/management.go`), Sandbox runtime endpoints (`internal/api/sandbox.go`), and `window.ToolBay` JS SDK helpers (`internal/api/sdk.js`).
   - Enforce security baselines (CSP directives, `Permissions-Policy`, `RequireManage`/`RequireAdmin`, IP rate limits, storage quotas, read-only guards, clean cascade deletion in `DeleteTool`).
2. **Studio Web UI (`web/`)**
   - Sync TypeScript contracts (`web/src/types.ts`, `web/src/api.ts`) and UI views (`CreatorConsoleView.tsx`, `ToolWorkspace.tsx`, `PublishSheet.tsx`, `AdminPanelView.tsx`, etc.).
3. **CLI (`cli/`)**
   - Mirror the capability in `cli/src/api.mjs` and `cli/bin/toolbay.mjs` (both human-readable output and `--json` mode).
   - Update `printHelp()`, `printSDKGuide()`, and `cli/README.md` with exact flags, return fields, and enum values.
   - Add or update unit tests in `cli/test/cli.test.mjs`.
   - Bump `cli/package.json` patch/minor version whenever CLI commands, flags, or SDK methods change.
4. **Canonical Agent Skill (`skills/toolbay/SKILL.md`)**
   - Update `skills/toolbay/SKILL.md` with:
     - Exact `window.ToolBay.*` method signatures, parameter shapes, and valid enum values.
     - New/updated `toolbay ...` CLI commands, flags, and `--json` examples.
     - Updated quotas, size/rate limits, or runtime constraints (e.g., max tools, max versions, max file/row/KV limits).
     - Updated Agent workflow steps if AI coding agents should use the capability automatically (for example: storing assets via `ToolBay.storage`, logging traces, querying KB, or wiring `ToolBay.track()`).
5. **Rebuild & Sync Embedded Distribution (`./scripts/sync-cli.sh`)**
   - Always run `./scripts/sync-cli.sh` before compiling Go or committing so `/skills/toolbay/SKILL.md` and `/downloads/toolbay-cli.tgz` inside the binary match `skills/` and `cli/`.
6. **Repository Docs & Config Templates**
   - Update `README.md` (feature overview, architecture/CLI/SDK notes) and `deploy/.env.example` when adding new environment variables or major capabilities.

---

## 3. Mandatory Holistic Pre-Done Audit

Before committing, deploying, or reporting a task as complete, perform this whole-project consistency check:

1. **Cross-Layer Contract & Enum Parity Check**:
   - Verify URL paths, JSON request/response keys, query params, enums (e.g. `visibility`, `feedback.kind`, `quota`), and limits match identically across:
     - Go handlers/services (`internal/api/`, `internal/service/`)
     - Sandbox SDK (`internal/api/sdk.js`)
     - Frontend TS types & API client (`web/src/types.ts`, `web/src/api.ts`)
     - CLI (`cli/src/api.mjs`, `cli/bin/toolbay.mjs`)
     - Skill docs (`skills/toolbay/SKILL.md`)
2. **All Build & Test Gates Must Pass (`exit 0`)**:
   ```bash
   ./scripts/sync-cli.sh
   (cd web && npm run build)
   git checkout -- internal/webui/dist/.gitkeep
   (cd cli && npm test)
   go test -v -count=1 ./...
   ```
3. **Clean Workspace Hygiene**:
   - Check `git status` before committing: ensure no `.env`, credentials, private keys, or `*.tsbuildinfo` files are staged, and confirm `internal/webui/dist/.gitkeep` was not deleted by Vite's build step.

---

## 4. Operational & Design Guardrails

- **UI Aesthetic & Responsiveness**: Follow the Craft × Notion × Vercel Light Porcelain palette (`#F8F8F6` canvas, `#FFFFFF` cards, `#E5E5E0` hairlines, `#141413` primary ink, `#2347E5` accent), minimum `13px` (`.t-sm`) typography, and verify desktop (`1440×900`) and mobile (`390×844`) layouts have zero horizontal overflow.
- **Deployment Safety**: Deploy via `./scripts/deploy-tencent.sh tencent-4c4g` (never overwrite remote `/opt/toolbay/docker-compose.yml` containing `extra_hosts`).
- **Shared Auth & Gateway Isolation**: Never disturb shared `pb.kapukapu.cn` (`pocketbase.service`) or unrelated hosts, and never expose `auth_pb_host`, API tokens, Turnstile secrets, or passwords in public responses or logs.
