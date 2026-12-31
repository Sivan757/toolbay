# Changelog

All notable changes to **兔贝 ToolBay** are documented in this file in both **English** and **中文**.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [0.14.9] - 2026-12-31

### English

#### Added
- **Per-App Opt-In Microphone Permission (`allow_microphone`)**:
  - Added `allow_microphone` (boolean, default `false`) across schema migration (`v21`), service DTOs/remix, management REST API, OpenAPI 3.1, Studio settings UI, CLI (`--allow-microphone true|false` and `toolbay.json`), and Agent Skills.
  - When enabled, **unlocked live** sandbox responses emit `Permissions-Policy: camera=(), microphone=(self), geolocation=(), payment=(), usb=()`, enabling in-page voice recording/dictation; passcode gates and offline `410` pages continue to deny microphone access (`microphone=()`).
- **Binary `multipart/form-data` Support in `sandboxjs` (`ctx.http` / `ctx.conn`)**:
  - Added `multipart` array encoding (`{ name, value, filename, contentType, dataBase64 }`) for forwarding binary uploads such as OpenAI-compatible audio transcription (`/audio/transcriptions`) through encrypted host connections without exposing secrets.
  - Raised `MaxHostPayloadBytes` from `512 KiB` to `2 MiB` (matching `/_fn` request body limit) and `MaxRequestTimeout` from `15s` to `25s`.

### 中文

#### 新增
- **应用级按需麦克风授权开关（`allow_microphone`）**：
  - 在数据库迁移（`v21`）、服务层（含二创保留）、管理接口、OpenAPI 3.1、控制台设置项、CLI（`--allow-microphone true|false` 与 `toolbay.json`）及 Agent Skill 中同步新增 `allow_microphone`（布尔值，默认 `false`）。
  - 开启后，仅在**已解锁的正常运行页面**放行同源麦克风权限（`microphone=(self)`），支持页面内直接录音与听写；口令验证页与已下线 `410` 页面仍保持禁用（`microphone=()`）。
- **`sandboxjs`（`ctx.http` / `ctx.conn`）支持二进制 `multipart/form-data` 上传**：
  - 新增 `multipart` 数组参数（支持 `{ name, value, filename, contentType, dataBase64 }`），可在不暴露凭证的前提下通过加密连接向语音转写等接口（如 `/audio/transcriptions`）转发录音文件。
  - 将 `MaxHostPayloadBytes` 从 `512 KiB` 提升至 `2 MiB`（与 `/_fn` 请求体上限对齐），将 `MaxRequestTimeout` 从 `15s` 提升至 `25s`。

---

## [0.14.8] - 2026-12-31

### English

#### Fixed
- **Clipped QR Code in Studio `SharePopover`**:
  - Replaced `QRCode.toString(..., { type: 'svg', width: 164 })` + `dangerouslySetInnerHTML` (which overflowed the `96×96px` container and clipped away the right/bottom finder patterns, making the code unscannable) with a crisp `320px` PNG data URL (`QRCode.toDataURL` with `margin: 2` and `errorCorrectionLevel: 'M'`) rendered inside a `112×112px` responsive `<img>` (`h-full w-full object-contain`). This guarantees crisp scannability at any DPR and enables mobile WeChat long-press recognition and desktop right-click saving.
  - Added `Escape` key dismissal, mobile-safe popover width (`w-[min(20rem,calc(100vw-2rem))]`), and accurate passcode hint copy when `hasPasscode` is enabled.

### 中文

#### 修复
- **Studio `SharePopover` 分享二维码裁切无法扫码**：
  - 原实现将 `164×164px` 的 SVG 通过 `dangerouslySetInnerHTML` 直接插入 `96×96px` 的 `overflow-hidden` 容器且未限制尺寸，导致右侧与底部定位角被裁掉无法扫码。现改为 `QRCode.toDataURL` 生成高清 `320px` PNG（`margin: 2`、`errorCorrectionLevel: 'M'`）并以 `<img>` 完整缩放渲染（`112×112px`、`object-contain`），同时支持手机微信长按识别与电脑右键保存。
  - 补充 `Escape` 快捷键关闭、窄屏安全宽度（`w-[min(20rem,calc(100vw-2rem))]`）与口令保护场景提示文案。

---

## [0.14.7] - 2026-12-31

### English

#### Changed
- **Sharing-First Official Homepage Redesign (`home.html` v7, Independent Review 6.20 → 8.90 → 9.30/10)**:
  - Reshaped `internal/seed/demos/home.html` and `internal/seed/seed.go` around ToolBay's core sharing experience: a full-viewport dual-pane hero interactive stage pairing live app previews with one-click sharing, an interactive WeChat-style group card with independent per-scene live friend updates across 3 scenarios, a zero-dependency ISO/IEC 18004 scannable QR code SVG, and a bidirectionally synced passcode lock switch.
  - Refined the downstream layout with a 3-step sharing journey, a 2×2 warm porcelain miniature Bento grid with balanced Chinese word wrapping, jargon-free single-row filter pills on `创意示例` (Tab 2), and a collapsible developer template drawer (`<details id="dev-tpl-drawer">`) on `AI 指南` (Tab 3), preserving zero external URLs, zero security warnings, and strict CSP compliance.

### 中文

#### 优化
- **官方首页「分享」核心体验重塑（`home.html` v7，独立评审 6.20 → 8.90 → 9.30/10）**：
  - 围绕「分享出去，点开就能用」重塑 [home.html](internal/seed/demos/home.html) 与 [seed.go](internal/seed/seed.go)：首屏一屏收全双幕交互舞台，结合微信群卡片与三场景独立好友实时联动、零依赖 ISO/IEC 18004 真可扫二维码 SVG 及双向联动熟人口令锁开关。
  - 优化下方内容节奏与三视图体验：新增三步分享旅程、2×2 暖奶瓷微缩 Bento（零中文劈词断行）、Tab 2「创意示例」零黑话单行胶囊，以及 Tab 3「AI 指南」默认折叠的开发者模板区，同时严格保持 `0` 外部 URL、`0` 安全告警与严格 CSP 兼容。

---

## [0.14.6] - 2026-12-31

### English

#### Changed
- **Official Homepage React Bits AI Micro-Effects & Beginner-First Copy (`home.html` v6)**:
  - Added 6 zero-CDN, `prefers-reduced-motion`-safe React Bits-inspired effects to `internal/seed/demos/home.html` while keeping the exact warm porcelain palette (`#FAF8F5` / `#F3EFE8` / `#171615` / `#2347E5`): ambient warm `Aurora` drift, `BlurText` hero resolve, inline `RotatingText` + `ShinyText` cobalt sheen (`拼单表` / `报名页` / `旅行单` / `小助手`), gliding `SpringTabs` pill thumbs, cursor-tracked `SpotlightCard` glows, and gentle `Magnet` + `<canvas>` `ClickSpark` on primary CTAs.
  - Rewrote copy across all three views for everyday non-technical beginners (`AI 帮你写的 [拼单表]，发个链接就能用。`, `别让好点子停在聊天框里，丢进兔贝直接用。`, `改坏也不怕`, `大家填的，自动成表`, `不用懂代码，会聊天就能做应用。`), preserving zero external URLs, zero security warnings, and all required live links.

### 中文

#### 优化
- **官方首页 React Bits 风格 AI 微动效与小白友好文案（`home.html` v6）**：
  - 在保持暖奶瓷配色（`#FAF8F5` / `#F3EFE8` / `#171615` / `#2347E5`）的前提下，为 [home.html](internal/seed/demos/home.html) 引入 6 项零依赖、严格尊重 `prefers-reduced-motion` 的 React Bits 风格微动效：暖瓷极光 `Aurora`、首屏聚焦 `BlurText`、标题内联流光轮换词 `RotatingText + ShinyText`（`拼单表` / `报名页` / `旅行单` / `小助手`）、滑动胶囊 `SpringTabs`、卡片聚光 `SpotlightCard` 与主按钮 `Magnet + ClickSpark`。
  - 全面打磨面向小白用户的文案（`AI 帮你写的 [拼单表]，发个链接就能用。`、`别让好点子停在聊天框里，丢进兔贝直接用。`、`改坏也不怕`、`大家填的，自动成表`、`不用懂代码，会聊天就能做应用。`），消除单字孤行换行，保持 `0` 外部 URL 与 `0` 安全告警。

---

## [0.14.5] - 2026-12-31

### English

#### Changed
- **Official Homepage Warm Porcelain Alignment & Copy Tightening (`home.html` v5)**:
  - Aligned `internal/seed/demos/home.html` tokens 1:1 with ToolBay's signature warm porcelain palette (`#FAF8F5` canvas, `#F3EFE8` tonal bands/cards, `#FFFFFF` elevated stage, `#E8E4DC` hairlines, `#171615` / `#54514B` / `#6E6A63` warm inks, `#2347E5` cobalt accent) while keeping the Apple-inspired zero-clutter layout and frosted glass topbar.
  - Tightened copy across all 3 views by over 60% (`home` scroll height `3008px → 2624px`, `cases` `2134px → 1479px`, `home` visible text `519` chars, `cases` `344` chars), removing redundant subtitles, duplicated prompt preview boxes, and verbose descriptions.

### 中文

#### 优化
- **官方首页对齐暖奶瓷色系并大幅精简文案（`home.html` v5）**：
  - 将 [home.html](internal/seed/demos/home.html) 主题色 1:1 对齐 ToolBay 全站暖奶瓷色系（`#FAF8F5` 画布、`#F3EFE8` 色带/卡片、`#FFFFFF` 悬浮舞台、`#E8E4DC` 细线、`#171615` / `#54514B` / `#6E6A63` 暖墨、`#2347E5` 钴蓝主色），消除与广场/工作台之间的冷暖色差。
  - 大幅精简全部三视图文案逾 60%（首页总高度 `3008px → 2624px`、创意示例 `2134px → 1479px`，首页可见字数仅 `519` 字、示例页仅 `344` 字），去掉多余副标题、重复提示词预览框与长段落。

---

## [0.14.4] - 2026-12-31

### English

#### Changed
- **Official Homepage Apple-Aesthetic Redesign (`home.html` v4)**:
  - Redesigned `internal/seed/demos/home.html` with a restrained, luminous Apple-inspired design system: pure `#FBFBFD` / `#F5F5F7` tonal bands replacing the dot-grid canvas, ultra-slim frosted glass topbar with precision underline tabs, centered monumental hero above a floating interactive preview stage, open typographic Before/After contrast, monochrome Bento tiles with crisp minimal version-history and data-sheet vignettes, and zero decorative badge/pill clutter.
  - Added **Doubao / Web AI** (`豆包 / 网页 AI`) as the default no-CLI onboarding tab in `AI 指南` alongside `Claude Code`, `Cursor`, `Codex`, `Antigravity`, and CLI setup, simplifying copy across all three views for everyday non-technical audiences.
  - Verified across 3 real-browser `ego-browser` OODA cycles (`1440×900` desktop & `390×844` mobile, zero horizontal overflow, zero `< 13px` text, zero JS errors, `ExternalURLCount == 0`, `SecurityWarningCount == 0`).

### 中文

#### 优化
- **官方首页 Apple 极简美学重构（`home.html` v4）**：
  - 采用克制、轻盈的 Apple 风格视觉语言重塑 [home.html](internal/seed/demos/home.html)：以纯净的 `#FBFBFD` / `#F5F5F7` 全宽明暗色带替代点阵背景，配备超薄毛玻璃顶栏与底部细线导航指示、居中大标题与悬浮交互预览舞台、无框排版式「过去 / 现在」对比、单色图标 Bento 卡片（内嵌极简版本回退与迷你表格微视图），全面去除多余徽标、浮标与装饰胶囊。
  - 在「AI 指南」默认新增零命令行门槛的 **「豆包 / 网页 AI」** 通道，并与 `Claude Code`、`Cursor`、`Codex`、`Antigravity` 及命令行安装并列，面向非技术用户精简全部三视图文案与换行节奏。
  - 经过 3 轮真实浏览器 `ego-browser` OODA 视觉验收（桌面 `1440×900` 与手机 `390×844` 零横向溢出、零 `< 13px` 文字、零运行错误、`ExternalURLCount == 0`、`SecurityWarningCount == 0`）。

