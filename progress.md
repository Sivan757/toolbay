# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 11
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [x] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）（`de6330b`、`c33dd53`）
- [x] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询（`9a03437`、`11d81c5`）
- [x] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）（`8e6533d`、`f305013`）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁
  - [x] **V2.6-A**：移除 `/skill/toolbay/*` 单数路径别名、移除重复的 `publish` 权限名（统一 `deploy` 且显式隔离 `delete`）、统一查询参数为 `workspace_id`、移除旧 `/api/apps/*` 重复路由组（统一 `/api/v2/apps/{slug}/*`），全栈通过构建与测试。
  - [ ] **V2.6-B**：输出平台控制面完整 `openapi.v2.json` 规范，新增零依赖代码生成脚本产出 `web/src/api.gen.ts` 与 `cli/src/api.gen.mjs`，接入 CI `git diff --exit-code` 契约门禁，并完成全栈终验与双端口实机冒烟测试。

## 轮次变更日志

### Round 1–10 — V2.1 至 V2.5 全部完成（`d756b28` .. `f305013`）

### Round 11 — V2.6-A：彻底清理历史兼容路由、重复权限名与双查询参数别名
- **变更文件**：
  - `internal/api/{management.go,management_app_api.go,management_auth.go,management_tools.go,skills_test.go,planb_test.go}`：移除 `/skill/toolbay/*` 单数别名（新增 404 回归测试）、移除旧 `/api/apps/*` 路由组（统一至 `/api/v2/apps/{slug}/*`）、移除 `workspace` 查询参数别名（统一 `workspace_id`）。
  - `internal/auth/auth.go` & `internal/service/{tokens.go,app_api.go,service_test.go,planb_test.go}`：移除重复 `publish` 权限名，严格要求显式 `delete` 权限，OpenAPI 路径统一生成 `/api/v2/apps/{slug}/actions/{action}`。
  - `web/src/{api.ts,components/AppAPIPanel.tsx,components/app-api/useAppAPIPanelController.ts}`、`cli/src/{api.mjs,commands/integrations.mjs}`、`cli/test/cli.test.mjs`、`skills/toolbay/references/api-mcp-webhooks.md`：全栈对齐规范路径与参数。
- **验证结果**：`sync-cli`、Web build、CLI **`45/45`**、`go vet ./...`、Go **`17/17`** 包 `-race` 全绿。
- **下一步（Round 12）**：实施 **V2.6-B**（最终收官）：输出平台控制面 `openapi.v2.json`（含 `GET /api/v2/openapi.json` 在线端点）、编写零依赖脚本生成 `web/src/api.gen.ts` 与 `cli/src/api.gen.mjs`、接入 `.github/workflows/ci.yml` 契约门禁，并运行全栈门禁与双端口实机冒烟终验。
