package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/scanner"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/token"
)

var (
	slugRegex    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,79}$`)
	ErrForbidden = errors.New("forbidden: you do not own this tool")
)

// ToolDTO represents tool metadata returned by ToolBay APIs.
type ToolDTO struct {
	ID                   string                    `json:"id"`
	Slug                 string                    `json:"slug"`
	Name                 string                    `json:"name"`
	Description          string                    `json:"description"`
	Category             string                    `json:"category"`
	OwnerID              string                    `json:"owner_id,omitempty"`
	OwnerName            string                    `json:"owner_name,omitempty"`
	OwnerEmail           string                    `json:"owner_email,omitempty"`
	CanManage            bool                      `json:"can_manage"`
	ActiveVersion        int                       `json:"active_version"`
	LatestVersion        int                       `json:"latest_version"`
	Visibility           string                    `json:"visibility"`
	HasPasscode          bool                      `json:"has_passcode"`
	Pinned               bool                      `json:"pinned"`
	StrictCSP            bool                      `json:"strict_csp"`
	AllowExternalCDN     bool                      `json:"allow_external_cdn"`
	DataReadOnly         bool                      `json:"data_readonly"`
	LifecycleStatus      string                    `json:"lifecycle_status"`
	SunsetAt             string                    `json:"sunset_at,omitempty"`
	SunsetNotice         string                    `json:"sunset_notice,omitempty"`
	RedirectURL          string                    `json:"redirect_url,omitempty"`
	AllowRemix           bool                      `json:"allow_remix"`
	AllowIndex           bool                      `json:"allow_index"`
	ExternalURLs         []string                  `json:"external_urls,omitempty"`
	ExternalURLCount     int                       `json:"external_url_count"`
	SecurityWarnings     []scanner.SecurityWarning `json:"security_warnings,omitempty"`
	SecurityWarningCount int                       `json:"security_warning_count"`
	VersionCount         int                       `json:"version_count,omitempty"`
	TableCount           int                       `json:"table_count,omitempty"`
	RowCount             int                       `json:"row_count,omitempty"`
	KVCount              int                       `json:"kv_count,omitempty"`
	Views7d              int                       `json:"views_7d,omitempty"`
	UV7d                 int                       `json:"uv_7d,omitempty"`
	Interactions7d       int                       `json:"interactions_7d,omitempty"`
	OpenFeedbackCount    int                       `json:"open_feedback_count,omitempty"`
	Created              string                    `json:"created"`
	Updated              string                    `json:"updated"`
}

// VersionDTO represents an immutable published bundle version.
type VersionDTO struct {
	ID                string                    `json:"id"`
	ToolSlug          string                    `json:"tool_slug"`
	Version           int                       `json:"version"`
	EntryFile         string                    `json:"entry_file"`
	Changelog         string                    `json:"changelog"`
	SourceType        string                    `json:"source_type"`
	BundleHash        string                    `json:"bundle_hash"`
	FileCount         int                       `json:"file_count"`
	TotalBytes        int64                     `json:"total_bytes"`
	Manifest          map[string]cas.FileEntry  `json:"manifest,omitempty"`
	ExternalURLs      []string                  `json:"external_urls"`
	SecurityWarnings  []scanner.SecurityWarning `json:"security_warnings"`
	ViewsTotal        int                       `json:"views_total,omitempty"`
	OpenFeedbackCount int                       `json:"open_feedback_count,omitempty"`
	IsActive          bool                      `json:"is_active"`
	Created           string                    `json:"created"`
}

// PublishInput captures HTML or ZIP publish parameters.
type PublishInput struct {
	Slug             string
	Name             string
	Description      string
	Category         string
	Changelog        string
	Visibility       string
	Passcode         *string
	Pinned           *bool
	StrictCSP        *bool
	AllowExternalCDN *bool
	AllowIndex       *bool
	SourceType       string
	HTMLBytes        []byte
	ZIPBytes         []byte
	Activate         bool
}

// UpdateToolInput captures partial settings updates for a tool.
type UpdateToolInput struct {
	Name             *string `json:"name"`
	Description      *string `json:"description"`
	Category         *string `json:"category"`
	Visibility       *string `json:"visibility"`
	Passcode         *string `json:"passcode"`
	Pinned           *bool   `json:"pinned"`
	StrictCSP        *bool   `json:"strict_csp"`
	AllowExternalCDN *bool   `json:"allow_external_cdn"`
	DataReadOnly     *bool   `json:"data_readonly"`
	AllowRemix       *bool   `json:"allow_remix"`
	AllowIndex       *bool   `json:"allow_index"`
}

// Service coordinates ToolBay tools, immutable versions, data tables, and tokens.
type Service struct {
	app                  core.App
	cas                  *cas.Store
	analyticsMu          sync.Mutex
	analyticsBufMu       sync.Mutex
	analyticsBuf         *analyticsBuffer
	workerMu             sync.Mutex
	workerCancel         context.CancelFunc
	workerWG             sync.WaitGroup
	gcMu                 sync.RWMutex
	lastGC               *CASGCReport
	defaultMaxTools      int
	defaultMaxVersions   int
	defaultRequireInvite bool
	inviteMu             sync.Mutex
}

// New creates a ToolBay Service.
func New(app core.App, casStore *cas.Store) *Service {
	return &Service{
		app:                  app,
		cas:                  casStore,
		analyticsBuf:         newAnalyticsBuffer(),
		defaultMaxTools:      5,
		defaultMaxVersions:   3,
		defaultRequireInvite: false,
	}
}

// ConfigureQuotas sets default tool/version quotas and invite requirement fallback values.
func (s *Service) ConfigureQuotas(maxTools, maxVersions int, requireInvite bool) {
	if maxTools < 0 {
		maxTools = 0
	}
	if maxVersions < 0 {
		maxVersions = 0
	}
	s.defaultMaxTools = maxTools
	s.defaultMaxVersions = maxVersions
	s.defaultRequireInvite = requireInvite
}

// App exposes the underlying PocketBase app instance.
func (s *Service) App() core.App {
	return s.app
}

// CAS exposes the content-addressed store.
func (s *Service) CAS() *cas.Store {
	return s.cas
}

// NormalizeSlug validates and normalizes a tool slug.
func NormalizeSlug(raw string) (string, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if !slugRegex.MatchString(slug) {
		return "", errors.New("slug must be 2-80 chars of lowercase letters, digits, or hyphens (starting with letter/digit)")
	}
	return slug, nil
}

// CanManage reports whether actor is allowed to mutate the given tool and inspect its data.
func CanManage(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	ownerID := toolRec.GetString("owner_id")
	return ownerID != "" && ownerID == actor.ID
}

// CanView reports whether actor (possibly nil for guests) can view the tool.
func CanView(actor *auth.Actor, toolRec *core.Record) bool {
	if toolRec == nil {
		return false
	}
	if toolRec.GetString("visibility") == "public" {
		return true
	}
	return CanManage(actor, toolRec)
}

// IsToolIndexable reports whether a tool record is eligible for search engine indexing and public directories.
func IsToolIndexable(rec *core.Record) bool {
	if rec == nil {
		return false
	}
	return rec.GetString("visibility") == "public" &&
		rec.GetString("access_code_hash") == "" &&
		EffectiveLifecycle(rec) == LifecycleActive &&
		!rec.GetBool("seo_noindex")
}

// ListIndexableToolRecords returns active, public, unlocked, indexable tool records ordered for directory and sitemap output.
func (s *Service) ListIndexableToolRecords() ([]*core.Record, error) {
	records, err := s.app.FindRecordsByFilter(
		schema.ColTools,
		"visibility = 'public' && access_code_hash = '' && seo_noindex != true",
		"-pinned,-updated",
		500,
		0,
	)
	if err != nil {
		return nil, err
	}
	out := make([]*core.Record, 0, len(records))
	for _, rec := range records {
		if IsToolIndexable(rec) {
			out = append(out, rec)
		}
	}
	return out, nil
}

// ListTools returns tools visible to actor. scope can be "all" or "mine".
func (s *Service) ListTools(actor *auth.Actor, scope string) ([]ToolDTO, error) {
	var (
		filter string
		params dbx.Params
	)
	switch {
	case actor == nil:
		filter = "visibility = 'public'"
	case scope == "mine":
		filter = "owner_id = {:uid}"
		params = dbx.Params{"uid": actor.ID}
	case actor.IsAdmin:
		filter = ""
	default:
		filter = "visibility = 'public' || owner_id = {:uid}"
		params = dbx.Params{"uid": actor.ID}
	}

	var (
		records []*core.Record
		err     error
	)
	if params != nil {
		records, err = s.app.FindRecordsByFilter(schema.ColTools, filter, "-pinned,-updated", 200, 0, params)
	} else {
		records, err = s.app.FindRecordsByFilter(schema.ColTools, filter, "-pinned,-updated", 200, 0)
	}
	if err != nil {
		return nil, err
	}

	out := make([]ToolDTO, 0, len(records))
	for _, rec := range records {
		canManage := CanManage(actor, rec)
		out = append(out, s.recordToToolDTO(rec, canManage, actor != nil && actor.IsAdmin))
	}
	return out, nil
}

// GetTool returns one tool if actor can view it, attaching detailed stats only when actor can manage it.
func (s *Service) GetTool(slug string, actor *auth.Actor) (*ToolDTO, error) {
	rec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	if !CanView(actor, rec) {
		return nil, ErrForbidden
	}
	canManage := CanManage(actor, rec)
	dto := s.recordToToolDTO(rec, canManage, actor != nil && actor.IsAdmin)
	return &dto, nil
}

// RequireManage verifies that actor owns the tool or is an admin.
func (s *Service) RequireManage(slug string, actor *auth.Actor) (*core.Record, error) {
	rec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	if !CanManage(actor, rec) {
		return nil, ErrForbidden
	}
	return rec, nil
}

// FindToolRecord loads the raw PocketBase record for a tool slug.
func (s *Service) FindToolRecord(slug string) (*core.Record, error) {
	return s.app.FindFirstRecordByFilter(schema.ColTools, "slug = {:slug}", dbx.Params{"slug": strings.ToLower(strings.TrimSpace(slug))})
}

// Publish creates a new immutable version for an existing or brand-new tool.
func (s *Service) Publish(in PublishInput, actor *auth.Actor) (*ToolDTO, *VersionDTO, error) {
	slug, err := NormalizeSlug(in.Slug)
	if err != nil {
		return nil, nil, err
	}

	var ingest *cas.IngestResult
	sourceType := in.SourceType
	switch {
	case len(in.ZIPBytes) > 0:
		ingest, err = s.cas.IngestZIP(in.ZIPBytes)
		if sourceType == "" {
			sourceType = "zip"
		}
	case len(in.HTMLBytes) > 0:
		ingest, err = s.cas.IngestHTML(in.HTMLBytes)
		if sourceType == "" {
			sourceType = "html"
		}
	default:
		return nil, nil, errors.New("either HTML content or ZIP archive must be provided")
	}
	if err != nil {
		return nil, nil, err
	}

	externalURLs := scanner.ScanExternalURLs(ingest.TextBlobs)
	securityWarnings := scanner.ScanSecurityWarnings(ingest.TextBlobs)
	toolsCol, err := s.app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		return nil, nil, err
	}
	versionsCol, err := s.app.FindCollectionByNameOrId(schema.ColVersions)
	if err != nil {
		return nil, nil, err
	}

	if actor != nil {
		_, _ = s.EnsureUserProfile(actor, "")
	}

	toolRec, err := s.FindToolRecord(slug)
	isNew := false
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}
		if actor != nil && !actor.IsAdmin {
			quota, qErr := s.ResolveUserQuota(actor)
			if qErr != nil {
				return nil, nil, qErr
			}
			if !quota.IsUnlimited && quota.MaxTools > 0 && quota.UsedTools >= quota.MaxTools {
				return nil, nil, fmt.Errorf("%w: 当前最多允许创建 %d 个应用，请删除旧应用或联系管理员扩容", ErrQuotaExceeded, quota.MaxTools)
			}
		}
		isNew = true
		toolRec = core.NewRecord(toolsCol)
		toolRec.Set("slug", slug)
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = slug
		}
		toolRec.Set("name", name)
		toolRec.Set("description", strings.TrimSpace(in.Description))
		cat := strings.TrimSpace(in.Category)
		if cat == "" {
			cat = "效率工具"
		}
		toolRec.Set("category", cat)
		if actor != nil {
			toolRec.Set("owner_id", actor.ID)
			ownerName := strings.TrimSpace(actor.Name)
			if ownerName == "" {
				ownerName = actor.Email
			}
			toolRec.Set("owner_name", ownerName)
			toolRec.Set("owner_email", actor.Email)
		}
		vis := in.Visibility
		if vis != "private" {
			vis = "public"
		}
		toolRec.Set("visibility", vis)
		strict := true
		if in.StrictCSP != nil {
			strict = *in.StrictCSP
		}
		if actor != nil && !actor.IsAdmin {
			strict = true
		}
		toolRec.Set("strict_csp", strict)
		allowCDN := false
		if in.AllowExternalCDN != nil {
			allowCDN = *in.AllowExternalCDN
		}
		toolRec.Set("allow_external_cdn", allowCDN)
		toolRec.Set("data_readonly", false)
		toolRec.Set("lifecycle_status", LifecycleActive)
		toolRec.Set("allow_remix", false)
		seoNoIndex := false
		if in.AllowIndex != nil {
			seoNoIndex = !*in.AllowIndex
		}
		toolRec.Set("seo_noindex", seoNoIndex)
		pinned := false
		if in.Pinned != nil && (actor == nil || actor.IsAdmin) {
			pinned = *in.Pinned
		}
		toolRec.Set("pinned", pinned)
		toolRec.Set("active_version", 0)
		toolRec.Set("latest_version", 0)
		if err := applyPasscode(toolRec, slug, in.Passcode); err != nil {
			return nil, nil, err
		}
		if err := s.app.Save(toolRec); err != nil {
			return nil, nil, err
		}
	} else {
		if actor != nil && !CanManage(actor, toolRec) {
			return nil, nil, fmt.Errorf("%w: 访问路径 %s 已被其他成员使用，请更换一个新的 slug", ErrForbidden, slug)
		}
	}

	nextVersion := toolRec.GetInt("latest_version") + 1
	if !isNew {
		if n := strings.TrimSpace(in.Name); n != "" {
			toolRec.Set("name", n)
		}
		if d := strings.TrimSpace(in.Description); d != "" {
			toolRec.Set("description", d)
		}
		if c := strings.TrimSpace(in.Category); c != "" {
			toolRec.Set("category", c)
		}
		if in.Visibility == "public" || in.Visibility == "private" {
			toolRec.Set("visibility", in.Visibility)
		}
		if in.StrictCSP != nil {
			if actor != nil && !actor.IsAdmin {
				toolRec.Set("strict_csp", true)
			} else {
				toolRec.Set("strict_csp", *in.StrictCSP)
			}
		}
		if in.AllowExternalCDN != nil {
			toolRec.Set("allow_external_cdn", *in.AllowExternalCDN)
		}
		if in.AllowIndex != nil {
			toolRec.Set("seo_noindex", !*in.AllowIndex)
		}
		if in.Pinned != nil && (actor == nil || actor.IsAdmin) {
			toolRec.Set("pinned", *in.Pinned)
		}
		if err := applyPasscode(toolRec, slug, in.Passcode); err != nil {
			return nil, nil, err
		}
	}

	verRec := core.NewRecord(versionsCol)
	verRec.Set("tool", toolRec.Id)
	verRec.Set("tool_slug", slug)
	verRec.Set("version", nextVersion)
	verRec.Set("entry_file", ingest.EntryFile)
	changelog := strings.TrimSpace(in.Changelog)
	if changelog == "" {
		changelog = fmt.Sprintf("发布版本 v%d", nextVersion)
	}
	verRec.Set("changelog", changelog)
	verRec.Set("source_type", sourceType)
	verRec.Set("bundle_hash", ingest.BundleHash)
	verRec.Set("file_count", ingest.FileCount)
	verRec.Set("total_bytes", ingest.TotalBytes)
	verRec.Set("manifest", ingest.Manifest)
	verRec.Set("external_urls", externalURLs)
	verRec.Set("security_warnings", securityWarnings)
	if err := s.app.Save(verRec); err != nil {
		return nil, nil, err
	}

	toolRec.Set("latest_version", nextVersion)
	if in.Activate || toolRec.GetInt("active_version") == 0 {
		toolRec.Set("active_version", nextVersion)
	}
	if err := s.app.Save(toolRec); err != nil {
		return nil, nil, err
	}

	if actor != nil && !actor.IsAdmin {
		if quota, qErr := s.ResolveUserQuota(actor); qErr == nil && quota.MaxVersions > 0 {
			_ = s.PruneOldVersions(slug, toolRec.GetInt("active_version"), quota.MaxVersions)
		}
	}

	canManage := actor == nil || CanManage(actor, toolRec)
	toolDTO := s.recordToToolDTO(toolRec, canManage, actor != nil && actor.IsAdmin)
	verDTO := recordToVersionDTO(verRec, toolRec.GetInt("active_version"), true)
	return &toolDTO, &verDTO, nil
}

// ListVersions returns all versions of a tool ordered newest first (requires manage access).
func (s *Service) ListVersions(slug string, actor *auth.Actor) ([]VersionDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	activeVer := toolRec.GetInt("active_version")
	records, err := s.app.FindRecordsByFilter(
		schema.ColVersions,
		"tool_slug = {:slug}",
		"-version",
		200,
		0,
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return nil, err
	}
	viewsByVer, openFBByVer := s.versionStatsMap(normSlug)
	out := make([]VersionDTO, 0, len(records))
	for _, r := range records {
		dto := recordToVersionDTO(r, activeVer, false)
		dto.ViewsTotal = viewsByVer[dto.Version]
		dto.OpenFeedbackCount = openFBByVer[dto.Version]
		out = append(out, dto)
	}
	return out, nil
}

// GetVersion returns one version record for a tool (version <= 0 means active version).
func (s *Service) GetVersion(slug string, version int) (*core.Record, *core.Record, error) {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, nil, err
	}
	targetVer := version
	if targetVer <= 0 {
		targetVer = toolRec.GetInt("active_version")
	}
	if targetVer <= 0 {
		return nil, nil, sql.ErrNoRows
	}
	verRec, err := s.app.FindFirstRecordByFilter(
		schema.ColVersions,
		"tool_slug = {:slug} && version = {:ver}",
		dbx.Params{"slug": toolRec.GetString("slug"), "ver": targetVer},
	)
	if err != nil {
		return nil, nil, err
	}
	return toolRec, verRec, nil
}

// ActivateVersion switches the active version pointer (for promotion or rollback).
func (s *Service) ActivateVersion(slug string, version int, actor *auth.Actor) (*ToolDTO, error) {
	if _, err := s.RequireManage(slug, actor); err != nil {
		return nil, err
	}
	toolRec, verRec, err := s.GetVersion(slug, version)
	if err != nil {
		return nil, err
	}
	toolRec.Set("active_version", verRec.GetInt("version"))
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

// UpdateTool updates metadata and security toggles for a tool.
func (s *Service) UpdateTool(slug string, in UpdateToolInput, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		toolRec.Set("name", strings.TrimSpace(*in.Name))
	}
	if in.Description != nil {
		toolRec.Set("description", strings.TrimSpace(*in.Description))
	}
	if in.Category != nil && strings.TrimSpace(*in.Category) != "" {
		toolRec.Set("category", strings.TrimSpace(*in.Category))
	}
	if in.Visibility != nil && (*in.Visibility == "public" || *in.Visibility == "private") {
		toolRec.Set("visibility", *in.Visibility)
	}
	if in.StrictCSP != nil {
		if !*in.StrictCSP && (actor == nil || !actor.IsAdmin) {
			return nil, fmt.Errorf("%w: 只有管理员可以关闭严格 CSP 防护", ErrForbidden)
		}
		toolRec.Set("strict_csp", *in.StrictCSP)
	}
	if in.AllowExternalCDN != nil {
		toolRec.Set("allow_external_cdn", *in.AllowExternalCDN)
	}
	if in.DataReadOnly != nil {
		toolRec.Set("data_readonly", *in.DataReadOnly)
	}
	if in.AllowRemix != nil {
		toolRec.Set("allow_remix", *in.AllowRemix)
	}
	if in.AllowIndex != nil {
		toolRec.Set("seo_noindex", !*in.AllowIndex)
	}
	if in.Pinned != nil {
		if actor == nil || !actor.IsAdmin {
			return nil, fmt.Errorf("%w: 只有管理员可以置顶应用", ErrForbidden)
		}
		toolRec.Set("pinned", *in.Pinned)
	}
	if err := applyPasscode(toolRec, toolRec.GetString("slug"), in.Passcode); err != nil {
		return nil, err
	}
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

func applyPasscode(toolRec *core.Record, slug string, passcodePtr *string) error {
	if passcodePtr == nil {
		return nil
	}
	p := strings.TrimSpace(*passcodePtr)
	if p == "" {
		toolRec.Set("access_code_hash", "")
		return nil
	}
	n := utf8.RuneCountInString(p)
	if n < 4 || n > 32 {
		return errors.New("访问密码长度需在 4 到 32 个字符之间")
	}
	toolRec.Set("access_code_hash", token.HashPasscode(slug, p))
	return nil
}

// DeleteTool deletes a tool, its versions (via cascade), KV/table data, analytics, and feedback.
func (s *Service) DeleteTool(slug string, actor *auth.Actor) error {
	return s.DeleteToolWithOptions(slug, actor, false)
}

func (s *Service) deleteRecordsByToolSlug(collectionName, normSlug string) {
	if rows, err := s.app.FindRecordsByFilter(collectionName, "tool_slug = {:slug}", "", 10000, 0, dbx.Params{"slug": normSlug}); err == nil {
		for _, r := range rows {
			_ = s.app.Delete(r)
		}
	}
}

func (s *Service) recordToToolDTO(rec *core.Record, canManage bool, includeOwnerEmail bool) ToolDTO {
	slug := rec.GetString("slug")
	activeVer := rec.GetInt("active_version")
	ownerName := rec.GetString("owner_name")
	if ownerName == "" {
		ownerName = "兔贝官方"
	}
	dto := ToolDTO{
		ID:               rec.Id,
		Slug:             slug,
		Name:             rec.GetString("name"),
		Description:      rec.GetString("description"),
		Category:         rec.GetString("category"),
		OwnerID:          rec.GetString("owner_id"),
		OwnerName:        ownerName,
		CanManage:        canManage,
		ActiveVersion:    activeVer,
		LatestVersion:    rec.GetInt("latest_version"),
		Visibility:       rec.GetString("visibility"),
		HasPasscode:      rec.GetString("access_code_hash") != "",
		Pinned:           rec.GetBool("pinned"),
		StrictCSP:        rec.GetBool("strict_csp"),
		AllowExternalCDN: rec.GetBool("allow_external_cdn"),
		DataReadOnly:     rec.GetBool("data_readonly"),
		LifecycleStatus:  EffectiveLifecycle(rec),
		SunsetAt:         rec.GetString("sunset_at"),
		SunsetNotice:     rec.GetString("sunset_notice"),
		RedirectURL:      rec.GetString("redirect_url"),
		AllowRemix:       rec.GetBool("allow_remix"),
		AllowIndex:       !rec.GetBool("seo_noindex"),
		Created:          rec.GetDateTime("created").String(),
		Updated:          rec.GetDateTime("updated").String(),
	}
	if includeOwnerEmail {
		dto.OwnerEmail = rec.GetString("owner_email")
	}

	if activeVer > 0 {
		if verRec, err := s.app.FindFirstRecordByFilter(schema.ColVersions, "tool_slug = {:slug} && version = {:ver}", dbx.Params{"slug": slug, "ver": activeVer}); err == nil {
			var urls []string
			_ = verRec.UnmarshalJSONField("external_urls", &urls)
			dto.ExternalURLCount = len(urls)

			var warnings []scanner.SecurityWarning
			_ = verRec.UnmarshalJSONField("security_warnings", &warnings)
			dto.SecurityWarningCount = len(warnings)

			if canManage {
				dto.ExternalURLs = urls
				if len(warnings) > 0 {
					dto.SecurityWarnings = warnings
				}
			}
		}
	}

	if canManage {
		if versions, err := s.app.FindRecordsByFilter(schema.ColVersions, "tool_slug = {:slug}", "", 500, 0, dbx.Params{"slug": slug}); err == nil {
			dto.VersionCount = len(versions)
		}
		if tables, err := s.ListTables(slug); err == nil {
			dto.TableCount = len(tables)
			for _, t := range tables {
				dto.RowCount += t.RowCount
			}
		}
		if kvs, err := s.ListKV(slug); err == nil {
			dto.KVCount = len(kvs)
		}
		summary := s.toolSummary(slug, 7)
		dto.Views7d = summary.views
		dto.UV7d = summary.uv
		dto.Interactions7d = summary.interactions
		dto.OpenFeedbackCount = summary.openFeedback
	}
	return dto
}

func recordToVersionDTO(rec *core.Record, activeVersion int, includeManifest bool) VersionDTO {
	var urls []string
	_ = rec.UnmarshalJSONField("external_urls", &urls)
	if urls == nil {
		urls = []string{}
	}
	var warnings []scanner.SecurityWarning
	_ = rec.UnmarshalJSONField("security_warnings", &warnings)
	if warnings == nil {
		warnings = []scanner.SecurityWarning{}
	}
	dto := VersionDTO{
		ID:               rec.Id,
		ToolSlug:         rec.GetString("tool_slug"),
		Version:          rec.GetInt("version"),
		EntryFile:        rec.GetString("entry_file"),
		Changelog:        rec.GetString("changelog"),
		SourceType:       rec.GetString("source_type"),
		BundleHash:       rec.GetString("bundle_hash"),
		FileCount:        rec.GetInt("file_count"),
		TotalBytes:       int64(rec.GetInt("total_bytes")),
		ExternalURLs:     urls,
		SecurityWarnings: warnings,
		IsActive:         rec.GetInt("version") == activeVersion,
		Created:          rec.GetDateTime("created").String(),
	}
	if includeManifest {
		var manifest map[string]cas.FileEntry
		_ = rec.UnmarshalJSONField("manifest", &manifest)
		dto.Manifest = manifest
	}
	return dto
}

// ParseManifest extracts the file manifest from a version record.
func ParseManifest(verRec *core.Record) (map[string]cas.FileEntry, error) {
	manifest := make(map[string]cas.FileEntry)
	if err := verRec.UnmarshalJSONField("manifest", &manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}

// TouchTokenLastUsed updates last_used_at timestamp on an API token record.
func (s *Service) TouchTokenLastUsed(rec *core.Record) {
	rec.Set("last_used_at", time.Now().UTC().Format(time.RFC3339))
	_ = s.app.Save(rec)
}
