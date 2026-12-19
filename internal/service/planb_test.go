package service

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
)

func buildTestZIP(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestQueryRowsFilteringSearchSortAndPagination(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User1", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "issue-tracker",
		Name:       "Issue Tracker",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>tracker</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish: %v", err)
	}

	rowsToAdd := []map[string]any{
		{"title": "Fix login bug", "status": "open", "priority": 1, "done": false},
		{"title": "Add dark mode", "status": "open", "priority": 2, "done": false},
		{"title": "Update docs", "status": "closed", "priority": 1, "done": true},
		{"title": "Refactor LOGIN flow", "status": "open", "priority": 1, "done": false},
	}
	for _, r := range rowsToAdd {
		if _, err := svc.AddRow("issue-tracker", "issues", r, "u1"); err != nil {
			t.Fatalf("add row: %v", err)
		}
		time.Sleep(12 * time.Millisecond)
	}

	// Filter with where (string + int + bool)
	openP1, total, err := svc.QueryRows("issue-tracker", "issues", RowQueryOptions{
		Where: map[string]string{"status": "open", "priority": "1", "done": "false"},
		Sort:  "created",
	})
	if err != nil {
		t.Fatalf("query where: %v", err)
	}
	if total != 2 || len(openP1) != 2 {
		t.Fatalf("expected 2 open p1 rows, got total=%d len=%d", total, len(openP1))
	}
	if openP1[0].Data["title"] != "Fix login bug" || openP1[1].Data["title"] != "Refactor LOGIN flow" {
		t.Fatalf("unexpected ascending created order: %+v", openP1)
	}

	// Case-insensitive search q
	loginRows, totalLogin, err := svc.QueryRows("issue-tracker", "issues", RowQueryOptions{
		Query: "login",
		Sort:  "-created",
	})
	if err != nil {
		t.Fatalf("query q: %v", err)
	}
	if totalLogin != 2 || len(loginRows) != 2 {
		t.Fatalf("expected 2 login matches, got total=%d len=%d", totalLogin, len(loginRows))
	}
	if loginRows[0].Data["title"] != "Refactor LOGIN flow" {
		t.Fatalf("expected newest match first, got %v", loginRows[0].Data["title"])
	}

	// Offset / Limit pagination preserves total filtered count
	page, pageTotal, err := svc.QueryRows("issue-tracker", "issues", RowQueryOptions{
		Where:  map[string]string{"status": "open"},
		Sort:   "created",
		Limit:  1,
		Offset: 1,
	})
	if err != nil {
		t.Fatalf("query paginated: %v", err)
	}
	if pageTotal != 3 || len(page) != 1 || page[0].Data["title"] != "Add dark mode" {
		t.Fatalf("unexpected pagination result: total=%d page=%+v", pageTotal, page)
	}

	// Invalid sort fails validation
	if _, _, err := svc.QueryRows("issue-tracker", "issues", RowQueryOptions{Sort: "title"}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid sort, got %v", err)
	}
}

