package schema

import (
	"github.com/pocketbase/pocketbase/core"
)

const (
	ColJobs    = "tb_jobs"
	ColJobRuns = "tb_job_runs"
)

// EnsureJobsSchema creates the scheduled jobs and execution audit log collections idempotently.
func EnsureJobsSchema(app core.App) error {
	if err := ensureJobsCollection(app); err != nil {
		return err
	}
	if err := ensureJobRunsCollection(app); err != nil {
		return err
	}
	return nil
}

func ensureJobsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColJobs); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColJobs)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 500},
		&core.BoolField{Name: "enabled"},
		&core.TextField{Name: "cron_expr", Required: true, Max: 120},
		&core.TextField{Name: "timezone", Max: 64},
		&core.TextField{Name: "script", Max: 65536},
		&core.TextField{Name: "script_sha256", Max: 80},
		&core.JSONField{Name: "allowed_hosts", MaxSize: 4096},
		&core.TextField{Name: "secrets_enc", Max: 32768},
		&core.JSONField{Name: "secrets_preview", MaxSize: 4096},
		&core.NumberField{Name: "timeout_seconds", OnlyInt: true},
		&core.NumberField{Name: "memory_limit_mb", OnlyInt: true},
		&core.NumberField{Name: "max_http_requests", OnlyInt: true},
		&core.TextField{Name: "created_by", Max: 120},
		&core.TextField{Name: "updated_by", Max: 120},
		&core.TextField{Name: "last_run_at", Max: 64},
		&core.TextField{Name: "next_run_at", Max: 64},
		&core.SelectField{Name: "last_status", Values: []string{"ok", "error", "timeout", "oom", "skipped"}, MaxSelect: 1},
		&core.TextField{Name: "last_error", Max: 1000},
		&core.NumberField{Name: "last_duration_ms", OnlyInt: true},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_jobs_tool", false, "tool_id", "")
	col.AddIndex("idx_tb_jobs_due", false, "enabled, next_run_at", "")
	return app.Save(col)
}

func ensureJobRunsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColJobRuns); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColJobRuns)
	col.Fields.Add(
		&core.TextField{Name: "job_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.SelectField{Name: "trigger_source", Values: []string{"cron", "manual"}, MaxSelect: 1, Required: true},
		&core.BoolField{Name: "dry_run"},
		&core.SelectField{Name: "status", Values: []string{"running", "success", "failed", "timeout", "oom", "skipped"}, MaxSelect: 1, Required: true},
		&core.NumberField{Name: "duration_ms", OnlyInt: true},
		&core.NumberField{Name: "memory_peak_kb", OnlyInt: true},
		&core.NumberField{Name: "http_requests", OnlyInt: true},
		&core.TextField{Name: "logs", Max: 32768},
		&core.JSONField{Name: "result_json", MaxSize: 16384},
		&core.TextField{Name: "error", Max: 2000},
		&core.TextField{Name: "triggered_by", Max: 120},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_job_runs_job_created", false, "job_id, created", "")
	col.AddIndex("idx_tb_job_runs_tool_created", false, "tool_id, created", "")
	return app.Save(col)
}