---

## [0.14.3] - 2026-12-31

### English

#### Added
- **Official `lab` Showcase `ToolBay.auth` Integration**:
  - Updated the official interactive `lab` demo (`https://lab.app.toolbay.kapukapu.cn/`) with end-to-end `ToolBay.auth` support: topbar login/logout pill, dedicated `01 · ToolBay.auth` playground (One Tap, popup, redirect, anonymous mode, scope/consent retry, state refresh, and logout), task creator attribution with a "Mine only" (`仅看我的`) filter, feedback contact auto-prefill, and real-time `onChange` syncing while maintaining `0` external URLs and `0` scanner warnings.
- **Repeatable Login E2E Suite (`scripts/e2e-lab-auth.mjs`)**:
  - Added a real-browser E2E runner covering 9 user journeys (guest CRUD, One Tap signed-out → popup login, One Tap consent card, scope upgrade & anonymous mode, redirect-mode cancel return, signed-in logout, and desktop `1440×900` / mobile `390×844` layout hygiene).

#### Changed
- **Sandbox Login UX Polish (`OAuthAuthorizeView`, `SandboxAuthorizeCard`, `AuthModal`, `sdk.js`, One Tap)**:
  - Auto-opens `AuthModal` when signed out on `/oauth/sandbox`, adds sandbox-aware login subtitle and CTA, adds explicit `切换账号` / `使用其他账号` actions (`switch_account=1`), displays a top-right toast on redirect-mode return, and clarifies anonymous login feedback (`已使用匿名身份登录`).

#### Fixed
- **Redirect Cancel & Iframe Shadow Clipping**:
  - Fixed redirect-mode authorization cancel returning to Studio `/` instead of the app's `safeReturnURL`.
  - Fixed One Tap card elevation shadow clipping inside the cross-origin iframe by moving the shadow onto `.ot-card`.
- **`lab.html` Rapid-Click Config Race**:
  - Fixed a rapid-click race condition in `saveLabConfig` by optimistically merging state before `ToolBay.kv.set` (with rollback on failure).

### 中文

#### 新增
- **官方 `lab` 体验馆接入 `ToolBay.auth` 账号登录**：
  - 升级官方互动体验馆（`https://lab.app.toolbay.kapukapu.cn/`），完整演示顶栏登录/退出胶囊、专属 `01 · ToolBay.auth` 体验区（一键登录、弹窗登录、跳转登录、匿名模式、重新授权/切换匿名、刷新登录态、退出登录）、任务创建者归属与「仅看我的」筛选、反馈联系方式自动回填及 `onChange` 实时同步，同时保持 `0` 外部 URL 与 `0` 安全告警。
- **可复用真实浏览器 E2E 测试套件（`scripts/e2e-lab-auth.mjs`）**：
  - 覆盖 9 条核心链路（访客增删改查、未登录一键登录 → 弹窗登录、一键登录授权卡、权限升级与匿名模式、跳转登录取消回跳、已登录退出，以及桌面 `1440×900` / 手机 `390×844` 零横向溢出校验）。

#### 优化
- **沙箱登录体验打磨（`OAuthAuthorizeView`、`SandboxAuthorizeCard`、`AuthModal`、`sdk.js`、一键登录卡片）**：
  - 在 `/oauth/sandbox` 未登录时自动弹出登录框，补充沙箱场景副标题与按钮文案，增加「切换账号」/「使用其他账号」（`switch_account=1`），跳转登录回跳后展示右上角提示，并优化匿名登录提示文案（`已使用匿名身份登录`）。

#### 修复
- **跳转取消回跳与跨源阴影裁切**：
  - 修复跳转登录取消授权时误跳回 Studio 首页 `/` 而非原应用 `safeReturnURL` 的问题。
  - 将一键登录卡片阴影移至 `.ot-card` 内部，修复跨源 iframe 边缘裁切阴影的问题。
- **`lab.html` 快速连续点击配置竞态**：
  - 优化 `saveLabConfig`，在调用 `ToolBay.kv.set` 前乐观合并状态并在失败时回滚，避免连点主题色与点赞时互相覆盖。

---

## [0.14.2] - 2026-12-31

### English

#### Added
- **Simplified AI-First Publish Flow & Non-Technical Guide (`PublishSheet`, `MCPView`)**:
  - New app publishing now defaults to **Let AI Build It** (`让 AI 帮我做`) with an idea input, quick-fill templates, and one-click prompt generators for both local AI coding assistants and conversational web/mobile AI (e.g., Doubao).
  - Simplified file upload and paste tabs to remove HTML jargon, surface **Who can view** directly, and move advanced settings (passcode, category, custom URL path, CDN, and admin-only script isolation) into a collapsible **More options** drawer.
  - Reframed `/mcp` UI as **Build with AI** (`用 AI 做应用`) with developer tools, CLI commands, access keys, and raw `SKILL.md` collapsed by default.
- **Lean Progressive `SKILL.md` (`toolbay-cli@0.14.2`)**:
  - Slimmed canonical bootstrap `skills/toolbay/SKILL.md` from 3,437 bytes to ~2 KB (`<= 2,200` byte test guard) by moving the full L0–L4 architecture decision tree and plain-Chinese audience-first UX conventions into `skills/toolbay/references/sdk-and-app.md`.

#### Changed
- **Studio UX Overhaul & Audience-First Information Architecture**:
  - Replaced stacked multi-row toolbars in `ToolWorkspace` with a collapsible 3-tier desktop left sidebar (`应用与数据` / `管理与设置` / collapsible `进阶与开发`, auto-collapsed for non-admin users), compact `48px` headers, and a mobile drawer menu.
  - Rebalanced `CreatorConsoleView` into an adaptive 2-column app grid with search, clickable KPIs, streamlined 4 primary shortcuts (`收集的数据` / `访问统计` / `历史版本` / `应用设置`), and `更多` menu grouping.
  - Unified boolean toggles across Studio to `.tb-switch`, enforced minimum `13px` (`.t-sm`) typography, and removed technical jargon across ordinary-user surfaces (`PV`/`UV`/`KV`/`CSV`/`SHA-256`/`Slug`/internal engine names) while keeping the Admin Panel detailed and categorized for platform administrators.

#### Fixed
- **Modal & Workspace Stability and Mobile Layout Hygiene**:
  - Fixed a React `<StrictMode>` race in `ModalDialog` where queued async `'close'` events could dismiss `PublishSheet` immediately after opening.
  - Fixed a React hook-order crash (`#310`) in `ToolWorkspace` when expanding/auto-opening advanced sidebar groups.
  - Fixed logged-in mobile navigation dead-ends, duplicate mobile header logos, and mobile card-crush layouts; verified zero horizontal overflow across `1440×900` and `390×844`.

### 中文

#### 新增
- **简化 AI 对话优先的发布流程与新手引导（`PublishSheet`、`MCPView`）**：
  - 发布新应用默认进入 **「让 AI 帮我做」** 模式，提供需求输入框与常见模板，一键生成可直接复制给**本地 AI 助手**或**豆包 / 网页版 AI** 的提问话术。
  - 简化「上传文件 / 粘贴内容」界面，移除 HTML 术语，直接露出 **「谁可以看到」**，并将密码保护、分类、封面图、自定义网址及仅管理员可见的脚本隔离项收进可折叠的 **「更多选项」**。
  - 将原 `AI 接入` 界面升级为 **「用 AI 做应用」**，CLI 命令、授权密钥与 `SKILL.md` 原文收进默认折叠的「开发者工具与技能文档（高级）」。
- **`SKILL.md` 渐进式瘦身（`toolbay-cli@0.14.2`）**：
  - 将入口 `skills/toolbay/SKILL.md` 从 3,437 字节精简至约 2 KB（单元测试门禁 `<= 2,200` 字节），完整 L0–L4 架构决策树与面向非技术用户的界面文案规范迁入 `skills/toolbay/references/sdk-and-app.md`。

#### 变更
- **Studio 交互重构与面向受众的信息分层**：
  - 将应用工作台多层顶栏重构为左侧 **三层可折叠导航栏**（`应用与数据` / `管理与设置` / 可折叠的 `进阶与开发`，非管理员默认收起）+ `48px` 单层顶栏 + 移动端抽屉菜单。
  - 创作者控制台升级为自适应双列应用网格，新增搜索与可点击指标卡，卡片高频入口收敛为 `收集的数据 / 访问统计 / 历史版本 / 应用设置` 与 `更多` 分组菜单。
  - 全站布尔开关统一为 `.tb-switch`，最小字号统一 `13px`（`.t-sm`），全面清理普通用户侧技术术语（`PV`/`UV`/`KV`/`CSV`/`SHA-256`/`Slug` 与内部实现词），主打 **「导出 Excel 表格」** 等日常表达；管理员后台完整保留分类细致的运维与监控面板。

#### 修复
- **弹窗、工作台稳定性与移动端布局修复**：
  - 修复 React `<StrictMode>` 下 `ModalDialog` 异步排队 `'close'` 事件导致发布弹窗秒关的问题。
  - 修复 `ToolWorkspace` 新增 `useEffect` 位于条件返回之后引发的 React `#310` 报错。
  - 修复移动端登录后缺少导航入口、重复 Logo 及卡片挤压问题，桌面 `1440×900` 与移动 `390×844` 均保持 `0` 横向溢出。

---

## [0.14.1] - 2026-12-29

### English

#### Added
- **Google One Tap–Style Micro-App Visitor Login (`ToolBay.auth`)**:
  - Added an isolated top-right One Tap iframe prompt (`GET /oauth/sandbox-prompt` with per-request CSP nonce and strict `frame-ancestors`) that only appears when a micro-app invokes auth APIs (`getUser()`, `prompt()`, or `login()`).
  - Enabled silent auto-login for previously authorized apps with a subtle top-right status toast pill (avatar, name, quick logout, and reload hint for legacy apps without `onChange`).
  - Extended `window.ToolBay.auth` with `prompt(opts?)`, `dismissPrompt()`, and `onChange(cb)` (plus `ToolBay.auth.login({ mode: 'onetap' | 'popup' | 'redirect', scopes, prompt })`), and updated `toolbay-cli@0.14.1` `toolbay.d.ts`, help, README, and Agent Skill docs.

#### Fixed
- **COOP Popup Login Breakage (`ToolBay login cancelled`)**:
  - Added server-side short-lived auth handoff transactions (`POST /_data/{slug}/auth/tx`, `POST /_data/{slug}/auth/poll`, `tx_id` in `sandbox-authorize`, `POST /api/toolbay/oauth/sandbox-deny`) backed by a shared `oauth.Store` and `BroadcastChannel('toolbay:sandbox-auth')`.
  - Prevented external OIDC/Feishu `Cross-Origin-Opener-Policy: same-origin` headers from breaking popup completion or triggering premature `popup.closed` cancellations, with automatic same-tab redirect fallback on mobile/WeChat WebViews.
  - Updated Studio Service Worker (`sw.js`) to bypass `/oauth/*` routes (`v5`) and immediately hydrate user state on `OIDCCallbackView` return.

### 中文

