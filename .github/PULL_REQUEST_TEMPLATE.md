## Summary

<!-- Briefly describe what this PR changes and why. -->

## Related Issue

<!-- Fixes #(issue) -->

## Type of Change

- [ ] Bug fix
- [ ] New feature / capability
- [ ] Refactor / chore / CI / packaging
- [ ] Documentation

## Cross-Layer Sync Checklist (per `AGENTS.md`)

Check all applicable items for user-facing or developer-facing changes:

- [ ] **Backend & Sandbox SDK**: Updated `internal/` (schema, services, management/sandbox APIs, `internal/api/sdk.js`) with security/quota/lifecycle checks
- [ ] **Studio Web UI**: Synced `web/src/types.ts`, `web/src/api.ts`, and affected React views
- [ ] **CLI (`toolbay-cli`)**: Updated `cli/src/api.mjs`, `cli/bin/toolbay.mjs` (human & `--json` output), `cli/README.md`, `cli/test/cli.test.mjs`, and bumped `cli/package.json` version if CLI/SDK changed
- [ ] **Canonical Agent Skill**: Updated `skills/toolbay/SKILL.md` (exact `window.ToolBay.*` signatures, CLI flags, quotas/limits)
- [ ] **Synced Embedded Assets**: Ran `./scripts/sync-cli.sh` so `internal/skills/SKILL.md` and `internal/skills/toolbay-cli.tgz` are up to date
- [ ] **Docs / Env Templates**: Updated `README.md` / `deploy/.env.example` if config or major capabilities changed

## Verification

- [ ] `./scripts/sync-cli.sh`
- [ ] `(cd web && npm run build)` (and `internal/webui/dist/.gitkeep` preserved)
- [ ] `(cd cli && npm test)`
- [ ] `go vet ./...`
- [ ] `go test -race -count=1 ./...`
