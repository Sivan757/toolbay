package schema

import (
	"github.com/pocketbase/pocketbase/core"
)

const (
	ColFunctions    = "tb_functions"
	ColFunctionLogs = "tb_function_logs"
)

// EnsureFunctionsSchema creates the request-triggered functions and async execution log collections idempotently.
func EnsureFunctionsSchema(app core.App) error {
	if err := ensureFunctionsCollection(app); err != nil {
		return err
	}
	if err := ensureFunctionLogsCollection(app); err != nil {
		return err
	}
	return nil
}

func ensureFunctionsCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColFunctions); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_functions_tool") == "" {
			existing.AddIndex("idx_tb_functions_tool", false, "tool_id", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_functions_tool_slug") == "" {
			existing.AddIndex("idx_tb_functions_tool_slug", false, "tool_slug, enabled", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_functions_tool_name") == "" {
			existing.AddIndex("idx_tb_functions_tool_name", true, "tool_id, name", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColFunctions)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 500},
		&core.BoolField{Name: "enabled"},
		&core.TextField{Name: "route", Required: true, Min: 1, Max: 128},
		&core.JSONField{Name: "methods", MaxSize: 1024},
		&core.SelectField{Name: "auth_mode", Values: []string{"public", "visitor", "workspace", "token"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "script", Max: 131072},
		&core.TextField{Name: "script_sha256", Max: 80},
		&core.JSONField{Name: "allowed_hosts", MaxSize: 4096},
		&core.TextField{Name: "secrets_enc", Max: 32768},
		&core.JSONField{Name: "secrets_preview", MaxSize: 4096},
		&core.NumberField{Name: "timeout_seconds", OnlyInt: true},
		&core.NumberField{Name: "memory_limit_mb", OnlyInt: true},
		&core.NumberField{Name: "max_http_requests", OnlyInt: true},
		&core.NumberField{Name: "rate_limit_rpm", OnlyInt: true},
		&core.BoolField{Name: "debug_logs"},
		&core.TextField{Name: "created_by", Max: 120},
		&core.TextField{Name: "updated_by", Max: 120},
		&core.TextField{Name: "last_invoked_at", Max: 64},
		&core.SelectField{Name: "last_status", Values: []string{"ok", "error", "timeout", "oom", "streamed"}, MaxSelect: 1},
		&core.TextField{Name: "last_error", Max: 1000},
		&core.NumberField{Name: "last_duration_ms", OnlyInt: true},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_functions_tool", false, "tool_id", "")
	col.AddIndex("idx_tb_functions_tool_slug", false, "tool_slug, enabled", "")
	col.AddIndex("idx_tb_functions_tool_name", true, "tool_id, name", "")
	return app.Save(col)
}

func ensureFunctionLogsCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColFunctionLogs); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_fn_logs_fn_created") == "" {
			existing.AddIndex("idx_tb_fn_logs_fn_created", false, "function_id, created", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_fn_logs_tool_created") == "" {
			existing.AddIndex("idx_tb_fn_logs_tool_created", false, "tool_id, created", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_fn_logs_status_created") == "" {
			existing.AddIndex("idx_tb_fn_logs_status_created", false, "status, created", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColFunctionLogs)
	col.Fields.Add(
		&core.TextField{Name: "function_id", Required: true, Max: 80},
		&core.TextField{Name: "function_name", Max: 120},
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.TextField{Name: "route", Max: 256},
		&core.TextField{Name: "method", Max: 16},
		&core.SelectField{Name: "status", Values: []string{"ok", "error", "timeout", "oom", "streamed"}, MaxSelect: 1, Required: true},
		&core.NumberField{Name: "http_status", OnlyInt: true},
		&core.NumberField{Name: "duration_ms", OnlyInt: true},
		&core.NumberField{Name: "memory_peak_kb", OnlyInt: true},
		&core.NumberField{Name: "http_requests", OnlyInt: true},
		&core.BoolField{Name: "streamed"},
		&core.TextField{Name: "logs", Max: 16384},
		&core.TextField{Name: "error", Max: 2000},
		&core.TextField{Name: "triggered_by", Max: 120},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_fn_logs_fn_created", false, "function_id, created", "")
	col.AddIndex("idx_tb_fn_logs_tool_created", false, "tool_id, created", "")
	col.AddIndex("idx_tb_fn_logs_status_created", false, "status, created", "")
	return app.Save(col)
}
