package schema

import (
	"sync/atomic"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/secretbox"
)

func TestEnsureSchemaAndRunOnceSkipAlreadyAppliedMigrations(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	// Simulate an older pre-migration tb_tools collection lacking workspace_id and api_spec.
	legacyTools := core.NewBaseCollection(ColTools)
	legacyTools.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Min: 2, Max: 80},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.SelectField{Name: "visibility", Values: []string{"public", "private"}, MaxSelect: 1, Required: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	if err := app.Save(legacyTools); err != nil {
		t.Fatalf("save legacy tb_tools: %v", err)
	}

	cfg := &config.Config{
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "password123456",
	}
	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("first EnsureSchema: %v", err)
	}

	upgradedTools, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		t.Fatalf("find upgraded tb_tools: %v", err)
	}
	if upgradedTools.Fields.GetByName("workspace_id") == nil || upgradedTools.Fields.GetByName("api_spec") == nil {
		t.Fatalf("expected v1 migration to add workspace_id and api_spec fields")
	}

	// Second EnsureSchema must skip all 6 builtin migrations cleanly.
	appliedOnSecondBoot, err := RunMigrations(app, BuiltinSchemaMigrations())
	if err != nil {
		t.Fatalf("second RunMigrations: %v", err)
	}
	if appliedOnSecondBoot != 0 {
		t.Fatalf("expected 0 migrations applied on warm restart, got %d", appliedOnSecondBoot)
	}

	// Verify RunOnce guards one-shot data backfills (like workspace backfill).
	var calls atomic.Int32
	ran1, err := RunOnce(app, MigrationVersionBackfillWorkspaces, "20261217_backfill_workspaces", func(_ core.App) error {
		calls.Add(1)
		return nil
	})
	if err != nil || !ran1 || calls.Load() != 1 {
		t.Fatalf("expected first RunOnce to execute: ran=%v calls=%d err=%v", ran1, calls.Load(), err)
	}
	ran2, err := RunOnce(app, MigrationVersionBackfillWorkspaces, "20261217_backfill_workspaces", func(_ core.App) error {
		calls.Add(1)
		return nil
	})
	if err != nil || ran2 || calls.Load() != 1 {
		t.Fatalf("expected second RunOnce to skip scan: ran=%v calls=%d err=%v", ran2, calls.Load(), err)
	}
}

