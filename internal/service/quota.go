package service

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	runtimeSettingsKey  = "runtime"
	CurrentTermsVersion = "2026-12-05.2"
)

var (
	inviteCodeRegex  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,63}$`)
	inviteAlphabet   = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// QuotaSummary reports a user's current tool usage and effective limits.
type QuotaSummary struct {
	WorkspaceID  string `json:"workspace_id,omitempty"`
	UsedTools    int    `json:"used_tools"`
	MaxTools     int    `json:"max_tools"`
	MaxVersions  int    `json:"max_versions"`
	MaxBlobBytes int64  `json:"max_blob_bytes,omitempty"`
	IsUnlimited  bool   `json:"is_unlimited"`
}

// UpdateWorkspaceQuotaInput captures admin overrides for workspace-level tool, version, and blob quotas (0 = platform default).
type UpdateWorkspaceQuotaInput struct {
	MaxTools     *int   `json:"max_tools"`
	MaxVersions  *int   `json:"max_versions"`
	MaxBlobBytes *int64 `json:"max_blob_bytes"`
}

// RuntimeSettings holds dynamically editable global quota, invite policy, and jobs network settings.
type RuntimeSettings struct {
	RequireInvite            bool     `json:"require_invite"`
	DefaultMaxTools          int      `json:"default_max_tools"`
	DefaultMaxVersions       int      `json:"default_max_versions"`
	JobsPrivateHostAllowlist []string `json:"jobs_private_host_allowlist,omitempty"`
}

// UpdateRuntimeSettingsInput captures partial updates to global runtime settings.
type UpdateRuntimeSettingsInput struct {
	RequireInvite               *bool     `json:"require_invite"`
	DefaultMaxTools             *int      `json:"default_max_tools"`
	DefaultMaxVersions          *int      `json:"default_max_versions"`
	JobsPrivateHostAllowlist    *[]string `json:"jobs_private_host_allowlist"`
	PlatformPrivateHostAllowlist *[]string `json:"platform_private_host_allowlist"`
}

// InviteCodeUser represents a user who registered with a specific invite code.
type InviteCodeUser struct {
	UserID  string `json:"user_id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Created string `json:"created"`
}

// InviteCodeItem represents an invite code record with attributed users.
type InviteCodeItem struct {
	ID        string           `json:"id"`
	Code      string           `json:"code"`
	Note      string           `json:"note"`
	MaxUses   int              `json:"max_uses"`
	UsedCount int              `json:"used_count"`
	Enabled   bool             `json:"enabled"`
	ExpiresAt string           `json:"expires_at"`
	Created   string           `json:"created"`
	Users     []InviteCodeUser `json:"users"`
}

// CreateInviteCodeInput captures fields for creating an invite code.
type CreateInviteCodeInput struct {
	Code      string `json:"code"`
	Note      string `json:"note"`
	MaxUses   *int   `json:"max_uses"`
	ExpiresAt string `json:"expires_at"`
}

// UpdateInviteCodeInput captures partial updates for an invite code.
type UpdateInviteCodeInput struct {
	Enabled *bool   `json:"enabled"`
	MaxUses *int    `json:"max_uses"`
	Note    *string `json:"note"`
}

// AdminUserProfile describes a user's profile, attribution, tool count, and quota overrides.
type AdminUserProfile struct {
	UserID               string `json:"user_id"`
	Email                string `json:"email"`
	Name                 string `json:"name"`
	Handle               string `json:"handle,omitempty"`
	AvatarURL            string `json:"avatar_url,omitempty"`
	PlatformRole         string `json:"platform_role,omitempty"`
	Status               string `json:"status,omitempty"`
	DefaultWorkspaceID   string `json:"default_workspace_id,omitempty"`
	InvitedByCode        string `json:"invited_by_code"`
	ToolCount            int    `json:"tool_count"`
	MaxTools             int    `json:"max_tools"`
	MaxVersions          int    `json:"max_versions"`
	EffectiveMaxTools    int    `json:"effective_max_tools"`
	EffectiveMaxVersions int    `json:"effective_max_versions"`
	CanInvite            bool   `json:"can_invite"`
	Created              string `json:"created"`
}

// UpdateUserProfileQuotaInput captures per-user quota, invite, role, and status overrides.
type UpdateUserProfileQuotaInput struct {
	MaxTools     *int    `json:"max_tools"`
	MaxVersions  *int    `json:"max_versions"`
	CanInvite    *bool   `json:"can_invite"`
	PlatformRole *string `json:"platform_role"`
	Status       *string `json:"status"`
}