#### 新增
- **微应用类 Google One Tap 右上角登录与静默自动登录（`ToolBay.auth`）**：
  - 新增受控隔离的右上角登录提示页（`GET /oauth/sandbox-prompt`，每次请求独立 CSP nonce 与严格 `frame-ancestors`），仅在微应用主动调用认证接口（`getUser()` / `prompt()` / `login()`）时按需触发，不打扰纯展示应用。
  - 已授权过的应用支持直接静默自动登录，并在右上角轻提示当前兔贝账号、快捷退出（对未监听 `onChange` 的存量应用提供一键刷新提示）。
  - 扩展 `window.ToolBay.auth` 支持 `prompt(opts?)`、`dismissPrompt()` 与 `onChange(cb)`（以及 `login({ mode: 'onetap' | 'popup' | 'redirect', scopes, prompt })`），同步升级 `toolbay-cli@0.14.1` 的 `toolbay.d.ts`、帮助文档、README 与 Skill 说明。

#### 修复
- **飞书 / OIDC 登录弹窗因 COOP 断链导致 `ToolBay login cancelled`**：
  - 新增管理面与沙箱共享的短效登录事务票据机制（`POST /_data/{slug}/auth/tx`、`POST /_data/{slug}/auth/poll`、`sandbox-authorize` 的 `tx_id`、`POST /api/toolbay/oauth/sandbox-deny`）并辅以 `BroadcastChannel('toolbay:sandbox-auth')` 实时回传。
  - 彻底消除外部登录源返回 `Cross-Origin-Opener-Policy: same-origin` 后 `window.opener` 被清空、`popup.closed` 误判关闭的问题；移动端/微信内置浏览器及弹窗被拦截时自动回退同标签页跳转。
  - Studio Service Worker（`sw.js` `v5`）绕过 `/oauth/*` 路径，并在 `OIDCCallbackView` 返回时立即同步用户状态避免闪屏。

---

## [0.14.0] - 2026-12-25

### English

#### Added
- **Unified Sandbox Runtime (`internal/sandboxjs`), Request Functions (`/_fn`) & Programmable MCP (Phases 0–1)**:
  - Extracted reusable pure-Go `wazero` + QuickJS WebAssembly engine (`internal/sandboxjs`) with process-wide prewarmed `CompilationCache`, decoupled realtime vs background concurrency pools, `ctx.req`, `ctx.crypto` (`sha256`, `hmacSha256`, `hmacSha1`, `timingSafeEqual`, `randomUUID`, `base64Encode`/`Decode`), `ctx.conn(name)`, and `BenchmarkEngineRun` latency/memory benchmarks.
  - Added request-triggered functions (`tb_functions` + 5s async-batched `tb_function_logs`, bounded 200 rows/tool) mounted on `/_fn/{slug}/{route...}` and wildcard `/_fn/{route...}` with exact + longest-prefix `/prefix/*` routing, 4 auth modes (`public`, `visitor`, `workspace`, `token`), per-app RPM rate limiting, `/api/toolbay/tools/{slug}/functions...` management endpoints, and `window.ToolBay.fn.call(...)` / `ToolBay.fn.stream(...)` in `sdk.js`.
  - Extended `toolbay.api.json`, OpenAPI 3.1 (`x-toolbay-kind: "script"`), `/api/v2/apps/{slug}/actions/{action}`, and `/mcp/{slug}` to support `kind: "script"` actions and remote Streamable HTTP `mcp_gateway` upstream aggregation.
- **Dual Runtime Profiles (`strict` | `intranet`), Two-Tier Workspace Private Hosts & Runtime Telemetry (Phase 2)**:
  - Added `TOOLBAY_RUNTIME_PROFILE=strict|intranet` environment presets (`TOOLBAY_FN_*`, `TOOLBAY_STREAM_*`, `TOOLBAY_WORKFLOW_*`) and RBAC profiles (`owner`/`admin` in `strict`; `owner`/`admin`/`developer` in `intranet`).
  - Added two-tier private host authorization (`effective = workspace_grants ∩ platform_pool`) via `GET/PUT /api/toolbay/workspaces/{id}/private-hosts` while permanently hard-blocking cloud metadata CIDRs/hosts (`169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254`, `100.100.100.200`, `metadata.google.internal`, `metadata.goog`) and loopback/unspecified addresses.
  - Added `GET /api/toolbay/admin/runtime-stats?hours=24` telemetry across jobs, functions, and workflows.
- **Zero-Copy Go Streaming Proxy & Extended External Connectors (Phase 3)**:
  - Added two-stage `ctx.proxyStream(...)` backed by Go's native `StreamProxy` (Wasm instance is destroyed BEFORE upstream streaming begins; bypasses gzip buffering, sets `X-Accel-Buffering: no`, extends write deadlines up to `TOOLBAY_STREAM_MAX_DURATION_SECONDS`, and redacts headers in dry-run `/test` responses).
  - Extended `tb_connections` with `upstream_mcp`, `llm_provider`, and `external_http` encrypted connectors resolved via `ctx.conn(name)` with relative-path origin pinning, host-side auth header injection, and automatic secret redaction.
- **SQLite Durable Workflows, CLI `v0.14.0`, 5 AI-First Golden Templates & Progressive Skills (Phase 4)**:
  - Added SQLite-journaled workflows (`tb_workflows`, `tb_workflow_runs`, `tb_workflow_steps`) supporting `step.run`, `step.sleep`, and `step.waitForEvent` with zero idle RAM while sleeping/waiting and `/api/toolbay/tools/{slug}/workflows...` endpoints (including `/signal` and `/cancel`).
  - Released `toolbay-cli@0.14.0` with `toolbay fn`, `toolbay wf`, extended `toolbay conn add` (`upstream_mcp`/`llm_provider`/`external_http`), `toolbay ws private-hosts get|set`, `toolbay admin runtime-stats`, declarative `functions`/`workflows` sync on `toolbay deploy` (`--no-sync`), and 5 ready-to-deploy AI-first templates (`toolbay init <slug> --template spa-crud|ai-chat|webhook-bot|mcp-hub|sync-dashboard`).
  - Updated canonical progressive Agent Skills with an AI Architecture Decision Tree in `skills/toolbay/SKILL.md`, new `skills/toolbay/references/functions.md`, synced reference modules, `deploy/.env.example`, and bilingual READMEs.
- **Public-Launch Traffic, Anti-Spoofing & Invite-Burst Hardening**:
  - Hardened `ClientIP` proxy header parsing (right-to-left non-private IP selection behind trusted proxies only) and added memory caps on `rateLimiter.buckets`, `AntiSpam.usedChallenges`, `auth.Provider.cache`, and `analyticsBuf` pending UV/counter maps to stay bounded under burst/bot spikes.
  - Added invite-mode registration burst ceilings (`120/h` burst `40` global, `15/h` burst `8` per IP when `require_invite=true`; overridable via `TOOLBAY_REGISTER_*`), automatic Turnstile-to-local-PoW fallback (`?mode=pow`) for mobile/WeChat WebViews, and random non-colliding default remix slugs in Studio's `RemixModal`.
  - Optimized low-bandwidth sandbox delivery with weak-ETag `304 Not Modified` matching, `application/wasm` gzip support, a 16 MiB pre-gzipped static asset cache, a 5s singleflight pre-gzipped public HTML response cache (preserving exact per-hit PV/UV accounting), and explicit sandbox server `IdleTimeout`/`MaxHeaderBytes` limits.
- **Sandboxed Scheduled Jobs (`wazero` + QuickJS WebAssembly)**:
  - Added pure-Go, zero-CGO `internal/jobs` runtime executing user JavaScript sync scripts inside fresh `wazero` + embedded MIT-licensed `qjs.wasm` instances with hard Wasm linear memory page caps (`32 MiB` default, `<= 64 MiB` total at `2` concurrency), hard context-cancellation timeouts (`60s` default / `120s` max), and zero WASI filesystem, environment, or OS process access.
  - Added `tb_jobs` and `tb_job_runs` collections (`internal/schema/schema_jobs.go`, migration v14), AES-256-GCM encrypted secrets with automatic log redaction, minimum cron interval validation (`>= 15m`), per-job overlap mutex, `30s` manual run cooldown, app-style `allowed_hosts` outbound HTTP allowlist with `netguard` SSRF protection and per-run ephemeral `CookieJar`, and live DB-backed admin `jobs_private_host_allowlist` setting (`tb_settings` + `PATCH /api/toolbay/admin/settings` + Admin UI).
  - Added `job.succeeded` / `job.failed` domain events in `internal/notify/service.go`, cascade deletion hooks, lifecycle read-only guards, `/api/toolbay/tools/{slug}/jobs...` REST endpoints (`internal/api/management_jobs.go`), Studio `ToolJobsPanel.tsx` tab (with one-click host extraction and external sync template), `toolbay job|jobs` CLI commands (`toolbay-cli@0.13.0`), and a dedicated `skills/toolbay/references/jobs.md` skill reference.
- **API Token Isolation & Platform Admin Audit**:
  - Updated `GET /api/toolbay/tokens` to return **only the caller's own tokens** by default (even for platform admins), with opt-in `?all=true` for platform admins enriched with live `owner_name` and `owner_email` from `tb_user_profiles`.
  - Added workspace filtering (`全部` / `当前空间`) to Studio's `TokensPanel`, owner badges to workspace-bound tokens in `WorkspaceStoragePanel`, a dedicated `全平台 API 令牌审计` section in `管理后台 → 空间与用户` with owner-aware revoke confirmation, and `toolbay token ls --all` (`toolbay-cli@0.13.1`).
- **Version Publisher Attribution (`tb_versions`, migration v15)**:
  - Added `published_by_id`, `published_by_name`, and `published_via` columns on `tb_versions` (migration v15) and propagated `Actor.TokenName` so every publish, hot-edit, and remix records who published the version and through which channel (`web`, `seed`, or CLI/API token name).
  - Surfaced publisher and channel metadata in Studio's `ToolVersionsPanel` and `toolbay versions <slug>`.

#### Changed
- **Official Website 3-Tab Launch Showcase Redesign (`internal/seed/demos/home.html`)**:
  - Redesigned the embedded official `home` showcase SPA into a Notion × Arc warm-porcelain 3-tab experience (`首页` / `创意示例` / `AI 指南`) with interactive scenario previews, AI coding tool onboarding tabs, and zero external URLs/scanner warnings.
  - Eliminated dead mockup URLs and fixed dynamic `lab` and Studio link resolution across custom-domain, wildcard-subdomain, and path topologies (with regression tests in `internal/seed/seed_test.go`).
- **Bilingual GitHub README Launch Overhaul (`README.md`, `README_zh.md`)**:
  - Overhauled both English and Chinese READMEs with side-by-side Static Hosting vs ToolBay vs PaaS positioning, 5-minute AI-first golden template recipes, 60-second quickstart flows, and updated AI Agent / MCP integration guides.

### 中文

#### 新增
- **统一轻量沙箱内核（`internal/sandboxjs`）、请求触发函数（`/_fn`）与可编程 MCP（Phase 0–1）**：
  - 抽离可复用的纯 Go `wazero` + QuickJS WebAssembly 执行内核（`internal/sandboxjs`），支持启动异步预热 `CompilationCache`、实时池与后台任务池物理隔离、`ctx.req`、`ctx.crypto`（`sha256`、`hmacSha256`、`hmacSha1`、`timingSafeEqual`、`randomUUID`、`base64Encode`/`Decode`）、`ctx.conn(name)` 以及 `BenchmarkEngineRun` 基准压测。
  - 新增请求触发函数（`tb_functions` 与 5 秒异步批量刷盘的 `tb_function_logs`，单应用保留最近 200 条），挂载于沙箱 `/_fn/{slug}/{route...}` 与泛域名 `/_fn/{route...}`，支持精确与最长前缀 `/prefix/*` 路由、`public`/`visitor`/`workspace`/`token` 四种鉴权模式、单应用 RPM 限流、`/api/toolbay/tools/{slug}/functions...` 管理端点以及 `sdk.js` 的 `window.ToolBay.fn.call(...)` / `ToolBay.fn.stream(...)`。
  - 扩展 `toolbay.api.json`、OpenAPI 3.1（`x-toolbay-kind: "script"`）、`/api/v2/apps/{slug}/actions/{action}` 与 `/mcp/{slug}`，原生支持 `kind: "script"` 自定义脚本 Action 与远程 Streamable HTTP `mcp_gateway` 聚合网关。
