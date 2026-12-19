// Package auth unifies ToolBay v2.0's platform identity under a single `users` + `tb_user_profiles` principal model.
//
// # Identity Sources (Normalized to *auth.Actor)
//
//  1. Local Platform User (`users` + `tb_user_profiles`):
//     Standard email/password user (including bootstrapped platform admins with `is_platform_admin=true`).
//     PocketBase `_superusers` is reserved solely for low-level DB maintenance (`/_/`) and cannot authenticate on Studio.
//
//  2. External AuthPB / OIDC / Feishu User (`tb_external_identities` + `tb_user_profiles`):
//     Authenticated via upstream AuthPB or OIDC/Feishu providers. Mints a ToolBay Studio Session JWT.
//
//  3. Programmatic API / OAuth2 Bearer Token (`tb_...` in `tb_api_tokens`):
//     CLI, MCP, and CI/CD credential hashed with SHA-256. Sets Actor.ViaToken = true and constrains
//     capabilities via Actor.TokenScopes, Actor.AllowedSlugs, and Actor.WorkspaceID.
//
// # Seven Runtime Credential Types
//
// See docs/architecture-auth-and-routing.md for the complete lifecycle, domain-separation key tags,
// storage locations, and dual-port (:6080 Studio/API/MCP vs :6081 Sandbox) routing rules.
package auth
