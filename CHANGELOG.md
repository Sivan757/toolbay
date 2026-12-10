# Changelog

All notable changes to **兔贝 ToolBay** are documented in this file in both **English** and **中文**.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [Unreleased]

### English

#### Added
- **One-Click `PocketBase + ToolBay` Stack Launcher**:
  - Added [`docker-compose.pb.yml`](docker-compose.pb.yml) for running a complete dual-container **PocketBase + ToolBay** stack (`pb_data` + `toolbay_data`, healthchecks, and parameterized image/port environment variables with no hardcoded `container_name`).
  - Added self-contained [`scripts/up.sh`](scripts/up.sh) supporting zero-clone execution (`curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash`), macOS Bash 3.2 + Linux/Alpine compatibility, `stack` and `standalone` modes, lifecycle commands (`up`, `init`, `status`, `logs`, `stop`, `restart`, `upgrade`, `down`), automatic secret/password generation, port conflict checks, and HTTP health verification.
  - Added `toolbay stack` CLI lifecycle support (`up`, `init`, `status`, `logs`, `stop`, `restart`, `upgrade`, `down`) for deploying and managing self-hosted stacks.
  - Added `Makefile` targets `up-stack`, `down-stack`, and `status-stack`, and parameterized `TOOLBAY_IMAGE`, `TOOLBAY_PORT`, and `TOOLBAY_SANDBOX_PORT` in [`docker-compose.yml`](docker-compose.yml).

### 中文

#### 新增
- **PocketBase + ToolBay 一键启动栈与部署脚本**：
  - 新增 [`docker-compose.pb.yml`](docker-compose.pb.yml)，一键编排 **PocketBase + ToolBay** 双容器栈（独立 `pb_data` / `toolbay_data` 持久化卷、健康检查与参数化镜像/端口环境变量，且不硬编码 `container_name`）。
  - 新增零克隆自包含一键脚本 [`scripts/up.sh`](scripts/up.sh)（支持 `curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash`），兼容 macOS Bash 3.2 与 Linux/Alpine，支持 `stack` / `standalone` 双模式、完整生命周期命令（`up`、`init`、`status`、`logs`、`stop`、`restart`、`upgrade`、`down`）、自动生成随机密码与密钥、端口冲突检测及启动健康检查。
  - 集成 `toolbay stack` CLI 本地容器栈生命周期管理命令（`up`、`init`、`status`、`logs`、`stop`、`restart`、`upgrade`、`down`）。
  - 在 [`Makefile`](Makefile) 中新增 `up-stack`、`down-stack`、`status-stack` 快捷目标，并在 [`docker-compose.yml`](docker-compose.yml) 中参数化 `TOOLBAY_IMAGE`、`TOOLBAY_PORT` 与 `TOOLBAY_SANDBOX_PORT`。

---

## [0.4.1] - 2026-12-09

### English

#### Added
- **Full-Stack SEO & Public Discovery**:
  - Added per-tool `allow_index` toggle across REST API, Studio Web UI, CLI (`--allow-index true|false`), and `SKILL.md` (backed by zero-migration `seo_noindex` storage).
  - Automatic sandbox runtime injection for missing `<meta name="description">`, prioritized `<link rel="canonical">`, Open Graph / Twitter Card metadata, and `WebApplication` / `SoftwareApplication` JSON-LD.
  - Strict `X-Robots-Tag: noindex, nofollow` and `<meta name="robots">` isolation on private, passcode-protected, preview, historical (`/v/<n>/`), sunsetting, offline (`410`), and `allow_index=false` pages.
  - Pure-Go `1200×630` dynamic Open Graph card renderer (`/_sdk/og/{slug}.png`, `/_sdk/og/default.png`, `/og-default.png`, plus UTF-8 `/_sdk/og/{slug}.svg`) with a `404` privacy guard for non-indexable tools.
  - Studio `/robots.txt`, dynamic `/sitemap.xml`, server-rendered category hub `/explore` & `/explore/{category}`, and `<noscript>` + JSON-LD SSR injection for `/`.
