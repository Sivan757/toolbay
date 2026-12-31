export function printHelp() {
  console.log(`ToolBay CLI

Usage:
  toolbay login [--server <url>] [--device] [--no-browser]
  toolbay logout
  toolbay whoami [--json]

  toolbay init <slug> [--template react|html|spa-crud|ai-chat|webhook-bot|mcp-hub|sync-dashboard]
                 [--dir <path>] [--name <title>] [--json]
  toolbay deploy <file-or-dir> [--slug <slug>] [--workspace <ws-slug>] [--name <title>]
                 [--desc <text>] [--category <cat>] [--changelog <text>]
                 [--visibility public|private] [--passcode <code>] [--allow-cdn]
                 [--allow-index true|false] [--cross-origin-isolated true|false] [--allow-microphone true|false]
                 [--table-acl <table:mode,...>] [--kv-readonly true|false]
                 [--proxy-allow <pattern|none>]
                 [--og-image <file>] [--thumbnail <file> | --auto-thumbnail | --no-thumbnail]
                 [--chrome <path>] [--wait <ms>] [--api-spec <file>] [--no-sync] [--json]
                 # optional toolbay.json auto-loaded (incl. functions/workflows sync unless --no-sync); flags override it
  toolbay ls [--mine] [--workspace <ws-slug>] [--json]
  toolbay pull <slug> [-o <dir-or-file>] [--version <n>] [--zip] [--force] [--json]
  toolbay versions <slug> [--json]
  toolbay rollback <slug> <version> [--json]
  toolbay share <slug> [--visibility public|private] [--workspace <ws-id>]
                [--passcode <code>] [--clear-passcode] [--readonly true|false]
                [--kv-readonly true|false] [--allow-remix true|false]
                [--allow-index true|false] [--cross-origin-isolated true|false] [--allow-microphone true|false]
                [--proxy-allow <patterns|none>] [--og-image <file>] [--clear-og-image]
                [--thumbnail <file>] [--clear-thumbnail] [--json]
  toolbay thumbnail set <slug> <file> [--version <n>] [--json]
  toolbay thumbnail capture <slug> [--version <n>] [--wait <ms>] [--chrome <path>] [--json]
  toolbay thumbnail rm <slug> [--version <n>] [--json]
  toolbay lifecycle <slug> --status active|archived|sunsetting|offline
                    [--days 7] [--notice "..."] [--redirect "https://..."]
                    [--allow-remix true|false] [--json]
  toolbay remix <source-slug> --slug <new-slug> [--name "..."] [--visibility private|public] [--json]
  toolbay rm <slug> [--force] [--json]
  toolbay rename <old-slug> <new-slug> [--json]

  toolbay stats <slug> [--days 7|30] [--event <name>] [--group-by <k1,k2>] [--limit <n>] [--json]
  toolbay feedback <slug> [--version <n>] [--status open|resolved|all] [--json]
  toolbay feedback resolve <slug> <id> [--json]
  toolbay feedback reopen <slug> <id> [--json]

  toolbay table acl <slug> [--json]
  toolbay table acl <slug> <table> <read_write|append_only|read_only> [--json]

  toolbay data summary <slug> [--json]
  toolbay data query <slug> <table> [--where <k:v>] [--q <search>]
                     [--sort <-created|created|-updated|updated>]
                     [--limit <n>] [--offset <n>] [--json]
  toolbay data add <slug> <table> <json|@file.json> [--json]
  toolbay data update <slug> <table> <id> <json|@file.json> [--replace]
                      [--expect <json|@file.json>] [--expected-updated <ts>] [--json]
  toolbay data rm <slug> <table> <id> [--json]
  toolbay data export <slug> <table> [--format csv|json] [-o <file>]
  toolbay kv get|set|del <slug> <key> [value|@file.json] [--json]

  toolbay api spec get <slug> [--json]
  toolbay api spec set <slug> <file> [--json]
  toolbay api spec rm <slug> [--json]
  toolbay api openapi <slug> [--json]
  toolbay api actions <slug> [--json]
  toolbay api call <slug> <action> [--params <json|@file>] [--json]
  toolbay api mcp <slug> [--json]

  toolbay ws|workspaces ls [--all] [--json]
  toolbay ws|workspaces create --slug <slug> --name <name> [--desc <text>] [--json]
  toolbay ws|workspaces show <ws-slug> [--json]
  toolbay ws|workspaces storage <ws-slug> [--json]
  toolbay ws|workspaces update <ws-slug> [--name <name>] [--desc <text>] [--json]
  toolbay ws|workspaces quota <ws-slug> [--max-tools <n>] [--max-versions <n>] [--max-blob-bytes <n>] [--json]
  toolbay ws|workspaces private-hosts get <ws-slug> [--json]
  toolbay ws|workspaces private-hosts set <ws-slug> --hosts <h1,h2|none> [--json]
  toolbay ws|workspaces rm <ws-slug> [--json]
  toolbay ws|workspaces members <ws-slug> [--json]
  toolbay ws|workspaces member add <ws-slug> (--email <email>|--user-id <id>) --role <owner|admin|developer|viewer> [--json]
  toolbay ws|workspaces member role <ws-slug> <user-id> --role <owner|admin|developer|viewer> [--json]
  toolbay ws|workspaces member rm <ws-slug> <user-id> [--json]

  toolbay conn|connections ls [--scope user|workspace|platform] [--workspace <ws-id>] [--json]
  toolbay conn|connections add --name <name> --type <feishu_webhook|generic_webhook|upstream_mcp|llm_provider|external_http>
                               --scope <user|workspace|platform> [--workspace <ws-id>]
                               --url <url> [--secret <secret>] [--hmac-secret <secret>]
                               [--payload-mode rendered|raw_event]
                               [--api-key <key>] [--model <name>] [--protocol openai_compatible|anthropic]
                               [--auth-type none|bearer|header|basic] [--bearer-token <tok>]
                               [--auth-header-name <k> --auth-header-value <v>]
                               [--username <u> --password <p>] [--header "K: V"]
                               [--desc <text>] [--disable] [--json]
  toolbay conn|connections toggle <id> (--enable|--disable|--enabled true|false) [--json]
  toolbay conn|connections test <id> [--json]
  toolbay conn|connections rm <id> [--json]

  toolbay notify ls <slug> [--json]
  toolbay notify add <slug> --name <name> --conn <conn-id>
                     (--cron "<5-field>" [--tz Asia/Shanghai] | --events <e1,e2>)
                     [--format card|text|markdown] --title <title> --body <body>
                     [--link <url>] [--link-text <label>] [--mention-all]
                     [--kv-keys <k1,k2>] [--table <name>] [--table-where <k:v|json>] [--table-limit <n>]
                     [--condition <json|@file>] [--desc <text>] [--disable] [--json]
                     # conditions: always | kv_equals | kv_contains_today_weekday | kv_contains_tomorrow_weekday | row_count_gt
                     # date placeholders: {{now.date}}, {{now.weekday}}, {{tomorrow.date}}, {{tomorrow.weekday}} (also in --table-where)
  toolbay notify toggle <slug> <rule-id> (--enable|--disable|--enabled true|false) [--json]
  toolbay notify test <slug> <rule-id> [--json]
  toolbay notify logs <slug> [--rule <rule-id>] [--limit <n>] [--json]
  toolbay notify rm <slug> <rule-id> [--json]

  toolbay job|jobs ls <slug> [--json]
  toolbay job|jobs add <slug> --name <name> --cron "<5-field>" (--script <file|-> | --code "<js>")
                       [--tz Asia/Shanghai] [--allow-host <h1,h2>] [--secret K=V]
                       [--timeout <sec>] [--memory <mb>] [--max-http <n>] [--desc <text>] [--disable] [--json]
  toolbay job|jobs update <slug> <job-id> [--name <name>] [--cron "<5-field>"] [--script <file|->]
                          [--allow-host <h1,h2|none>] [--secret K=V] [--del-secret K] [--enable|--disable] [--json]
  toolbay job|jobs toggle <slug> <job-id> (--enable|--disable|--enabled true|false) [--json]
  toolbay job|jobs run <slug> <job-id> [--dry-run] [--json]
  toolbay job|jobs logs <slug> <job-id> [--limit <n>] [--json]
  toolbay job|jobs rm <slug> <job-id> [--json]

  toolbay fn|functions ls <slug> [--json]
  toolbay fn|functions show|caps <slug> [fn-id] [--json]
  toolbay fn|functions add <slug> --name <name> --route </path> (--script <file|-> | --code "<js>")
                           [--methods GET,POST] [--auth public|visitor|workspace|token]
                           [--allow-host <h1,h2>] [--secret K=V] [--timeout <sec>] [--memory <mb>]
                           [--max-http <n>] [--rpm <n>] [--debug-logs true|false] [--desc <text>] [--disable] [--json]
  toolbay fn|functions update <slug> <fn-id> [flags] [--del-secret K] [--enable|--disable] [--json]
  toolbay fn|functions toggle <slug> <fn-id> (--enable|--disable|--enabled true|false) [--json]
  toolbay fn|functions test <slug> <fn-id> [--method POST] [--path </subpath>] [--query k=v] [--header K:V]
                            [--data <json|@file> | --body <text>] [--dry-run] [--json]
  toolbay fn|functions logs <slug> [fn-id] [--function <fn-id>] [--status <status>] [--limit <n>] [--json]
  toolbay fn|functions rm <slug> <fn-id> [--json]

  toolbay wf|workflows ls <slug> [--json]
  toolbay wf|workflows show|caps <slug> [wf-id] [--json]
  toolbay wf|workflows add <slug> --name <name> (--script <file|-> | --code "<js>")
                           [--allow-host <h1,h2>] [--secret K=V] [--timeout <sec>] [--memory <mb>]
                           [--max-http <n>] [--desc <text>] [--disable] [--json]
  toolbay wf|workflows update <slug> <wf-id> [flags] [--del-secret K] [--enable|--disable] [--json]
  toolbay wf|workflows toggle <slug> <wf-id> (--enable|--disable|--enabled true|false) [--json]
  toolbay wf|workflows run <slug> <wf-id> [--input <json|@file>] [--json]
  toolbay wf|workflows runs <slug> <wf-id> [run-id] [--limit <n>] [--json]
  toolbay wf|workflows cancel <slug> <wf-id> <run-id> [--json]
  toolbay wf|workflows signal <slug> --event <event-key> [--payload <json|@file>] [--run <run-id>] [--json]
  toolbay wf|workflows rm <slug> <wf-id> [--json]

  toolbay token ls [--all] [--json]
  toolbay token create [--name "..."] [--slug <slug>] [--scope <s1,s2>] [--json]
  toolbay token revoke <id> [--json]

  toolbay blobs ls <slug> [--json]
  toolbay blobs rm <slug> <packageId> <version> [--json]

  toolbay admin status [--json]
  toolbay admin runtime-stats [--hours <1-720>] [--json]
  toolbay admin gc [--min-age-minutes <n>] [--json]
  toolbay admin backup [-o, --output <file>] [--json]
  toolbay admin oidc ls [--json]
  toolbay admin oidc test <id> [--json]
  toolbay admin oidc rm <id> [--json]

  toolbay stack <up|init|status|logs|stop|restart|upgrade|down>
                [--dir ./toolbay-stack] [--mode stack|standalone]
                [--port 6080] [--sandbox-port 6081] [--pb-port 8090]
                [--email <email>] [--password <pass>]
                [--toolbay-image <img>] [--pb-image <img>]
                [--force-env] [--no-pull] [--volumes] [-f|--follow] [--dry-run] [--json]

  toolbay sdk
  toolbay skill install [--agent all|claude|cursor|codex|antigravity] [--target <dir>] [--offline] [--json]
  toolbay skill show [topic] [--offline]
  toolbay skill list [--offline] [--json]
  toolbay upgrade [--server <url>] [--dry-run] [--no-skill] [--json]
`);
}

