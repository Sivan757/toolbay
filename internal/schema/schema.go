package schema

import (
	"database/sql"
	"errors"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/Sivan757/toolbay/internal/config"
)

const (
	ColTools             = "tb_tools"
	ColVersions          = "tb_versions"
	ColKV                = "tb_kv"
	ColRows              = "tb_rows"
	ColAPITokens         = "tb_api_tokens"
	ColAnalyticsDaily      = "tb_analytics_daily"
	ColAnalyticsVisitors   = "tb_analytics_visitors"
	ColAnalyticsProps      = "tb_analytics_props_daily"
	ColFeedback            = "tb_feedback"
	ColUserProfiles      = "tb_user_profiles"
	ColInviteCodes       = "tb_invite_codes"
	ColSettings          = "tb_settings"
	ColBlobPackages      = "tb_blob_packages"
	ColBlobReleases      = "tb_blob_releases"
	ColSlugRedirects     = "tb_slug_redirects"
	ColVisitorGrants     = "tb_visitor_grants"
)

// EnsureSchema creates the ToolBay collections and initial superuser idempotently.
func EnsureSchema(app core.App, cfg *config.Config) error {
	if err := TuneSQLite(app); err != nil {
		return err
	}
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
	if err := ensureAnalyticsDailyCollection(app); err != nil {
		return err
	}
	if err := ensureAnalyticsVisitorsCollection(app); err != nil {
		return err
	}
	if err := ensureAnalyticsPropsCollection(app); err != nil {
		return err
	}
	if err := ensureFeedbackCollection(app); err != nil {
		return err
	}
	if err := ensureUserProfilesCollection(app); err != nil {
		return err
	}
	if err := ensureInviteCodesCollection(app); err != nil {
		return err
	}
	if err := ensureSettingsCollection(app); err != nil {
		return err
	}
	if err := ensureBlobCollections(app); err != nil {
		return err
	}
	if err := ensureSlugRedirectsCollection(app); err != nil {
		return err
	}
	if err := EnsureAuthWorkspaceSchema(app); err != nil {
		return err
	}
	if err := EnsureNotificationSchema(app); err != nil {
		return err
	}
	if err := EnsureJobsSchema(app); err != nil {
		return err
	}
	if err := EnsureFunctionsSchema(app); err != nil {
		return err
	}
	if err := EnsureWorkflowsSchema(app); err != nil {
		return err
	}
	if _, err := RunMigrations(app, BuiltinSchemaMigrations()); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionMigrateLegacyWebhooks, "20261220_v2_migrate_legacy_webhooks_to_notify_and_drop", func(a core.App) error {
		return MigrateLegacyWebhooksToNotify(a, cfg.Secret)
	}); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionWorkspaceSingleTrack, "20261220_v2_workspace_single_track_and_quotas", MigrateWorkspaceSingleTrackAndQuotas); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionToolIDForeignKeys, "20261220_v2_tool_id_foreign_keys_and_slug_redirects", MigrateToolIDForeignKeys); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionCrossOriginIsolated, "20261221_v2_tools_cross_origin_isolated", MigrateToolsCrossOriginIsolated); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionNormalizeCategories, "20261221_v2_normalize_tool_categories", MigrateNormalizeCategories); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionScheduledJobs, "20261221_v2_scheduled_jobs", EnsureJobsSchema); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionVisitorGrants, "20261221_v2_visitor_grants", MigrateVisitorGrants); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionVersionPublisher, "20261221_v2_version_publisher_attribution", MigrateVersionPublisherFields); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionRowsUpdatedIndex, "20261224_v2_rows_updated_composite_index", MigrateRowsUpdatedIndex); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionFunctions, "20261225_v2_functions_runtime", EnsureFunctionsSchema); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionWorkspacePrivateHosts, "20261225_v2_workspace_private_hosts", MigrateWorkspacePrivateHosts); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionExtendedConnections, "20261225_v2_extended_connection_types", MigrateExtendedConnections); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionDurableWorkflows, "20261225_v2_durable_workflows", EnsureWorkflowsSchema); err != nil {
		return err
	}
	if _, err := RunOnce(app, MigrationVersionAllowMicrophone, "20261231_v2_tools_allow_microphone", MigrateToolsAllowMicrophone); err != nil {
		return err
	}
	if cfg.AuthPBURL == "" {
		if err := ensureLocalUsersRegistration(app); err != nil {
			return err
		}
		if err := ensurePlatformAdminUser(app, cfg.AdminEmail, cfg.AdminPassword); err != nil {
			return err
		}
	}
	return nil
}

