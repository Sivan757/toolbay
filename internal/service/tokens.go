package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/token"
)

var validTokenScopes = map[string]struct{}{
	"deploy":         {},
	"read":           {},
	"data":           {},
	"data:read":      {},
	"data:write":     {},
	"analytics:read": {},
	"delete":         {},
	"*":              {},
}

// APITokenDTO represents a stored API token (never returns raw secret after creation).
type APITokenDTO struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	TokenPrefix  string   `json:"token_prefix"`
	OwnerID      string   `json:"owner_id,omitempty"`
	OwnerName    string   `json:"owner_name,omitempty"`
	OwnerEmail   string   `json:"owner_email,omitempty"`
	Scopes       []string `json:"scopes"`
	AllowedSlugs []string `json:"allowed_slugs"`
	WorkspaceID  string   `json:"workspace_id,omitempty"`
	LastUsedAt   string   `json:"last_used_at"`
	Created      string   `json:"created"`
}

// CreateAPITokenResult returns the newly minted token secret once.
type CreateAPITokenResult struct {
	Token    APITokenDTO `json:"token"`
	RawToken string      `json:"raw_token"`
}

// ListAPITokens lists API tokens owned by actor.
func (s *WorkspaceService) ListAPITokens(actor *auth.Actor) ([]APITokenDTO, error) {
	return s.ListAPITokensWithOptions(actor, false)
}

// ListAPITokensWithOptions lists API tokens visible to actor.
// By default it returns only tokens owned by actor (even for platform admins).
// When includeAll is true and actor is a platform admin, it returns tokens across all users.
func (s *WorkspaceService) ListAPITokensWithOptions(actor *auth.Actor, includeAll bool) ([]APITokenDTO, error) {
	if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
		return nil, ErrForbidden
	}
	var (
		records []*core.Record
		err     error
	)
	if includeAll && actor.IsAdmin {
		records, err = s.app.FindRecordsByFilter(schema.ColAPITokens, "", "-created", 200, 0)
	} else {
		records, err = s.app.FindRecordsByFilter(schema.ColAPITokens, "owner_id = {:uid}", "-created", 200, 0, dbx.Params{"uid": actor.ID})
	}
	if err != nil {
		return nil, err
	}
	ownerProfiles := s.loadUserProfileLabels(records)
	out := make([]APITokenDTO, 0, len(records))
	for _, r := range records {
		var scopes []string
		_ = r.UnmarshalJSONField("scopes", &scopes)
		if scopes == nil {
			scopes = []string{}
		}
		var allowedSlugs []string
		_ = r.UnmarshalJSONField("allowed_slugs", &allowedSlugs)
		if allowedSlugs == nil {
			allowedSlugs = []string{}
		}
		ownerID := strings.TrimSpace(r.GetString("owner_id"))
		ownerName := strings.TrimSpace(r.GetString("owner_name"))
		ownerEmail := strings.TrimSpace(r.GetString("owner_email"))
		if p, ok := ownerProfiles[ownerID]; ok {
			if p.name != "" {
				ownerName = p.name
			}
			if p.email != "" {
				ownerEmail = p.email
			}
		}
		out = append(out, APITokenDTO{
			ID:           r.Id,
			Name:         r.GetString("name"),
			TokenPrefix:  r.GetString("token_prefix"),
			OwnerID:      ownerID,
			OwnerName:    ownerName,
			OwnerEmail:   ownerEmail,
			Scopes:       scopes,
			AllowedSlugs: allowedSlugs,
			WorkspaceID:  strings.TrimSpace(r.GetString("workspace_id")),
			LastUsedAt:   r.GetString("last_used_at"),
			Created:      r.GetDateTime("created").String(),
		})
	}
	return out, nil
}

type userProfileLabel struct {
	name  string
	email string
}

