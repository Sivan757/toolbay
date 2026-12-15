# ADR-0002：资源层级（Workspace）、平台 OIDC/OAuth2 登录与通用通知/连接器架构

- **状态**：Accepted
- **日期**：2026-12-15
- **相关文档**：[ADR-0001：后端微应用函数运行时选型](0001-backend-function-runtime.md)

---

## 1. 背景与核心原则

当前 ToolBay（`v0.10.1`）采用扁平用户模型：应用（`tb_tools`）直接绑定单个 `owner_id`，登录依赖本地 PocketBase `users` 或远程共享 PocketBase（`TOOLBAY_AUTH_PB_URL`），通知仅提供单应用底层的 HMAC `tb_webhooks`（不支持定时触发、连接器复用或飞书群机器人协议）。

面向团队协作与内部平台落地（以 `拼好饭` `meal` 定时飞书提醒为首个端到端验收场景），本 ADR 锁定四项不可妥协的架构原则：

1. **Workspace 始终显式存在**：采用 `Platform → Workspace → Member/Developer → App` 四层模型，**严禁增加「单组织默认隐藏开关」**；所有 API、CLI 与 Studio UI 均显式呈现当前 Workspace。
2. **登录职责严格单一**：平台 OIDC / OAuth2（支持通用 OIDC 如 Logto 以及飞书 OAuth2）**仅处理身份认证与基础资料同步**（姓名、邮箱、头像等）；飞书群通知、机器人发消息、`@mention` 归属开发者/工作空间/应用级连接器（Connection），绝不与登录会话耦合。
3. **通用连接器与规则解耦**：可复用的通知通道（`tb_connections`）独立于微应用存在，支持按作用域（`user` / `workspace` / `platform`）共享给多个微应用；应用侧配置触发规则（`cron` 时区调度 + `event` 事件触发）、消息模板与轻量数据摘要，并保留完整投递日志与同步测试入口。
4. **存量平滑无损**：现有用户与存量应用（特别是已上线的 `meal` 及其 KV/Table 数据、访问链接 `https://toolbay-app.platform.zealwon.com/t/meal/`、既有 `tb_webhooks` 与 `ToolBay.auth` SDK）必须 100% 兼容、零数据丢失、零链接变更。

---

## 2. 资源层级与 RBAC 模型

### 2.1 四层资源拓扑

```mermaid
flowchart TD
    P["Platform 平台层<br/>tb_settings / tb_oidc_providers / platform connections"] --> W["Workspace 工作空间层<br/>tb_workspaces (personal | team)"]
    W --> M["Member / Developer 成员层<br/>tb_workspace_members (owner | admin | developer | viewer)"]
    W --> C["Workspace Connections<br/>tb_connections (scope=workspace)"]
    W --> A["App 微应用层<br/>tb_tools (全局唯一 slug, 归属 workspace_id)"]
    M --> UC["Personal Connections<br/>tb_connections (scope=user)"]
    A --> R["Notification Rules<br/>tb_notify_rules (cron | event)"]
    R -.绑定.-> C
    R -.绑定.-> UC
    R --> D["Delivery Logs<br/>tb_notify_deliveries"]
```

- **Platform（平台级）**：由 `platform_admin`（`_superusers` 或 `tb_user_profiles.platform_role == "admin"`）管理，包含全局设置、OIDC 登录源、平台共享连接器、用户配额与运维（GC / Backup）。
- **Workspace（工作空间级）**：
  - `kind = "personal"`：每位用户自动拥有一个不可删除的个人空间（首次注册/登录或迁移回填时幂等创建）。
  - `kind = "team"`：任何已登录用户可创建团队空间并成为初始 `owner`，邀请团队成员协作开发与共享连接器。
  - 系统保留 `slug = "official"`（`kind = "team"`, `is_system = true`）承接无主/超级管理员创建的官方内置微应用（`home`、`lab`、`terms`、`privacy`）。
- **App（微应用级）**：复用 `tb_tools`，**`slug` 保持平台全局唯一**（保障 `/t/{slug}/`、泛域名 `{slug}.app.<domain>` 与 `custom_domains` 路由不变），新增 `workspace_id` 显式声明所属空间，保留 `owner_id` 记录创建人。

### 2.2 角色与 RBAC 权限矩阵

| 操作 / 资源 | `platform_admin` | WS `owner` | WS `admin` | WS `developer` | WS `viewer` | 非成员 |
| --- | :---: | :---: | :---: | :---: | :---: | :---: |
| 平台 OIDC Provider / 平台设置 / GC / Backup | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Platform 级 Connection CRUD | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| 读取并绑定 Platform 级 Connection | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ |
| 创建 Team Workspace | ✅ | ✅ | ✅ | ✅ | ✅ | ✅（已登录） |
| 修改 Workspace 名称与描述 | ✅ | ✅ | ✅ | ❌ | ❌ | ❌ |
| 删除 Team Workspace（须无残留应用且非系统空间） | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ |
| 增删改 Workspace 成员与角色 | ✅ | ✅ | ✅（不可改/删 `owner`） | ❌ | ❌ | ❌ |
| 查看 Workspace 成员列表与空间信息 | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |
| 查看空间内 `private` 微应用（`CanViewTool`） | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |
| 发布/更新空间内微应用、管理数据/API/Webhook（`CanManageTool`） | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ |
| 删除空间内微应用 / 设置下线生命周期 | ✅ | ✅ | ✅ | 仅本人创建（`owner_id == actor.ID`） | ❌ | ❌ |
| 跨空间迁移微应用（`PATCH /tools/{slug}` 修改 `workspace_id`） | ✅ | ✅（需同时对目标空间具备管理权） | ✅（需同时对目标空间具备管理权） | 仅本人创建且对目标空间有发布权 | ❌ | ❌ |
| Workspace 级 Connection CRUD | ✅ | ✅ | ✅ | ❌（可读取/绑定） | ❌ | ❌ |
| Personal 级 Connection CRUD（`scope=user`） | ✅ | 仅本人 | 仅本人 | 仅本人 | 仅本人 | 仅本人 |
| 应用通知规则 CRUD 与手动测试发送 | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ |
| 查看应用通知投递日志 | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |

> **Scoped API Token 兼容规则**：`tb_api_tokens` 继续执行 `allowed_slugs` 与 `scopes` 检查，并新增可选 `workspace_id` 字段；空值保持原有全账号兼容语义，非空时额外限制该令牌仅能访问指定 Workspace 内的应用与规则。

### 2.3 存量用户与存量应用迁移/回填策略（保护 `meal` 零中断）

启动阶段 `OnBootstrap` 在 `schema.EnsureSchema` 后幂等执行 `svc.BackfillWorkspaces()`：

1. **确保系统空间**：幂等创建 `official`（`kind = "team"`, `is_system = true`, `name = "兔贝官方"`）。
2. **回填存量用户**：扫描 `tb_user_profiles` 以及 `tb_tools` 中去重后的非空 `owner_id`（排除 `superuser:*`）：
   - 缺失 `tb_user_profiles` 的存量 owner 自动补建档案；
   - 为每位普通用户幂等创建个人空间（`kind = "personal"`，`slug = "u-" + sanitize(userID)`），写入 `tb_workspace_members(role = "owner")` 并回填 `tb_user_profiles.default_workspace_id`。
3. **回填存量应用**：扫描所有 `workspace_id == ""` 的 `tb_tools` 记录：
   - `owner_id == ""` 或 `strings.HasPrefix(owner_id, "superuser:")` → 回填 `workspace_id = official.Id`（例如存量 `meal` 当前归属 `superuser:...` 且 `owner_email` 为平台管理员邮箱，回填后安全归入 `official` 空间，`platform_admin` 含通过 `TOOLBAY_OIDC_ADMIN_EMAILS` / `TOOLBAY_OIDC_ADMIN_ROLES` 映射的 OIDC 管理员均可直接管理，并可按需将其迁移至团队空间）；
   - 其余应用 → 回填为其 `owner_id` 对应的个人空间 ID。
