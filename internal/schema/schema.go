package schema

import (
	"database/sql"
	"errors"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/config"
)

const (
	ColTools     = "tb_tools"
	ColVersions  = "tb_versions"
	ColKV        = "tb_kv"
	ColRows      = "tb_rows"
	ColAPITokens = "tb_api_tokens"
)

// EnsureSchema creates the ToolBay collections and initial superuser idempotently.
func EnsureSchema(app core.App, cfg *config.Config) error {
	if err := ensureSuperuser(app, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		return err
	}

	toolsCol, err := ensureToolsCollection(app)
	if err != nil {
		return err
	}
	if err := ensureVersionsCollection(app, toolsCol.Id); err != nil {
		return err
	}
	if err := ensureKVCollection(app); err != nil {
		return err
	}
	if err := ensureRowsCollection(app); err != nil {
		return err
	}
	if err := ensureAPITokensCollection(app); err != nil {
		return err
	}
	return nil
}

func ensureSuperuser(app core.App, email, password string) error {
	superusers, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return err
	}
	existing, err := app.FindAuthRecordByEmail(superusers, email)
	if err == nil && existing != nil {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		// Fallback check: if any real superuser already exists, don't force create.
		count, countErr := app.CountRecords(core.CollectionNameSuperusers)
		if countErr == nil && count > 0 {
			return nil
		}
	}

	// Only create the bootstrap superuser if no record with that email exists.
	record := core.NewRecord(superusers)
	record.SetEmail(email)
	record.SetPassword(password)
	return app.Save(record)
}

func ensureToolsCollection(app core.App) (*core.Collection, error) {
	if existing, err := app.FindCollectionByNameOrId(ColTools); err == nil {
		return existing, nil
	}

	col := core.NewBaseCollection(ColTools)
	col.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Min: 2, Max: 80, Pattern: `^[a-z0-9][a-z0-9-]*$`},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 1000},
		&core.TextField{Name: "category", Max: 60},
		&core.NumberField{Name: "active_version", OnlyInt: true},
		&core.NumberField{Name: "latest_version", OnlyInt: true},
		&core.SelectField{Name: "visibility", Values: []string{"public", "private"}, MaxSelect: 1, Required: true},
		&core.BoolField{Name: "strict_csp"},
		&core.BoolField{Name: "allow_external_cdn"},
		&core.BoolField{Name: "data_readonly"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_tools_slug", true, "slug", "")

	if err := app.Save(col); err != nil {
		return nil, err
	}
	return col, nil
}

func ensureVersionsCollection(app core.App, toolsCollectionID string) error {
	if _, err := app.FindCollectionByNameOrId(ColVersions); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColVersions)
	col.Fields.Add(
		&core.RelationField{
			Name:          "tool",
			CollectionId:  toolsCollectionID,
			CascadeDelete: true,
			MaxSelect:     1,
			Required:      true,
		},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true, Required: true},
		&core.TextField{Name: "entry_file", Required: true, Max: 255},
		&core.TextField{Name: "changelog", Max: 1000},
		&core.SelectField{Name: "source_type", Values: []string{"html", "zip", "mcp", "seed"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "bundle_hash", Required: true, Max: 128},
		&core.NumberField{Name: "file_count", OnlyInt: true},
		&core.NumberField{Name: "total_bytes", OnlyInt: true},
		&core.JSONField{Name: "manifest", MaxSize: 5 * 1024 * 1024},
		&core.JSONField{Name: "external_urls", MaxSize: 1024 * 1024},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_versions_slug_ver", true, "tool_slug, version", "")
	return app.Save(col)
}

func ensureKVCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColKV); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColKV)
	col.Fields.Add(
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.TextField{Name: "key", Required: true, Max: 200},
		&core.JSONField{Name: "value", MaxSize: 2 * 1024 * 1024},
		&core.TextField{Name: "updated_by", Max: 120},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_kv_slug_key", true, "tool_slug, key", "")
	return app.Save(col)
}

func ensureRowsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColRows); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColRows)
	col.Fields.Add(
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.TextField{Name: "table_name", Required: true, Max: 80},
		&core.JSONField{Name: "data", MaxSize: 2 * 1024 * 1024},
		&core.TextField{Name: "created_by", Max: 120},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_rows_slug_table", false, "tool_slug, table_name, created", "")
	return app.Save(col)
}

func ensureAPITokensCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColAPITokens); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColAPITokens)
	col.Fields.Add(
		&core.TextField{Name: "name", Required: true, Max: 120},
		&core.TextField{Name: "token_hash", Required: true, Max: 128},
		&core.TextField{Name: "token_prefix", Required: true, Max: 32},
		&core.JSONField{Name: "scopes", MaxSize: 65536},
		&core.TextField{Name: "last_used_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_api_tokens_hash", true, "token_hash", "")
	return app.Save(col)
}
