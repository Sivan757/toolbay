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
	"publish":        {},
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

// ListAPITokens lists API tokens visible to actor (admins see all, users see their own).
func (s *WorkspaceService) ListAPITokens(actor *auth.Actor) ([]APITokenDTO, error) {
	if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
		return nil, ErrForbidden
	}
	var (
		records []*core.Record
		err     error
	)
	if actor.IsAdmin {
		records, err = s.app.FindRecordsByFilter(schema.ColAPITokens, "", "-created", 200, 0)
	} else {
		records, err = s.app.FindRecordsByFilter(schema.ColAPITokens, "owner_id = {:uid}", "-created", 200, 0, dbx.Params{"uid": actor.ID})
	}
	if err != nil {
		return nil, err
	}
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
		out = append(out, APITokenDTO{
			ID:           r.Id,
			Name:         r.GetString("name"),
			TokenPrefix:  r.GetString("token_prefix"),
			OwnerID:      r.GetString("owner_id"),
			OwnerName:    r.GetString("owner_name"),
			Scopes:       scopes,
			AllowedSlugs: allowedSlugs,
			WorkspaceID:  strings.TrimSpace(r.GetString("workspace_id")),
			LastUsedAt:   r.GetString("last_used_at"),
			Created:      r.GetDateTime("created").String(),
		})
	}
	return out, nil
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
			return nil, fmt.Errorf("%w: unknown token scope %q (supported: deploy, publish, read, data, data:read, data:write, analytics:read, delete, *)", ErrValidation, raw)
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
		return []string{"publish", "read", "data"}, nil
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
