package schema

import (
	"github.com/pocketbase/pocketbase/core"
)

const (
	ColConnections      = "tb_connections"
	ColNotifyRules      = "tb_notify_rules"
	ColNotifyDeliveries = "tb_notify_deliveries"
)

// EnsureNotificationSchema creates the notification channel, rule, and delivery collections idempotently.
func EnsureNotificationSchema(app core.App) error {
	if err := ensureConnectionsCollection(app); err != nil {
		return err
	}
	if err := ensureNotifyRulesCollection(app); err != nil {
		return err
	}
	if err := ensureNotifyDeliveriesCollection(app); err != nil {
		return err
	}
	return nil
}

func ensureConnectionsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColConnections); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColConnections)
	col.Fields.Add(
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 500},
		&core.SelectField{Name: "scope", Values: []string{"user", "workspace", "platform"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "owner_id", Required: true, Max: 80},
		&core.TextField{Name: "owner_name", Max: 120},
		&core.SelectField{Name: "provider_type", Values: []string{"feishu_webhook", "generic_webhook", "feishu_app_bot", "upstream_mcp", "llm_provider", "external_http"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "config_enc", Required: true, Max: 16384},
		&core.JSONField{Name: "config_preview", MaxSize: 4096},
		&core.BoolField{Name: "enabled"},
		&core.SelectField{Name: "last_test_status", Values: []string{"ok", "error"}, MaxSelect: 1},
		&core.TextField{Name: "last_test_error", Max: 1000},
		&core.TextField{Name: "last_tested_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_connections_scope_ws", false, "scope, workspace_id", "")
	col.AddIndex("idx_tb_connections_owner", false, "owner_id", "")
	return app.Save(col)
}

func ensureNotifyRulesCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColNotifyRules); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColNotifyRules)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "connection_id", Required: true, Max: 80},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 500},
		&core.BoolField{Name: "enabled"},
		&core.SelectField{Name: "trigger_type", Values: []string{"cron", "event"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "cron_expr", Max: 120},
		&core.TextField{Name: "timezone", Max: 64},
		&core.JSONField{Name: "events", MaxSize: 4096},
		&core.JSONField{Name: "event_filter", MaxSize: 4096},
		&core.JSONField{Name: "data_context", MaxSize: 8192},
		&core.JSONField{Name: "condition", MaxSize: 4096},
		&core.JSONField{Name: "template", MaxSize: 32768},
		&core.TextField{Name: "created_by", Max: 120},
		&core.TextField{Name: "last_run_at", Max: 64},
		&core.TextField{Name: "next_run_at", Max: 64},
		&core.SelectField{Name: "last_status", Values: []string{"ok", "error", "skipped"}, MaxSelect: 1},
		&core.TextField{Name: "last_error", Max: 1000},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_notify_rules_tool", false, "tool_id", "")
	col.AddIndex("idx_tb_notify_rules_conn", false, "connection_id", "")
	col.AddIndex("idx_tb_notify_rules_cron_due", false, "trigger_type, enabled, next_run_at", "")
	return app.Save(col)
}

func ensureNotifyDeliveriesCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColNotifyDeliveries); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColNotifyDeliveries)
	col.Fields.Add(
		&core.TextField{Name: "rule_id", Max: 80},
		&core.TextField{Name: "connection_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.TextField{Name: "delivery_id", Required: true, Max: 80},
		&core.SelectField{Name: "trigger_source", Values: []string{"cron", "event", "manual_test", "connection_test"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "event_name", Max: 80},
		&core.SelectField{Name: "status", Values: []string{"success", "failed", "skipped"}, MaxSelect: 1, Required: true},
		&core.NumberField{Name: "status_code", OnlyInt: true},
		&core.NumberField{Name: "attempts", OnlyInt: true},
		&core.NumberField{Name: "duration_ms", OnlyInt: true},
		&core.TextField{Name: "error", Max: 1000},
		&core.TextField{Name: "rendered_title", Max: 300},
		&core.TextField{Name: "rendered_excerpt", Max: 2048},
		&core.TextField{Name: "response_excerpt", Max: 2048},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_notify_deliv_tool_created", false, "tool_id, created", "")
	col.AddIndex("idx_tb_notify_deliv_rule_created", false, "rule_id, created", "")
	col.AddIndex("idx_tb_notify_deliv_conn_created", false, "connection_id, created", "")
	return app.Save(col)
}
