# ADR-0001：后端微应用函数运行时选型

- **状态**：Accepted
- **日期**：2026-12-15
- **相关文档**：[ADR-0002：资源层级、平台 OIDC/OAuth2 与通用通知架构](0002-resource-hierarchy-auth-notifications.md)

---

## 1. 背景（Context）

兔贝 ToolBay 当前以**纯 Go 单二进制（`CGO_ENABLED=0`）+ 内嵌 SQLite/PocketBase + 极简 Alpine 容器**形态交付，通过控制面（`:6080`）与无 Cookie 沙箱面（`:6081`）分离隔离，为前端微应用提供托管、KV/Tables 在线数据、声明式接口契约（`toolbay.api.json`）、MCP 与 HMAC Webhook 能力。

随着团队内部微应用（例如 `拼好饭` `meal`）进入日常生产使用，出现了两类超出纯浏览器前端的能力诉求：

1. **P0 刚需（定时与事件推送）**：按时区周期性执行提醒（如每周一/二/四 10:30 `Asia/Shanghai` 向飞书群发送点餐提醒，附应用链接及可选 KV/Table 轻量摘要），或在应用数据变更/反馈提交时触发格式化通知。
2. **P1 扩展（轻量服务端自定义逻辑）**：部分微应用需要少量后端脚本能力（如多表聚合计算、自定义消息卡片拼装、基于已授权连接器的条件推送或轻量数据校验）。

在引入后端执行能力时，必须守住 ToolBay 既有工程不变量：

- 维持 `Dockerfile` 的 `CGO_ENABLED=0` 静态交叉编译（`linux/amd64`、`linux/arm64`）与极简 Alpine 镜像；
- 维持单进程零外部依赖的开箱即用体验；
- 维持严格的多租户资源隔离与默认拒绝内网出站（SSRF 防护）基线。

---

## 2. 备选方案对比矩阵（Options Comparison）

| 维度 | 方案 A：容器 / MicroVM（Docker / Firecracker） | 方案 B：外部 JS 进程（Node / Deno / Bun 子进程） | 方案 C：嵌入式 CGO 引擎（`v8go` / QuickJS CGO） | 方案 D：纯 Go JS 解释器（`goja`） | 方案 E（P1 选定）：`wazero` + QuickJS-in-Wasm | 方案 F（P0 选定）：声明式通知规则引擎 |
| --- | --- | --- | --- | --- | --- | --- |
| `CGO_ENABLED=0` 单二进制 | ❌ 需宿主机守护进程 | ❌ 需打包外部运行时 | ❌ 强依赖 CGO/C++ 工具链 | ✅ 纯 Go | ✅ 100% 纯 Go | ✅ 100% 纯 Go |
| 镜像增量体积 | 极高（需运行时与镜像栈） | 高（+60~150 MB） | 高（平台动态库） | 极低（~2 MB） | 低（预编译 Wasm ~1~2 MB） | 极低（0 外部运行时） |
| 内存硬隔离与防 OOM | 强（cgroups） | 较弱（子进程池管理复杂） | 中（依赖原生 Isolate 管控） | 弱（与 Go 共享堆，难硬限） | **强**（Wasm 线性内存硬页上限） | **极强**（无用户代码堆） |
| 超时中断与抢占 | 强（信号终止） | 中（进程 kill/重启） | 中 | 中（需插桩中断） | **强**（`context.Context` 级联中止） | **极强**（纯 Go 原生超时） |
| 零默认权限能力模型 | 需复杂网络命名空间 | 需精细 CLI 权限参数 | 需定制暴露面 | 需手工封禁宿主对象 | **原生最小权限**（仅暴露 Host Functions） | **天然受限**（仅声明式原语） |
| AI Coding Agent 友好度 | 低（需维护镜像构建） | 高（JS/TS） | 高（JS/TS） | 中（ES 新特性滞后） | **高**（标准 ES2023 JS） | **极高**（结构化 JSON 契约） |
| 工程与运维复杂度 | 极高（演变为 PaaS） | 中高 | 高（交叉编译脆弱） | 低 | 中（一次性封装稳定） | **极低**（即刻可交付） |

