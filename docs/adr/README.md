# ToolBay 架构决策记录（ADR）

本目录记录 **兔贝 ToolBay** 面向多工作空间、平台认证、通知自动化与服务端扩展能力的核心架构决策与跨层实现契约。

## 索引

| 编号 | 标题 | 状态 | 日期 | 范围 |
| --- | --- | --- | --- | --- |
| [ADR-0001](0001-backend-function-runtime.md) | 后端微应用函数运行时选型（P0 声明式规则优先，P1 `wazero` + QuickJS-Wasm 能力沙箱） | Accepted | 2026-12-15 | 服务端执行模型、安全与 SSRF 边界、非目标 |
| [ADR-0002](0002-resource-hierarchy-auth-notifications.md) | 资源层级（Workspace）、平台 OIDC/OAuth2 登录与通用通知/连接器架构 | Accepted | 2026-12-15 | Workspace RBAC、OIDC/飞书登录、Connections/Cron/Event 通知、跨层契约与并行开发分工 |
| [ADR-0004](0004-functional-top-down-refactoring.md) | 从界面功能自顶向下的产品与系统功能性重构（全局空间上下文、凭证控制平面、五维单应用工作台、广场复刻闭环与全键盘 `⌘K`） | Accepted | 2026-12-18 | Workspace 总览聚合、`/console/tokens`、`ToolWorkspace` 五维支柱、广场复刻与命令中心 |

## 规范说明

- **状态流转**：`Proposed` → `Accepted` → `Deprecated` / `Superseded`。
- **契约约束**：凡涉及集合 Schema、REST API、DTO 字段、环境变量、CLI 子命令或 SDK 变更，实现阶段须严格对照对应 ADR 契约并遵守仓库根目录 `AGENTS.md` 中的全栈同步与构建验证门禁。
- **边界原则**：ADR 描述架构决策、契约与约束，不记录任何真实环境密钥、Webhook 明文地址或私网凭据。
