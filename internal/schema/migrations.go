package schema

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/secretbox"
)

const (
	// ColSchemaMigrations tracks applied incremental schema & data migrations by integer version.
	ColSchemaMigrations = "tb_schema_migrations"

	// MigrationVersionBackfillWorkspaces guards the one-time full-table workspace backfill on startup.
	MigrationVersionBackfillWorkspaces = 7

	// MigrationVersionMigrateLegacyWebhooks migrates legacy tb_webhooks into tb_connections + tb_notify_rules and drops legacy tables.
	MigrationVersionMigrateLegacyWebhooks = 8
)

// Migration defines a versioned, idempotent schema or data migration step.
type Migration struct {
	Version int
	Name    string
	Up      func(app core.App) error
}

// EnsureMigrationsCollection creates tb_schema_migrations if it does not yet exist.
func EnsureMigrationsCollection(app core.App) (*core.Collection, error) {
	if existing, err := app.FindCollectionByNameOrId(ColSchemaMigrations); err == nil {
		return existing, nil
	}
	col := core.NewBaseCollection(ColSchemaMigrations)
	col.Fields.Add(
		&core.NumberField{Name: "version", OnlyInt: true, Required: true},
		&core.TextField{Name: "name", Required: true, Max: 160},
		&core.TextField{Name: "applied_at", Required: true, Max: 64},
	)
	col.AddIndex("idx_tb_schema_migrations_ver", true, "version", "")
	if err := app.Save(col); err != nil {
		return nil, err
	}
	return col, nil
}

// IsMigrationApplied reports whether version is already recorded in tb_schema_migrations.
func IsMigrationApplied(app core.App, version int) (bool, error) {
	if _, err := EnsureMigrationsCollection(app); err != nil {
		return false, err
	}
	rec, err := app.FindFirstRecordByFilter(
		ColSchemaMigrations,
		"version = {:ver}",
		dbx.Params{"ver": version},
	)
	if err != nil || rec == nil {
		return false, nil
	}
	return true, nil
}

// RunOnce executes fn only if version has not yet been recorded in tb_schema_migrations.
// Returns applied=true when fn ran and was recorded on this call, or applied=false when skipped.
func RunOnce(app core.App, version int, name string, fn func(app core.App) error) (bool, error) {
	col, err := EnsureMigrationsCollection(app)
	if err != nil {
		return false, fmt.Errorf("ensure %s: %w", ColSchemaMigrations, err)
	}
	applied, err := IsMigrationApplied(app, version)
	if err != nil {
		return false, err
	}
	if applied {
		return false, nil
	}
	if fn != nil {
		if err := fn(app); err != nil {
			return false, fmt.Errorf("migration v%d (%s): %w", version, name, err)
		}
	}
	rec := core.NewRecord(col)
	rec.Set("version", version)
	rec.Set("name", name)
	rec.Set("applied_at", time.Now().UTC().Format(time.RFC3339))
	if err := app.Save(rec); err != nil {
		return false, fmt.Errorf("record migration v%d (%s): %w", version, name, err)
	}
	return true, nil
}

// RunMigrations applies an ordered slice of migrations, skipping versions already present in tb_schema_migrations.
func RunMigrations(app core.App, list []Migration) (int, error) {
	col, err := EnsureMigrationsCollection(app)
	if err != nil {
		return 0, err
	}
	existing, err := app.FindRecordsByFilter(ColSchemaMigrations, "", "", 1000, 0)
	if err != nil {
		return 0, err
	}
	done := make(map[int]bool, len(existing))
	for _, r := range existing {
		done[r.GetInt("version")] = true
	}

	sorted := make([]Migration, len(list))
	copy(sorted, list)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Version < sorted[j].Version })

	appliedCount := 0
	for _, m := range sorted {
		if done[m.Version] {
			continue
		}
		if m.Up != nil {
			if err := m.Up(app); err != nil {
				return appliedCount, fmt.Errorf("migration v%d (%s): %w", m.Version, m.Name, err)
			}
		}
		rec := core.NewRecord(col)
		rec.Set("version", m.Version)
		rec.Set("name", m.Name)
		rec.Set("applied_at", time.Now().UTC().Format(time.RFC3339))
		if err := app.Save(rec); err != nil {
			return appliedCount, fmt.Errorf("record migration v%d (%s): %w", m.Version, m.Name, err)
		}
		done[m.Version] = true
		appliedCount++
	}
	return appliedCount, nil
}

