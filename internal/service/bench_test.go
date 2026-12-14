package service

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
)

func newBenchService(b *testing.B) *Service {
	b.Helper()
	dir := b.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		b.Fatalf("bootstrap app: %v", err)
	}
	b.Cleanup(func() {
		_ = app.ResetBootstrapState()
	})
	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		b.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		b.Fatalf("cas new: %v", err)
	}
	svc := New(app, casStore)
	svc.ConfigureQuotas(0, 0, false)
	return svc
}

func TestGetVersionCacheInvalidatesOnMutationAndBatchParity(t *testing.T) {
	svc := newTestService(t)
	actor := &auth.Actor{ID: "u-cache", Email: "cache@example.com", Name: "CacheUser", Role: "user"}

	v0 := svc.CatalogVersion()
	if v0 == 0 {
		t.Fatal("expected initial CatalogVersion >= 1")
	}

	_, _, err := svc.Publish(PublishInput{
		Slug:       "cache-demo",
		Name:       "Cache Demo v1",
		Visibility: "public",
		APISpecRaw: `{"actions":[{"name":"list_items","kind":"list_rows","table":"items"}]}`,
		HTMLBytes:  []byte(`<html><body>v1 <script src="https://cdn.example.com/a.js"></script></body></html>`),
		Activate:   true,
	}, actor)
	if err != nil {
		t.Fatalf("publish v1: %v", err)
	}
	if svc.CatalogVersion() <= v0 {
		t.Fatal("expected CatalogVersion to bump on Publish")
	}

	if _, err := svc.SetKV("cache-demo", "theme", "warm", actor.Email); err != nil {
		t.Fatalf("SetKV: %v", err)
	}
	if _, err := svc.AddRow("cache-demo", "items", map[string]any{"name": "one"}, actor.Email); err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	if _, err := svc.CreateFeedback("cache-demo", CreateFeedbackInput{Version: 1, Kind: "idea", Content: "nice"}); err != nil {
		t.Fatalf("CreateFeedback: %v", err)
	}
	svc.RecordPageViewAsync("cache-demo", 1, "visitor-1")
	svc.RecordEventAsync("cache-demo", 1, "click")
	if err := svc.FlushAnalytics(); err != nil {
		t.Fatalf("FlushAnalytics: %v", err)
	}

	// Verify GetTool and ListTools return identical stats via batch queries.
	listed, err := svc.ListTools(actor, "all")
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListTools: len=%d err=%v", len(listed), err)
	}
	single, err := svc.GetTool("cache-demo", actor)
	if err != nil {
		t.Fatalf("GetTool: %v", err)
	}
	if listed[0].KVCount != 1 || listed[0].TableCount != 1 || listed[0].RowCount != 1 ||
		listed[0].Views7d != 1 || listed[0].UV7d != 1 || listed[0].Interactions7d != 1 ||
		listed[0].OpenFeedbackCount != 1 || !listed[0].HasAPISpec || listed[0].APIActionCount != 1 ||
		listed[0].ExternalURLCount != 1 {
		t.Fatalf("unexpected ListTools DTO stats: %+v", listed[0])
	}
	if single.KVCount != listed[0].KVCount || single.RowCount != listed[0].RowCount ||
		single.Views7d != listed[0].Views7d || single.OpenFeedbackCount != listed[0].OpenFeedbackCount ||
		single.APIActionCount != listed[0].APIActionCount {
		t.Fatalf("ListTools vs GetTool mismatch: list=%+v single=%+v", listed[0], single)
	}

	// Populate GetVersion cache and verify mutation invalidates immediately.
	tRec1, vRec1, m1, err := svc.GetVersionAndManifest("cache-demo", 0)
	if err != nil || vRec1.GetInt("version") != 1 || len(m1) != 1 || tRec1.GetString("name") != "Cache Demo v1" {
		t.Fatalf("GetVersionAndManifest v1: err=%v ver=%v", err, vRec1)
	}

	// Publish v2 (activated) -> cache must reflect v2 immediately without waiting for TTL.
	_, _, err = svc.Publish(PublishInput{
		Slug:       "cache-demo",
		Name:       "Cache Demo v2",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>v2</body></html>`),
		Activate:   true,
	}, actor)
	if err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	tRec2, vRec2, _, err := svc.GetVersionAndManifest("cache-demo", 0)
	if err != nil || vRec2.GetInt("version") != 2 || tRec2.GetString("name") != "Cache Demo v2" {
		t.Fatalf("expected immediate cache invalidation to v2, got ver=%d name=%q err=%v", vRec2.GetInt("version"), tRec2.GetString("name"), err)
	}

	// Rollback via ActivateVersion -> cache must reflect v1 immediately.
	if _, err := svc.ActivateVersion("cache-demo", 1, actor); err != nil {
		t.Fatalf("ActivateVersion 1: %v", err)
	}
	_, vRecBack, err := svc.GetVersion("cache-demo", 0)
	if err != nil || vRecBack.GetInt("version") != 1 {
		t.Fatalf("expected immediate cache invalidation on rollback to v1, got ver=%d err=%v", vRecBack.GetInt("version"), err)
	}
}

func BenchmarkListTools50(b *testing.B) {
	svc := newBenchService(b)
	actor := &auth.Actor{ID: "u-bench", Email: "bench@example.com", Name: "BenchUser", Role: "user"}

	for i := 0; i < 50; i++ {
		slug := fmt.Sprintf("bench-tool-%02d", i)
		_, _, err := svc.Publish(PublishInput{
			Slug:       slug,
			Name:       fmt.Sprintf("Bench Tool %d", i),
			Category:   "效率工具",
			Visibility: "public",
			APISpecRaw: `{"actions":[{"name":"list_items","kind":"list_rows","table":"items"}]}`,
			HTMLBytes:  []byte(fmt.Sprintf(`<html><body><h1>Tool %d</h1><script src="https://cdn.example.com/%d.js"></script></body></html>`, i, i)),
			Activate:   true,
		}, actor)
		if err != nil {
			b.Fatalf("publish %s: %v", slug, err)
		}
		if _, err := svc.SetKV(slug, "cfg", map[string]any{"k": i}, actor.Email); err != nil {
			b.Fatalf("SetKV %s: %v", slug, err)
		}
		if _, err := svc.AddRow(slug, "items", map[string]any{"idx": i}, actor.Email); err != nil {
			b.Fatalf("AddRow %s: %v", slug, err)
		}
		svc.RecordPageViewAsync(slug, 1, fmt.Sprintf("v-%d", i))
	}
	if err := svc.FlushAnalytics(); err != nil {
		b.Fatalf("FlushAnalytics: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items, err := svc.ListTools(actor, "all")
		if err != nil {
			b.Fatalf("ListTools: %v", err)
		}
		if len(items) != 50 {
			b.Fatalf("expected 50 tools, got %d", len(items))
		}
	}
}

func BenchmarkGetVersionCached(b *testing.B) {
	svc := newBenchService(b)
	actor := &auth.Actor{ID: "u-bench", Email: "bench@example.com", Name: "BenchUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "bench-cached-ver",
		Name:       "Cached Ver",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>cached</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		b.Fatalf("publish: %v", err)
	}
	if _, _, _, err := svc.GetVersionAndManifest("bench-cached-ver", 0); err != nil {
		b.Fatalf("warmup: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := svc.GetVersionAndManifest("bench-cached-ver", 0); err != nil {
			b.Fatalf("GetVersionAndManifest: %v", err)
		}
	}
}
