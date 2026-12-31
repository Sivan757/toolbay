package service

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

func TestWorkspaceStorageSummaryAndBindings(t *testing.T) {
	svc := newTestService(t)
	app := svc.App()
	owner := &auth.Actor{ID: "ws-stor-owner", Email: "ws-stor-owner@example.com", Name: "Owner"}
	outsider := &auth.Actor{ID: "ws-stor-outsider", Email: "ws-stor-outsider@example.com", Name: "Outsider"}
	_, _ = svc.EnsureUserProfile(owner, "")
	_, _ = svc.EnsureUserProfile(outsider, "")

	ws, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "stor-team", Name: "Storage Team"}, owner)
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	maxTools := 2
	maxVers := 5
	maxBlob := int64(2 * 1024 * 1024)
	if _, err := svc.UpdateWorkspaceQuota(ws.ID, UpdateWorkspaceQuotaInput{
		MaxTools:     &maxTools,
		MaxVersions:  &maxVers,
		MaxBlobBytes: &maxBlob,
	}); err != nil {
		t.Fatalf("UpdateWorkspaceQuota: %v", err)
	}

	pngBytes := makeTestPNG(t, 120, 80)
	// App A: larger (with thumbnail, KV, rows)
	toolA, _, err := svc.Publish(PublishInput{
		Slug:           "stor-app-a",
		Name:           "App A",
		Visibility:     "public",
		WorkspaceID:    ws.ID,
		ThumbnailBytes: pngBytes,
		HTMLBytes:      []byte("<html><body>" + string(bytes.Repeat([]byte("A"), 2000)) + "</body></html>"),
		Activate:       true,
	}, owner)
	if err != nil {
		t.Fatalf("publish app A: %v", err)
	}
	if !toolA.HasCurrentThumbnail || toolA.ThumbnailVersion != 1 {
		t.Fatalf("expected app A v1 HasCurrentThumbnail=true ThumbnailVersion=1, got %+v", toolA)
	}

	// Publish v2 without thumbnail -> HasCurrentThumbnail must be false while fallback ThumbnailTag stays set
	toolAV2, _, err := svc.Publish(PublishInput{
		Slug:        "stor-app-a",
		Name:        "App A",
		Visibility:  "public",
		WorkspaceID: ws.ID,
		HTMLBytes:   []byte("<html><body>" + string(bytes.Repeat([]byte("B"), 2400)) + "</body></html>"),
		Activate:    true,
	}, owner)
	if err != nil {
		t.Fatalf("publish app A v2: %v", err)
	}
	if toolAV2.HasCurrentThumbnail || toolAV2.ThumbnailVersion != 0 {
		t.Fatalf("expected app A v2 HasCurrentThumbnail=false, got %+v", toolAV2)
	}
	if !toolAV2.HasCustomThumbnail || toolAV2.ThumbnailTag != toolA.ThumbnailTag {
		t.Fatalf("expected app A v2 to retain fallback thumbnail tag %q, got %+v", toolA.ThumbnailTag, toolAV2)
	}

	// Add KV + Rows to App A
	if _, err := svc.SetKV("stor-app-a", "cfg", json.RawMessage(`{"theme":"porcelain"}`), "owner"); err != nil {
		t.Fatalf("SetKV: %v", err)
	}
	if _, err := svc.AddRow("stor-app-a", "items", map[string]any{"title": "hello world"}, "owner"); err != nil {
		t.Fatalf("AddRow: %v", err)
	}

	// App B: smaller, kv_readonly
	kvRO := true
	if _, _, err := svc.Publish(PublishInput{
		Slug:        "stor-app-b",
		Name:        "App B",
		Visibility:  "private",
		WorkspaceID: ws.ID,
		KVReadOnly:  &kvRO,
		HTMLBytes:   []byte("<html><body>small</body></html>"),
		Activate:    true,
	}, owner); err != nil {
		t.Fatalf("publish app B: %v", err)
	}

	// Create workspace-bound API token
	tokRes, err := svc.CreateAPITokenWithWorkspace("CI Bot", []string{"read", "deploy"}, []string{"stor-app-a"}, ws.ID, owner)
	if err != nil {
		t.Fatalf("CreateAPITokenWithWorkspace: %v", err)
	}

	// Create connection & notify rule bound to App A
	connCol, err := app.FindCollectionByNameOrId(schema.ColConnections)
	if err != nil {
		t.Fatalf("find connections col: %v", err)
	}
	connRec := core.NewRecord(connCol)
	connRec.Set("name", "Team Feishu")
	connRec.Set("scope", "workspace")
	connRec.Set("workspace_id", ws.ID)
	connRec.Set("owner_id", owner.ID)
	connRec.Set("provider_type", "feishu_webhook")
	connRec.Set("config_enc", "enc")
	connRec.Set("enabled", true)
	if err := app.Save(connRec); err != nil {
		t.Fatalf("save conn: %v", err)
	}

	ruleCol, err := app.FindCollectionByNameOrId(schema.ColNotifyRules)
	if err != nil {
		t.Fatalf("find notify rules col: %v", err)
	}
	ruleRec := core.NewRecord(ruleCol)
	ruleRec.Set("tool_id", toolA.ID)
	ruleRec.Set("tool_slug", toolA.Slug)
	ruleRec.Set("workspace_id", ws.ID)
	ruleRec.Set("connection_id", connRec.Id)
	ruleRec.Set("name", "Publish Alert")
	ruleRec.Set("enabled", true)
	ruleRec.Set("trigger_type", "event")
	ruleRec.Set("last_status", "ok")
	if err := app.Save(ruleRec); err != nil {
		t.Fatalf("save rule: %v", err)
	}

	// Outsider must be forbidden
	if _, err := svc.GetWorkspaceStorage(ws.ID, outsider); err != ErrForbidden {
		t.Fatalf("expected ErrForbidden for outsider, got %v", err)
	}

	// Owner lookup by slug works
	sum, err := svc.GetWorkspaceStorage("stor-team", owner)
	if err != nil {
		t.Fatalf("GetWorkspaceStorage: %v", err)
	}
	if sum.WorkspaceID != ws.ID || sum.WorkspaceSlug != "stor-team" || sum.WorkspaceName != "Storage Team" {
		t.Fatalf("unexpected workspace header: %+v", sum)
	}
	if len(sum.Apps) != 2 || sum.Apps[0].Slug != "stor-app-a" || sum.Apps[1].Slug != "stor-app-b" {
		t.Fatalf("expected apps sorted desc by total_bytes [a, b], got %+v", sum.Apps)
	}
	appA := sum.Apps[0]
	if appA.VersionCount != 2 || appA.CASBytes <= 0 || appA.KVBytes <= 0 || appA.RowsBytes <= 0 || appA.ThumbnailBytes != int64(len(pngBytes)) {
		t.Fatalf("unexpected app A storage breakdown: %+v (png=%d)", appA, len(pngBytes))
	}
	if appA.HasCurrentThumbnail {
		t.Fatalf("expected app A active v2 HasCurrentThumbnail=false")
	}
	if sum.Totals.ToolCount != 2 || sum.Totals.VersionCount != 3 || sum.Totals.KVCount != 1 || sum.Totals.RowCount != 1 {
		t.Fatalf("unexpected totals: %+v", sum.Totals)
	}
	if sum.Totals.TotalBytes != sum.Apps[0].TotalBytes+sum.Apps[1].TotalBytes {
		t.Fatalf("totals mismatch: %+v vs apps %+v", sum.Totals, sum.Apps)
	}
	if sum.Quotas.MaxTools != 2 || sum.Quotas.MaxVersions != 5 || sum.Quotas.MaxBlobBytes != maxBlob {
		t.Fatalf("unexpected quotas: %+v", sum.Quotas)
	}
	if !sum.Quotas.ToolsLimitReached || !sum.Quotas.WritePauseHint || sum.Quotas.ReadOnlyAppCount != 1 {
		t.Fatalf("expected limit reached + write_pause_hint + readonly_app_count=1, got %+v", sum.Quotas)
	}
	if len(sum.Bindings.APITokens) != 1 || sum.Bindings.APITokens[0].ID != tokRes.Token.ID || sum.Bindings.APITokens[0].Name != "CI Bot" {
		t.Fatalf("unexpected bound tokens: %+v", sum.Bindings.APITokens)
	}
	if len(sum.Bindings.NotifyRules) != 1 || sum.Bindings.NotifyRules[0].ConnectionName != "Team Feishu" || sum.Bindings.NotifyRules[0].ToolSlug != "stor-app-a" {
		t.Fatalf("unexpected bound notify rules: %+v", sum.Bindings.NotifyRules)
	}
}