func TestMigrateLegacyWebhooksToNotifyAndDropTables(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	const masterSecret = "0123456789abcdef0123456789abcdef"
	cfg := &config.Config{
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "password123456",
		Secret:        masterSecret,
	}
	// Seed legacy pre-v2 tb_tools, tb_webhooks, and tb_webhook_deliveries before EnsureSchema runs.
	toolsCol, err := ensureToolsCollection(app)
	if err != nil {
		t.Fatalf("ensureToolsCollection: %v", err)
	}
	toolRec := core.NewRecord(toolsCol)
	toolRec.Set("slug", "legacy-app")
	toolRec.Set("name", "Legacy App")
	toolRec.Set("visibility", "private")
	toolRec.Set("owner_id", "user_owner_1")
	toolRec.Set("workspace_id", "ws_team_1")
	if err := app.Save(toolRec); err != nil {
		t.Fatalf("save tool: %v", err)
	}

	whCol := core.NewBaseCollection("tb_webhooks")
	whCol.Fields.Add(
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.TextField{Name: "url", Required: true, Max: 1000},
		&core.TextField{Name: "secret", Required: true, Max: 128},
		&core.JSONField{Name: "events", MaxSize: 8192},
		&core.BoolField{Name: "enabled"},
		&core.TextField{Name: "description", Max: 500},
		&core.TextField{Name: "created_by", Max: 120},
	)
	if err := app.Save(whCol); err != nil {
		t.Fatalf("save legacy tb_webhooks collection: %v", err)
	}
	delivCol := core.NewBaseCollection("tb_webhook_deliveries")
	delivCol.Fields.Add(
		&core.TextField{Name: "webhook_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
	)
	if err := app.Save(delivCol); err != nil {
		t.Fatalf("save legacy tb_webhook_deliveries collection: %v", err)
	}
	whRec := core.NewRecord(whCol)
	whRec.Set("tool_id", toolRec.Id)
	whRec.Set("tool_slug", "legacy-app")
	whRec.Set("url", "https://hooks.example.com/legacy")
	whRec.Set("secret", "whsec_migrated_secret_123456")
	whRec.Set("events", []string{"row.created", "feedback.created"})
	whRec.Set("enabled", true)
	whRec.Set("description", "Orders Hook")
	whRec.Set("created_by", "user_owner_1")
	if err := app.Save(whRec); err != nil {
		t.Fatalf("save legacy webhook: %v", err)
	}

	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	// Verify legacy collections and SQLite tables were physically dropped.
	if _, err := app.FindCollectionByNameOrId("tb_webhooks"); err == nil {
		t.Fatal("expected tb_webhooks collection to be dropped")
	}
	if _, err := app.FindCollectionByNameOrId("tb_webhook_deliveries"); err == nil {
		t.Fatal("expected tb_webhook_deliveries collection to be dropped")
	}
	var remainingTables int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('tb_webhooks', 'tb_webhook_deliveries')").Row(&remainingTables); err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	if remainingTables != 0 {
		t.Fatalf("expected 0 legacy webhook SQLite tables, got %d", remainingTables)
	}

	// Verify 1:1 migrated connection and rule.
	conns, err := app.FindRecordsByFilter(ColConnections, "", "", 10, 0)
	if err != nil || len(conns) != 1 {
		t.Fatalf("expected 1 migrated connection, got %d (err=%v)", len(conns), err)
	}
	conn := conns[0]
	if conn.GetString("scope") != "workspace" || conn.GetString("workspace_id") != "ws_team_1" || conn.GetString("provider_type") != "generic_webhook" {
		t.Fatalf("unexpected migrated connection metadata: scope=%q ws=%q provider=%q", conn.GetString("scope"), conn.GetString("workspace_id"), conn.GetString("provider_type"))
	}
	box, err := secretbox.New(masterSecret)
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}
	var decCfg map[string]any
	if err := box.DecryptJSON(conn.GetString("config_enc"), &decCfg); err != nil {
		t.Fatalf("DecryptJSON: %v", err)
	}
	if decCfg["url"] != "https://hooks.example.com/legacy" || decCfg["hmac_secret"] != "whsec_migrated_secret_123456" || decCfg["payload_mode"] != "raw_event" {
		t.Fatalf("unexpected decrypted migrated config: %+v", decCfg)
	}

	rules, err := app.FindRecordsByFilter(ColNotifyRules, "", "", 10, 0)
	if err != nil || len(rules) != 1 {
		t.Fatalf("expected 1 migrated rule, got %d (err=%v)", len(rules), err)
	}
	rule := rules[0]
	if rule.GetString("connection_id") != conn.Id || rule.GetString("tool_id") != toolRec.Id || rule.GetString("trigger_type") != "event" {
		t.Fatalf("unexpected migrated rule: conn=%q tool=%q trigger=%q", rule.GetString("connection_id"), rule.GetString("tool_id"), rule.GetString("trigger_type"))
	}
	var evs []string
	_ = rule.UnmarshalJSONField("events", &evs)
	if len(evs) != 2 || evs[0] != "row.created" || evs[1] != "feedback.created" {
		t.Fatalf("unexpected migrated events: %+v", evs)
	}

	// Second call must be idempotent.
	if err := MigrateLegacyWebhooksToNotify(app, masterSecret); err != nil {
		t.Fatalf("idempotent second MigrateLegacyWebhooksToNotify: %v", err)
	}
}