// GetRuntimeSettings returns runtime quota/invite settings from tb_settings or configured defaults.
func (s *IdentityQuotaService) GetRuntimeSettings() RuntimeSettings {
	defaults := RuntimeSettings{
		RequireInvite:      s.defaultRequireInvite,
		DefaultMaxTools:    s.defaultMaxTools,
		DefaultMaxVersions: s.defaultMaxVersions,
	}
	if s.app == nil {
		return defaults
	}
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColSettings,
		"key = {:key}",
		dbx.Params{"key": runtimeSettingsKey},
	)
	if err != nil || rec == nil {
		return defaults
	}
	var stored RuntimeSettings
	if err := rec.UnmarshalJSONField("value", &stored); err != nil {
		return defaults
	}
	if stored.DefaultMaxTools < 0 {
		stored.DefaultMaxTools = 0
	}
	if stored.DefaultMaxVersions < 0 {
		stored.DefaultMaxVersions = 0
	}
	if stored.JobsPrivateHostAllowlist == nil {
		stored.JobsPrivateHostAllowlist = []string{}
	}
	return stored
}

// GetJobsPrivateHostAllowlist returns the live admin-configured intranet host allowlist pool.
func (s *IdentityQuotaService) GetJobsPrivateHostAllowlist() []string {
	hosts := s.GetRuntimeSettings().JobsPrivateHostAllowlist
	if len(hosts) == 0 {
		return nil
	}
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if IsHardBlockedPrivateHost(h) {
			continue
		}
		out = append(out, h)
	}
	return out
}

// IsHardBlockedPrivateHost reports whether rawHost is an always-forbidden cloud metadata,
// link-local, loopback, or unspecified address that can NEVER be allowlisted.
func IsHardBlockedPrivateHost(rawHost string) bool {
	if netguard.IsHardBlockedAllowlistHost(rawHost) {
		return true
	}
	h := strings.ToLower(strings.TrimRight(strings.TrimSpace(rawHost), "."))
	h = strings.Trim(h, "[]")
	if h == "" {
		return true
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		addr = addr.Unmap()
		if addr.IsLoopback() || addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
			return true
		}
		if addr == netip.MustParseAddr("100.100.100.200") || addr == netip.MustParseAddr("fd00:ec2::254") {
			return true
		}
		if netip.MustParsePrefix("169.254.0.0/16").Contains(addr) || netip.MustParsePrefix("fe80::/10").Contains(addr) {
			return true
		}
	}
	return false
}

