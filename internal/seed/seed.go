package seed

import (
	_ "embed"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

//go:embed demos/home.html
var homeHTML []byte

//go:embed demos/lab.html
var labHTML []byte

//go:embed demos/terms.html
var termsHTML []byte

//go:embed demos/privacy.html
var privacyHTML []byte

// DemoSeedData holds the initial KV/table fixtures for official demos.
type DemoSeedData struct {
	LabConfig map[string]any
	Tasks     []map[string]any
}

// DefaultDemoData defines starter KV and table content for official demos.
func DefaultDemoData() DemoSeedData {
	return DemoSeedData{
		LabConfig: map[string]any{
			"title":  "兔贝创意工坊 · 能力实验室",
			"accent": "#2347E5",
			"sparks": 28,
		},
		Tasks: []map[string]any{
			{"title": "用一句话让 AI 生成微应用并一键部署到泛域名沙箱", "priority": "高", "category": "创意", "done": true},
			{"title": "在 KV 实时配置台修改标题或切换主题色，观察右侧透视台日志", "priority": "高", "category": "体验", "done": false},
			{"title": "尝试勾选、双击改名或切换优先级，验证云端刷新不丢失", "priority": "中", "category": "效率", "done": false},
			{"title": "点击导出任务表 CSV / JSON 或全量快照，随时带走你的数据", "priority": "中", "category": "效率", "done": false},
			{"title": "体验自定义事件埋点与版本反馈提交，检查只读归档保护", "priority": "低", "category": "生活", "done": false},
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
		Name:    "兔贝官方",
		Role:    "admin",
		IsAdmin: true,
	}

	strict := true
	allowCDN := false
	pinnedHome := true
	allowTrue := true
	allowFalse := false
	fixtures := DefaultDemoData()

	// 1. home (pure showcase official website hosted on ToolBay itself)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "home",
		Name:             "兔贝 ToolBay 官方首页",
		Description:      "兔贝（ToolBay）官方首页，别让好点子停在聊天框里，把 AI 写的工具丢进来就能发给大家用。",
		Category:         "官方",
		Changelog:        "v6：融入 React Bits 风格零依赖微动效（暖瓷极光、BlurText、RotatingText+ShinyText、SpringTabs、SpotlightCard、Magnet+ClickSpark）并重塑面向小白用户的精炼文案",
		Visibility:       "public",
		Pinned:           &pinnedHome,
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		AllowIndex:       &allowTrue,
		SourceType:       "seed",
		HTMLBytes:        homeHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	// 2. lab (interactive all-in-one capability showcase)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "lab",
		Name:             "兔贝能力全集",
		Description:      "官方互动体验馆，亲手体验账号登录、在线清单、主题换色、一键导出与反馈等核心能力。",
		Category:         "官方",
		Changelog:        "v2：兔贝能力全集（ToolBay.auth 账号登录与匿名模式、云端表格 CRUD 与个人任务筛选、KV 配置台、一键导出与全量快照、埋点反馈及底层 API 透视台）",
		Visibility:       "public",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		AllowIndex:       &allowTrue,
		SourceType:       "seed",
		HTMLBytes:        labHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	if _, err := svc.SetKV("lab", "lab_config", fixtures.LabConfig, "seed"); err != nil {
		return err
	}

	for _, row := range fixtures.Tasks {
		if _, err := svc.AddRow("lab", "tasks", row, "seed"); err != nil {
			return err
		}
	}

	// 3. terms (official unlisted user terms page)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "terms",
		Name:             "兔贝 ToolBay 用户服务协议",
		Description:      "兔贝（ToolBay）平台用户服务协议与使用规范（管理员官方托管页面）",
		Category:         "平台条款",
		Changelog:        "v1：兔贝（ToolBay）用户服务协议（2026-12-05.5）",
		Visibility:       "private",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		AllowIndex:       &allowFalse,
		SourceType:       "seed",
		HTMLBytes:        termsHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	// 4. privacy (official unlisted privacy policy page)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "privacy",
		Name:             "兔贝 ToolBay 隐私保护政策",
		Description:      "兔贝（ToolBay）平台隐私保护与数据合规说明（管理员官方托管页面）",
		Category:         "平台条款",
		Changelog:        "v1：兔贝（ToolBay）隐私保护政策（2026-12-05.5）",
		Visibility:       "private",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		AllowIndex:       &allowFalse,
		SourceType:       "seed",
		HTMLBytes:        privacyHTML,
		Activate:         true,
	}, official); err != nil {
		return err
	}

	return nil
}
