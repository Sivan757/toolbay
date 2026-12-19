# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 8
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [x] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）（`de6330b`、`c33dd53`）
- [x] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询（`9a03437` + 本轮）
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
  - [ ] **V2.5-A**：新增 `GET /api/v2/tools/{slug}/versions/{version}/files`、文件内容读取与热改提交发版接口（直接按需读取 CAS 源码并生成 `v{N+1}`）。
  - [ ] **V2.5-B**：在 `ToolWorkspace` 的「预览与版本」支柱中实现按需懒加载的「在线源码编辑」分屏模式（左侧代码编辑器 + 右侧实时沙箱预览，`⌘S` 直接发版并即时刷新）。
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1–2 — V2.1：物理移除 `tb_webhooks` 双轨推送子系统（`d756b28`、`72ed84b`）
### Round 3–4 — V2.2：Workspace 唯一容器与统一用户身份（`b1d9f6f`、`618d383`）
### Round 5–6 — V2.3：10 张子表不可变 `tool_id` 外键、改 Slug 与单跳 301 重定向（`de6330b`、`c33dd53`）
### Round 7 — V2.4-A：SQLite `json_extract` 查询编译器与 5 万行性能验证（`9a03437`）

### Round 8 — V2.4-B：统一 `/api/v2/apps/{slug}/*` 数据与动作路由，全栈同步
- **变更文件**：
  - `internal/api/{management.go,management_data.go,management_app_api.go}`：挂载统一 `/api/v2/apps/{slug}/{summary,tables,export,kv,openapi.json,actions}` 路由，正式退役旧 `/api/toolbay/tools/{slug}/data/*`（返回 `404`）。
  - `internal/api/{sandbox.go,sandbox_data.go,sandbox_render.go,sdk.js,pwa_sw.js}`：沙箱挂载 `/api/v2/apps/` 并与 `sdk.js`、`sandbox_render.go`、`pwa_sw.js`、`robots.txt` 全量同步（保留 `/_data/` 兼容已有已缓存页面）。
  - `web/src/api.ts`、`cli/src/api.mjs`、`cli/test/cli.test.mjs`、`skills/toolbay/references/api-mcp-webhooks.md`、`internal/api/{planb_test.go,sandbox_test.go}`：全部切换至 `/api/v2/apps/{slug}/*` 并锁定旧路由 404 回归测试。
- **验证结果**：`sync-cli`、Web `tsc -b && vite build`、CLI **`45/45`**、`go vet ./...`、Go **`17/17`** 包 `-race` 全绿。
- **下一步（Round 9）**：进入 **Phase V2-C / V2.5-A**，新增 CAS 版本源码文件树列出、单文件读取与在线热改保存发版（`v{N+1}`）后端接口及单元测试。