func TestUpdateRowWithOptionsOptimisticConcurrencyAndRace(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User1", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "race-app",
		Name:       "Race App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>race</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish: %v", err)
	}

	row, err := svc.AddRow("race-app", "tasks", map[string]any{"status": "open", "assignee": ""}, "u1")
	if err != nil {
		t.Fatalf("add row: %v", err)
	}

	// Stale expected_updated must return ErrConflict
	if _, err := svc.UpdateRowWithOptions("race-app", "tasks", row.ID, UpdateRowOptions{
		Patch:           map[string]any{"status": "done"},
		ExpectedUpdated: "1999-01-01 00:00:00.000Z",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for stale expected_updated, got %v", err)
	}

	// Matching expected_updated succeeds
	time.Sleep(15 * time.Millisecond)
	updated, err := svc.UpdateRowWithOptions("race-app", "tasks", row.ID, UpdateRowOptions{
		Patch:           map[string]any{"note": "v2"},
		ExpectedUpdated: row.Updated,
	})
	if err != nil {
		t.Fatalf("expected matching expected_updated to succeed: %v", err)
	}

	// Concurrent race: 8 workers try to claim the same open task using Expect={"status":"open"}
	const workers = 8
	var wg sync.WaitGroup
	var wins atomic.Int32
	var conflicts atomic.Int32

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, uErr := svc.UpdateRowWithOptions("race-app", "tasks", updated.ID, UpdateRowOptions{
				Patch:  map[string]any{"status": "in_progress", "assignee": fmt.Sprintf("agent-%d", idx)},
				Expect: map[string]any{"status": "open"},
			})
			if uErr == nil {
				wins.Add(1)
			} else if errors.Is(uErr, ErrConflict) {
				conflicts.Add(1)
			} else {
				t.Errorf("unexpected error in race worker %d: %v", idx, uErr)
			}
		}(i)
	}
	wg.Wait()

	if wins.Load() != 1 || conflicts.Load() != workers-1 {
		t.Fatalf("expected exactly 1 win and %d conflicts, got wins=%d conflicts=%d", workers-1, wins.Load(), conflicts.Load())
	}
}

