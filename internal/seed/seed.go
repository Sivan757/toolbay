package seed

import (
	_ "embed"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

//go:embed demos/home.html
var homeHTML []byte

//go:embed demos/task-board.html
var taskBoardHTML []byte

//go:embed demos/terms.html
var termsHTML []byte

//go:embed demos/privacy.html
var privacyHTML []byte

// OfficialDemoSpecs returns the initial KV/table fixtures for reference or testing.
type DemoSeedData struct {
	HomeStars int
	Guestbook []map[string]any
	BoardMeta map[string]any
	Tasks     []map[string]any
}

// DefaultDemoData defines starter KV and table content for official demos.
func DefaultDemoData() DemoSeedData {
	return DemoSeedData{
		HomeStars: 42,
		Guestbook: []map[string]any{
			{"author": "产品组 · 林敏", "idea": "发版上线前 CheckList 与回滚确认单", "votes": 14},
			{"author": "设计团队", "idea": "桌面与移动端配色对比度快速校验器", "votes": 11},
			{"author": "前端小王", "idea": "临时活动报名表，支持口令访问和 CSV 导出", "votes": 9},
			{"author": "ToolBay", "idea": "把任何 AI 生成的单文件 HTML 1 秒变成在线可分享工具", "votes": 18},
		},
		BoardMeta: map[string]any{
			"title": "本周创意与待办清单",
			"goal":  "把零散想法拆成可执行小步，所有修改实时同步至 ToolBay 云端表",
		},
		Tasks: []map[string]any{
			{"title": "用一句话让 AI 生成微应用并一键部署到泛域名沙箱", "priority": "高", "category": "创意", "done": true},
			{"title": "打开右上角「底层能力透视」，实时观察 Table / KV 存储调用日志", "priority": "高", "category": "学习", "done": false},
			{"title": "尝试勾选、双击改名或按优先级切换，验证数据刷新不丢失", "priority": "中", "category": "工作", "done": false},
			{"title": "点开上方导出 CSV / JSON 按钮，直接带走云端表格数据", "priority": "中", "category": "工作", "done": false},
			{"title": "点击右下角悬浮胶囊提交一条反馈，到工作台体验 AI 一键修复闭环", "priority": "低", "category": "日常", "done": false},
		},
	}
}

// EnsureDemos seeds official showcase and legal micro-apps on first boot when tb_tools is empty.
func EnsureDemos(svc *service.Service) error {
	count, err := svc.App().CountRecords(schema.ColTools)
	if err != nil || count > 0 {
		return err
	}

	official := &auth.Actor{
		ID:      "",
		Email:   "",
		Name:    "ToolBay 官方",
		Role:    "admin",
		IsAdmin: true,
	}

	strict := true
	allowCDN := false
	pinnedHome := true
	fixtures := DefaultDemoData()

	// 1. home (official interactive homepage hosted on ToolBay itself)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "home",
		Name:             "ToolBay 官方互动首页",
		Description:      "本官方首页本身即托管于 ToolBay 独立沙箱，展示交互式架构演练、AI 接入命令与实时访客创意墙。",
		Category:         "官方展示",
		Changelog:        "v1：官方互动首页（含互动星标、架构演练、AI Agent 一键配置与访客创意墙）",
		Visibility:       "public",
		Pinned:           &pinnedHome,
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		SourceType:       "seed",
		HTMLBytes:        homeHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	_, _ = svc.SetKV("home", "showcase_stats", map[string]any{
		"stars": fixtures.HomeStars,
	}, "seed")

	for _, row := range fixtures.Guestbook {
		_, _ = svc.AddRow("home", "guestbook", row, "seed")
	}

	// 2. task-board (everyday checklist & storage showcase)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "task-board",
		Name:             "轻量在线任务清单",
		Description:      "开箱即用的在线待办清单，内置底层能力透视面板，直观演示云端表格、KV 配置、CSV/JSON 导出与事件埋点。",
		Category:         "效率工具",
		Changelog:        "v1：支持任务增删改、优先级分组、目标 KV 持久化与底层存储实时透视",
		Visibility:       "public",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		SourceType:       "seed",
		HTMLBytes:        taskBoardHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	_, _ = svc.SetKV("task-board", "board_meta", fixtures.BoardMeta, "seed")

	for _, row := range fixtures.Tasks {
		_, _ = svc.AddRow("task-board", "tasks", row, "seed")
	}

	// 3. terms (official unlisted user terms page)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "terms",
		Name:             "ToolBay 用户服务协议",
		Description:      "ToolBay 平台用户服务协议与使用规范（管理员官方托管页面）",
		Category:         "平台条款",
		Changelog:        "v1：ToolBay 用户服务协议（2026-12-05.3）",
		Visibility:       "private",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		SourceType:       "seed",
		HTMLBytes:        termsHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	// 4. privacy (official unlisted privacy policy page)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "privacy",
		Name:             "ToolBay 隐私保护政策",
		Description:      "ToolBay 平台隐私保护与数据合规说明（管理员官方托管页面）",
		Category:         "平台条款",
		Changelog:        "v1：ToolBay 隐私保护政策（2026-12-05.3）",
		Visibility:       "private",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		SourceType:       "seed",
		HTMLBytes:        privacyHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	return nil
}
