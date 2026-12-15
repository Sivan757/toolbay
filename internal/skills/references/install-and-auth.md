# Install, Login, Upgrade & Scoped Tokens (`install-and-auth`)

Read this guide only when `toolbay` is not installed, `whoami` is unauthenticated, `toolbay` reports an unknown command or outdated CLI (`"update_available": true`), or you need scoped personal API tokens (`tb_...`).

## 1. Install or Upgrade the CLI

Install directly from this 兔贝 ToolBay instance (no manual token copy-pasting required):

```bash
npm install -g https://toolbay.kapukapu.cn/downloads/toolbay-cli.tgz
```

If an older CLI is already installed:

```bash
# Preferred one-step upgrade (upgrades CLI from {server}/downloads/toolbay-cli.tgz + refreshes local skill files)
toolbay upgrade

# Inspect download URL & version delta without modifying global packages
toolbay upgrade --dry-run --json
```

## 2. Authenticate via OAuth2 (PKCE or Device Flow, incl. Platform OIDC / Feishu SSO)

Interactive browser login (opens `{server}/oauth/authorize`; supports both password login and Platform OIDC / Logto / Feishu OAuth2 SSO — ask the user to sign in and click **确认授权**):

```bash
toolbay login --server https://toolbay.kapukapu.cn
```

Headless / SSH environments without a local browser — pass `--device` and display the verification URL + one-time code to the user:

```bash
toolbay login --server https://toolbay.kapukapu.cn --device
```

Check current identity (including `avatar`, `workspaces`, `default_workspace_id`), quota, and CLI/server version parity anytime:

```bash
toolbay whoami --json
# Includes: server, user (id, email, name, handle, avatar), workspaces, default_workspace_id, quota, cli_version, server_version, update_available
```

## 3. Refresh Local Agent Skills (`SKILL.md` + `references/*.md`)

Install or refresh the progressive skill bundle across detected agents (`all | claude | cursor | codex | antigravity`) or to a custom path:

```bash
toolbay skill install --agent all
toolbay skill install --server https://toolbay.kapukapu.cn --agent cursor
toolbay skill list --json
```

## 4. Scoped Personal API Tokens (CI/CD & MCP)

Prefer scoped tokens (`--slug`, `--scope`) over full-account tokens in CI/CD pipelines and MCP client configs:

```bash
toolbay token ls --json
toolbay token create --slug plugin-market --scope deploy,data:read --json
toolbay token revoke <id> --json
```