// NormalizePrivateHostList validates, normalizes, deduplicates, and sorts a list of bare hostnames,
// rejecting wildcards and hard-blocked metadata/loopback targets.
func NormalizePrivateHostList(raw []string, fieldName string) ([]string, error) {
	if fieldName == "" {
		fieldName = "private_host_allowlist"
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		h := strings.ToLower(strings.TrimSpace(item))
		if h == "" {
			continue
		}
		if strings.Contains(h, "://") {
			u, err := url.Parse(h)
			if err != nil || u.Hostname() == "" {
				return nil, fmt.Errorf("%w: invalid %s entry %q", ErrValidation, fieldName, item)
			}
			h = strings.ToLower(u.Hostname())
		} else {
			h = strings.TrimRight(h, "/")
			if strings.ContainsAny(h, "/?#\\ \t") {
				return nil, fmt.Errorf("%w: %s entry %q must be a bare hostname", ErrValidation, fieldName, item)
			}
			if u, err := url.Parse("https://" + h); err == nil && u.Hostname() != "" {
				h = strings.ToLower(u.Hostname())
			}
		}
		if h == "" || strings.Contains(h, "*") {
			return nil, fmt.Errorf("%w: %s entry %q cannot use wildcards", ErrValidation, fieldName, item)
		}
		h = strings.TrimRight(h, ".")
		if IsHardBlockedPrivateHost(h) {
			return nil, fmt.Errorf("%w: %s entry %q is permanently blocked (loopback/link-local/cloud metadata)", ErrValidation, fieldName, item)
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	if len(out) > 50 {
		return nil, fmt.Errorf("%w: %s cannot exceed 50 entries", ErrValidation, fieldName)
	}
	sort.Strings(out)
	return out, nil
}

func normalizeJobsPrivateHosts(raw []string) ([]string, error) {
	return NormalizePrivateHostList(raw, "jobs_private_host_allowlist")
}

// UpdateRuntimeSettings persists updated global runtime settings into tb_settings.
func (s *IdentityQuotaService) UpdateRuntimeSettings(in UpdateRuntimeSettingsInput) (RuntimeSettings, error) {
	if in.DefaultMaxTools != nil && *in.DefaultMaxTools < 0 {
		return RuntimeSettings{}, fmt.Errorf("%w: default_max_tools 不能为负数（0 表示不限）", ErrValidation)
	}
	if in.DefaultMaxVersions != nil && *in.DefaultMaxVersions < 0 {
		return RuntimeSettings{}, fmt.Errorf("%w: default_max_versions 不能为负数（0 表示不限）", ErrValidation)
	}

	cur := s.GetRuntimeSettings()
	if in.RequireInvite != nil {
		cur.RequireInvite = *in.RequireInvite
	}
	if in.DefaultMaxTools != nil {
		cur.DefaultMaxTools = *in.DefaultMaxTools
	}
	if in.DefaultMaxVersions != nil {
		cur.DefaultMaxVersions = *in.DefaultMaxVersions
	}
	privateList := in.JobsPrivateHostAllowlist
	if privateList == nil && in.PlatformPrivateHostAllowlist != nil {
		privateList = in.PlatformPrivateHostAllowlist
	}
	if privateList != nil {
		normHosts, hErr := normalizeJobsPrivateHosts(*privateList)
		if hErr != nil {
			return RuntimeSettings{}, hErr
		}
		cur.JobsPrivateHostAllowlist = normHosts
	}

	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColSettings,
		"key = {:key}",
		dbx.Params{"key": runtimeSettingsKey},
	)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return RuntimeSettings{}, err
		}
		col, colErr := s.app.FindCollectionByNameOrId(schema.ColSettings)
		if colErr != nil {
			return RuntimeSettings{}, colErr
		}
		rec = core.NewRecord(col)
		rec.Set("key", runtimeSettingsKey)
	}
	rec.Set("value", cur)
	if err := s.app.Save(rec); err != nil {
		return RuntimeSettings{}, err
	}
	s.svc.BumpCatalogVersion()
	return cur, nil
}

// EnsureUserProfile upserts a tb_user_profiles record for an actor and records invite attribution once.
func (s *IdentityQuotaService) EnsureUserProfile(actor *auth.Actor, invitedByCode string) (*core.Record, error) {
	if actor == nil || strings.TrimSpace(actor.ID) == "" {
		return nil, nil
	}
	uid := strings.TrimSpace(actor.ID)
	email := strings.TrimSpace(actor.Email)
	name := strings.TrimSpace(actor.Name)
	handle := strings.TrimSpace(actor.Handle)
	avatar := strings.TrimSpace(actor.Avatar)
	if name == "" {
		name = email
	}
	normInvite := normalizeInviteCode(invitedByCode)

	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColUserProfiles,
		"user_id = {:uid}",
		dbx.Params{"uid": uid},
	)
	if err == nil && rec != nil {
		changed := false
		if email != "" && rec.GetString("email") != email {
			rec.Set("email", email)
			changed = true
		}
		if name != "" && rec.GetString("name") != name {
			rec.Set("name", name)
			changed = true
		}
		if handle != "" && rec.GetString("handle") != handle {
			rec.Set("handle", handle)
			changed = true
		}
		if avatar != "" && rec.GetString("avatar_url") != avatar {
			rec.Set("avatar_url", avatar)
			changed = true
		}
		if rec.GetString("platform_role") == "" {
			if actor.IsAdmin {
				rec.Set("platform_role", "admin")
			} else {
				rec.Set("platform_role", "user")
			}
			changed = true
		}
		if rec.GetString("status") == "" {
			rec.Set("status", "active")
			changed = true
		}
		if normInvite != "" && rec.GetString("invited_by_code") == "" {
			rec.Set("invited_by_code", normInvite)
			changed = true
		}
		if changed {
			if saveErr := s.app.Save(rec); saveErr != nil {
				return nil, saveErr
			}
		}
		return rec, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	col, colErr := s.app.FindCollectionByNameOrId(schema.ColUserProfiles)
	if colErr != nil {
		return nil, colErr
	}
	rec = core.NewRecord(col)
	rec.Set("user_id", uid)
	rec.Set("email", email)
	rec.Set("name", name)
	rec.Set("handle", handle)
	rec.Set("avatar_url", avatar)
	if actor.IsAdmin {
		rec.Set("platform_role", "admin")
	} else {
		rec.Set("platform_role", "user")
	}
	rec.Set("status", "active")
	rec.Set("invited_by_code", normInvite)
	rec.Set("max_tools", 0)
	rec.Set("max_versions", 0)
	rec.Set("can_invite", false)
	if saveErr := s.app.Save(rec); saveErr != nil {
		// Handle concurrent first-request insert race cleanly.
		if existing, findErr := s.app.FindFirstRecordByFilter(
			schema.ColUserProfiles,
			"user_id = {:uid}",
			dbx.Params{"uid": uid},
		); findErr == nil && existing != nil {
			return existing, nil
		}
		return nil, saveErr
	}
	return rec, nil
}