// BuiltinSchemaMigrations returns the ordered catalog of historical schema evolution patches.
// Once applied on an instance, subsequent startups skip per-field reflection across collections.
func BuiltinSchemaMigrations() []Migration {
	return []Migration{
		{
			Version: 1,
			Name:    "20260601_tools_ownership_lifecycle_seo_api_workspace_fields",
			Up:      migrateToolsCollectionFields,
		},
		{
			Version: 2,
			Name:    "20260715_versions_warnings_thumbnails_and_remix_source",
			Up:      migrateVersionsCollectionFields,
		},
		{
			Version: 3,
			Name:    "20260810_api_tokens_owner_scopes_and_workspace_fields",
			Up:      migrateAPITokensCollectionFields,
		},
		{
			Version: 4,
			Name:    "20260905_analytics_and_feedback_composite_indexes",
			Up:      migrateAnalyticsAndFeedbackIndexes,
		},
		{
			Version: 5,
			Name:    "20261012_user_profiles_identity_role_and_default_workspace",
			Up:      migrateUserProfilesCollectionFields,
		},
		{
			Version: 6,
			Name:    "20261120_workspaces_slug_and_owner_indexes",
			Up:      migrateWorkspacesIndexes,
		},
	}
}

func migrateToolsCollectionFields(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		return err
	}
	changed := false
	ownerAdded := false
	addText := func(name string, max int) {
		if existing.Fields.GetByName(name) == nil {
			existing.Fields.Add(&core.TextField{Name: name, Max: max})
			changed = true
			if name == "owner_id" {
				ownerAdded = true
			}
		}
	}
	addBool := func(name string) {
		if existing.Fields.GetByName(name) == nil {
			existing.Fields.Add(&core.BoolField{Name: name})
			changed = true
		}
	}
	addText("owner_id", 80)
	addText("owner_name", 120)
	addText("owner_email", 160)
	addText("access_code_hash", 128)
	addBool("pinned")
	if existing.Fields.GetByName("lifecycle_status") == nil {
		existing.Fields.Add(&core.SelectField{Name: "lifecycle_status", Values: []string{"active", "archived", "sunsetting", "offline"}, MaxSelect: 1})
		changed = true
	}
	addText("sunset_at", 64)
	addText("sunset_notice", 500)
	addText("redirect_url", 500)
	addBool("allow_remix")
	addBool("seo_noindex")
	if existing.Fields.GetByName("table_acl") == nil {
		existing.Fields.Add(&core.JSONField{Name: "table_acl", MaxSize: 65536})
		changed = true
	}
	addBool("kv_readonly")
	addText("og_image_hash", 128)
	addText("og_image_mime", 64)
	addText("thumbnail_hash", 128)
	addText("thumbnail_mime", 64)
	if existing.Fields.GetByName("proxy_allow") == nil {
		existing.Fields.Add(&core.JSONField{Name: "proxy_allow", MaxSize: 8192})
		changed = true
	}
	addText("api_spec", 131072)
	addText("workspace_id", 80)

	if ownerAdded {
		existing.AddIndex("idx_tb_tools_owner", false, "owner_id", "")
	}
	if existing.GetIndex("idx_tb_tools_workspace") == "" {
		existing.AddIndex("idx_tb_tools_workspace", false, "workspace_id", "")
		changed = true
	}
	if existing.GetIndex("idx_tb_tools_vis_pin_upd") == "" && existing.Fields.GetByName("updated") != nil {
		existing.AddIndex("idx_tb_tools_vis_pin_upd", false, "visibility, pinned, updated", "")
		changed = true
	}
	if changed {
		return app.Save(existing)
	}
	return nil
}

