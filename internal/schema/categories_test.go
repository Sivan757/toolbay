package schema

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/config"
)

func TestNormalizeCategoryAndBuckets(t *testing.T) {
	cases := []struct {
		in     string
		want   string
		bucket string
	}{
		{"", "", CategoryEfficiency},
		{"   ", "", CategoryEfficiency},
		{"效率工具", CategoryEfficiency, CategoryEfficiency},
		{"开发工具", CategoryEfficiency, CategoryEfficiency},
		{"AI 创作", CategoryEfficiency, CategoryEfficiency},
		{"AI创作", CategoryEfficiency, CategoryEfficiency},
		{"Operations", CategoryEfficiency, CategoryEfficiency},
		{"团队协作", CategoryCollab, CategoryCollab},
		{"创意设计", CategoryCreative, CategoryCreative},
		{"音乐创作", CategoryCreative, CategoryCreative},
		{"文化旅游", CategoryCreative, CategoryCreative},
		{"活动互动", CategoryInteractive, CategoryInteractive},
		{"游戏", CategoryInteractive, CategoryInteractive},
		{"官方展示", CategoryOfficial, CategoryOfficial},
		{"能力演示", CategoryOfficial, CategoryOfficial},
		{"平台条款", CategoryLegal, CategoryOther},
		{"财务报表", "财务报表", CategoryOther},
		{"其他", CategoryOther, CategoryOther},
	}

	for _, tc := range cases {
		if got := NormalizeCategory(tc.in); got != tc.want {
			t.Errorf("NormalizeCategory(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := CategoryFilterBucket(tc.in); got != tc.bucket {
			t.Errorf("CategoryFilterBucket(%q) = %q, want %q", tc.in, got, tc.bucket)
		}
	}
}

func TestMigrateNormalizeCategoriesIdempotent(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		AdminEmail:    "admin@example.com",
		AdminPassword: "password123456",
		Secret:        "test-secret-key-at-least-32-bytes-long",
	}
	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}

	toolsCol, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		t.Fatalf("find tb_tools: %v", err)
	}
	wsCol, err := app.FindCollectionByNameOrId(ColWorkspaces)
	if err != nil {
		t.Fatalf("find tb_workspaces: %v", err)
	}
	ws := core.NewRecord(wsCol)
	ws.Set("slug", "cat-ws")
	ws.Set("name", "Cat WS")
	ws.Set("kind", "team")
	if err := app.Save(ws); err != nil {
		t.Fatalf("save workspace: %v", err)
	}

	seedRows := []struct {
		slug string
		cat  string
		want string
	}{
		{"t-eff", "效率工具", CategoryEfficiency},
		{"t-dev", "开发工具", CategoryEfficiency},
		{"t-ai", "AI 创作", CategoryEfficiency},
		{"t-collab", "团队协作", CategoryCollab},
		{"t-music", "音乐创作", CategoryCreative},
		{"t-travel", "文化旅游", CategoryCreative},
		{"t-game", "游戏", CategoryInteractive},
		{"t-official", "官方展示", CategoryOfficial},
		{"t-lab", "能力演示", CategoryOfficial},
		{"t-legal", "平台条款", CategoryLegal},
		{"t-empty", "", ""},
		{"t-custom", "财务报表", "财务报表"},
	}
	for _, r := range seedRows {
		rec := core.NewRecord(toolsCol)
		rec.Set("slug", r.slug)
		rec.Set("name", r.slug)
		rec.Set("category", r.cat)
		rec.Set("workspace_id", ws.Id)
		rec.Set("visibility", "public")
		if err := app.Save(rec); err != nil {
			t.Fatalf("save tool %s: %v", r.slug, err)
		}
	}

	// Migration ran once during EnsureSchema on empty table; invoke directly to simulate upgrade of legacy rows.
	if err := MigrateNormalizeCategories(app); err != nil {
		t.Fatalf("first MigrateNormalizeCategories: %v", err)
	}
	// Idempotent second run.
	if err := MigrateNormalizeCategories(app); err != nil {
		t.Fatalf("second MigrateNormalizeCategories: %v", err)
	}

	for _, r := range seedRows {
		rec, err := app.FindFirstRecordByFilter(ColTools, "slug = {:s}", map[string]any{"s": r.slug})
		if err != nil {
			t.Fatalf("reload %s: %v", r.slug, err)
		}
		if got := rec.GetString("category"); got != r.want {
			t.Errorf("tool %s category = %q, want %q", r.slug, got, r.want)
		}
	}

	applied, err := IsMigrationApplied(app, MigrationVersionNormalizeCategories)
	if err != nil || !applied {
		t.Fatalf("expected migration v%d applied=%v err=%v", MigrationVersionNormalizeCategories, applied, err)
	}
}