// RecordTermsAcceptance records the timestamp and version when a user accepts the platform disclaimer.
func (s *IdentityQuotaService) RecordTermsAcceptance(actor *auth.Actor, version string) error {
	rec, err := s.EnsureUserProfile(actor, "")
	if err != nil || rec == nil {
		return err
	}
	v := strings.TrimSpace(version)
	if v == "" {
		v = CurrentTermsVersion
	}
	rec.Set("terms_accepted_at", time.Now().UTC().Format(time.RFC3339))
	rec.Set("terms_version", v)
	return s.app.Save(rec)
}

// ResolveUserQuota computes effective tool/version caps and current tool count for actor.
// In v2.0, quotas belong to Workspaces; this delegates to actor's default workspace when available.
func (s *IdentityQuotaService) ResolveUserQuota(actor *auth.Actor) (QuotaSummary, error) {
	if actor == nil {
		return QuotaSummary{}, fmt.Errorf("%w: authentication required", ErrUnauthorized)
	}
	wsID := s.svc.ResolveActorDefaultWorkspaceID(actor)
	if wsID != "" {
		return s.ResolveWorkspaceQuota(wsID, actor)
	}
	cnt, err := s.app.CountRecords(schema.ColTools, dbx.HashExp{"owner_id": actor.ID})
	if err != nil {
		return QuotaSummary{}, err
	}
	if actor.IsAdmin {
		return QuotaSummary{
			UsedTools:   int(cnt),
			MaxTools:    0,
			MaxVersions: 0,
			MaxBlobBytes: s.svc.MaxBlobBytes(),
			IsUnlimited: true,
		}, nil
	}

	settings := s.GetRuntimeSettings()
	var overrideTools, overrideVersions int
	if prof, pErr := s.app.FindFirstRecordByFilter(
		schema.ColUserProfiles,
		"user_id = {:uid}",
		dbx.Params{"uid": actor.ID},
	); pErr == nil && prof != nil {
		overrideTools = prof.GetInt("max_tools")
		overrideVersions = prof.GetInt("max_versions")
	}

	effTools := resolveEffectiveLimit(overrideTools, settings.DefaultMaxTools)
	effVersions := resolveEffectiveLimit(overrideVersions, settings.DefaultMaxVersions)
	return QuotaSummary{
		UsedTools:   int(cnt),
		MaxTools:    effTools,
		MaxVersions: effVersions,
		MaxBlobBytes: s.svc.MaxBlobBytes(),
		IsUnlimited: effTools <= 0,
	}, nil
}

// ResolveWorkspaceQuota computes effective tool/version/blob quotas and current usage for a Workspace.
// Every business resource and quota check in v2.0 is scoped to its owning Workspace rather than individual actor profiles.
func (s *IdentityQuotaService) ResolveWorkspaceQuota(workspaceID string, actor *auth.Actor) (QuotaSummary, error) {
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return QuotaSummary{}, fmt.Errorf("%w: workspace_id is required", ErrValidation)
	}
	wsRec, err := s.svc.FindWorkspaceRecord(wsID)
	if err != nil {
		return QuotaSummary{}, err
	}
	cnt, err := s.app.CountRecords(schema.ColTools, dbx.HashExp{"workspace_id": wsRec.Id})
	if err != nil {
		return QuotaSummary{}, err
	}
	defaultBlobBytes := s.svc.MaxBlobBytes()
	wsMaxBlob := int64(wsRec.GetInt("max_blob_bytes"))
	effBlobBytes := defaultBlobBytes
	if wsMaxBlob > 0 {
		effBlobBytes = wsMaxBlob
	}
	if (actor != nil && actor.IsAdmin) || wsRec.GetBool("is_system") {
		return QuotaSummary{
			WorkspaceID:  wsRec.Id,
			UsedTools:    int(cnt),
			MaxTools:     0,
			MaxVersions:  0,
			MaxBlobBytes: effBlobBytes,
			IsUnlimited:  true,
		}, nil
	}
	settings := s.GetRuntimeSettings()
	overrideTools := wsRec.GetInt("max_tools")
	overrideVersions := wsRec.GetInt("max_versions")
	effTools := resolveEffectiveLimit(overrideTools, settings.DefaultMaxTools)
	effVersions := resolveEffectiveLimit(overrideVersions, settings.DefaultMaxVersions)
	return QuotaSummary{
		WorkspaceID:  wsRec.Id,
		UsedTools:    int(cnt),
		MaxTools:     effTools,
		MaxVersions:  effVersions,
		MaxBlobBytes: effBlobBytes,
		IsUnlimited:  effTools <= 0,
	}, nil
}