// MigrateLegacyWebhooksToNotify converts any existing tb_webhooks rows into
// workspace/user generic_webhook tb_connections (with hmac_secret + raw_event payload_mode)
// and matching event-triggered tb_notify_rules, then physically drops tb_webhooks and tb_webhook_deliveries.
func MigrateLegacyWebhooksToNotify(app core.App, secret string) error {
	webhooksCol, whErr := app.FindCollectionByNameOrId("tb_webhooks")
	deliveriesCol, delivErr := app.FindCollectionByNameOrId("tb_webhook_deliveries")
	if whErr != nil && delivErr != nil {
		_, _ = app.DB().NewQuery("DROP TABLE IF EXISTS tb_webhook_deliveries").Execute()
		_, _ = app.DB().NewQuery("DROP TABLE IF EXISTS tb_webhooks").Execute()
		return nil
	}

	if whErr == nil && webhooksCol != nil {
		legacyHooks, err := app.FindRecordsByFilter("tb_webhooks", "", "created", 5000, 0)
		if err != nil {
			return fmt.Errorf("read legacy tb_webhooks: %w", err)
		}
		if len(legacyHooks) > 0 {
			if err := EnsureNotificationSchema(app); err != nil {
				return fmt.Errorf("ensure notification schema before webhook migration: %w", err)
			}
			box, err := secretbox.New(secret)
			if err != nil {
				return fmt.Errorf("init secretbox for legacy webhook migration: %w", err)
			}
			connCol, err := app.FindCollectionByNameOrId(ColConnections)
			if err != nil {
				return err
			}
			ruleCol, err := app.FindCollectionByNameOrId(ColNotifyRules)
			if err != nil {
				return err
			}

			for _, hook := range legacyHooks {
				targetURL := strings.TrimSpace(hook.GetString("url"))
				if targetURL == "" {
					continue
				}
				hookSecret := strings.TrimSpace(hook.GetString("secret"))
				toolID := strings.TrimSpace(hook.GetString("tool_id"))
				toolSlug := strings.TrimSpace(hook.GetString("tool_slug"))
				createdBy := strings.TrimSpace(hook.GetString("created_by"))
				desc := strings.TrimSpace(hook.GetString("description"))
				enabled := hook.GetBool("enabled")

				var workspaceID string
				var ownerID string
				if toolID != "" {
					if toolRec, tErr := app.FindRecordById(ColTools, toolID); tErr == nil && toolRec != nil {
						workspaceID = strings.TrimSpace(toolRec.GetString("workspace_id"))
						ownerID = strings.TrimSpace(toolRec.GetString("owner_id"))
						if toolSlug == "" {
							toolSlug = strings.TrimSpace(toolRec.GetString("slug"))
						}
					}
				}
				if ownerID == "" {
					ownerID = createdBy
				}
				if ownerID == "" {
					ownerID = "system"
				}

				scope := "user"
				if workspaceID != "" {
					scope = "workspace"
				}

				rawCfg := map[string]any{
					"url":          targetURL,
					"payload_mode": "raw_event",
				}
				if hookSecret != "" {
					rawCfg["hmac_secret"] = hookSecret
					rawCfg["secret"] = hookSecret
				}
				configEnc, err := box.EncryptJSON(rawCfg)
				if err != nil {
					return fmt.Errorf("encrypt migrated webhook %s: %w", hook.Id, err)
				}
				preview := map[string]any{
					"url_masked":      secretbox.MaskURL(targetURL),
					"has_secret":      hookSecret != "",
					"has_hmac_secret": hookSecret != "",
					"payload_mode":    "raw_event",
					"header_keys":     []string{},
				}

				connName := fmt.Sprintf("Webhook (%s)", toolSlug)
				if desc != "" {
					connName = desc
				}
				if len(connName) > 120 {
					connName = connName[:120]
				}

				connRec := core.NewRecord(connCol)
				connRec.Set("name", connName)
				connRec.Set("description", desc)
				connRec.Set("scope", scope)
				connRec.Set("workspace_id", workspaceID)
				connRec.Set("owner_id", ownerID)
				connRec.Set("owner_name", createdBy)
				connRec.Set("provider_type", "generic_webhook")
				connRec.Set("config_enc", configEnc)
				connRec.Set("config_preview", preview)
				connRec.Set("enabled", enabled)
				if err := app.Save(connRec); err != nil {
					return fmt.Errorf("save migrated connection for webhook %s: %w", hook.Id, err)
				}

				var events []string
				_ = hook.UnmarshalJSONField("events", &events)
				if len(events) == 0 {
					events = []string{"*"}
				}

				ruleRec := core.NewRecord(ruleCol)
				ruleRec.Set("tool_id", toolID)
				ruleRec.Set("tool_slug", toolSlug)
				ruleRec.Set("workspace_id", workspaceID)
				ruleRec.Set("connection_id", connRec.Id)
				ruleRec.Set("name", connName)
				ruleRec.Set("description", desc)
				ruleRec.Set("enabled", enabled)
				ruleRec.Set("trigger_type", "event")
				ruleRec.Set("cron_expr", "")
				ruleRec.Set("timezone", "Asia/Shanghai")
				ruleRec.Set("events", events)
				ruleRec.Set("event_filter", map[string]string{})
				ruleRec.Set("data_context", map[string]any{})
				ruleRec.Set("condition", map[string]any{"type": "always"})
				ruleRec.Set("template", map[string]any{
					"format": "text",
					"title":  "Webhook: " + toolSlug,
					"body":   "{{event.name}}",
				})
				ruleRec.Set("created_by", createdBy)
				if err := app.Save(ruleRec); err != nil {
					return fmt.Errorf("save migrated notify rule for webhook %s: %w", hook.Id, err)
				}
			}
		}
	}

	if delivErr == nil && deliveriesCol != nil {
		if err := app.Delete(deliveriesCol); err != nil {
			return fmt.Errorf("drop collection tb_webhook_deliveries: %w", err)
		}
	}
	if whErr == nil && webhooksCol != nil {
		if err := app.Delete(webhooksCol); err != nil {
			return fmt.Errorf("drop collection tb_webhooks: %w", err)
		}
	}
	_, _ = app.DB().NewQuery("DROP TABLE IF EXISTS tb_webhook_deliveries").Execute()
	_, _ = app.DB().NewQuery("DROP TABLE IF EXISTS tb_webhooks").Execute()
	return nil
}

