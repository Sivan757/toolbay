package schema

import (
	"github.com/pocketbase/pocketbase/core"
)

const (
	ColWorkspaces         = "tb_workspaces"
	ColWorkspaceMembers   = "tb_workspace_members"
	ColOIDCProviders      = "tb_oidc_providers"
	ColExternalIdentities = "tb_external_identities"
)

// EnsureAuthWorkspaceSchema idempotently creates the Workspace, Membership, OIDC Provider,
// and External Identity collections defined by ADR-0002 §5.1.
func EnsureAuthWorkspaceSchema(app core.App) error {
	if err := ensureWorkspacesCollection(app); err != nil {
		return err
	}
	if err := ensureWorkspaceMembersCollection(app); err != nil {
		return err
	}
	if err := ensureOIDCProvidersCollection(app); err != nil {
		return err
	}
	if err := ensureExternalIdentitiesCollection(app); err != nil {
		return err
	}
	return nil
}

func ensureWorkspacesCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColWorkspaces); err == nil {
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

	col := core.NewBaseCollection(ColWorkspaces)
	col.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Min: 2, Max: 64, Pattern: `^[a-z0-9][a-z0-9-]*$`},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.TextField{Name: "description", Max: 500},
		&core.SelectField{Name: "kind", Values: []string{"personal", "team"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "owner_user_id", Max: 80},
		&core.BoolField{Name: "is_system"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_workspaces_slug", true, "slug", "")
	col.AddIndex("idx_tb_workspaces_owner", false, "owner_user_id", "")
	return app.Save(col)
}

func ensureWorkspaceMembersCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColWorkspaceMembers); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_ws_members_uniq") == "" {
			existing.AddIndex("idx_tb_ws_members_uniq", true, "workspace_id, user_id", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_ws_members_user") == "" {
			existing.AddIndex("idx_tb_ws_members_user", false, "user_id", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColWorkspaceMembers)
	col.Fields.Add(
		&core.TextField{Name: "workspace_id", Required: true, Max: 80},
		&core.TextField{Name: "user_id", Required: true, Max: 80},
		&core.SelectField{Name: "role", Values: []string{"owner", "admin", "developer", "viewer"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "invited_by", Max: 80},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_ws_members_uniq", true, "workspace_id, user_id", "")
	col.AddIndex("idx_tb_ws_members_user", false, "user_id", "")
	return app.Save(col)
}

func ensureOIDCProvidersCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColOIDCProviders); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_oidc_providers_slug") == "" {
			existing.AddIndex("idx_tb_oidc_providers_slug", true, "slug", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColOIDCProviders)
	col.Fields.Add(
		&core.TextField{Name: "slug", Required: true, Min: 2, Max: 48, Pattern: `^[a-z0-9][a-z0-9-]*$`},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 120},
		&core.SelectField{Name: "provider_type", Values: []string{"oidc", "feishu"}, MaxSelect: 1, Required: true},
		&core.BoolField{Name: "enabled"},
		&core.TextField{Name: "issuer_url", Max: 500},
		&core.TextField{Name: "client_id", Required: true, Max: 200},
		&core.TextField{Name: "client_secret_enc", Max: 2048},
		&core.TextField{Name: "scopes", Max: 500},
		&core.TextField{Name: "auth_url", Max: 500},
		&core.TextField{Name: "token_url", Max: 500},
		&core.TextField{Name: "userinfo_url", Max: 500},
		&core.TextField{Name: "jwks_url", Max: 500},
		&core.BoolField{Name: "auto_register"},
		&core.BoolField{Name: "auto_link_email"},
		&core.JSONField{Name: "admin_emails", MaxSize: 16 * 1024},
		&core.JSONField{Name: "admin_roles", MaxSize: 8 * 1024},
		&core.TextField{Name: "icon", Max: 64},
		&core.NumberField{Name: "display_order", OnlyInt: true},
		&core.SelectField{Name: "source", Values: []string{"db", "env"}, MaxSelect: 1},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_oidc_providers_slug", true, "slug", "")
	return app.Save(col)
}

func ensureExternalIdentitiesCollection(app core.App) error {
	if existing, err := app.FindCollectionByNameOrId(ColExternalIdentities); err == nil {
		changed := false
		if existing.GetIndex("idx_tb_ext_id_provider_sub") == "" {
			existing.AddIndex("idx_tb_ext_id_provider_sub", true, "provider_id, subject", "")
			changed = true
		}
		if existing.GetIndex("idx_tb_ext_id_user") == "" {
			existing.AddIndex("idx_tb_ext_id_user", false, "user_id", "")
			changed = true
		}
		if changed {
			return app.Save(existing)
		}
		return nil
	}

	col := core.NewBaseCollection(ColExternalIdentities)
	col.Fields.Add(
		&core.TextField{Name: "provider_id", Required: true, Max: 80},
		&core.TextField{Name: "provider_slug", Required: true, Max: 48},
		&core.TextField{Name: "subject", Required: true, Max: 255},
		&core.TextField{Name: "user_id", Required: true, Max: 80},
		&core.TextField{Name: "email", Max: 160},
		&core.TextField{Name: "name", Max: 120},
		&core.TextField{Name: "avatar_url", Max: 500},
		&core.JSONField{Name: "raw_profile", MaxSize: 16 * 1024},
		&core.TextField{Name: "last_login_at", Max: 64},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	col.AddIndex("idx_tb_ext_id_provider_sub", true, "provider_id, subject", "")
	col.AddIndex("idx_tb_ext_id_user", false, "user_id", "")
	return app.Save(col)
}
