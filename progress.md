# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 7
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [x] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）（`de6330b`、`c33dd53`）
- [ ] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询
  - [x] **V2.4-A**：重写 `RuntimeDataService.QueryRows` 与 `ListTables` 为参数化 SQLite `json_extract(data, '$.field')` 与 `GROUP BY` 下推查询；50,000 行测试实测耗时 **`0.28ms`**（< 15ms）、Go 堆分配 **`41 KB`**（常数级 $O(\text{limit})$）。
  - [ ] **V2.4-B**：合并管理面与沙箱面数据路由至统一 `/api/v2/apps/{slug}/tables/{table}`、`/kv/{key}`、`/actions/{action}` + 统一 `Actor + TableACL` 鉴权，退役旧 `/api/toolbay/tools/{slug}/data/*` 路由，并同步 SDK、Web 前端与 CLI。
- [ ] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁

## 轮次变更日志

### Round 1–2 — V2.1：物理移除 `tb_webhooks` 双轨推送子系统（`d756b28`、`72ed84b`）
### Round 3–4 — V2.2：Workspace 唯一容器与统一用户身份（`b1d9f6f`、`618d383`）
### Round 5–6 — V2.3：10 张子表不可变 `tool_id` 外键、改 Slug 与单跳 301 重定向（`de6330b`、`c33dd53`）

### Round 7 — V2.4-A：SQLite `json_extract` 查询编译器与 5 万行性能验证
- **变更文件**：
  - `internal/service/row_query_sql.go`：实现 `compileRowQuery` / `compileRowSort` / `queryRowsSQL`，采用严格白名单校验字段路径并编译为参数化 SQLite `json_extract(data, '$.field')`、`json_type`、`ORDER BY`（支持 `[-]data.<field>`）及 `LIMIT/OFFSET` 数据库层分页，彻底告别 Go 内存全表反序列化扫描。
  - `internal/service/data.go`：`QueryRows` 切至 `queryRowsSQL`；`ListTables` 升级为 SQL `GROUP BY table_name` 聚合查询。
  - `internal/service/row_query_sql_test.go`：新增类型语义/防注入安全测试与 50,000 行实测性能及 $O(\text{limit})$ 堆内存测试（实测 **`284µs`**、**`42,376 bytes`** 堆分配）。
- **验证结果**：`go vet ./...` 零警告，`CGO_ENABLED=1 go test -race -count=1 ./...` **17 / 17** 包全绿。
- **下一步（Round 8）**：实施 **V2.4-B**，将管理面数据路由与动作路由收敛至 `/api/v2/apps/{slug}/tables/{table}`、`/kv/{key}`、`/actions/{action}`（退役 `/api/toolbay/tools/{slug}/data/*`），并在沙箱侧挂载同一套 `/api/v2/apps/{slug}/*` 处理器与更新 `sdk.js`、Web `api.ts` 和 CLI。