func TestV2WorkspaceSingleTrackMigrationAndAdminBootstrap(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	// Seed a pre-v2.0 schema with nullable workspace_id, user profile quota overrides, and platform_role=admin.
	wsCol := core.NewBaseCollection(ColWorkspaces)
	wsCol.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Max: 64},
		&core.TextField{Name: "name", Required: true, Max: 120},
		&core.TextField{Name: "description", Max: 500},
		&core.SelectField{Name: "kind", Values: []string{"personal", "team"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "owner_user_id", Max: 80},
		&core.BoolField{Name: "is_system"},
	)
	if err := app.Save(wsCol); err != nil {
		t.Fatalf("save legacy tb_workspaces: %v", err)
	}
	profCol := core.NewBaseCollection(ColUserProfiles)
	profCol.Fields.Add(
		&core.TextField{Name: "user_id", Required: true, Max: 80},
		&core.TextField{Name: "email", Max: 160},
		&core.TextField{Name: "name", Max: 120},
		&core.SelectField{Name: "platform_role", Values: []string{"user", "admin"}, MaxSelect: 1},
		&core.SelectField{Name: "status", Values: []string{"active", "suspended"}, MaxSelect: 1},
		&core.TextField{Name: "default_workspace_id", Max: 80},
		&core.NumberField{Name: "max_tools", OnlyInt: true},
		&core.NumberField{Name: "max_versions", OnlyInt: true},
	)
	if err := app.Save(profCol); err != nil {
		t.Fatalf("save legacy tb_user_profiles: %v", err)
	}
	legacyProf := core.NewRecord(profCol)
	legacyProf.Set("user_id", "usr_legacy_1")
	legacyProf.Set("email", "legacy@example.com")
	legacyProf.Set("name", "Legacy Admin")
	legacyProf.Set("platform_role", "admin")
	legacyProf.Set("status", "active")
	legacyProf.Set("max_tools", 7)
	legacyProf.Set("max_versions", 9)
	if err := app.Save(legacyProf); err != nil {
		t.Fatalf("save legacy profile: %v", err)
	}
	unlimitedProf := core.NewRecord(profCol)
	unlimitedProf.Set("user_id", "usr_legacy_unlimited")
	unlimitedProf.Set("email", "unlimited@example.com")
	unlimitedProf.Set("name", "Unlimited User")
	unlimitedProf.Set("platform_role", "user")
	unlimitedProf.Set("status", "active")
	unlimitedProf.Set("max_tools", -1)
	unlimitedProf.Set("max_versions", 10)
	if err := app.Save(unlimitedProf); err != nil {
		t.Fatalf("save unlimited legacy profile: %v", err)
	}
	toolsCol := core.NewBaseCollection(ColTools)
	toolsCol.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Max: 80},
		&core.TextField{Name: "name", Required: true, Max: 120},
		&core.TextField{Name: "owner_id", Max: 80},
		&core.TextField{Name: "owner_name", Max: 120},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.SelectField{Name: "visibility", Values: []string{"public", "private"}, MaxSelect: 1, Required: true},
	)
	if err := app.Save(toolsCol); err != nil {
		t.Fatalf("save legacy tb_tools: %v", err)
	}
	orphanTool := core.NewRecord(toolsCol)
	orphanTool.Set("slug", "orphan-app")
	orphanTool.Set("name", "Orphan App")
	orphanTool.Set("owner_id", "usr_legacy_1")
	orphanTool.Set("owner_name", "Legacy Admin")
	orphanTool.Set("workspace_id", "")
	orphanTool.Set("visibility", "public")
	if err := app.Save(orphanTool); err != nil {
		t.Fatalf("save orphan tool: %v", err)
	}

	cfg := &config.Config{
		AdminEmail:    "boss@toolbay.local",
		AdminPassword: "test-admin-pass-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	// 1. Verify profile received is_platform_admin=true and personal workspace received max_tools=7, max_versions=9.
	reloadedProf, err := app.FindRecordById(ColUserProfiles, legacyProf.Id)
	if err != nil || !reloadedProf.GetBool("is_platform_admin") {
		t.Fatalf("expected is_platform_admin=true on migrated admin profile: err=%v val=%v", err, reloadedProf.GetBool("is_platform_admin"))
	}
	pws, err := app.FindFirstRecordByFilter(ColWorkspaces, "owner_user_id = 'usr_legacy_1' && kind = 'personal'", nil)
	if err != nil || pws == nil || pws.GetInt("max_tools") != 7 || pws.GetInt("max_versions") != 9 {
		t.Fatalf("expected migrated personal workspace quotas (7, 9), got ws=%v err=%v", pws, err)
	}
	upws, err := app.FindFirstRecordByFilter(ColWorkspaces, "owner_user_id = 'usr_legacy_unlimited' && kind = 'personal'", nil)
	if err != nil || upws == nil || upws.GetInt("max_tools") != -1 || upws.GetInt("max_versions") != 10 {
		t.Fatalf("expected migrated unlimited personal workspace quotas (-1, 10), got ws=%v err=%v", upws, err)
	}

	// 2. Verify orphan tool got created_by backfilled, workspace_id assigned, and tb_tools.workspace_id is now Required=true.
	reloadedTool, err := app.FindRecordById(ColTools, orphanTool.Id)
	if err != nil || reloadedTool.GetString("created_by") != "usr_legacy_1" || reloadedTool.GetString("workspace_id") != pws.Id {
		t.Fatalf("unexpected migrated tool: created_by=%q ws=%q (want %q)", reloadedTool.GetString("created_by"), reloadedTool.GetString("workspace_id"), pws.Id)
	}
	upgradedTools, _ := app.FindCollectionByNameOrId(ColTools)
	tf, _ := upgradedTools.Fields.GetByName("workspace_id").(*core.TextField)
	if tf == nil || !tf.Required {
		t.Fatal("expected tb_tools.workspace_id to be Required=true after v2.2 migration")
	}

	// 3. Verify standard `users` platform admin account was bootstrapped with is_platform_admin=true.
	adminUser, err := app.FindAuthRecordByEmail("users", "boss@toolbay.local")
	if err != nil || adminUser == nil {
		t.Fatalf("expected standard users platform admin to be bootstrapped: %v", err)
	}
	adminProf, err := app.FindFirstRecordByFilter(ColUserProfiles, "user_id = {:uid}", map[string]any{"uid": adminUser.Id})
	if err != nil || adminProf == nil || !adminProf.GetBool("is_platform_admin") {
		t.Fatalf("expected bootstrapped admin profile with is_platform_admin=true: prof=%v err=%v", adminProf, err)
	}
}

