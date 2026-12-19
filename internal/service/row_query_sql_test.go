package service

import (
	"errors"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

func TestSQLiteJSONExtractPushdownSemanticsAndSafety(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "u_sql_1", Email: "sql@example.com", Name: "SQLUser", Role: "user"}
	if _, _, err := svc.Publish(PublishInput{
		Slug: "sql-demo", Name: "SQL Demo", Visibility: "public", HTMLBytes: []byte("<html><body>ok</body></html>"), Activate: true,
	}, owner); err != nil {
		t.Fatalf("publish: %v", err)
	}

	fixtures := []map[string]any{
		{"status": "open", "paid": true, "amount": 100, "meta": map[string]any{"region": "gz"}, "note": nil},
		{"status": "open", "paid": false, "amount": 250, "meta": map[string]any{"region": "sz"}, "note": "vip"},
		{"status": "closed", "paid": true, "amount": 50, "meta": map[string]any{"region": "gz"}, "note": "done"},
	}
	for _, f := range fixtures {
		if _, err := svc.AddRow("sql-demo", "orders", f, owner.ID); err != nil {
			t.Fatalf("AddRow: %v", err)
		}
	}

	// 1. Multi-type where (string + bool + nested dot path).
	rows, total, err := svc.QueryRows("sql-demo", "orders", RowQueryOptions{
		Where: map[string]string{"status": "open", "paid": "true", "meta.region": "gz"},
	})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("nested/bool where mismatch: total=%d len=%d err=%v", total, len(rows), err)
	}

	// 2. Numeric where + JSON field sort (-data.amount).
	rows, total, err = svc.QueryRows("sql-demo", "orders", RowQueryOptions{
		Where: map[string]string{"status": "open"},
		Sort:  "-data.amount",
	})
	if err != nil || total != 2 || len(rows) != 2 || rows[0].Data["amount"].(float64) != 250 {
		t.Fatalf("numeric sort mismatch: total=%d rows=%+v err=%v", total, rows, err)
	}

	// 3. Explicit null matching distinguishes JSON null from missing field.
	rows, total, err = svc.QueryRows("sql-demo", "orders", RowQueryOptions{
		Where: map[string]string{"note": "null"},
	})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("null where mismatch: total=%d len=%d err=%v", total, len(rows), err)
	}

	// 4. SQL/JSONPath injection attempts MUST be rejected with ErrValidation.
	for _, badField := range []string{"status') OR 1=1--", "a b", "1bad", "a..b", "status$"} {
		if _, _, err := svc.QueryRows("sql-demo", "orders", RowQueryOptions{Where: map[string]string{badField: "open"}}); !errors.Is(err, ErrValidation) {
			t.Fatalf("expected ErrValidation for unsafe field %q, got %v", badField, err)
		}
	}
}

func TestSQLiteJSONExtract50kRowsLatencyAndConstantMemory(t *testing.T) {
	svc := newTestService(t)
	app := svc.App()

	// Bulk-insert 50,000 rows inside a single SQLite transaction.
	const totalRows = 50000
	statuses := []string{"pending", "paid", "shipped", "cancelled", "vip_priority"}
	if err := app.RunInTransaction(func(txApp core.App) error {
		// Create expression index matching common json_extract filter column.
		if _, err := txApp.DB().NewQuery("CREATE INDEX IF NOT EXISTS idx_tb_rows_test_status ON tb_rows(tool_slug, table_name, json_extract(data, '$.status'), created DESC)").Execute(); err != nil {
			return err
		}
		stmt := txApp.DB().NewQuery("INSERT INTO " + schema.ColRows + " (id, tool_id, tool_slug, table_name, data, created_by, created, updated) VALUES ({:id}, {:tid}, {:slug}, {:tbl}, {:data}, {:cb}, {:ts}, {:ts})")
		for i := 0; i < totalRows; i++ {
			st := statuses[i%len(statuses)]
			if i%1000 == 0 {
				st = "target_rare"
			}
			payload := fmt.Sprintf(`{"status":"%s","seq":%d,"score":%d}`, st, i, i%100)
			ts := fmt.Sprintf("2026-12-20 00:%02d:%02d.%03dZ", (i/60000)%60, (i/1000)%60, i%1000)
			if _, err := stmt.Bind(dbx.Params{
				"id":   fmt.Sprintf("r%06d", i),
				"tid":  "tool_50k",
				"slug": "perf-50k",
				"tbl":  "orders",
				"data": payload,
				"cb":   "bench",
				"ts":   ts,
			}).Execute(); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("bulk insert 50k rows: %v", err)
	}

	// Warm up query planner once, then measure latency & heap allocations for paginated filtered query.
	_, _, err := svc.QueryRows("perf-50k", "orders", RowQueryOptions{
		Where: map[string]string{"status": "target_rare"}, Limit: 20, Offset: 10,
	})
	if err != nil {
		t.Fatalf("warmup QueryRows: %v", err)
	}

	runtime.GC()
	var mBefore, mAfter runtime.MemStats
	runtime.ReadMemStats(&mBefore)
	start := time.Now()
	rows, total, err := svc.QueryRows("perf-50k", "orders", RowQueryOptions{
		Where:  map[string]string{"status": "target_rare"},
		Sort:   "-created",
		Limit:  20,
		Offset: 10,
	})
	elapsed := time.Since(start)
	runtime.ReadMemStats(&mAfter)

	if err != nil {
		t.Fatalf("QueryRows 50k: %v", err)
	}
	if total != 50 || len(rows) != 20 {
		t.Fatalf("expected total=50 page=20, got total=%d len=%d", total, len(rows))
	}
	allocBytes := mAfter.TotalAlloc - mBefore.TotalAlloc
	t.Logf("50,000-row json_extract filtered page(20) elapsed=%v heap_alloc=%d bytes", elapsed, allocBytes)
	if elapsed > 15*time.Millisecond {
		t.Fatalf("expected 50k-row filtered query < 15ms, got %v", elapsed)
	}
	// 20 small JSON rows should allocate well under 512 KB (compared to tens of MB if scanning 50k rows in Go).
	if allocBytes > 512*1024 {
		t.Fatalf("expected O(limit) heap allocation (<512KB), got %d bytes", allocBytes)
	}
}