4. **严格不变量**：
   - **绝不改动**存量应用的 `slug`、`owner_id`、`owner_email`、`active_version`、`visibility`、`tb_kv`、`tb_rows`、`tb_versions`、`tb_webhooks`；
   - `meal` 应用既有数据（含 KV `config.days = [1, 2, 4]`、默认分组及订单表等）及访问 URL `https://toolbay-app.platform.zealwon.com/t/meal/` 保持原样可用；管理员或原作者后续可随时通过 `PATCH /api/toolbay/tools/meal` 将其无损移入指定团队 Workspace。
5. **向后兼容默认**：旧版 CLI 或 API 调用 `POST /api/toolbay/tools/publish` 未传 `workspace_id` 时，新应用默认落入调用者的 `default_workspace_id`，更新已有应用保留原 `workspace_id`。

---

## 3. 平台 OAuth2 / OIDC 认证架构

### 3.1 认证链路与 Session 统一模型

为同时兼容 `local_pb`、`remote_pb`（`TOOLBAY_AUTH_PB_URL`）、OIDC（如 Logto）与飞书 OAuth2（可能无邮箱），ToolBay 引入由 `internal/token.Signer` 签发的平台 **Studio Session JWT**（HS256，基于 `TOOLBAY_SECRET`，默认 7 天，可配 `TOOLBAY_SESSION_TTL_HOURS`）：

- `auth.Provider.VerifyJWT` 校验顺序：
  1. 本地 PocketBase Auth Token（`_superusers` 与本地 `users`，保持向后兼容）；
  2. **ToolBay Studio Session JWT**（校验签名与 `exp` 后，读取 `tb_user_profiles` 确认 `status != "suspended"` 并实时装配最新 `name`、`handle`、`avatar`、`platform_role`，带 30s 短缓存）；
  3. 远程 PocketBase `auth-refresh`（若配置 `TOOLBAY_AUTH_PB_URL`，保持向后兼容）。
- **收益**：
  - 存量 `remote_pb` 用户若通过 OIDC 已验证邮箱自动关联，直接复用其原有 `user_id`，已有应用所有权无需任何数据改写；
  - 飞书 OAuth2 无邮箱用户无需向 PocketBase `users` 表构造假邮箱；
  - Studio 前端继续使用 `localStorage['toolbay_auth_jwt']` + `Authorization: Bearer <token>`，CLI 的 `/oauth/authorize` 与 `/device` 流程自动继承 OIDC 登录态。

### 3.2 完整 OIDC / 飞书 OAuth2 登录时序

```mermaid
sequenceDiagram
    participant B as 浏览器 (Studio SPA)
    participant TB as ToolBay 后端 (:6080)
    participant IdP as Logto OIDC / 飞书开放平台

    B->>TB: GET /api/toolbay/auth/oidc/{slug}/start?return_to=/console
    TB-->>B: Set-Cookie tb_oidc_tx (HttpOnly, SameSite=Lax) + 302 跳转 IdP 授权页 (PKCE S256 + state + nonce)
    B->>IdP: 用户完成认证与同意
    IdP-->>B: 302 回调 GET /api/toolbay/auth/oidc/{slug}/callback?code=...&state=...
    B->>TB: GET /api/toolbay/auth/oidc/{slug}/callback (携带 tb_oidc_tx Cookie)
    TB->>TB: 校验 state 与 Cookie 一致性并立即消费作废
    TB->>IdP: 服务端用 code + code_verifier + client_secret 换取 Token
    alt provider_type == "oidc"
        TB->>IdP: 拉取/缓存 Discovery 与 JWKS，校验 id_token (签名/iss/aud/exp/nonce)，可选调用 userinfo
    else provider_type == "feishu"
        TB->>IdP: 调用 authen/v2/oauth/token 与 authen/v1/user_info 提取 union_id/open_id/name/avatar/email
    end
    TB->>TB: Upsert tb_external_identities & tb_user_profiles & Personal Workspace，生成 30s 一次性 exchange_code
    TB-->>B: 302 跳转 /auth/callback#code=<exchange_code>&return_to=<encoded>
    B->>TB: POST /api/toolbay/auth/oidc/exchange { code }
    TB-->>B: 200 { token, user, return_to }
    B->>B: 写入 toolbay_auth_jwt，跳转回 return_to
```

### 3.3 固定回调地址、Discovery 与签名算法约束

所有外部登录源统一使用以下固定回调路径模板（位于 `/api/` 下，天然绕过 SPA 静态回退与 Service Worker 缓存，且不向 `redirect_uri` 拼接动态查询参数以满足 IdP 精确字符串匹配要求）：

```text
{TOOLBAY_STUDIO_URL}/api/toolbay/auth/oidc/{slug}/callback
```

- **通用 OIDC 接入约定（以 Logto `slug = "logto"` 为例）**：
  - Redirect URI（精确匹配）：`{TOOLBAY_STUDIO_URL}/api/toolbay/auth/oidc/logto/callback`（如 `https://toolbay.platform.zealwon.com/api/toolbay/auth/oidc/logto/callback`）
  - Post-logout Redirect URI（精确匹配）：`{TOOLBAY_STUDIO_URL}/`（如 `https://toolbay.platform.zealwon.com/`）
  - Scopes：默认 `openid profile email`（PKCE `S256` 强制开启）
  - **Discovery 驱动端点（严禁硬编码路径）**：`internal/auth/oidc.go` 必须动态解析 `{issuer}/.well-known/openid-configuration` 返回的 `authorization_endpoint`、`token_endpoint`、`userinfo_endpoint`（例如 Logto 使用 `/oidc/me` 而非 `/oidc/userinfo`）、`jwks_uri` 与 `end_session_endpoint`；仅当管理员在数据库中显式填写了覆盖 URL 时才优先采用覆盖值。
  - **JWS / JWKS 签名算法强制要求**：线上 Logto 实例可能**仅启用 `ES384`**（ECDSA P-384，不签发 RS256）。OIDC `id_token` 验签必须完整支持 JWKS 中的：
    - **ECDSA**：`ES256`（P-256）、**`ES384`（P-384，必测）**、`ES512`（P-521）；
    - **RSA**：`RS256`、`RS384`、`RS512`；
    - **EdDSA**：`Ed25519`（`kty: "OKP"`）；
    并严格拒绝 `alg: "none"` 及对称算法（`HS*`）混淆攻击，支持按 `kid` 匹配并在未知 `kid` 时限频刷新一次 JWKS 缓存（默认缓存 15 分钟）。
  - **平台 OIDC 网络信任边界（关键）**：企业自托管 OIDC IdP（如内网 Logto）在容器内 DNS 常解析为 RFC1918 私网 IP（有效 HTTPS/TLS）。平台 OIDC HTTP Client **严禁**套用用户级 `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=false` 的私网 IP 阻断器；SSRF 私网阻断仅作用于用户级 `tb_connections` / `tb_webhooks` 与 P1 应用函数。OIDC HTTP Client 仍强制执行超时（`10s`）、响应体上限（`2 MiB`）与 TLS 校验。
- **飞书 OAuth2 接入约定（`slug = "feishu"`）**：
  - Redirect URI：`{TOOLBAY_STUDIO_URL}/api/toolbay/auth/oidc/feishu/callback`
  - 默认端点：
    - Authorize：`https://accounts.feishu.cn/open-apis/authen/v1/authorize`
    - Token：`https://open.feishu.cn/open-apis/authen/v2/oauth/token`
    - UserInfo：`https://open.feishu.cn/open-apis/authen/v1/user_info`
  - 主体标识优先级：`union_id` 优先（跨应用稳定），缺失时退回 `open_id`。