func TestV2ToolIDForeignKeysMigrationBackfillsAllChildTablesAndTokens(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	// Seed a tool and child records that only have legacy tool_slug (empty tool_id).
	wsCol, _ := app.FindCollectionByNameOrId(ColWorkspaces)
	wsRec := core.NewRecord(wsCol)
	wsRec.Set("slug", "ws-mig-tid")
	wsRec.Set("name", "WS Mig")
	wsRec.Set("kind", "team")
	if err := app.Save(wsRec); err != nil {
		t.Fatalf("save ws: %v", err)
	}
	toolsCol, _ := app.FindCollectionByNameOrId(ColTools)
	toolRec := core.NewRecord(toolsCol)
	toolRec.Set("slug", "rename-target")
	toolRec.Set("name", "Rename Target")
	toolRec.Set("workspace_id", wsRec.Id)
	toolRec.Set("visibility", "public")
	if err := app.Save(toolRec); err != nil {
		t.Fatalf("save tool: %v", err)
	}

	seedLegacy := func(colName string, fields map[string]any) *core.Record {
		col, err := app.FindCollectionByNameOrId(colName)
		if err != nil {
			t.Fatalf("find %s: %v", colName, err)
		}
		rec := core.NewRecord(col)
		for k, v := range fields {
			rec.Set(k, v)
		}
		if err := app.Save(rec); err != nil {
			t.Fatalf("save %s: %v", colName, err)
		}
		return rec
	}

	kvRec := seedLegacy(ColKV, map[string]any{"tool_slug": "rename-target", "key": "cfg", "value": map[string]any{"a": 1}})
	rowRec := seedLegacy(ColRows, map[string]any{"tool_slug": "rename-target", "table_name": "orders", "data": map[string]any{"n": 1}})
	fbRec := seedLegacy(ColFeedback, map[string]any{"tool_slug": "rename-target", "kind": "idea", "content": "nice", "status": "open"})
	adRec := seedLegacy(ColAnalyticsDaily, map[string]any{"tool_slug": "rename-target", "version": 1, "day": "2026-12-20", "event_name": "page_view", "count": 3})
	uvRec := seedLegacy(ColAnalyticsVisitors, map[string]any{"tool_slug": "rename-target", "version": 1, "day": "2026-12-20", "visitor_hash": "vh1"})
	apRec := seedLegacy(ColAnalyticsProps, map[string]any{"tool_slug": "rename-target", "version": 1, "day": "2026-12-20", "event_name": "click", "props_hash": "ph1", "props": map[string]any{"btn": "go"}, "count": 2})
	bpRec := seedLegacy(ColBlobPackages, map[string]any{"tool_slug": "rename-target", "package_id": "pkg1", "owner_id": "u1"})
	brRec := seedLegacy(ColBlobReleases, map[string]any{"tool_slug": "rename-target", "package_id": "pkg1", "version": "1.0.0", "filename": "a.zip", "sha256": "deadbeef", "mime": "application/zip", "owner_id": "u1"})
	tokRec := seedLegacy(ColAPITokens, map[string]any{"name": "ci", "token_hash": "hash_v10_test", "token_prefix": "tb_test", "scopes": []string{"publish", "read", "data"}, "allowed_slugs": []string{"rename-target"}})

	if err := MigrateToolIDForeignKeys(app); err != nil {
		t.Fatalf("MigrateToolIDForeignKeys: %v", err)
	}

	for _, pair := range []struct{ col, id string }{
		{ColKV, kvRec.Id},
		{ColRows, rowRec.Id},
		{ColFeedback, fbRec.Id},
		{ColAnalyticsDaily, adRec.Id},
		{ColAnalyticsVisitors, uvRec.Id},
		{ColAnalyticsProps, apRec.Id},
		{ColBlobPackages, bpRec.Id},
		{ColBlobReleases, brRec.Id},
	} {
		reloaded, err := app.FindRecordById(pair.col, pair.id)
		if err != nil || reloaded.GetString("tool_id") != toolRec.Id {
			t.Fatalf("expected %s/%s tool_id=%q, got %q (err=%v)", pair.col, pair.id, toolRec.Id, reloaded.GetString("tool_id"), err)
		}
	}

	reloadedTok, err := app.FindRecordById(ColAPITokens, tokRec.Id)
	if err != nil {
		t.Fatalf("reload token: %v", err)
	}
	var allowedIDs []string
	_ = reloadedTok.UnmarshalJSONField("allowed_tool_ids", &allowedIDs)
	if len(allowedIDs) != 1 || allowedIDs[0] != toolRec.Id {
		t.Fatalf("expected allowed_tool_ids=[%s], got %+v", toolRec.Id, allowedIDs)
	}
	var scopes []string
	_ = reloadedTok.UnmarshalJSONField("scopes", &scopes)
	if len(scopes) != 3 || scopes[0] != "deploy" || scopes[1] != "read" || scopes[2] != "data" {
		t.Fatalf("expected legacy publish scope upgraded to deploy, got %+v", scopes)
	}

	if _, err := app.FindCollectionByNameOrId(ColSlugRedirects); err != nil {
		t.Fatalf("expected tb_slug_redirects collection to exist: %v", err)
	}
}