- **CLI Release**: Bumped `toolbay-cli` to `v0.4.1` with `--allow-index` support on `deploy` and `share`.

### 中文

#### 新增
- **全栈 SEO 与专题收录发现**：
  - 在 REST API、Studio Web 工作台、CLI（`--allow-index true|false`）与 `SKILL.md` 全链路增加应用级 `allow_index` 开关（底层通过零迁移字段 `seo_noindex` 持久化）。
  - 沙箱运行期自动补全缺失的 `<meta name="description">`、按优先级归一化的 `<link rel="canonical">`、Open Graph / Twitter Card 元信息及 `WebApplication` / `SoftwareApplication` JSON-LD 结构化数据。
  - 对私有应用、口令保护页、预览页、历史版本（`/v/<n>/`）、退场冷却页（`sunsetting`）、下线页（`410 Gone`）以及禁用收录（`allow_index=false`）页面严格附加 `X-Robots-Tag: noindex, nofollow` 与 `<meta name="robots">` 隔离标记。
  - 新增纯 Go 零外部依赖的 `1200×630` 动态 OG 分享卡片渲染（`/_sdk/og/{slug}.png`、`/_sdk/og/default.png`、`/og-default.png` 及 UTF-8 中文 `/_sdk/og/{slug}.svg`），未公开或禁止收录的应用直接返回 `404` 保护隐私。
  - 控制台新增 `/robots.txt`、动态 `/sitemap.xml`、纯服务端渲染专题目录页 `/explore` 及 `/explore/{category}`，并在 `/` 自动注入 `<noscript>` 语义目录与结构化数据。
- **CLI 更新**：`toolbay-cli` 升级至 `v0.4.1`，为 `deploy` 与 `share` 命令新增 `--allow-index` 参数。

---

## [0.4.0] - 2026-12-09

### English

#### Added
- **Single-Node Maintenance & Hot Backup**:
  - Batched in-memory analytics flushing to reduce SQLite write contention on high-traffic sandboxes.
  - Content-Addressed Store (CAS) orphan garbage collection (`RunCASGC`) to reclaim disk space from pruned or deleted micro-app versions.
  - Consistent online SQLite hot backup powered by `VACUUM INTO`.
  - Admin CLI commands (`toolbay admin status`, `toolbay admin gc`, `toolbay admin backup`) and Studio Admin Web UI **系统存储与维护** card.
- **Official Container & Developer Tooling**:
  - Multi-stage, multi-arch root `Dockerfile` publishing `ghcr.io/sivan757/toolbay` (`linux/amd64`, `linux/arm64`).
  - Root `docker-compose.yml` and `Makefile` for standardized self-hosting and source builds.
  - GitHub Actions CI (`ci.yml`) and multi-platform Release (`release.yml`) workflows.
- **Open-Source Documentation Suite**:
  - Rewrote [`README.md`](README.md) and added [`README_zh.md`](README_zh.md) with architecture diagram, `TOOLBAY_*` configuration reference, quick-start guides, and maintenance instructions.
  - Added [`CONTRIBUTING.md`](CONTRIBUTING.md), [`SECURITY.md`](SECURITY.md), [`ROADMAP.md`](ROADMAP.md), and [`CHANGELOG.md`](CHANGELOG.md).

#### Changed
- Aligned `toolbay-cli` and embedded Agent Skill distribution to `v0.4.0` and made `config.AppVersion` injectable via `-ldflags`.

### 中文

#### 新增
- **单节点运维与在线热备份**：
  - 实现内存聚合与定时批量落盘统计写入，消除高并发访问下的 SQLite 写锁竞争。
  - 新增 CAS 孤立对象垃圾回收（清理未被任何版本引用的静态资源文件并释放空间）。
  - 新增基于 SQLite `VACUUM INTO` 的一致性在线热备份快照导出。
  - 全链路新增管理员运维能力：`toolbay admin status|gc|backup` CLI 命令与 Studio 管理后台 **系统存储与维护** 面板。
