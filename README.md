# 兔贝 ToolBay

> 开源、单容器、面向轻量创意与企业内网的 **AI 微应用 / 单 HTML 工具托管、不可变版本管理、在线数据中心与 MCP 发布平台**（基于 [PocketBase](https://pocketbase.io/) MIT 底座构建）。

---

## 核心特性

- **单 HTML / 前端静态包零门槛托管**：拖拽 `.html` / `.zip`（自动剥离单层 `dist/` 并防 Zip-Slip 穿越）或直接粘贴代码即可上线。
- **CAS 内容寻址与不可变版本回滚**：基于 SHA-256 去重存储历史版本；支持任意历史版本独立预览、一键切换/回滚线上版本，且线上业务数据不受代码回滚影响。
- **创作者工作台（Creator Console）**：在 兔贝 ToolBay Studio 一站式管理自己发布的工具、版本历史、数据表、分享权限与用户反馈。
- **口令分享与访问控制**：支持公开（`public`）/ 仅限链接（`private`）可见性、4-32 位访问口令保护（`passcode`）、数据只读模式（`data_readonly`）以及创作者按需开启的二创许可（`allow_remix`，默认 `false`）。
- **优雅日落生命周期三件套（Graceful Sunset）与二创复用（Remix）**：
  - **`archived`（只读归档）**：冻结数据写入，沙箱自动渲染隔离的 Shadow DOM 顶部提示条，并提供 `GET /_data/{slug}/backup`（`ToolBay.info().lifecycle.backupUrl`）一键全量导出 KV 与数据表备份。
  - **`sunsetting`（日落公示期）**：支持 1–30 天公示期（默认 7 天），顶部 Shadow DOM 倒计时横幅提示迁移地址（`redirectUrl`）与备份导出；删除未完成日落公示的工具时接口返回 `409`（`requires_sunset: true`）进行安全拦截，亦支持管理员/作者显式 `force` 强制删除。
  - **`offline`（下线公告页）**：沙箱统一返回 `410 Gone` 下线提示页，展示公告、迁移链接及受控二创入口（仅当 `allow_remix` 开启时）。
  - **自定义域名路由与官方单字微应用**：支持通过 `TOOLBAY_CUSTOM_DOMAINS` 将指定域名绑定到目标工具，并通过 `/api/toolbay/public/config` 的 `custom_domains` 自动生效于 Studio 与 CLI。官方内置单字微应用包括：`home`（纯展示官方首页，自定义域名 `www.toolbay.kapukapu.cn`）、`lab`（全能力交互式体验实验室 `lab.app.<domain>`）、`terms`（用户服务协议）与 `privacy`（隐私保护政策）。
- **沙箱自动注入（SDK + 默认 Favicon）**：托管在 兔贝 ToolBay 中的 HTML 无需手动引入脚本或图标，沙箱自动注入 `window.ToolBay` SDK 与默认品牌图标（`/_sdk/favicon.png` 及 `/favicon.ico` 兜底，同步开放 `/_sdk/logo.png`，若页面自定义了图标则以页面自身为准）。
- **内置 PV / UV 分析与版本化反馈**：沙箱自动统计 PV、UV、交互与数据写入量，支持 `ToolBay.track(event)` 自定义埋点事件与 `ToolBay.feedback(...)` 分版本用户反馈及状态流转（`open` / `resolved`）。
- **免后端在线数据管理（`window.ToolBay` SDK）**：沙箱自动为托管页面注入 `ToolBay.kv`（键值存储）与 `ToolBay.table(name)`（结构化数据表 CRUD），并在管理台提供可视化表格浏览、行编辑、搜索与 CSV/JSON 一键导出。
- **企业内网基线安全**：
  - **双端口 Origin 隔离**：管理端（默认 `:6080`）与沙箱运行端（默认 `:6081`）天然分离（亦支持泛域名沙箱），防止 XSS 窃取后台登录态。
  - **严格 CSP + 静态安全扫描**：上传时自动扫描外部 CDN/HTTP URL 与危险脚本模式；沙箱默认下发严格 CSP（`connect-src 'self'`），阻止恶意或 AI 夹带脚本将内网数据外传。
  - **限流与配额保护 + Tool-Scoped HMAC Token**：内置接口限流与存储/单文件配额；每个工具仅能读写自身命名空间的 `/_data/{slug}/...` 数据接口，跨工具越权直接拒绝。
- **多用户自助注册与权限隔离**：支持直接注册登录，并可通过 `TOOLBAY_AUTH_PB_URL` 对接线上共享 PocketBase 的 `users` 统一账号体系（未配置时自动降级为内置本地 PocketBase 用户表）；每个工具、线上数据表与个人 MCP Token 严格按归属权隔离。
- **AI 原生 MCP Server（`/mcp`）**：内置 Streamable HTTP JSON-RPC 2.0 MCP 服务，Cursor / Claude Code 等 AI 工具可直接读取 SDK 规范并一键发布新版本。

---

## 架构概览

| 端口 | 职责 | 主要路由 |
| :--- | :--- | :--- |
| **`6080`** | **控制面 + 数据后台 + MCP** | `/` (兔贝 ToolBay Studio)、`/_/` (PocketBase Admin)、`/api/toolbay/*`、`/mcp` |
| **`6081`** | **Cookieless 沙箱运行面** | `/t/{slug}/`、`/t/{slug}/v/{version}/`（及 `TOOLBAY_CUSTOM_DOMAINS` 自定义域名）、`/_sdk/toolbay.js`、`/_sdk/favicon.png`、`/_sdk/logo.png`、`/favicon.ico`、`/_data/{slug}/*`（含 `/backup`） |

所有静态版本包（`/pb_data/cas`）与 SQLite 数据库（`/pb_data/data.db`）均持久化在同一目录 `/pb_data` 下，单容器无外部数据库依赖即可运行。

---

## 快速自托管（Docker Compose）

`deploy/Dockerfile` 采用轻量化预编译二进制镜像，需先构建前端、同步 CLI 包并编译 Linux amd64 二进制；如需在容器内直接从源码完整构建，请改用 `deploy/Dockerfile.source`：

```bash
cp deploy/.env.example .env
# 修改 .env 中的 TOOLBAY_ADMIN_PASSWORD

# 方式 A：本地预构建二进制后启动（推荐，镜像最小）
./scripts/sync-cli.sh
(cd web && npm install && npm run build)
mkdir -p build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o build/toolbay-linux-amd64 ./cmd/toolbay
docker compose -f deploy/docker-compose.yml up -d --build

# 方式 B：使用 deploy/Dockerfile.source 直接从源码构建镜像
docker build -f deploy/Dockerfile.source -t toolbay:latest .
```

启动后访问：
- **兔贝 ToolBay Studio**: `http://<server-ip>:6080`
- **PocketBase 原生管理后台**: `http://<server-ip>:6080/_/`
- **官方单字微应用**:
  - `home`（纯展示官方首页 / `www.toolbay.kapukapu.cn`）: `http://<server-ip>:6081/t/home/`
  - `lab`（全能力交互体验实验室 / `lab.app.<domain>`）: `http://<server-ip>:6081/t/lab/`
  - `terms`（用户服务协议）: `http://<server-ip>:6081/t/terms/`
  - `privacy`（隐私保护政策）: `http://<server-ip>:6081/t/privacy/`

---

## `window.ToolBay` 前端 SDK 速查

托管在 兔贝 ToolBay 中的 HTML 无需手动引入脚本或配置后端，沙箱网关会自动注入 `window.ToolBay`（以及默认 `/_sdk/favicon.png` / `/favicon.ico` 图标兜底）：

```js
// 0. 运行时上下文与生命周期信息（archived/sunsetting 会自动注入 Shadow DOM 顶部提示条）
const info = ToolBay.info();
// info.lifecycle => { status, sunsetAt, notice, redirectUrl, allowRemix, backupUrl }

// 1. 键值存储 (KV)
await ToolBay.kv.set('notice', { text: '11:45 截单' });
const notice = await ToolBay.kv.get('notice');

// 2. 结构化在线表 (Table CRUD)
const orders = ToolBay.table('orders');
await orders.add({ member: '张三', dish: '牛肉粿条', price: 34 });
const list = await orders.list();
await orders.update(list[0].id, { status: '已付款' });
await orders.remove(list[0].id);

// 3. 一键导出 CSV / JSON 与全量备份（KV + 所有表）
window.open(orders.exportUrl('csv'), '_blank');
// info.lifecycle?.backupUrl => GET /_data/{slug}/backup

// 4. 自定义统计事件 & 版本化用户反馈
ToolBay.track('submit');
await ToolBay.feedback({ kind: 'feature', rating: 5, content: '希望能按日期筛选' });
```

---

## AI 接入：CLI + OAuth2 + Agent Skills（推荐）

无需手动配置 MCP JSON 或复制长 Token，直接安装同仓维护的 CLI（[cli/](cli/)）与官方 Skill（[skills/toolbay/SKILL.md](skills/toolbay/SKILL.md)）：

```bash
# 1. 从 兔贝 ToolBay 实例直接安装 CLI（或后续通过 npm install -g toolbay-cli）
npm install -g https://<your-host>/downloads/toolbay-cli.tgz

# 2. 浏览器 OAuth2（PKCE）一键授权登录（无浏览器环境可用 --device）
toolbay login --server https://<your-host>

# 3. 安装本地 Agent Skill（支持 Claude Code / Cursor / Codex / Antigravity）
toolbay skill install --agent all

# 4. 发布单页 HTML 或整个静态文件夹（支持设置访问口令）
toolbay deploy ./dist --slug weekly-report --name "周报汇总" --passcode 8899

# 5. 查看统计、管理分享/二创权限、处理用户反馈闭环
toolbay stats weekly-report --days 7
toolbay share weekly-report --visibility private --passcode 8899 --allow-remix true
toolbay feedback weekly-report --status open --json
toolbay feedback resolve weekly-report <feedback-id>

# 6. 优雅日落生命周期、二创复用（Remix）与安全删除
toolbay lifecycle weekly-report --status sunsetting --days 7 --notice "请导出备份并迁移至新版" --redirect "https://example.com/v2"
toolbay remix weekly-report --slug weekly-report-v2 --name "周报汇总 2.0" --visibility private --json
toolbay rm weekly-report              # 触发 409 日落保护提示
toolbay rm weekly-report --force      # 强制立即删除
```

---

## MCP 接入配置（可选兼容）

如需通过标准 HTTP MCP 接入（`POST /mcp`），可在「AI 接入 → 已授权设备」中管理由 OAuth2 签发或 `/api/toolbay/tokens` 生成的 `tb_...` Token：

```json
{
  "mcpServers": {
    "toolbay": {
      "type": "http",
      "url": "http://<your-host>:6080/mcp",
      "headers": {
        "Authorization": "Bearer tb_your_token_here"
      }
    }
  }
}
```

内置 MCP 工具：`toolbay_list_tools`、`toolbay_publish_html`、`toolbay_list_versions`、`toolbay_activate_version`、`toolbay_query_table`、`toolbay_sdk_guide`。

---

## License

[MIT](./LICENSE)
