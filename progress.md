# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **状态**：✅ **已全部达成目标并完成全栈与双端口实机终验（Round 12 / 12）**
- **当前阻塞**：无

## 阶段总览（6/6 全部完成）

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [x] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）（`de6330b`、`c33dd53`）
- [x] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询（`9a03437`、`11d81c5`）
- [x] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）（`8e6533d`、`f305013`）
- [x] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁（`3d61da3` + 本轮）

## 轮次变更日志

### Round 1–2 — V2.1：物理移除 `tb_webhooks` 双轨推送子系统（`d756b28`、`72ed84b`）
- `GenericWebhookAdapter` 支持 `hmac_secret` + `payload_mode: "raw_event" | "rendered"`（字节级兼容旧版签名）；迁移 v8 自动迁移存量记录并物理 `DROP TABLE`；全栈净删 `2,016` 行冗余代码。

### Round 3–4 — V2.2：Workspace 唯一容器与统一用户身份（`b1d9f6f`、`618d383`）
- 迁移 v9 将配额迁入 `tb_workspaces`、强制 `tb_tools.workspace_id Required=true`、新增 `created_by` 与 `is_platform_admin` 标准管理员引导；废除 `_superusers` 业务双身份与 `owner_id` 平行鉴权分支；新增 `PATCH /api/toolbay/admin/workspaces/{id}/quota` 与 `toolbay ws quota`。

### Round 5–6 — V2.3：10 张子表不可变 `tool_id` 外键、改 Slug 与单跳 301 重定向（`de6330b`、`c33dd53`）
- 迁移 v10 为全部 10 张子表补齐 `tool_id` 复合索引、为 `tb_api_tokens` 补齐 `allowed_tool_ids`、新建 `tb_slug_redirects`；实现 `RenameToolSlug`、沙箱单跳 301 重定向、前端设置页改 Slug 与 `toolbay rename`。

### Round 7–8 — V2.4：SQLite `json_extract` 查询下推与 `/api/v2/apps/{slug}/*` 路由统一（`9a03437`、`11d81c5`）
- 50,000 行测试数据带条件分页查询实测 **`284 µs`（`0.28ms`）**、堆分配 **`42 KB`**（$O(\text{limit})$）；统一管理面与沙箱面数据及动作端点至 `/api/v2/apps/{slug}/*` 并退役旧 `/api/toolbay/tools/{slug}/data/*`。

### Round 9–10 — V2.5：CAS 在线源码检视与分屏热改发版 Live Split Studio（`8e6533d`、`f305013`）
- 新增 `/api/v2/tools/{slug}/versions/{version}/{files,file}` 后端接口与 `React.lazy` 独立分包（`8.75 kB` / gzip `3.31 kB`）分屏编辑器 `LiveSplitSourceEditor`，支持 `⌘S` 直接发布 `v{N+1}` 并即时刷新右侧沙箱。

### Round 11–12 — V2.6：清理历史别名与 OpenAPI 3.1 契约自动代码生成（`3d61da3` + 本轮）
- 清理 `/skill/toolbay/*` 单数别名、重复 `publish` 权限名、双 `workspace` 查询参数与旧 `/api/apps/*` 路由组。
- 新增 `internal/api/openapi_v2.go`、`cmd/gen-openapi/main.go`（输出 40 个操作的 `openapi.v2.json` 并暴露 `GET /api/v2/openapi.json`）、零依赖生成脚本 `scripts/gen-api-clients.mjs`（产出 `web/src/api.gen.ts` 与 `cli/src/api.gen.mjs`）以及 `.github/workflows/ci.yml` `git diff --exit-code` 契约一致性门禁。
- **终验结果**：
  - `./scripts/sync-cli.sh` & `./scripts/extract-release-notes.sh --check`：通过
  - `(cd web && npx tsc -b && npm run build)`：通过（全仓 `.tsx` 均 `< 600` 行）
  - `(cd cli && npm test)`：**`46 / 46`** 全绿
  - `go vet ./...` & `CGO_ENABLED=1 go test -race -count=1 ./...`：**`17 / 17`** 测试包全绿
  - 双端口（`:16180` / `:16181`）实机端到端冒烟：OpenAPI 3.1、标准管理员登录、v2 数据与 `json_extract` 查询、CAS 在线热改、改 Slug 后数据保留与沙箱 `301` 跳转、以及已退役旧路由返回 `404` 全部通过。
