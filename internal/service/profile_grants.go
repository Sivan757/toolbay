package service

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	// VisitorScopeID grants the micro-app access to the visitor's platform user ID.
	VisitorScopeID = "id"
	// VisitorScopeProfile grants the micro-app access to the visitor's nickname, handle, and avatar.
	VisitorScopeProfile = "profile"

	maxSelfNameRunes   = 40
	maxAvatarURLLength = 500
)

var selfHandleRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)

// SelfProfileUpdateInput describes editable fields on the authenticated user's profile.
// Nil pointer fields leave the stored value unchanged; empty strings clear optional fields.
type SelfProfileUpdateInput struct {
	Name      *string `json:"name"`
	Handle    *string `json:"handle"`
	AvatarURL *string `json:"avatar_url"`
}

// VisitorGrantRecord represents a persisted sandbox visitor authorization grant.
type VisitorGrantRecord struct {
	ID         string
	UserID     string
	ToolID     string
	ToolSlug   string
	Scopes     []string
	Origin     string
	LastUsedAt string
	Created    string
}

// VisitorGrantDTO represents one authorized micro-app item returned to the user.
type VisitorGrantDTO struct {
	Slug               string   `json:"slug"`
	ToolID             string   `json:"tool_id"`
	ToolName           string   `json:"tool_name"`
	HasCustomThumbnail bool     `json:"has_custom_thumbnail"`
	ThumbnailTag       string   `json:"thumbnail_tag,omitempty"`
	Scopes             []string `json:"scopes"`
	Origin             string   `json:"origin"`
	LastUsedAt         string   `json:"last_used_at"`
	Created            string   `json:"created"`
}

// NormalizeVisitorScopes validates and normalizes sandbox visitor consent scopes.
// Empty input defaults to ["id", "profile"]. The "id" scope is always included.
func NormalizeVisitorScopes(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{VisitorScopeID, VisitorScopeProfile}, nil
	}
	hasProfile := false
	for _, item := range raw {
		norm := strings.ToLower(strings.TrimSpace(item))
		switch norm {
		case VisitorScopeID:
		case VisitorScopeProfile:
			hasProfile = true
		default:
			return nil, fmt.Errorf("%w: 不支持的授权范围: %s", ErrValidation, strings.TrimSpace(item))
		}
	}
	if hasProfile {
		return []string{VisitorScopeID, VisitorScopeProfile}, nil
	}
	return []string{VisitorScopeID}, nil
}

// VisitorScopesHas reports whether scopes contains target.
func VisitorScopesHas(scopes []string, target string) bool {
	want := strings.ToLower(strings.TrimSpace(target))
	for _, sc := range scopes {
		if strings.ToLower(strings.TrimSpace(sc)) == want {
			return true
		}
	}
	return false
}

// VisitorScopesCover reports whether granted includes every scope in requested.
func VisitorScopesCover(granted, requested []string) bool {
	if len(requested) == 0 {
		return true
	}
	have := make(map[string]struct{}, len(granted))
	for _, sc := range granted {
		norm := strings.ToLower(strings.TrimSpace(sc))
		if norm != "" {
			have[norm] = struct{}{}
		}
	}
	for _, req := range requested {
		norm := strings.ToLower(strings.TrimSpace(req))
		if _, ok := have[norm]; !ok {
			return false
		}
	}
	return true
}

// ToolThumbnailMeta returns whether the tool has a custom thumbnail and its short cache-bust tag.
func ToolThumbnailMeta(rec *core.Record) (bool, string) {
	if rec == nil {
		return false, ""
	}
	thumbHash := strings.TrimSpace(rec.GetString("thumbnail_hash"))
	if thumbHash == "" {
		return false, ""
	}
	if len(thumbHash) > 8 {
		return true, thumbHash[:8]
	}
	return true, thumbHash
}

