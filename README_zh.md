# 兔贝 ToolBay

**开源、自托管的 AI 微应用发布平台、双 Origin 隔离沙箱与免后端在线数据云 —— 单二进制 / 单容器即可运行。**

[![CI](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml/badge.svg)](https://github.com/Sivan757/toolbay/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Sivan757/toolbay)](https://github.com/Sivan757/toolbay/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Sivan757/toolbay)](go.mod)
[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io%2Fsivan757%2Ftoolbay-blue?logo=docker)](https://github.com/Sivan757/toolbay/pkgs/container/toolbay)

[English](README.md) · [版本路线图](ROADMAP.md) · [更新日志](CHANGELOG.md) · [贡献指南](CONTRIBUTING.md) · [发版规范](RELEASING.md) · [行为准则](CODE_OF_CONDUCT.md) · [安全说明](SECURITY.md) · [MIT 协议](LICENSE)

---

**兔贝 ToolBay** 让单页 HTML、前端静态构建包（`dist/`）或 AI 生成的应用代码在几秒内变成可分享、可版本回滚的在线微应用——内置无 Cookie 隔离沙箱、免后端 KV 与结构化数据表、PV/UV 统计分析、版本化反馈闭环以及 AI 原生 CLI 与 Agent Skill 工作流。基于 [PocketBase](https://pocketbase.io/)（MIT）与纯 Go SQLite（`CGO_ENABLED=0`）构建，单节点零外部数据库依赖即可稳定运行。

## 核心特性

- **单 HTML / 静态 ZIP 零门槛上线**：支持拖拽 `.html` / `.zip`（自动剥离单层 `dist/` 目录并防御 Zip-Slip 路径穿越）、直接粘贴 HTML 或通过 `toolbay deploy` 一键部署。
- **CAS 内容寻址、源码拉取与不可变版本回滚**：基于 SHA-256 去重存储历史版本；任意历史版本均可独立预览、通过 `toolbay pull` 或控制台“版本历史”下载未注入 SDK 的干净源码包，并一键回滚而不影响线上 KV/表数据。
- **双 Origin 隔离沙箱（`:6080` + `:6081`）**：控制面 Studio 与用户登录态运行在 `:6080`，微应用运行在无 Cookie 的 `:6081`（或泛域名 `https://{slug}.app.<domain>/`），默认下发严格 CSP（`connect-src 'self'`）并自动注入 `window.ToolBay` SDK 与默认品牌图标兜底。
- **免后端 KV、结构化数据表与乐观锁**：通过 `ToolBay.kv` 与 `ToolBay.table(name)` 持久化业务数据，由 Tool-Scoped HMAC Token（`/_data/{slug}/*`）严格隔离跨应用访问，支持 Studio 可视化编辑、条件过滤分页查询（`where`、`q`、`sort`、`offset`）、乐观并发控制（`expected_updated`、`expect`，冲突返回 `409 Conflict`）以及 CSV / JSON / 全量备份导出。
- **声明式应用 API、可编程 MCP（`kind: "script"`）与远程 `mcp_gateway`**：通过 `toolbay.api.json`（支持 HTML 内嵌 `<script type="application/toolbay-api+json">`、ZIP 根目录或 `--api-spec`）将任意微应用暴露为强类型后端服务，自动生成 OpenAPI 3.1（`/api/v2/apps/{slug}/openapi.json`）、REST Action（`/api/v2/apps/{slug}/actions/{action}`）以及专属 Streamable HTTP MCP 端点（`/mcp/{slug}`），原生支持声明式 CRUD、自定义 `kind: "script"` 脚本与远程 Streamable HTTP MCP 聚合。
- **请求触发函数（`/_fn`）、Go 宿主零拷贝流式透传与持久化轻工作流**：在独立实时并发池中运行每次全新隔离的预热 QuickJS/Wasm 请求函数（`/_fn/{slug}/*`，热启 ~15–20ms，支持 `public`/`visitor`/`workspace`/`token` 四种鉴权与 `ctx.crypto` 验签）；通过 `ctx.proxyStream` 实现“Wasm 毫秒级鉴权即销毁 + Go 原生零拷贝转发 SSE / Streamable HTTP”，长流期间 Wasm 占用 `0` 内存；通过 `ctx.conn(name)` 在 Go 宿主侧注入加密连接器凭据（`llm_provider`、`upstream_mcp`、`external_http`），向脚本零暴露原始密钥；并提供 SQLite 持久化轻工作流（`step.run`/`step.sleep`/`step.waitForEvent`，休眠/等待期 0 内存）。
- **双环境运行档位（`strict` / `intranet`）与两级内网白名单授权**：通过 `TOOLBAY_RUNTIME_PROFILE` 在公网严控档与企业内网自托管档之间一键切换；以 `workspace_grants ∩ platform_pool` 隔离跨工作区内网横向访问并永久硬封禁云元数据与回环地址；管理员可通过 `toolbay admin runtime-stats` 一览定时任务、函数与工作流的调用与异常排行。
- **显式多工作空间与团队 RBAC**：采用显式 `Platform → Workspace → Member → App` 四层资源架构（`personal` 个人空间与 `team` 团队空间，支持 `owner` / `admin` / `developer` / `viewer` 角色），保留全局唯一应用 `slug` 并无损自动回填存量应用。
- **平台级 OIDC 与飞书 OAuth2 统一登录**：支持通用 OIDC（如 Logto、Keycloak，动态解析 Discovery 与 ES256/ES384/ES512/RS*/EdDSA JWKS + PKCE `S256`）及飞书网页 OAuth2，可通过管理后台或环境变量引导配置；登录仅负责身份认证与基础资料/头像同步（`ToolBay.auth.getUser()` 返回 `{ id, name, handle, avatar }`）。
- **可复用通知连接器与定时/事件通知规则**：支持按个人/工作空间/平台作用域配置加密存储的复用连接器（飞书自定义群机器人 Webhook 含签名校验与富文本卡片、通用 Webhook，并预留飞书自建应用扩展），应用可配置支持 IANA 时区的 5 段 Cron 或事件触发规则、安全 `{{...}}` 模板、可选轻量 KV/表摘要、同步测试发送、投递审计日志与默认拒绝私网 SSRF 防护。
- **HMAC 签名出站 Webhook**：支持订阅 `row.*`、`kv.updated`、`action.executed` 与 `feedback.created` 事件，携带 `X-ToolBay-Signature: sha256=<hex>`（基于 `<timestamp>.<rawBody>` 计算），提供投递记录、同步测试拨测与默认内网 SSRF 防护。
- **沙箱认证、版本化资产托管与安全 GitHub 代理**：内置沙箱用户认证（`ToolBay.auth` 支持头像透传）、作者绑定的不可变 `.zip`/`.tar.gz`/`.tgz` 发布包托管（`ToolBay.blobs`、公开 `/_blobs/{slug}/{pkg}/versions.json` 清单及 `toolbay blobs ls|rm`），以及默认关闭、按 `--proxy-allow` 显式放行的缓存 GitHub 仓库代理（`ToolBay.proxy.githubRepo`）。
- **精细权限控制与优雅日落（Graceful Sunset）**：支持 `public` / `private`（仅限链接）可见性、4–32 位访问口令、数据只读模式、按需开启的二创复用（`allow_remix` / `toolbay remix`），以及 `active` / `archived` / `sunsetting` / `offline` 四态生命周期与 `409` 删除保护。
- **内置 PV/UV 统计与版本化反馈**：自动统计访问量与独立访客，支持 `ToolBay.track(event)` 自定义事件埋点与 `ToolBay.feedback()` 分版本用户反馈流转（`open` / `resolved`）。
- **AI 原生 CLI（`v0.14.0`）、5 套黄金模板、渐进式 Agent Skill 与 MCP**：提供零依赖 `toolbay` CLI（支持浏览器 OAuth2 PKCE 与无头 `--device` 授权）、5 套开箱即用的黄金模板（`spa-crud`、`ai-chat`、`webhook-bot`、`mcp-hub`、`sync-dashboard`）、`toolbay.json` 声明式函数/工作流同步部署、面向 Claude Code / Cursor / Codex / Antigravity 的渐进式 `SKILL.md` + `references/*.md`，以及全局 `/mcp` 与单应用 `/mcp/{slug}` Streamable HTTP 服务。
- **全栈 SEO、卡片缩略图缓存与专题发现**：支持应用级 `allow_index` 收录开关、自动归一化 `canonical`、纯 Go 生成的 `1200×630` 动态 OG 分享卡片（`/_sdk/og/{slug}.png`）、按版本缓存的 CAS 广场卡片缩略图（`PNG`/`JPG`/`WebP` `immutable` 强缓存、CLI 发布自动本地截图及卡片按需实时预览）、`/robots.txt`、动态 `/sitemap.xml`、服务端渲染专题目录页 `/explore`，以及私有/退场页面的 `noindex` 严格隔离。
- **开箱即用 PWA 支持（Studio 与托管微应用）**：ToolBay Studio 与所有托管微应用均自动提供 `manifest.webmanifest`、带离线回退与版本缓存清理的 `sw.js` Service Worker、桌面/主屏幕图标兜底、CSP `worker-src`/`manifest-src` 放行以及 `ToolBay.pwa` 安装辅助 API（`isStandalone()`、`canInstall()`、`promptInstall()`、`onInstallable()`）。
- **单节点运维套件**：支持批量合并刷盘统计、CAS 孤儿文件垃圾回收、SQLite `VACUUM INTO` 在线热备份（`toolbay admin status|gc|backup` 与管理台 **系统存储与维护** 面板），以及内置 PoW / Cloudflare Turnstile 防刷与邀请码配额体系。

---

## 微应用边界宪章与架构概览

ToolBay 的核心定位是**单 Go 二进制 + SQLite 的 AI 原生微应用平台**，而非容器/K8s PaaS。凡满足以下三问的业务均适合一条 `toolbay deploy` 原生交付：① 短周期计算（单次请求 `<= 30s` / 定时同步 `<= 120s`）或单次请求内流式返回；② 状态完全外置（`KV`/`Table`/`Blobs`/`Secrets`）；③ 属于 Web / HTTP / JSON / MCP 协议编排层，无需宿主机任意 OS 子进程执行。

| 能力层级 | 平台原语 | 典型微应用场景 |
| :--- | :--- | :--- |
| **`L0` 静态包 / 浏览器 Wasm** | 单页 HTML 或 Vite/React/Tailwind + 浏览器 Wasm（按需 `--cross-origin-isolated`） | 格式转换、图表工具、浏览器端 PDF/音视频工具、内部手册 |
| **`L1` 数据原语 + 声明式 API** | `ToolBay.kv`/`table`/`auth`/`blobs` + `toolbay.api.json` + `/mcp/{slug}`（`spa-crud`） | 拼好饭、投稿目录、工单/审批看板、问卷表单 |
| **`L2` 定时同步任务** | Wazero/QuickJS 隔离定时脚本（`toolbay job`）+ `notify` 飞书卡片（`sync-dashboard`） | 外部接口定时同步、汇总播报、异常告警 |
| **`L3` 请求函数与零拷贝流式透传** | `/_fn/{slug}/*`、`ctx.crypto`、`ctx.conn(name)`、Go `ctx.proxyStream`、`kind: "script"` MCP 与 `mcp_gateway`（`ai-chat`、`webhook-bot`、`mcp-hub`） | 流式 AI 助手、飞书/GitHub 实时机器人、远程 Streamable HTTP MCP 聚合管控台 |
| **`L4` 持久化轻工作流** | SQLite 步骤日志（`step.run` / `step.sleep` / `step.waitForEvent`，休眠 0 内存）（`toolbay wf`） | 跨小时延迟提醒、人工点击审批与异步补偿 |
| **边界外（`Tier 2` 外部重服务）** | 独立部署后经 `conn`（`upstream_mcp`/`llm_provider`/`external_http`）纳管凭据与代理 | 本地 `stdio` 版 MCPHub（`npx`/`uvx`）、Playwright、Python/ML、FFmpeg、WS 长连 |

```mermaid
flowchart LR
    Creator["创作者 / AI Agent<br/>(浏览器, toolbay CLI, MCP)"] -->|":6080 HTTPS / HTTP"| Console["控制面 (:6080)<br/>Studio UI · 认证与 OAuth2 · 管理 API · /mcp · /mcp/{slug}"]
    Viewer["访问者 / Webhook<br/>(浏览器, 飞书, GitHub)"] -->|":6081 或 *.app.domain"| Sandbox["隔离沙箱 (:6081)<br/>无 Cookie 应用运行面 · /_sdk/ · /_data/{slug}/* · /_fn/{slug}/*"]
    Console --> Store["/pb_data<br/>SQLite (data.db) + CAS 对象存储 (cas/)"]
    Sandbox --> Store
```

| 端口 | 职责 | 核心路由 |
| :--- | :--- | :--- |
| **`6080`** | **控制面与数据后台** | `/`（兔贝 ToolBay Studio）、`/_/`（PocketBase 管理台）、`/api/toolbay/*`、`/api/v2/apps/{slug}/*`、`/mcp`、`/mcp/{slug}`、`/skills/toolbay/SKILL.md`、`/downloads/toolbay-cli.tgz` |
| **`6081`** | **无 Cookie 沙箱运行面** | `/t/{slug}/`、`/t/{slug}/v/{version}/`、自定义域名与泛域名路由、`/_sdk/toolbay.js`、`/_sdk/favicon.png`、`/_sdk/logo.png`、`/_data/{slug}/*`、`/_fn/{slug}/*` |

所有应用元数据、结构化数据表、统计指标与不可变静态产物均持久化在同一个目录（`TOOLBAY_DATA_DIR`，默认 `./pb_data`，容器内为 `/pb_data`）下。

---

## 快速开始

### 方式一：一键拉起 PB + ToolBay（推荐）

通过以下任意一种方式即可一键部署 **PocketBase（认证后端）+ ToolBay（Studio 与隔离沙箱）** 双容器栈，自动完成随机强密码与密钥生成、端口冲突检测及健康检查：

**1. 零克隆一键脚本**（支持 macOS 与 Linux，无需先 `git clone`）：

```bash
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash
```

如需自定义端口、切换单容器模式或指定内网私有镜像加速地址，可通过 `-s --` 传入参数：

```bash
# 覆盖内网镜像源并自定义端口
curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash -s -- \
  --pb-image registry.example.com/mirror/pocketbase:latest \
  --toolbay-image registry.example.com/mirror/toolbay:latest \
  --port 6080 --sandbox-port 6081 --pb-port 8090

# 本地日常运维（status | logs | stop | restart | upgrade | down）
./scripts/up.sh status --dir ./toolbay-stack
./scripts/up.sh upgrade --dir ./toolbay-stack
```

**2. 通过 `toolbay` CLI**：

```bash
npm install -g toolbay-cli
toolbay stack up
# 支持：toolbay stack status | logs | upgrade | stop | down
```

**3. 通过 `docker-compose.pb.yml`（克隆仓库后使用）**：

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay

cp deploy/.env.example .env
# 编辑 .env，务必设置强密码 TOOLBAY_ADMIN_PASSWORD

docker compose -f docker-compose.pb.yml up -d
# 或使用 Makefile 快捷命令：make up-stack / make status-stack / make down-stack
```

启动后访问：
- **兔贝 ToolBay Studio**：`http://localhost:6080`
- **官方内置微应用（沙箱）**：`http://localhost:6081/t/home/` 与 `http://localhost:6081/t/lab/`
- **PocketBase 管理台（认证库）**：`http://localhost:8090/_/`

> **提示**：如果仅需单容器内置 SQLite 认证模式，可在 `scripts/up.sh` / `toolbay stack up` 中附加 `--mode standalone`，或使用下方方式二。

### 方式二：单容器 Docker Compose / Docker Run

使用内置本地用户表，通过根目录 [`docker-compose.yml`](docker-compose.yml) 启动单容器版 ToolBay：

```bash
git clone https://github.com/Sivan757/toolbay.git
cd toolbay

cp deploy/.env.example .env
# 编辑 .env，务必设置强密码 TOOLBAY_ADMIN_PASSWORD

docker compose up -d
```

或直接使用 `docker run` 启动单容器：

```bash
docker run -d \
  --name toolbay \
  -p 6080:6080 \
  -p 6081:6081 \
  -e TOOLBAY_ADMIN_EMAIL=admin@toolbay.local \
  -e TOOLBAY_ADMIN_PASSWORD=change-me-strong-password \
  -v toolbay_data:/pb_data \
  ghcr.io/sivan757/toolbay:latest
```

启动后访问：
- **兔贝 ToolBay Studio**：`http://localhost:6080`
- **PocketBase 管理台**：`http://localhost:6080/_/`
- **官方内置微应用**：`http://localhost:6081/t/home/` 与 `http://localhost:6081/t/lab/`

如需在生产环境配置 HTTPS 与泛域名 Origin 隔离（`https://{slug}.app.tools.example.com`），请参考 [`deploy/Caddyfile.example`](deploy/Caddyfile.example) 与 [`deploy/docker-compose.yml`](deploy/docker-compose.yml)。

### 方式三：预编译二进制

从 [GitHub Releases](https://github.com/Sivan757/toolbay/releases) 下载对应系统的压缩包并解压运行：

```bash
export TOOLBAY_ADMIN_EMAIL=admin@toolbay.local
export TOOLBAY_ADMIN_PASSWORD=change-me-strong-password
export TOOLBAY_DATA_DIR=./pb_data

./toolbay
```

进程启动后会自动在 `:6080` 提供控制面，在 `:6081` 提供隔离沙箱运行面。

### 方式四：从源码构建

需要 Go（见 [`go.mod`](go.mod)）与 Node.js `>= 18`：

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

### 方式五：AI Agent CLI 与 `/toolbay` Skill

从 npm 或直接从你自建的 ToolBay 实例安装 `toolbay-cli`（支持内网离线环境）：

```bash
# 从 npm 安装
npm install -g toolbay-cli

# 或直接从运行中的 ToolBay 实例安装
npm install -g https://<your-host>/downloads/toolbay-cli.tgz

# 浏览器 OAuth2 (PKCE) 一键登录（无浏览器 SSH 环境可加 --device）
toolbay login --server https://<your-host>

# 安装本地 Agent Skill（支持 Claude Code / Cursor / Codex / Antigravity）
toolbay skill install --agent all

# 发布单页 HTML 或静态目录（协作时可通过 toolbay pull 拉取干净源码继续迭代）
toolbay deploy ./dist --slug weekly-report --name "周报汇总" --passcode 8899
toolbay pull weekly-report -o ./weekly-report-src
```

---

## `window.ToolBay` 前端 SDK 速查

托管在 ToolBay 沙箱中的页面无需手动引入脚本或编写后端接口，网关会自动注入 `window.ToolBay` 与默认图标兜底：

```js
// 1. 获取运行时上下文与生命周期状态
const info = ToolBay.info();
// { slug, toolName, version, readOnly, preview, apiBase, lifecycle }

// 2. 键值存储 (KV)
await ToolBay.kv.set('settings', { cutoff: '11:45' });
const settings = await ToolBay.kv.get('settings');

// 3. 结构化在线表 CRUD 与 CSV/JSON 导出
const orders = ToolBay.table('orders');
const row = await orders.add({ member: '张三', item: '牛肉粿条', price: 34 });
const rows = await orders.list(100);
await orders.update(row.id, { paid: true });
await orders.remove(row.id);
window.open(orders.exportUrl('csv'), '_blank');

// 4. 自定义统计埋点与版本化用户反馈
ToolBay.track('submit');
await ToolBay.feedback({ kind: 'idea', rating: 5, content: '希望能按日期筛选' });

// 5. 请求函数（/_fn/{slug}/*）与零拷贝 SSE / Streamable HTTP 流式读取
const status = await ToolBay.fn.call('/gateway/status', { method: 'GET' });
await ToolBay.fn.stream('/chat', {
  json: { messages: [{ role: 'user', content: '你好！' }] },
  onEvent: (ev) => console.log(ev.data),
});

// 6. 沙箱认证（含 OIDC/飞书同步头像）、版本化资产托管与安全 GitHub 代理
const user = await ToolBay.auth.getUser(); // { id, name, handle, avatar } | null
await ToolBay.blobs.upload('my-pkg', '1.0.0', archiveFile);
const versions = await ToolBay.blobs.versions('my-pkg');
const repo = await ToolBay.proxy.githubRepo('Sivan757', 'toolbay'); // 需开启 --proxy-allow
```

<details>
<summary>可选：标准 HTTP MCP 接入配置（全局 <code>POST /mcp</code> 与单应用 <code>POST /mcp/{slug}</code>）</summary>

ToolBay 同时提供全局 Streamable HTTP MCP 端点 `/mcp`（覆盖读写与 Action 工具）以及按应用自动生成的专属语义化 MCP 端点 `/mcp/{slug}`（基于 `toolbay.api.json` 与数据表生成；可运行 `toolbay api mcp <slug>` 一键生成配置片段）：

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

## 环境变量配置参考

所有配置均通过环境变量加载（源码定义见 [`internal/config/config.go`](internal/config/config.go)，模板见 [`deploy/.env.example`](deploy/.env.example)）：

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `TOOLBAY_PORT` | `6080` | 控制面 HTTP 端口（Studio UI、REST API、`/_/` 后台、`/mcp`）。 |
| `TOOLBAY_SANDBOX_PORT` | `6081` | 隔离沙箱 HTTP 端口（托管微应用与 `/_data/*` 数据接口）。 |
| `TOOLBAY_SANDBOX_BASE_URL` | `""` | 显式指定公网沙箱基础地址（例如 `https://sandbox.example.com`）。 |
| `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` | `""` | 泛域名沙箱隔离域名（例如 `app.example.com` -> `https://{slug}.app.example.com/`）。 |
| `TOOLBAY_STUDIO_URL` | `""` | 显式指定 Studio 访问地址；当泛域名以 `app.` 开头时会自动推导。 |
| `TOOLBAY_AUTH_PB_URL` | `""` | 可选：外部共享 PocketBase `users` 认证服务地址；留空则使用内置本地用户表。 |
| `TOOLBAY_DATA_DIR` | `./pb_data` | 持久化目录，存放 SQLite (`data.db`) 与 CAS 对象 (`cas/`)。容器默认 `/pb_data`。 |
| `TOOLBAY_ADMIN_EMAIL` | `admin@toolbay.local` | 初始 PocketBase 超级管理员及默认 ToolBay 管理员邮箱。 |
| `TOOLBAY_ADMIN_PASSWORD` | *(开发默认值)* | 初始管理员密码。**生产部署时请务必修改为强密码。** |
| `TOOLBAY_SECRET` | *(自动生成)* | HMAC 签名密钥；留空时首次启动自动生成并持久化至 `<TOOLBAY_DATA_DIR>/.toolbay_secret`。 |
| `TOOLBAY_SEED_DEMOS` | `true` | 首次初始化时是否自动注入官方内置示例应用（`home`、`lab`、`terms`、`privacy`）。 |
| `TOOLBAY_MAX_TOOLS_PER_USER` | `5` | 每位用户默认可创建的微应用数量上限（`0` 表示不限，可在管理后台覆盖）。 |
| `TOOLBAY_MAX_VERSIONS_PER_TOOL` | `3` | 每个微应用保留的不可变历史版本上限（`0` 表示不限，当前线上版本始终受保护）。 |
| `TOOLBAY_REQUIRE_INVITE` | `false` | 是否开启注册邀请码限制（`true` / `false`）。 |
| `TOOLBAY_TURNSTILE_SITE_KEY` | `""` | Cloudflare Turnstile Site Key；未配置时自动降级为内置工作量证明（PoW）。 |
| `TOOLBAY_TURNSTILE_SECRET_KEY` | `""` | Cloudflare Turnstile Secret Key（需与 Site Key 同时配置）。 |
| `TOOLBAY_CUSTOM_DOMAINS` | `""` | 自定义域名映射（逗号分隔 `host=slug`），将独立域名直接路由到指定微应用。 |
| `TOOLBAY_GITHUB_TOKEN` | `""` | 可选：GitHub Personal Access Token，用于提升 `GET /_proxy/github/repos/{owner}/{repo}` 代理速率限制。 |
| `TOOLBAY_MAX_BLOB_BYTES` | `15728640` *(15 MiB)* | 可选：单次 `ToolBay.blobs` 发布包上传的最大字节数限制。 |
| `TOOLBAY_MAX_BLOB_TOTAL_BYTES` | `209715200` *(200 MiB)* | 可选：单个微应用下所有 `ToolBay.blobs` 发布包的累计存储容量上限（字节）。 |
| `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS` | `false` | 是否允许出站 Webhook 与用户级通知连接器访问环回/内网/保留 IP（默认 `false` 开启 SSRF 防护；不影响平台管理员配置的 OIDC IdP）。 |
| `TOOLBAY_OIDC_SLUG` | `oidc` | 环境变量引导 OIDC/OAuth2 登录源的 `slug`（回调地址：`{TOOLBAY_STUDIO_URL}/api/toolbay/auth/oidc/{slug}/callback`）。 |
| `TOOLBAY_OIDC_NAME` | `SSO 登录` | 登录弹窗中展示的外部登录按钮名称。 |
| `TOOLBAY_OIDC_TYPE` | `oidc` | 登录协议类型：`oidc`（通用 OIDC Discovery/JWKS，如 Logto）或 `feishu`（飞书 OAuth2）。 |
| `TOOLBAY_OIDC_ISSUER` | `""` | OIDC Issuer URL（如 `https://sso.example.com/oidc`）；配合 Client ID/Secret 启动自动幂等引导。 |
| `TOOLBAY_OIDC_CLIENT_ID` | `""` | OIDC / 飞书 OAuth2 Client ID / App ID。 |
| `TOOLBAY_OIDC_CLIENT_SECRET` | `""` | OIDC / 飞书 OAuth2 Client Secret / App Secret（基于 `TOOLBAY_SECRET` 使用 AES-256-GCM 加密入库）。 |
| `TOOLBAY_OIDC_SCOPES` | `openid profile email` | 空格分隔的 OAuth2/OIDC 授权 scopes。 |
| `TOOLBAY_OIDC_AUTO_REGISTER` | `true` | 首次外部登录自动创建用户档案与个人工作空间。 |
| `TOOLBAY_OIDC_AUTO_LINK_EMAIL` | `true` | 当 IdP 返回已验证邮箱（`email_verified=true`）时自动关联存量账号。 |
| `TOOLBAY_OIDC_ADMIN_EMAILS` | `""` | 逗号分隔邮箱白名单，OIDC 登录命中时授予平台管理员角色。 |
| `TOOLBAY_OIDC_ADMIN_ROLES` | `""` | 逗号分隔 OIDC `roles` Claim 白名单，命中时授予平台管理员角色。 |
| `TOOLBAY_OIDC_PROVIDERS_JSON` | `""` | 可选：一次引导多个 OIDC/飞书登录源的 JSON 数组。 |
| `TOOLBAY_DISABLE_PASSWORD_LOGIN` | `false` | 设为 `true` 时前端隐藏普通邮箱密码表单，仅展示 OIDC 登录按钮。 |
| `TOOLBAY_SESSION_TTL_HOURS` | `168` | Studio Session JWT 有效期（小时，默认 7 天）。 |
| `TOOLBAY_NOTIFY_TICK_SECONDS` | `15` | 定时通知 Cron 调度轮询周期（秒，范围 `5..60`）。 |
| `TOOLBAY_RUNTIME_PROFILE` | `strict` | 运行时策略档位：`strict`（公网默认）或 `intranet`（企业内网自托管预设，放宽配额并允许空间 `developer` 调试脚本）。 |
| `TOOLBAY_JOBS_ENABLED` | `true` | 是否启用平台级受控定时脚本（`wazero` + QuickJS WebAssembly 硬内存隔离）。 |
| `TOOLBAY_JOBS_MIN_INTERVAL_MINUTES` | `15` *(intranet: `1`)* | 定时脚本相邻触发的最小允许间隔（分钟）。 |
| `TOOLBAY_JOBS_MAX_CONCURRENT` | `2` *(intranet: `4`)* | 全局最大并发执行任务数。 |
| `TOOLBAY_JOBS_MAX_MEMORY_MB` | `32` | 单次执行 Wasm 线性内存硬上限（MiB，`16..256`）。 |
| `TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS` | `120` | 单次执行硬超时上限（秒，`10..300`，默认 `60`）。 |
| `TOOLBAY_JOBS_MAX_PER_TOOL` | `3` *(intranet: `10`)* | 单个微应用最多创建的定时脚本数。 |
| `TOOLBAY_JOBS_TICK_SECONDS` | `15` | 定时脚本 Cron 调度轮询间隔（秒，范围 `5..60`）。 |
| `TOOLBAY_FN_ENABLED` | `true` | 是否启用请求触发函数（`/_fn/{slug}/*`）与 `kind: "script"` MCP Action。 |
| `TOOLBAY_FN_MAX_CONCURRENT` | `8` *(intranet: `16`)* | 实时请求函数并发池上限（与后台定时任务/工作流物理隔离）。 |
| `TOOLBAY_FN_MAX_MEMORY_MB` | `32` *(intranet: `64`)* | 单次请求函数 Wasm 线性内存硬上限（MiB）。 |
| `TOOLBAY_FN_MAX_TIMEOUT_SECONDS` | `30` *(intranet: `60`)* | 单次请求函数硬超时上限（秒，默认 `15`）。 |
| `TOOLBAY_FN_MAX_PER_TOOL` | `10` *(intranet: `30`)* | 单个微应用最多创建的请求函数数。 |
| `TOOLBAY_STREAM_IDLE_TIMEOUT_SECONDS` | `60` | Go 宿主零拷贝 `ctx.proxyStream` 流式转发空闲断连超时（秒）。 |
| `TOOLBAY_STREAM_MAX_DURATION_SECONDS` | `300` | Go 宿主零拷贝 `ctx.proxyStream` 流式转发最大总时长（秒）。 |
| `TOOLBAY_WORKFLOW_ENABLED` | `true` | 是否启用 SQLite 持久化轻工作流（`step.run`/`step.sleep`/`step.waitForEvent`）。 |
| `TOOLBAY_WORKFLOW_MAX_PER_TOOL` | `5` *(intranet: `20`)* | 单个微应用最多创建的持久化工作流数。 |
| `TOOLBAY_WORKFLOW_MAX_CONCURRENT` | `2` *(intranet: `4`)* | 全局最大并发工作流步进数。 |

> 内网主机访问采用两级白名单授权：平台管理员在**「管理后台 → 平台设置」**维护全局内网主机池（`platform_private_host_allowlist` / `jobs_private_host_allowlist`），并通过 `toolbay ws private-hosts set` 为工作区分配子集（运行时强制交集 `workspace_grants ∩ platform_pool`）。云厂商元数据（`169.254.0.0/16`、`fe80::/10`、`fd00:ec2::254`、`100.100.100.200`、`metadata.google.internal`）与回环地址始终硬封禁。

---

## 备份与运维维护

ToolBay v0.4+ 内置单节点存储巡检、CAS 孤儿清理与在线热备份能力，无需停机即可完成维护：

```bash
# 查看 SQLite 体积、CAS 对象统计与待刷盘统计队列状态
toolbay admin status --json

# 清理未被任何工具版本引用的 CAS 孤儿对象
toolbay admin gc --json

# 通过 SQLite VACUUM INTO 生成一致性在线热备份
toolbay admin backup --json
```

管理员也可以直接在 Studio 管理后台的 **系统存储与维护** 面板中一键执行状态检查、CAS 垃圾回收与 SQLite 热备份，或在停机/快照窗口直接备份整个 `TOOLBAY_DATA_DIR` 目录。

---

## 相关文档

- [English README](README.md)
- [贡献指南 (Contributing)](CONTRIBUTING.md)
- [行为准则 (Code of Conduct)](CODE_OF_CONDUCT.md)
- [发布与双语发行规范 (Releasing)](RELEASING.md)
- [安全架构与漏洞报告 (Security)](SECURITY.md)
- [版本路线图 (Roadmap)](ROADMAP.md)
- [架构决策记录 (ADRs)](docs/adr/README.md)
- [双语更新日志 (Changelog · English / 中文)](CHANGELOG.md)

## 开源协议

[MIT](LICENSE)
