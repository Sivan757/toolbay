<div align="center">

<img src="web/public/brand-logo.png" alt="兔贝 ToolBay" width="96" height="96" />

# 兔贝 ToolBay

**AI 1 分钟写出微应用，ToolBay 一条命令让它上线给团队用。**

*单 Go 二进制 + SQLite，自带数据存储、登录鉴权、流式 AI 代理、Webhook 回调、MCP 与轻工作流 —— 既不用折腾重型 K8s PaaS，也不只是玩具静态托管。*

[![CI](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml/badge.svg)](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Sivan757/toolbay)](https://github.com/Sivan757/toolbay/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Sivan757/toolbay)](go.mod)
[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io%2Fsivan757%2Ftoolbay-blue?logo=docker)](https://github.com/Sivan757/toolbay/pkgs/container/toolbay)

[**在线体验**](https://toolbay.kapukapu.cn) · [**60 秒快速部署**](#60-秒快速部署) · [**5 分钟能做出什么**](#5-分钟能做出什么) · [**AI Agent 接入**](#ai-coding-agent-接入) · [**CLI 手册**](cli/README.md) · [**English**](README.md)

</div>

---

## 为什么选择 ToolBay

现在用 Claude Code、Cursor、Codex 或 Antigravity，**30 秒**就能生成一个漂亮的团队小工具、AI 助手或审批看板。但真正要发给团队用，接数据库、做 SSO 登录、保护 LLM API 密钥、配流式 SSE、写 Webhook 验签、挂定时同步、接 MCP 和部署到内网，往往还得折腾 **2 天**。

**兔贝 ToolBay** 用**单个 Go 二进制（`CGO_ENABLED=0`）+ SQLite** 补齐这最后一公里（基于 MIT 协议的 [PocketBase](https://pocketbase.io/) 构建）。扔进单页 HTML、Vite/React 构建产物（`dist/`），或让终端/AI Agent 执行一条 `toolbay deploy`，几秒内就能交付隔离、可回滚、团队随开随用的在线微应用。

| 对比维度 | 纯静态托管 *（Pages / 静态 CDN）* | **兔贝 ToolBay** *（AI 微应用平台）* | 重型容器 PaaS *（Coolify / K8s）* |
| :--- | :--- | :--- | :--- |
| **最佳适用场景** | 公开文档、个人主页、营销落地页 | **AI 生成应用与团队内部微应用（`L0–L4`）** | 常驻微服务、Python/ML、重状态集群 |
| **部署与运维成本** | 零运维静态文件 | **单 Go 二进制 + SQLite（60 秒自托管）** | 镜像构建、网关、独立数据库与容器编排 |
| **内置存储与登录** | 需自行外接 BaaS | **自动注入 `ToolBay.kv` / `table` / `auth` / `blobs` + OIDC/飞书登录** | 需自行搭建数据库、认证与迁移脚本 |
| **密钥托管与 AI 流式代理** | 不支持（密钥暴露在前端） | **宿主加密 `ctx.conn` + Go 零拷贝 `proxyStream`（长流 0 Wasm 内存）** | 需单独编写后端网关与反代调优 |
| **Webhook、定时与工作流** | 需另起 Worker 服务 | **内置 `/_fn`（`ctx.crypto`）、定时 JS 脚本、飞书卡片与 SQLite 轻工作流** | 需独立维护队列、调度器与执行节点 |
| **AI Agent 与 MCP 原生度** | 需手工拼装脚本 | **渐进式 `SKILL.md`、5 套黄金模板、OpenAPI 3.1、`/mcp` 与 `/mcp/{slug}`** | 需自行维护 CI/CD 与独立 MCP Server |
| **内网与安全隔离** | 多为公网托管 | **双 Origin 无 Cookie 沙箱、零 CDN CSP、`strict`/`intranet` 档位与工作区内网授权** | 需整套 VPC 与网络策略工程 |

---

## 5 分钟能做出什么

除了自由构建 React/Vite（`toolbay init <slug>`）或单页 HTML（`--template html`），`toolbay-cli@0.14.0` 还内置了 **5 套开箱即用的 AI 黄金模板**。每个模板均自带页面与 `toolbay.json`，执行一条 `toolbay deploy ./index.html` 即可同时发布页面并自动同步 API 规范、请求函数与工作流。

| 真实团队场景 | 能力层级 | 模板名 | 开箱自带能力 |
| :--- | :--- | :--- | :--- |
| **团队拼好饭 / 审批与投稿看板** | `L1` | `spa-crud` | `ToolBay.table`、`ToolBay.auth`、口令与表级 ACL 分享、CSV 导出、自动生成 OpenAPI 3.1 与 `/mcp/{slug}` |
| **企业内部流式 AI 助手** | `L3` | `ai-chat` | `ToolBay.fn.stream`、宿主加密 `ctx.conn('corp-llm')`（API Key 绝不暴露给浏览器）、Go 零拷贝 `proxyStream` |
| **飞书 / GitHub 实时事件机器人** | `L3` | `webhook-bot` | 公开 `/_fn/{slug}/hook` 回调入口、`ctx.crypto` HMAC-SHA256 验签、事件入库与卡片回复 |
| **远程 Streamable HTTP MCP 聚合管控台** | `L3` | `mcp-hub` | `mcp_gateway` 远程聚合、`kind: "script"` 自定义 MCP Action、`upstream_mcp` 连接器、统一 `/mcp/{slug}` |
| **外部系统定时同步看板与审批流** | `L2 + L4` | `sync-dashboard` | 隔离定时同步（`toolbay job`）、飞书/Webhook 异常告警（`toolbay notify`）、持久化 `step.sleep` / `step.waitForEvent` 工作流 |
| **零依赖本地离线与浏览器 Wasm 工具** | `L0` | `html` / `react` | 自包含 HTML 或 React 19 + Vite + Tailwind + 浏览器 Wasm（按需 `--cross-origin-isolated`），内网离线秒开并支持 PWA 安装 |

```bash
# 1. 团队协作 CRUD 看板 + 自动生成 OpenAPI 3.1 与 /mcp/team-board
toolbay init team-board --template spa-crud && cd team-board && toolbay deploy ./index.html

# 2. 流式 AI 助手（先通过 `toolbay conn add --type llm_provider` 在工作区托管一次模型密钥）
toolbay init team-ai --template ai-chat && cd team-ai && toolbay deploy ./index.html

# 3. 带 HMAC 验签的飞书 / GitHub 实时机器人（通过 `toolbay fn update` 注入验签密钥）
toolbay init feishu-bot --template webhook-bot && cd feishu-bot && toolbay deploy ./index.html

# 4. 远程 MCP 聚合管控台（通过 `toolbay conn add --type upstream_mcp` 登记上游服务）
toolbay init team-mcphub --template mcp-hub && cd team-mcphub && toolbay deploy ./index.html

# 5. 外部系统定时同步看板 + SQLite 持久化审批工作流
toolbay init ops-sync --template sync-dashboard && cd ops-sync && toolbay deploy ./index.html
```

> **提示**：需要多视图 React/Vue/Svelte 或浏览器 Wasm 应用？执行 `toolbay init my-app && cd my-app && npm install && npm run build && toolbay deploy ./dist`。静态产物随包内嵌，在默认严格 CSP 下零外部 CDN、内网离线也能稳定运行。

---

## 60 秒快速部署

### 方式一：零克隆一键拉起（推荐）

无需先 `git clone`，一条命令拉起 **PocketBase + ToolBay** 双容器栈，自动生成随机强密码/密钥、检测端口冲突并完成健康检查（支持 macOS / Linux）：

```bash
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash
```

如需单容器内置认证模式，或指定内网私有镜像源，可通过 `-s --` 传入参数：

```bash
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash -s -- \
  --mode standalone --port 6080 --sandbox-port 6081
# 日常运维：./scripts/up.sh status|logs|stop|restart|upgrade|down --dir ./toolbay-stack
```

### 方式二：通过 `toolbay` CLI 一键部署

```bash
npm install -g toolbay-cli
toolbay stack up
# 支持：toolbay stack status | logs -f | upgrade | stop | down
```

### 方式三：单容器 Docker Run

```bash
docker run -d \
  --name toolbay \
  -p 6080:6080 -p 6081:6081 \
  -e TOOLBAY_ADMIN_EMAIL=admin@toolbay.local \
  -e TOOLBAY_ADMIN_PASSWORD=change-me-strong-password \
  -v toolbay_data:/pb_data \
  ghcr.io/sivan757/toolbay:latest
```

启动后访问：
- **兔贝 ToolBay Studio**：`http://localhost:6080`
- **官方内置微应用（沙箱）**：`http://localhost:6081/t/home/` 与 `http://localhost:6081/t/lab/`
- **PocketBase 管理台**：`http://localhost:8090/_/` *（双容器模式）* 或 `http://localhost:6080/_/` *（单容器模式）*

<details>
<summary>更多部署方式：克隆仓库 Docker Compose、生产 HTTPS 泛域名、预编译二进制与源码构建</summary>

#### 克隆仓库运行（`docker-compose.pb.yml` 或单容器 `docker-compose.yml`）

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay
cp deploy/.env.example .env
# 编辑 .env，务必修改为强密码 TOOLBAY_ADMIN_PASSWORD

docker compose -f docker-compose.pb.yml up -d   # PocketBase + ToolBay（或执行 make up-stack）
# 或单容器内置 SQLite 认证模式：
docker compose up -d
```

生产环境配置 HTTPS 与单应用泛域名 Origin 隔离（`https://{slug}.app.tools.example.com`），请参考 [`deploy/Caddyfile.example`](deploy/Caddyfile.example) 与 [`deploy/docker-compose.yml`](deploy/docker-compose.yml)。

#### 预编译二进制

从 [GitHub Releases](https://github.com/Sivan757/toolbay/releases) 下载对应平台压缩包并解压运行：

```bash
export TOOLBAY_ADMIN_EMAIL=admin@toolbay.local
export TOOLBAY_ADMIN_PASSWORD=change-me-strong-password
export TOOLBAY_DATA_DIR=./pb_data
./toolbay
```

#### 从源码构建（需要 Go 与 Node.js `>= 18`）

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay

# 使用 Makefile 一键同步 Skill/CLI、构建前端并编译二进制
make build
./build/toolbay
```

或手动分步构建：

```bash
./scripts/sync-cli.sh
(cd web && npm install && npm run build)
git checkout -- internal/webui/dist/.gitkeep
CGO_ENABLED=0 go build -ldflags="-s -w" -o build/toolbay ./cmd/toolbay
./build/toolbay
```

</details>

---

## AI Coding Agent 接入

ToolBay 从底层即为 **Claude Code**、**Cursor**、**Codex** 与 **Antigravity** 设计。权威渐进式 Agent Skill（精简 `SKILL.md` + 按需加载的 `references/*.md`）在极低上下文消耗下，赋予 AI 脚手架初始化、数据建模、函数/工作流同步、发布部署与 MCP 编排全链路能力。

### 1. 安装 CLI 与渐进式 Skill（1 分钟）

```bash
# 从 npm 安装，或直接从你的自托管实例安装（完全适配内网离线环境）：
npm install -g toolbay-cli
# npm install -g https://<your-host>/downloads/toolbay-cli.tgz

# 浏览器 OAuth2 (PKCE) 一键登录（无浏览器 SSH 环境加 --device）
toolbay login --server https://<your-host>

# 一键安装渐进式 /toolbay Skill 至 Claude Code / Cursor / Codex / Antigravity
toolbay skill install --agent all
```

### 2. 或用一句话让 AI 自主接入并上线

直接把下面这句话发给 Claude Code、Cursor、Codex 或 Antigravity：

> 请先阅读 `https://<your-host>/skills/toolbay/SKILL.md`（或运行 `toolbay skill show sdk-and-app`）。帮我基于 `ToolBay.table` 做一个团队站会追踪看板，配置飞书每日定时汇总提醒，并用 `toolbay deploy` 发布上线后把访问链接给我。

*（想先在官方演示环境试玩？将 `<your-host>` 替换为 `toolbay.kapukapu.cn` 即可。）*

### 3. 通过 Streamable HTTP MCP 连接（全局 `POST /mcp` 与单应用 `POST /mcp/{slug}`）

<details>
<summary>MCP 客户端配置片段（全局 <code>/mcp</code> 与单应用 <code>/mcp/{slug}</code>）</summary>

ToolBay 同时提供全局 Streamable HTTP JSON-RPC 2.0 MCP 端点 `/mcp`（覆盖应用发布、KV/数据表读写与 Action 调用）及单应用专属语义化 MCP 端点 `/mcp/{slug}`（由 `toolbay.api.json`、`kind: "script"` 脚本与 `mcp_gateway` 自动生成）。运行 `toolbay api mcp <slug>` 可直接获取单应用配置片段：

```json
{
  "mcpServers": {
    "toolbay": {
      "type": "http",
      "url": "http://localhost:6080/mcp",
      "headers": {
        "Authorization": "Bearer tb_your_token_here"
      }
    }
  }
}
```

</details>

---

## 架构与核心能力

### 微应用边界宪章（`L0–L4` + 边界外 `Tier 2`）

ToolBay 保持单二进制轻盈与高安全性的核心在于清晰的能力边界。满足以下三问的业务均适合一条 `toolbay deploy` 原生交付：**①** 短周期计算（单次请求 `<= 30s` / 定时同步 `<= 120s`）或单次请求内流式返回；**②** 状态完全外置（`KV` / `Table` / `Blobs` / `Secrets`）；**③** 属于 Web / HTTP / JSON / MCP 协议编排层，无需宿主机任意 OS 子进程执行。

| 能力层级 | 平台原语 | 典型微应用场景 |
| :--- | :--- | :--- |
| **`L0` 静态包 / 浏览器 Wasm** | 单页 HTML 或 Vite/React/Tailwind + 浏览器 Wasm（按需 `--cross-origin-isolated`） | 格式转换、图表工具、浏览器端 PDF/音视频工具、内部手册 |
| **`L1` 数据原语 + 声明式 API** | `ToolBay.kv` / `table` / `auth` / `blobs` + `toolbay.api.json` + `/mcp/{slug}`（`spa-crud`） | 拼好饭、投稿目录、工单/审批看板、问卷表单 |
| **`L2` 定时同步任务** | Wazero/QuickJS 隔离定时脚本（`toolbay job`）+ `notify` 飞书卡片（`sync-dashboard`） | 外部接口定时同步、汇总播报、异常告警 |
| **`L3` 请求函数与零拷贝流式透传** | `/_fn/{slug}/*`、`ctx.crypto`、`ctx.conn(name)`、Go `ctx.proxyStream`、`kind: "script"` MCP 与 `mcp_gateway`（`ai-chat`、`webhook-bot`、`mcp-hub`） | 流式 AI 助手、飞书/GitHub 实时机器人、远程 Streamable HTTP MCP 聚合管控台 |
| **`L4` 持久化轻工作流** | SQLite 步骤日志（`step.run` / `step.sleep` / `step.waitForEvent`，休眠 0 内存）（`toolbay wf`） | 跨小时延迟提醒、人工点击审批与异步补偿 |
| **`Tier 2` 外部重服务** | 独立部署后经 `conn`（`upstream_mcp` / `llm_provider` / `external_http`）纳管凭据与代理 | 本地 `stdio` 版 MCPHub（`npx`/`uvx`）、Playwright、Python/ML、FFmpeg、WS 长连 |

### 系统拓扑

```mermaid
flowchart LR
    Creator["创作者 / AI Agent<br/>(浏览器, toolbay CLI, MCP 客户端)"] -->|":6080 HTTPS / HTTP"| Control["控制面 (:6080)<br/>Studio UI · OIDC/飞书认证 · 管理 API · /mcp · /mcp/{slug}"]
    Viewer["访问者 / Webhook<br/>(浏览器, 飞书, GitHub)"] -->|":6081 或 *.app.domain"| Sandbox["隔离沙箱 (:6081)<br/>无 Cookie 应用运行面 · /_sdk/ · /_data/{slug}/* · /_fn/{slug}/*"]
    Sandbox -->|"ctx.conn 与零拷贝 proxyStream"| Upstream["外部 / 内网服务<br/>(LLM 网关, 上游 MCP, REST 接口)"]
    Control --> Store["/pb_data<br/>SQLite (data.db) + CAS 对象存储 (cas/)"]
    Sandbox --> Store
```

| 端口 | 职责 | 核心路由 |
| :--- | :--- | :--- |
| **`6080`** | **控制面与数据后台** | `/`（兔贝 ToolBay Studio）、`/_/`（PocketBase 管理台）、`/api/toolbay/*`、`/api/v2/apps/{slug}/*`、`/mcp`、`/mcp/{slug}`、`/skills/toolbay/SKILL.md`、`/downloads/toolbay-cli.tgz` |
| **`6081`** | **无 Cookie 沙箱运行面** | `/t/{slug}/`、`/t/{slug}/v/{version}/`、自定义域名与泛域名路由、`/_sdk/toolbay.js`、`/_sdk/favicon.png`、`/_sdk/logo.png`、`/_data/{slug}/*`、`/_fn/{slug}/*` |

### 核心能力一览

- **零门槛发布、CAS 不可变版本与内置 PWA**：支持拖拽或 `toolbay deploy` 发布 `.html`、`.zip`（自动剥离单层 `dist/` 并防御 Zip-Slip）或静态目录；SHA-256 内容寻址支持历史版本独立预览、干净无注入源码拉取（`toolbay pull`）与秒级无损回滚；自动提供 PWA（`manifest.webmanifest`、`sw.js`、`ToolBay.pwa`）及全栈 SEO（`allow_index`、`1200×630` 动态 OG 卡片、按版本缓存 CAS 缩略图、`/sitemap.xml`、`/explore`）。
- **双 Origin 隔离沙箱与免后端数据云**：登录态留在 `:6080`，微应用运行在无 Cookie 的 `:6081` 或泛域名 `https://{slug}.app.<domain>/`，默认严格 CSP（`connect-src 'self'`）并自动注入 `window.ToolBay` SDK；提供应用隔离 KV 与结构化数据表、表级 ACL（`read_write` / `append_only` / `read_only`）、过滤分页查询、乐观锁（`409 Conflict`）、版本化不可变资产包托管（`ToolBay.blobs`）、安全缓存 GitHub 代理（`--proxy-allow`）、PV/UV 埋点与分版本用户反馈。
- **请求函数（`/_fn`）、零拷贝流式透传与持久化轻工作流**：每次请求运行全新预热 **Wazero + QuickJS** WebAssembly 实例（热启 ~15–20ms，实时并发池与后台任务池物理隔离），支持 `public` / `visitor` / `workspace` / `token` 鉴权与 `ctx.crypto` 验签；通过 `ctx.conn` 在 Go 宿主注入加密连接器凭据（原始密钥零暴露给脚本）；通过 `ctx.proxyStream` 将 SSE 与 Streamable HTTP 交由 Go 零拷贝 `StreamProxy` 转发（长流期间 Wasm 占用 `0` 内存）；并提供定时 JS 任务（`toolbay job`）与 SQLite 持久化工作流（`toolbay wf`，休眠期 `0` 内存）。
- **声明式 API、OpenAPI 3.1、可编程 MCP 与通知自动化**：通过 `toolbay.api.json` 自动生成 OpenAPI 3.1、语义化 REST Action 与专属 `/mcp/{slug}`，原生支持 CRUD、`kind: "script"` 自定义脚本与远程 Streamable HTTP `mcp_gateway` 聚合；支持按个人/工作区/平台复用的加密通知连接器（飞书交互卡片、带 `X-ToolBay-Signature` 签名的出站 Webhook）、时区感知 Cron 调度与事件触发规则（内置 SSRF 防护）。
- **多工作空间、企业 SSO 与内网安全治理**：显式 `Platform → Workspace → Member → App` 四层 RBAC（`owner` / `admin` / `developer` / `viewer`），支持通用 OIDC（Logto、Keycloak，PKCE `S256`）与飞书 OAuth2 登录；支持 `strict` 与 `intranet` 双运行档位（`TOOLBAY_RUNTIME_PROFILE`）、两级内网白名单授权（`workspace_grants ∩ platform_pool`，永久硬封禁云元数据与回环地址）、访问口令、按需二创复用（`allow_remix`）与四态优雅日落（`active` / `archived` / `sunsetting` / `offline`）及 `409` 删除保护。
- **单节点生产级运维**：全量状态收口于单个 `TOOLBAY_DATA_DIR` 目录，内置批量刷盘统计与函数日志、弱 `ETag` 与预压缩分发优化、内置 PoW / Cloudflare Turnstile 防刷、邀请码自适应注册突发限流、API 令牌归属隔离与全站审计，以及不停机 `VACUUM INTO` 在线热备与 CAS 孤儿垃圾回收。

---

## `window.ToolBay` 前端 SDK 速查

托管页面无需手动引入 `<script>` 或搭建后端接口，沙箱自动注入 `window.ToolBay` 与默认图标（`toolbay init <slug>` 还会生成 `src/toolbay.d.ts`，执行 `toolbay sdk` 可查看完整清单）：

```js
// 1. 获取运行时上下文与生命周期状态
const info = ToolBay.info();
// { slug, toolName, version, readOnly, kvReadOnly, tableAcl, preview, apiBase, fnBase, blobsBase, proxyBase, proxyAllow, pwa, lifecycle }

// 2. 键值存储 (KV) 与结构化数据表 CRUD（支持 CSV/JSON 导出）
await ToolBay.kv.set('settings', { cutoff: '11:45' });
const orders = ToolBay.table('orders');
const row = await orders.add({ member: '张三', item: '牛肉粿条', price: 34 });
const rows = await orders.list(100);
await orders.update(row.id, { paid: true });
window.open(orders.exportUrl('csv'), '_blank');

// 3. 请求函数（/_fn/{slug}/*）与零拷贝 SSE / Streamable HTTP 流式读取
const status = await ToolBay.fn.call('/gateway/status', { method: 'GET' });
await ToolBay.fn.stream('/chat', {
  json: { messages: [{ role: 'user', content: '你好！' }] },
  onEvent: (ev) => console.log(ev.data),
});

// 4. 沙箱认证、不可变发布包、GitHub 代理、PWA、埋点与用户反馈
const user = await ToolBay.auth.getUser(); // { id, name, handle, avatar } | null
await ToolBay.blobs.upload(archiveFile, { packageId: 'my-pkg', version: '1.0.0' });
const versions = await ToolBay.blobs.versions('my-pkg');
const repo = await ToolBay.proxy.githubRepo('Sivan757', 'toolbay'); // 需开启 --proxy-allow
ToolBay.track('submit', { mode: 'quick' });
await ToolBay.feedback({ kind: 'idea', rating: 5, content: '希望能按日期筛选' });
```

---

## 运维维护与环境变量配置

ToolBay 内置单节点存储巡检、运行时遥测、CAS 孤儿清理与 SQLite 在线热备份，无需停机即可完成维护（管理台 **系统存储与维护** 面板亦可一键操作）：

```bash
toolbay admin status --json                 # 查看 SQLite 体积、CAS 对象与待刷盘队列
toolbay admin runtime-stats --hours 24      # 汇总定时任务、函数与工作流调用及异常排行
toolbay admin gc --json                     # 安全清理未被引用的 CAS 孤儿对象
toolbay admin backup -o ./backup.db --json  # 通过 SQLite VACUUM INTO 生成在线热备份
```

<details>
<summary>完整环境变量配置参考（与 <code>deploy/.env.example</code> 及 <code>internal/config/config.go</code> 100% 同步）</summary>

所有配置均通过环境变量加载（模板见 [`deploy/.env.example`](deploy/.env.example)，源码定义见 [`internal/config/config.go`](internal/config/config.go)）：

#### 基础服务、端口与域名

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `TOOLBAY_PORT` | `6080` | 控制面 HTTP 端口（Studio UI、REST API、`/_/` 后台、`/mcp`）。 |
| `TOOLBAY_SANDBOX_PORT` | `6081` | 隔离沙箱 HTTP 端口（托管微应用、`/_data/*` 与 `/_fn/*`）。 |
| `TOOLBAY_SANDBOX_BASE_URL` | `""` | 显式指定公网沙箱基础地址（例如 `https://sandbox.example.com`）。 |
| `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` | `""` | 泛域名沙箱隔离域名（`https://{slug}.<domain>/`，支持带自定义端口）。 |
| `TOOLBAY_STUDIO_URL` | `""` | 显式指定 Studio 访问地址（用于构造 OIDC 回调地址；泛域名以 `app.` 开头时自动推导）。 |
| `TOOLBAY_CUSTOM_DOMAINS` | `""` | 自定义独立域名映射（逗号分隔 `host=slug`），将独立域名直接路由到指定微应用。 |
| `TOOLBAY_DATA_DIR` | `./pb_data` | 持久化目录，存放 SQLite (`data.db`) 与 CAS 对象 (`cas/`)。容器默认 `/pb_data`。 |
| `TOOLBAY_SEED_DEMOS` | `true` | 首次初始化时是否自动注入官方内置示例应用（`home`、`lab`、`terms`、`privacy`）。 |

#### 身份认证、OIDC / 飞书 SSO 与注册防刷

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `TOOLBAY_AUTH_PB_URL` | `""` | 可选：外部共享 PocketBase `users` 认证服务地址；留空则使用内置本地用户表。 |
| `TOOLBAY_ADMIN_EMAIL` | `admin@toolbay.local` | 初始 PocketBase 超级管理员及默认 ToolBay 管理员邮箱。 |
| `TOOLBAY_ADMIN_PASSWORD` | *(开发默认值)* | 初始管理员密码。**生产部署时请务必修改为强密码。** |
| `TOOLBAY_SECRET` | *(自动生成)* | HMAC 与 AES-256-GCM 主密钥；留空时首次启动自动生成并持久化至 `<TOOLBAY_DATA_DIR>/.toolbay_secret`。 |
| `TOOLBAY_REQUIRE_INVITE` | `false` | 是否开启注册邀请码限制（`true` / `false`）。 |
| `TOOLBAY_REGISTER_IP_PER_HOUR` | `0` | 可选：单 IP 每小时注册上限覆盖（`0` 自动选档：开放 `3/h`，邀请码模式 `15/h`）。 |
| `TOOLBAY_REGISTER_IP_BURST` | `0` | 可选：单 IP 注册突发桶覆盖（`0` 自动选档：开放 `2`，邀请码模式 `8`）。 |
| `TOOLBAY_REGISTER_GLOBAL_PER_HOUR` | `0` | 可选：全站每小时注册上限覆盖（`0` 自动选档：开放 `20/h`，邀请码模式 `120/h`）。 |
| `TOOLBAY_REGISTER_GLOBAL_BURST` | `0` | 可选：全站注册突发桶覆盖（`0` 自动选档：开放 `8`，邀请码模式 `40`）。 |
| `TOOLBAY_TURNSTILE_SITE_KEY` | `""` | Cloudflare Turnstile Site Key；未配置或网络不可达时自动降级为内置 PoW 校验。 |
| `TOOLBAY_TURNSTILE_SECRET_KEY` | `""` | Cloudflare Turnstile Secret Key（需与 `TOOLBAY_TURNSTILE_SITE_KEY` 同时配置）。 |
| `TOOLBAY_OIDC_SLUG` | `oidc` | 环境变量引导 OIDC/OAuth2 登录源的 `slug`（回调：`{TOOLBAY_STUDIO_URL}/api/toolbay/auth/oidc/{slug}/callback`）。 |
| `TOOLBAY_OIDC_NAME` | `SSO 登录` | 登录弹窗中展示的外部 SSO 按钮名称。 |
| `TOOLBAY_OIDC_TYPE` | `oidc` | 登录协议类型：`oidc`（通用 Discovery/JWKS，如 Logto/Keycloak）或 `feishu`（飞书 OAuth2）。 |
| `TOOLBAY_OIDC_ISSUER` | `""` | OIDC Issuer URL（如 `https://sso.example.com/oidc`）；配合 Client ID/Secret 启动自动幂等引导。 |
| `TOOLBAY_OIDC_CLIENT_ID` | `""` | OIDC / 飞书 OAuth2 Client ID / App ID。 |
| `TOOLBAY_OIDC_CLIENT_SECRET` | `""` | OIDC / 飞书 OAuth2 Client Secret / App Secret（以 AES-256-GCM 加密入库）。 |
| `TOOLBAY_OIDC_SCOPES` | `openid profile email` | 空格分隔的 OAuth2/OIDC 授权 scopes。 |
| `TOOLBAY_OIDC_AUTO_REGISTER` | `true` | 首次外部登录自动创建用户档案与个人工作空间。 |
| `TOOLBAY_OIDC_AUTO_LINK_EMAIL` | `true` | 当 IdP 返回已验证邮箱（`email_verified=true`）时自动关联存量账号。 |
| `TOOLBAY_OIDC_ADMIN_EMAILS` | `""` | 逗号分隔邮箱白名单，OIDC 登录命中时授予平台管理员角色。 |
| `TOOLBAY_OIDC_ADMIN_ROLES` | `""` | 逗号分隔 OIDC `roles` Claim 白名单，命中时授予平台管理员角色。 |
| `TOOLBAY_OIDC_PROVIDERS_JSON` | `""` | 可选：一次引导多个 OIDC/飞书登录源的 JSON 数组。 |
| `TOOLBAY_DISABLE_PASSWORD_LOGIN` | `false` | 设为 `true` 时前端隐藏普通邮箱密码表单，仅展示 OIDC/SSO 登录按钮。 |
| `TOOLBAY_SESSION_TTL_HOURS` | `168` | Studio Session JWT 有效期（小时，默认 7 天）。 |

#### 配额、发布包、通知与代理

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `TOOLBAY_MAX_TOOLS_PER_USER` | `5` | 每位用户默认可创建的微应用数量上限（`0` 表示不限，可在管理后台覆盖）。 |
| `TOOLBAY_MAX_VERSIONS_PER_TOOL` | `3` | 每个微应用保留的不可变历史版本上限（`0` 表示不限，当前线上版本始终受保护）。 |
| `TOOLBAY_GITHUB_TOKEN` | `""` | 可选：GitHub Personal Access Token，用于提升 `GET /_proxy/github/repos/{owner}/{repo}` 代理速率限制。 |
| `TOOLBAY_MAX_BLOB_BYTES` | `15728640` *(15 MiB)* | 单次 `ToolBay.blobs` 发布包上传的最大字节数限制。 |
| `TOOLBAY_MAX_BLOB_TOTAL_BYTES` | `209715200` *(200 MiB)* | 单个微应用下所有 `ToolBay.blobs` 发布包的累计存储容量上限（字节）。 |
| `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS` | `false` | 是否允许出站 Webhook 与用户级通知连接器访问环回/内网/保留 IP（默认 `false` 开启 SSRF 防护）。 |
| `TOOLBAY_NOTIFY_TICK_SECONDS` | `15` | 定时通知 Cron 调度轮询周期（秒，范围 `5..60`）。 |

#### 运行档位、定时脚本、请求函数、流式透传与轻工作流

| 环境变量 | 默认值 (`strict`) | `intranet` 档位 | 说明 |
| :--- | :--- | :--- | :--- |
| `TOOLBAY_RUNTIME_PROFILE` | `strict` | `intranet` | 运行策略档位（`strict`：公网偏严配额，限管理员与空间 `owner`/`admin`；`intranet`：内网放宽配额并允许空间 `developer`）。 |
| `TOOLBAY_JOBS_ENABLED` | `true` | `true` | 是否启用受控定时脚本（`wazero` + QuickJS WebAssembly 硬内存隔离）。 |
| `TOOLBAY_JOBS_MIN_INTERVAL_MINUTES` | `15` | `1` | 定时脚本相邻触发的最小允许间隔（分钟，`1..1440`）。 |
| `TOOLBAY_JOBS_MAX_CONCURRENT` | `2` | `4` | 全局最大并发定时任务数（`1..16`）。 |
| `TOOLBAY_JOBS_MAX_MEMORY_MB` | `32` | `32` | 单次任务 Wasm 线性内存硬上限（MiB，`16..256`）。 |
| `TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS` | `120` | `120` | 单次任务硬超时上限（秒，`10..300`，单任务默认 `60`）。 |
| `TOOLBAY_JOBS_MAX_PER_TOOL` | `3` | `10` | 单个微应用最多创建的定时脚本数（`1..50`）。 |
| `TOOLBAY_JOBS_TICK_SECONDS` | `15` | `15` | 定时脚本 Cron 调度轮询间隔（秒，`5..60`）。 |
| `TOOLBAY_FN_ENABLED` | `true` | `true` | 是否启用请求触发函数（`/_fn/{slug}/*`）与 `kind: "script"` MCP Action。 |
| `TOOLBAY_FN_MAX_CONCURRENT` | `8` | `16` | 实时请求函数并发池上限（`1..64`，与后台定时任务/工作流物理隔离）。 |
| `TOOLBAY_FN_MAX_MEMORY_MB` | `32` | `64` | 单次请求函数 Wasm 线性内存硬上限（MiB，`16..256`）。 |
| `TOOLBAY_FN_MAX_TIMEOUT_SECONDS` | `30` | `60` | 单次请求函数硬超时上限（秒，`1..120`，单函数默认 `15`）。 |
| `TOOLBAY_FN_MAX_PER_TOOL` | `10` | `30` | 单个微应用最多创建的请求函数数（`1..100`）。 |
| `TOOLBAY_STREAM_IDLE_TIMEOUT_SECONDS` | `60` | `60` | Go 宿主零拷贝 `ctx.proxyStream` 流式转发空闲断连超时（秒，`5..300`）。 |
| `TOOLBAY_STREAM_MAX_DURATION_SECONDS` | `300` | `300` | Go 宿主零拷贝 `ctx.proxyStream` 流式转发最大总时长（秒，`10..1800`）。 |
| `TOOLBAY_WORKFLOW_ENABLED` | `true` | `true` | 是否启用 SQLite 持久化轻工作流（`step.run` / `step.sleep` / `step.waitForEvent`）。 |
| `TOOLBAY_WORKFLOW_MAX_PER_TOOL` | `5` | `20` | 单个微应用最多创建的持久化工作流数（`1..100`）。 |
| `TOOLBAY_WORKFLOW_MAX_CONCURRENT` | `2` | `4` | 全局最大并发工作流步进数（`1..32`）。 |

> **两级内网白名单授权**：平台管理员在**「管理后台 → 平台设置」**维护全局内网主机池（`platform_private_host_allowlist`），并通过 `toolbay ws private-hosts set` 为工作区分配子集（运行时强制交集 `workspace_grants ∩ platform_pool`）。云厂商元数据（`169.254.0.0/16`、`fe80::/10`、`fd00:ec2::254`、`100.100.100.200`、`metadata.google.internal`、`metadata.goog`）与回环地址永久硬封禁。

</details>

---

## 相关文档与开源协议

- [English README](README.md)
- [CLI 完整手册（`toolbay-cli`）](cli/README.md) · [权威 Agent Skill（`SKILL.md`）](skills/toolbay/SKILL.md)
- [版本路线图 (Roadmap)](ROADMAP.md) · [双语更新日志 (Changelog · English / 中文)](CHANGELOG.md)
- [架构决策记录 (ADRs)](docs/adr/README.md)
- [贡献指南 (Contributing)](CONTRIBUTING.md) · [发版规范 (Releasing)](RELEASING.md) · [安全说明 (Security)](SECURITY.md) · [行为准则 (Code of Conduct)](CODE_OF_CONDUCT.md)

基于 [MIT 协议](LICENSE) 开源发布。
