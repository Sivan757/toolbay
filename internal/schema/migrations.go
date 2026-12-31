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

	// MigrationVersionWorkspaceSingleTrack moves quotas to tb_workspaces, enforces non-empty tb_tools.workspace_id, adds created_by & is_platform_admin.
	MigrationVersionWorkspaceSingleTrack = 9

	// MigrationVersionToolIDForeignKeys adds immutable tool_id foreign keys and composite indexes across all child tables, adds allowed_tool_ids, and creates tb_slug_redirects.
	MigrationVersionToolIDForeignKeys = 10

	// MigrationVersionCrossOriginIsolated adds the opt-in cross_origin_isolated boolean field on tb_tools.
	MigrationVersionCrossOriginIsolated = 11

	// MigrationVersionNormalizeCategories normalizes legacy tb_tools.category labels to the 5 canonical categories.
	MigrationVersionNormalizeCategories = 12

	// MigrationVersionVisitorGrants creates the tb_visitor_grants collection for remembered sandbox visitor consents.
	MigrationVersionVisitorGrants = 13

	// MigrationVersionScheduledJobs creates tb_jobs and tb_job_runs for sandboxed scheduled jobs.
	MigrationVersionScheduledJobs = 14

	// MigrationVersionVersionPublisher adds published_by_id, published_by_name, and published_via to tb_versions.
	MigrationVersionVersionPublisher = 15

	// MigrationVersionRowsUpdatedIndex adds the composite (tool_slug, table_name, updated) index on tb_rows.
	MigrationVersionRowsUpdatedIndex = 16

	// MigrationVersionFunctions creates tb_functions and tb_function_logs for request-triggered sandbox functions.
	MigrationVersionFunctions = 17

	// MigrationVersionWorkspacePrivateHosts adds per-workspace private_host_allowlist grants on tb_workspaces.
	MigrationVersionWorkspacePrivateHosts = 18

	// MigrationVersionExtendedConnections extends tb_connections.provider_type with upstream_mcp, llm_provider, and external_http.
	MigrationVersionExtendedConnections = 19

	// MigrationVersionDurableWorkflows creates tb_workflows, tb_workflow_runs, and tb_workflow_steps for durable workflows.
	MigrationVersionDurableWorkflows = 20

	// MigrationVersionAllowMicrophone adds the opt-in allow_microphone boolean field on tb_tools.
	MigrationVersionAllowMicrophone = 21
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
		legacyHooks, err := app.FindRecordsByFilter("tb_webhooks", "", "", 5000, 0)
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

