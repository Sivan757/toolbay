# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 4
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f` + 本轮）
- [ ] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）
  - [ ] **V2.3-A**：新增 `tb_slug_redirects` 集合与迁移 v10（为 10 张子表补齐不可变 `tool_id` 复合索引并从现有 `tool_slug` 回填 `tool_id`，API Token 增加 `allowed_tool_ids`）。
  - [ ] **V2.3-B**：读写层全面改用 `tool_id` 查询、开放修改微应用 `slug`（含 301 重定向与旧链接跳转）并同步前端设置页与 CLI。
- [ ] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1 — V2.1-A：`generic_webhook` 扩展与旧 Webhook 迁移逻辑（`d756b28`）
- **验证结果**：`go vet ./...`、`go test -race -count=1 ./internal/notify/... ./internal/schema/...` 全绿。

### Round 2 — V2.1-B：物理移除旧版 `tb_webhooks` 全栈双轨子系统（`72ed84b`）
- **验证结果**：净删 `2,016` 行；`sync-cli`、Web build、CLI `43/43`、`go vet`、Go `17/17` 包 `-race` 全绿。

### Round 3 — V2.2-A：Workspace 单轨模型、配额迁移 v9 与标准平台管理员引导（`b1d9f6f`）
- **验证结果**：`go vet ./...`、Go `17/17` 包 `-race` 全绿。

### Round 4 — V2.2-B：废除 `_superusers` 业务双身份与 `owner_id` 平行鉴权，暴露空间配额接口并同步 Web/CLI
- **变更文件**：
  - `internal/auth/{auth.go,doc.go,actor_test.go,auth_test.go}`：废除 `_superusers` 登录/JWT 校验路径与 `SuperuserIDPrefix`/`IsSuperuser`/`HasUserProfile` 双身份接口；`enrichActorFromProfile` 以 `is_platform_admin` 为准；新增 `TestV2SuperuserRejectedAndStandardAdminUserWorks` 验证 `_superusers` JWT 被拒、标准 `users` 管理员正常登录。
  - `internal/service/{workspaces.go,tools_query.go,analytics.go,tokens.go,quota.go}`：移除 `CanViewTool`/`CanManageTool`/`CanDeleteTool`/`ListTools`/`GetConsoleOverview` 中全部 `owner_id` 双轨鉴权分支，空间成员角色与平台管理员成为唯一 RBAC 依据。
  - `internal/api/{management_admin.go,management_auth.go}`：新增 `PATCH /api/toolbay/admin/workspaces/{id}/quota` 空间配额接口。
  - `web/src/{types.ts,api.ts}`、`cli/src/{api.mjs,commands/workspaces.mjs,help.mjs}`、`cli/test/cli.test.mjs`：同步空间配额类型、前端 API 与 `toolbay ws quota` 命令及测试。
- **验证结果**：`sync-cli`、Web `tsc -b && vite build`、CLI **`44/44`**、`go vet ./...`、Go **`17/17`** 包 `-race` 全绿。
- **下一步（Round 5）**：进入 **V2.3-A**，为全库 10 张子表补齐不可变 `tool_id` 字段与复合索引（迁移 v10 + 数据回填），并新建 `tb_slug_redirects` 集合。
