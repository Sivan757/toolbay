# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 2
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`
  - [x] **V2.1-A**：`GenericWebhookAdapter` 支持 `hmac_secret` 与 `payload_mode: "raw_event" | "rendered"`（字节级兼容旧版 `X-ToolBay-Signature` 与信封格式）；实现 `schema.MigrateLegacyWebhooksToNotify` 自动迁移存量 `tb_webhooks` 至 `tb_connections` + `tb_notify_rules` 并物理 `DROP TABLE`。
  - [x] **V2.1-B**：在 `EnsureSchema` 中移除旧表创建并启用迁移 v8；物理删除 `internal/service/webhooks.go`、`/api/toolbay/tools/{slug}/webhooks` 路由、`AppWebhooksSection.tsx`、CLI `webhook` 命令与 Skill/README 同步；前端与 CLI 补齐 `generic_webhook` 的 `payload_mode` 与 `hmac_secret` 配置，全栈门禁全绿。
- [ ] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份
- [ ] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）
- [ ] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1 — V2.1-A：`generic_webhook` 扩展与旧 Webhook 迁移逻辑（`d756b28`）
- **变更文件**：`internal/notify/{adapters.go,template.go,raw_event_test.go}`、`internal/schema/{migrations.go,migrations_test.go}`。
- **验证结果**：`go vet ./...`、`go test -race -count=1 ./internal/notify/... ./internal/schema/...` 全绿。

### Round 2 — V2.1-B：物理移除旧版 `tb_webhooks` 全栈双轨子系统
- **变更文件**：
  - 删除 `internal/service/webhooks.go`、`web/src/components/app-api/AppWebhooksSection.tsx`。
  - `internal/schema/{schema.go,migrations.go,migrations_test.go}`：移除 `ColWebhooks`/`ColWebhookDeliveries` 集合定义与创建，在 `EnsureSchema` 接入迁移 v8（自动转换存量记录并 `DROP TABLE`），修复旧表无 `created` 排序列时的兼容问题。
  - `internal/service/{service.go,lifecycle.go,maintenance.go,planb_test.go}` & `internal/api/{management_app_api.go,planb_test.go}`：彻底移除旧 Webhook 队列/Worker、`/tools/{slug}/webhooks` 5 条 REST 路由，并新增 404 回归测试。
  - `web/src/{api.ts,types.ts,components/AppAPIPanel.tsx,components/app-api/useAppAPIPanelController.ts,components/connections/*}`：移除旧 Webhook 状态与接口，在 `ConnectionFormModal` 支持 `generic_webhook` 的 `payload_mode` (`rendered` | `raw_event`) 与 `hmac_secret`。
  - `cli/src/{api.mjs,help.mjs,commands/integrations.mjs,commands/workspaces.mjs}`、`cli/test/cli.test.mjs`、`cli/README.md`、`skills/toolbay/references/api-mcp-webhooks.md`：移除 `toolbay webhook` 命令与客户端方法，为 `toolbay conn add` 新增 `--hmac-secret` 与 `--payload-mode`，同步更新测试与 Skill 文档。
- **验证结果**：
  - `./scripts/sync-cli.sh` & `./scripts/extract-release-notes.sh --check` 通过
  - `(cd web && npx tsc -b && npm run build)` 通过（`AppAPIPanel` 体积由 38.45 kB 降至 22.01 kB）
  - `(cd cli && npm test)` **43 / 43** 全绿
  - `go vet ./...` 与 `CGO_ENABLED=1 go test -race -count=1 ./...` **17 / 17** 包全绿
- **下一步（Round 3）**：进入 **V2.2-A**，实施 `Workspace` 配额迁入 `tb_workspaces`、`tb_tools.workspace_id` 非空强约束与 `created_by` 字段、以及 `tb_user_profiles.is_platform_admin` 统一平台管理员标识迁移。
