# Release & Versioning Policy / 发布与版本规范

This document defines the release standards for **兔贝 ToolBay**, ensuring predictable versioning, cross-layer artifact parity, and **bilingual (English & 中文) release notes** on every GitHub Release.

本文档规定了 **兔贝 ToolBay** 的开源发版规范，确保语义化版本一致性、多端产物同步与**中英双语发行说明（Release Notes）**的自动校验。

---

## 1. Versioning & Commit Conventions / 版本号与提交规范

- **Semantic Versioning (`vMAJOR.MINOR.PATCH`)**:
  - `PATCH` (`v0.4.x`): backward-compatible bug fixes, security hardening, performance/SEO improvements.
  - `MINOR` (`v0.x.0`): backward-compatible new capabilities or CLI/API/SDK additions.
  - `MAJOR` (`v1.0.0`): breaking schema/API changes or major milestone graduation.
- **Conventional Commits**: Use structured prefixes (`feat:`, `fix:`, `docs:`, `refactor:`, `perf:`, `test:`, `ci:`, `chore:`) so git history and PR categories stay clear.

## 2. Mandatory Bilingual Release Notes / 强制双语发行记录规范

Every release entry in [`CHANGELOG.md`](CHANGELOG.md) **MUST** follow this exact structure:

```markdown
## [X.Y.Z] - YYYY-MM-DD

### English

#### Added
- ...

### 中文

#### 新增
- ...
```

Validate all sections before tagging or merging a PR:

```bash
./scripts/extract-release-notes.sh --check
```

CI (`.github/workflows/ci.yml`) runs `--check` automatically on every push and pull request. When a `vX.Y.Z` tag is pushed, `.github/workflows/release.yml` extracts the matching bilingual section via `./scripts/extract-release-notes.sh` and publishes it verbatim to the GitHub Release body.

## 3. Release Checklist / 发版前检查清单

1. **Bump CLI & Docs Versions**:
   - Update `cli/package.json` `"version"` to `X.Y.Z`.
   - Update [`CHANGELOG.md`](CHANGELOG.md) with both `### English` and `### 中文` sections for `[X.Y.Z]`.
   - Update [`README.md`](README.md) / [`README_zh.md`](README_zh.md) if CLI/feature versions or env vars changed.
2. **Sync & Full-Stack Verification (`AGENTS.md`)**:
   ```bash
   ./scripts/sync-cli.sh
   ./scripts/extract-release-notes.sh --check
   (cd web && npx tsc -b && npm run build)
   git checkout -- internal/webui/dist/.gitkeep
   (cd cli && npm test)
   go vet ./... && go test -race -count=1 ./...
   ```
3. **Preview Bilingual Release Body**:
   ```bash
   ./scripts/extract-release-notes.sh vX.Y.Z
   ```
4. **Commit, Tag & Push**:
   ```bash
   git add -A
   git commit -m "chore(release): prepare vX.Y.Z"
   git tag -a vX.Y.Z -m "vX.Y.Z: <short summary>"
   git push origin main && git push origin vX.Y.Z
   ```
5. **Verify Release Artifacts**:
   - Confirm `.github/workflows/release.yml` succeeds on GitHub Actions.
   - Verify multi-arch Docker image (`ghcr.io/sivan757/toolbay:vX.Y.Z` and `:latest`), cross-compiled binaries, `toolbay-cli-vX.Y.Z.tgz`, `SHA256SUMS.txt`, and bilingual Release notes on GitHub Releases.

## 4. Optional SSH Auto-Deploy via GitHub Actions / 可选 GitHub Actions 服务器自动部署

`.github/workflows/deploy.yml` runs automatically after `release-binaries` in `release.yml` (or manually via `workflow_dispatch`) when the following repository/environment Secrets are configured (otherwise the deploy step skips gracefully so forks keep passing):

- Required: `DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_SSH_KEY`
- Optional: `DEPLOY_PORT` (default `22`), `DEPLOY_HOST_KEY` (pinned `known_hosts` line; falls back to `ssh-keyscan`), `DEPLOY_DIR` (default `/opt/toolbay`), `DEPLOY_HEALTH_URL` (public HTTPS health endpoint check)

The deploy job preserves an existing `docker-compose.yml` on the target server (keeping host-specific overrides such as `extra_hosts`) and runs `sudo -n docker compose up -d --build`.
