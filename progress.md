# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 1
- **当前阻塞**：无

## 阶段总览

- [ ] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`
  - [x] **V2.1-A**：`GenericWebhookAdapter` 支持 `hmac_secret` 与 `payload_mode: "raw_event" | "rendered"`（字节级兼容旧版 `X-ToolBay-Signature` 与信封格式）；实现 `schema.MigrateLegacyWebhooksToNotify` 自动迁移存量 `tb_webhooks` 至 `tb_connections` + `tb_notify_rules` 并物理 `DROP TABLE`。
  - [ ] **V2.1-B**：在 `EnsureSchema` 中移除旧表创建并执行迁移 v8；物理删除 `internal/service/webhooks.go`、`/api/toolbay/tools/{slug}/webhooks` 路由、`AppWebhooksSection.tsx`、CLI `webhook` 命令与 Skill/文档清理，全栈跑通构建与测试。
- [ ] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份
- [ ] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）
- [ ] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1 — V2.1-A：`generic_webhook` 扩展与旧 Webhook 迁移逻辑
- **变更文件**：
  - `internal/notify/adapters.go`：新增 `PayloadModeRendered` / `PayloadModeRawEvent`、`hmac_secret`（兼 `secret`）校验与保留、`raw_event` 原始信封与 `X-ToolBay-Event`/`X-ToolBay-Tool`/`X-ToolBay-Signature` 头部输出。
  - `internal/notify/template.go`：`RenderTemplate` 透传 `EventData` 至 `RenderedMessage`。
  - `internal/schema/migrations.go`：新增 `MigrationVersionMigrateLegacyWebhooks = 8` 与 `MigrateLegacyWebhooksToNotify(app, secret)`，一对一转换存量 `tb_webhooks` 为 `tb_connections` + `tb_notify_rules` 并物理删除 `tb_webhooks` 与 `tb_webhook_deliveries`。
  - `internal/notify/raw_event_test.go` & `internal/schema/migrations_test.go`：新增字节级 HMAC 验签兼容与数据库迁移/删表单元测试。
- **验证结果**：
  - `go vet ./...` 通过（exit 0）
  - `CGO_ENABLED=1 go test -race -count=1 ./internal/notify/... ./internal/schema/...` 全绿（exit 0）
- **下一步（Round 2）**：实施 **V2.1-B**，在 `EnsureSchema` 启用迁移 v8 并彻底物理删除后端、前端、CLI、Skill 中的旧版 `tb_webhooks` 双轨代码，完成 V2.1 全栈验收。
