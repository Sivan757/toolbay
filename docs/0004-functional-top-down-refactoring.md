# ADR-0004：从界面功能自顶向下的产品与系统功能性重构

- **状态**：已实施并验收（`F1`–`F5`，构建于 `ADR-0003` 认知减负基线之上）
- **基线提交**：`86d687a`（`ADR-0003` 完成态，相对 `v0.11.1` `14fb345` 前进 14 个原子提交）
- **核心目标**：以用户与 AI Agent 的真实使用动线为唯一标尺，自顶向下打通「全局空间上下文 → 广场发现与复刻 → 空间级控制平面 → 单应用五维工作台 → 全键盘快捷导航」，消除前后端功能断层、重复请求与双轨心智冲突。

## 1. 第一性原理功能拆解：兔贝 ToolBay 的四层核心任务模型

抛开历史表结构与旧组件划分，从用户与 AI Agent 使用 兔贝 ToolBay 的第一性原理出发，整个系统的界面与后端能力收敛为四个自顶向下的职责层：

| 层级 | 用户核心意图 | 顶层路由入口 | 后端领域支撑 |
| :--- | :--- | :--- | :--- |
| **L0 全局上下文与快捷调度** | 我当前在哪个空间工作？如何 1 秒直达任意工具、空间或配置？ | 顶部唯一 `WorkspaceSwitcher`、`⌘K` 全局命令中心、任意页面拖拽 `.html/.zip` 发布 | `/api/toolbay/auth/me`、`/api/toolbay/workspaces` |
| **L1 发现、体验与复刻层** | 浏览公开或当前空间有哪些好用的微应用，一键试用或复刻源码二次创作 | `/`（广场三态：`全部广场` / `当前空间` / `我管理的`）、`RemixModal` | `ListToolsWithWorkspace`、`POST /tools/{slug}/remix` |
| **L2 空间与身份控制平面** | 统一管理当前工作空间的流量健康度、待办反馈、自动化凭证、通知通道与成员权限 | `/console`、`tokens`、`connections`、`workspace_settings`、`admin` | `GetConsoleOverviewWithWorkspace`、`/api/toolbay/tokens`、`/connections` |
| **L3 单应用五维工作台** | 围绕单个微应用完成「预览发版、在线数据、流量反馈、AI 接口与推送、安全生命周期」闭环 | `/apps/:slug/{preview,versions,data,analytics,feedback,api,notifications,settings}` | `CatalogService`、`RuntimeDataService`、`OpsWebhookService`、`notify.Service` |

## 2. 自顶向下审查暴露的四大功能断层与根因

在 `ADR-0003` 完成代码结构解耦后，站在界面功能自顶向下审视，原系统仍存在 4 处典型的「底层能力已备齐，但顶层交互断路或割裂」问题：

1. **全局工作空间上下文断裂与团队空间盲区**
   - `StudioHeader` 与 `CreatorConsoleView` 上下紧挨着渲染了**两个** `WorkspaceSwitcher`；但在顶部切换空间后，广场视图毫无变化，工作台顶部的 4 张 KPI 卡片与右侧反馈收件箱也完全不变。
   - 根因在于后端 `GET /api/toolbay/console/overview` 不接受 `workspace` 参数，且对普通登录用户硬编码了 `owner_id = {:uid}` 过滤，导致团队空间（Team Workspace）中的 `admin` 与 `developer` 成员在工作台总览看不到队友创建的应用、流量汇总与用户反馈；前端被迫再发第二次 `listTools('all', activeWorkspace.id)` 去拼凑列表，造成列表与 KPI 数字不一致。
2. **API 令牌与设备授权错位，且前端丢失空间级隔离参数**
   - 后端 `POST /api/toolbay/tokens` 与 `tb_api_tokens` 早已原生支持 `workspace_id`、`allowed_slugs` 与细粒度权限范围，但前端 `api.createToken` 漏传了 `workspace_id`。
   - 整个令牌签发与设备吊销表单被塞在面向访客的 `/mcp-guide`（`AI 接入`）文档折叠抽屉中，既冲淡了「一句话让 Agent 接入」的纯粹引导，又让开发者在工作台里找不到凭证管理入口。