export function printStackHelp() {
  console.log(`ToolBay Stack (Self-Hosted Docker Compose Orchestrator)

Usage:
  toolbay stack up [options]       Initialize .env + docker-compose.yml, pull & start services
  toolbay stack init [options]     Generate .env + docker-compose.yml without starting Docker
  toolbay stack status [options]   Inspect container state and health endpoints
  toolbay stack logs [options]     Tail compose service logs (-f/--follow, --tail <n>)
  toolbay stack stop [options]     Stop running stack containers
  toolbay stack restart [options]  Restart stack containers
  toolbay stack upgrade [options]  Pull latest images, recreate containers, and wait for health
  toolbay stack down [options]     Stop and remove stack containers (add --volumes to wipe data)

Options:
  --dir <path>             Target stack directory (default: ./toolbay-stack)
  --mode <mode>            stack (PocketBase + ToolBay, default) | standalone (ToolBay only)
  --port <n>               Studio / API port (default: 6080)
  --sandbox-port <n>       Isolated sandbox port (default: 6081)
  --pb-port <n>            PocketBase port in stack mode (default: 8090)
  --email <email>          Initial admin email (default: admin@toolbay.local)
  --password <pass>        Initial admin password (auto-generated if omitted)
  --toolbay-image <image>  Custom ToolBay image (default: ghcr.io/sivan757/toolbay:latest)
  --pb-image <image>       Custom PocketBase image (default: ghcr.io/muchobien/pocketbase:latest)
  --force-env              Regenerate .env even if it already exists
  --no-pull                Skip docker compose pull during "up"
  --volumes                Remove named volumes during "down"
  -f, --follow             Follow log output during "logs"
  --tail <n>               Number of lines to show from the end of logs (default: 100)
  --dry-run                Write .env and docker-compose.yml without invoking Docker
  --json                   Output structured JSON
`);
}