func TestOptimizeThumbnailImage(t *testing.T) {
	// Small PNG untouched
	smallPNG := makeTestPNG(t, 120, 80)
	outSmall, mimeSmall := optimizeThumbnailImage(smallPNG, "image/png")
	if mimeSmall != "image/png" || !bytes.Equal(outSmall, smallPNG) {
		t.Fatalf("expected small PNG untouched, got mime=%s len=%d vs %d", mimeSmall, len(outSmall), len(smallPNG))
	}

	// WebP untouched even if > 120 KB
	bigWebP := make([]byte, 140*1024)
	outWebP, mimeWebP := optimizeThumbnailImage(bigWebP, "image/webp")
	if mimeWebP != "image/webp" || len(outWebP) != len(bigWebP) {
		t.Fatalf("expected WebP untouched, got mime=%s len=%d", mimeWebP, len(outWebP))
	}

	// Large noisy 1280x720 PNG (> 120 KB) -> resized to 960px wide JPEG strictly smaller
	rng := rand.New(rand.NewSource(42))
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := 0; y < 720; y++ {
		for x := 0; x < 1280; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x + rng.Intn(80)) % 256),
				G: uint8((y + rng.Intn(80)) % 256),
				B: uint8((x ^ y + rng.Intn(80)) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode noisy png: %v", err)
	}
	if buf.Len() <= thumbnailOptimizeThresholdBytes {
		t.Fatalf("expected noisy png > %d bytes, got %d", thumbnailOptimizeThresholdBytes, buf.Len())
	}
	opt, optMime := optimizeThumbnailImage(buf.Bytes(), "image/png")
	if optMime != "image/jpeg" || len(opt) >= buf.Len() {
		t.Fatalf("expected optimized smaller JPEG, got mime=%s orig=%d opt=%d", optMime, buf.Len(), len(opt))
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(opt))
	if err != nil {
		t.Fatalf("decode optimized jpeg: %v", err)
	}
	if cfg.Width != 960 || cfg.Height != 540 {
		t.Fatalf("expected resized 960x540, got %dx%d", cfg.Width, cfg.Height)
	}
}