- **官方容器镜像与开源工程化**：
  - 提供根目录多阶段多架构 `Dockerfile`，支持构建发布 `ghcr.io/sivan757/toolbay`（`linux/amd64`、`linux/arm64`）。
  - 提供根目录开箱即用 `docker-compose.yml` 与 `Makefile`。
  - 配置 GitHub Actions 自动化 CI 检查（`ci.yml`）与标签自动发版流水线（`release.yml`）。
- **开源文档体系**：
  - 重写英文 [`README.md`](README.md) 并新增中文 [`README_zh.md`](README_zh.md)，完善架构图、环境变量参考表、快速上手与运维手册。
  - 新增 [`CONTRIBUTING.md`](CONTRIBUTING.md)、[`SECURITY.md`](SECURITY.md)、[`ROADMAP.md`](ROADMAP.md) 与 [`CHANGELOG.md`](CHANGELOG.md)。

#### 变更
- `toolbay-cli` 与内嵌 Agent Skill 同步至 `v0.4.0`，并支持通过 `-ldflags` 注入服务端版本号 `config.AppVersion`。

---

## [0.3.0] - 2026-12-05

### English

#### Added
- **Graceful Sunset Lifecycle**: Added `active`, `archived`, `sunsetting` (1–30 day grace period), and `offline` (`410 Gone`) states with Shadow DOM notice banners, `GET /_data/{slug}/backup` full JSON export, and `409` delete protection (`requires_sunset: true`) with explicit `--force` override.
- **Opt-In Remixing**: Added `allow_remix` flag (default `false`) and `toolbay remix` cloning workflow.
- **Custom Domain Routing**: Added `TOOLBAY_CUSTOM_DOMAINS` (`host=slug`) mapping exposed via `/api/toolbay/public/config` and honored by Studio & CLI.
- **Official Single-Word Micro-Apps**: Seeded `home`, `lab`, `terms`, and `privacy` micro-apps plus mandatory registration disclaimer and terms acceptance.
- **Brand & UX Polish**: Established **兔贝 ToolBay** brand identity with sculpted studio logo assets, automatic sandbox favicon fallback (`/_sdk/favicon.png`, `/favicon.ico`), and collapsible floating feedback pill.

### 中文

#### 新增
- **优雅退场生命周期**：新增 `active`、`archived`、`sunsetting`（1–30 天冷静期）与 `offline`（返回 `410 Gone`）四态机制，沙箱自动渲染 Shadow DOM 顶部退场提示与 `GET /_data/{slug}/backup` 全量导出入口，并对活跃工具启用 `409` 防误删保护（显式 `--force` 可强制删除）。
- **创作者可控二创复刻（Remix）**：新增默认关闭的 `allow_remix` 开关与 `toolbay remix` 源码克隆能力（独立空间、不继承原业务数据）。
- **自定义域名路由**：新增 `TOOLBAY_CUSTOM_DOMAINS`（`host=slug`）配置，Studio 与 CLI 自动优先解析独立域名地址。
- **官方单字内置应用与合规注册**：内置 `home`、`lab`、`terms` 与 `privacy` 官方微应用，并在注册流程强制用户阅读并同意服务协议。
- **品牌重塑与交互打磨**：确立 **兔贝 ToolBay** 品牌视觉资产，补充沙箱默认图标兜底（`/_sdk/favicon.png`、`/favicon.ico`）与可折叠悬浮反馈入口。

---

## [0.2.0] - 2026-12-04

### English

