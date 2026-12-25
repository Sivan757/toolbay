# Sandboxed Scheduled Jobs (`jobs`)

Load this guide when registering, testing, or operating platform-native scheduled JavaScript sync scripts (`toolbay job ...`) inside ToolBay's isolated WebAssembly (QuickJS) sandbox.

## 1. Security & Resource Model

Each job executes inside a brand-new **Wazero + QuickJS WebAssembly** instance with zero filesystem, environment variable, or OS process access:

- **Runtime Profiles & RBAC (`TOOLBAY_RUNTIME_PROFILE=strict|intranet`)**:
  - `strict` (public default): Platform admins (`is_admin`) and workspace `owner` / `admin`; min cron interval `15m`, global concurrency `2`, max `3` jobs/app, `32 MiB` Wasm linear memory (`24 MiB` QuickJS heap, `512 KiB` stack).
  - `intranet` (enterprise self-hosted preset): Platform admins and workspace `owner` / `admin` / `developer`; min cron interval `1m`, global concurrency `4`, max `10` jobs/app (explicit `TOOLBAY_JOBS_*` env vars override profile defaults).
- **Hard Memory & Time Caps**:
  - Default timeout `60s`, hard cap `120s` (`TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS`)
  - `32 KiB` script source, `10` encrypted secrets, `50` retained run logs
  - Manual run cooldown `30s`; concurrent overlapping runs for the same job are skipped (`already_running`)
- **App-Style Network Permissions (`allowed_hosts`) & Two-Tier Private Allowlist**:
  - Default **deny-all** egress: declare exact target hostnames (no wildcards, max `10`).
  - `ctx.http` enforces SSRF protection (blocks loopback, RFC1918, link-local, CGNAT, ULA, and DNS rebinding) and re-checks both `allowed_hosts` and SSRF on every redirect hop (max `3` redirects).
  - **Two-tier intranet authorization**: Platform admins maintain the global private host pool (`platform_private_host_allowlist` / `jobs_private_host_allowlist` via **Studio Admin → 平台设置** or `PATCH /api/toolbay/admin/settings`), and grant per-workspace subsets via `toolbay ws private-hosts set <ws-slug> --hosts ...`. Runtime always enforces **`effective = workspace_grants ∩ platform_pool`** — cross-workspace lateral access is blocked.
  - **Always hard-blocked (even if misconfigured)**: cloud metadata CIDRs/hosts (`169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254`, `100.100.100.200`, `metadata.google.internal`, `metadata.goog`) and loopback/unspecified (`127.0.0.0/8`, `::1`, `localhost`, `0.0.0.0`, `::`).
  - Ephemeral in-memory `CookieJar` per run, discarded immediately when the job finishes.
- **Host-Side Caps**: Max `100` HTTP requests/run, `1 MiB`/response, `8 MiB` total responses/run, `15s`/request timeout, `5s`/sleep call (`60s` cumulative), `100` rows/table query, `16 KiB` logs (secrets `>= 4` bytes auto-redacted to `***`), `8 KiB` JSON return value.
- **Lifecycle & Notifications**: Jobs skip automatically when the app is `archived`, `sunsetting`, or `offline`. Non-dry-run completions emit `job.succeeded` or `job.failed` domain events so existing `notify` rules (e.g., Feishu cards) alert automatically.

## 2. Sandbox `ctx.*` Host API

No `fs`, `os`, `std`, `process`, `env`, `require`, `setTimeout`, or raw `fetch` exist inside the sandbox. Only frozen `globalThis.ctx` is injected:

```js
ctx.job                                 // { id, name, slug, trigger: 'cron'|'manual', scheduledAt, dryRun, timezone }
ctx.time.nowISO()                       // RFC3339 string in job timezone
ctx.time.today(offsetDays = 0)          // YYYY-MM-DD in job timezone
ctx.time.weekday(offsetDays = 0)        // 0..6 (Sunday = 0)
ctx.sleep(ms)                           // 0..5000ms per call, <=60s cumulative, timeout-interruptible
ctx.log.info(...args)                   // also warn(), error() — known secrets masked as "***"
ctx.secret(name)                        // AES-256-GCM decrypted secret string (throws if unset)
ctx.crypto                              // sha256, hmacSha256, hmacSha1, timingSafeEqual, randomUUID, base64Encode/Decode
ctx.conn(name)                          // host-managed encrypted connector (external_http/llm_provider/upstream_mcp) -> .request(path, opts)

ctx.kv.get(key)                         // value | null (scoped to current app)
ctx.kv.set(key, value)                  // emits kv.updated event
ctx.kv.del(key)                         // { deleted: boolean }

ctx.table(name).query({ where?, q?, sort?, limit = 50, offset = 0 }) // limit <= 100 -> { rows, total, limit, offset }
ctx.table(name).add(data)
ctx.table(name).update(id, data, { replace?, expectedUpdated?, expect? })
ctx.table(name).remove(id)

// Form/JSON/raw body HTTP with per-run CookieJar; omit undefined/null form keys cleanly
ctx.http.get(url, { headers?, query?, timeoutMs?, followRedirects? })
ctx.http.post(url, { form?, json?, body?, headers?, query?, timeoutMs?, followRedirects? })
ctx.http.request({ method, url, ... })  // also put(), patch(), del()
// Returns: { status, ok, url, headers, text, json() }
```

## 3. CLI Commands (`toolbay job` / `toolbay jobs`)

```bash
toolbay job ls meal --json

toolbay job add meal --name "Sync Lunch Orders" \
  --cron "0 15 * * 0,1,3" --tz Asia/Shanghai \
  --script ./sync_lunch.js \
  --allow-host zealwon.example.com \
  --secret "zealwon_code=<secret>" --json

toolbay job run meal <job-id> --dry-run --json
toolbay job run meal <job-id> --json
toolbay job logs meal <job-id> --limit 20 --json
toolbay job update meal <job-id> --allow-host zealwon.example.com --del-secret old_key --json
toolbay job toggle meal <job-id> --disable --json
toolbay job rm meal <job-id> --json
```

Pair with a Feishu notification rule listening to `job.failed` or `kv.updated` (`event_filter: {"key": "sync_status"}`) for instant sync summaries and failure alerts:

```bash
toolbay notify add meal --name "Sync Failure Alert" --conn <conn-id> \
  --events job.failed --format text --title "Scheduled job failed" --body "{{app.name}}: {{trigger.event}}" --json
```