### 3.4 账号关联、资料同步与防越权规则

1. **主体查找优先**：先查 `tb_external_identities(provider_id, subject)`；命中则更新 `name`、`avatar_url`、`email`、`last_login_at` 并同步至 `tb_user_profiles`（支持 `username`/`preferred_username` 同步为 `handle`，`picture`/`avatar_url` 同步为 `avatar_url`）。
2. **邮箱自动关联保护与无邮箱兼容**：仅当 `provider.auto_link_email == true` **且** IdP 明确返回非空邮箱且 `email_verified == true`（飞书企业邮箱/已验证邮箱视作已验证，未验证或空邮箱绝不自动合并）时，才按小写邮箱匹配既有 `tb_user_profiles` 或本地 `users` 绑定到同一 `user_id`，防止未验证邮箱抢占账号；对于纯社交登录（如 Logto 仅开启飞书社交注册）不返回邮箱的用户，允许 `email` 为空串正常完成建号与登录。
3. **自动建号（JIT Provisioning）**：未命中且 `provider.auto_register == true` 时生成 `user_id = "usr_" + 15位随机字母数字`，创建 `tb_user_profiles`、`tb_external_identities` 及个人 Workspace；若关闭自动建号则返回明确错误页。
4. **管理员映射**：若命中 `provider.admin_emails`（大小写不敏感）或 IdP `roles` Claim 命中 `provider.admin_roles`，同步设置 `platform_role = "admin"`。
5. **开放重定向防护**：`return_to` 仅接受以单个 `/` 开头且非 `//` 的站内相对路径（白名单排除 `/api/` 以外的可疑协议），非法值静默回退为 `/`。
6. **一次性交换码**：回调不把长期 JWT 放入 URL Query，而是通过 URL Fragment `#code=...` 传递 30 秒单次消费的随机 `exchange_code`，再由前端 `POST /api/toolbay/auth/oidc/exchange` 换取正式 Session Token。

### 3.5 沙盒访客认证 `ToolBay.auth` 兼容与头像透传

- `auth.Actor`（Go）与 `UserActor`（TS）新增 `avatar` 字段（`json:"avatar,omitempty"`），由 OIDC/飞书资料同步填充。
- `token.VisitorClaims` 新增 `Avatar string`（`json:"avatar,omitempty"`），`IssueVisitorCode` / `IssueVisitorSession` 透传 `avatar`。
- `POST /api/toolbay/oauth/sandbox-authorize`、`GET /_data/{slug}/auth/me` 与 `POST /_data/{slug}/auth/exchange` 保持既有 `{ id, name, handle, avatar }` 响应契约，填充真实 `avatar`（无头像时保持 `""`）。
- 沙盒访客未登录 Studio 时在 `/oauth/sandbox` 触发登录，经 OIDC 登录并携带 `return_to=/oauth/sandbox?...` 自动回到访客授权确认页，体验无断点。

---

## 4. 通用通知通道（Connections）与调度引擎

### 4.1 通道模型与适配器

`tb_connections` 作为跨应用可复用的消息投递通道，按作用域控制可见性与管理权：

- `scope = "user"`：仅 `owner_id == actor.ID`（或 `platform_admin`）可读写、测试与绑定。
- `scope = "workspace"`：绑定到 `workspace_id`；`owner`/`admin`/`platform_admin` 可 CRUD 与测试，该空间内 `developer` 可查看脱敏摘要并绑定至本空间应用规则。
- `scope = "platform"`：仅 `platform_admin` 可 CRUD 与测试，全平台已登录开发者可读取脱敏摘要并绑定至自有应用规则。

**内置 `provider_type` 与适配器契约**：

| `provider_type` | P0 状态 | 配置结构（加密存储于 `config_enc`） | 投递协议与校验 |
| --- | --- | --- | --- |
| `feishu_webhook` | **P0 实现** | `{ "webhook_url": "https://open.feishu.cn/open-apis/bot/v2/hook/...", "sign_secret"?: "..." }` | 校验域名白名单（`open.feishu.cn` / `open.larksuite.com`）+ SSRF Dialer（公网出口，在 `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=false` 下安全放行）；有 `sign_secret` 时按飞书规范以 `"{timestamp}\n{sign_secret}"` 为 HMAC-SHA256 密钥对空消息签名并 Base64 写入顶层 `timestamp`/`sign`；支持 `text`、`markdown`（`post`）、`card`（`interactive` 含跳转按钮）及可选 `mention_all`（卡片 `<at id=all></at>` / 文本 `<at user_id="all">所有人</at>`）；校验 HTTP `2xx` **且** 响应 JSON `code == 0`（或 `StatusCode == 0`）。 |
| `generic_webhook` | **P0 实现** | `{ "url": "https://...", "secret"?: "...", "custom_headers"?: { ... } }` | 严格 SSRF Dialer + 禁用 3xx 重定向；发送标准 JSON 载荷 `{ delivery_id, rule_id, tool, trigger_source, title, body, link_url, timestamp, context }`；有 `secret` 时附 `X-ToolBay-Signature: sha256=<hex>`（复用 `SignWebhookPayload`）。 |
| `feishu_app_bot` | **P0 预留扩展点** | `{ "app_id": "...", "app_secret": "...", "receive_id_type": "chat_id\|open_id", "receive_id": "..." }` | Schema 与 `ChannelAdapter` 接口预留，P0 创建时返回 `501/400` 明确提示未启用，后续支持飞书自建应用机器人与精确 `@mention`。 |

### 4.2 密钥加密与脱敏规范

- 加密模块（`internal/secretbox`，算法 `AES-256-GCM`）：
  - 密钥派生：`key = SHA256("toolbay-secretbox-v1:" + cfg.Secret)`（32 字节）；
  - 密文格式：`"enc:v1:" + base64.RawStdEncoding(nonce_12B || ciphertext || tag_16B)`。
- 脱敏规则：
  - `feishu_webhook`：`config_preview = { "url_masked": "https://open.feishu.cn/open-apis/bot/v2/hook/••••" + last4, "has_sign_secret": bool }`
  - `generic_webhook`：`config_preview = { "url_masked": scheme + "://" + host + "/••••", "has_secret": bool, "header_keys": [...] }`
  - `tb_oidc_providers`：DTO 仅返回 `has_client_secret: bool` 与 `client_secret_preview: "••••" + last4`。
- `PATCH` 更新不传或传空字符串时保留原加密凭据；显式提交新值才覆写。

### 4.3 通知规则、安全模板与数据上下文

每条 `tb_notify_rules`（单应用默认上限 `10` 条）包含：

1. **触发器**：
   - `trigger_type = "cron"`：标准 5 段 Cron（`分 时 日 月 周`）+ IANA `timezone`（默认 `Asia/Shanghai`，强制 `time.LoadLocation` 校验）。
   - `trigger_type = "event"`：订阅事件列表 `events`（可选值：`row.created`、`row.updated`、`row.deleted`、`kv.updated`、`action.executed`、`feedback.created`、`tool.published`、`*`）+ 可选精确过滤 `event_filter: { table_name?, key? }`。
2. **轻量只读数据上下文（`data_context`，可选）**：
   - `kv_keys`：最多 `5` 个 key，触发时从当前 `tool_slug` 的 `tb_kv` 读取；
   - `table_summary`：`{ table, where?, limit? }`（`limit` 默认 `5`、上限 `20`），触发时查询当前 `tool_slug` 目标表的匹配总数与最新记录摘要；`where` 的字符串值会按规则 `timezone` 安全插值 `{{now.date}}` 与 `{{tomorrow.date}}`（如 `{"day": "{{tomorrow.date}}"}`），非占位符静态条件原样保留。