func migrateVersionsCollectionFields(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColVersions)
	if err != nil {
		return err
	}
	changed := false
	if existing.Fields.GetByName("security_warnings") == nil {
		existing.Fields.Add(&core.JSONField{Name: "security_warnings", MaxSize: 256 * 1024})
		changed = true
	}
	if existing.Fields.GetByName("thumbnail_hash") == nil {
		existing.Fields.Add(&core.TextField{Name: "thumbnail_hash", Max: 128})
		changed = true
	}
	if existing.Fields.GetByName("thumbnail_mime") == nil {
		existing.Fields.Add(&core.TextField{Name: "thumbnail_mime", Max: 64})
		changed = true
	}
	if sf, ok := existing.Fields.GetByName("source_type").(*core.SelectField); ok && sf != nil {
		hasRemix := false
		for _, v := range sf.Values {
			if v == "remix" {
				hasRemix = true
				break
			}
		}
		if !hasRemix {
			sf.Values = append(sf.Values, "remix")
			changed = true
		}
	}
	if changed {
		return app.Save(existing)
	}
	return nil
}

func migrateAPITokensCollectionFields(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColAPITokens)
	if err != nil {
		return err
	}
	changed := false
	ownerAdded := false
	if existing.Fields.GetByName("owner_id") == nil {
		existing.Fields.Add(&core.TextField{Name: "owner_id", Max: 80})
		changed = true
		ownerAdded = true
	}
	if existing.Fields.GetByName("owner_email") == nil {
		existing.Fields.Add(&core.TextField{Name: "owner_email", Max: 160})
		changed = true
	}
	if existing.Fields.GetByName("owner_name") == nil {
		existing.Fields.Add(&core.TextField{Name: "owner_name", Max: 120})
		changed = true
	}
	if existing.Fields.GetByName("owner_role") == nil {
		existing.Fields.Add(&core.TextField{Name: "owner_role", Max: 32})
		changed = true
	}
	if existing.Fields.GetByName("allowed_slugs") == nil {
		existing.Fields.Add(&core.JSONField{Name: "allowed_slugs", MaxSize: 32768})
		changed = true
	}
	if existing.Fields.GetByName("workspace_id") == nil {
		existing.Fields.Add(&core.TextField{Name: "workspace_id", Max: 80})
		changed = true
	}
	if ownerAdded {
		existing.AddIndex("idx_tb_api_tokens_owner", false, "owner_id", "")
	}
	if changed {
		return app.Save(existing)
	}
	return nil
}