3. **单应用工作台（`ToolWorkspace`）8 平铺标签过载、双重统计请求与双轨 Webhook 冲突**
   - 单个微应用顶栏平铺了 8 个同级按钮（`预览 / 分析 / 反馈 / 数据 / 接口与自动化 / 通知 / 版本 / 设置`），超出工作记忆分组阈值。
   - 切换到「分析」标签时，`ToolAnalyticsPanel` 请求一次 `getToolAnalytics(slug, d)` 并渲染一个 `7天/30天` 切换器，外层 `useToolWorkspaceController` 又并发请求第二次 `getToolAnalytics` 并渲染第二个 `7天/30天` 切换器用于「事件属性维度拆解」。
   - 「接口与自动化」底部常驻展开旧版 `tb_webhooks`（原始 HMAC Webhook 表单），与「通知」面板中的新版可复用通道规则（`tb_notify_rules`，支持飞书卡片、Cron 定时与空间共享通道）形成左右互搏。
4. **广场复刻闭环缺失、发布属性断档与 `⌘K` 半成品化**
   - 系统实现了完整的 `RemixModal` 与后端复刻接口，但广场卡片上既无「可复刻」标识也无「复刻」按钮；且 `PublishInput` 未接入 `allow_remix`，创作者在首次发布或更新版本时无法直接开启复刻。
   - `CommandPalette`（`⌘K`）不支持键盘上下键与回车直达，将 `isLoggedIn` 误传为 `isAdmin`，且无法切换工作空间或跳入工作台子模块。

## 3. 可行性边界判定（自动落地范围 vs 保留给人工决策的破坏性边界）

按照第一性原理核查代码与线上兼容性约束后，所有功能重构划分为两类：

- **可 100% 无损落地的功能重构（本次 `F1`–`F5` 全部完成）**：
  在保持全部既有 REST API、SDK、CLI 命令、8 个 `/apps/:slug/:tab` 深链路由及存量 SQLite 数据 100% 向后兼容的前提下，打通空间上下文、凭证控制平面、五维应用工作台、单次统计请求、双轨推送引导收敛、广场复刻闭环与全键盘 `⌘K` 命令中心。
- **识别出但不越权执行的破坏性边界（交由项目Owner决策）**：
  物理下线旧版 `tb_webhooks` 表与 `/api/toolbay/tools/{slug}/webhooks` 接口、并将其存量订阅迁移合并至 `tb_connections` + `tb_notify_rules`。因两套系统的外部载荷契约不同（旧版发送带 `X-ToolBay-Signature` 的原始事件信封，新版按 `generic_webhook` / 飞书卡片模板渲染），强行在重构中合并数据库表会破坏外部已接入系统的验签逻辑。因此本次在界面层通过默认折叠与一键跳转完成心智收敛，将物理退场留待大版本迁移窗口决策。

## 4. 五个原子提交（`F1`–`F5`）实施清单

### F1：工作空间上下文全局贯通与团队空间可见性修复
- **后端（`internal/service/analytics.go`、`internal/api/management_tools.go`）**：新增 `GetConsoleOverviewWithWorkspace(actor, days, workspaceRef)`，支持 `?workspace=<id|slug>` 精确聚合单个空间的 KPI、应用列表与最近反馈；未指定空间时自动联合查询 `listMemberWorkspaceIDs(actor.ID)`，消除团队空间协作者的总览盲区，并新增 `TestConsoleOverviewRespectsTeamWorkspaceAndFilter` 回归测试。
- **前端（`useStudioSession.ts`、`CreatorConsoleView.tsx`、`useCreatorConsoleViewController.ts`）**：移除工作台头部重复的第二个 `WorkspaceSwitcher`（保留轻量空间身份胶囊并联动顶部唯一切换器），消除工作台双请求拼凑逻辑，将反馈收件箱严格过滤为 `status === 'open'`，并在 `useStudioSession` 中扩展 `'all' | 'workspace' | 'mine'` 三态空间响应。

