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
toolbay deploy ./index.html --slug team-lunch --name "团队午餐拼单"
toolbay deploy ./dist --slug weekly-report
toolbay ls --json
toolbay versions team-lunch
toolbay rollback team-lunch 1
toolbay data summary team-lunch --json
toolbay data query team-lunch orders --json
toolbay skill install --agent all
```
