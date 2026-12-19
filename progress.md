# ToolBay v2.0 重构迭代进度（progress.md）

- **当前分支**：`feat/toolbay-v2`（基于 `refactor/adr0003-0004` `e1b4442`）
- **目标**：完成 `toolbay_refactoring_ledger_and_v2_plan.md` 中规划的 `V2.1 – V2.6` 无历史包袱第一性原理重构并全栈通过验证
- **当前轮次**：Round 10
- **当前阻塞**：无

## 阶段总览

- [x] **V2.1**：物理移除 `tb_webhooks` 双轨推送子系统，统一并入 `internal/notify`（`d756b28`、`72ed84b`）
- [x] **V2.2**：确立 `Workspace` 为唯一资源与配额容器，废除 `owner_id` 双轨鉴权与 `_superusers` 业务双身份（`b1d9f6f`、`618d383`）
- [x] **V2.3**：全库 10 张子表外键从可变 `tool_slug` 切换为不可变 `tool_id` + `tb_slug_redirects` 301 重定向（解锁应用改 Slug）（`de6330b`、`c33dd53`）
- [x] **V2.4**：合并管理面与沙箱面数据路由至 `/api/v2/apps/{slug}/*` 并下推 SQLite `json_extract` 索引查询（`9a03437`、`11d81c5`）
- [x] **V2.5**：单应用工作台内置 CAS 在线源码检视与分屏热改发版（Live Split Studio）（`8e6533d` + 本轮）
- [ ] **V2.6**：清理历史兼容路由别名，输出 `openapi.v2.json` 并自动生成 Web 与 CLI 客户端及 CI 契约门禁
  - [ ] **V2.6-A**：清理 `/skill/toolbay/*` 单数路径别名、`publish` 与 `deploy` 重复权限名、`workspace` 与 `workspace_id` 双查询参数等历史兼容分支。
  - [ ] **V2.6-B**：输出平台控制面完整 `openapi.v2.json` 规范，编写零依赖代码生成脚本产出 `web/src/api.gen.ts` 与 `cli/src/api.gen.mjs`，接入 CI `git diff --exit-code` 契约门禁，并完成全栈构建、测试与双端口实机冒烟终验。

## 轮次变更日志

### Round 1–9 — V2.1 至 V2.5-A 全部完成（`d756b28` .. `8e6533d`）

### Round 10 — V2.5-B：懒加载 Live Split Studio 分屏热改编辑器
- **变更文件**：
  - `web/src/components/workspace/LiveSplitSourceEditor.tsx`：实现独立分包分屏编辑器（左侧文件树切换、新建文件、Tab 缩进与 `⌘S` 热改发版，右侧实时沙箱预览，保存后直接发布 `v{N+1}` 并即时刷新）。
  - `web/src/{types.ts,api.ts,components/ToolWorkspace.tsx}`：新增 CAS 源码文件树与热改发版 API 类型/调用，在「预览与版本」支柱二级切换条接入「在线源码热改」按钮与 `React.lazy` 分包加载。
- **验证结果**：`(cd web && npx tsc -b && npm run build)` 通过（`LiveSplitSourceEditor` 独立 chunk 仅 `8.75 kB` / gzip `3.31 kB`，首屏 `index.js` gzip 零膨胀；全仓 `.tsx` 均 `< 600` 行）。
- **下一步（Round 11）**：进入 **V2.6-A**，清理历史兼容路径别名（`/skill/toolbay/*`、`/api/apps/{slug}/*` 等旧别名）、统一 `deploy` 权限名（移除重复 `publish` 别名）、统一 `workspace_id` 查询参数（移除 `workspace` 重复别名）并全栈对齐测试。