// UpdateWorkspaceQuota updates quota overrides (max_tools, max_versions, max_blob_bytes) on a Workspace (Platform Admin).
func (s *IdentityQuotaService) UpdateWorkspaceQuota(idOrSlug string, in UpdateWorkspaceQuotaInput) (*WorkspaceDTO, error) {
	wsRec, err := s.svc.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if in.MaxTools != nil {
		if *in.MaxTools < -1 {
			return nil, fmt.Errorf("%w: max_tools 无效（0 表示遵循全局默认，-1 表示不限，>0 表示指定上限）", ErrValidation)
		}
		wsRec.Set("max_tools", *in.MaxTools)
	}
	if in.MaxVersions != nil {
		if *in.MaxVersions < -1 {
			return nil, fmt.Errorf("%w: max_versions 无效（0 表示遵循全局默认，-1 表示不限，>0 表示指定上限）", ErrValidation)
		}
		wsRec.Set("max_versions", *in.MaxVersions)
	}
	if in.MaxBlobBytes != nil {
		if *in.MaxBlobBytes < 0 {
			return nil, fmt.Errorf("%w: max_blob_bytes 不能为负数（0 表示遵循全局默认）", ErrValidation)
		}
		wsRec.Set("max_blob_bytes", *in.MaxBlobBytes)
	}
	if err := s.app.Save(wsRec); err != nil {
		return nil, err
	}
	memberCounts, toolCounts := s.svc.batchWorkspaceCounts([]*core.Record{wsRec})
	dto := recordToWorkspaceDTO(wsRec, WorkspaceRoleOwner, memberCounts[wsRec.Id], toolCounts[wsRec.Id])
	return &dto, nil
}

// ValidateInviteCode checks that an invite code exists, is enabled, unexpired, and has remaining uses.
func (s *IdentityQuotaService) ValidateInviteCode(rawCode string) (string, error) {
	norm := normalizeInviteCode(rawCode)
	if norm == "" {
		return "", errors.New("请输入有效的邀请码")
	}
	s.inviteMu.Lock()
	defer s.inviteMu.Unlock()

	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColInviteCodes,
		"code = {:code}",
		dbx.Params{"code": norm},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", errors.New("邀请码无效或不存在")
		}
		return "", err
	}
	if err := checkInviteRecordUsable(rec, time.Now()); err != nil {
		return "", err
	}
	return norm, nil
}

// ConsumeInviteCode atomically verifies availability and increments used_count on an invite code.
func (s *IdentityQuotaService) ConsumeInviteCode(normCode string) error {
	norm := normalizeInviteCode(normCode)
	if norm == "" {
		return errors.New("请输入有效的邀请码")
	}
	s.inviteMu.Lock()
	defer s.inviteMu.Unlock()

	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColInviteCodes,
		"code = {:code}",
		dbx.Params{"code": norm},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("邀请码无效或不存在")
		}
		return err
	}
	if err := checkInviteRecordUsable(rec, time.Now()); err != nil {
		return err
	}
	rec.Set("used_count", rec.GetInt("used_count")+1)
	return s.app.Save(rec)
}

// ListInviteCodes returns all invite codes together with attributed registered users.
func (s *IdentityQuotaService) ListInviteCodes() ([]InviteCodeItem, error) {
	records, err := s.app.FindRecordsByFilter(schema.ColInviteCodes, "", "-created", 500, 0)
	if err != nil {
		return nil, err
	}

	usersByCode := make(map[string][]InviteCodeUser)
	if profiles, pErr := s.app.FindRecordsByFilter(
		schema.ColUserProfiles,
		"invited_by_code != ''",
		"-created",
		2000,
		0,
	); pErr == nil {
		for _, p := range profiles {
			code := normalizeInviteCode(p.GetString("invited_by_code"))
			if code == "" {
				continue
			}
			usersByCode[code] = append(usersByCode[code], InviteCodeUser{
				UserID:  p.GetString("user_id"),
				Email:   p.GetString("email"),
				Name:    p.GetString("name"),
				Created: p.GetDateTime("created").String(),
			})
		}
	}

	items := make([]InviteCodeItem, 0, len(records))
	for _, r := range records {
		items = append(items, recordToInviteCodeItem(r, usersByCode[normalizeInviteCode(r.GetString("code"))]))
	}
	return items, nil
}

