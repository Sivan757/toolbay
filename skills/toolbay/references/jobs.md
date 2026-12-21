# Sandboxed Scheduled Jobs (`jobs`)

Load this guide when registering, testing, or operating platform-native scheduled JavaScript sync scripts (`toolbay job ...`) inside ToolBay's isolated WebAssembly (QuickJS) sandbox.

## 1. Security & Resource Model

Each job executes inside a brand-new **Wazero + QuickJS WebAssembly** instance with zero filesystem, environment variable, or OS process access:

- **Permissions (v1)**: Platform admins (`is_admin`) and workspace `owner` / `admin` members.
- **Hard Memory & Time Caps (Defaults)**:
  - `32 MiB` Wasm linear memory ceiling per run (`TOOLBAY_JOBS_MAX_MEMORY_MB`, `24 MiB` QuickJS heap, `512 KiB` stack)
  - Global concurrency `2` (`TOOLBAY_JOBS_MAX_CONCURRENT`, locking total Wasm linear memory to `<= 64 MiB`)
  - Default timeout `60s`, hard cap `120s` (`TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS`)
  - Minimum cron interval `15` minutes (`TOOLBAY_JOBS_MIN_INTERVAL_MINUTES`), checked across consecutive firing times
  - Max `3` jobs per app (`TOOLBAY_JOBS_MAX_PER_TOOL`), `32 KiB` script source, `10` encrypted secrets, `50` retained run logs
  - Manual run cooldown `30s`; concurrent overlapping runs for the same job are skipped (`already_running`)
- **App-Style Network Permissions (`allowed_hosts`)**:
  - Default **deny-all** egress: declare exact target hostnames (no wildcards, max `10`).
  - `ctx.http` enforces SSRF protection (blocks loopback, RFC1918, link-local, CGNAT, ULA, and DNS rebinding) and re-checks both `allowed_hosts` and SSRF on every redirect hop (max `3` redirects).
  - Intranet targets are configured dynamically by platform admins in **Studio Admin → 平台设置** (`PATCH /api/toolbay/admin/settings` with `jobs_private_host_allowlist: ["host1", "host2"]`) — no env var or restart required.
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