// UpdateSelfProfile updates tb_user_profiles.{name,handle,avatar_url} for actor with strict validation.
func (s *IdentityQuotaService) UpdateSelfProfile(actor *auth.Actor, in SelfProfileUpdateInput) (*auth.Actor, error) {
	if actor == nil || strings.TrimSpace(actor.ID) == "" {
		return nil, ErrUnauthorized
	}
	uid := strings.TrimSpace(actor.ID)

	// Read existing profile directly so nil fields in a partial PATCH are never clobbered
	// by stale actor metadata that EnsureUserProfile would otherwise sync back.
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColUserProfiles,
		"user_id = {:uid}",
		dbx.Params{"uid": uid},
	)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		rec, err = s.EnsureUserProfile(actor, "")
		if err != nil {
			return nil, err
		}
	}
	if rec == nil {
		return nil, ErrNotFound
	}

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: 昵称不能为空", ErrValidation)
		}
		if utf8.RuneCountInString(name) > maxSelfNameRunes {
			return nil, fmt.Errorf("%w: 昵称长度不能超过 %d 个字符", ErrValidation, maxSelfNameRunes)
		}
		rec.Set("name", name)
	}

	if in.Handle != nil {
		handle := strings.ToLower(strings.TrimSpace(*in.Handle))
		if handle != "" {
			if !selfHandleRegex.MatchString(handle) {
				return nil, fmt.Errorf("%w: 用户标识仅支持 2-32 位小写字母、数字、下划线或连字符，且须以字母或数字开头", ErrValidation)
			}
			var conflict struct {
				UserID string `db:"user_id"`
			}
			qErr := s.app.DB().NewQuery(
				"SELECT user_id FROM " + schema.ColUserProfiles + " WHERE LOWER(handle) = {:h} AND user_id != {:uid} LIMIT 1",
			).Bind(dbx.Params{"h": handle, "uid": uid}).One(&conflict)
			if qErr == nil && strings.TrimSpace(conflict.UserID) != "" {
				return nil, fmt.Errorf("%w: 该用户标识已被占用，请换一个", ErrConflict)
			}
			if qErr != nil && !errors.Is(qErr, sql.ErrNoRows) {
				return nil, qErr
			}
		}
		rec.Set("handle", handle)
	}

	if in.AvatarURL != nil {
		avatar := strings.TrimSpace(*in.AvatarURL)
		if avatar != "" {
			if len(avatar) > maxAvatarURLLength || utf8.RuneCountInString(avatar) > maxAvatarURLLength {
				return nil, fmt.Errorf("%w: 头像链接长度不能超过 %d 个字符", ErrValidation, maxAvatarURLLength)
			}
			if strings.ContainsAny(avatar, " \t\r\n") {
				return nil, fmt.Errorf("%w: 头像链接不能包含空白字符", ErrValidation)
			}
			u, parseErr := url.Parse(avatar)
			if parseErr != nil ||
				(!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) ||
				strings.TrimSpace(u.Host) == "" ||
				u.User != nil {
				return nil, fmt.Errorf("%w: 头像链接必须是有效的 http:// 或 https:// 地址", ErrValidation)
			}
		}
		rec.Set("avatar_url", avatar)
	}

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}

	updated := *actor
	if v := strings.TrimSpace(rec.GetString("name")); v != "" {
		updated.Name = v
	}
	updated.Handle = strings.TrimSpace(rec.GetString("handle"))
	updated.Avatar = strings.TrimSpace(rec.GetString("avatar_url"))
	return &updated, nil
}

func visitorGrantFromRecord(rec *core.Record) *VisitorGrantRecord {
	if rec == nil {
		return nil
	}
	var rawScopes []string
	_ = rec.UnmarshalJSONField("scopes", &rawScopes)
	var scopes []string
	if len(rawScopes) > 0 {
		if norm, err := NormalizeVisitorScopes(rawScopes); err == nil {
			scopes = norm
		}
	}
	// Fail closed to least-privilege ["id"] if stored scopes are missing or unreadable.
	if len(scopes) == 0 {
		scopes = []string{VisitorScopeID}
	}
	return &VisitorGrantRecord{
		ID:         rec.Id,
		UserID:     rec.GetString("user_id"),
		ToolID:     rec.GetString("tool_id"),
		ToolSlug:   rec.GetString("tool_slug"),
		Scopes:     scopes,
		Origin:     rec.GetString("origin"),
		LastUsedAt: rec.GetString("last_used_at"),
		Created:    rec.GetString("created"),
	}
}

func (s *IdentityQuotaService) findVisitorGrantRecord(userID, toolID string) (*core.Record, error) {
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColVisitorGrants,
		"user_id = {:uid} && tool_id = {:tid}",
		dbx.Params{"uid": strings.TrimSpace(userID), "tid": strings.TrimSpace(toolID)},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return rec, nil
}

// GetVisitorGrant fetches the stored consent grant for (userID, toolID), returning (nil, nil) if absent.
func (s *IdentityQuotaService) GetVisitorGrant(userID, toolID string) (*VisitorGrantRecord, error) {
	uid := strings.TrimSpace(userID)
	tid := strings.TrimSpace(toolID)
	if uid == "" || tid == "" {
		return nil, nil
	}
	rec, err := s.findVisitorGrantRecord(uid, tid)
	if err != nil || rec == nil {
		return nil, err
	}
	return visitorGrantFromRecord(rec), nil
}

// UpsertVisitorGrant persists or updates a remembered visitor consent grant for (userID, toolID).
func (s *IdentityQuotaService) UpsertVisitorGrant(userID, toolID, toolSlug string, scopes []string, origin string) (*VisitorGrantRecord, error) {
	uid := strings.TrimSpace(userID)
	tid := strings.TrimSpace(toolID)
	if uid == "" || tid == "" {
		return nil, fmt.Errorf("%w: 缺少用户或应用标识", ErrValidation)
	}
	normScopes, err := NormalizeVisitorScopes(scopes)
	if err != nil {
		return nil, err
	}
	slug := strings.ToLower(strings.TrimSpace(toolSlug))
	orig := strings.TrimSpace(origin)
	if len(orig) > 255 {
		orig = orig[:255]
	}
	now := time.Now().UTC().Format(time.RFC3339)

	rec, err := s.findVisitorGrantRecord(uid, tid)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		col, colErr := s.app.FindCollectionByNameOrId(schema.ColVisitorGrants)
		if colErr != nil {
			return nil, colErr
		}
		rec = core.NewRecord(col)
		rec.Set("user_id", uid)
		rec.Set("tool_id", tid)
	}
	rec.Set("tool_slug", slug)
	rec.Set("scopes", normScopes)
	rec.Set("origin", orig)
	rec.Set("last_used_at", now)

	if saveErr := s.app.Save(rec); saveErr != nil {
		// Retry once on rare concurrent insert hitting the unique (user_id, tool_id) index.
		existing, findErr := s.findVisitorGrantRecord(uid, tid)
		if findErr != nil || existing == nil {
			return nil, saveErr
		}
		existing.Set("tool_slug", slug)
		existing.Set("scopes", normScopes)
		existing.Set("origin", orig)
		existing.Set("last_used_at", now)
		if retryErr := s.app.Save(existing); retryErr != nil {
			return nil, retryErr
		}
		rec = existing
	}
	return visitorGrantFromRecord(rec), nil
}

