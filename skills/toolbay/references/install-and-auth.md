# Install, Login, Upgrade & Scoped Tokens (`install-and-auth`)

Load this guide when `toolbay` is not installed, unauthenticated, outdated (`"update_available": true`), or when configuring CI/MCP scoped tokens (`tb_...`).

## 1. Install or Upgrade

```bash
npm install -g https://toolbay.kapukapu.cn/downloads/toolbay-cli.tgz
```

Upgrade an existing installation (updates CLI package and refreshes local skill files in one step):

```bash
toolbay upgrade
toolbay upgrade --dry-run --json
```

## 2. Authenticate via OAuth2 (PKCE or Device Flow)

Interactive browser login (opens `{server}/oauth/authorize`; supports password login and configured OIDC / Feishu SSO providers — ask the user to sign in and approve):

```bash
toolbay login --server https://toolbay.kapukapu.cn
```

Headless / SSH environments (prints verification URL and one-time code):

```bash
toolbay login --server https://toolbay.kapukapu.cn --device
```

Inspect identity, workspaces, quotas, and CLI/server version parity:

```bash
toolbay whoami --json
# Returns: server, user (id, email, name, handle, avatar), workspaces, default_workspace_id, quota, cli_version, server_version, update_available
```

## 3. Refresh Local Agent Skills

```bash
toolbay skill install --agent all          # all | claude | cursor | codex | antigravity
toolbay skill install --server https://toolbay.kapukapu.cn --agent cursor
toolbay skill list --json
```

## 4. Scoped API Tokens (CI/CD & MCP)

Use minimal-scope tokens restricted to specific apps instead of account-wide credentials:

```bash
toolbay token ls --json          # caller's own tokens only (even for admins)
toolbay token ls --all --json    # platform admins only: audit all users' tokens
toolbay token create --name "ci-market" --slug plugin-market --scope deploy,data:read --json
toolbay token revoke <id> --json
```