export function printSDKGuide() {
  console.log(`window.ToolBay SDK (auto-injected into hosted HTML pages):

  ToolBay.info()                                             -> { slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview, apiBase, fnBase, blobsBase, proxyBase, proxyAllow, pwa, lifecycle }
    lifecycle: { status, sunsetAt, notice, redirectUrl, allowRemix, backupUrl }
    Backup export (archived/sunsetting): GET /_data/{slug}/backup (also ToolBay.info().lifecycle.backupUrl)
  await ToolBay.fn.call(route, opts?)                        -> call /_fn/{slug}{route} ({ method='POST', query?, json?, body?, headers?, signal? }) -> JSON | text
  await ToolBay.fn.stream(route, opts?)                      -> stream SSE/chunked /_fn/{slug}{route} ({ ..., onChunk?, onEvent?, onDone? }) -> { response, reader, events(), text() }
  await ToolBay.kv.get(key)                                  -> any | null
  await ToolBay.kv.set(key, value)                           -> value
  await ToolBay.kv.del(key)                                  -> { deleted: true }
  await ToolBay.kv.list()                                    -> [{ id, key, value, updated_by, updated }]
  await ToolBay.table(name).list(limit?)                     -> [{ id, table_name, data, created, updated }]
  await ToolBay.table(name).add(rowObj)                      -> { id, ... }
  await ToolBay.table(name).update(id, patch)                -> { id, ... }
  await ToolBay.table(name).remove(id)                       -> { deleted: true }
  await ToolBay.table(name).clear()                          -> { deleted, count? }
  ToolBay.table(name).exportUrl('csv'|'json')                -> URL string
  ToolBay.track(event, props?)                               -> send custom analytics event (with optional props)
  await ToolBay.feedback({ kind, rating, content, contact }) -> kind: 'bug'|'idea'|'praise'|'other'

  await ToolBay.auth.getUser(opts?)                          -> { id, name, handle, avatar } | null (triggers silent One Tap probe when unauth unless { prompt: false })
  await ToolBay.auth.prompt(opts?)                           -> show top-right One Tap card without throwing -> user | null
  await ToolBay.auth.login(opts?)                            -> One Tap / COOP-safe popup / redirect login -> { id, name, handle, avatar } | null
  ToolBay.auth.dismissPrompt()                               -> hide active One Tap card for current session
  ToolBay.auth.onChange(cb)                                  -> subscribe to login/logout state changes; returns unsubscribe fn
  await ToolBay.auth.logout()                                -> clear sandbox auth session

  await ToolBay.blobs.upload(file, { packageId, version, changelog?, description? })
                                                             -> upload owner-bound immutable .zip/.tar.gz/.tgz release
  await ToolBay.blobs.versions(packageId)                    -> public manifest (GET /_blobs/{slug}/{pkg}/versions.json)
  await ToolBay.blobs.list()                                 -> list hosted packages and releases for this tool
  await ToolBay.blobs.remove(packageId, version)             -> delete release (owner-authenticated)

  await ToolBay.proxy.githubRepo(owner, repo, subPath?)      -> safe cached GitHub repo info (GET /_proxy/github/repos/{owner}/{repo}[/...]; requires --proxy-allow)

  ToolBay.pwa.isStandalone()                                 -> true when launched as an installed PWA
  ToolBay.pwa.canInstall()                                   -> true when browser install prompt is available
  await ToolBay.pwa.promptInstall()                          -> trigger install prompt -> { outcome: 'accepted'|'dismissed'|'unavailable' }
  ToolBay.pwa.onInstallable(cb)                              -> subscribe to install readiness; returns unsubscribe fn
`);
}