// TouchVisitorGrant refreshes last_used_at (and latest slug/origin) without modifying stored scopes.
func (s *IdentityQuotaService) TouchVisitorGrant(userID, toolID, toolSlug, origin string) error {
	rec, err := s.findVisitorGrantRecord(userID, toolID)
	if err != nil {
		return err
	}
	if rec == nil {
		return ErrNotFound
	}
	if slug := strings.ToLower(strings.TrimSpace(toolSlug)); slug != "" {
		rec.Set("tool_slug", slug)
	}
	if orig := strings.TrimSpace(origin); orig != "" {
		if len(orig) > 255 {
			orig = orig[:255]
		}
		rec.Set("origin", orig)
	}
	rec.Set("last_used_at", time.Now().UTC().Format(time.RFC3339))
	return s.app.Save(rec)
}

// ListVisitorGrants returns all active remembered micro-app grants for userID, newest use first.
func (s *IdentityQuotaService) ListVisitorGrants(userID string) ([]VisitorGrantDTO, error) {
	items := []VisitorGrantDTO{}
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return items, nil
	}
	records, err := s.app.FindRecordsByFilter(
		schema.ColVisitorGrants,
		"user_id = {:uid}",
		"",
		500,
		0,
		dbx.Params{"uid": uid},
	)
	if err != nil {
		return nil, err
	}
	for _, rec := range records {
		g := visitorGrantFromRecord(rec)
		toolRec, tErr := s.app.FindRecordById(schema.ColTools, g.ToolID)
		if tErr != nil || toolRec == nil {
			continue
		}
		hasThumb, thumbTag := ToolThumbnailMeta(toolRec)
		items = append(items, VisitorGrantDTO{
			Slug:               toolRec.GetString("slug"),
			ToolID:             toolRec.Id,
			ToolName:           toolRec.GetString("name"),
			HasCustomThumbnail: hasThumb,
			ThumbnailTag:       thumbTag,
			Scopes:             g.Scopes,
			Origin:             g.Origin,
			LastUsedAt:         g.LastUsedAt,
			Created:            g.Created,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].LastUsedAt != items[j].LastUsedAt {
			return items[i].LastUsedAt > items[j].LastUsedAt
		}
		return items[i].Created > items[j].Created
	})
	return items, nil
}

// RevokeVisitorGrant deletes a user's stored consent grant by tool ID, tool slug, or redirected slug.
func (s *IdentityQuotaService) RevokeVisitorGrant(userID, slugOrToolID string) error {
	uid := strings.TrimSpace(userID)
	target := strings.TrimSpace(slugOrToolID)
	if uid == "" {
		return ErrUnauthorized
	}
	if target == "" {
		return fmt.Errorf("%w: 缺少应用标识", ErrValidation)
	}

	// 1. Direct match by immutable tool_id.
	rec, err := s.findVisitorGrantRecord(uid, target)
	if err != nil {
		return err
	}
	// 2. Fallback match by stored tool_slug (case-insensitive).
	if rec == nil {
		var row struct {
			ID string `db:"id"`
		}
		qErr := s.app.DB().NewQuery(
			"SELECT id FROM " + schema.ColVisitorGrants + " WHERE user_id = {:uid} AND LOWER(tool_slug) = {:slug} LIMIT 1",
		).Bind(dbx.Params{"uid": uid, "slug": strings.ToLower(target)}).One(&row)
		if qErr == nil && row.ID != "" {
			if found, fErr := s.app.FindRecordById(schema.ColVisitorGrants, row.ID); fErr == nil {
				rec = found
			}
		} else if qErr != nil && !errors.Is(qErr, sql.ErrNoRows) {
			return qErr
		}
	}
	// 3. Fallback resolution via FindToolRecord (handles renamed slugs via tb_slug_redirects).
	if rec == nil {
		if toolRec, tErr := s.svc.FindToolRecord(target); tErr == nil && toolRec != nil {
			rec, err = s.findVisitorGrantRecord(uid, toolRec.Id)
			if err != nil {
				return err
			}
		}
	}
	if rec == nil {
		return ErrNotFound
	}
	return s.app.Delete(rec)
}
