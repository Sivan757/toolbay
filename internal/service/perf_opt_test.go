package service

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
)

func TestFindToolRecordCachedInvalidatesOnMutation(t *testing.T) {
	svc := newTestService(t)
	actor := &auth.Actor{ID: "u-toolcache", Email: "tc@example.com", Name: "TCUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "tc-app",
		Name:       "Tool Cache v1",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>v1</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish v1: %v", err)
	}

	r1, err := svc.FindToolRecordCached("tc-app")
	if err != nil || r1.GetString("name") != "Tool Cache v1" {
		t.Fatalf("FindToolRecordCached v1: rec=%v err=%v", r1, err)
	}
	// Mutating the returned clone must not corrupt the cache.
	r1.Set("name", "MUTATED")
	r2, err := svc.FindToolRecordCached("tc-app")
	if err != nil || r2.GetString("name") != "Tool Cache v1" {
		t.Fatalf("expected isolated clone, got %q err=%v", r2.GetString("name"), err)
	}

	// Publishing v2 bumps catalogVersion and must immediately invalidate the cache.
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "tc-app",
		Name:       "Tool Cache v2",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>v2</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	r3, err := svc.FindToolRecordCached("tc-app")
	if err != nil || r3.GetString("name") != "Tool Cache v2" {
		t.Fatalf("expected invalidated cache to return v2, got %q err=%v", r3.GetString("name"), err)
	}
}

func TestRowCountTrackingAndQueryRowsPaginationParity(t *testing.T) {
	svc := newTestService(t)
	actor := &auth.Actor{ID: "u-rowcnt", Email: "rc@example.com", Name: "RCUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "row-app",
		Name:       "Row App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>rows</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish: %v", err)
	}

	var ids []string
	for i := 0; i < 5; i++ {
		row, err := svc.AddRow("row-app", "items", map[string]any{"idx": i, "label": fmt.Sprintf("item-%d", i)}, actor.Email)
		if err != nil {
			t.Fatalf("AddRow %d: %v", i, err)
		}
		ids = append(ids, row.ID)
	}

	// Single-page query (limit > total): skips COUNT(*).
	rows, total, err := svc.QueryRows("row-app", "items", RowQueryOptions{Limit: 10, Offset: 0})
	if err != nil || total != 5 || len(rows) != 5 {
		t.Fatalf("single-page QueryRows: len=%d total=%d err=%v", len(rows), total, err)
	}

	// Exact page boundary (limit == total): skips COUNT(*).
	rows, total, err = svc.QueryRows("row-app", "items", RowQueryOptions{Limit: 5, Offset: 0})
	if err != nil || total != 5 || len(rows) != 5 {
		t.Fatalf("exact-page QueryRows: len=%d total=%d err=%v", len(rows), total, err)
	}

	// Multi-page query (limit < total): runs COUNT(*) and returns true total.
	rows, total, err = svc.QueryRows("row-app", "items", RowQueryOptions{Limit: 2, Offset: 0})
	if err != nil || total != 5 || len(rows) != 2 {
		t.Fatalf("multi-page QueryRows: len=%d total=%d err=%v", len(rows), total, err)
	}

	// Final partial page (offset=4, limit=2): skips COUNT(*).
	rows, total, err = svc.QueryRows("row-app", "items", RowQueryOptions{Limit: 2, Offset: 4})
	if err != nil || total != 5 || len(rows) != 1 {
		t.Fatalf("final-page QueryRows: len=%d total=%d err=%v", len(rows), total, err)
	}

	// Offset past end: returns empty slice with accurate total.
	rows, total, err = svc.QueryRows("row-app", "items", RowQueryOptions{Limit: 2, Offset: 20})
	if err != nil || total != 5 || len(rows) != 0 {
		t.Fatalf("past-end QueryRows: len=%d total=%d err=%v", len(rows), total, err)
	}

	// Delete one row and confirm cached count stays accurate.
	if err := svc.DeleteRow("row-app", "items", ids[0]); err != nil {
		t.Fatalf("DeleteRow: %v", err)
	}
	cnt, err := svc.getOrLoadRowCount("row-app")
	if err != nil || cnt != 4 {
		t.Fatalf("expected cached row count 4 after DeleteRow, got %d err=%v", cnt, err)
	}

	// ClearTable invalidates cached count.
	deleted, err := svc.ClearTable("row-app", "items")
	if err != nil || deleted != 4 {
		t.Fatalf("ClearTable: deleted=%d err=%v", deleted, err)
	}
	cnt, err = svc.getOrLoadRowCount("row-app")
	if err != nil || cnt != 0 {
		t.Fatalf("expected row count 0 after ClearTable, got %d err=%v", cnt, err)
	}

	// Pre-populate cached count at MaxRowsPerTool and confirm enforcement.
	svc.rowCountsMu.Lock()
	svc.rowCounts["row-app"] = MaxRowsPerTool
	svc.rowCountsMu.Unlock()
	if _, err := svc.AddRow("row-app", "items", map[string]any{"x": 1}, actor.Email); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("expected MaxRowsPerTool error, got %v", err)
	}
	svc.InvalidateRowCount("row-app")
}

func BenchmarkFindToolRecordCached(b *testing.B) {
	svc := newBenchService(b)
	actor := &auth.Actor{ID: "u-bench", Email: "bench@example.com", Name: "BenchUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "bench-tool-cache",
		Name:       "Bench Tool Cache",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>ok</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		b.Fatalf("publish: %v", err)
	}
	if _, err := svc.FindToolRecordCached("bench-tool-cache"); err != nil {
		b.Fatalf("warmup: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.FindToolRecordCached("bench-tool-cache"); err != nil {
			b.Fatalf("FindToolRecordCached: %v", err)
		}
	}
}

