# Workspaces, Storage, Lifecycle, Feedback Loop & Self-Hosting (`ops-lifecycle-stack`)

Load this guide when managing workspaces/RBAC/quotas/storage, configuring table ACLs or `kv_readonly`, querying/mutating app data, analyzing `--group-by` funnels, resolving feedback, sunsetting or remixing apps, managing blob releases, running admin tasks, or self-hosting with `toolbay stack`.

## 1. Fine-Grained Data ACLs, Table/KV CLI & Blobs

- **Table ACL Modes**: `read_write` (default), `append_only` (visitors may insert rows but not modify/delete), `read_only` (creator/CI writes via Management API or CLI only).
- **`kv_readonly` (`--kv-readonly true`)**: Freezes sandbox `ToolBay.kv` writes while CI updates keys with `toolbay kv set`.

```bash
toolbay table acl plugin-market --json
toolbay table acl plugin-market submissions append_only --json
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --where status:open --q noodles --sort -created --limit 50 --offset 0 --json
toolbay data add plugin-market plugins @row.json --json
toolbay data update plugin-market plugins <id> '{"status":"approved"}' --expect '{"status":"pending"}' --expected-updated <ts> --json
toolbay data rm plugin-market plugins <id> --json
toolbay data export team-lunch orders --format csv -o orders.csv
toolbay kv get team-lunch notice
toolbay kv set team-lunch notice '{"text":"11:45 cutoff"}'
toolbay kv set plugin-market catalog @catalog.json --json

# Owner-bound immutable Blob releases (.zip / .tar.gz / .tgz)
toolbay blobs ls plugin-market --json
toolbay blobs rm plugin-market eslint-helper 1.0.0 --json
```

## 2. Analytics (`--group-by`) & Feedback Loop

```bash
# 1. Inspect open feedback and event breakdowns
toolbay feedback team-lunch --status open --json
toolbay feedback team-lunch --version 2 --status all --json
toolbay stats team-lunch --days 7 --json
toolbay stats plugin-market --days 7 --event one_click_import --group-by plugin,mode --limit 50 --json

# 2. Pull source (if not already local), rebuild/edit, redeploy, and close items
toolbay pull team-lunch -o ./team-lunch --json
toolbay deploy ./team-lunch --slug team-lunch --changelog "fix feedback" --json
toolbay feedback resolve team-lunch <id> --json
toolbay feedback reopen team-lunch <id> --json
```

## 3. Lifecycle & Remix

- `active`: normal read/write operation.
- `archived`: read-only with Shadow DOM notice banner, optional `redirectUrl`, and `GET /_data/{slug}/backup` export (`ToolBay.info().lifecycle.backupUrl`).
- `sunsetting`: read-only grace period (`1..30` days, default `7`). Deleting an active app returns `409` (`requires_sunset: true`) unless sunsetting completed or `--force` is passed.
- `offline`: serves `410 Gone` notice page with optional redirect and remix option (`allow_remix` defaults to `false`).

```bash
toolbay lifecycle team-lunch --status archived --notice "Archived read-only; export backup anytime." --allow-remix true --json
toolbay lifecycle team-lunch --status sunsetting --days 7 --notice "Retiring in 7 days." --redirect "https://example.com/new" --json
toolbay lifecycle team-lunch --status offline --notice "Retired" --redirect "https://example.com/new" --json
toolbay lifecycle team-lunch --status active --json
toolbay remix team-lunch --slug team-lunch-v2 --name "Team Lunch v2" --visibility private --json
toolbay rm team-lunch --json          # returns 409 when sunset guard triggers
toolbay rm team-lunch --force --json  # immediate deletion
```

## 4. Workspaces, Storage, Quotas & Members

Hierarchy: `Platform -> Workspace -> Member -> App` with roles `owner`, `admin`, `developer`, and `viewer`. Target workspaces on `deploy`/`ls` via `--workspace <ws-slug>` or transfer an app with `toolbay share <slug> --workspace <ws-id>`.

`toolbay ws storage <ws-slug>` calls `GET /api/v2/workspaces/{id}/storage` and returns deduplicated physical byte usage (`cas_bytes`, `kv_bytes`, `rows_bytes`, `blob_bytes`, `thumbnail_bytes`, `total_bytes`), resolved quotas (`max_tools`, `max_versions`, `max_blob_bytes`, `write_pause_hint`), per-app breakdown sorted descending by `total_bytes`, and bound `api_tokens` / `notify_rules`.

```bash
toolbay ws ls [--all] --json
toolbay ws create --slug zealwon --name "Zealwon Team" --desc "Internal apps" --json
toolbay ws show zealwon --json
toolbay ws storage zealwon --json
toolbay ws update zealwon --name "Zealwon Core" --desc "Core internal tools" --json
toolbay ws quota zealwon --max-tools 20 --max-versions 10 --max-blob-bytes 52428800 --json
toolbay ws private-hosts get zealwon --json
toolbay ws private-hosts set zealwon --hosts git.corp.local,jira.corp.local --json
toolbay ws private-hosts set zealwon --hosts none --json
toolbay ws rm zealwon --json
toolbay ws members zealwon --json
toolbay ws member add zealwon --email bob@example.com --role developer --json
toolbay ws member role zealwon <user-id> --role admin --json
toolbay ws member rm zealwon <user-id> --json
```

## 5. Runtime Profiles, Admin Operations & Self-Hosted Docker Stack

- **Runtime Profiles (`TOOLBAY_RUNTIME_PROFILE=strict|intranet`)**:
  - `strict` (public default): conservative quotas (jobs `15m`/2/3, functions 8/10/30s/32MB, workflows 2/5), management RBAC limited to Platform Admin + workspace `owner`/`admin`.
  - `intranet` (enterprise self-hosted): relaxed quotas (jobs `1m`/4/10, functions 16/30/60s/64MB, workflows 4/20), management RBAC allows workspace `developer` alongside `owner`/`admin` and Platform Admin.
- **Two-Tier Private Host Grants**: Platform admins manage the global pool (`platform_private_host_allowlist` via `PATCH /api/toolbay/admin/settings`) and assign per-workspace subsets (`toolbay ws private-hosts set`). Runtime enforces `workspace_grants ∩ platform_pool` across jobs, functions, workflows, and workspace/user connections, while hard-blocking cloud metadata (`169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254`, `100.100.100.200`, `metadata.google.internal`, `metadata.goog`) and loopback/unspecified targets.

```bash
# Admin health, runtime telemetry, orphan CAS GC, DB backup, and OIDC providers (is_admin required)
toolbay admin status --json
toolbay admin runtime-stats --hours 24 --json
toolbay admin gc --min-age-minutes 60 --json
toolbay admin backup -o ./toolbay-backup.db --json
toolbay admin oidc ls --json
toolbay admin oidc test <provider-id> --json
toolbay admin oidc rm <provider-id> --json

# Docker Compose orchestration (no login required)
toolbay stack up [--dir ./toolbay-stack] [--mode stack|standalone] [--port 6080] [--sandbox-port 6081] [--pb-port 8090] [--json]
toolbay stack init --dir ./toolbay-stack [--email admin@toolbay.local] [--password <pass>] [--force-env] [--dry-run] [--json]
toolbay stack up --toolbay-image registry.corp.local/toolbay:latest --pb-image registry.corp.local/pocketbase:latest
toolbay stack status --dir ./toolbay-stack --json
toolbay stack logs --dir ./toolbay-stack -f
toolbay stack stop|restart|upgrade|down --dir ./toolbay-stack [--volumes] [--no-pull] [--json]
```