func migrateAnalyticsAndFeedbackIndexes(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColAnalyticsDaily); err == nil {
		if existing.GetIndex("idx_tb_analytics_daily_slug_day") == "" {
			existing.AddIndex("idx_tb_analytics_daily_slug_day", false, "tool_slug, day", "")
			if err := app.Save(existing); err != nil {
				return err
			}
		}
	}
	if existing, err := app.FindCollectionByNameOrId(ColAnalyticsVisitors); err == nil {
		if existing.GetIndex("idx_tb_analytics_uv_slug_day") == "" {
			existing.AddIndex("idx_tb_analytics_uv_slug_day", false, "tool_slug, day", "")
			if err := app.Save(existing); err != nil {
				return err
			}
		}
	}
	if existing, err := app.FindCollectionByNameOrId(ColFeedback); err == nil {
		if existing.GetIndex("idx_tb_feedback_slug_status") == "" {
			existing.AddIndex("idx_tb_feedback_slug_status", false, "tool_slug, status", "")
			if err := app.Save(existing); err != nil {
				return err
			}
		}
	}
	return nil
}

func migrateUserProfilesCollectionFields(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColUserProfiles)
	if err != nil {
		return err
	}
	changed := false
	if existing.Fields.GetByName("terms_accepted_at") == nil {
		existing.Fields.Add(&core.TextField{Name: "terms_accepted_at", Max: 64})
		changed = true
	}
	if existing.Fields.GetByName("terms_version") == nil {
		existing.Fields.Add(&core.TextField{Name: "terms_version", Max: 32})
		changed = true
	}
	if existing.Fields.GetByName("handle") == nil {
		existing.Fields.Add(&core.TextField{Name: "handle", Max: 64})
		changed = true
	}
	if existing.Fields.GetByName("avatar_url") == nil {
		existing.Fields.Add(&core.TextField{Name: "avatar_url", Max: 500})
		changed = true
	}
	if existing.Fields.GetByName("platform_role") == nil {
		existing.Fields.Add(&core.SelectField{Name: "platform_role", Values: []string{"user", "admin"}, MaxSelect: 1})
		changed = true
	}
	if existing.Fields.GetByName("status") == nil {
		existing.Fields.Add(&core.SelectField{Name: "status", Values: []string{"active", "suspended"}, MaxSelect: 1})
		changed = true
	}
	if existing.Fields.GetByName("default_workspace_id") == nil {
		existing.Fields.Add(&core.TextField{Name: "default_workspace_id", Max: 80})
		changed = true
	}
	if existing.GetIndex("idx_tb_user_profiles_email") == "" {
		existing.AddIndex("idx_tb_user_profiles_email", false, "email", "")
		changed = true
	}
	if changed {
		return app.Save(existing)
	}
	return nil
}

func migrateWorkspacesIndexes(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColWorkspaces)
	if err != nil {
		return err
	}
	changed := false
	if existing.GetIndex("idx_tb_workspaces_slug") == "" {
		existing.AddIndex("idx_tb_workspaces_slug", true, "slug", "")
		changed = true
	}
	if existing.GetIndex("idx_tb_workspaces_owner") == "" {
		existing.AddIndex("idx_tb_workspaces_owner", false, "owner_user_id", "")
		changed = true
	}
	if changed {
		return app.Save(existing)
	}
	return nil
}