func TestPruneAuxLogs(t *testing.T) {
	svc := newTestService(t)
	app := svc.App()
	auxDB := app.AuxDB()

	oldTS := time.Now().UTC().Add(-10 * 24 * time.Hour).Format(types.DefaultDateLayout)
	for i := 0; i < 3; i++ {
		if _, err := auxDB.NewQuery(
			"INSERT INTO _logs (id, level, message, data, created) VALUES ({:id}, 0, 'old', '{}', {:created})",
		).Bind(dbx.Params{"id": fmt.Sprintf("old-%d", i), "created": oldTS}).Execute(); err != nil {
			t.Fatalf("insert old log: %v", err)
		}
	}
	for i := 0; i < 8; i++ {
		ts := time.Now().UTC().Add(-time.Duration(10-i) * time.Minute).Format(types.DefaultDateLayout)
		if _, err := auxDB.NewQuery(
			"INSERT INTO _logs (id, level, message, data, created) VALUES ({:id}, 0, 'recent', '{}', {:created})",
		).Bind(dbx.Params{"id": fmt.Sprintf("rec-%d", i), "created": ts}).Execute(); err != nil {
			t.Fatalf("insert recent log: %v", err)
		}
	}

	// Prune > 7 days and cap to 5 most recent rows -> deletes 3 old + 3 oldest recent = 6
	pruned, err := svc.PruneAuxLogs(7*24*time.Hour, 5)
	if err != nil {
		t.Fatalf("PruneAuxLogs: %v", err)
	}
	if pruned != 6 {
		t.Fatalf("expected 6 pruned logs, got %d", pruned)
	}
	var remaining int
	if err := auxDB.NewQuery("SELECT COUNT(*) FROM _logs").Row(&remaining); err != nil {
		t.Fatalf("count remaining logs: %v", err)
	}
	if remaining != 5 {
		t.Fatalf("expected 5 remaining logs, got %d", remaining)
	}
	var oldestKept string
	if err := auxDB.NewQuery("SELECT id FROM _logs ORDER BY created ASC, rowid ASC LIMIT 1").Row(&oldestKept); err != nil {
		t.Fatalf("oldest kept: %v", err)
	}
	if oldestKept != "rec-3" {
		t.Fatalf("expected oldest kept log to be rec-3, got %s", oldestKept)
	}
}

func makeTestZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestWorkspaceStoragePhysicalCASAndThumbnailDedup(t *testing.T) {
	svc := newTestService(t)
	app := svc.App()
	owner := &auth.Actor{ID: "ws-dedup-owner", Email: "ws-dedup@example.com", Name: "DedupOwner"}
	_, _ = svc.EnsureUserProfile(owner, "")

	ws, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "dedup-ws", Name: "Dedup WS"}, owner)
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	sharedJS := string(bytes.Repeat([]byte("S"), 4000))
	indexV1 := "<html><body>v1</body></html>"
	indexV2 := "<html><body>v2-updated</body></html>"
	indexB := "<html><body>app-b</body></html>"
	thumbPNG := makeTestPNG(t, 100, 60)

	// App A v1: indexV1 + sharedJS + thumbPNG
	if _, _, err := svc.Publish(PublishInput{
		Slug:           "dedup-a",
		Name:           "Dedup A",
		Visibility:     "public",
		WorkspaceID:    ws.ID,
		ThumbnailBytes: thumbPNG,
		ZIPBytes: makeTestZipBytes(t, map[string]string{
			"index.html": indexV1,
			"vendor.js":  sharedJS,
		}),
		Activate: true,
	}, owner); err != nil {
		t.Fatalf("publish dedup-a v1: %v", err)
	}

	// App A v2: indexV2 + identical sharedJS (must NOT double count sharedJS)
	if _, _, err := svc.Publish(PublishInput{
		Slug:        "dedup-a",
		Name:        "Dedup A",
		Visibility:  "public",
		WorkspaceID: ws.ID,
		ZIPBytes: makeTestZipBytes(t, map[string]string{
			"index.html": indexV2,
			"vendor.js":  sharedJS,
		}),
		Activate: true,
	}, owner); err != nil {
		t.Fatalf("publish dedup-a v2: %v", err)
	}

	// App B v1: indexB + identical sharedJS + identical thumbPNG
	if _, _, err := svc.Publish(PublishInput{
		Slug:           "dedup-b",
		Name:           "Dedup B",
		Visibility:     "public",
		WorkspaceID:    ws.ID,
		ThumbnailBytes: thumbPNG,
		ZIPBytes: makeTestZipBytes(t, map[string]string{
			"index.html": indexB,
			"vendor.js":  sharedJS,
		}),
		Activate: true,
	}, owner); err != nil {
		t.Fatalf("publish dedup-b v1: %v", err)
	}

	// App C: corrupt/empty manifest fallback uses total_bytes
	if _, _, err := svc.Publish(PublishInput{
		Slug:        "dedup-c",
		Name:        "Dedup C",
		Visibility:  "private",
		WorkspaceID: ws.ID,
		HTMLBytes:   []byte("<html><body>fallback</body></html>"),
		Activate:    true,
	}, owner); err != nil {
		t.Fatalf("publish dedup-c: %v", err)
	}
	verC, err := app.FindFirstRecordByFilter(schema.ColVersions, "tool_slug = 'dedup-c' && version = 1", nil)
	if err != nil {
		t.Fatalf("find dedup-c v1: %v", err)
	}
	verC.Set("manifest", map[string]any{})
	verC.Set("total_bytes", 1234)
	if err := app.Save(verC); err != nil {
		t.Fatalf("save dedup-c empty manifest: %v", err)
	}

	sum, err := svc.GetWorkspaceStorage(ws.ID, owner)
	if err != nil {
		t.Fatalf("GetWorkspaceStorage: %v", err)
	}
	bySlug := make(map[string]WorkspaceStorageAppDTO, len(sum.Apps))
	for _, a := range sum.Apps {
		bySlug[a.Slug] = a
	}

	wantAppACAS := int64(len(indexV1) + len(indexV2) + len(sharedJS))
	wantAppBCAS := int64(len(indexB) + len(sharedJS))
	wantAppCCAS := int64(1234)
	wantTotalCAS := int64(len(indexV1)+len(indexV2)+len(indexB)+len(sharedJS)) + wantAppCCAS
	wantThumb := int64(len(thumbPNG))

	if bySlug["dedup-a"].CASBytes != wantAppACAS {
		t.Fatalf("dedup-a cas_bytes = %d, want %d (shared vendor.js must be deduped across versions)", bySlug["dedup-a"].CASBytes, wantAppACAS)
	}
	if bySlug["dedup-b"].CASBytes != wantAppBCAS {
		t.Fatalf("dedup-b cas_bytes = %d, want %d", bySlug["dedup-b"].CASBytes, wantAppBCAS)
	}
	if bySlug["dedup-c"].CASBytes != wantAppCCAS {
		t.Fatalf("dedup-c cas_bytes = %d, want %d (empty manifest fallback)", bySlug["dedup-c"].CASBytes, wantAppCCAS)
	}
	if sum.Totals.CASBytes != wantTotalCAS {
		t.Fatalf("totals.cas_bytes = %d, want %d (shared vendor.js must be deduped workspace-wide)", sum.Totals.CASBytes, wantTotalCAS)
	}
	if sum.Totals.ThumbnailBytes != wantThumb {
		t.Fatalf("totals.thumbnail_bytes = %d, want %d (shared thumbnail must be deduped workspace-wide)", sum.Totals.ThumbnailBytes, wantThumb)
	}
	if sum.Totals.TotalBytes != sum.Totals.CASBytes+sum.Totals.KVBytes+sum.Totals.RowsBytes+sum.Totals.BlobBytes+sum.Totals.ThumbnailBytes {
		t.Fatalf("totals.total_bytes mismatch: %+v", sum.Totals)
	}
}

