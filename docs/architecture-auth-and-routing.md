# ToolBay 身份源、7 类凭证生命周期与双端口路由速查表

本文档面向新接手工程师，用于在 **10 分钟内**建立 ToolBay 认证模型、7 类令牌边界与双端口安全隔离的全局心智地图。

## 1. 四类身份源与 `auth.Actor` 归一化语义

控制面（`:6080`）所有请求均在 `internal/auth.Provider` 或 `service.ValidateAPIToken` 中归一化为 `*auth.Actor`，业务代码严禁自行拼接或硬编码 `"superuser:"` 字符串前缀：

| 身份来源 | 底层存储集合 | `Actor.ID` 形态 | `IsSuperuser()` | `HasUserProfile()` | 默认归属空间 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **系统超级管理员** | PocketBase `_superusers` | `superuser:<id>` | `true` | `false` | 官方系统空间 (`official`) |
| **本地注册用户** | PocketBase `users` + `tb_user_profiles` | `<pb_user_id>` | `false` | `true` | 用户个人空间 (`u-<uid>`) |
| **外部统一登录 (OIDC / 飞书 / AuthPB)** | `tb_external_identities` + `tb_user_profiles` | `<user_id>` | `false` | `true` | 用户个人空间 (`u-<uid>`) |
| **编程访问令牌 (`tb_...`)** | `tb_api_tokens`（SHA-256 哈希存储） | 继承创建者 `owner_id` | 视 `owner_id` 而定 | 视 `owner_id` 而定 | 受 `WorkspaceID` / `AllowedSlugs` / `TokenScopes` 约束 |

## 2. 七类凭证（Token / JWT / Cookie）全景矩阵

除第 1 类由 PocketBase 原生签发、第 2 类为随机熵 SHA-256 落库外，其余 **5 类沙箱凭证 + 1 类 Studio 会话 JWT** 统一由 `internal/token.Signer` 采用 **域分离密钥派生**（`SHA-256("toolbay-token-v2:<domain>:" + secret)` / `"toolbay-studio-session-v1:"`）进行 HMAC-SHA256 签名，跨类型伪造在密码学上不可行：

| # | 凭证名称 | 签名域 / 存储机制 | 默认 TTL | 携带方式 | 作用端口与核心职责 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 1 | **PocketBase Auth JWT** | PocketBase 原生表签名 | PocketBase 默认 | `Authorization: Bearer <jwt>` | `:6080` 本地密码登录与超级管理员控制台会话 |
| 2 | **Platform API / OAuth Token (`tb_...`)** | 24 字节随机熵 -> `tb_api_tokens.token_hash` | 长期有效（可随时吊销） | `Authorization: Bearer tb_...` | `:6080` CLI 发布、MCP `/mcp/{slug}` 调用、声明式 App API 调用 |
| 3 | **Studio Session JWT (`tb_studio_session`)** | `studio:session` (`toolbay-studio-session-v1:`) | `TOOLBAY_SESSION_TTL_HOURS`（默认 168h） | `Authorization: Bearer <jwt>`（前端 `localStorage`） | `:6080` OIDC / 飞书登录后的平台统一会话凭证 |
| 4 | **Sandbox Runtime Token (`kind=data`)** | `sandbox:data` | 24 小时（每次渲染 HTML 注入） | 请求头 `X-ToolBay-Token`（注入 `window.__TOOLBAY_CTX__`） | `:6081` 微应用前端访问自身 `/_data/{slug}/*`、`/_blobs/{slug}/*`、`/_proxy/{slug}/*` |
| 5 | **Passcode Unlock Cookie (`kind=pass`)** | `sandbox:pass`（绑定密码哈希前 8 位 `ver`） | 7 天 | `HttpOnly` Cookie `tb_unlock_<slug>` | `:6081` 受访问密码保护的微应用解锁态；修改密码后旧 Cookie 自动失效 |
| 6 | **Studio Owner Preview Token (`kind=preview`)** | `sandbox:preview` | 10 分钟 | URL Query `?tb_preview_token=...&_tb_preview=1` | `:6081` 创作者在 Studio iframe 内免输访问密码预览自身应用 |
| 7 | **Visitor Auth Code & Session (`vcode` / `vsess`)** | `visitor:vcode`（60s） / `visitor:vsess`（7d） | 兑换码 60 秒；会话 7 天 | URL 回调兑换 -> `X-ToolBay-Visitor-Token` | `:6081` 微应用内访客可选实名身份（`ToolBay.auth.requireLogin()`），不授予 `:6080` 控制面权限 |

## 3. 双端口职责与安全边界（`:6080` vs `:6081`）

ToolBay 通过双端口（或反向代理下的主域名 vs `*.app` 泛域名）实现浏览器同源策略（Same-Origin Policy）级别的物理隔离：

1. **控制面端口 `:6080`（Studio SPA + 管理 API + 声明式 App API + MCP）**
   - 托管 Studio React 前端、`/_/` PocketBase 管理后台、`/api/toolbay/*` 控制面 REST 接口、`/api/apps/{slug}/actions/{action}` 声明式 API、`/mcp` 与 `/mcp/{slug}` JSON-RPC 端点，以及 `/explore`、`/sitemap.xml`、`/skills/toolbay/*`。
   - **绝不直接渲染用户上传的不可信 HTML/JS**，因此微应用脚本无法读取 Studio `localStorage` 中的管理员/创作者 JWT。
2. **沙箱数据面端口 `:6081`（Untrusted Micro-App Execution Plane）**
   - 仅渲染微应用静态包（`/t/{slug}/`、泛域名 `<slug>.app.*` 或自定义域名 `TOOLBAY_CUSTOM_DOMAINS`），并提供严格绑定单 `slug` 的运行时接口：`/_sdk/toolbay.js`、`/_unlock`、`/_data/{slug}/*`、`/_blobs/{slug}/*`、`/_proxy/{slug}/*`。
   - 每次 HTML 响应均注入严格 CSP（`scanner.BuildCSPForOrigin`）与仅对该 `slug` 有效的 `Sandbox Runtime Token`；跨域外部请求统一经 `internal/netguard` SSRF 防护拨号器拦截私网、回环、链路本地与云元数据地址。
   - **权威 URL 计算唯一入口**：所有微应用的正式地址与历史版本地址一律由 `internal/urlresolver.Resolver` 按「自定义域名（字典序最小）-> 泛域名 -> `SandboxBaseURL/t/{slug}` -> 回退源 `/t/{slug}`」优先级计算，并通过 `ToolDTO.canonical_url` 与 `VersionDTO.canonical_url` 下发至 Studio 前端与 CLI。