3. **声明式跳过条件（`condition`，可选，默认 `always`）**：
   - `always`：始终触发；
   - `kv_equals`：`{ kind, key, path?, expected }`；
   - `kv_contains_today_weekday`：`{ kind, key, path? }`（检查 KV 数组是否包含目标时区当日星期值，支持 `1..7` 或 `mon..sun`，便于 `meal` 动态跟随 `config.days`）；
   - `kv_contains_tomorrow_weekday`：`{ kind, key, path? }`（检查 KV 数组是否包含目标时区明日星期值 `nowInTZ.AddDate(0, 0, 1).Weekday()`，自动加载 `key`，支持提前一天预点/待办提醒）；
   - `row_count_gt`：`{ kind, threshold }`（基于 `table_summary` 结果数量）。
   - 条件不满足时记录一条 `status = "skipped"` 投递日志，不发起外部 HTTP 请求。
4. **安全占位符模板（`template`）**：
   - **禁止使用 Go `text/template` 任意方法调用**，仅支持白名单 `{{var.path}}` 纯字符串替换：
     - 应用变量：`{{app.slug}}`、`{{app.name}}`、`{{app.url}}`（按 `BuildToolCanonicalURL` 规范生成）
     - 时间变量（按规则 `timezone` 计算）：`{{now.date}}`、`{{now.time}}`、`{{now.weekday}}`（周一~周日）、`{{now.iso}}`、`{{tomorrow.date}}`、`{{tomorrow.weekday}}`（周一~周日）
     - 触发变量：`{{trigger.type}}`、`{{trigger.event}}`、`{{event.*}}`
     - 数据变量：`{{kv.<key>}}`、`{{kv.<key>.<field>}}`、`{{table.count}}`、`{{table.summary}}`

### 4.4 Cron 调度器语义与可靠性

- **至少一次（At-Least-Once）+ 持久化水位线**：
  - 规则创建、编辑或启用时计算下一次触发时刻 `next_run_at`（RFC3339 UTC）并落盘；禁用时置空 `next_run_at`。
  - 后台 `NotifyScheduler` 每 `15s` 轮询索引 `idx_tb_notify_rules_cron_due`：`trigger_type = 'cron' && enabled = true && next_run_at != '' && next_run_at <= {:now}`。
  - **防重启雪崩（Missed-Run Grace Window = 5 分钟）**：
    - 在进程内规则锁保护下，读取到期规则并立刻把 `next_run_at` 推进到 `schedule.Next(nowInTZ).UTC()` 落库，防止重复入队；
    - 若 `now - scheduledAt <= 5m`：正常入队执行并更新 `last_run_at`；
    - 若 `now - scheduledAt > 5m`（例如服务停机数小时后重启）：直接推进到未来下一次，并写入一条 `status = "skipped"`、原因 `"missed_window_exceeded"` 的审计日志，避免半夜重启补发白天提醒。
- **异步投递与重试**：
  - 容量 `256` 的有界内存队列 + `4` 个投递 Worker，优雅停机（`OnTerminate`）时排空队列；
  - 单次请求超时 `8s`；对网络错误与 HTTP `5xx` 最多重试 `2` 次（退避 `1s`、`3s`）；HTTP `4xx` 或飞书业务错误码非 `0` 不重试；
  - 投递日志 `tb_notify_deliveries` 按工具自动裁剪保留最近 `100` 条，删除工具时同步级联清理规则与日志。

### 4.5 首个端到端验收用例：`拼好饭`（`meal`）定时飞书提醒

实网 `meal` 应用的 `tb_kv.config` 包含 `{"days": [1, 2, 4]}`（周一、周二、周四），支持三种由 P0 原生支持的配置方式：
- **提前一天预点提醒（推荐）**：`cron_expr = "0 17 * * *"`，`timezone = "Asia/Shanghai"`，`condition = {"kind": "kv_contains_tomorrow_weekday", "key": "config", "path": "days"}`，搭配 `data_context.table_summary.where = {"day": "{{tomorrow.date}}"}` 与模板占位符 `{{tomorrow.date}}` / `{{tomorrow.weekday}}`（周日、周一、周三 17:00 自动提醒预订次日餐食并精准统计次日已预点人数，其余日期记录 `skipped`）；
- **当天静态 Cron**：`cron_expr = "30 10 * * 1,2,4"`，`timezone = "Asia/Shanghai"`；
- **当天动态跟随 KV 配置**：`cron_expr = "30 10 * * *"`，`condition = {"kind": "kv_contains_today_weekday", "key": "config", "path": "days"}`（自动对齐应用内维护的 `config.days`，非开饭日记录 `skipped`）。

```json
{
  "name": "拼好饭点餐提醒",
  "connection_id": "<feishu_webhook_connection_id>",
  "enabled": true,
  "trigger_type": "cron",
  "cron_expr": "30 10 * * 1,2,4",
  "timezone": "Asia/Shanghai",
  "data_context": {
    "kv_keys": ["config"],
    "table_summary": { "table": "orders", "limit": 5 }
  },
  "template": {
    "format": "card",
    "title": "🍱 拼好饭提醒 · {{now.weekday}}",
    "body": "今天（{{now.date}}）记得及时登记拼好饭哦！\n当前已登记：{{table.count}} 条",
    "link_url": "https://toolbay-app.platform.zealwon.com/t/meal/",
    "link_text": "立即打开拼好饭",
    "mention_all": false
  }
}
```

- 验收动作：
  1. 创建 `feishu_webhook` 连接器并执行 `POST /api/toolbay/connections/{id}/test`，确认飞书群收到测试消息；
  2. 为 `meal` 创建上述规则，验证持久化 `next_run_at` 为下一个周一/二/四 10:30（`+08:00` 转 UTC）；
  3. 执行 `POST /api/toolbay/tools/meal/notifications/rules/{id}/test`（或 `toolbay notify test meal <rule-id>`），确认飞书群收到可点击直达 `https://toolbay-app.platform.zealwon.com/t/meal/` 的卡片且 `tb_notify_deliveries` 记录 `status = "success"`。

---

## 5. 跨层实现契约（Concrete Cross-Layer Implementation Contract）

### 5.1 PocketBase 集合 Schema 契约

#### 新增集合（Auth & Workspaces — `internal/schema/schema_auth_workspaces.go`）

| 集合常量与名称 | 字段清单（名称 / 类型 / 约束） | 索引 |
| --- | --- | --- |
| `ColWorkspaces = "tb_workspaces"` | `slug` (Text, Req, 2..64, `^[a-z0-9][a-z0-9-]*$`), `name` (Text, Req, 1..120), `description` (Text, 500), `kind` (Select: `personal\|team`, Req), `owner_user_id` (Text, 80), `is_system` (Bool), `created` (Autodate), `updated` (Autodate) | `idx_tb_workspaces_slug` (UNIQUE: `slug`)<br/>`idx_tb_workspaces_owner` (`owner_user_id`) |
| `ColWorkspaceMembers = "tb_workspace_members"` | `workspace_id` (Text, Req, 80), `user_id` (Text, Req, 80), `role` (Select: `owner\|admin\|developer\|viewer`, Req), `invited_by` (Text, 80), `created` (Autodate), `updated` (Autodate) | `idx_tb_ws_members_uniq` (UNIQUE: `workspace_id, user_id`)<br/>`idx_tb_ws_members_user` (`user_id`) |
| `ColOIDCProviders = "tb_oidc_providers"` | `slug` (Text, Req, 2..48, `^[a-z0-9][a-z0-9-]*$`), `name` (Text, Req, 1..120), `provider_type` (Select: `oidc\|feishu`, Req), `enabled` (Bool), `issuer_url` (Text, 500), `client_id` (Text, Req, 200), `client_secret_enc` (Text, 2048), `scopes` (Text, 500), `auth_url` (Text, 500), `token_url` (Text, 500), `userinfo_url` (Text, 500), `jwks_url` (Text, 500), `auto_register` (Bool), `auto_link_email` (Bool), `admin_emails` (JSON, 16KB), `admin_roles` (JSON, 8KB), `icon` (Text, 64), `display_order` (Number, Int), `source` (Select: `db\|env`), `created` (Autodate), `updated` (Autodate) | `idx_tb_oidc_providers_slug` (UNIQUE: `slug`) |
| `ColExternalIdentities = "tb_external_identities"` | `provider_id` (Text, Req, 80), `provider_slug` (Text, Req, 48), `subject` (Text, Req, 255), `user_id` (Text, Req, 80), `email` (Text, 160), `name` (Text, 120), `avatar_url` (Text, 500), `raw_profile` (JSON, 16KB), `last_login_at` (Text, 64), `created` (Autodate), `updated` (Autodate) | `idx_tb_ext_id_provider_sub` (UNIQUE: `provider_id, subject`)<br/>`idx_tb_ext_id_user` (`user_id`) |

