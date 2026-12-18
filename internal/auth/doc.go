// Package auth unifies ToolBay's four identity sources into a single normalized Actor model.
//
// # Identity Sources (Normalized to *auth.Actor)
//
//  1. PocketBase Superuser (`_superusers`):
//     Bootstrap/system administrator authenticated locally via PocketBase admin credentials.
//     Actor.ID is namespaced via FormatSuperuserID ("superuser:<recordID>").
//     Actor.IsSuperuser() == true, Actor.HasUserProfile() == false, Actor.IsAdmin == true,
//     and personal workspaces do not apply (defaults to the system "official" workspace).
//
//  2. Local Regular User (`users` + `tb_user_profiles`):
//     Registered via email/password when AuthPBURL is empty. Backed by a `tb_user_profiles`
//     row (`platform_role`: "user" | "admin", `status`: "active" | "suspended") and a personal workspace.
//     Actor.HasUserProfile() == true.
//
//  3. External AuthPB / OIDC / Feishu User (`tb_external_identities` + `tb_user_profiles`):
//     Authenticated either via an upstream Auth PocketBase (`TOOLBAY_AUTH_PB_URL`) or an OIDC / Feishu
//     provider (`tb_oidc_providers`). Mints a ToolBay Studio Session JWT (`tb_studio_session`) signed
//     by internal/token.Signer and shares the same `tb_user_profiles` + workspace model as local users.
//
//  4. Programmatic API / OAuth2 Bearer Token (`tb_...` in `tb_api_tokens`):
//     CLI, MCP, and CI/CD credential hashed with SHA-256 (`token.HashAPIToken`). Sets Actor.ViaToken = true
//     and optionally restricts capabilities via Actor.TokenScopes, Actor.AllowedSlugs, and Actor.WorkspaceID.
//     Always check Actor.HasScope(scope), Actor.AllowsSlug(slug), and Actor.AllowsWorkspace(wsID).
//
// # Seven Runtime Credential Types
//
// See docs/architecture-auth-and-routing.md for the complete lifecycle, domain-separation key tags,
// storage locations, and dual-port (:6080 Studio/API/MCP vs :6081 Sandbox) routing rules.
package auth