func TestAppAPISpecExtractionValidationActionsAndOpenAPI(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User1", Role: "user"}

	specJSON := `{
		"version": "1.0",
		"title": "Board API",
		"description": "Manage team tasks",
		"actions": [
			{
				"name": "list_open",
				"title": "List Open Tasks",
				"kind": "list_rows",
				"table": "tasks",
				"fixed": {"status": "open"},
				"params": [
					{"name": "q", "type": "string", "description": "Search text"}
				]
			},
			{
				"name": "create_task",
				"title": "Create Task",
				"kind": "create_row",
				"table": "tasks",
				"defaults": {"priority": 2},
				"fixed": {"status": "open"},
				"params": [
					{"name": "title", "type": "string", "required": true},
					{"name": "priority", "type": "integer", "enum": [1, 2, 3]}
				]
			},
			{
				"name": "claim_task",
				"title": "Claim Open Task",
				"kind": "update_row",
				"table": "tasks",
				"fixed": {"status": "in_progress"},
				"expect": {"status": "open"},
				"allow_expected_updated": true,
				"params": [
					{"name": "id", "type": "string", "required": true},
					{"name": "assignee", "type": "string", "required": true}
				]
			},
			{
				"name": "set_board_title",
				"kind": "set_kv",
				"key": "board_title",
				"params": [{"name": "value", "type": "string", "required": true}]
			},
			{
				"name": "get_board_title",
				"kind": "get_kv",
				"key": "board_title"
			}
		]
	}`

	// 1. ZIP auto-extraction from single top-level wrapper folder dist/toolbay.api.json
	zipBytes := buildTestZIP(t, map[string]string{
		"dist/index.html":       "<html><body>zip app</body></html>",
		"dist/toolbay.api.json": specJSON,
	})
	zipTool, _, err := svc.Publish(PublishInput{
		Slug:       "zip-board",
		Name:       "Zip Board",
		Visibility: "public",
		ZIPBytes:   zipBytes,
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish zip with toolbay.api.json: %v", err)
	}
	if !zipTool.HasAPISpec || zipTool.APIActionCount != 5 {
		t.Fatalf("expected has_api_spec=true and api_action_count=5, got %+v", zipTool)
	}

	// 2. HTML <script type="application/toolbay-api+json"> auto-extraction
	htmlWithSpec := fmt.Sprintf(`<html><head><script type="application/toolbay-api+json">%s</script></head><body>html app</body></html>`, specJSON)
	htmlTool, _, err := svc.Publish(PublishInput{
		Slug:       "html-board",
		Name:       "HTML Board",
		Visibility: "public",
		HTMLBytes:  []byte(htmlWithSpec),
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish html with script manifest: %v", err)
	}
	if !htmlTool.HasAPISpec || htmlTool.APIActionCount != 5 {
		t.Fatalf("expected html tool has_api_spec=true and api_action_count=5, got %+v", htmlTool)
	}

	// 3. Invalid manifest fails Publish with ErrValidation
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "bad-board",
		Name:       "Bad Board",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><script type="application/toolbay-api+json">{"actions":[{"name":"Bad-Name","kind":"unknown"}]}</script></html>`),
		Activate:   true,
	}, user); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid embedded api_spec, got %v", err)
	}

	// 4. Execute actions: validation, fixed overrides, precondition conflict, 404 unknown action
	if _, err := svc.ExecuteAppAction("zip-board", "create_task", map[string]any{}, "u1"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation when required param title missing, got %v", err)
	}
	if _, err := svc.ExecuteAppAction("zip-board", "create_task", map[string]any{"title": "T1", "priority": 99}, "u1"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for enum mismatch, got %v", err)
	}

	// Even if caller passes status="closed", fixed={"status":"open"} overrides it!
	createdRes, err := svc.ExecuteAppAction("zip-board", "create_task", map[string]any{
		"title":  "Ship Plan B",
		"status": "closed",
	}, "u1")
	if err != nil {
		t.Fatalf("create_task: %v", err)
	}
	createdRow := createdRes["row"].(*RowDTO)
	if createdRow.Data["status"] != "open" || createdRow.Data["priority"] != float64(2) && createdRow.Data["priority"] != 2 {
		t.Fatalf("expected fixed status=open and default priority=2, got %+v", createdRow.Data)
	}

	// list_open returns the created task
	listRes, err := svc.ExecuteAppAction("zip-board", "list_open", map[string]any{"q": "plan b"}, "u1")
	if err != nil {
		t.Fatalf("list_open: %v", err)
	}
	if listRes["total"] != 1 {
		t.Fatalf("expected 1 open matching task, got %+v", listRes)
	}

	// claim_task succeeds once, then second claim fails with ErrConflict
	claimRes, err := svc.ExecuteAppAction("zip-board", "claim_task", map[string]any{
		"id":       createdRow.ID,
		"assignee": "alice",
	}, "u1")
	if err != nil {
		t.Fatalf("first claim_task: %v", err)
	}
	claimedRow := claimRes["row"].(*RowDTO)
	if claimedRow.Data["status"] != "in_progress" || claimedRow.Data["assignee"] != "alice" {
		t.Fatalf("unexpected claimed row: %+v", claimedRow.Data)
	}

	if _, err := svc.ExecuteAppAction("zip-board", "claim_task", map[string]any{
		"id":       createdRow.ID,
		"assignee": "bob",
	}, "u1"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on second claim, got %v", err)
	}

	// Unknown action returns sql.ErrNoRows (404)
	if _, err := svc.ExecuteAppAction("zip-board", "does_not_exist", nil, "u1"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows for unknown action, got %v", err)
	}

	// KV actions
	if _, err := svc.ExecuteAppAction("zip-board", "set_board_title", map[string]any{"value": "Sprint 42"}, "u1"); err != nil {
		t.Fatalf("set_board_title: %v", err)
	}
	kvRes, err := svc.ExecuteAppAction("zip-board", "get_board_title", nil, "u1")
	if err != nil {
		t.Fatalf("get_board_title: %v", err)
	}
	if kvRes["entry"].(*KVEntry).Value != "Sprint 42" {
		t.Fatalf("unexpected kv result: %+v", kvRes)
	}

	// OpenAPI 3.1.0 generation
	openapiDoc, err := svc.BuildOpenAPI31Spec("zip-board", "https://toolbay.example.com")
	if err != nil {
		t.Fatalf("BuildOpenAPI31Spec: %v", err)
	}
	if openapiDoc["openapi"] != "3.1.0" {
		t.Fatalf("expected openapi 3.1.0, got %v", openapiDoc["openapi"])
	}
	paths := openapiDoc["paths"].(map[string]any)
	if _, ok := paths["/api/v2/apps/zip-board/actions/claim_task"]; !ok {
		t.Fatalf("expected claim_task path in OpenAPI doc, got %+v", paths)
	}
}