func TestV2CrossOriginIsolatedMigrationIdempotent(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	// Seed a tb_tools collection without cross_origin_isolated.
	toolsCol := core.NewBaseCollection(ColTools)
	toolsCol.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Max: 80},
		&core.TextField{Name: "name", Required: true, Max: 120},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.SelectField{Name: "visibility", Values: []string{"public", "private"}, MaxSelect: 1, Required: true},
	)
	if err := app.Save(toolsCol); err != nil {
		t.Fatalf("save legacy tb_tools: %v", err)
	}

	cfg := &config.Config{
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "password123456",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	upgraded, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		t.Fatalf("find tb_tools: %v", err)
	}
	f, ok := upgraded.Fields.GetByName("cross_origin_isolated").(*core.BoolField)
	if !ok || f == nil {
		t.Fatalf("expected BoolField cross_origin_isolated on tb_tools after migration")
	}

	// Second call must be idempotent.
	if err := MigrateToolsCrossOriginIsolated(app); err != nil {
		t.Fatalf("second MigrateToolsCrossOriginIsolated: %v", err)
	}
}

func TestV2AllowMicrophoneMigrationIdempotent(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	// Seed a tb_tools collection without allow_microphone.
	toolsCol := core.NewBaseCollection(ColTools)
	toolsCol.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Max: 80},
		&core.TextField{Name: "name", Required: true, Max: 120},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.SelectField{Name: "visibility", Values: []string{"public", "private"}, MaxSelect: 1, Required: true},
	)
	if err := app.Save(toolsCol); err != nil {
		t.Fatalf("save legacy tb_tools: %v", err)
	}

	cfg := &config.Config{
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "password123456",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	upgraded, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		t.Fatalf("find tb_tools: %v", err)
	}
	f, ok := upgraded.Fields.GetByName("allow_microphone").(*core.BoolField)
	if !ok || f == nil {
		t.Fatalf("expected BoolField allow_microphone on tb_tools after migration")
	}

	// Second call must be idempotent.
	if err := MigrateToolsAllowMicrophone(app); err != nil {
		t.Fatalf("second MigrateToolsAllowMicrophone: %v", err)
	}
}