- **双环境策略档位（`strict` | `intranet`）、工作区两级内网授权与运行时遥测（Phase 2）**：
  - 新增 `TOOLBAY_RUNTIME_PROFILE=strict|intranet` 运行档位与 `TOOLBAY_FN_*`、`TOOLBAY_STREAM_*`、`TOOLBAY_WORKFLOW_*` 环境变量（`strict` 限管理员及空间 `owner`/`admin`，`intranet` 放宽配额并允许空间 `developer` 调试）。
  - 新增两级内网白名单授权（运行时强制交集 `workspace_grants ∩ platform_pool`）与 `GET/PUT /api/toolbay/workspaces/{id}/private-hosts` 接口，永久硬封禁云元数据段（`169.254.0.0/16`、`fe80::/10`、`fd00:ec2::254`、`100.100.100.200`、`metadata.google.internal`、`metadata.goog`）及回环/未指定地址。
  - 新增平台管理员运行时遥测接口 `GET /api/toolbay/admin/runtime-stats?hours=24`，汇总定时任务、函数与工作流调用量、错误率及 Top 异常排行。
- **Go 宿主零拷贝流式透传与外部重服务连接器（Phase 3）**：
  - 新增两段式 `ctx.proxyStream(...)` 与 Go 原生 `StreamProxy`（Wasm 在上游建连流式传输前立即销毁释放内存；流式响应绕过 Gzip 缓冲、输出 `X-Accel-Buffering: no`、动态延长写超时至 `TOOLBAY_STREAM_MAX_DURATION_SECONDS`，且 `/test` 仅返回脱敏指令元数据）。
  - 扩展 `tb_connections` 支持 `upstream_mcp`、`llm_provider` 与 `external_http` 加密连接器，通过 `ctx.conn(name)` 强制相对路径同源绑定、在 Go 宿主侧注入鉴权头并自动脱敏密钥（向脚本零暴露原始凭据）。
- **SQLite 持久化轻工作流、CLI `v0.14.0`、5 套黄金模板与渐进式 Skill（Phase 4）**：
  - 新增基于 SQLite 步骤日志的轻工作流引擎（`tb_workflows`、`tb_workflow_runs`、`tb_workflow_steps`），支持 `step.run`、`step.sleep`、`step.waitForEvent`（休眠/等待期间 0 内存且跨重启恢复）与 `/api/toolbay/tools/{slug}/workflows...` 全套接口（含 `/signal` 与 `/cancel`）。
  - 发布 `toolbay-cli@0.14.0`：新增 `toolbay fn`、`toolbay wf`、扩展 `toolbay conn add`（`upstream_mcp`/`llm_provider`/`external_http`）、`toolbay ws private-hosts get|set`、`toolbay admin runtime-stats`、`toolbay deploy` 对 `toolbay.json` 声明式 `functions`/`workflows` 的自动同步（`--no-sync` 可跳过），以及 5 套开箱即用的 AI 黄金模板（`toolbay init <slug> --template spa-crud|ai-chat|webhook-bot|mcp-hub|sync-dashboard`）。
  - 同步更新权威渐进式 Agent Skill：在 `skills/toolbay/SKILL.md` 加入 AI 架构选型决策树，新增 `skills/toolbay/references/functions.md`，同步全部参考文档、`deploy/.env.example` 与中英文 README。
- **公网放量、防伪造限流与低带宽访问加固**：
  - 加固 `ClientIP` 代理头解析（仅信任本地/内网反代并从右向左提取真实公网 IP，防 `X-Forwarded-For` 伪造绕过），并为内存限流桶、PoW 重放表、认证缓存与 5 秒 UV 聚合缓冲增加硬条目上限，防止异常流量导致内存膨胀。
  - 新增邀请码模式自适应注册限流档位（开启邀请码后自动放宽至全站 `120 人/小时·突发 40`、同 Wi-Fi 单 IP `15 人/小时·突发 8`，并支持 `TOOLBAY_REGISTER_*` 覆盖）、境外人机验证在微信等网络受阻时自动降级本地安全校验（`?mode=pow`），以及复刻弹窗默认随机防重名应用标识。
  - 针对小带宽公网主机优化沙箱分发：修复弱 `ETag`（`W/"..."`）的 `304 Not Modified` 命中、补充 `application/wasm` 压缩、增加 16 MiB 预压缩静态资产缓存与 5 秒 `singleflight` 公开 HTML 预压缩响应缓存（不丢任何 PV/UV 计数），并为沙箱 HTTP 服务补齐 `IdleTimeout` 与 `MaxHeaderBytes` 保护。
- **平台级受控定时脚本（`wazero` + QuickJS WebAssembly）**：
  - 新增纯 Go 零 CGO 的 `internal/jobs` 执行引擎，在每次独立创建的 `wazero` + 内嵌 MIT 许可 `qjs.wasm` 实例中运行用户 JavaScript 同步脚本；通过 Wasm 线性内存页硬上限（默认 `32 MiB`，全局并发 `2` 锁死峰值 `<= 64 MiB`）与 `WithCloseOnContextDone` 超时硬中断（默认 `60s`、上限 `120s`）隔离异常脚本，彻底不挂载文件系统、环境变量或进程执行权限。
  - 新增 `tb_jobs` 与 `tb_job_runs` 集合（`internal/schema/schema_jobs.go`，迁移 v14）、AES-256-GCM 密钥托管与日志自动脱敏、最小 Cron 间隔校验（`>= 15` 分钟）、同任务重入互斥、`30s` 手动试跑冷却、类 App 权限模式的 `allowed_hosts` 出站域名白名单（叠加 `netguard` SSRF 防护、每跳重定向复核与按次隔离 `CookieJar`）以及后台动态可配的 `jobs_private_host_allowlist`（存储于 `tb_settings`，免重启实时生效）。
  - 在 `internal/notify/service.go` 新增 `job.succeeded` / `job.failed` 通知事件，接入应用级联删除与只读生命周期跳过保护；新增 `/api/toolbay/tools/{slug}/jobs...` 管理接口、Studio「受控定时脚本」面板（支持一键提取脚本域名与外部同步模板）、`toolbay job|jobs` CLI 命令（`toolbay-cli@0.13.0`）以及独立技能参考 `skills/toolbay/references/jobs.md`。
- **API 令牌隔离与管理后台审计**：
  - `GET /api/toolbay/tokens` 默认仅返回**当前账号本人**的令牌（平台管理员亦如此），仅在管理员显式传入 `?all=true` 时返回全站令牌并实时补齐 `owner_name`、`owner_email`。
  - Studio「工作台 → 令牌」新增 `全部` / `当前空间` 筛选；「存储 → 已连接的应用」补充令牌归属人标签；「管理后台 → 空间与用户」新增「全平台 API 令牌审计」区块与包含归属人的安全吊销确认；CLI 新增 `toolbay token ls --all`（`toolbay-cli@0.13.1`）。
- **版本发布人追踪（`tb_versions` 迁移 v15）**：
  - 在 `tb_versions` 新增 `published_by_id`、`published_by_name` 与 `published_via` 字段（迁移 v15），并传递 `Actor.TokenName`，在每次发布、在线热改与复刻时自动记录发布人与渠道（`web`、`seed` 或 CLI/API 令牌名）。
  - 在 Studio「版本历史」面板与 `toolbay versions <slug>` 输出中展示发布人与发布渠道。

#### 优化
- **官方首页 3-Tab 暖瓷展示站全新改版（`internal/seed/demos/home.html`）**：
  - 将内嵌官方 `home` 微应用重构为 Notion × Arc 暖瓷三标签单页官网（`首页` / `创意示例` / `AI 指南`），内置交互式场景模拟器与主流 AI 编程工具接入引导，保持零外链与零安全扫描告警。
  - 消除示例卡片中的死链占位 URL，修复自定义域名、泛域名与路径三种部署拓扑下的 `lab` 体验馆与 Studio 控制台动态链接解析（并在 `internal/seed/seed_test.go` 补充回归测试）。
- **中英双语 GitHub README 推广级重写（`README.md`、`README_zh.md`）**：
  - 全面重构中英文 README，补充静态托管 / 兔贝 ToolBay / 重型 PaaS 定位对比、5 套黄金模板 5 分钟落地指南、60 秒一键部署与新版 AI Agent / MCP 接入说明。

---

## [0.11.1] - 2026-12-17

### English

#### Added
- **Raw Source Bundle Pull (`toolbay pull` & Version History Download)**:
  - Added `Store.ExportZIP` (`internal/cas/store.go`) and `Service.ExportVersionBundle` (`internal/service/tools_query.go`) to export un-injected single-HTML files or deterministic Deflate ZIP bundles for any tool version after RBAC and token scope checks (`RequireManage` + `read` scope).
  - Added `GET /api/toolbay/tools/{slug}/bundle` and `GET /api/toolbay/tools/{slug}/versions/{version}/bundle` (supporting `?version=` and `?format=auto|zip`, returning `X-ToolBay-*` bundle metadata headers and `Content-Disposition`).
  - Added a **下载源码** action button to each entry in Studio's `ToolVersionsPanel` (`web/src/components/ToolVersionsPanel.tsx`, `ToolWorkspace.tsx`, `web/src/api.ts`).
  - Added zero-dependency Central-Directory ZIP extraction (`unzipBuffer` and `extractZipToDirectory` in `cli/src/zip.mjs`) and `toolbay pull <slug> [-o <dir-or-file>] [--version <n>] [--zip] [--force] [--json]` (`toolbay-cli@0.11.1`), with overwrite guards and synced progressive Agent Skill docs (`skills/toolbay/`).
- **Opt-In GitHub Actions Server Auto-Deploy**:
  - Added reusable `.github/workflows/deploy.yml` (triggered automatically after `release-binaries` in `.github/workflows/release.yml` or manually via `workflow_dispatch`) to deploy `toolbay-linux-amd64` + `deploy/Dockerfile` over SSH when `DEPLOY_HOST`, `DEPLOY_USER`, and `DEPLOY_SSH_KEY` Secrets are configured, preserving server-side `docker-compose.yml` overrides.

### 中文

#### 新增
- **微应用源码包拉取与下载（`toolbay pull` 与版本历史“下载源码”）**：
  - 在 CAS 存储与业务层新增 `Store.ExportZIP` 与 `Service.ExportVersionBundle`，支持在校验应用管理权限（Workspace 团队 `developer+` / 个人应用所有者）与 Token `read` / 范围约束后，按版本导出未注入沙箱脚本的原始单页 HTML 或规范化 ZIP 包。
  - 新增管理端接口 `GET /api/toolbay/tools/{slug}/bundle` 与 `GET /api/toolbay/tools/{slug}/versions/{version}/bundle`（支持 `?version=` 与 `?format=auto|zip`，附带 `X-ToolBay-*` 元数据响应头）。
  - 在 Studio 控制台「版本历史」面板（`ToolVersionsPanel`）为每个版本新增**「下载源码」**按钮，方便团队协作成员直接下载任意历史版本的原始代码。
  - 在零依赖 CLI（`toolbay-cli@0.11.1`）中新增 Central Directory ZIP 解压引擎与 `toolbay pull <slug> [-o <dir-or-file>] [--version <n>] [--zip] [--force] [--json]` 命令（支持单 HTML 直出、多文件自动解包、防误覆盖保护 `--force` 与完整 `--json` 输出），并同步更新 Skill 与文档。