### F2：凭证与令牌控制平面归位（`/console/tokens`）与 `AI 接入` 聚焦
- **新增 `TokensPanel.tsx` 与 `/console/tokens` 路由**：补齐前端 `api.createToken` 的 `workspaceId` 与多应用 `allowedSlugs` 支持，提供「当前空间 CI 发布」「MCP 数据读写」「全权限令牌」三组一键预设，支持复制明文令牌或 `TOOLBAY_SERVER` / `TOOLBAY_TOKEN` 环境变量片段，并联动 `StudioHeader` 用户菜单。
- **`MCPView.tsx` 减负聚焦**：从 425 行精简至 204 行，专注「一句话 Agent 指令 + CLI OAuth2 授权命令 + `SKILL.md` 全文预览」，底部以状态卡片一键引导至 `/console/tokens`。

### F3：单应用工作台（`ToolWorkspace`）五维功能收敛与统计/推送整合
- **顶栏 8 标签收敛为 5 大功能支柱**：`预览与版本`（`preview` | `versions`）、`数据与存储`（`data`）、`运营与反馈`（`analytics` | `feedback`）、`接口与自动化`（`api` | `notifications`）、`应用设置`（`settings`）。复合支柱下设情境二级切换条，8 个 `/apps/:slug/:tab` URL 深链 100% 保持兼容。
- **消除双重 Analytics 请求**：将自定义埋点事件属性 `group_by` 拆解并入 `ToolAnalyticsPanel.tsx`，共享单一时间窗口切换器，移除 `useToolWorkspaceController.ts` 中的重复请求状态。
- **双轨推送界面收敛**：在 `AppWebhooksSection.tsx` 明确界定「底层 HMAC 原始事件直连」与「飞书卡片/定时推送」的边界，提供一键跳转至「消息推送与定时任务」按钮，并在无存量旧版 Webhook 时默认收起表单。

### F4：广场发现与复刻闭环、发布连续性及全键盘 `⌘K` 命令中心
- **发布连续性（`internal/service/tools.go`、`PublishSheet.tsx`）**：为 `PublishInput` 与 `/api/toolbay/tools/publish`（Multipart 与 JSON）补齐 `allow_remix` 字段并保持版本更新时的属性继承；`PublishSheet` 更新版本时直观展示 `v当前 → v下一版` 徽标并保留简介与开放复刻开关。
- **广场复刻闭环（`GalleryView.tsx`、`App.tsx`）**：广场支持「全部广场 / 当前空间 / 我管理的」三态切换；开放复刻卡片展示 `可复刻` 徽标与 `复刻` 按钮（未登录点击自动衔接登录并在登录成功后自动弹出该应用的 `RemixModal`）；卡片管理入口统一直达 `preview` 主工作台。
- **全键盘 `⌘K` 命令中心（`CommandPalette.tsx`）**：支持 `↑` / `↓` / `Enter` 全键盘导航与自动滚动，覆盖工作台五大模块直达、工作空间快速切换以及微应用「预览 / 数据 / 设置」一键直达，并修正 `isLoggedIn` 与 `isAdmin` 权限边界。

### F5：架构文档沉淀与全链路验收
- 沉淀本架构决策文档 `docs/0004-functional-top-down-refactoring.md`，保持全仓所有 `.tsx` 组件严格小于 600 行、所有 Go 子服务方法数小于 45 个，并通过前端构建、CLI 43 项测试、`go vet`、17 个 Go 包 `-race` 竞态测试与双端口实机 HTTP 冒烟测试。