func (s *WorkspaceService) loadUserProfileLabels(records []*core.Record) map[string]userProfileLabel {
	out := make(map[string]userProfileLabel)
	ids := make([]any, 0, len(records))
	seen := make(map[string]struct{}, len(records))
	for _, r := range records {
		uid := strings.TrimSpace(r.GetString("owner_id"))
		if uid == "" || strings.HasPrefix(uid, "superuser:") {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		ids = append(ids, uid)
	}
	if len(ids) == 0 {
		return out
	}
	profiles, err := s.app.FindRecordsByFilter(
		schema.ColUserProfiles,
		"user_id IN ("+strings.TrimSuffix(strings.Repeat("{:u},", len(ids)), ",")+")",
		"",
		len(ids),
		0,
		buildInParams("u", ids),
	)
	if err != nil {
		// Fallback gracefully with individual lookup on environments where placeholder repeat differs.
		for _, idAny := range ids {
			uid, _ := idAny.(string)
			if prof, pErr := s.app.FindFirstRecordByFilter(schema.ColUserProfiles, "user_id = {:uid}", dbx.Params{"uid": uid}); pErr == nil && prof != nil {
				out[uid] = userProfileLabel{
					name:  strings.TrimSpace(prof.GetString("name")),
					email: strings.TrimSpace(prof.GetString("email")),
				}
			}
		}
		return out
	}
	for _, prof := range profiles {
		uid := strings.TrimSpace(prof.GetString("user_id"))
		if uid == "" {
			continue
		}
		out[uid] = userProfileLabel{
			name:  strings.TrimSpace(prof.GetString("name")),
			email: strings.TrimSpace(prof.GetString("email")),
		}
	}
	return out
}

func buildInParams(prefix string, values []any) dbx.Params {
	params := dbx.Params{}
	for i, v := range values {
		params[fmt.Sprintf("%s%d", prefix, i)] = v
	}
	return params
}

// CreateAPIToken generates and persists a hashed API token bound to actor.
func (s *WorkspaceService) CreateAPIToken(name string, scopes []string, actor *auth.Actor) (*CreateAPITokenResult, error) {
	return s.CreateAPITokenWithOptions(name, scopes, nil, actor)
}

// CreateAPITokenWithOptions generates and persists a hashed API token with optional scope and slug restrictions.
func (s *WorkspaceService) CreateAPITokenWithOptions(name string, scopes, allowedSlugs []string, actor *auth.Actor) (*CreateAPITokenResult, error) {
	return s.CreateAPITokenWithWorkspace(name, scopes, allowedSlugs, "", actor)
}

// CreateAPITokenWithWorkspace generates and persists a hashed API token with optional scope, slug, and workspace restrictions.
func (s *WorkspaceService) CreateAPITokenWithWorkspace(name string, scopes, allowedSlugs []string, workspaceRef string, actor *auth.Actor) (*CreateAPITokenResult, error) {
	if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
		return nil, ErrForbidden
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: token name is required", ErrValidation)
	}

	resolvedWorkspaceID := ""
	if wsRef := strings.TrimSpace(workspaceRef); wsRef != "" {
		ws, err := s.FindWorkspaceRecord(wsRef)
		if err != nil {
			return nil, err
		}
		if !s.CanViewWorkspace(actor, ws.Id) {
			return nil, ErrForbidden
		}
		resolvedWorkspaceID = ws.Id
	}

	normSlugs := []string{}
	allowedToolIDs := []string{}
	seenSlugs := make(map[string]struct{})
	for _, rawSlug := range allowedSlugs {
		sTrim := strings.TrimSpace(rawSlug)
		if sTrim == "" {
			continue
		}
		norm, err := NormalizeSlug(sTrim)
		if err != nil {
			return nil, err
		}
		if _, exists := seenSlugs[norm]; exists {
			continue
		}
		toolRec, err := s.svc.RequireManage(norm, actor)
		if err != nil {
			return nil, err
		}
		if resolvedWorkspaceID != "" && strings.TrimSpace(toolRec.GetString("workspace_id")) != resolvedWorkspaceID {
			return nil, fmt.Errorf("%w: 应用 %s 不属于所选工作空间", ErrForbidden, norm)
		}
		seenSlugs[norm] = struct{}{}
		normSlugs = append(normSlugs, norm)
		allowedToolIDs = append(allowedToolIDs, toolRec.Id)
	}

	normScopes, err := normalizeTokenScopes(scopes, len(normSlugs) > 0)
	if err != nil {
		return nil, err
	}

	raw, prefix, hash, err := token.GenerateAPIToken()
	if err != nil {
		return nil, err
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColAPITokens)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("name", trimmed)
	rec.Set("token_hash", hash)
	rec.Set("token_prefix", prefix)
	rec.Set("owner_id", actor.ID)
	rec.Set("owner_email", actor.Email)
	rec.Set("owner_name", actor.Name)
	rec.Set("owner_role", actor.Role)
	rec.Set("scopes", normScopes)
	rec.Set("allowed_slugs", normSlugs)
	rec.Set("allowed_tool_ids", allowedToolIDs)
	rec.Set("workspace_id", resolvedWorkspaceID)
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}

	return &CreateAPITokenResult{
		RawToken: raw,
		Token: APITokenDTO{
			ID:           rec.Id,
			Name:         rec.GetString("name"),
			TokenPrefix:  rec.GetString("token_prefix"),
			OwnerID:      actor.ID,
			OwnerName:    actor.Name,
			Scopes:       normScopes,
			AllowedSlugs: normSlugs,
			WorkspaceID:  resolvedWorkspaceID,
			LastUsedAt:   "",
			Created:      rec.GetDateTime("created").String(),
		},
	}, nil
}