- **可选 GitHub Actions 服务器自动部署**：
  - 新增可复用工作流 `.github/workflows/deploy.yml`（在 `release.yml` 构建产物完成后自动调用，亦支持 `workflow_dispatch` 手动触发），在配置了 `DEPLOY_HOST`、`DEPLOY_USER`、`DEPLOY_SSH_KEY` Secrets 后自动通过 SSH 上传 `toolbay-linux-amd64` 与 `deploy/Dockerfile` 并重建容器，同时保留服务端自定义 `docker-compose.yml` 配置。

---

## [0.11.0] - 2026-12-15

### English

#### Added
- **Architecture Decision Records (`docs/adr/`)**:
  - Added [ADR-0001](docs/adr/0001-backend-function-runtime.md) (P0 declarative rule engine first; P1 pure-Go `wazero` + QuickJS-in-Wasm capability sandbox preserving `CGO_ENABLED=0`, strict SSRF isolation, and explicit non-goals) and [ADR-0002](docs/adr/0002-resource-hierarchy-auth-notifications.md) (explicit Workspaces + RBAC, Platform OIDC/Feishu OAuth2 login, reusable Connections & Cron/Event Notification engine, and cross-layer contract).
- **Explicit Workspaces & Team RBAC (`Platform -> Workspace -> Member -> App`)**:
  - Added `tb_workspaces` (`personal` / `team`, plus `official` system workspace) and `tb_workspace_members` (`owner`, `admin`, `developer`, `viewer`), attaching `workspace_id` to `tb_tools` while keeping app `slug` globally unique and backfilling existing users and apps cleanly without altering URLs or persisted data.
  - Added `/api/toolbay/workspaces` CRUD & member management endpoints, `?workspace=` filtering on tool listings, workspace assignment on publish/update, and an always-visible Workspace switcher & member management UI in Studio.
- **Platform OIDC & Feishu OAuth2 Login + Visitor Avatar Passthrough**:
  - Added `tb_oidc_providers` and `tb_external_identities` supporting generic OpenID Connect (dynamic Discovery endpoints incl. custom `userinfo_endpoint`, PKCE `S256`, `state`/`nonce`, and JWKS verification across `ES256`/`ES384`/`ES512`/`RS*`/`EdDSA`, plus empty-email social users) and direct Feishu OAuth2 (`type: "feishu"`), with AES-256-GCM secret encryption (`internal/secretbox`), Studio Session JWT issuance, environment variable bootstrap (`TOOLBAY_OIDC_*`), and Platform Admin CRUD/test endpoints.
  - Propagated synced user `avatar` through `auth.Actor`, `/api/toolbay/me`, sandbox visitor auth codes/sessions, and `window.ToolBay.auth.getUser()` (`{ id, name, handle, avatar }`).
- **Reusable Notification Channels (Connections) & Cron / Event Notification Engine**:
  - Added `tb_connections` (`user` / `workspace` / `platform` scopes) supporting `feishu_webhook` (with optional HMAC-SHA256 signing, interactive cards, `mention_all`, and JSON `code == 0` checks), `generic_webhook`, and reserved `feishu_app_bot`, with encrypted credentials, masked previews, and default-deny SSRF protection.
  - Added `tb_notify_rules` (5-field Cron with IANA timezone, persisted `last_run_at`/`next_run_at`, 5-minute missed-run grace window, and event triggers) and `tb_notify_deliveries` with safe `{{...}}` placeholder templates (including `{{tomorrow.date}}` / `{{tomorrow.weekday}}`), optional read-only KV/table `data_context` (with `{{now.date}}`/`{{tomorrow.date}}` filtering in `table_summary.where`), declarative conditions (including `kv_contains_today_weekday` and `kv_contains_tomorrow_weekday`), synchronous test send, async retry workers, and Studio configuration panels.
- **CLI (`toolbay-cli@0.11.0`), Agent Skill & Documentation Sync**:
  - Added `toolbay ws|workspaces`, `toolbay conn|connections`, `toolbay notify`, `toolbay admin oidc`, and `--workspace` support on `deploy`, `ls`, and `share`; updated `cli/README.md`, `skills/toolbay/` progressive references, `deploy/.env.example`, `README.md`, and `README_zh.md`.

### 中文

#### 新增
- **架构决策记录（`docs/adr/`）**：
  - 新增 [ADR-0001](docs/adr/0001-backend-function-runtime.md)（P0 声明式规则引擎先行，P1 采用纯 Go `wazero` + QuickJS-Wasm 能力沙箱以保持 `CGO_ENABLED=0`、默认拒绝 SSRF 与清晰非目标）与 [ADR-0002](docs/adr/0002-resource-hierarchy-auth-notifications.md)（显式工作空间与 RBAC、平台 OIDC/飞书 OAuth2 登录、可复用通知连接器与定时/事件通知跨层契约）。
- **显式工作空间与团队权限体系（`Platform → Workspace → Member → App`）**：
  - 新增 `tb_workspaces`（`personal` 个人空间 / `team` 团队空间及系统 `official` 空间）与 `tb_workspace_members`（`owner` / `admin` / `developer` / `viewer` 角色），在 `tb_tools` 新增 `workspace_id` 并保持应用 `slug` 全局唯一；启动时自动幂等回填存量用户与存量微应用，零数据改动、零访问链接变更。
  - 新增 `/api/toolbay/workspaces` 及成员管理接口、按 `?workspace=` 过滤工具列表、发布/更新指定工作空间，并在 Studio 顶栏与工作台提供常显的工作空间切换器与成员管理界面。
- **平台级 OIDC / 飞书 OAuth2 登录与沙箱访客头像透传**：
  - 新增 `tb_oidc_providers` 与 `tb_external_identities`，支持通用 OIDC（动态解析 Discovery 端点与自定义 `userinfo_endpoint`、PKCE `S256`、`state`/`nonce` 校验、JWKS 验签覆盖 `ES256`/`ES384`/`ES512`/`RS*`/`EdDSA`、兼容无邮箱社交用户）及飞书直连 OAuth2（`type: "feishu"`），配套 AES-256-GCM 凭据加密（`internal/secretbox`）、Studio Session JWT、环境变量启动引导（`TOOLBAY_OIDC_*`）与管理员后台配置/拨测面板。
  - 打通同步头像在 `auth.Actor`、`/api/toolbay/me`、沙盒访客授权码/会话与 `window.ToolBay.auth.getUser()`（`{ id, name, handle, avatar }`）全链路透传。
- **可复用通知连接器（Connections）与定时/事件通知规则引擎**：
  - 新增 `tb_connections`（`user` / `workspace` / `platform` 三级作用域），内置 `feishu_webhook`（支持飞书签名密钥校验、富文本卡片、`mention_all` 及响应 `code == 0` 校验）与 `generic_webhook`（并预留 `feishu_app_bot` 扩展位），实现凭据加密存储、脱敏展示与默认私网 SSRF 防护。
  - 新增 `tb_notify_rules`（支持 IANA 时区的 5 段 Cron 调度、持久化 `last_run_at`/`next_run_at`、5 分钟重启防雪崩窗口及数据事件触发）与 `tb_notify_deliveries`，支持安全 `{{...}}` 占位符模板（含 `{{tomorrow.date}}` / `{{tomorrow.weekday}}`）、可选只读 KV/表摘要（`data_context`，支持 `table_summary.where` 动态插值 `{{now.date}}` / `{{tomorrow.date}}`）、声明式条件（含 `kv_contains_today_weekday` 与提前一天提醒 `kv_contains_tomorrow_weekday`）、同步测试发送、失败重试及 Studio 配置与投递日志面板。
- **CLI（`toolbay-cli@0.11.0`）、Agent Skill 与文档全栈同步**：
  - 新增 `toolbay ws|workspaces`、`toolbay conn|connections`、`toolbay notify`、`toolbay admin oidc` 子命令及 `deploy`/`ls`/`share` 的 `--workspace` 参数；同步更新 `cli/README.md`、`skills/toolbay/` 渐进式参考文档、`deploy/.env.example`、`README.md` 与 `README_zh.md`。

---

## [0.10.1] - 2026-12-14

### English

#### Fixed
- **Instant PWA Install Prompt & Loading Feedback (Studio + Micro-Apps)**:
  - Fixed `usePWAInstall()` (`web/src/pwa.ts`) and `ToolBay.pwa.promptInstall()` (`internal/api/sdk.js`) clearing `deferredPrompt` prematurely before `prompt()` / `userChoice` completed, causing the install button to vanish immediately with no progress state. Both Studio Header and the sandbox floating widget now keep the button visible in a disabled loading state (`准备安装...` / `正在准备安装...`) until the native browser dialog resolves, and fixed a `ReferenceError` (`msg` vs `statusMsg`) in the sandbox widget.
  - Eliminated ~1 minute PWA install dialog stalls by precaching all Studio manifest & document icons in `web/public/sw.js` (`v2`) and warming same-origin icons on `beforeinstallprompt` idle in both Studio and `sdk.js`, switching versioned `/_sdk/` and image icon fetches in `sw.js` / `pwa_sw.js` to cache-first, and lowering eager gallery thumbnails to the first 3 cards.
- **Compact WebP/JPEG Thumbnail Compression in CLI**:
  - Updated `toolbay thumbnail capture` / `deploy` auto-capture (`cli/src/thumbnail.mjs`) to resize/compress large screenshots into WebP or JPEG (when `cwebp`, `magick`, or macOS `sips` is available, transparently falling back to PNG), cutting gallery thumbnail transfer sizes cleanly without saturating HTTP/2 startup bandwidth.

### 中文

#### 修复
- **PWA 安装确认框响应延迟与按钮点击瞬间消失修复（Studio + 微应用沙箱）**：
  - 修复 `usePWAInstall()`（`web/src/pwa.ts`）与 `ToolBay.pwa.promptInstall()`（`internal/api/sdk.js`）在调用 `prompt()`/`userChoice` 前就清空 `deferredPrompt` 导致按钮点击后立刻消失且无任何反馈的问题；现在安装弹窗就绪期间按钮会保留并显示加载提示（`准备安装...` / `正在准备安装...`），并同步修复沙箱悬浮窗成功提示中 `msg` 未定义变量笔误。
  - 在 `web/public/sw.js`（升级至 `v2`）中预缓存全部 Manifest 与桌面图标（`pwa-192x192`、`pwa-512x512`、`pwa-maskable-512x512`、`apple-touch-icon`、`favicon-*`），并在 `beforeinstallprompt` 空闲期预热图标资源、将静态图标与带版本 `/_sdk/` 资源改为 Cache-First 策略、将广场首屏 `eager` 缩略图收敛至前 3 张，彻底消除跨区链路下 `WebAppIconDownloader` 拉取图标导致的约 1 分钟弹窗延迟。
- **CLI 缩略图自动压缩**：
  - `cli/src/thumbnail.mjs` 在本机存在 `cwebp`、`magick` 或 macOS `sips` 时自动将大图缩略图压缩为更轻量的 WebP / JPEG（无工具时平滑回退 PNG），大幅降低首页卡片图片体积并避免挤占 HTTP/2 带宽。

---

## [0.10.0] - 2026-12-14

### English

