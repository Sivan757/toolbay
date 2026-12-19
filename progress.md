# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 9
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [x] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）（`de6330b`、`c33dd53`）
- [x] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询（`9a03437`、`11d81c5`）
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
  - [x] **V2.5-A**：新增 `GET /api/v2/tools/{slug}/versions/{version}/files`、`GET .../file?path=`、`POST .../files` 在线热改发版后端能力（支持单 HTML 与多文件 ZIP，直接走安全扫描与 CAS 生成不可变 `v{N+1}` 并可一键回滚）。
  - [ ] **V2.5-B**：在 `ToolWorkspace` 的「预览与版本」支柱中实现按需懒加载的 `LiveSplitSourceEditor` 分屏模式（左侧文件树 + 代码编辑器，右侧实时沙箱预览，`⌘S` 直接发布新版本并即时刷新）。
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1–8 — V2.1 至 V2.4 全部完成（`d756b28` .. `11d81c5`）

### Round 9 — V2.5-A：CAS 版本源码文件树读取与在线热改发版后端接口
- **变更文件**：
  - `internal/service/source_editor.go`：实现 `ListVersionFiles`、`ReadVersionFile`（防路径穿越、UTF-8 与 2MiB 限制校验）、`HotEditVersion`（从基线版本 CAS manifest 合并修改/新增/删除文件，单 HTML 或内存打包 ZIP 复用完整 `Publish` 流水线生成 `v{N+1}`）。
  - `internal/api/{management.go,management_tools.go}`：挂载 `/api/v2/tools/{slug}/versions/{version}/{files,file}` 3 条接口。
  - `internal/api/source_editor_test.go`：新增全链路端到端测试（权限隔离、防路径穿越、单文件升级多文件、沙箱即时生效与一键回滚）。
- **验证结果**：`go vet ./...` 零警告，`internal/service` 全量 `-race` 测试与 `TestV2SourceEditorListReadHotEditAndSandboxRefresh` 全绿。
- **下一步（Round 10）**：实施 **V2.5-B**，新增前端 `web/src/components/workspace/LiveSplitSourceEditor.tsx`（`React.lazy` 独立分包，不增加首屏体积）并接入 `ToolWorkspace`「预览与版本」支柱，支持分屏代码编辑、文件树切换、`⌘S` 热改发版与右侧沙箱即时刷新。
