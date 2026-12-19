# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 5
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [ ] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）
  - [x] **V2.3-A**：新增 `tb_slug_redirects` 集合、全库 10 张子表补齐不可变 `tool_id` 外键与复合索引、`tb_api_tokens` 新增 `allowed_tool_ids`，实现迁移 v10（`MigrateToolIDForeignKeys`）全量回填并验证通过。
  - [ ] **V2.3-B**：服务层读写与级联删除统一使用 `tool_id`，开放修改微应用 `slug`（写入 `tb_slug_redirects`），沙箱旧直链自动返回 `301 Moved Permanently` 跳转至新规范 URL，并同步前端「应用设置」与 CLI。
- [ ] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1–2 — V2.1：物理移除 `tb_webhooks` 双轨推送子系统（`d756b28`、`72ed84b`）
- **验证结果**：净删 `2,016` 行；全栈构建与测试通过。

### Round 3–4 — V2.2：Workspace 唯一容器与统一用户身份（`b1d9f6f`、`618d383`）
- **验证结果**：废除 `_superusers` 双身份与 `owner_id` 平行鉴权；全栈构建与测试通过（CLI `44/44`，Go `17/17` `-race`）。

### Round 5 — V2.3-A：10 张子表不可变 `tool_id` 外键、`tb_slug_redirects` 与迁移 v10
- **变更文件**：
  - `internal/schema/schema.go`：新增 `ColSlugRedirects = "tb_slug_redirects"`；为 `tb_versions`、`tb_kv`、`tb_rows`、`tb_feedback`、`tb_analytics_daily`、`tb_analytics_visitors`、`tb_analytics_props_daily`、`tb_blob_packages`、`tb_blob_releases` 补齐 `tool_id` 外键与复合索引；为 `tb_api_tokens` 新增 `allowed_tool_ids`。
  - `internal/schema/migrations.go` & `migrations_test.go`：新增 `MigrationVersionToolIDForeignKeys = 10`（`MigrateToolIDForeignKeys`）批量回填全部子表 `tool_id` 及 `tb_api_tokens.allowed_tool_ids`，并新增 `TestV2ToolIDForeignKeysMigrationBackfillsAllChildTablesAndTokens`。
- **验证结果**：`go vet ./...` 零警告，`CGO_ENABLED=1 go test -race -count=1 ./...` **17 / 17** 包全绿。
- **下一步（Round 6）**：实施 **V2.3-B**，将服务层子表读写与 Token 校验升级为 `tool_id` 驱动，实现 `RenameToolSlug`（`PATCH /api/toolbay/tools/{slug}` 支持 `slug` 改名 + 写入 `tb_slug_redirects` + 沙箱 `301` 跳转），并同步 Web 设置页与 CLI。