func BenchmarkQueryRowsSinglePage(b *testing.B) {
	svc := newBenchService(b)
	actor := &auth.Actor{ID: "u-bench", Email: "bench@example.com", Name: "BenchUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "bench-query-rows",
		Name:       "Bench Query Rows",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>ok</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		b.Fatalf("publish: %v", err)
	}
	for i := 0; i < 40; i++ {
		if _, err := svc.AddRow("bench-query-rows", "items", map[string]any{"idx": i, "title": fmt.Sprintf("row %d", i)}, actor.Email); err != nil {
			b.Fatalf("AddRow %d: %v", i, err)
		}
	}

	opts := RowQueryOptions{Limit: 50, Offset: 0, Sort: "-updated"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, total, err := svc.QueryRows("bench-query-rows", "items", opts)
		if err != nil || total != 40 || len(rows) != 40 {
			b.Fatalf("QueryRows: len=%d total=%d err=%v", len(rows), total, err)
		}
	}
}

func TestStripedRowLocksConcurrentMultiSlug(t *testing.T) {
	svc := newTestService(t)
	actor := &auth.Actor{ID: "u-conc", Email: "conc@example.com", Name: "ConcUser", Role: "user"}

	slugs := []string{"conc-a", "conc-b", "conc-c"}
	for _, sl := range slugs {
		if _, _, err := svc.Publish(PublishInput{
			Slug:       sl,
			Name:       sl,
			Visibility: "public",
			HTMLBytes:  []byte(`<html><body>ok</body></html>`),
			Activate:   true,
		}, actor); err != nil {
			t.Fatalf("publish %s: %v", sl, err)
		}
	}

	const rowsPerSlug = 10
	var wg sync.WaitGroup
	errs := make(chan error, len(slugs)*rowsPerSlug*2)
	for _, sl := range slugs {
		for i := 0; i < rowsPerSlug; i++ {
			wg.Add(1)
			go func(slug string, idx int) {
				defer wg.Done()
				row, err := svc.AddRow(slug, "items", map[string]any{"idx": idx}, actor.Email)
				if err != nil {
					errs <- fmt.Errorf("AddRow %s/%d: %w", slug, idx, err)
					return
				}
				if idx%2 == 0 {
					if err := svc.DeleteRow(slug, "items", row.ID); err != nil {
						errs <- fmt.Errorf("DeleteRow %s/%d: %w", slug, idx, err)
					}
				}
			}(sl, i)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	for _, sl := range slugs {
		rows, total, err := svc.QueryRows(sl, "items", RowQueryOptions{Limit: 50})
		if err != nil {
			t.Fatalf("QueryRows %s: %v", sl, err)
		}
		if total != rowsPerSlug/2 || len(rows) != rowsPerSlug/2 {
			t.Fatalf("%s: expected %d rows, got len=%d total=%d", sl, rowsPerSlug/2, len(rows), total)
		}
		cnt, err := svc.getOrLoadRowCount(sl)
		if err != nil || cnt != rowsPerSlug/2 {
			t.Fatalf("%s: expected cached count %d, got %d err=%v", sl, rowsPerSlug/2, cnt, err)
		}
	}
}

func TestPublicToolsCacheInvalidatesOnMutation(t *testing.T) {
	svc := newTestService(t)
	actor := &auth.Actor{ID: "u-pub", Email: "pub@example.com", Name: "PubUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "pub-cache-a",
		Name:       "Pub A",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>a</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish a: %v", err)
	}

	items1, err := svc.ListTools(nil, "all")
	if err != nil || len(items1) != 1 {
		t.Fatalf("ListTools(nil) initial: len=%d err=%v", len(items1), err)
	}
	// Mutating the returned slice must not corrupt the cached copy.
	items1[0].Name = "MUTATED"

	items2, err := svc.ListTools(nil, "all")
	if err != nil || len(items2) != 1 || items2[0].Name != "Pub A" {
		t.Fatalf("ListTools(nil) cache corruption check: %+v err=%v", items2, err)
	}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "pub-cache-b",
		Name:       "Pub B",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>b</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish b: %v", err)
	}

	items3, err := svc.ListTools(nil, "all")
	if err != nil || len(items3) != 2 {
		t.Fatalf("ListTools(nil) after mutation: len=%d err=%v", len(items3), err)
	}
}

func BenchmarkListToolsPublicCached(b *testing.B) {
	svc := newBenchService(b)
	actor := &auth.Actor{ID: "u-bench", Email: "bench@example.com", Name: "BenchUser", Role: "user"}
	for i := 0; i < 50; i++ {
		slug := fmt.Sprintf("bench-pub-%02d", i)
		if _, _, err := svc.Publish(PublishInput{
			Slug:       slug,
			Name:       fmt.Sprintf("Bench Pub %d", i),
			Category:   "效率工具",
			Visibility: "public",
			HTMLBytes:  []byte(`<html><body>ok</body></html>`),
			Activate:   true,
		}, actor); err != nil {
			b.Fatalf("publish %s: %v", slug, err)
		}
	}
	if _, err := svc.ListTools(nil, "all"); err != nil {
		b.Fatalf("warmup: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items, err := svc.ListTools(nil, "all")
		if err != nil || len(items) != 50 {
			b.Fatalf("ListTools(nil): len=%d err=%v", len(items), err)
		}
	}
}