#### Added
- **Multi-User & Ownership Isolation**: Self-registration and per-owner tool/data/token isolation backed by built-in PocketBase `users` or optional shared `TOOLBAY_AUTH_PB_URL`.
- **Wildcard Subdomain Sandbox**: Added `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` for per-app origin isolation (`https://{slug}.<domain>/`) and immutable asset caching.
- **CLI & Agent Skill**: Published zero-dependency `toolbay-cli` with OAuth2 PKCE + headless `--device` login, `toolbay skill install`, and canonical [`skills/toolbay/SKILL.md`](skills/toolbay/SKILL.md).
- **Sharing & Analytics**: Added `4–32` char passcode protection, `data_readonly` mode, built-in PV/UV analytics, `ToolBay.track(event)`, and versioned `ToolBay.feedback()` workflows.
- **Anti-Spam & Quotas**: Added Cloudflare Turnstile with built-in HMAC PoW fallback, optional invite codes (`TOOLBAY_REQUIRE_INVITE`), per-user tool/version quotas, and Admin Panel management.

### 中文

#### 新增
- **多用户与资源所有权隔离**：支持自助注册以及基于内置 `users` 或外部共享 `TOOLBAY_AUTH_PB_URL` 的多租户所有权隔离。
- **泛域名沙箱隔离**：新增 `TOOLBAY_SANDBOX_WILDCARD_DOMAIN`，为每个微应用提供独立浏览器 Origin（`https://{slug}.<domain>/`）与不可变资源长效缓存。
- **CLI 与 Agent Skill**：发布零依赖 `toolbay-cli`，支持浏览器 OAuth2 PKCE 与无头 `--device` 授权、`toolbay skill install` 及权威技能说明 [`skills/toolbay/SKILL.md`](skills/toolbay/SKILL.md)。
- **口令分享、数据统计与版本反馈**：新增 4–32 位访问口令、数据只读开关、内置 PV/UV 访问统计、`ToolBay.track(event)` 自定义埋点以及按版本追踪的 `ToolBay.feedback()` 闭环反馈。
- **防刷与配额管理**：支持 Cloudflare Turnstile（未配置时自动降级为内置工作量证明 PoW）、邀请码注册（`TOOLBAY_REQUIRE_INVITE`）、应用/版本配额及管理后台面板。

---

## [0.1.0] - 2026-12-03

### English

#### Added
- **Core Platform**: Single-binary Go server built on PocketBase (`v0.40.6`) and pure-Go SQLite (`CGO_ENABLED=0`).
- **Dual-Port Isolation**: Control Plane (`:6080`) with React Studio UI and Cookieless Sandbox Runtime (`:6081`).
- **CAS Immutable Storage**: SHA-256 content-addressed storage for HTML and ZIP bundles with instant version preview and rollback.
- **Zero-Backend Data SDK**: Auto-injected `window.ToolBay` SDK (`ToolBay.kv`, `ToolBay.table`) backed by tool-scoped HMAC tokens (`/_data/{slug}/*`) and Studio Data Hub.
- **Security & AI Integration**: Static security/external-URL scanner, strict CSP (`connect-src 'self'`), and Streamable HTTP JSON-RPC 2.0 MCP server (`/mcp`).

### 中文

#### 新增
- **核心单二进制底座**：基于 PocketBase（`v0.40.6`）与纯 Go SQLite（`CGO_ENABLED=0`）构建，单二进制开箱运行。
- **双端口隔离架构**：控制面与 Studio 控制台运行在 `:6080`，无 Cookie 沙箱运行面独立运行在 `:6081`。
- **CAS 内容寻址与版本回滚**：基于 SHA-256 对单 HTML 与 ZIP 静态包去重存储，支持任意版本独立预览与秒级回滚。
- **免后端数据云 SDK**：沙箱自动注入 `window.ToolBay`（`ToolBay.kv`、`ToolBay.table`），配合应用级 HMAC Token 与可视化数据后台使用。
- **安全扫描与 MCP 接入**：内置静态安全/外链扫描器、默认严格 CSP（`connect-src 'self'`）及 Streamable HTTP JSON-RPC 2.0 MCP 服务（`/mcp`）。