#### Added
- **Version-Cached Gallery Card Thumbnails & On-Demand Live Preview**:
  - **Backend CAS & API**: Added `thumbnail_hash` and `thumbnail_mime` to `tb_tools` and `tb_versions` (protected by `CollectReferencedCASHashes` CAS GC, restored automatically on `ActivateVersion` rollbacks, and preserved on `RemixTool`). Added PNG/JPEG/WebP validation (`<= 2 MiB`), `GET /api/toolbay/public/tools/{slug}/thumbnail` (`Cache-Control: public, max-age=31536000, immutable` + `ETag`/`304`, returning `404` for private or passcode-protected tools), and owner endpoints `GET`/`PUT`/`DELETE /api/toolbay/tools/{slug}/thumbnail[?version=N]`, plus multipart `thumbnail` upload on publish.
  - **Studio Web UI**: Replaced automatic gallery `<iframe>` loading with cached versioned images (falling back to custom OG images or a zero-network Notion × Arc static preview card) and an explicit **实时预览** on-demand iframe toggle. Added card thumbnail upload/clear controls in Settings, optional upload in `PublishSheet`, and `含缩略图` indicators in `ToolVersionsPanel`.
  - **CLI & Agent Skill**: Added local headless Chrome auto-capture on `toolbay deploy` (with `--thumbnail <file>`, `--auto-thumbnail`, `--no-thumbnail`, `--chrome <path>`, `--wait <ms>`), `toolbay share --thumbnail|--clear-thumbnail`, and `toolbay thumbnail set|capture|rm <slug> [--version <n>]`. Synced `cli/README.md` and `skills/toolbay/references/sdk-and-app.md`.

### 中文

#### 新增
- **广场卡片缩略图版本化缓存与按需实时预览**：
  - **后端 CAS 存储与接口**：在 `tb_tools` 与 `tb_versions` 中新增 `thumbnail_hash` / `thumbnail_mime` 字段（纳入 `CollectReferencedCASHashes` 防 GC 误删、版本回滚 `ActivateVersion` 自动还原、二创 `RemixTool` 自动继承）；支持 PNG/JPEG/WebP 校验（`<= 2 MiB`）、同源 `GET /api/toolbay/public/tools/{slug}/thumbnail`（命中 `?h=` 返回 1 年 `immutable` 缓存与 `ETag`/`304`，私有或口令保护应用严格返回 `404`）及作者端点 `GET`/`PUT`/`DELETE /api/toolbay/tools/{slug}/thumbnail[?version=N]`，同时支持发布接口附带 `thumbnail` 上传。
  - **Studio 前端零 iframe 首屏**：广场卡片默认展示版本缓存缩略图（回退自定义 OG 封面或零请求 Notion × Arc 静态预览卡），并提供显式 **实时预览** 按钮按需加载/关闭实时沙箱预览；同步在应用设置新增「广场卡片缩略图」预览与上传管理、发布弹窗支持可选缩略图、版本列表展示「含缩略图」标记。
  - **CLI 与 Agent Skill 同步**：`toolbay deploy` 支持发布时自动检测本机 Chrome 静默截图缓存（可通过 `--thumbnail`、`--auto-thumbnail`、`--no-thumbnail`、`--chrome`、`--wait` 控制），`toolbay share` 新增 `--thumbnail`/`--clear-thumbnail`，新增 `toolbay thumbnail set|capture|rm` 子命令；完整同步 `cli/README.md` 与渐进式 Skill 文档。

---

## [0.9.0] - 2026-12-14

### English

#### Changed
- **End-to-End Loading Performance & Architecture Optimization**:
  - **Frontend Zero-Motion, Splitting & Zero-RTT Bootstrap**: Replaced the `motion` runtime (~130 KB raw / ~44 KB gzip) with pure GPU-composited CSS animations and zero-re-render ref interactions; split all secondary views, workspace tabs (`Versions`, `Settings`, `Data`, `Analytics`, `Feedback`, `API & Webhooks`), modals, and `qrcode` via `React.lazy` with hover prefetching; hydrated anonymous Studio gallery loads synchronously from `<script id="__TOOLBAY_BOOTSTRAP__">` (0 initial API round-trips), parallelized authenticated bootstrap requests, deferred gallery `<iframe>` thumbnails until post-`window.load` idle + viewport visibility, and trimmed `sw.js` precache to essential assets.
  - **Backend Caching, Batching & Compression**: Added SQLite composite indexes, batched `ListTools`/`GetTool` SQL queries (eliminating N+1 loops), `catalogVersion`-invalidated 3s version/manifest RAM cache, `16 MiB` bounded CAS LRU byte cache, 10s cached pre-gzipped Studio HTML with `ETag`/`304`, build-time `.br`/`.gz` pre-compressed asset serving (`ServePrecompressedStatic`), pooled dynamic `GzipMiddleware`, lexical `MinifyJS` + pre-gzipping for `/_sdk/toolbay.js` and `sw.js`, and quantized Studio/Sandbox PNG/WebP/ICO assets.
  - **Codebase Decoupling**: Modularized [`internal/api/management*.go`](internal/api/management.go), [`internal/api/sandbox*.go`](internal/api/sandbox.go), [`internal/service/tools_query.go`](internal/service/tools_query.go), [`web/src/App.tsx`](web/src/App.tsx), and [`web/src/components/ToolWorkspace.tsx`](web/src/components/ToolWorkspace.tsx) into focused single-responsibility modules.

### 中文

#### 优化
- **全链路加载性能、缓存压缩与架构解耦升级**：
  - **前端零依赖动效、按需分包与首屏零请求水合**：移除 `motion` 依赖（约 130 KB 原始 / 44 KB gzip），以纯 CSS keyframes 与零重绘 Ref 交互替代；通过 `React.lazy` 懒加载并支持悬停预取所有二级页面、工作台标签页（版本、设置、数据、分析、反馈、接口与自动化）、弹窗及 `qrcode`；匿名访客从服务端内嵌 `#__TOOLBAY_BOOTSTRAP__` 首帧零 API 往返直出应用广场，登录态改为并行加载，卡片实时预览推迟至 `window.load` 空闲与视口内加载，并精简 Studio `sw.js` 预缓存体积。
  - **后端批量查询、多层热缓存与全链路压缩**：新增 SQLite 复合索引、用批量 `GROUP BY` 查询消除 `ListTools`/`GetTool` N+1 问题、基于 `catalogVersion` 失效的 3s 版本与清单内存缓存、`16 MiB` 有界 CAS 字节 LRU 缓存、10s 预压缩 Studio 首页缓存（支持 `ETag`/`304`）、构建期 `.br`/`.gz` 静态资产直出、池化动态 `GzipMiddleware`、`/_sdk/toolbay.js` 与沙箱 `sw.js` 词法压缩及全站图标资源量化（PNG/WebP/ICO）。
  - **前后端模块化架构解耦**：将 `management.go`、`sandbox.go`、`tools.go` 与前端 `App.tsx`、`ToolWorkspace.tsx` 拆分为职责清晰、低耦合的高内聚模块。

---

## [0.8.0] - 2026-12-14

### English

#### Added
- **Full PWA Support for Studio & Hosted Micro-Apps**:
  - Added `manifest.webmanifest`, service worker (`sw.js`), offline fallback page, adaptive/maskable icons, `?view=console` shortcut, and a header install button (`usePWAInstall`) for ToolBay Studio.
  - Added automatic PWA capabilities for every hosted micro-app: dynamically generated `manifest.webmanifest` (extracting `<meta name="theme-color">` and custom bundle icons or falling back to built-in `/_sdk/pwa/*.png` assets), scoped `sw.js` with `Service-Worker-Allowed` and offline caching, `worker-src` + `manifest-src` CSP support, the `ToolBay.pwa` SDK (`isStandalone`, `canInstall`, `promptInstall`, `onInstallable`), and an in-widget desktop install button.

#### Changed
- **Refined Authentication Modal UI (`AuthModal`)**:
  - Redesigned the login and registration dialog with a brand header, inline field icons, show/hide password toggles, `Escape` dismissal, collapsible registration terms disclosure, and smoother mode switching.

### 中文

#### 新增
- **Studio 与托管微应用全栈 PWA 支持**：
  - 为 ToolBay Studio 新增 `manifest.webmanifest`、带离线回退页面与版本缓存管理的 `sw.js` Service Worker、多尺寸/自适应桌面图标、`?view=console` 快捷方式及顶部「安装应用」入口（`usePWAInstall`）。
  - 为所有托管微应用自动注入 PWA 能力：按应用元数据与页面 `theme-color` 自动生成 `manifest.webmanifest`（优先复用应用自带图标，缺省回退 `/_sdk/pwa/*.png`），自动下发带 `Service-Worker-Allowed` 作用域的 `sw.js`，放行 CSP `worker-src` 与 `manifest-src`，并在沙箱注入 `ToolBay.pwa` SDK（`isStandalone`、`canInstall`、`promptInstall`、`onInstallable`）及悬浮反馈面板安装按钮。

#### 优化
- **登录注册弹窗界面升级（`AuthModal`）**：
  - 重构登录/注册表单布局，补充品牌顶栏、输入框图标与密码明暗切换、支持 `Escape` 快捷关闭、折叠式注册声明详情以及更清晰的状态反馈与模式切换交互。

---

## [0.7.1] - 2026-12-11

### English

#### Changed
- **Progressive-Disclosure Agent Skill (`skills/toolbay/SKILL.md` + `references/*.md`)**:
  - Slimmed `SKILL.md` from ~23.5 KB (342 lines) down to an ultra-lean bootstrap entry (~3.5 KB, 46 lines) backed by four modular topic guides under `references/` (`install-and-auth`, `sdk-and-app`, `api-mcp-webhooks`, `ops-lifecycle-stack`).
  - Added server endpoints `GET /skills/toolbay/references/{name}` and `GET /skills/toolbay/manifest.json` (with dynamic instance origin rewriting and SHA-256 checksums) so online AI agents expand only the topic guide needed for the current task.
  - Enhanced `toolbay skill show [topic]` (live server fetch + offline bundled fallback + `[toolbay:skill] end of guide` truncation sentinel), `toolbay skill list`, `toolbay skill install` (syncing `SKILL.md` + `references/*.md`), `toolbay whoami` (`cli_version` / `server_version` / `update_available` parity check), and added `toolbay upgrade` (`--dry-run`, `--no-skill`).

#### Fixed
- Aligned the `toolbay.api.json` example and schema docs in `api-mcp-webhooks.md` with backend validation (`actions` array with `kind`, `table`, `params`, `expect`, and `fixed`).

### 中文

#### 优化
- **渐进式上下文 Agent Skill 重构（`skills/toolbay/SKILL.md` + `references/*.md`）**：
  - 将入口 `SKILL.md` 从约 23.5 KB（342 行）精简为约 3.5 KB（46 行）引导索引，按需拆分为四个主题参考模块（`install-and-auth`、`sdk-and-app`、`api-mcp-webhooks`、`ops-lifecycle-stack`）。
  - 服务端新增 `GET /skills/toolbay/references/{name}` 与 `GET /skills/toolbay/manifest.json`（自动重写实例域名并附带 SHA-256 校验和），让无 CLI 的在线 AI 也可按任务按需展开具体模块。
  - 升级 CLI 支持 `toolbay skill show [topic]`（优先在线拉取并附带 `[toolbay:skill] end of guide` 截断哨兵）、`toolbay skill list`、`toolbay skill install`（同步安装完整 `references/*.md`）、`toolbay whoami` 版本偏差提示，以及一键更新命令 `toolbay upgrade`（支持 `--dry-run` 与 `--no-skill`）。

#### 修复
- 修正 `api-mcp-webhooks.md` 中 `toolbay.api.json` 示例与后端实际 `actions` 数组校验规则（`kind`、`table`、`params`、`expect`、`fixed`）之间的字段偏差。

---

## [0.7.0] - 2026-12-11

### English

#### Added
- **Declarative App APIs, OpenAPI 3.1 & Per-App MCP (`/mcp/{slug}`)**:
  - Support declaring typed table schemas and semantic actions via `toolbay.api.json` (embedded `<script type="application/toolbay-api+json">`, ZIP bundle root, `deploy --api-spec`, or `PUT/GET/DELETE /api/toolbay/tools/{slug}/api-spec`).
  - Dynamic OpenAPI 3.1 schema (`GET /api/apps/{slug}/openapi.json`), REST semantic actions (`GET /api/apps/{slug}/actions`, `POST /api/apps/{slug}/actions/{action}`), and dedicated per-app Streamable HTTP MCP endpoints (`POST /mcp/{slug}`).
  - New CLI command group `toolbay api` (`spec get|set|rm`, `openapi`, `actions`, `call`, `mcp`) and `deploy --api-spec <file>`.