#### 存量集合增量字段（`internal/schema/schema.go`，全部非必填）

| 存量集合 | 新增字段 | 新增索引 |
| --- | --- | --- |
| `tb_tools` | `workspace_id` (Text, 80) | `idx_tb_tools_workspace` (`workspace_id`) |
| `tb_user_profiles` | `handle` (Text, 64), `avatar_url` (Text, 500), `platform_role` (Select: `user\|admin`), `status` (Select: `active\|suspended`), `default_workspace_id` (Text, 80) | `idx_tb_user_profiles_email` (`email`) |
| `tb_api_tokens` | `workspace_id` (Text, 80) | — |

#### 新增集合（Notifications — `internal/schema/schema_notifications.go`）

| 集合常量与名称 | 字段清单（名称 / 类型 / 约束） | 索引 |
| --- | --- | --- |
| `ColConnections = "tb_connections"` | `name` (Text, Req, 1..120), `description` (Text, 500), `scope` (Select: `user\|workspace\|platform`, Req), `workspace_id` (Text, 80), `owner_id` (Text, Req, 80), `owner_name` (Text, 120), `provider_type` (Select: `feishu_webhook\|generic_webhook\|feishu_app_bot`, Req), `config_enc` (Text, Req, 8192), `config_preview` (JSON, 4KB), `enabled` (Bool), `last_test_status` (Select: `ok\|error`), `last_test_error` (Text, 1000), `last_tested_at` (Text, 64), `created` (Autodate), `updated` (Autodate) | `idx_tb_connections_scope_ws` (`scope, workspace_id`)<br/>`idx_tb_connections_owner` (`owner_id`) |
| `ColNotifyRules = "tb_notify_rules"` | `tool_id` (Text, Req, 80), `tool_slug` (Text, Req, 80), `workspace_id` (Text, 80), `connection_id` (Text, Req, 80), `name` (Text, Req, 1..120), `description` (Text, 500), `enabled` (Bool), `trigger_type` (Select: `cron\|event`, Req), `cron_expr` (Text, 120), `timezone` (Text, 64), `events` (JSON, 4KB), `event_filter` (JSON, 4KB), `data_context` (JSON, 8KB), `condition` (JSON, 4KB), `template` (JSON, 32KB), `created_by` (Text, 120), `last_run_at` (Text, 64), `next_run_at` (Text, 64), `last_status` (Select: `ok\|error\|skipped`), `last_error` (Text, 1000), `created` (Autodate), `updated` (Autodate) | `idx_tb_notify_rules_tool` (`tool_id`)<br/>`idx_tb_notify_rules_conn` (`connection_id`)<br/>`idx_tb_notify_rules_cron_due` (`trigger_type, enabled, next_run_at`) |
| `ColNotifyDeliveries = "tb_notify_deliveries"` | `rule_id` (Text, 80), `connection_id` (Text, Req, 80), `tool_id` (Text, 80), `tool_slug` (Text, 80), `delivery_id` (Text, Req, 80), `trigger_source` (Select: `cron\|event\|manual_test\|connection_test`, Req), `event_name` (Text, 80), `status` (Select: `success\|failed\|skipped`, Req), `status_code` (Number, Int), `attempts` (Number, Int), `duration_ms` (Number, Int), `error` (Text, 1000), `rendered_title` (Text, 300), `rendered_excerpt` (Text, 2048), `response_excerpt` (Text, 2048), `created` (Autodate) | `idx_tb_notify_deliv_tool_created` (`tool_id, created`)<br/>`idx_tb_notify_deliv_rule_created` (`rule_id, created`)<br/>`idx_tb_notify_deliv_conn_created` (`connection_id, created`) |

### 5.2 核心 Go Struct / JSON DTO 契约（与 `web/src/types.ts` 严格对齐）

