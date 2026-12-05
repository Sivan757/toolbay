# toolbay-cli

Official zero-dependency CLI & Agent Skill installer for [ToolBay](https://github.com/Sivan757/toolbay) micro-app hosting, immutable versioning, and online KV/table data management.

## Install

From npm (once published):

```bash
npm install -g toolbay-cli
```

Or directly from any running ToolBay instance (works in air-gapped intranets):

```bash
npm install -g https://toolbay.kapukapu.cn/downloads/toolbay-cli.tgz
```

## OAuth2 Login

```bash
toolbay login --server https://toolbay.kapukapu.cn
# Headless / SSH fallback:
toolbay login --server https://toolbay.kapukapu.cn --device
```

## Deploy & Manage Micro-Apps

```bash
# Deploy (optionally protect with a 4-32 char passcode)
toolbay deploy ./index.html --slug team-lunch --name "团队午餐拼单"
toolbay deploy ./dist --slug weekly-report --visibility private --passcode 8899

# List, inspect versions, rollback, and configure sharing
toolbay ls --json
toolbay versions team-lunch
toolbay rollback team-lunch 1
toolbay share team-lunch --visibility public --clear-passcode --readonly false

# Analytics & feedback loop
toolbay stats team-lunch --days 7
toolbay feedback team-lunch --status open --json
toolbay feedback resolve team-lunch <id>
toolbay feedback reopen team-lunch <id>

# Online KV / table data & Agent skill
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --json
toolbay sdk
toolbay skill install --agent all
```

## `window.ToolBay` Key SDK Additions

- `ToolBay.track(event)` — record 2–3 key interaction events (e.g. `submit`, `vote`, `export`) for `toolbay stats`.
- `await ToolBay.feedback({ kind, rating, content, contact })` — submit versioned user feedback viewable via `toolbay feedback`.

## Agent 反馈闭环迭代流

```bash
toolbay feedback <slug> --status open --json   # 1. 拉取待处理反馈
# ... 修改本地 HTML / 静态构建产物 ...
toolbay deploy ./dist --slug <slug> --changelog "fix feedback" --json  # 2. 发布新版本
toolbay feedback resolve <slug> <id> --json    # 3. 标记反馈已解决
```