// MigrateWorkspaceSingleTrackAndQuotas upgrades legacy instances to the v2.0 Workspace single-track model:
// 1. Adds max_tools, max_versions, max_blob_bytes to tb_workspaces.
// 2. Adds is_platform_admin to tb_user_profiles (backfilled from platform_role="admin") and migrates per-user quota overrides onto personal workspaces.
// 3. Adds created_by to tb_tools (backfilled from owner_id), backfills any empty tb_tools.workspace_id into personal/official workspaces, and enforces workspace_id Required=true.
func MigrateWorkspaceSingleTrackAndQuotas(app core.App) error {
	// 1. Ensure tb_workspaces quota columns exist.
	wsCol, err := app.FindCollectionByNameOrId(ColWorkspaces)
	if err != nil {
		return err
	}
	wsChanged := false
	for _, name := range []string{"max_tools", "max_versions", "max_blob_bytes"} {
		if wsCol.Fields.GetByName(name) == nil {
			wsCol.Fields.Add(&core.NumberField{Name: name, OnlyInt: true})
			wsChanged = true
		}
	}
	if wsChanged {
		if err := app.Save(wsCol); err != nil {
			return fmt.Errorf("add quota fields to tb_workspaces: %w", err)
		}
	}

	// Ensure system `official` workspace exists as the canonical container for system/unowned tools.
	officialWS, err := app.FindFirstRecordByFilter(ColWorkspaces, "slug = 'official'", nil)
	if err != nil || officialWS == nil {
		officialWS = core.NewRecord(wsCol)
		officialWS.Set("slug", "official")
		officialWS.Set("name", "兔贝官方")
		officialWS.Set("description", "平台官方展示与系统内置微应用空间")
		officialWS.Set("kind", "team")
		officialWS.Set("is_system", true)
		if err := app.Save(officialWS); err != nil {
			return fmt.Errorf("create official workspace during v2.2 migration: %w", err)
		}
	}

	// Helper: find or create personal workspace for a regular user ID.
	memCol, _ := app.FindCollectionByNameOrId(ColWorkspaceMembers)
	ensurePersonalWS := func(userID, displayName string) (*core.Record, error) {
		uid := strings.TrimSpace(userID)
		if uid == "" || strings.HasPrefix(uid, "superuser:") {
			return officialWS, nil
		}
		if existing, fErr := app.FindFirstRecordByFilter(ColWorkspaces, "kind = 'personal' && owner_user_id = {:uid}", dbx.Params{"uid": uid}); fErr == nil && existing != nil {
			return existing, nil
		}
		slug := "u-" + strings.ToLower(uid)
		if len(slug) > 64 {
			slug = slug[:64]
		}
		if existing, fErr := app.FindFirstRecordByFilter(ColWorkspaces, "slug = {:s}", dbx.Params{"s": slug}); fErr == nil && existing != nil {
			return existing, nil
		}
		name := strings.TrimSpace(displayName)
		if name == "" {
			name = "个人空间"
		} else {
			name = name + " 的个人空间"
		}
		rec := core.NewRecord(wsCol)
		rec.Set("slug", slug)
		rec.Set("name", name)
		rec.Set("kind", "personal")
		rec.Set("owner_user_id", uid)
		rec.Set("is_system", false)
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		if memCol != nil {
			mem := core.NewRecord(memCol)
			mem.Set("workspace_id", rec.Id)
			mem.Set("user_id", uid)
			mem.Set("role", "owner")
			_ = app.Save(mem)
		}
		return rec, nil
	}

	// 2. Ensure tb_user_profiles.is_platform_admin exists, backfill from platform_role, and migrate user quota overrides to personal workspaces.
	if profCol, pErr := app.FindCollectionByNameOrId(ColUserProfiles); pErr == nil && profCol != nil {
		if profCol.Fields.GetByName("is_platform_admin") == nil {
			profCol.Fields.Add(&core.BoolField{Name: "is_platform_admin"})
			if err := app.Save(profCol); err != nil {
				return fmt.Errorf("add is_platform_admin to tb_user_profiles: %w", err)
			}
		}
		if profiles, fErr := app.FindRecordsByFilter(ColUserProfiles, "", "", 10000, 0); fErr == nil {
			for _, prof := range profiles {
				dirty := false
				if strings.EqualFold(strings.TrimSpace(prof.GetString("platform_role")), "admin") && !prof.GetBool("is_platform_admin") {
					prof.Set("is_platform_admin", true)
					dirty = true
				}
				maxTools := prof.GetInt("max_tools")
				maxVersions := prof.GetInt("max_versions")
				if maxTools != 0 || maxVersions != 0 {
					if pws, wErr := ensurePersonalWS(prof.GetString("user_id"), prof.GetString("name")); wErr == nil && pws != nil && !pws.GetBool("is_system") {
						wsDirty := false
						if maxTools != 0 && pws.GetInt("max_tools") == 0 {
							pws.Set("max_tools", maxTools)
							wsDirty = true
						}
						if maxVersions != 0 && pws.GetInt("max_versions") == 0 {
							pws.Set("max_versions", maxVersions)
							wsDirty = true
						}
						if wsDirty {
							_ = app.Save(pws)
						}
						if strings.TrimSpace(prof.GetString("default_workspace_id")) == "" {
							prof.Set("default_workspace_id", pws.Id)
							dirty = true
						}
					}
				}
				if dirty {
					_ = app.Save(prof)
				}
			}
		}
	}

	// 3. Ensure tb_tools.created_by exists, backfill created_by and empty workspace_id, then enforce workspace_id Required=true.
	toolsCol, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		return err
	}
	if toolsCol.Fields.GetByName("created_by") == nil {
		toolsCol.Fields.Add(&core.TextField{Name: "created_by", Max: 80})
		if err := app.Save(toolsCol); err != nil {
			return fmt.Errorf("add created_by to tb_tools: %w", err)
		}
	}
	if allTools, tErr := app.FindRecordsByFilter(ColTools, "", "", 20000, 0); tErr == nil {
		for _, tool := range allTools {
			dirty := false
			oid := strings.TrimSpace(tool.GetString("owner_id"))
			if strings.TrimSpace(tool.GetString("created_by")) == "" && oid != "" {
				tool.Set("created_by", oid)
				dirty = true
			}
			if strings.TrimSpace(tool.GetString("workspace_id")) == "" {
				wsRec, wErr := ensurePersonalWS(oid, tool.GetString("owner_name"))
				if wErr != nil || wsRec == nil {
					wsRec = officialWS
				}
				tool.Set("workspace_id", wsRec.Id)
				dirty = true
			}
			if dirty {
				if err := app.Save(tool); err != nil {
					return fmt.Errorf("backfill tool %s workspace_id/created_by: %w", tool.Id, err)
				}
			}
		}
	}

	// Reload tb_tools and enforce workspace_id Required=true now that all rows have a valid workspace_id.
	toolsCol, err = app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		return err
	}
	if tf, ok := toolsCol.Fields.GetByName("workspace_id").(*core.TextField); ok && tf != nil && !tf.Required {
		tf.Required = true
		if err := app.Save(toolsCol); err != nil {
			return fmt.Errorf("enforce required workspace_id on tb_tools: %w", err)
		}
	}
	return nil
}

