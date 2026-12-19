# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 3
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [ ] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份
  - [x] **V2.2-A**：`tb_workspaces` 新增 `max_tools`/`max_versions`/`max_blob_bytes` 配额列；`tb_tools` 新增 `created_by` 并强制 `workspace_id Required=true`；`tb_user_profiles` 新增 `is_platform_admin` 并引导标准 `users` 平台管理员；新增版本化迁移 v9 与 `ResolveWorkspaceQuota`/`UpdateWorkspaceQuota` 空间级配额引擎。
  - [ ] **V2.2-B**：在 `internal/auth` 废除 `_superusers` 业务登录与 `superuser:` 双身份语义；移除 `CanViewTool`/`CanManageTool`/`CanDeleteTool`/`ListTools`/`GetConsoleOverview` 中所有 `owner_id` 双轨分支；暴露 `PATCH /api/toolbay/admin/workspaces/{id}/quota` 并同步 Web 与 CLI。
- [ ] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）
- [ ] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1 — V2.1-A：`generic_webhook` 扩展与旧 Webhook 迁移逻辑（`d756b28`）
- **验证结果**：`go vet ./...`、`go test -race -count=1 ./internal/notify/... ./internal/schema/...` 全绿。

### Round 2 — V2.1-B：物理移除旧版 `tb_webhooks` 全栈双轨子系统（`72ed84b`）
- **验证结果**：净删 `2,016` 行；`sync-cli`、Web build、CLI `43/43`、`go vet`、Go `17/17` 包 `-race` 全绿。

### Round 3 — V2.2-A：Workspace 单轨模型、配额迁移 v9 与标准平台管理员引导
- **变更文件**：
  - `internal/schema/{schema_auth_workspaces.go,schema.go,migrations.go,migrations_test.go}`：为 `tb_workspaces` 新增 `max_tools`/`max_versions`/`max_blob_bytes`，为 `tb_tools` 新增 `created_by` 并启用 `workspace_id` 非空强约束，为 `tb_user_profiles` 新增 `is_platform_admin` 并引导标准 `users` 平台管理员；新增迁移 v9（`MigrateWorkspaceSingleTrackAndQuotas`）自动回填个人配额至个人空间、回填工具 `created_by` 与 `workspace_id`。
  - `internal/service/{quota.go,workspaces.go,tools.go,tools_query.go,lifecycle.go,analytics.go,blobs.go}`：新增 `ResolveWorkspaceQuota` 与 `UpdateWorkspaceQuota`，`Publish`/`RemixTool`/`blobs` 均切换为按目标工作空间扣减和校验配额，`WorkspaceDTO` 输出配额字段，`ToolDTO` 输出 `created_by`。
  - `internal/service/{workspaces_test.go,service_test.go}` & `internal/notify/notify_test.go`：新增 `TestV2WorkspaceSingleTrackMigrationAndAdminBootstrap` 与 `TestWorkspaceQuotaIsolatesTeamFromPersonalQuota` 回归测试。
- **验证结果**：`go vet ./...` 零警告，`CGO_ENABLED=1 go test -race -count=1 ./...` **17 / 17** 包全绿。
- **下一步（Round 4）**：实施 **V2.2-B**，彻底废除 `_superusers` 充当 Studio 业务用户的双身份路径与 `owner_id` 平行鉴权分支，新增工作空间配额管理 REST API，并同步 Web 与 CLI。
