# Contributing to 兔贝 ToolBay

Thank you for contributing to **兔贝 ToolBay**! This guide covers local development, commit & PR conventions, cross-layer synchronization rules, and the verification checklist required before opening a pull request.

Please read and follow our [Code of Conduct](CODE_OF_CONDUCT.md) and [Release & Versioning Policy](RELEASING.md).

## Prerequisites

- **Go** (version matching [`go.mod`](go.mod))
- **Node.js `>= 18.0.0`** and `npm`
- **Git**

## Repository Layout

| Path | Purpose |
| :--- | :--- |
| `cmd/toolbay/` & `internal/` | Go backend built on PocketBase (`v0.40.6`), pure-Go SQLite, CAS store, isolated sandbox server (`:6081`), security scanner, and `/mcp` server. |
| `web/` | React 19 + Vite + Tailwind CSS v4 Studio UI. Production builds output into `internal/webui/dist/`. |
| `cli/` | Zero-dependency Node ESM CLI package (`toolbay-cli`) and unit tests (`cli/test/`). |
| `skills/toolbay/SKILL.md` | **Canonical Agent Skill source.** Synced to `cli/skills/toolbay/SKILL.md` and `internal/skills/` via `./scripts/sync-cli.sh`. |
| `scripts/sync-cli.sh` | Copies canonical `SKILL.md` and packs `cli/` into `internal/skills/toolbay-cli.tgz`. |
| `deploy/` | Reference Dockerfiles, `.env.example`, `docker-compose.yml`, and `Caddyfile.example`. |

## Local Development Setup

### 1. Run the Go Backend

```bash
go run ./cmd/toolbay
```

By default this starts:
- Control Plane / Studio API on `http://localhost:6080`
- Isolated Sandbox Runtime on `http://localhost:6081`

### 2. Develop the Studio Frontend (`web/`)

```bash
cd web
npm install
npm run dev
```

When building static assets embedded into the Go binary:

```bash
(cd web && npm run build)
git checkout -- internal/webui/dist/.gitkeep
```

### 3. Develop & Test the CLI (`cli/`)

```bash
cd cli
npm test
```

Link the CLI locally during development if needed:

```bash
cd cli
npm link
toolbay --help
```

### 4. Sync Canonical Skill & Embedded CLI Tarball

**Never edit `cli/skills/toolbay/SKILL.md`, `internal/skills/SKILL.md`, or `internal/skills/toolbay-cli.tgz` directly.** Always edit [`skills/toolbay/SKILL.md`](skills/toolbay/SKILL.md) and run:

```bash
./scripts/sync-cli.sh
```

This keeps the embedded `/skills/toolbay/SKILL.md` and `/downloads/toolbay-cli.tgz` routes in sync with your changes.

## Cross-Layer Synchronization Expectation

Please read [`AGENTS.md`](AGENTS.md) before modifying user-facing or developer-facing capabilities. Any new or changed feature (API routes, `window.ToolBay` SDK methods, lifecycle states, quotas, or CLI subcommands) must remain consistent across all layers in the same PR:

1. **Backend & Runtime SDK**: `internal/schema/`, `internal/service/`, `internal/api/`, `internal/api/sdk.js`
2. **Studio Web UI**: `web/src/types.ts`, `web/src/api.ts`, and components under `web/src/components/`
3. **CLI**: `cli/src/api.mjs`, `cli/bin/toolbay.mjs`, `cli/README.md`, `cli/test/cli.test.mjs`, and `cli/package.json` version
4. **Canonical Agent Skill**: [`skills/toolbay/SKILL.md`](skills/toolbay/SKILL.md) followed by `./scripts/sync-cli.sh`
5. **Documentation & Env Templates**: [`README.md`](README.md), [`README_zh.md`](README_zh.md), and [`deploy/.env.example`](deploy/.env.example)

## Branching & Commit Conventions

1. Fork or branch from `main` using descriptive branch names (e.g. `feat/custom-storage`, `fix/sandbox-csp`).
2. Follow [Conventional Commits](https://www.conventionalcommits.org/):

| Prefix | Usage |
| :--- | :--- |
| `feat:` | New feature or user-facing capability |
| `fix:` | Bug fix |
| `docs:` | Documentation changes (`README*`, `CHANGELOG`, guides) |
| `refactor:` | Code restructuring without behavior changes |
| `perf:` | Performance improvements |
| `test:` | Adding or fixing tests |
| `ci:` / `chore:` | Workflows, dependencies, or release maintenance |

3. For user-facing changes or releases, add entries under **both `### English` and `### 中文`** in [`CHANGELOG.md`](CHANGELOG.md) per [`RELEASING.md`](RELEASING.md).

## Pre-PR Verification Checklist

Run the full build and test suite before submitting a pull request:

```bash
./scripts/sync-cli.sh
./scripts/extract-release-notes.sh --check
(cd web && npm run build)
git checkout -- internal/webui/dist/.gitkeep
(cd cli && npm test)
go vet ./...
go test -race -count=1 ./...
```

Also verify with `git status` that:
- No `.env`, credentials, private keys, or temporary build artifacts are staged.
- `internal/webui/dist/.gitkeep` remains intact.
- All links and examples in documentation reflect actual behavior.