// CreateInviteCode creates a new invite code (auto-generating TB-XXXXXX if code is omitted).
func (s *IdentityQuotaService) CreateInviteCode(in CreateInviteCodeInput, createdBy string) (*InviteCodeItem, error) {
	maxUses := 1
	if in.MaxUses != nil {
		if *in.MaxUses < 0 {
			return nil, fmt.Errorf("%w: max_uses 不能为负数（0 表示不限次数）", ErrValidation)
		}
		maxUses = *in.MaxUses
	}

	expiresAt, err := normalizeInviteExpiry(in.ExpiresAt)
	if err != nil {
		return nil, err
	}

	code := normalizeInviteCode(in.Code)
	if code != "" {
		if !inviteCodeRegex.MatchString(code) {
			return nil, fmt.Errorf("%w: 邀请码仅支持 2-64 位大写字母、数字、下划线或连字符", ErrValidation)
		}
		if _, findErr := s.app.FindFirstRecordByFilter(schema.ColInviteCodes, "code = {:code}", dbx.Params{"code": code}); findErr == nil {
			return nil, fmt.Errorf("%w: 该邀请码已存在", ErrValidation)
		}
	} else {
		for i := 0; i < 10; i++ {
			candidate, genErr := generateInviteCode()
			if genErr != nil {
				return nil, genErr
			}
			if _, findErr := s.app.FindFirstRecordByFilter(schema.ColInviteCodes, "code = {:code}", dbx.Params{"code": candidate}); errors.Is(findErr, sql.ErrNoRows) {
				code = candidate
				break
			}
		}
		if code == "" {
			return nil, errors.New("生成唯一邀请码失败，请重试")
		}
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColInviteCodes)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("code", code)
	rec.Set("note", strings.TrimSpace(in.Note))
	rec.Set("max_uses", maxUses)
	rec.Set("used_count", 0)
	rec.Set("enabled", true)
	rec.Set("expires_at", expiresAt)
	rec.Set("created_by", strings.TrimSpace(createdBy))
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}

	item := recordToInviteCodeItem(rec, nil)
	return &item, nil
}

// UpdateInviteCode updates enabled status, max_uses, or note for an invite code.
func (s *IdentityQuotaService) UpdateInviteCode(id string, in UpdateInviteCodeInput) (*InviteCodeItem, error) {
	rec, err := s.app.FindRecordById(schema.ColInviteCodes, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if in.Enabled != nil {
		rec.Set("enabled", *in.Enabled)
	}
	if in.MaxUses != nil {
		if *in.MaxUses < 0 {
			return nil, fmt.Errorf("%w: max_uses 不能为负数（0 表示不限次数）", ErrValidation)
		}
		rec.Set("max_uses", *in.MaxUses)
	}
	if in.Note != nil {
		rec.Set("note", strings.TrimSpace(*in.Note))
	}
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}

	users := s.usersForInviteCode(rec.GetString("code"))
	item := recordToInviteCodeItem(rec, users)
	return &item, nil
}