func normalizeTokenScopes(rawScopes []string, isSlugScoped bool) ([]string, error) {
	out := make([]string, 0, len(rawScopes))
	seen := make(map[string]struct{}, len(rawScopes))
	for _, raw := range rawScopes {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" {
			continue
		}
		if _, ok := validTokenScopes[s]; !ok {
			return nil, fmt.Errorf("%w: unknown token scope %q (supported: deploy, read, data, data:read, data:write, analytics:read, delete, *)", ErrValidation, raw)
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	if len(out) == 0 {
		if isSlugScoped {
			return []string{"deploy", "read", "data:read", "data:write", "analytics:read"}, nil
		}
		return []string{"deploy", "read", "data", "delete"}, nil
	}
	return out, nil
}

// DeleteAPIToken revokes an API token if actor owns it or is admin.
func (s *WorkspaceService) DeleteAPIToken(id string, actor *auth.Actor) error {
	if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
		return ErrForbidden
	}
	rec, err := s.app.FindRecordById(schema.ColAPITokens, id)
	if err != nil {
		return err
	}
	if !actor.IsAdmin && rec.GetString("owner_id") != actor.ID {
		return ErrForbidden
	}
	return s.app.Delete(rec)
}

// ValidateAPIToken verifies a `tb_...` bearer token, updates last_used_at, and returns its owner Actor.
func (s *WorkspaceService) ValidateAPIToken(raw string) (*auth.Actor, error) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "tb_") {
		return nil, fmt.Errorf("%w: invalid token prefix", ErrUnauthorized)
	}
	hash := token.HashAPIToken(trimmed)
	rec, err := s.app.FindFirstRecordByFilter(schema.ColAPITokens, "token_hash = {:hash}", dbx.Params{"hash": hash})
	if err != nil {
		return nil, err
	}
	s.TouchTokenLastUsed(rec)

	var scopes []string
	_ = rec.UnmarshalJSONField("scopes", &scopes)
	if scopes == nil {
		scopes = []string{}
	}
	var allowedSlugs []string
	_ = rec.UnmarshalJSONField("allowed_slugs", &allowedSlugs)
	if allowedSlugs == nil {
		allowedSlugs = []string{}
	}
	var allowedToolIDs []string
	_ = rec.UnmarshalJSONField("allowed_tool_ids", &allowedToolIDs)
	if len(allowedToolIDs) > 0 {
		resolved := make([]string, 0, len(allowedToolIDs))
		seen := make(map[string]struct{}, len(allowedToolIDs))
		for _, tid := range allowedToolIDs {
			if toolRec, tErr := s.app.FindRecordById(schema.ColTools, strings.TrimSpace(tid)); tErr == nil && toolRec != nil {
				if curSlug := strings.ToLower(strings.TrimSpace(toolRec.GetString("slug"))); curSlug != "" {
					if _, dup := seen[curSlug]; !dup {
						seen[curSlug] = struct{}{}
						resolved = append(resolved, curSlug)
					}
				}
			}
		}
		if len(resolved) > 0 {
			allowedSlugs = resolved
		}
	}

	ownerID := rec.GetString("owner_id")
	ownerEmail := rec.GetString("owner_email")
	ownerName := rec.GetString("owner_name")
	ownerHandle := ""
	ownerAvatar := ""
	ownerRole := rec.GetString("owner_role")
	if ownerID == "" {
		// Legacy bootstrap tokens without owner_id default to admin.
		ownerRole = "admin"
	} else {
		if prof, pErr := s.app.FindFirstRecordByFilter(schema.ColUserProfiles, "user_id = {:uid}", dbx.Params{"uid": ownerID}); pErr == nil && prof != nil {
			if strings.EqualFold(strings.TrimSpace(prof.GetString("status")), "suspended") {
				return nil, fmt.Errorf("%w: account suspended", ErrUnauthorized)
			}
			if v := strings.TrimSpace(prof.GetString("email")); v != "" {
				ownerEmail = v
			}
			if v := strings.TrimSpace(prof.GetString("name")); v != "" {
				ownerName = v
			}
			ownerHandle = strings.TrimSpace(prof.GetString("handle"))
			ownerAvatar = strings.TrimSpace(prof.GetString("avatar_url"))
			if prof.GetBool("is_platform_admin") || strings.EqualFold(strings.TrimSpace(prof.GetString("platform_role")), "admin") {
				ownerRole = "admin"
			} else if pr := strings.ToLower(strings.TrimSpace(prof.GetString("platform_role"))); pr != "" {
				ownerRole = pr
			}
		}
	}
	isAdmin := ownerRole == "admin"
	return &auth.Actor{
		ID:           ownerID,
		Email:        ownerEmail,
		Name:         ownerName,
		Handle:       ownerHandle,
		Avatar:       ownerAvatar,
		Role:         ownerRole,
		IsAdmin:      isAdmin,
		ViaToken:     true,
		TokenName:    strings.TrimSpace(rec.GetString("name")),
		TokenScopes:  scopes,
		AllowedSlugs: allowedSlugs,
		WorkspaceID:  strings.TrimSpace(rec.GetString("workspace_id")),
	}, nil
}

// TouchTokenLastUsed updates last_used_at timestamp on an API token record.
func (s *WorkspaceService) TouchTokenLastUsed(rec *core.Record) {
	rec.Set("last_used_at", time.Now().UTC().Format(time.RFC3339))
	_ = s.app.Save(rec)
}