func ensureLocalUsersRegistration(app core.App) error {
	usersCol, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil
	}
	if usersCol.CreateRule == nil {
		usersCol.CreateRule = types.Pointer("")
		return app.Save(usersCol)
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

// ensurePlatformAdminUser bootstraps a standard `users` + `tb_user_profiles` platform admin account
// so Studio administrators authenticate as standard users (is_platform_admin=true) without using _superusers.
func ensurePlatformAdminUser(app core.App, email, password string) error {
	if email == "" || password == "" {
		return nil
	}
	usersCol, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil
	}
	userRec, err := app.FindAuthRecordByEmail(usersCol, email)
	if err != nil || userRec == nil {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		userRec = core.NewRecord(usersCol)
		userRec.SetEmail(email)
		userRec.SetPassword(password)
		userRec.SetVerified(true)
		if usersCol.Fields.GetByName("name") != nil {
			userRec.Set("name", "平台管理员")
		}
		if err := app.Save(userRec); err != nil {
			return err
		}
	}
	profCol, err := app.FindCollectionByNameOrId(ColUserProfiles)
	if err != nil {
		return nil
	}
	prof, err := app.FindFirstRecordByFilter(ColUserProfiles, "user_id = {:uid}", map[string]any{"uid": userRec.Id})
	if err != nil || prof == nil {
		prof = core.NewRecord(profCol)
		prof.Set("user_id", userRec.Id)
		prof.Set("email", email)
		prof.Set("name", "平台管理员")
		prof.Set("platform_role", "admin")
		prof.Set("is_platform_admin", true)
		prof.Set("status", "active")
		prof.Set("can_invite", true)
		return app.Save(prof)
	}
	if !prof.GetBool("is_platform_admin") || prof.GetString("platform_role") != "admin" {
		prof.Set("is_platform_admin", true)
		prof.Set("platform_role", "admin")
		if prof.GetString("status") == "" {
			prof.Set("status", "active")
		}
		return app.Save(prof)
	}
	return nil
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
		&core.TextField{Name: "owner_id", Max: 80},
		&core.TextField{Name: "created_by", Max: 80},
		&core.TextField{Name: "owner_name", Max: 120},
		&core.TextField{Name: "owner_email", Max: 160},
		&core.TextField{Name: "workspace_id", Required: true, Max: 80},
		&core.TextField{Name: "access_code_hash", Max: 128},
		&core.NumberField{Name: "active_version", OnlyInt: true},
		&core.NumberField{Name: "latest_version", OnlyInt: true},
		&core.SelectField{Name: "visibility", Values: []string{"public", "private"}, MaxSelect: 1, Required: true},
		&core.BoolField{Name: "strict_csp"},
		&core.BoolField{Name: "allow_external_cdn"},
		&core.BoolField{Name: "cross_origin_isolated"},
		&core.BoolField{Name: "allow_microphone"},
		&core.BoolField{Name: "data_readonly"},
		&core.BoolField{Name: "pinned"},
		&core.SelectField{Name: "lifecycle_status", Values: []string{"active", "archived", "sunsetting", "offline"}, MaxSelect: 1},
		&core.TextField{Name: "sunset_at", Max: 64},
		&core.TextField{Name: "sunset_notice", Max: 500},
		&core.TextField{Name: "redirect_url", Max: 500},
		&core.BoolField{Name: "allow_remix"},
		&core.BoolField{Name: "seo_noindex"},
		&core.JSONField{Name: "table_acl", MaxSize: 65536},
		&core.BoolField{Name: "kv_readonly"},
		&core.TextField{Name: "og_image_hash", Max: 128},
		&core.TextField{Name: "og_image_mime", Max: 64},
		&core.TextField{Name: "thumbnail_hash", Max: 128},
		&core.TextField{Name: "thumbnail_mime", Max: 64},
		&core.JSONField{Name: "proxy_allow", MaxSize: 8192},
		&core.TextField{Name: "api_spec", Max: 131072},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_tools_slug", true, "slug", "")
	col.AddIndex("idx_tb_tools_owner", false, "owner_id", "")
	col.AddIndex("idx_tb_tools_workspace", false, "workspace_id", "")
	col.AddIndex("idx_tb_tools_vis_pin_upd", false, "visibility, pinned, updated", "")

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
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true, Required: true},
		&core.TextField{Name: "entry_file", Required: true, Max: 255},
		&core.TextField{Name: "changelog", Max: 1000},
		&core.SelectField{Name: "source_type", Values: []string{"html", "zip", "mcp", "seed", "remix"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "bundle_hash", Required: true, Max: 128},
		&core.NumberField{Name: "file_count", OnlyInt: true},
		&core.NumberField{Name: "total_bytes", OnlyInt: true},
		&core.JSONField{Name: "manifest", MaxSize: 5 * 1024 * 1024},
		&core.JSONField{Name: "external_urls", MaxSize: 1024 * 1024},
		&core.JSONField{Name: "security_warnings", MaxSize: 256 * 1024},
		&core.TextField{Name: "thumbnail_hash", Max: 128},
		&core.TextField{Name: "thumbnail_mime", Max: 64},
		&core.TextField{Name: "published_by_id", Max: 80},
		&core.TextField{Name: "published_by_name", Max: 160},
		&core.TextField{Name: "published_via", Max: 120},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_versions_slug_ver", true, "tool_slug, version", "")
	col.AddIndex("idx_tb_versions_tool_id_ver", false, "tool_id, version", "")
	return app.Save(col)
}

func ensureKVCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColKV); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColKV)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.TextField{Name: "key", Required: true, Max: 200},
		&core.JSONField{Name: "value", MaxSize: 2 * 1024 * 1024},
		&core.TextField{Name: "updated_by", Max: 120},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_kv_slug_key", true, "tool_slug, key", "")
	col.AddIndex("idx_tb_kv_tool_id_key", false, "tool_id, key", "")
	return app.Save(col)
}

func ensureRowsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColRows); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColRows)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.TextField{Name: "table_name", Required: true, Max: 80},
		&core.JSONField{Name: "data", MaxSize: 2 * 1024 * 1024},
		&core.TextField{Name: "created_by", Max: 120},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_rows_slug_table", false, "tool_slug, table_name, created", "")
	col.AddIndex("idx_tb_rows_slug_table_updated", false, "tool_slug, table_name, updated", "")
	col.AddIndex("idx_tb_rows_tool_id_table", false, "tool_id, table_name, created", "")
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
		&core.TextField{Name: "owner_id", Max: 80},
		&core.TextField{Name: "owner_email", Max: 160},
		&core.TextField{Name: "owner_name", Max: 120},
		&core.TextField{Name: "owner_role", Max: 32},
		&core.JSONField{Name: "scopes", MaxSize: 65536},
		&core.JSONField{Name: "allowed_slugs", MaxSize: 32768},
		&core.JSONField{Name: "allowed_tool_ids", MaxSize: 32768},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "last_used_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_api_tokens_hash", true, "token_hash", "")
	col.AddIndex("idx_tb_api_tokens_owner", false, "owner_id", "")
	return app.Save(col)
}

func ensureAnalyticsDailyCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColAnalyticsDaily); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColAnalyticsDaily)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true},
		&core.TextField{Name: "day", Required: true, Max: 16},
		&core.TextField{Name: "event_name", Required: true, Max: 64},
		&core.NumberField{Name: "count", OnlyInt: true},
	)
	col.AddIndex("idx_tb_analytics_daily_key", true, "tool_slug, version, day, event_name", "")
	col.AddIndex("idx_tb_analytics_daily_slug_day", false, "tool_slug, day", "")
	col.AddIndex("idx_tb_analytics_daily_tid_key", false, "tool_id, version, day, event_name", "")
	col.AddIndex("idx_tb_analytics_daily_tid_day", false, "tool_id, day", "")
	return app.Save(col)
}

func ensureAnalyticsVisitorsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColAnalyticsVisitors); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColAnalyticsVisitors)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true},
		&core.TextField{Name: "day", Required: true, Max: 16},
		&core.TextField{Name: "visitor_hash", Required: true, Max: 64},
	)
	col.AddIndex("idx_tb_analytics_uv_key", true, "tool_slug, version, day, visitor_hash", "")
	col.AddIndex("idx_tb_analytics_uv_slug_day", false, "tool_slug, day", "")
	col.AddIndex("idx_tb_analytics_uv_tid_key", false, "tool_id, version, day, visitor_hash", "")
	col.AddIndex("idx_tb_analytics_uv_tid_day", false, "tool_id, day", "")
	return app.Save(col)
}

func ensureAnalyticsPropsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColAnalyticsProps); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColAnalyticsProps)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true},
		&core.TextField{Name: "day", Required: true, Max: 16},
		&core.TextField{Name: "event_name", Required: true, Max: 64},
		&core.TextField{Name: "props_hash", Required: true, Max: 64},
		&core.JSONField{Name: "props", MaxSize: 4096},
		&core.NumberField{Name: "count", OnlyInt: true},
	)
	col.AddIndex("idx_tb_analytics_props_uniq", true, "tool_slug, version, day, event_name, props_hash", "")
	col.AddIndex("idx_tb_analytics_props_lookup", false, "tool_slug, day, event_name", "")
	col.AddIndex("idx_tb_analytics_props_tid_uniq", false, "tool_id, version, day, event_name, props_hash", "")
	col.AddIndex("idx_tb_analytics_props_tid_lookup", false, "tool_id, day, event_name", "")
	return app.Save(col)
}

func ensureFeedbackCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColFeedback); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColFeedback)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true},
		&core.SelectField{Name: "kind", Values: []string{"bug", "idea", "praise", "other"}, MaxSelect: 1, Required: true},
		&core.NumberField{Name: "rating", OnlyInt: true},
		&core.TextField{Name: "content", Required: true, Max: 2000},
		&core.TextField{Name: "contact", Max: 160},
		&core.SelectField{Name: "status", Values: []string{"open", "resolved"}, MaxSelect: 1, Required: true},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_feedback_slug_ver", false, "tool_slug, version, created", "")
	col.AddIndex("idx_tb_feedback_slug_status", false, "tool_slug, status", "")
	col.AddIndex("idx_tb_feedback_tid_ver", false, "tool_id, version, created", "")
	col.AddIndex("idx_tb_feedback_tid_status", false, "tool_id, status", "")
	return app.Save(col)
}

func ensureUserProfilesCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColUserProfiles); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColUserProfiles)
	col.Fields.Add(
		&core.TextField{Name: "user_id", Required: true, Max: 80},
		&core.TextField{Name: "email", Max: 160},
		&core.TextField{Name: "name", Max: 120},
		&core.TextField{Name: "handle", Max: 64},
		&core.TextField{Name: "avatar_url", Max: 500},
		&core.SelectField{Name: "platform_role", Values: []string{"user", "admin"}, MaxSelect: 1},
		&core.BoolField{Name: "is_platform_admin"},
		&core.SelectField{Name: "status", Values: []string{"active", "suspended"}, MaxSelect: 1},
		&core.TextField{Name: "default_workspace_id", Max: 80},
		&core.TextField{Name: "invited_by_code", Max: 64},
		&core.TextField{Name: "terms_accepted_at", Max: 64},
		&core.TextField{Name: "terms_version", Max: 32},
		&core.NumberField{Name: "max_tools", OnlyInt: true},
		&core.NumberField{Name: "max_versions", OnlyInt: true},
		&core.BoolField{Name: "can_invite"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_user_profiles_user_id", true, "user_id", "")
	col.AddIndex("idx_tb_user_profiles_invited_by", false, "invited_by_code", "")
	col.AddIndex("idx_tb_user_profiles_email", false, "email", "")
	return app.Save(col)
}

func ensureInviteCodesCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColInviteCodes); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColInviteCodes)
	col.Fields.Add(
		&core.TextField{Name: "code", Required: true, Max: 64},
		&core.TextField{Name: "note", Max: 240},
		&core.NumberField{Name: "max_uses", OnlyInt: true},
		&core.NumberField{Name: "used_count", OnlyInt: true},
		&core.BoolField{Name: "enabled"},
		&core.TextField{Name: "expires_at", Max: 64},
		&core.TextField{Name: "created_by", Max: 80},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_invite_codes_code", true, "code", "")
	return app.Save(col)
}

func ensureSettingsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColSettings); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColSettings)
	col.Fields.Add(
		&core.TextField{Name: "key", Required: true, Max: 80},
		&core.JSONField{Name: "value", MaxSize: 65536},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_settings_key", true, "key", "")
	return app.Save(col)
}

func ensureBlobCollections(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColBlobPackages); err != nil {
		col := core.NewBaseCollection(ColBlobPackages)
		col.Fields.Add(
			&core.TextField{Name: "tool_id", Max: 80},
			&core.TextField{Name: "tool_slug", Max: 80},
			&core.TextField{Name: "package_id", Required: true, Max: 80},
			&core.TextField{Name: "owner_id", Required: true, Max: 80},
			&core.TextField{Name: "owner_name", Max: 120},
			&core.TextField{Name: "description", Max: 500},
			&core.TextField{Name: "latest_version", Max: 64},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		col.AddIndex("idx_tb_blob_pkg_uniq", true, "tool_slug, package_id", "")
		col.AddIndex("idx_tb_blob_pkg_tid_uniq", false, "tool_id, package_id", "")
		col.AddIndex("idx_tb_blob_pkg_owner", false, "owner_id", "")
		if err := app.Save(col); err != nil {
			return err
		}
	}

	if _, err := app.FindCollectionByNameOrId(ColBlobReleases); err != nil {
		col := core.NewBaseCollection(ColBlobReleases)
		col.Fields.Add(
			&core.TextField{Name: "tool_id", Max: 80},
			&core.TextField{Name: "tool_slug", Max: 80},
			&core.TextField{Name: "package_id", Required: true, Max: 80},
			&core.TextField{Name: "version", Required: true, Max: 64},
			&core.TextField{Name: "filename", Required: true, Max: 120},
			&core.TextField{Name: "sha256", Required: true, Max: 64},
			&core.NumberField{Name: "size", OnlyInt: true},
			&core.TextField{Name: "mime", Required: true, Max: 80},
			&core.TextField{Name: "changelog", Max: 1000},
			&core.TextField{Name: "owner_id", Required: true, Max: 80},
			&core.TextField{Name: "owner_name", Max: 120},
			&core.AutodateField{Name: "created", OnCreate: true},
		)
		col.AddIndex("idx_tb_blob_rel_uniq", true, "tool_slug, package_id, version", "")
		col.AddIndex("idx_tb_blob_rel_pkg", false, "tool_slug, package_id", "")
		col.AddIndex("idx_tb_blob_rel_tid_uniq", false, "tool_id, package_id, version", "")
		col.AddIndex("idx_tb_blob_rel_tid_pkg", false, "tool_id, package_id", "")
		if err := app.Save(col); err != nil {
			return err
		}
	}
	return nil
}

func ensureSlugRedirectsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColSlugRedirects); err == nil {
		return nil
	}
	col := core.NewBaseCollection(ColSlugRedirects)
	col.Fields.Add(
		&core.TextField{Name: "old_slug", Required: true, Max: 80},
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_slug_redirects_old_slug", true, "old_slug", "")
	col.AddIndex("idx_tb_slug_redirects_tool_id", false, "tool_id", "")
	return app.Save(col)
}

func ensureVisitorGrantsCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColVisitorGrants); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_visitor_grants_user_tool") == "" {
			existing.AddIndex("idx_tb_visitor_grants_user_tool", true, "user_id, tool_id", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_visitor_grants_tool_id") == "" {
			existing.AddIndex("idx_tb_visitor_grants_tool_id", false, "tool_id", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}
	col := core.NewBaseCollection(ColVisitorGrants)
	col.Fields.Add(
		&core.TextField{Name: "user_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.JSONField{Name: "scopes", MaxSize: 4096},
		&core.TextField{Name: "origin", Max: 255},
		&core.TextField{Name: "last_used_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_visitor_grants_user_tool", true, "user_id, tool_id", "")
	col.AddIndex("idx_tb_visitor_grants_tool_id", false, "tool_id", "")
	return app.Save(col)
}