// DeleteInviteCode removes an invite code by record ID.
func (s *IdentityQuotaService) DeleteInviteCode(id string) error {
	rec, err := s.app.FindRecordById(schema.ColInviteCodes, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	return s.app.Delete(rec)
}

// ListUserProfiles returns all tracked user profiles with tool counts and effective quotas.
func (s *IdentityQuotaService) ListUserProfiles() ([]AdminUserProfile, error) {
	settings := s.GetRuntimeSettings()
	records, err := s.app.FindRecordsByFilter(schema.ColUserProfiles, "", "-created", 1000, 0)
	if err != nil {
		return nil, err
	}

	toolCounts := make(map[string]int)
	if tools, tErr := s.app.FindRecordsByFilter(schema.ColTools, "", "", 5000, 0); tErr == nil {
		for _, t := range tools {
			if oid := t.GetString("owner_id"); oid != "" {
				toolCounts[oid]++
			}
		}
	}

	items := make([]AdminUserProfile, 0, len(records))
	for _, r := range records {
		uid := r.GetString("user_id")
		items = append(items, recordToAdminUserProfile(r, toolCounts[uid], settings))
	}
	return items, nil
}

// UpdateUserProfileQuota updates per-user max_tools, max_versions, and can_invite overrides.
func (s *IdentityQuotaService) UpdateUserProfileQuota(userID string, in UpdateUserProfileQuotaInput) (*AdminUserProfile, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, fmt.Errorf("%w: userId is required", ErrValidation)
	}
	if in.MaxTools != nil && *in.MaxTools < -1 {
		return nil, fmt.Errorf("%w: max_tools 无效（0 表示跟随全局默认，-1 表示不限，>0 表示指定上限）", ErrValidation)
	}
	if in.MaxVersions != nil && *in.MaxVersions < -1 {
		return nil, fmt.Errorf("%w: max_versions 无效（0 表示跟随全局默认，-1 表示不限，>0 表示指定上限）", ErrValidation)
	}

	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColUserProfiles,
		"user_id = {:uid}",
		dbx.Params{"uid": uid},
	)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		// Backfill profile if this user already owns tools or exists in local users collection.
		rec, err = s.backfillMissingUserProfile(uid)
		if err != nil {
			return nil, err
		}
	}

	if in.MaxTools != nil {
		rec.Set("max_tools", *in.MaxTools)
	}
	if in.MaxVersions != nil {
		rec.Set("max_versions", *in.MaxVersions)
	}
	if in.CanInvite != nil {
		rec.Set("can_invite", *in.CanInvite)
	}
	if in.PlatformRole != nil {
		pr := strings.ToLower(strings.TrimSpace(*in.PlatformRole))
		if pr != "user" && pr != "admin" {
			return nil, fmt.Errorf("%w: platform_role 仅支持 user 或 admin", ErrValidation)
		}
		rec.Set("platform_role", pr)
		rec.Set("is_platform_admin", pr == "admin")
	}
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		if st != "active" && st != "suspended" {
			return nil, fmt.Errorf("%w: status 仅支持 active 或 suspended", ErrValidation)
		}
		rec.Set("status", st)
	}
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	// Sync quota overrides onto the user's personal Workspace (v2.0 authoritative quota container).
	if in.MaxTools != nil || in.MaxVersions != nil {
		if pws, wErr := s.svc.EnsurePersonalWorkspace(uid, rec.GetString("name")); wErr == nil && pws != nil {
			if in.MaxTools != nil {
				pws.Set("max_tools", *in.MaxTools)
			}
			if in.MaxVersions != nil {
				pws.Set("max_versions", *in.MaxVersions)
			}
			_ = s.app.Save(pws)
		}
	}

	cnt, _ := s.app.CountRecords(schema.ColTools, dbx.HashExp{"owner_id": uid})
	settings := s.GetRuntimeSettings()
	item := recordToAdminUserProfile(rec, int(cnt), settings)
	return &item, nil
}

// PruneOldVersions deletes oldest non-active versions for a tool until at most maxVersions remain.
func (s *IdentityQuotaService) PruneOldVersions(slug string, activeVersion int, maxVersions int) error {
	if maxVersions <= 0 {
		return nil
	}
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	records, err := s.app.FindRecordsByFilter(
		schema.ColVersions,
		"tool_slug = {:slug}",
		"+version",
		500,
		0,
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return err
	}
	remaining := len(records)
	deletedAny := false
	for _, r := range records {
		if remaining <= maxVersions {
			break
		}
		if r.GetInt("version") == activeVersion {
			continue
		}
		if err := s.app.Delete(r); err != nil {
			return err
		}
		deletedAny = true
		remaining--
	}
	if deletedAny {
		s.svc.BumpCatalogVersion()
	}
	return nil
}

func (s *IdentityQuotaService) backfillMissingUserProfile(uid string) (*core.Record, error) {
	var email, name string
	found := false

	if localUser, err := s.app.FindRecordById("users", uid); err == nil && localUser != nil {
		email = localUser.Email()
		name = strings.TrimSpace(localUser.GetString("name"))
		found = true
	} else if toolRec, err := s.app.FindFirstRecordByFilter(
		schema.ColTools,
		"owner_id = {:uid}",
		dbx.Params{"uid": uid},
	); err == nil && toolRec != nil {
		email = toolRec.GetString("owner_email")
		name = toolRec.GetString("owner_name")
		found = true
	}
	if !found {
		return nil, sql.ErrNoRows
	}
	return s.EnsureUserProfile(&auth.Actor{ID: uid, Email: email, Name: name}, "")
}