```go
// internal/auth/auth.go — Actor 增量字段
type Actor struct {
    ID           string   `json:"id"`
    Email        string   `json:"email"`
    Name         string   `json:"name"`
    Handle       string   `json:"handle,omitempty"`
    Avatar       string   `json:"avatar,omitempty"`
    Role         string   `json:"role"`
    IsAdmin      bool     `json:"is_admin"`
    ViaToken     bool     `json:"via_token,omitempty"`
    TokenScopes  []string `json:"token_scopes,omitempty"`
    AllowedSlugs []string `json:"allowed_slugs,omitempty"`
    WorkspaceID  string   `json:"workspace_id,omitempty"` // 可选令牌工作空间约束
}

// internal/service/workspaces.go
type WorkspaceDTO struct {
    ID          string `json:"id"`
    Slug        string `json:"slug"`
    Name        string `json:"name"`
    Description string `json:"description"`
    Kind        string `json:"kind"` // "personal" | "team"
    OwnerUserID string `json:"owner_user_id"`
    IsSystem    bool   `json:"is_system"`
    MyRole      string `json:"my_role,omitempty"` // "owner" | "admin" | "developer" | "viewer"
    MemberCount int    `json:"member_count,omitempty"`
    ToolCount   int    `json:"tool_count,omitempty"`
    Created     string `json:"created"`
    Updated     string `json:"updated"`
}

type WorkspaceMemberDTO struct {
    ID          string `json:"id"`
    WorkspaceID string `json:"workspace_id"`
    UserID      string `json:"user_id"`
    Email       string `json:"email"`
    Name        string `json:"name"`
    Handle      string `json:"handle,omitempty"`
    Avatar      string `json:"avatar,omitempty"`
    Role        string `json:"role"` // "owner" | "admin" | "developer" | "viewer"
    Created     string `json:"created"`
    Updated     string `json:"updated"`
}

// internal/service/tools.go — ToolDTO 增量字段
// WorkspaceID   string `json:"workspace_id,omitempty"`
// WorkspaceSlug string `json:"workspace_slug,omitempty"`
// WorkspaceName string `json:"workspace_name,omitempty"`

// internal/service/oidc.go
type PublicOIDCProviderDTO struct {
    Slug         string `json:"slug"`
    Name         string `json:"name"`
    ProviderType string `json:"provider_type"` // "oidc" | "feishu"
    Icon         string `json:"icon,omitempty"`
}

type AdminOIDCProviderDTO struct {
    ID                  string   `json:"id"`
    Slug                string   `json:"slug"`
    Name                string   `json:"name"`
    ProviderType        string   `json:"provider_type"`
    Enabled             bool     `json:"enabled"`
    IssuerURL           string   `json:"issuer_url"`
    ClientID            string   `json:"client_id"`
    HasClientSecret     bool     `json:"has_client_secret"`
    ClientSecretPreview string   `json:"client_secret_preview"`
    Scopes              string   `json:"scopes"`
    AuthURL             string   `json:"auth_url,omitempty"`
    TokenURL            string   `json:"token_url,omitempty"`
    UserInfoURL         string   `json:"userinfo_url,omitempty"`
    JWKSURL             string   `json:"jwks_url,omitempty"`
    AutoRegister        bool     `json:"auto_register"`
    AutoLinkEmail       bool     `json:"auto_link_email"`
    AdminEmails         []string `json:"admin_emails"`
    AdminRoles          []string `json:"admin_roles"`
    Icon                string   `json:"icon,omitempty"`
    DisplayOrder        int      `json:"display_order"`
    Source              string   `json:"source"` // "db" | "env"
    CallbackURL         string   `json:"callback_url,omitempty"`
    Created             string   `json:"created"`
    Updated             string   `json:"updated"`
}

type ExternalIdentityDTO struct {
    ID           string `json:"id"`
    ProviderSlug string `json:"provider_slug"`
    Subject      string `json:"subject"`
    Email        string `json:"email"`
    Name         string `json:"name"`
    AvatarURL    string `json:"avatar_url,omitempty"`
    LastLoginAt  string `json:"last_login_at"`
    Created      string `json:"created"`
}

// internal/notify/service.go
type ConnectionDTO struct {
    ID             string         `json:"id"`
    Name           string         `json:"name"`
    Description    string         `json:"description"`
    Scope          string         `json:"scope"` // "user" | "workspace" | "platform"
    WorkspaceID    string         `json:"workspace_id,omitempty"`
    OwnerID        string         `json:"owner_id"`
    OwnerName      string         `json:"owner_name"`
    ProviderType   string         `json:"provider_type"` // "feishu_webhook" | "generic_webhook" | "feishu_app_bot"
    ConfigPreview  map[string]any `json:"config_preview"`
    Enabled        bool           `json:"enabled"`
    CanManage      bool           `json:"can_manage"`
    LastTestStatus string         `json:"last_test_status,omitempty"`
    LastTestError  string         `json:"last_test_error,omitempty"`
    LastTestedAt   string         `json:"last_tested_at,omitempty"`
    Created        string         `json:"created"`
    Updated        string         `json:"updated"`
}

type NotifyDataContext struct {
    KVKeys       []string                `json:"kv_keys,omitempty"`
    TableSummary *NotifyTableSummarySpec `json:"table_summary,omitempty"`
}

type NotifyTableSummarySpec struct {
    Table string            `json:"table"`
    Where map[string]string `json:"where,omitempty"`
    Limit int               `json:"limit,omitempty"`
}

type NotifyCondition struct {
    Kind      string `json:"kind"` // "always" | "kv_equals" | "kv_contains_today_weekday" | "kv_contains_tomorrow_weekday" | "row_count_gt"
    Key       string `json:"key,omitempty"`
    Path      string `json:"path,omitempty"`
    Expected  any    `json:"expected,omitempty"`
    Threshold int    `json:"threshold,omitempty"`
}

type NotifyTemplate struct {
    Format     string `json:"format"` // "text" | "markdown" | "card"
    Title      string `json:"title"`
    Body       string `json:"body"`
    LinkURL    string `json:"link_url,omitempty"`
    LinkText   string `json:"link_text,omitempty"`
    MentionAll bool   `json:"mention_all,omitempty"` // 飞书群机器人可选 @所有人
}

type NotifyRuleDTO struct {
    ID             string             `json:"id"`
    ToolID         string             `json:"tool_id"`
    ToolSlug       string             `json:"tool_slug"`
    WorkspaceID    string             `json:"workspace_id,omitempty"`
    ConnectionID   string             `json:"connection_id"`
    ConnectionName string             `json:"connection_name,omitempty"`
    ProviderType   string             `json:"provider_type,omitempty"`
    Name           string             `json:"name"`
    Description    string             `json:"description"`
    Enabled        bool               `json:"enabled"`
    TriggerType    string             `json:"trigger_type"` // "cron" | "event"
    CronExpr       string             `json:"cron_expr,omitempty"`
    Timezone       string             `json:"timezone,omitempty"`
    Events         []string           `json:"events,omitempty"`
    EventFilter    map[string]string  `json:"event_filter,omitempty"`
    DataContext    *NotifyDataContext `json:"data_context,omitempty"`
    Condition      *NotifyCondition   `json:"condition,omitempty"`
    Template       NotifyTemplate     `json:"template"`
    CreatedBy      string             `json:"created_by"`
    LastRunAt      string             `json:"last_run_at,omitempty"`
    NextRunAt      string             `json:"next_run_at,omitempty"`
    LastStatus     string             `json:"last_status,omitempty"`
    LastError      string             `json:"last_error,omitempty"`
    Created        string             `json:"created"`
    Updated        string             `json:"updated"`
}

type NotifyDeliveryDTO struct {
    ID              string `json:"id"`
    RuleID          string `json:"rule_id,omitempty"`
    ConnectionID    string `json:"connection_id"`
    ToolID          string `json:"tool_id,omitempty"`
    ToolSlug        string `json:"tool_slug,omitempty"`
    DeliveryID      string `json:"delivery_id"`
    TriggerSource   string `json:"trigger_source"` // "cron" | "event" | "manual_test" | "connection_test"
    EventName       string `json:"event_name,omitempty"`
    Status          string `json:"status"` // "success" | "failed" | "skipped"
    StatusCode      int    `json:"status_code"`
    Attempts        int    `json:"attempts"`
    DurationMs      int64  `json:"duration_ms"`
    Error           string `json:"error,omitempty"`
    RenderedTitle   string `json:"rendered_title,omitempty"`
    RenderedExcerpt string `json:"rendered_excerpt,omitempty"`
    ResponseExcerpt string `json:"response_excerpt,omitempty"`
    Created         string `json:"created"`
}
```

### 5.3 REST API 端点契约

