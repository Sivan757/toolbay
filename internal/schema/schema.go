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
	ColWebhooks          = "tb_webhooks"
	ColWebhookDeliveries = "tb_webhook_deliveries"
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
	if err := ensureWebhooksCollection(app); err != nil {
		return err
	}
	if err := ensureWebhookDeliveriesCollection(app); err != nil {
		return err
	}
	if err := EnsureAuthWorkspaceSchema(app); err != nil {
		return err
	}
	if err := EnsureNotificationSchema(app); err != nil {
		return err
	}
	if cfg.AuthPBURL == "" {
		if err := ensureLocalUsersRegistration(app); err != nil {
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

func ensureToolsCollection(app core.App) (*core.Collection, error) {
	if existing, err := app.FindCollectionByNameOrId(ColTools); err == nil {
		changed := false
		ownerAdded := false
		if existing.Fields.GetByName("owner_id") == nil {
			existing.Fields.Add(&core.TextField{Name: "owner_id", Max: 80})
			changed = true
			ownerAdded = true
		}
		if existing.Fields.GetByName("owner_name") == nil {
			existing.Fields.Add(&core.TextField{Name: "owner_name", Max: 120})
			changed = true
		}
		if existing.Fields.GetByName("owner_email") == nil {
			existing.Fields.Add(&core.TextField{Name: "owner_email", Max: 160})
			changed = true
		}
		if existing.Fields.GetByName("access_code_hash") == nil {
			existing.Fields.Add(&core.TextField{Name: "access_code_hash", Max: 128})
			changed = true
		}
		if existing.Fields.GetByName("pinned") == nil {
			existing.Fields.Add(&core.BoolField{Name: "pinned"})
			changed = true
		}
		if existing.Fields.GetByName("lifecycle_status") == nil {
			existing.Fields.Add(&core.SelectField{Name: "lifecycle_status", Values: []string{"active", "archived", "sunsetting", "offline"}, MaxSelect: 1})
			changed = true
		}
		if existing.Fields.GetByName("sunset_at") == nil {
			existing.Fields.Add(&core.TextField{Name: "sunset_at", Max: 64})
			changed = true
		}
		if existing.Fields.GetByName("sunset_notice") == nil {
			existing.Fields.Add(&core.TextField{Name: "sunset_notice", Max: 500})
			changed = true
		}
		if existing.Fields.GetByName("redirect_url") == nil {
			existing.Fields.Add(&core.TextField{Name: "redirect_url", Max: 500})
			changed = true
		}
		if existing.Fields.GetByName("allow_remix") == nil {
			existing.Fields.Add(&core.BoolField{Name: "allow_remix"})
			changed = true
		}
		if existing.Fields.GetByName("seo_noindex") == nil {
			existing.Fields.Add(&core.BoolField{Name: "seo_noindex"})
			changed = true
		}
		if existing.Fields.GetByName("table_acl") == nil {
			existing.Fields.Add(&core.JSONField{Name: "table_acl", MaxSize: 65536})
			changed = true
		}
		if existing.Fields.GetByName("kv_readonly") == nil {
			existing.Fields.Add(&core.BoolField{Name: "kv_readonly"})
			changed = true
		}
		if existing.Fields.GetByName("og_image_hash") == nil {
			existing.Fields.Add(&core.TextField{Name: "og_image_hash", Max: 128})
			changed = true
		}
		if existing.Fields.GetByName("og_image_mime") == nil {
			existing.Fields.Add(&core.TextField{Name: "og_image_mime", Max: 64})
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
		if existing.Fields.GetByName("proxy_allow") == nil {
			existing.Fields.Add(&core.JSONField{Name: "proxy_allow", MaxSize: 8192})
			changed = true
		}
		if existing.Fields.GetByName("api_spec") == nil {
			existing.Fields.Add(&core.TextField{Name: "api_spec", Max: 131072})
			changed = true
		}
		if existing.Fields.GetByName("workspace_id") == nil {
			existing.Fields.Add(&core.TextField{Name: "workspace_id", Max: 80})
			changed = true
		}
		if ownerAdded {
			existing.AddIndex("idx_tb_tools_owner", false, "owner_id", "")
		}
		if existing.GetIndex("idx_tb_tools_workspace") == "" {
			existing.AddIndex("idx_tb_tools_workspace", false, "workspace_id", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_tools_vis_pin_upd") == "" {
			existing.AddIndex("idx_tb_tools_vis_pin_upd", false, "visibility, pinned, updated", "")
			changed = true
		}
		if changed {
			if err := app.Save(existing); err != nil {
				return nil, err
			}
		}
		return existing, nil
	}

	col := core.NewBaseCollection(ColTools)
	col.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Min: 2, Max: 80, Pattern: `^[a-z0-9][a-z0-9-]*$`},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 1000},
		&core.TextField{Name: "category", Max: 60},
		&core.TextField{Name: "owner_id", Max: 80},
		&core.TextField{Name: "owner_name", Max: 120},
		&core.TextField{Name: "owner_email", Max: 160},
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "access_code_hash", Max: 128},
		&core.NumberField{Name: "active_version", OnlyInt: true},
		&core.NumberField{Name: "latest_version", OnlyInt: true},
		&core.SelectField{Name: "visibility", Values: []string{"public", "private"}, MaxSelect: 1, Required: true},
		&core.BoolField{Name: "strict_csp"},
		&core.BoolField{Name: "allow_external_cdn"},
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
	if existing, err := app.FindCollectionByNameOrId(ColVersions); err == nil {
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
		&core.SelectField{Name: "source_type", Values: []string{"html", "zip", "mcp", "seed", "remix"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "bundle_hash", Required: true, Max: 128},
		&core.NumberField{Name: "file_count", OnlyInt: true},
		&core.NumberField{Name: "total_bytes", OnlyInt: true},
		&core.JSONField{Name: "manifest", MaxSize: 5 * 1024 * 1024},
		&core.JSONField{Name: "external_urls", MaxSize: 1024 * 1024},
		&core.JSONField{Name: "security_warnings", MaxSize: 256 * 1024},
		&core.TextField{Name: "thumbnail_hash", Max: 128},
		&core.TextField{Name: "thumbnail_mime", Max: 64},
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
	if existing, err := app.FindCollectionByNameOrId(ColAPITokens); err == nil {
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
		&core.TextField{Name: "workspace_id", Max: 80},
		&core.TextField{Name: "last_used_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_api_tokens_hash", true, "token_hash", "")
	col.AddIndex("idx_tb_api_tokens_owner", false, "owner_id", "")
	return app.Save(col)
}

func ensureAnalyticsDailyCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColAnalyticsDaily); err == nil {
		if existing.GetIndex("idx_tb_analytics_daily_slug_day") == "" {
			existing.AddIndex("idx_tb_analytics_daily_slug_day", false, "tool_slug, day", "")
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColAnalyticsDaily)
	col.Fields.Add(
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true},
		&core.TextField{Name: "day", Required: true, Max: 16},
		&core.TextField{Name: "event_name", Required: true, Max: 64},
		&core.NumberField{Name: "count", OnlyInt: true},
	)
	col.AddIndex("idx_tb_analytics_daily_key", true, "tool_slug, version, day, event_name", "")
	col.AddIndex("idx_tb_analytics_daily_slug_day", false, "tool_slug, day", "")
	return app.Save(col)
}

func ensureAnalyticsVisitorsCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColAnalyticsVisitors); err == nil {
		if existing.GetIndex("idx_tb_analytics_uv_slug_day") == "" {
			existing.AddIndex("idx_tb_analytics_uv_slug_day", false, "tool_slug, day", "")
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColAnalyticsVisitors)
	col.Fields.Add(
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true},
		&core.TextField{Name: "day", Required: true, Max: 16},
		&core.TextField{Name: "visitor_hash", Required: true, Max: 64},
	)
	col.AddIndex("idx_tb_analytics_uv_key", true, "tool_slug, version, day, visitor_hash", "")
	col.AddIndex("idx_tb_analytics_uv_slug_day", false, "tool_slug, day", "")
	return app.Save(col)
}

func ensureAnalyticsPropsCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColAnalyticsProps); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColAnalyticsProps)
	col.Fields.Add(
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
		&core.NumberField{Name: "version", OnlyInt: true},
		&core.TextField{Name: "day", Required: true, Max: 16},
		&core.TextField{Name: "event_name", Required: true, Max: 64},
		&core.TextField{Name: "props_hash", Required: true, Max: 64},
		&core.JSONField{Name: "props", MaxSize: 4096},
		&core.NumberField{Name: "count", OnlyInt: true},
	)
	col.AddIndex("idx_tb_analytics_props_uniq", true, "tool_slug, version, day, event_name, props_hash", "")
	col.AddIndex("idx_tb_analytics_props_lookup", false, "tool_slug, day, event_name", "")
	return app.Save(col)
}

func ensureFeedbackCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColFeedback); err == nil {
		if existing.GetIndex("idx_tb_feedback_slug_status") == "" {
			existing.AddIndex("idx_tb_feedback_slug_status", false, "tool_slug, status", "")
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColFeedback)
	col.Fields.Add(
		&core.TextField{Name: "tool_slug", Required: true, Max: 80},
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
	return app.Save(col)
}

func ensureUserProfilesCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColUserProfiles); err == nil {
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

	col := core.NewBaseCollection(ColUserProfiles)
	col.Fields.Add(
		&core.TextField{Name: "user_id", Required: true, Max: 80},
		&core.TextField{Name: "email", Max: 160},
		&core.TextField{Name: "name", Max: 120},
		&core.TextField{Name: "handle", Max: 64},
		&core.TextField{Name: "avatar_url", Max: 500},
		&core.SelectField{Name: "platform_role", Values: []string{"user", "admin"}, MaxSelect: 1},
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
			&core.TextField{Name: "tool_slug", Required: true, Max: 80},
			&core.TextField{Name: "package_id", Required: true, Max: 80},
			&core.TextField{Name: "owner_id", Required: true, Max: 80},
			&core.TextField{Name: "owner_name", Max: 120},
			&core.TextField{Name: "description", Max: 500},
			&core.TextField{Name: "latest_version", Max: 64},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		col.AddIndex("idx_tb_blob_pkg_uniq", true, "tool_slug, package_id", "")
		col.AddIndex("idx_tb_blob_pkg_owner", false, "owner_id", "")
		if err := app.Save(col); err != nil {
			return err
		}
	}

	if _, err := app.FindCollectionByNameOrId(ColBlobReleases); err != nil {
		col := core.NewBaseCollection(ColBlobReleases)
		col.Fields.Add(
			&core.TextField{Name: "tool_slug", Required: true, Max: 80},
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
		if err := app.Save(col); err != nil {
			return err
		}
	}
	return nil
}

func ensureWebhooksCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColWebhooks); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColWebhooks)
	col.Fields.Add(
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_slug", Max: 80},
		&core.TextField{Name: "url", Required: true, Max: 1000},
		&core.TextField{Name: "secret", Required: true, Max: 128},
		&core.JSONField{Name: "events", MaxSize: 8192},
		&core.BoolField{Name: "enabled"},
		&core.TextField{Name: "description", Max: 500},
		&core.TextField{Name: "created_by", Max: 120},
		&core.NumberField{Name: "last_status", OnlyInt: true},
		&core.TextField{Name: "last_error", Max: 1000},
		&core.TextField{Name: "last_delivered_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_webhooks_tool_id", false, "tool_id", "")
	return app.Save(col)
}

func ensureWebhookDeliveriesCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId(ColWebhookDeliveries); err == nil {
		return nil
	}

	col := core.NewBaseCollection(ColWebhookDeliveries)
	col.Fields.Add(
		&core.TextField{Name: "webhook_id", Required: true, Max: 80},
		&core.TextField{Name: "tool_id", Required: true, Max: 80},
		&core.TextField{Name: "event", Required: true, Max: 80},
		&core.TextField{Name: "delivery_id", Required: true, Max: 80},
		&core.TextField{Name: "url", Required: true, Max: 1000},
		&core.NumberField{Name: "status_code", OnlyInt: true},
		&core.NumberField{Name: "duration_ms", OnlyInt: true},
		&core.BoolField{Name: "success"},
		&core.TextField{Name: "error", Max: 1000},
		&core.TextField{Name: "request_excerpt", Max: 4096},
		&core.TextField{Name: "response_excerpt", Max: 4096},
		&core.AutodateField{Name: "created", OnCreate: true},
	)
	col.AddIndex("idx_tb_webhook_deliv_tool_created", false, "tool_id, created", "")
	col.AddIndex("idx_tb_webhook_deliv_webhook_id", false, "webhook_id", "")
	return app.Save(col)
}