---

## 3. 决策（Decision）

采取**「P0 声明式规则先行 + P1 `wazero` QuickJS-Wasm 能力函数演进」**的两阶段路线，两者复用同一套 Workspace、Connection、Trigger 与 Delivery 审计基础设施：

### 3.1 P0（本期交付）：声明式通知规则引擎（无用户代码执行）

- 在 P0 阶段**不引入**任意服务端脚本执行，集中精力落地：
  1. 显式平台资源层级（Platform → Workspace → Member → App）；
  2. 平台级 OIDC / 飞书 OAuth2 统一登录与头像资料同步；
  3. 可复用通知连接器（`tb_connections`）、Cron 时区调度与事件触发规则（`tb_notify_rules`）、轻量只读数据摘要（KV/Table）、安全占位符模板及投递日志（`tb_notify_deliveries`）。
- 该方案零 RCE 攻击面，可直接闭环 `拼好饭`（`meal`）定时飞书群提醒及绝大多数团队通知场景。

### 3.2 P1（下一阶段）：`wazero` + QuickJS-in-Wasm 能力沙箱

当微应用需要声明式规则无法表达的自定义计算或编排时，在 Go 进程内通过纯 Go WebAssembly 运行时 **[wazero](https://github.com/tetratelabs/wazero)** 运行预编译的 **QuickJS-Wasm** 模块：

1. **零默认权限（Capability-Based Security）**：
   - Wasm 实例默认不挂载 WASI 文件系统、不继承宿主机环境变量、不提供原生 `fetch`/Socket、不开放 `eval`/外部模块动态加载。
   - 宿主机仅根据应用显式声明并通过权限校验的能力集，注入最小化 Host Functions：
     - `tb.kv.get / set / del`：严格锁定到当前应用的 `tool_slug`，受既有配额与 `kv_readonly` 约束；
     - `tb.table.query / insert / update / delete`：严格锁定到当前应用的 `tool_slug`；
     - `tb.connection.send(connectionId, payload)`：仅允许调用已显式绑定到当前应用的 Connection；**由 Go 宿主在 Wasm 外部完成密钥解封、签名与 HTTP 发送，函数代码永远不可见 Connection 明文 URL 或 Secret**；
     - `tb.http.fetch(url, init)`：默认关闭，仅当应用在配置中声明允许的目标主机白名单并经空间管理员审批后放行。
2. **确定性资源硬配额（默认基线）**：
   - Wasm 线性内存硬上限：`16 MiB`（`256` 页）；
   - 单次执行墙钟超时：HTTP 动作 `3s`，Cron/Event 后台任务 `10s`（借助 `wazero` `WithCloseOnContextDone(true)` 强制中断死循环）；
   - 单次入参 / 出参 JSON 上限：`256 KiB`；
   - 单次执行最多发起 `5` 次 `tb.connection.send` / `tb.http.fetch` 外部调用；
   - 预编译 `wazero.CompiledModule` 全局复用于进程生命周期，按有界 Worker 池并发执行，防止突发流量拖垮控制面或沙箱静态服务。
3. **触发器统一复用**：
   - P1 函数复用 P0 的触发模型（Cron 定时、数据事件、`POST /api/apps/{slug}/actions/{action}` 语义动作），并写入统一的执行/投递审计日志。

---

## 4. 安全与 SSRF 边界（Security & SSRF Boundaries）

无论 P0 通知投递还是 P1 函数外部调用，均强制执行统一的出站与密钥安全边界：

1. **默认拒绝内网出站（Default-Deny SSRF，针对用户级连接器/Webhook/函数）**：
   - 复用并抽象 ToolBay 既有 Webhook SSRF 防护策略（见 `internal/service/webhooks.go` 的 `ssrfSafeWebhookDialContext`）：
     - 配置保存阶段校验 URL Scheme（默认仅允许 `https://`；`TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=true` 时允许受信内网 `http://`）、禁止内嵌认证信息（`user:pass@host`）、拒绝 `localhost` / `*.localhost` / `*.local` / `*.internal`；
     - **连接建立（Dial）阶段二次解析 DNS 并逐一校验所有解析出的 IP**，防御 DNS Rebinding：默认阻断回环（`127.0.0.0/8`、`::1`）、RFC1918 私网、链路本地（`169.254.0.0/16`、`fe80::/10`，涵盖云厂商 Metadata 服务）、CGNAT（`100.64.0.0/10`）、IPv6 ULA（`fc00::/7`）、组播与未指定地址；
     - **禁用 HTTP 3xx 自动重定向**（`http.ErrUseLastResponse`），防止通过公网跳板 302 跳转至内网地址；
     - 针对 `feishu_webhook` 等内置适配器，额外限制目标主机为官方域名白名单（`open.feishu.cn`、`open.larksuite.com` 及其子域，非受信私网覆盖模式下不可指向任意主机）。
   - **平台级信任边界区分**：平台管理员或环境变量配置的 OIDC IdP（如企业内网自托管 Logto/Keycloak，容器内 DNS 常解析为 RFC1918 私网 IP）属于受信任平台基础设施，其 Discovery / Token / JWKS / UserInfo 请求**不得**复用用户级 `TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=false` 的私网 IP 阻断器，以防止内网 SSO 不可用。
2. **凭据加密与隔离**：
   - 所有外部凭据（OIDC Client Secret、飞书机器人 Webhook URL / 签名 Secret、通用 Webhook Secret）使用基于 `TOOLBAY_SECRET` 派生的 AES-256-GCM 密钥加密落库（`enc:v1:...`），数据库热备份（`VACUUM INTO`）不暴露明文密钥；
   - 任何管理接口 DTO、投递日志摘要、模板上下文、P1 Wasm 沙箱内存均**禁止**回传明文凭据。
3. **应用数据隔离**：
   - P0 规则的 `data_context` 与 P1 函数的 `tb.kv`/`tb.table` 在宿主层强制硬编码绑定规则/函数所属的 `tool_slug`，不允许跨应用读取他人的 KV 或 Table 数据。

---

## 5. 明确非目标（Explicit Non-Goals）

为防止架构失控与职责蔓延，明确界定以下**不做事项**：

- **不是通用容器 PaaS**：不支持构建或运行任意 Dockerfile、长驻后台守护进程、WebSocket/gRPC 服务端或自定义 TCP/UDP 监听。
- **不提供不受限的出站网络**：不允许微应用将 ToolBay 当作开放代理、爬虫节点或内网探测跳板。
- **不引入 CGO 或本地原生扩展**：不为了执行后端逻辑而引入 V8 CGO、Python 解释器或宿主机本地文件系统挂载。
- **P0 阶段不上线自定义脚本执行**：不在身份、Workspace 与连接器模型尚未稳定前引入 QuickJS-Wasm 运行时。

---

## 6. 影响与后果（Consequences）

### 正面影响

- **工程纯洁性**：保留 `CGO_ENABLED=0` 单二进制、跨平台快速构建与低内存占用的核心优势；
- **演进平滑**：P0 先通过声明式 Connection + Rule 迅速交付 `meal` 等团队高频自动化需求；P1 引入 `wazero` + QuickJS-Wasm 时无需推翻权限模型、连接器存储或调度审计链路；
- **安全可审计**：凭据隔离在宿主侧，SSRF 与超时/内存限额由 Go 宿主硬强制，显著降低多租户风险。

### 权衡与约束

- **P0 表达能力有限**：P0 仅支持固定占位符插值、轻量 KV/Table 摘要与声明式条件，无法实现复杂自定义算法；此类场景留待 P1 函数覆盖；
- **P1 计算场景边界**：`wazero` 解释/编译执行 QuickJS 适合轻量胶水逻辑与 JSON 处理（毫秒至百毫秒级），不适合重度 CPU 密集型计算（如音视频/图像处理）。