| 分组 | 方法与路径 | 鉴权 | 关键请求/响应说明 |
| --- | --- | --- | --- |
| Public | `GET /api/toolbay/public/config` | 公开 | 增量字段：`oidc_providers: PublicOIDCProviderDTO[]`, `password_login_enabled: bool` |
| OIDC Auth | `GET /api/toolbay/auth/oidc/providers` | 公开 | 返回 `{ items: PublicOIDCProviderDTO[] }` |
| OIDC Auth | `GET /api/toolbay/auth/oidc/{slug}/start` | 公开 | Query `?return_to=/console`；设置 `tb_oidc_tx` Cookie 并 302 跳转 IdP |
| OIDC Auth | `GET /api/toolbay/auth/oidc/{slug}/callback` | 公开 | IdP 回调；验证后 302 跳转 `/auth/callback#code=<exchange_code>&return_to=...` |
| OIDC Auth | `POST /api/toolbay/auth/oidc/exchange` | 公开 | Body `{ code }` → 200 `{ token, user, return_to }` |
| OIDC Auth | `GET /api/toolbay/auth/identities` | Actor | 返回 `{ items: ExternalIdentityDTO[] }` |
| OIDC Admin | `GET /api/toolbay/admin/oidc/providers` | Platform Admin | 返回 `{ items: AdminOIDCProviderDTO[] }` |
| OIDC Admin | `POST /api/toolbay/admin/oidc/providers` | Platform Admin | 创建 Provider，返回 201 `{ item: AdminOIDCProviderDTO }` |
| OIDC Admin | `PATCH /api/toolbay/admin/oidc/providers/{id}` | Platform Admin | 更新 Provider（省略 `client_secret` 保留原值），返回 200 `{ item }` |
| OIDC Admin | `DELETE /api/toolbay/admin/oidc/providers/{id}` | Platform Admin | 删除 Provider，返回 `{ deleted: true }` |
| OIDC Admin | `POST /api/toolbay/admin/oidc/providers/{id}/test` | Platform Admin | 测试 Discovery/JWKS 或飞书端点可达性，返回 `{ ok, issuer, endpoints, error? }` |
| Session | `GET /api/toolbay/me` | Actor | 增量字段：`user.avatar`, `workspaces: WorkspaceDTO[]`, `default_workspace_id` |
| Workspaces | `GET /api/toolbay/workspaces` | Actor | `?all=true`（仅管理员）；返回 `{ items: WorkspaceDTO[] }` |
| Workspaces | `POST /api/toolbay/workspaces` | Actor | Body `{ slug, name, description? }` → 201 `{ workspace: WorkspaceDTO }` |
| Workspaces | `GET /api/toolbay/workspaces/{idOrSlug}` | WS Member | 返回 `{ workspace: WorkspaceDTO }` |
| Workspaces | `PATCH /api/toolbay/workspaces/{idOrSlug}` | WS Owner/Admin | Body `{ name?, description? }` → 200 `{ workspace }` |
| Workspaces | `DELETE /api/toolbay/workspaces/{idOrSlug}` | WS Owner | 仅允许删除非系统空团队空间，返回 `{ deleted: true }` |
| Workspaces | `GET /api/toolbay/workspaces/{idOrSlug}/members` | WS Member | 返回 `{ items: WorkspaceMemberDTO[] }` |
| Workspaces | `POST /api/toolbay/workspaces/{idOrSlug}/members` | WS Owner/Admin | Body `{ user_id?, email?, role }` → 201 `{ member }` |
| Workspaces | `PATCH /api/toolbay/workspaces/{idOrSlug}/members/{userId}` | WS Owner/Admin | Body `{ role }` → 200 `{ member }` |
| Workspaces | `DELETE /api/toolbay/workspaces/{idOrSlug}/members/{userId}` | WS Owner/Admin | 禁止移除最后一位 `owner`，返回 `{ deleted: true }` |
| Tools 扩展 | `GET /api/toolbay/tools` | Actor | 新增可选 Query `?workspace=<idOrSlug>` |
| Tools 扩展 | `POST /api/toolbay/tools/publish` | Actor (`deploy`) | 新增可选 `workspace_id` / `workspace_slug`（Multipart 与 JSON 均支持） |
| Tools 扩展 | `PATCH /api/toolbay/tools/{slug}` | Actor (`deploy`) | 新增可选 `workspace_id` 用于跨空间迁移 |
| Connections | `GET /api/toolbay/connections` | Actor | Query `?scope=user\|workspace\|platform&workspace_id=<id>`；返回 `{ items: ConnectionDTO[] }` |
| Connections | `POST /api/toolbay/connections` | Actor（按 Scope 鉴权） | Body `{ name, description?, scope, workspace_id?, provider_type, config, enabled? }` → 201 `{ connection }` |
| Connections | `PATCH /api/toolbay/connections/{id}` | Connection Manager | 部分更新（保留未传敏感字段），返回 200 `{ connection }` |
| Connections | `DELETE /api/toolbay/connections/{id}` | Connection Manager | 仍有规则绑定时返回 `409 conflict`，返回 `{ deleted: true }` |
| Connections | `POST /api/toolbay/connections/{id}/test` | Connection Manager | 同步发送测试消息，返回 `{ delivery: NotifyDeliveryDTO }` |
| Notifications | `GET /api/toolbay/tools/{slug}/notifications/rules` | Tool Manager | 返回 `{ rules: NotifyRuleDTO[], deliveries: NotifyDeliveryDTO[] }` |
| Notifications | `POST /api/toolbay/tools/{slug}/notifications/rules` | Tool Manager (`deploy`) | 校验连接器可见性与 Cron/时区，返回 201 `{ rule }` |
| Notifications | `PATCH /api/toolbay/tools/{slug}/notifications/rules/{id}` | Tool Manager (`deploy`) | 更新规则并重算 `next_run_at`，返回 200 `{ rule }` |
| Notifications | `DELETE /api/toolbay/tools/{slug}/notifications/rules/{id}` | Tool Manager (`deploy`) | 删除规则，返回 `{ deleted: true }` |
| Notifications | `POST /api/toolbay/tools/{slug}/notifications/rules/{id}/test` | Tool Manager (`deploy`) | 按模板+数据上下文同步测试投递，返回 `{ delivery: NotifyDeliveryDTO }` |
| Notifications | `GET /api/toolbay/tools/{slug}/notifications/deliveries` | Tool Viewer/Manager | Query `?rule_id=<id>&limit=50`；返回 `{ items: NotifyDeliveryDTO[] }` |

### 5.4 环境变量契约（Env Vars）

| 变量名 | 默认值 | 说明 |
| --- | --- | --- |
| `TOOLBAY_STUDIO_URL` | *(已有)* | Studio 外部访问基址（如 `https://toolbay.platform.zealwon.com`），用于构造确定性 OIDC `redirect_uri` |
| `TOOLBAY_OIDC_SLUG` | `oidc` | Env 引导 OIDC Provider 的 slug（Logto 部署推荐设为 `logto`） |
| `TOOLBAY_OIDC_NAME` | `SSO 登录` | 登录按钮展示名称（如 `Zealwon SSO`） |
| `TOOLBAY_OIDC_TYPE` | `oidc` | `oidc` 或 `feishu` |
| `TOOLBAY_OIDC_ISSUER` | `""` | OIDC Issuer URL（如 `https://sso.example.com/oidc`）；非空（或 `type=feishu`）且有 ClientID/Secret 时自动引导 |
| `TOOLBAY_OIDC_CLIENT_ID` | `""` | OIDC / 飞书 Client ID / App ID |
| `TOOLBAY_OIDC_CLIENT_SECRET` | `""` | OIDC / 飞书 Client Secret / App Secret（启动时 AES-256-GCM 加密入库） |
| `TOOLBAY_OIDC_SCOPES` | `openid profile email` | OAuth2/OIDC 申请 scopes |
| `TOOLBAY_OIDC_AUTO_REGISTER` | `true` | 首次外部登录自动创建用户与个人 Workspace |
| `TOOLBAY_OIDC_AUTO_LINK_EMAIL` | `true` | IdP 返回 `email_verified=true` 时按邮箱自动关联存量账号 |
| `TOOLBAY_OIDC_ADMIN_EMAILS` | `""` | 逗号分隔邮箱白名单，匹配时自动授予 `platform_admin` |
| `TOOLBAY_OIDC_ADMIN_ROLES` | `""` | 逗号分隔 OIDC `roles` Claim 值，匹配时自动授予 `platform_admin` |
| `TOOLBAY_OIDC_PROVIDERS_JSON` | `""` | 可选多 Provider JSON 数组（高级用法，与上述单 Provider 引导可并存） |
| `TOOLBAY_DISABLE_PASSWORD_LOGIN` | `false` | 设为 `true` 时前端隐藏普通邮箱密码表单，仅展示 OIDC 登录按钮（保留应急超级管理员登录能力） |
| `TOOLBAY_SESSION_TTL_HOURS` | `168` | Studio Session JWT 有效期（小时，默认 7 天） |
| `TOOLBAY_NOTIFY_TICK_SECONDS` | `15` | 通知 Cron 调度轮询周期（秒，范围 `5..60`） |
| `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS` | *(已有 `false`)* | 复用既有开关；默认严禁向私网/环回投递 Webhook 与通知连接器 |

### 5.5 CLI 子命令契约（`cli/bin/toolbay.mjs`）