func (s *IdentityQuotaService) usersForInviteCode(code string) []InviteCodeUser {
	norm := normalizeInviteCode(code)
	if norm == "" {
		return []InviteCodeUser{}
	}
	profiles, err := s.app.FindRecordsByFilter(
		schema.ColUserProfiles,
		"invited_by_code = {:code}",
		"-created",
		500,
		0,
		dbx.Params{"code": norm},
	)
	if err != nil {
		return []InviteCodeUser{}
	}
	out := make([]InviteCodeUser, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, InviteCodeUser{
			UserID:  p.GetString("user_id"),
			Email:   p.GetString("email"),
			Name:    p.GetString("name"),
			Created: p.GetDateTime("created").String(),
		})
	}
	return out
}

func resolveEffectiveLimit(override, defaultLimit int) int {
	if override < 0 {
		return 0
	}
	if override > 0 {
		return override
	}
	if defaultLimit <= 0 {
		return 0
	}
	return defaultLimit
}

func normalizeInviteCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func generateInviteCode() (string, error) {
	var b strings.Builder
	b.WriteString("TB-")
	maxIdx := big.NewInt(int64(len(inviteAlphabet)))
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", err
		}
		b.WriteByte(inviteAlphabet[n.Int64()])
	}
	return b.String(), nil
}

func normalizeInviteExpiry(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, trimmed, shanghaiTZ); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
	}
	if t, err := time.ParseInLocation("2006-01-02", trimmed, shanghaiTZ); err == nil {
		endOfDay := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, shanghaiTZ)
		return endOfDay.UTC().Format(time.RFC3339), nil
	}
	return "", fmt.Errorf("%w: 过期时间格式无效，请使用 ISO 时间或 YYYY-MM-DD", ErrValidation)
}

func checkInviteRecordUsable(rec *core.Record, now time.Time) error {
	if !rec.GetBool("enabled") {
		return errors.New("邀请码已被停用")
	}
	if expStr := strings.TrimSpace(rec.GetString("expires_at")); expStr != "" {
		if expTime, err := time.Parse(time.RFC3339, expStr); err == nil && now.After(expTime) {
			return errors.New("邀请码已过期")
		}
	}
	maxUses := rec.GetInt("max_uses")
	usedCount := rec.GetInt("used_count")
	if maxUses > 0 && usedCount >= maxUses {
		return errors.New("邀请码已达到最大使用次数")
	}
	return nil
}

func recordToInviteCodeItem(r *core.Record, users []InviteCodeUser) InviteCodeItem {
	if users == nil {
		users = []InviteCodeUser{}
	}
	return InviteCodeItem{
		ID:        r.Id,
		Code:      r.GetString("code"),
		Note:      r.GetString("note"),
		MaxUses:   r.GetInt("max_uses"),
		UsedCount: r.GetInt("used_count"),
		Enabled:   r.GetBool("enabled"),
		ExpiresAt: r.GetString("expires_at"),
		Created:   r.GetDateTime("created").String(),
		Users:     users,
	}
}

func recordToAdminUserProfile(r *core.Record, toolCount int, settings RuntimeSettings) AdminUserProfile {
	maxTools := r.GetInt("max_tools")
	maxVersions := r.GetInt("max_versions")
	role := strings.TrimSpace(r.GetString("platform_role"))
	if role == "" {
		role = "user"
	}
	status := strings.TrimSpace(r.GetString("status"))
	if status == "" {
		status = "active"
	}
	return AdminUserProfile{
		UserID:               r.GetString("user_id"),
		Email:                r.GetString("email"),
		Name:                 r.GetString("name"),
		Handle:               r.GetString("handle"),
		AvatarURL:            r.GetString("avatar_url"),
		PlatformRole:         role,
		Status:               status,
		DefaultWorkspaceID:   r.GetString("default_workspace_id"),
		InvitedByCode:        r.GetString("invited_by_code"),
		ToolCount:            toolCount,
		MaxTools:             maxTools,
		MaxVersions:          maxVersions,
		EffectiveMaxTools:    resolveEffectiveLimit(maxTools, settings.DefaultMaxTools),
		EffectiveMaxVersions: resolveEffectiveLimit(maxVersions, settings.DefaultMaxVersions),
		CanInvite:            r.GetBool("can_invite"),
		Created:              r.GetDateTime("created").String(),
	}
}
