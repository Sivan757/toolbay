package schema

import (
	"sync/atomic"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/config"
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