func TestV2VisitorGrantsMigrationIdempotent(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "password123456",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := EnsureSchema(app, cfg); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	applied, err := IsMigrationApplied(app, MigrationVersionVisitorGrants)
	if err != nil || !applied {
		t.Fatalf("expected migration v%d applied=%v err=%v", MigrationVersionVisitorGrants, applied, err)
	}

	col, err := app.FindCollectionByNameOrId(ColVisitorGrants)
	if err != nil {
		t.Fatalf("find %s: %v", ColVisitorGrants, err)
	}
	for _, fieldName := range []string{"user_id", "tool_id", "tool_slug", "scopes", "origin", "last_used_at"} {
		if col.Fields.GetByName(fieldName) == nil {
			t.Fatalf("missing field %q on %s", fieldName, ColVisitorGrants)
		}
	}
	if col.GetIndex("idx_tb_visitor_grants_user_tool") == "" {
		t.Fatalf("missing unique index idx_tb_visitor_grants_user_tool")
	}
	if col.GetIndex("idx_tb_visitor_grants_tool_id") == "" {
		t.Fatalf("missing index idx_tb_visitor_grants_tool_id")
	}

	// Enforce unique (user_id, tool_id).
	g1 := core.NewRecord(col)
	g1.Set("user_id", "u_1")
	g1.Set("tool_id", "t_1")
	g1.Set("tool_slug", "app-one")
	g1.Set("scopes", []string{"id"})
	if err := app.Save(g1); err != nil {
		t.Fatalf("save first grant: %v", err)
	}
	g2 := core.NewRecord(col)
	g2.Set("user_id", "u_1")
	g2.Set("tool_id", "t_1")
	g2.Set("scopes", []string{"id", "profile"})
	if err := app.Save(g2); err == nil {
		t.Fatalf("expected unique constraint error for duplicate (user_id, tool_id)")
	}

	// Second migration call must be idempotent.
	if err := MigrateVisitorGrants(app); err != nil {
		t.Fatalf("second MigrateVisitorGrants: %v", err)
	}
}