```text
# Workspaces
toolbay ws ls [--json]
toolbay ws create --slug <slug> --name <name> [--desc <text>] [--json]
toolbay ws members <ws-slug> [--json]
toolbay ws member add <ws-slug> --email <email> --role <admin|developer|viewer> [--json]
toolbay ws member rm <ws-slug> <user-id> [--json]
toolbay deploy ... [--workspace <ws-slug>]
toolbay ls [--mine] [--workspace <ws-slug>] [--json]

# Notification Connections
toolbay conn ls [--scope user|workspace|platform] [--workspace <ws-slug>] [--json]
toolbay conn add --name <name> --type <feishu_webhook|generic_webhook>
                 --scope <user|workspace|platform> [--workspace <ws-slug>]
                 --url <url> [--secret <sign-or-hmac-secret>] [--desc <text>] [--json]
toolbay conn test <id> [--json]
toolbay conn rm <id> [--json]

# App Notification Rules & Logs
toolbay notify ls <slug> [--json]
toolbay notify add <slug> --name <name> --conn <conn-id>
                   (--cron "<5-field>" [--tz Asia/Shanghai] | --events <e1,e2>)
                   [--format card|text|markdown] --title <title> --body <body>
                   [--link <url>] [--link-text <label>] [--mention-all]
                   [--kv-keys <k1,k2>] [--table <name>] [--table-where <k:v|json>] [--table-limit <n>]
                   [--condition <json|@file>] [--json]
toolbay notify toggle <slug> <rule-id> (--enable|--disable) [--json]
toolbay notify test <slug> <rule-id> [--json]
toolbay notify logs <slug> [--rule <rule-id>] [--limit 20] [--json]
toolbay notify rm <slug> <rule-id> [--json]

# Admin OIDC
toolbay admin oidc ls [--json]
toolbay admin oidc test <id> [--json]
```

---

## 6. 并行开发无冲突文件所有权映射（Conflict-Free File Ownership Map）

为支持 `auth-backend`、`notify-backend` 与 `studio-ui` 三条并行实现流零冲突协作，严格按以下文件边界分工：

### 6.1 `auth-backend`（Workspace + OIDC/OAuth2 + Avatar + 加密原语）

- **独占新增文件**：
  - `internal/secretbox/secretbox.go`、`internal/secretbox/secretbox_test.go`
  - `internal/schema/schema_auth_workspaces.go`
  - `internal/auth/oidc.go`、`internal/auth/oidc_test.go`
  - `internal/service/workspaces.go`、`internal/service/workspaces_test.go`
  - `internal/service/oidc.go`、`internal/service/oidc_test.go`
  - `internal/api/management_workspaces.go`
  - `internal/api/management_oidc.go`
- **独占修改既有文件**：
  - `internal/config/config.go`（包含 OIDC、Session 及 `NotifyTickSeconds` 配置项）
  - `internal/schema/schema.go`（增量字段与调用 `EnsureAuthWorkspaceSchema`）
  - `internal/token/signer.go`、`internal/token/signer_test.go`
  - `internal/auth/auth.go`、`internal/auth/auth_test.go`
  - `internal/service/tools.go`、`internal/service/tools_query.go`、`internal/service/quota.go`、`internal/service/tokens.go`、`internal/service/lifecycle.go`、`internal/service/blobs.go`
  - `internal/api/management.go`、`internal/api/management_auth.go`、`internal/api/management_tools.go`、`internal/api/sandbox_auth.go`
- **依赖与测试约束**：不新增任何 `go.mod` 依赖（直接复用既有 `github.com/golang-jwt/jwt/v5` 与标准库）；`internal/auth/oidc_test.go` 必须覆盖 **ES384（P-384）JWKS 验签**、动态 Discovery（非标准 `userinfo_endpoint` 如 `/oidc/me`）、PKCE `S256`、无邮箱社交登录建号、以及 `superuser:` 存量应用（`meal`）回填保护单测。

### 6.2 `notify-backend`（Connections + Notification Rules + Cron Scheduler + Deliveries）

- **独占新增文件**：
  - `internal/schema/schema_notifications.go`
  - `internal/notify/crypto.go`（与 `internal/secretbox` 完全一致的 `enc:v1:` AES-256-GCM 编解码，集成阶段可统一指向 `internal/secretbox`）
  - `internal/notify/ssrf.go`
  - `internal/notify/adapters.go`（`ChannelAdapter`、`FeishuWebhookAdapter`、`GenericWebhookAdapter`、`FeishuAppBotAdapter` 预留）
  - `internal/notify/template.go`
  - `internal/notify/cron.go`
  - `internal/notify/service.go`（通过窄接口 `AccessChecker` 解耦 Workspace RBAC 判定，并在未注入外部实现时直接按 `tb_workspace_members`/`owner_id`/`IsAdmin` 兜底，保证独立 worktree 下 `go test -race ./internal/notify/...` 零依赖全绿）
  - `internal/notify/notify_test.go`
  - `internal/api/management_notify.go`（导出 `RegisterNotificationRoutes`）
- **独占修改既有文件**：
  - 仅在需要引入 `github.com/robfig/cron/v3` 时独占修改 `go.mod`、`go.sum`；**并行开发阶段不编辑任何其他既有 Go 文件**。

### 6.3 `studio-ui`（前端 Studio Web UI，全部局限在 `web/`）

- **独占新增文件**：
  - `web/src/components/OIDCCallbackView.tsx`
  - `web/src/components/WorkspaceSwitcher.tsx`
  - `web/src/components/WorkspaceSettingsView.tsx`
  - `web/src/components/AdminOIDCPanel.tsx`
  - `web/src/components/ConnectionsPanel.tsx`
  - `web/src/components/ToolNotificationsPanel.tsx`
- **独占修改既有文件**：
  - `web/src/types.ts`、`web/src/api.ts`、`web/src/App.tsx`
  - `web/src/hooks/useStudioRouter.ts`、`web/src/hooks/useStudioSession.ts`
  - `web/src/components/AuthModal.tsx`、`web/src/components/StudioHeader.tsx`
  - `web/src/components/CreatorConsoleView.tsx`、`web/src/components/AdminPanelView.tsx`
  - `web/src/components/ToolWorkspace.tsx`、`web/src/components/PublishSheet.tsx`
  - `web/public/sw.js`（绕过 `/auth/callback` 缓存）

### 6.4 收口集成清单（Integration Glue — 并行流完成后单一集成者落地）

并行分支合流后，由单一收口步骤完成以下最小胶水接线（约 40 行代码），随后执行 CLI/Skill 同步与全套构建验证门禁：

1. `internal/schema/schema.go`：`EnsureSchema` 追加调用 `EnsureNotificationSchema(app)`；
2. `cmd/toolbay/main.go`：在 `OnBootstrap` 调用 `svc.BackfillWorkspaces()` 与 `svc.BootstrapOIDCProviders(cfg)`；在 `OnServe` 创建 `notifySvc := notify.NewService(...)`（注入 `svc` 作为 `AccessChecker` 与 Canonical URL 解析器）、注册 `api.RegisterNotificationRoutes(...)` 并随后台任务启停 `notifySvc.Start(ctx)` / `notifySvc.Stop()`；
3. `internal/service/webhooks.go` + `internal/service/tools.go`：通过 `Service.SetEventHook(func(toolID, slug, event string, data map[string]any))` 将事件与 `tool.published` 转发至 `notifySvc.EmitEvent`；
4. `internal/service/lifecycle.go`：通过 `Service.SetToolDeleteHook(func(toolID string))` 在 `DeleteToolWithOptions` 时级联清理 `tb_notify_rules` 与 `tb_notify_deliveries`；
5. CLI、Skill 与文档同步：`cli/`、`skills/toolbay/`、`./scripts/sync-cli.sh`、`deploy/.env.example`、`README.md`、`README_zh.md`、`CHANGELOG.md`。