type childToolIDIndexSpec struct {
	collection string
	indexes    []struct {
		name   string
		unique bool
		cols   string
	}
}

// MigrateToolIDForeignKeys adds immutable tool_id columns and composite indexes to all tool child tables,
// backfills tool_id from tb_tools(slug -> id), adds allowed_tool_ids on tb_api_tokens, and ensures tb_slug_redirects.
func MigrateToolIDForeignKeys(app core.App) error {
	if err := ensureSlugRedirectsCollection(app); err != nil {
		return fmt.Errorf("ensure tb_slug_redirects: %w", err)
	}

	specs := []childToolIDIndexSpec{
		{ColVersions, []struct{ name string; unique bool; cols string }{
			{"idx_tb_versions_tool_id_ver", false, "tool_id, version"},
		}},
		{ColKV, []struct{ name string; unique bool; cols string }{
			{"idx_tb_kv_tool_id_key", false, "tool_id, key"},
		}},
		{ColRows, []struct{ name string; unique bool; cols string }{
			{"idx_tb_rows_tool_id_table", false, "tool_id, table_name, created"},
		}},
		{ColFeedback, []struct{ name string; unique bool; cols string }{
			{"idx_tb_feedback_tid_ver", false, "tool_id, version, created"},
			{"idx_tb_feedback_tid_status", false, "tool_id, status"},
		}},
		{ColAnalyticsDaily, []struct{ name string; unique bool; cols string }{
			{"idx_tb_analytics_daily_tid_key", false, "tool_id, version, day, event_name"},
			{"idx_tb_analytics_daily_tid_day", false, "tool_id, day"},
		}},
		{ColAnalyticsVisitors, []struct{ name string; unique bool; cols string }{
			{"idx_tb_analytics_uv_tid_key", false, "tool_id, version, day, visitor_hash"},
			{"idx_tb_analytics_uv_tid_day", false, "tool_id, day"},
		}},
		{ColAnalyticsProps, []struct{ name string; unique bool; cols string }{
			{"idx_tb_analytics_props_tid_uniq", false, "tool_id, version, day, event_name, props_hash"},
			{"idx_tb_analytics_props_tid_lookup", false, "tool_id, day, event_name"},
		}},
		{ColBlobPackages, []struct{ name string; unique bool; cols string }{
			{"idx_tb_blob_pkg_tid_uniq", false, "tool_id, package_id"},
		}},
		{ColBlobReleases, []struct{ name string; unique bool; cols string }{
			{"idx_tb_blob_rel_tid_uniq", false, "tool_id, package_id, version"},
			{"idx_tb_blob_rel_tid_pkg", false, "tool_id, package_id"},
		}},
		{ColNotifyRules, nil},
	}

	for _, sp := range specs {
		col, err := app.FindCollectionByNameOrId(sp.collection)
		if err != nil || col == nil {
			continue
		}
		changed := false
		if col.Fields.GetByName("tool_id") == nil {
			col.Fields.Add(&core.TextField{Name: "tool_id", Max: 80})
			changed = true
		}
		if tf, ok := col.Fields.GetByName("tool_slug").(*core.TextField); ok && tf != nil && tf.Required {
			tf.Required = false
			changed = true
		}
		for _, idx := range sp.indexes {
			if col.GetIndex(idx.name) == "" {
				col.AddIndex(idx.name, idx.unique, idx.cols, "")
				changed = true
			}
		}
		if changed {
			if err := app.Save(col); err != nil {
				return fmt.Errorf("upgrade %s tool_id schema: %w", sp.collection, err)
			}
		}
	}

	// Upgrade tb_api_tokens with allowed_tool_ids.
	if tokCol, err := app.FindCollectionByNameOrId(ColAPITokens); err == nil && tokCol != nil {
		if tokCol.Fields.GetByName("allowed_tool_ids") == nil {
			tokCol.Fields.Add(&core.JSONField{Name: "allowed_tool_ids", MaxSize: 32768})
			if err := app.Save(tokCol); err != nil {
				return fmt.Errorf("add allowed_tool_ids to tb_api_tokens: %w", err)
			}
		}
	}

	// Build slug -> tool_id lookup map from tb_tools.
	slugToID := make(map[string]string)
	if tools, err := app.FindRecordsByFilter(ColTools, "", "", 20000, 0); err == nil {
		for _, t := range tools {
			slug := strings.ToLower(strings.TrimSpace(t.GetString("slug")))
			if slug != "" {
				slugToID[slug] = t.Id
			}
		}
	}

	// Backfill tb_versions.tool_id from its existing relation column `tool` first.
	if _, err := app.FindCollectionByNameOrId(ColVersions); err == nil {
		_, _ = app.DB().NewQuery("UPDATE tb_versions SET tool_id = tool WHERE (tool_id = '' OR tool_id IS NULL) AND tool != ''").Execute()
	}

	// Batch backfill tool_id from tool_slug across all child tables.
	childTables := []string{
		ColVersions,
		ColKV,
		ColRows,
		ColFeedback,
		ColAnalyticsDaily,
		ColAnalyticsVisitors,
		ColAnalyticsProps,
		ColBlobPackages,
		ColBlobReleases,
		ColNotifyRules,
	}
	for _, tbl := range childTables {
		if _, err := app.FindCollectionByNameOrId(tbl); err != nil {
			continue
		}
		for slug, tid := range slugToID {
			_, _ = app.DB().NewQuery("UPDATE " + tbl + " SET tool_id = {:tid} WHERE (tool_id = '' OR tool_id IS NULL) AND lower(tool_slug) = {:slug}").Bind(dbx.Params{"tid": tid, "slug": slug}).Execute()
		}
	}

	// Backfill tb_api_tokens.allowed_tool_ids from allowed_slugs and upgrade legacy "publish" scope to "deploy".
	if tokens, err := app.FindRecordsByFilter(ColAPITokens, "", "", 10000, 0); err == nil {
		for _, tok := range tokens {
			dirty := false
			var scopes []string
			_ = tok.UnmarshalJSONField("scopes", &scopes)
			if len(scopes) > 0 {
				hasDeploy := false
				hasPublish := false
				nextScopes := make([]string, 0, len(scopes))
				for _, sc := range scopes {
					norm := strings.ToLower(strings.TrimSpace(sc))
					if norm == "deploy" {
						hasDeploy = true
						nextScopes = append(nextScopes, sc)
					} else if norm == "publish" {
						hasPublish = true
					} else {
						nextScopes = append(nextScopes, sc)
					}
				}
				if hasPublish {
					if !hasDeploy {
						nextScopes = append([]string{"deploy"}, nextScopes...)
					}
					tok.Set("scopes", nextScopes)
					dirty = true
				}
			}
			var slugs []string
			_ = tok.UnmarshalJSONField("allowed_slugs", &slugs)
			if len(slugs) > 0 {
				var existingIDs []string
				_ = tok.UnmarshalJSONField("allowed_tool_ids", &existingIDs)
				if len(existingIDs) == 0 {
					ids := make([]string, 0, len(slugs))
					seen := make(map[string]struct{}, len(slugs))
					for _, raw := range slugs {
						if tid, ok := slugToID[strings.ToLower(strings.TrimSpace(raw))]; ok {
							if _, dup := seen[tid]; !dup {
								seen[tid] = struct{}{}
								ids = append(ids, tid)
							}
						}
					}
					if len(ids) > 0 {
						tok.Set("allowed_tool_ids", ids)
						dirty = true
					}
				}
			}
			if dirty {
				_ = app.Save(tok)
			}
		}
	}
	return nil
}

