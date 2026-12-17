# Operations, Lifecycle, Feedback Loop & Self-Hosting (`ops-lifecycle-stack`)

Read this guide when managing table ACLs / `kv_readonly`, querying/mutating data via CLI, running agent feedback loops or `--group-by` analytics, sunsetting/remixing apps, managing blob releases, running admin tasks, or self-hosting ToolBay.

## 1. Fine-Grained Data ACLs, Table/KV CLI & Blob Releases

- **Table ACL Modes**: `read_write` (default), `append_only` (sandbox visitors can insert rows, e.g. community `submissions`, without modifying/deleting existing rows), `read_only` (sandbox read-only; creator/CI writes via Management API or CLI).
- **`kv_readonly` (`--kv-readonly true`)**: Freezes sandbox `ToolBay.kv` writes so public visitors read configs/catalogs safely while CI pushes zero-version updates via `toolbay kv set ... @catalog.json`.

```bash
# Table ACLs & online data CRUD
toolbay table acl plugin-market --json
toolbay table acl plugin-market submissions append_only --json
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --where status:open --q noodles --sort -created --limit 50 --offset 0 --json
toolbay data add plugin-market plugins @row.json --json
toolbay data update plugin-market plugins <id> '{"status":"approved"}' [--replace] [--expect '{"status":"pending"}'] [--expected-updated <ts>] --json
toolbay data rm plugin-market plugins <id> --json
toolbay data export team-lunch orders --format csv -o orders.csv
toolbay kv get team-lunch notice
toolbay kv set team-lunch notice '{"text":"11:45 cutoff"}'
toolbay kv set plugin-market catalog @catalog.json --json

# Hosted immutable Blob releases (.zip / .tar.gz / .tgz)
toolbay blobs ls plugin-market --json
toolbay blobs rm plugin-market eslint-helper 1.0.0 --json
```

## 2. Analytics (`--group-by`) & Agent Feedback Iteration Loop

1. Fetch unresolved feedback & multi-dimensional stats:
   ```bash
   toolbay feedback team-lunch --status open --json
   toolbay feedback team-lunch --version 2 --status all --json
   toolbay stats team-lunch --days 7 --json
   toolbay stats plugin-market --days 7 --event one_click_import --group-by plugin,mode --limit 50 --json
   ```
2. Pull clean un-injected source (if not already local), edit HTML/bundle, deploy new version (`toolbay deploy <path> --slug <slug> --changelog "<summary>" --json`), and resolve feedback:
   ```bash
   toolbay pull team-lunch -o ./team-lunch --json
   toolbay feedback resolve team-lunch <id> --json
   toolbay feedback reopen team-lunch <id> --json
   ```

## 3. Graceful Sunset Lifecycle & Opt-In Remix

- `active`: normal operation.
- `archived`: read-only (`readOnly: true`), injects Shadow DOM banner with `notice`, optional `redirectUrl`, and `GET /_data/{slug}/backup` export (`ToolBay.info().lifecycle.backupUrl`).
- `sunsetting`: read-only grace period (default `7` days, `1..30` days). Deleting an active/un-sunsetted tool returns `409` (`requires_sunset: true`) unless sunsetting is complete or `--force` is passed.
- `offline`: sandbox serves `410 Gone` notice page with optional `redirectUrl` and remix action (`allow_remix` defaults to `false`).

```bash
toolbay lifecycle team-lunch --status archived --notice "已归档为只读演示，可导出数据备份" --allow-remix true --json
toolbay lifecycle team-lunch --status sunsetting --days 7 --notice "将于 7 天后下线，请尽快导出数据或迁移" --redirect "https://example.com/new" --json
toolbay lifecycle team-lunch --status offline --notice "已下线" --redirect "https://example.com/new" --json
toolbay lifecycle team-lunch --status active --json
toolbay remix team-lunch --slug team-lunch-v2 --name "团队午餐 2.0" --visibility private --json
toolbay rm team-lunch --json              # returns 409 if active sunset guard triggers
toolbay rm team-lunch --force --json      # force immediate deletion
```

## 4. Explicit Workspaces, Admin Maintenance & Self-Hosted Stack Orchestration

ToolBay uses an explicit `Platform -> Workspace -> Member -> App` hierarchy (`owner`, `admin`, `developer`, `viewer` roles). Every user has a `personal` workspace and can create/join `team` workspaces; use `--workspace <ws-slug>` with `toolbay deploy` and `toolbay ls`, or migrate an existing tool via `toolbay share <slug> --workspace <ws-id>`.

```bash
# Workspaces & team members (alias: toolbay workspaces)
toolbay ws ls [--all] --json
toolbay ws create --slug zealwon --name "Zealwon Team" --desc "Internal micro-apps" --json
toolbay ws show zealwon --json
toolbay ws members zealwon --json
toolbay ws member add zealwon --email bob@example.com --role developer --json
toolbay ws member role zealwon <user-id> --role admin --json
toolbay ws member rm zealwon <user-id> --json

# Admin health, orphan CAS GC, DB backup & OIDC providers (requires is_admin: true)
toolbay admin status --json
toolbay admin gc [--min-age-minutes 60] --json
toolbay admin backup [-o ./toolbay-backup.db] --json
toolbay admin oidc ls --json
toolbay admin oidc test <provider-id> --json

# Self-hosted Docker Compose orchestration (no login required)
toolbay stack up [--dir ./toolbay-stack] [--mode stack|standalone] [--port 6080] [--sandbox-port 6081] [--pb-port 8090] [--json]
toolbay stack init --dir ./toolbay-stack [--email admin@toolbay.local] [--password <pass>] [--force-env] [--dry-run] [--json]
toolbay stack up --toolbay-image registry.corp.local/toolbay:latest --pb-image registry.corp.local/pocketbase:latest
toolbay stack status --dir ./toolbay-stack --json
toolbay stack logs --dir ./toolbay-stack -f
toolbay stack stop|restart|upgrade|down --dir ./toolbay-stack [--volumes] [--no-pull] [--json]
```
