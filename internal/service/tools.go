package service

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/scanner"
	"github.com/Sivan757/toolbay/internal/schema"
)

var slugRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,79}$`)

// ToolDTO represents tool metadata returned by ToolBay APIs.
type ToolDTO struct {
	ID               string   `json:"id"`
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	Category         string   `json:"category"`
	ActiveVersion    int      `json:"active_version"`
	LatestVersion    int      `json:"latest_version"`
	Visibility       string   `json:"visibility"`
	StrictCSP        bool     `json:"strict_csp"`
	AllowExternalCDN bool     `json:"allow_external_cdn"`
	DataReadOnly     bool     `json:"data_readonly"`
	ExternalURLs     []string `json:"external_urls,omitempty"`
	ExternalURLCount int      `json:"external_url_count"`
	VersionCount     int      `json:"version_count,omitempty"`
	TableCount       int      `json:"table_count,omitempty"`
	RowCount         int      `json:"row_count,omitempty"`
	KVCount          int      `json:"kv_count,omitempty"`
	Created          string   `json:"created"`
	Updated          string   `json:"updated"`
}

// VersionDTO represents an immutable published bundle version.
type VersionDTO struct {
	ID           string                   `json:"id"`
	ToolSlug     string                   `json:"tool_slug"`
	Version      int                      `json:"version"`
	EntryFile    string                   `json:"entry_file"`
	Changelog    string                   `json:"changelog"`
	SourceType   string                   `json:"source_type"`
	BundleHash   string                   `json:"bundle_hash"`
	FileCount    int                      `json:"file_count"`
	TotalBytes   int64                    `json:"total_bytes"`
	Manifest     map[string]cas.FileEntry `json:"manifest,omitempty"`
	ExternalURLs []string                 `json:"external_urls"`
	IsActive     bool                     `json:"is_active"`
	Created      string                   `json:"created"`
}

// PublishInput captures HTML or ZIP publish parameters.
type PublishInput struct {
	Slug             string
	Name             string
	Description      string
	Category         string
	Changelog        string
	Visibility       string
	StrictCSP        *bool
	AllowExternalCDN *bool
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
	StrictCSP        *bool   `json:"strict_csp"`
	AllowExternalCDN *bool   `json:"allow_external_cdn"`
	DataReadOnly     *bool   `json:"data_readonly"`
}

// Service coordinates ToolBay tools, immutable versions, data tables, and tokens.
type Service struct {
	app core.App
	cas *cas.Store
}

// New creates a ToolBay Service.
func New(app core.App, casStore *cas.Store) *Service {
	return &Service{app: app, cas: casStore}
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

// ListTools returns tools; if publicOnly is true, private tools are filtered out.
func (s *Service) ListTools(publicOnly bool) ([]ToolDTO, error) {
	filter := ""
	if publicOnly {
		filter = "visibility = 'public'"
	}
	records, err := s.app.FindRecordsByFilter(schema.ColTools, filter, "-updated", 200, 0)
	if err != nil {
		return nil, err
	}

	out := make([]ToolDTO, 0, len(records))
	for _, rec := range records {
		dto := s.recordToToolDTO(rec, !publicOnly)
		out = append(out, dto)
	}
	return out, nil
}

// GetTool returns one tool with full details and data/version stats.
func (s *Service) GetTool(slug string) (*ToolDTO, error) {
	rec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	dto := s.recordToToolDTO(rec, true)
	return &dto, nil
}

// FindToolRecord loads the raw PocketBase record for a tool slug.
func (s *Service) FindToolRecord(slug string) (*core.Record, error) {
	return s.app.FindFirstRecordByFilter(schema.ColTools, "slug = {:slug}", dbx.Params{"slug": strings.ToLower(strings.TrimSpace(slug))})
}

// Publish creates a new immutable version for an existing or brand-new tool.
func (s *Service) Publish(in PublishInput) (*ToolDTO, *VersionDTO, error) {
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
	toolsCol, err := s.app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		return nil, nil, err
	}
	versionsCol, err := s.app.FindCollectionByNameOrId(schema.ColVersions)
	if err != nil {
		return nil, nil, err
	}

	toolRec, err := s.FindToolRecord(slug)
	isNew := false
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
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
		vis := in.Visibility
		if vis != "private" {
			vis = "public"
		}
		toolRec.Set("visibility", vis)
		strict := true
		if in.StrictCSP != nil {
			strict = *in.StrictCSP
		}
		toolRec.Set("strict_csp", strict)
		allowCDN := false
		if in.AllowExternalCDN != nil {
			allowCDN = *in.AllowExternalCDN
		}
		toolRec.Set("allow_external_cdn", allowCDN)
		toolRec.Set("data_readonly", false)
		toolRec.Set("active_version", 0)
		toolRec.Set("latest_version", 0)
		if err := s.app.Save(toolRec); err != nil {
			return nil, nil, err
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
			toolRec.Set("strict_csp", *in.StrictCSP)
		}
		if in.AllowExternalCDN != nil {
			toolRec.Set("allow_external_cdn", *in.AllowExternalCDN)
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

	toolDTO := s.recordToToolDTO(toolRec, true)
	verDTO := recordToVersionDTO(verRec, toolRec.GetInt("active_version"), true)
	return &toolDTO, &verDTO, nil
}

// ListVersions returns all versions of a tool ordered newest first.
func (s *Service) ListVersions(slug string) ([]VersionDTO, error) {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	activeVer := toolRec.GetInt("active_version")
	records, err := s.app.FindRecordsByFilter(
		schema.ColVersions,
		"tool_slug = {:slug}",
		"-version",
		200,
		0,
		dbx.Params{"slug": toolRec.GetString("slug")},
	)
	if err != nil {
		return nil, err
	}
	out := make([]VersionDTO, 0, len(records))
	for _, r := range records {
		out = append(out, recordToVersionDTO(r, activeVer, false))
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
func (s *Service) ActivateVersion(slug string, version int) (*ToolDTO, error) {
	toolRec, verRec, err := s.GetVersion(slug, version)
	if err != nil {
		return nil, err
	}
	toolRec.Set("active_version", verRec.GetInt("version"))
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	dto := s.recordToToolDTO(toolRec, true)
	return &dto, nil
}

// UpdateTool updates metadata and security toggles for a tool.
func (s *Service) UpdateTool(slug string, in UpdateToolInput) (*ToolDTO, error) {
	toolRec, err := s.FindToolRecord(slug)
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
		toolRec.Set("strict_csp", *in.StrictCSP)
	}
	if in.AllowExternalCDN != nil {
		toolRec.Set("allow_external_cdn", *in.AllowExternalCDN)
	}
	if in.DataReadOnly != nil {
		toolRec.Set("data_readonly", *in.DataReadOnly)
	}
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	dto := s.recordToToolDTO(toolRec, true)
	return &dto, nil
}

// DeleteTool deletes a tool, its versions (via cascade), and its KV/table data.
func (s *Service) DeleteTool(slug string) error {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return err
	}
	normSlug := toolRec.GetString("slug")

	if kvRows, err := s.app.FindRecordsByFilter(schema.ColKV, "tool_slug = {:slug}", "", 10000, 0, dbx.Params{"slug": normSlug}); err == nil {
		for _, r := range kvRows {
			_ = s.app.Delete(r)
		}
	}
	if dataRows, err := s.app.FindRecordsByFilter(schema.ColRows, "tool_slug = {:slug}", "", 10000, 0, dbx.Params{"slug": normSlug}); err == nil {
		for _, r := range dataRows {
			_ = s.app.Delete(r)
		}
	}
	return s.app.Delete(toolRec)
}

func (s *Service) recordToToolDTO(rec *core.Record, includeDetails bool) ToolDTO {
	slug := rec.GetString("slug")
	activeVer := rec.GetInt("active_version")
	dto := ToolDTO{
		ID:               rec.Id,
		Slug:             slug,
		Name:             rec.GetString("name"),
		Description:      rec.GetString("description"),
		Category:         rec.GetString("category"),
		ActiveVersion:    activeVer,
		LatestVersion:    rec.GetInt("latest_version"),
		Visibility:       rec.GetString("visibility"),
		StrictCSP:        rec.GetBool("strict_csp"),
		AllowExternalCDN: rec.GetBool("allow_external_cdn"),
		DataReadOnly:     rec.GetBool("data_readonly"),
		Created:          rec.GetDateTime("created").String(),
		Updated:          rec.GetDateTime("updated").String(),
	}

	if activeVer > 0 {
		if verRec, err := s.app.FindFirstRecordByFilter(schema.ColVersions, "tool_slug = {:slug} && version = {:ver}", dbx.Params{"slug": slug, "ver": activeVer}); err == nil {
			var urls []string
			_ = verRec.UnmarshalJSONField("external_urls", &urls)
			dto.ExternalURLCount = len(urls)
			if includeDetails {
				dto.ExternalURLs = urls
			}
		}
	}

	if includeDetails {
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
	}
	return dto
}

func recordToVersionDTO(rec *core.Record, activeVersion int, includeManifest bool) VersionDTO {
	var urls []string
	_ = rec.UnmarshalJSONField("external_urls", &urls)
	if urls == nil {
		urls = []string{}
	}
	dto := VersionDTO{
		ID:           rec.Id,
		ToolSlug:     rec.GetString("tool_slug"),
		Version:      rec.GetInt("version"),
		EntryFile:    rec.GetString("entry_file"),
		Changelog:    rec.GetString("changelog"),
		SourceType:   rec.GetString("source_type"),
		BundleHash:   rec.GetString("bundle_hash"),
		FileCount:    rec.GetInt("file_count"),
		TotalBytes:   int64(rec.GetInt("total_bytes")),
		ExternalURLs: urls,
		IsActive:     rec.GetInt("version") == activeVersion,
		Created:      rec.GetDateTime("created").String(),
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