- **Signed Outbound Webhooks**:
  - Per-app webhook subscriptions for `row.created`, `row.updated`, `row.deleted`, `kv.updated`, `action.executed`, and `feedback.created` events with HMAC-SHA256 signatures (`X-ToolBay-Signature: sha256=<hex>` over `<timestamp>.<rawBody>`), one-time `whsec_...` secrets, recent delivery logs, synchronous `webhook.test` pings, and SSRF protection (`TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=false` by default).
  - New CLI command group `toolbay webhook` (`ls`, `add`, `toggle`, `test`, `rm`).

#### Changed
- **Filtered Table Queries & Optimistic Concurrency**:
  - Extended table querying (`toolbay data query --where --q --sort --limit --offset`) and optimistic row updates (`toolbay data update --expect --expected-updated`) with HTTP `409 Conflict` precondition enforcement.
  - Upgraded global `/mcp` and `SKILL.md` documentation with write/action tools and end-to-end backend-service patterns.

### 中文

#### 新增
- **声明式应用 API、OpenAPI 3.1 与单应用 MCP（`/mcp/{slug}`）**：
  - 支持通过 `toolbay.api.json`（HTML 内嵌 `<script type="application/toolbay-api+json">`、ZIP 根目录、`deploy --api-spec` 或 `PUT/GET/DELETE /api/toolbay/tools/{slug}/api-spec`）声明数据表结构与语义化业务 Action。
  - 自动生成 OpenAPI 3.1 文档（`GET /api/apps/{slug}/openapi.json`）、REST 语义化 Action 接口（`GET /api/apps/{slug}/actions`、`POST /api/apps/{slug}/actions/{action}`）以及单应用专属 Streamable HTTP MCP 服务（`POST /mcp/{slug}`）。
  - CLI 新增 `toolbay api` 命令组（`spec get|set|rm`、`openapi`、`actions`、`call`、`mcp`）及 `deploy --api-spec <file>` 参数。
- **HMAC 签名出站 Webhook**：
  - 支持按应用订阅 `row.created`、`row.updated`、`row.deleted`、`kv.updated`、`action.executed` 与 `feedback.created` 事件，采用 `X-ToolBay-Signature: sha256=<hex>`（基于 `<timestamp>.<rawBody>` 的 HMAC-SHA256 签名）与一次性 `whsec_...` 密钥，提供投递日志、同步测试拨测与默认 SSRF 内网防护（`TOOLBAY_ALLOW_PRIVATE_WEBHOOKS=false`）。
  - CLI 新增 `toolbay webhook` 命令组（`ls`、`add`、`toggle`、`test`、`rm`）。

#### 优化
- **数据表过滤分页查询与乐观并发控制**：
  - 增强表格查询（`toolbay data query --where --q --sort --limit --offset`）与乐观锁行更新（`toolbay data update --expect --expected-updated`），条件不匹配时返回 `HTTP 409 Conflict`。
  - 升级全局 `/mcp` 工具集说明与 `SKILL.md` 文档，补全写入/Action 工具及应用后端化集成指南。

---

## [0.6.0] - 2026-12-10

### English

#### Added
- **Sandbox User Authentication (`ToolBay.auth`)**:
  - Added `ToolBay.auth.getUser()`, `ToolBay.auth.login(redirectPath?)`, and `ToolBay.auth.logout()` so hosted micro-apps can authenticate ToolBay users cleanly inside isolated sandboxes without exposing Studio session cookies.
- **Versioned Blob & Asset Hosting (`ToolBay.blobs`)**:
  - Added owner-bound immutable `.zip`, `.tar.gz`, and `.tgz` package release hosting via `ToolBay.blobs` (`upload`, `versions`, `list`, `remove`), public version manifests at `GET /_blobs/{slug}/{pkg}/versions.json`, configurable size limits (`TOOLBAY_MAX_BLOB_BYTES`, `TOOLBAY_MAX_BLOB_TOTAL_BYTES`), and CLI management (`toolbay blobs ls|rm`).
- **Safe Cached GitHub Proxy (`ToolBay.proxy.githubRepo` + `--proxy-allow`)**:
  - Added `GET /_proxy/github/repos/{owner}/{repo}` and `ToolBay.proxy.githubRepo(owner, repo)` backed by server-side caching and optional `TOOLBAY_GITHUB_TOKEN` authentication, gated by per-app `proxy_allow` allowlists via CLI `deploy` / `share --proxy-allow <patterns|none>`.

### 中文

#### 新增
- **沙箱用户身份认证（`ToolBay.auth`）**：
  - 新增 `ToolBay.auth.getUser()`、`ToolBay.auth.login(redirectPath?)` 与 `ToolBay.auth.logout()`，让隔离沙箱内的微应用在不暴露 Studio 登录态 Cookie 的前提下安全完成用户身份鉴权。
- **版本化资产与发布包托管（`ToolBay.blobs`）**：
  - 新增作者绑定的不可变 `.zip` / `.tar.gz` / `.tgz` 发布包托管能力（`ToolBay.blobs` 的 `upload`、`versions`、`list`、`remove`），公开版本清单 `GET /_blobs/{slug}/{pkg}/versions.json`，可配置容量限制（`TOOLBAY_MAX_BLOB_BYTES`、`TOOLBAY_MAX_BLOB_TOTAL_BYTES`），以及 CLI 管理命令 `toolbay blobs ls|rm`。
- **安全缓存 GitHub 代理（`ToolBay.proxy.githubRepo` + `--proxy-allow`）**：
  - 新增 `GET /_proxy/github/repos/{owner}/{repo}` 与 `ToolBay.proxy.githubRepo(owner, repo)`，支持服务端响应缓存与可选 `TOOLBAY_GITHUB_TOKEN` 鉴权，默认关闭并受应用级 `proxy_allow` 白名单严格控制（支持 `deploy` / `share --proxy-allow <patterns|none>`）。

---

## [0.5.0] - 2026-12-10

### English

#### Added
- **Fine-Grained Table & KV Access Controls (`table_acl` + `kv_readonly`)**:
  - Added per-table sandbox ACLs (`read_write`, `append_only`, `read_only`) and app-level `kv_readonly` across Go backend, Studio `DataWorkspace` & `ToolWorkspace`, `window.ToolBay.info()` (`kvReadOnly`, `tableAcl`), and CLI (`toolbay table acl`, `deploy/share --table-acl --kv-readonly`).
  - `append_only` tables allow public `POST` row creation while rejecting anonymous `PATCH`/`PUT`/`DELETE`/clear with `403`, preserving full CRUD moderation for creators via Studio and CLI (`toolbay data add|update|rm`).
- **Structured Analytics Dimensions (`ToolBay.track(event, props)` + `--group-by`)**:
  - Upgraded `window.ToolBay.track(event, props)` and `/_data/{slug}/track` to capture up to 5 sanitized scalar properties per event (aggregated in-memory and batch-flushed into `tb_analytics_props_daily` with daily cardinality protection).
  - Extended `/api/toolbay/tools/{slug}/analytics`, Studio Analytics UI, and `toolbay stats --event --group-by --limit` with multi-dimensional breakdown counts.
- **Single-App Scoped CI Tokens**:
  - Added `allowed_slugs` and explicit scope enforcement (`deploy`, `read`, `data:read`, `data:write`, `analytics:read`, `delete`) to `tb_api_tokens`, Studio MCP/Token UI, and `toolbay token ls|create|revoke` + `toolbay kv set ... @file.json`.
- **Custom Open Graph Cover Images**:
  - Added `PUT/DELETE /api/toolbay/tools/{slug}/og-image` (validated PNG/JPEG up to 2 MiB stored in CAS and protected by `CollectReferencedCASHashes` against GC pruning), served preferentially at `/_sdk/og/{slug}.png`, with Studio UI and `--og-image` / `--clear-og-image` CLI flags.
- **One-Click `PocketBase + ToolBay` Stack Launcher**:
  - Added [`docker-compose.pb.yml`](docker-compose.pb.yml), self-contained zero-clone [`scripts/up.sh`](scripts/up.sh) (`stack` and `standalone` modes, macOS Bash 3.2 + Linux/Alpine compatible), `toolbay stack` CLI (`up`, `init`, `status`, `logs`, `stop`, `restart`, `upgrade`, `down`), and `Makefile` targets (`up-stack`, `down-stack`, `status-stack`).

### 中文

#### 新增
- **表级与 KV 只读精细权限（`table_acl` + `kv_readonly`）**：
  - 在后端、`DataWorkspace` / `ToolWorkspace`、`ToolBay.info()`（`kvReadOnly`、`tableAcl`）与 CLI（`toolbay table acl`、`deploy/share --table-acl --kv-readonly`）全链路支持单表访问控制（`read_write` / `append_only` / `read_only`）与 KV 只读开关。
  - 设为 `append_only` 的表允许公开访客提交新增（`POST`），并严格拦截匿名修改、删除与清空（返回 `403`）；创作者仍可通过控制台与 `toolbay data add|update|rm` 完成审核管理。
- **结构化事件属性与多维分组统计（`ToolBay.track(event, props)` + `--group-by`）**：
  - 升级 `window.ToolBay.track(event, props)` 与 `/_data/{slug}/track`，支持每次最多 5 个扁平标量属性（随 5 秒内存聚合批处理落盘至 `tb_analytics_props_daily`，带每日基数保护）。
  - 管理端分析接口、Studio 统计看板与 `toolbay stats --event --group-by --limit` 支持按事件与多维度分组聚合计数。
- **单应用作用域 CI 令牌（Scoped CI Token）**：
  - 为 `tb_api_tokens` 与鉴权中间件新增 `allowed_slugs` 与细粒度权限校验（`deploy`、`read`、`data:read`、`data:write`、`analytics:read`、`delete`），并在控制台与 CLI 新增 `toolbay token ls|create|revoke` 及 `toolbay kv set ... @file.json` 零版本热更新工作流。
- **自定义 OG 社交分享封面图**：
  - 新增 `PUT/DELETE /api/toolbay/tools/{slug}/og-image`（校验不超过 2 MiB 的 PNG/JPEG 存入 CAS 并纳入垃圾回收引用保护），在 `/_sdk/og/{slug}.png` 优先返回自定义封面，并在控制台与 CLI 提供 `--og-image` / `--clear-og-image`。
- **PocketBase + ToolBay 一键启动栈与部署脚本**：
  - 新增 [`docker-compose.pb.yml`](docker-compose.pb.yml)、零克隆自包含脚本 [`scripts/up.sh`](scripts/up.sh)（兼容 macOS Bash 3.2 与 Linux/Alpine）、`toolbay stack` 编排命令与 `Makefile` 快捷目标，并在 [`docker-compose.yml`](docker-compose.yml) 中参数化镜像与端口配置。

---

## [0.4.1] - 2026-12-09

### English

#### Added
- **Full-Stack SEO & Public Discovery**:
  - Added per-tool `allow_index` toggle across REST API, Studio Web UI, CLI (`--allow-index true|false`), and `SKILL.md` (backed by zero-migration `seo_noindex` storage).
  - Automatic sandbox runtime injection for missing `<meta name="description">`, prioritized `<link rel="canonical">`, Open Graph / Twitter Card metadata, and `WebApplication` / `SoftwareApplication` JSON-LD.
  - Strict `X-Robots-Tag: noindex, nofollow` and `<meta name="robots">` isolation on private, passcode-protected, preview, historical (`/v/<n>/`), sunsetting, offline (`410`), and `allow_index=false` pages.
  - Pure-Go `1200×630` dynamic Open Graph card renderer (`/_sdk/og/{slug}.png`, `/_sdk/og/default.png`, `/og-default.png`, plus UTF-8 `/_sdk/og/{slug}.svg`) with a `404` privacy guard for non-indexable tools.
  - Studio `/robots.txt`, dynamic `/sitemap.xml`, server-rendered category hub `/explore` & `/explore/{category}`, and `<noscript>` + JSON-LD SSR injection for `/`.
