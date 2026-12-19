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