// MigrateToolsCrossOriginIsolated adds the opt-in cross_origin_isolated boolean field to tb_tools.
func MigrateToolsCrossOriginIsolated(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		return err
	}
	if existing.Fields.GetByName("cross_origin_isolated") != nil {
		return nil
	}
	existing.Fields.Add(&core.BoolField{Name: "cross_origin_isolated"})
	return app.Save(existing)
}

// MigrateToolsAllowMicrophone adds the opt-in allow_microphone boolean field to tb_tools.
func MigrateToolsAllowMicrophone(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColTools)
	if err != nil {
		return err
	}
	if existing.Fields.GetByName("allow_microphone") != nil {
		return nil
	}
	existing.Fields.Add(&core.BoolField{Name: "allow_microphone"})
	return app.Save(existing)
}

// MigrateNormalizeCategories normalizes legacy tb_tools.category values into the 5 canonical categories.
// Empty values and unrecognized custom categories are preserved.
func MigrateNormalizeCategories(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColTools); err != nil {
		return err
	}
	records, err := app.FindRecordsByFilter(ColTools, "", "", 20000, 0)
	if err != nil {
		return fmt.Errorf("list tb_tools for category normalization: %w", err)
	}
	for _, rec := range records {
		raw := rec.GetString("category")
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		norm := NormalizeCategory(trimmed)
		if norm == raw {
			continue
		}
		rec.Set("category", norm)
		if err := app.Save(rec); err != nil {
			return fmt.Errorf("normalize category for tool %s: %w", rec.Id, err)
		}
	}
	return nil
}