- **CLI Release**: Bumped `toolbay-cli` to `v0.4.1` with `--allow-index` support on `deploy` and `share`.

### 中文

#### 新增
- **全栈 SEO 与专题收录发现**：
  - 在 REST API、Studio Web 工作台、CLI（`--allow-index true|false`）与 `SKILL.md` 全链路增加应用级 `allow_index` 开关（底层通过零迁移字段 `seo_noindex` 持久化）。
  - 沙箱运行期自动补全缺失的 `<meta name="description">`、按优先级归一化的 `<link rel="canonical">`、Open Graph / Twitter Card 元信息及 `WebApplication` / `SoftwareApplication` JSON-LD 结构化数据。
  - 对私有应用、口令保护页、预览页、历史版本（`/v/<n>/`）、退场冷却页（`sunsetting`）、下线页（`410 Gone`）以及禁用收录（`allow_index=false`）页面严格附加 `X-Robots-Tag: noindex, nofollow` 与 `<meta name="robots">` 隔离标记。
  - 新增纯 Go 零外部依赖的 `1200×630` 动态 OG 分享卡片渲染（`/_sdk/og/{slug}.png`、`/_sdk/og/default.png`、`/og-default.png` 及 UTF-8 中文 `/_sdk/og/{slug}.svg`），未公开或禁止收录的应用直接返回 `404` 保护隐私。
  - 控制台新增 `/robots.txt`、动态 `/sitemap.xml`、纯服务端渲染专题目录页 `/explore` 及 `/explore/{category}`，并在 `/` 自动注入 `<noscript>` 语义目录与结构化数据。
- **CLI 更新**：`toolbay-cli` 升级至 `v0.4.1`，为 `deploy` 与 `share` 命令新增 `--allow-index` 参数。

---

## [0.4.0] - 2026-12-09

### English

#### Added
- **Single-Node Maintenance & Hot Backup**:
  - Batched in-memory analytics flushing to reduce SQLite write contention on high-traffic sandboxes.
  - Content-Addressed Store (CAS) orphan garbage collection (`RunCASGC`) to reclaim disk space from pruned or deleted micro-app versions.
  - Consistent online SQLite hot backup powered by `VACUUM INTO`.
  - Admin CLI commands (`toolbay admin status`, `toolbay admin gc`, `toolbay admin backup`) and Studio Admin Web UI **系统存储与维护** card.
- **Official Container & Developer Tooling**:
  - Multi-stage, multi-arch root `Dockerfile` publishing `ghcr.io/sivan757/toolbay` (`linux/amd64`, `linux/arm64`).
  - Root `docker-compose.yml` and `Makefile` for standardized self-hosting and source builds.
  - GitHub Actions CI (`ci.yml`) and multi-platform Release (`release.yml`) workflows.
- **Open-Source Documentation Suite**:
  - Rewrote [`README.md`](README.md) and added [`README_zh.md`](README_zh.md) with architecture diagram, `TOOLBAY_*` configuration reference, quick-start guides, and maintenance instructions.
  - Added [`CONTRIBUTING.md`](CONTRIBUTING.md), [`SECURITY.md`](SECURITY.md), [`ROADMAP.md`](ROADMAP.md), and [`CHANGELOG.md`](CHANGELOG.md).

#### Changed
- Aligned `toolbay-cli` and embedded Agent Skill distribution to `v0.4.0` and made `config.AppVersion` injectable via `-ldflags`.

### 中文

#### 新增
- **单节点运维与在线热备份**：
  - 实现内存聚合与定时批量落盘统计写入，消除高并发访问下的 SQLite 写锁竞争。
  - 新增 CAS 孤立对象垃圾回收（清理未被任何版本引用的静态资源文件并释放空间）。
  - 新增基于 SQLite `VACUUM INTO` 的一致性在线热备份快照导出。
  - 全链路新增管理员运维能力：`toolbay admin status|gc|backup` CLI 命令与 Studio 管理后台 **系统存储与维护** 面板。
- **官方容器镜像与开源工程化**：
  - 提供根目录多阶段多架构 `Dockerfile`，支持构建发布 `ghcr.io/sivan757/toolbay`（`linux/amd64`、`linux/arm64`）。
  - 提供根目录开箱即用 `docker-compose.yml` 与 `Makefile`。
  - 配置 GitHub Actions 自动化 CI 检查（`ci.yml`）与标签自动发版流水线（`release.yml`）。
- **开源文档体系**：
  - 重写英文 [`README.md`](README.md) 并新增中文 [`README_zh.md`](README_zh.md)，完善架构图、环境变量参考表、快速上手与运维手册。
  - 新增 [`CONTRIBUTING.md`](CONTRIBUTING.md)、[`SECURITY.md`](SECURITY.md)、[`ROADMAP.md`](ROADMAP.md) 与 [`CHANGELOG.md`](CHANGELOG.md)。

#### 变更
- `toolbay-cli` 与内嵌 Agent Skill 同步至 `v0.4.0`，并支持通过 `-ldflags` 注入服务端版本号 `config.AppVersion`。

---

## [0.3.0] - 2026-12-05

### English

#### Added
- **Graceful Sunset Lifecycle**: Added `active`, `archived`, `sunsetting` (1–30 day grace period), and `offline` (`410 Gone`) states with Shadow DOM notice banners, `GET /_data/{slug}/backup` full JSON export, and `409` delete protection (`requires_sunset: true`) with explicit `--force` override.
- **Opt-In Remixing**: Added `allow_remix` flag (default `false`) and `toolbay remix` cloning workflow.
- **Custom Domain Routing**: Added `TOOLBAY_CUSTOM_DOMAINS` (`host=slug`) mapping exposed via `/api/toolbay/public/config` and honored by Studio & CLI.
- **Official Single-Word Micro-Apps**: Seeded `home`, `lab`, `terms`, and `privacy` micro-apps plus mandatory registration disclaimer and terms acceptance.
- **Brand & UX Polish**: Established **兔贝 ToolBay** brand identity with sculpted studio logo assets, automatic sandbox favicon fallback (`/_sdk/favicon.png`, `/favicon.ico`), and collapsible floating feedback pill.

### 中文

#### 新增
- **优雅退场生命周期**：新增 `active`、`archived`、`sunsetting`（1–30 天冷静期）与 `offline`（返回 `410 Gone`）四态机制，沙箱自动渲染 Shadow DOM 顶部退场提示与 `GET /_data/{slug}/backup` 全量导出入口，并对活跃工具启用 `409` 防误删保护（显式 `--force` 可强制删除）。
- **创作者可控二创复刻（Remix）**：新增默认关闭的 `allow_remix` 开关与 `toolbay remix` 源码克隆能力（独立空间、不继承原业务数据）。
- **自定义域名路由**：新增 `TOOLBAY_CUSTOM_DOMAINS`（`host=slug`）配置，Studio 与 CLI 自动优先解析独立域名地址。
- **官方单字内置应用与合规注册**：内置 `home`、`lab`、`terms` 与 `privacy` 官方微应用，并在注册流程强制用户阅读并同意服务协议。
- **品牌重塑与交互打磨**：确立 **兔贝 ToolBay** 品牌视觉资产，补充沙箱默认图标兜底（`/_sdk/favicon.png`、`/favicon.ico`）与可折叠悬浮反馈入口。

---

## [0.2.0] - 2026-12-04

### English

#### Added
- **Multi-User & Ownership Isolation**: Self-registration and per-owner tool/data/token isolation backed by built-in PocketBase `users` or optional shared `TOOLBAY_AUTH_PB_URL`.
- **Wildcard Subdomain Sandbox**: Added `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` for per-app origin isolation (`https://{slug}.<domain>/`) and immutable asset caching.
- **CLI & Agent Skill**: Published zero-dependency `toolbay-cli` with OAuth2 PKCE + headless `--device` login, `toolbay skill install`, and canonical [`skills/toolbay/SKILL.md`](skills/toolbay/SKILL.md).
- **Sharing & Analytics**: Added `4–32` char passcode protection, `data_readonly` mode, built-in PV/UV analytics, `ToolBay.track(event)`, and versioned `ToolBay.feedback()` workflows.
- **Anti-Spam & Quotas**: Added Cloudflare Turnstile with built-in HMAC PoW fallback, optional invite codes (`TOOLBAY_REQUIRE_INVITE`), per-user tool/version quotas, and Admin Panel management.

### 中文

#### 新增
- **多用户与资源所有权隔离**：支持自助注册以及基于内置 `users` 或外部共享 `TOOLBAY_AUTH_PB_URL` 的多租户所有权隔离。
- **泛域名沙箱隔离**：新增 `TOOLBAY_SANDBOX_WILDCARD_DOMAIN`，为每个微应用提供独立浏览器 Origin（`https://{slug}.<domain>/`）与不可变资源长效缓存。
- **CLI 与 Agent Skill**：发布零依赖 `toolbay-cli`，支持浏览器 OAuth2 PKCE 与无头 `--device` 授权、`toolbay skill install` 及权威技能说明 [`skills/toolbay/SKILL.md`](skills/toolbay/SKILL.md)。
- **口令分享、数据统计与版本反馈**：新增 4–32 位访问口令、数据只读开关、内置 PV/UV 访问统计、`ToolBay.track(event)` 自定义埋点以及按版本追踪的 `ToolBay.feedback()` 闭环反馈。
- **防刷与配额管理**：支持 Cloudflare Turnstile（未配置时自动降级为内置工作量证明 PoW）、邀请码注册（`TOOLBAY_REQUIRE_INVITE`）、应用/版本配额及管理后台面板。

---

## [0.1.0] - 2026-12-03

### English

#### Added
- **Core Platform**: Single-binary Go server built on PocketBase (`v0.40.6`) and pure-Go SQLite (`CGO_ENABLED=0`).
- **Dual-Port Isolation**: Control Plane (`:6080`) with React Studio UI and Cookieless Sandbox Runtime (`:6081`).
- **CAS Immutable Storage**: SHA-256 content-addressed storage for HTML and ZIP bundles with instant version preview and rollback.
- **Zero-Backend Data SDK**: Auto-injected `window.ToolBay` SDK (`ToolBay.kv`, `ToolBay.table`) backed by tool-scoped HMAC tokens (`/_data/{slug}/*`) and Studio Data Hub.
- **Security & AI Integration**: Static security/external-URL scanner, strict CSP (`connect-src 'self'`), and Streamable HTTP JSON-RPC 2.0 MCP server (`/mcp`).

### 中文

#### 新增
- **核心单二进制底座**：基于 PocketBase（`v0.40.6`）与纯 Go SQLite（`CGO_ENABLED=0`）构建，单二进制开箱运行。
- **双端口隔离架构**：控制面与 Studio 控制台运行在 `:6080`，无 Cookie 沙箱运行面独立运行在 `:6081`。
- **CAS 内容寻址与版本回滚**：基于 SHA-256 对单 HTML 与 ZIP 静态包去重存储，支持任意版本独立预览与秒级回滚。
- **免后端数据云 SDK**：沙箱自动注入 `window.ToolBay`（`ToolBay.kv`、`ToolBay.table`），配合应用级 HMAC Token 与可视化数据后台使用。
- **安全扫描与 MCP 接入**：内置静态安全/外链扫描器、默认严格 CSP（`connect-src 'self'`）及 Streamable HTTP JSON-RPC 2.0 MCP 服务（`/mcp`）。
