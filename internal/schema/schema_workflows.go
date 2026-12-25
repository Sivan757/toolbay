package schema

import (
	"github.com/pocketbase/pocketbase/core"
)

const (
	ColWorkflows     = "tb_workflows"
	ColWorkflowRuns  = "tb_workflow_runs"
	ColWorkflowSteps = "tb_workflow_steps"
)

// EnsureWorkflowsSchema creates the durable workflow definition, run, and step journal collections idempotently.
func EnsureWorkflowsSchema(app core.App) error {
	if err := ensureWorkflowsCollection(app); err != nil {
		return err
	}
	if err := ensureWorkflowRunsCollection(app); err != nil {
		return err
	}
	if err := ensureWorkflowStepsCollection(app); err != nil {
		return err
	}
	return nil
}

func ensureWorkflowsCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColWorkflows); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_workflows_tool") == "" {
			existing.AddIndex("idx_tb_workflows_tool", false, "tool_id", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_workflows_tool_name") == "" {
			existing.AddIndex("idx_tb_workflows_tool_name", true, "tool_id, name", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColWorkflows)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 500},
		&core.BoolField{Name: "enabled"},
		&core.TextField{Name: "script", Max: 131072},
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
		&core.SelectField{Name: "last_status", Values: []string{"pending", "running", "sleeping", "waiting_event", "succeeded", "failed", "cancelled"}, MaxSelect: 1},
		&core.TextField{Name: "last_error", Max: 1000},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_workflows_tool", false, "tool_id", "")
	col.AddIndex("idx_tb_workflows_tool_name", true, "tool_id, name", "")
	return app.Save(col)
}

func ensureWorkflowRunsCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColWorkflowRuns); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_wf_runs_wf_created") == "" {
			existing.AddIndex("idx_tb_wf_runs_wf_created", false, "workflow_id, created", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_wf_runs_tool_created") == "" {
			existing.AddIndex("idx_tb_wf_runs_tool_created", false, "tool_id, created", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_wf_runs_due") == "" {
			existing.AddIndex("idx_tb_wf_runs_due", false, "status, wake_at", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_wf_runs_event") == "" {
			existing.AddIndex("idx_tb_wf_runs_event", false, "tool_id, status, waiting_event_key", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColWorkflowRuns)
	col.Fields.Add(
		&core.TextField{Name: "workflow_id", Required: true, Max: 80},
		&core.TextField{Name: "workflow_name", Max: 120},
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.SelectField{Name: "status", Values: []string{"pending", "running", "sleeping", "waiting_event", "succeeded", "failed", "cancelled"}, MaxSelect: 1, Required: true},
		&core.JSONField{Name: "input_json", MaxSize: 65536},
		&core.JSONField{Name: "output_json", MaxSize: 65536},
		&core.TextField{Name: "error", Max: 2000},
		&core.TextField{Name: "wake_at", Max: 64},
		&core.TextField{Name: "waiting_event_key", Max: 160},
		&core.TextField{Name: "event_timeout_at", Max: 64},
		&core.TextField{Name: "triggered_by", Max: 120},
		&core.NumberField{Name: "steps_completed", OnlyInt: true},
		&core.TextField{Name: "started_at", Max: 64},
		&core.TextField{Name: "completed_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_wf_runs_wf_created", false, "workflow_id, created", "")
	col.AddIndex("idx_tb_wf_runs_tool_created", false, "tool_id, created", "")
	col.AddIndex("idx_tb_wf_runs_due", false, "status, wake_at", "")
	col.AddIndex("idx_tb_wf_runs_event", false, "tool_id, status, waiting_event_key", "")
	return app.Save(col)
}

func ensureWorkflowStepsCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColWorkflowSteps); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_wf_steps_run_key") == "" {
			existing.AddIndex("idx_tb_wf_steps_run_key", true, "run_id, step_key", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_wf_steps_run_created") == "" {
			existing.AddIndex("idx_tb_wf_steps_run_created", false, "run_id, created", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColWorkflowSteps)
	col.Fields.Add(
		&core.TextField{Name: "run_id", Required: true, Max: 80},
		&core.TextField{Name: "step_key", Required: true, Max: 160},
		&core.SelectField{Name: "kind", Values: []string{"run", "sleep", "wait_event"}, MaxSelect: 1, Required: true},
		&core.SelectField{Name: "status", Values: []string{"running", "sleeping", "waiting_event", "succeeded", "failed", "timed_out"}, MaxSelect: 1, Required: true},
		&core.JSONField{Name: "output_json", MaxSize: 65536},
		&core.TextField{Name: "error", Max: 2000},
		&core.TextField{Name: "wake_at", Max: 64},
		&core.TextField{Name: "event_key", Max: 160},
		&core.NumberField{Name: "duration_ms", OnlyInt: true},
		&core.NumberField{Name: "attempts", OnlyInt: true},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_wf_steps_run_key", true, "run_id, step_key", "")
	col.AddIndex("idx_tb_wf_steps_run_created", false, "run_id, created", "")
	return app.Save(col)
}