// MigrateVisitorGrants idempotently ensures the tb_visitor_grants collection and its indexes exist.
func MigrateVisitorGrants(app core.App) error {
	return ensureVisitorGrantsCollection(app)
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

// MigrateVersionPublisherFields idempotently adds published_by_id, published_by_name, and published_via to tb_versions.
func MigrateVersionPublisherFields(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColVersions)
	if err != nil {
		return nil
	}
	changed := false
	if existing.Fields.GetByName("published_by_id") == nil {
		existing.Fields.Add(&core.TextField{Name: "published_by_id", Max: 80})
		changed = true
	}
	if existing.Fields.GetByName("published_by_name") == nil {
		existing.Fields.Add(&core.TextField{Name: "published_by_name", Max: 160})
		changed = true
	}
	if existing.Fields.GetByName("published_via") == nil {
		existing.Fields.Add(&core.TextField{Name: "published_via", Max: 120})
		changed = true
	}
	if changed {
		return app.Save(existing)
	}
	return nil
}

// MigrateRowsUpdatedIndex idempotently adds the composite (tool_slug, table_name, updated) index to tb_rows.
func MigrateRowsUpdatedIndex(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColRows)
	if err != nil {
		return nil
	}
	if existing.GetIndex("idx_tb_rows_slug_table_updated") != "" {
		return nil
	}
	existing.AddIndex("idx_tb_rows_slug_table_updated", false, "tool_slug, table_name, updated", "")
	return app.Save(existing)
}

// MigrateWorkspacePrivateHosts idempotently adds private_host_allowlist to tb_workspaces.
func MigrateWorkspacePrivateHosts(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColWorkspaces)
	if err != nil {
		return nil
	}
	if existing.Fields.GetByName("private_host_allowlist") != nil {
		return nil
	}
	existing.Fields.Add(&core.JSONField{Name: "private_host_allowlist", MaxSize: 8192})
	return app.Save(existing)
}

// MigrateExtendedConnections idempotently extends tb_connections.provider_type with upstream_mcp, llm_provider, and external_http.
func MigrateExtendedConnections(app core.App) error {
	existing, err := app.FindCollectionByNameOrId(ColConnections)
	if err != nil {
		return nil
	}
	changed := false
	if f, ok := existing.Fields.GetByName("provider_type").(*core.SelectField); ok && f != nil {
		want := []string{"feishu_webhook", "generic_webhook", "feishu_app_bot", "upstream_mcp", "llm_provider", "external_http"}
		have := make(map[string]struct{}, len(f.Values))
		for _, v := range f.Values {
			have[v] = struct{}{}
		}
		for _, v := range want {
			if _, ok := have[v]; !ok {
				f.Values = append(f.Values, v)
				changed = true
			}
		}
	}
	if tf, ok := existing.Fields.GetByName("config_enc").(*core.TextField); ok && tf != nil && tf.Max < 16384 {
		tf.Max = 16384
		changed = true
	}
	if changed {
		return app.Save(existing)
	}
	return nil
}
