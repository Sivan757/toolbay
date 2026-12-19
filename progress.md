# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 6
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [x] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）（`de6330b` + 本轮）
- [ ] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询
  - [ ] **V2.4-A**：重写 `RuntimeDataService` 条件过滤（`where`）、排序（`sort`）与分页（`limit/offset`）编译器，将字段路径安全编译为参数化 SQLite `json_extract(data, '$.field')` 查询，并验证 50,000 行响应时间 `< 15ms`、堆分配 $O(\text{limit})$。
  - [ ] **V2.4-B**：新增统一 `/api/v2/apps/{slug}/tables/{table}`、`/kv/{key}`、`/actions/{action}` 路由与统一 `Actor + TableACL` 鉴权中间件，退役旧 `/api/toolbay/tools/{slug}/data/*` 路由，同步更新 SDK、Web 前端与 CLI。
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1–2 — V2.1：物理移除 `tb_webhooks` 双轨推送子系统（`d756b28`、`72ed84b`）
### Round 3–4 — V2.2：Workspace 唯一容器与统一用户身份（`b1d9f6f`、`618d383`）
### Round 5 — V2.3-A：10 张子表不可变 `tool_id` 外键、`tb_slug_redirects` 与迁移 v10（`de6330b`）

### Round 6 — V2.3-B：解锁修改微应用 `slug`、单跳 301 重定向与全栈同步
- **变更文件**：
  - `internal/service/rename.go`：实现 `RenameToolSlug`（同步更新全部 10 张子表、API Token `allowed_slugs`/`allowed_tool_ids`、写入 `tb_slug_redirects` 并防抢注）与 `ResolveSlugRedirect`。
  - `internal/service/{tools.go,data.go,feedback.go,blobs.go,analytics.go,tokens.go,lifecycle.go}`：所有子表写入均同步填充 `tool_id`；`CreateAPITokenWithWorkspace` 落库 `allowed_tool_ids`、`ValidateAPIToken` 动态按 `tool_id` 解析当前 slug；`DeleteTool` 补齐按 `tool_id` 级联删除与 `tb_slug_redirects` 清理。
  - `internal/api/{sandbox_render.go,management_tools.go,slug_rename_test.go}`：沙箱命中旧 slug 时自动返回 `301 Moved Permanently`（支持路径与泛域名且多跳归一为单跳）；新增 `POST /api/toolbay/tools/{slug}/rename` 与全链路端到端测试。
  - `web/src/{api.ts,components/ToolSettingsPanel.tsx,components/settings/useToolSettingsPanelController.ts}`、`cli/src/{api.mjs,commands/settings.mjs,help.mjs}`、`cli/test/cli.test.mjs`：前端应用设置页支持在线改 Slug，CLI 新增 `toolbay rename <old-slug> <new-slug>`。
- **验证结果**：`sync-cli`、Web `tsc -b && vite build`、CLI **`45/45`**、`go vet ./...`、Go **`17/17`** 包 `-race` 全绿。
- **下一步（Round 7）**：进入 **V2.4-A**，重写 `RuntimeDataService` 的 `QueryRows` 为参数化 SQLite `json_extract(data, '$.field')` 下推查询（含安全字段路径校验与 `LIMIT/OFFSET` 数据库层分页），并编写 50,000 行基准性能验证测试。