func TestToolDTOThumbnailVersionOmissionAndCrossOriginIsolated(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "coi-owner", Email: "coi-owner@example.com", Name: "COIOwner"}
	_, _ = svc.EnsureUserProfile(owner, "")

	thumbPNG := makeTestPNG(t, 80, 60)
	v1, _, err := svc.Publish(PublishInput{
		Slug:           "dto-check-app",
		Name:           "DTO Check",
		Visibility:     "public",
		ThumbnailBytes: thumbPNG,
		HTMLBytes:      []byte("<html><body>v1</body></html>"),
		Activate:       true,
	}, owner)
	if err != nil {
		t.Fatalf("publish v1: %v", err)
	}
	if v1.CrossOriginIsolated {
		t.Fatal("expected cross_origin_isolated default false")
	}
	if v1.AllowMicrophone {
		t.Fatal("expected allow_microphone default false")
	}
	rawV1, err := json.Marshal(v1)
	if err != nil {
		t.Fatalf("marshal v1: %v", err)
	}
	var mapV1 map[string]any
	_ = json.Unmarshal(rawV1, &mapV1)
	if mapV1["has_current_thumbnail"] != true || mapV1["thumbnail_version"] != float64(1) {
		t.Fatalf("expected thumbnail_version=1 in JSON when has_current_thumbnail=true, got %s", rawV1)
	}

	// Publish v2 without thumbnail -> thumbnail_version must be omitted from JSON.
	v2, _, err := svc.Publish(PublishInput{
		Slug:       "dto-check-app",
		Name:       "DTO Check",
		Visibility: "public",
		HTMLBytes:  []byte("<html><body>v2</body></html>"),
		Activate:   true,
	}, owner)
	if err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	rawV2, err := json.Marshal(v2)
	if err != nil {
		t.Fatalf("marshal v2: %v", err)
	}
	var mapV2 map[string]any
	_ = json.Unmarshal(rawV2, &mapV2)
	if mapV2["has_current_thumbnail"] != false {
		t.Fatalf("expected has_current_thumbnail=false, got %s", rawV2)
	}
	if _, exists := mapV2["thumbnail_version"]; exists {
		t.Fatalf("expected thumbnail_version to be omitted from JSON when has_current_thumbnail=false, got %s", rawV2)
	}

	// Toggle cross_origin_isolated and allow_microphone on and verify remix preserves them.
	coiTrue := true
	micTrue := true
	allowRemix := true
	updated, err := svc.UpdateTool("dto-check-app", UpdateToolInput{
		CrossOriginIsolated: &coiTrue,
		AllowMicrophone:     &micTrue,
		AllowRemix:          &allowRemix,
	}, owner)
	if err != nil {
		t.Fatalf("UpdateTool: %v", err)
	}
	if !updated.CrossOriginIsolated {
		t.Fatal("expected CrossOriginIsolated=true after UpdateTool")
	}
	if !updated.AllowMicrophone {
		t.Fatal("expected AllowMicrophone=true after UpdateTool")
	}
	remixed, _, err := svc.RemixTool("dto-check-app", RemixInput{
		NewSlug:    "dto-check-remix",
		Visibility: "public",
	}, owner)
	if err != nil {
		t.Fatalf("RemixTool: %v", err)
	}
	if !remixed.CrossOriginIsolated {
		t.Fatal("expected remix to preserve cross_origin_isolated=true")
	}
	if !remixed.AllowMicrophone {
		t.Fatal("expected remix to preserve allow_microphone=true")
	}
}
