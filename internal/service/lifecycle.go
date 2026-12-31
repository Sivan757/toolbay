package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/scanner"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	LifecycleActive     = "active"
	LifecycleArchived   = "archived"
	LifecycleSunsetting = "sunsetting"
	LifecycleOffline    = "offline"
)

// SetLifecycleInput captures lifecycle transition parameters for a tool.
type SetLifecycleInput struct {
	Status       string  `json:"status"`
	GraceDays    int     `json:"grace_days"`
	SunsetNotice *string `json:"sunset_notice"`
	RedirectURL  *string `json:"redirect_url"`
	AllowRemix   *bool   `json:"allow_remix"`
}

// RemixInput captures parameters for remixing an existing tool into a new slug.
type RemixInput struct {
	NewSlug     string `json:"new_slug"`
	Name        string `json:"name"`
	Visibility  string `json:"visibility"`
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// EffectiveLifecycle computes the current lifecycle status, lazily transitioning expired sunsetting tools to offline.
func EffectiveLifecycle(rec *core.Record) string {
	if rec == nil {
		return LifecycleActive
	}
	status := strings.ToLower(strings.TrimSpace(rec.GetString("lifecycle_status")))
	switch status {
	case LifecycleArchived, LifecycleOffline, LifecycleActive:
		return status
	case LifecycleSunsetting:
		rawSunset := strings.TrimSpace(rec.GetString("sunset_at"))
		if rawSunset != "" {
			if sunsetTime, err := time.Parse(time.RFC3339, rawSunset); err == nil {
				if !time.Now().UTC().Before(sunsetTime.UTC()) {
					return LifecycleOffline
				}
			}
		}
		return LifecycleSunsetting
	default:
		return LifecycleActive
	}
}

// HasActiveUsage reports whether the tool has stored data or notable recent visitor traffic.
func (s *CatalogService) HasActiveUsage(slug string) (bool, error) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	rowCount, err := s.app.CountRecords(schema.ColRows, dbx.HashExp{"tool_slug": norm})
	if err != nil {
		return false, err
	}
	if rowCount > 0 {
		return true, nil
	}
	kvCount, err := s.app.CountRecords(schema.ColKV, dbx.HashExp{"tool_slug": norm})
	if err != nil {
		return false, err
	}
	if kvCount > 0 {
		return true, nil
	}
	return s.svc.toolSummary(norm, 7).uv > 2, nil
}

// SetLifecycle transitions a tool's lifecycle status and updates notice, redirect URL, and remix permission.
func (s *CatalogService) SetLifecycle(slug string, in SetLifecycleInput, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")

	status := strings.ToLower(strings.TrimSpace(in.Status))
	switch status {
	case LifecycleActive, LifecycleArchived, LifecycleSunsetting, LifecycleOffline:
	default:
		return nil, fmt.Errorf("%w: 无效的生命周期状态，仅支持 active / archived / sunsetting / offline", ErrValidation)
	}
	if (status == LifecycleSunsetting || status == LifecycleOffline) && !s.svc.CanDeleteTool(actor, toolRec) {
		return nil, fmt.Errorf("%w: 仅应用创建者、工作空间管理员或平台管理员可设置下线生命周期", ErrForbidden)
	}

	if in.RedirectURL != nil {
		rawURL := strings.TrimSpace(*in.RedirectURL)
		if rawURL != "" {
			if utf8.RuneCountInString(rawURL) > 500 || len(rawURL) > 500 {
				return nil, fmt.Errorf("%w: 迁移地址长度不能超过 500 个字符", ErrValidation)
			}
			u, parseErr := url.Parse(rawURL)
			if parseErr != nil || (!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) || strings.TrimSpace(u.Host) == "" {
				return nil, fmt.Errorf("%w: 迁移地址必须是有效的 http:// 或 https:// 链接", ErrValidation)
			}
		}
		toolRec.Set("redirect_url", rawURL)
	}

	if in.SunsetNotice != nil {
		notice := strings.TrimSpace(*in.SunsetNotice)
		if utf8.RuneCountInString(notice) > 500 {
			return nil, fmt.Errorf("%w: 下线公告不能超过 500 个字符", ErrValidation)
		}
		toolRec.Set("sunset_notice", notice)
	}

	if in.AllowRemix != nil {
		toolRec.Set("allow_remix", *in.AllowRemix)
	}

	switch status {
	case LifecycleActive:
		toolRec.Set("lifecycle_status", LifecycleActive)
		toolRec.Set("sunset_at", "")
	case LifecycleArchived:
		toolRec.Set("lifecycle_status", LifecycleArchived)
		toolRec.Set("sunset_at", "")
	case LifecycleSunsetting:
		days := in.GraceDays
		if days == 0 {
			days = 7
		}
		if days < 1 || days > 30 {
			return nil, fmt.Errorf("%w: 下线冷静期天数需在 1 到 30 天之间", ErrValidation)
		}
		toolRec.Set("lifecycle_status", LifecycleSunsetting)
		toolRec.Set("sunset_at", time.Now().UTC().Add(time.Duration(days)*24*time.Hour).Format(time.RFC3339))
	case LifecycleOffline:
		if actor != nil && !actor.IsAdmin && EffectiveLifecycle(toolRec) != LifecycleOffline {
			used, uErr := s.HasActiveUsage(normSlug)
			if uErr != nil {
				return nil, uErr
			}
			if used {
				return nil, ErrSunsetRequired
			}
		}
		toolRec.Set("lifecycle_status", LifecycleOffline)
		if strings.TrimSpace(toolRec.GetString("sunset_at")) == "" {
			toolRec.Set("sunset_at", time.Now().UTC().Format(time.RFC3339))
		}
	}

	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

// DeleteToolWithOptions deletes a tool unless active usage requires a sunset grace period first.
func (s *CatalogService) DeleteToolWithOptions(slug string, actor *auth.Actor, force bool) error {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return err
	}
	if !s.svc.CanDeleteTool(actor, toolRec) {
		return ErrForbidden
	}
	normSlug := toolRec.GetString("slug")

	if actor != nil && !actor.IsAdmin && !force {
		if EffectiveLifecycle(toolRec) != LifecycleOffline {
			used, uErr := s.HasActiveUsage(normSlug)
			if uErr != nil {
				return uErr
			}
			if used {
				return ErrSunsetRequired
			}
		}
	}

	for _, col := range []string{
		schema.ColKV,
		schema.ColRows,
		schema.ColAnalyticsDaily,
		schema.ColAnalyticsVisitors,
		schema.ColAnalyticsProps,
		schema.ColFeedback,
		schema.ColBlobPackages,
		schema.ColBlobReleases,
		schema.ColVisitorGrants,
	} {
		s.deleteRecordsByToolSlug(col, normSlug)
		_, _ = s.app.DB().NewQuery("DELETE FROM " + col + " WHERE tool_id = {:tid}").Bind(dbx.Params{"tid": toolRec.Id}).Execute()
	}
	_, _ = s.app.DB().NewQuery("DELETE FROM " + schema.ColSlugRedirects + " WHERE tool_id = {:tid}").Bind(dbx.Params{"tid": toolRec.Id}).Execute()
	s.svc.invokeToolDeleteHook(toolRec.Id)
	if err := s.app.Delete(toolRec); err != nil {
		return err
	}
	s.svc.InvalidateRowCount(normSlug)
	s.BumpCatalogVersion()
	return nil
}

// RemixTool clones an opt-in source tool's active bundle into a brand-new independent tool owned by actor.
func (s *CatalogService) RemixTool(sourceSlug string, in RemixInput, actor *auth.Actor) (*ToolDTO, *VersionDTO, error) {
	if actor == nil {
		return nil, nil, fmt.Errorf("%w: 请先登录后再复刻应用", ErrForbidden)
	}

	sourceRec, srcVerRec, err := s.GetVersion(sourceSlug, 0)
	if err != nil {
		return nil, nil, err
	}

	if !sourceRec.GetBool("allow_remix") {
		return nil, nil, fmt.Errorf("%w: 作者未开放此应用的复刻权限", ErrForbidden)
	}
	if sourceRec.GetString("access_code_hash") != "" {
		return nil, nil, fmt.Errorf("%w: 口令保护的应用不支持直接复刻", ErrForbidden)
	}

	eff := EffectiveLifecycle(sourceRec)
	if sourceRec.GetString("visibility") != "public" && eff != LifecycleSunsetting && eff != LifecycleOffline && !s.svc.CanViewTool(actor, sourceRec) {
		return nil, nil, fmt.Errorf("%w: 无权复刻此私有应用", ErrForbidden)
	}

	newSlug, err := NormalizeSlug(in.NewSlug)
	if err != nil {
		return nil, nil, err
	}
	if _, findErr := s.FindToolRecord(newSlug); findErr == nil {
		return nil, nil, fmt.Errorf("%w: 该访问路径已被占用，请更换新的 slug", ErrValidation)
	} else if !errors.Is(findErr, sql.ErrNoRows) {
		return nil, nil, findErr
	}

	manifest, err := ParseManifest(srcVerRec)
	if err != nil {
		return nil, nil, err
	}
	var extURLs []string
	_ = srcVerRec.UnmarshalJSONField("external_urls", &extURLs)
	if extURLs == nil {
		extURLs = []string{}
	}
	var secWarnings []scanner.SecurityWarning
	_ = srcVerRec.UnmarshalJSONField("security_warnings", &secWarnings)
	if secWarnings == nil {
		secWarnings = []scanner.SecurityWarning{}
	}

	toolsCol, err := s.app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		return nil, nil, err
	}
	versionsCol, err := s.app.FindCollectionByNameOrId(schema.ColVersions)
	if err != nil {
		return nil, nil, err
	}

	_, _ = s.svc.EnsureUserProfile(actor, "")
	targetWorkspaceID, wsErr := s.resolvePublishTargetWorkspace(PublishInput{WorkspaceID: in.WorkspaceID}, actor)
	if wsErr != nil {
		return nil, nil, wsErr
	}
	if strings.TrimSpace(targetWorkspaceID) == "" {
		return nil, nil, fmt.Errorf("%w: 无法确定目标工作空间", ErrValidation)
	}
	if !actor.IsAdmin {
		quota, qErr := s.svc.ResolveWorkspaceQuota(targetWorkspaceID, actor)
		if qErr != nil {
			return nil, nil, qErr
		}
		if !quota.IsUnlimited && quota.MaxTools > 0 && quota.UsedTools >= quota.MaxTools {
			return nil, nil, fmt.Errorf("%w: 当前工作空间最多允许创建 %d 个应用，请删除旧应用或联系管理员扩容", ErrQuotaExceeded, quota.MaxTools)
		}
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		baseName := strings.TrimSpace(sourceRec.GetString("name"))
		if baseName == "" {
			baseName = sourceRec.GetString("slug")
		}
		name = baseName + " (复刻)"
	}

	vis := "private"
	if strings.ToLower(strings.TrimSpace(in.Visibility)) == "public" {
		vis = "public"
	}

	cat := NormalizeCategory(sourceRec.GetString("category"))
	if cat == "" {
		cat = DefaultCategory
	}

	ownerName := strings.TrimSpace(actor.Name)
	if ownerName == "" {
		ownerName = actor.Email
	}

	srcThumbHash := strings.TrimSpace(srcVerRec.GetString("thumbnail_hash"))
	srcThumbMime := strings.TrimSpace(srcVerRec.GetString("thumbnail_mime"))
	if srcThumbHash == "" {
		srcThumbHash = strings.TrimSpace(sourceRec.GetString("thumbnail_hash"))
		srcThumbMime = strings.TrimSpace(sourceRec.GetString("thumbnail_mime"))
	}

	newToolRec := core.NewRecord(toolsCol)
	newToolRec.Set("slug", newSlug)
	newToolRec.Set("name", name)
	newToolRec.Set("description", sourceRec.GetString("description"))
	newToolRec.Set("category", cat)
	newToolRec.Set("owner_id", actor.ID)
	newToolRec.Set("created_by", actor.ID)
	newToolRec.Set("owner_name", ownerName)
	newToolRec.Set("owner_email", actor.Email)
	if targetWorkspaceID != "" {
		newToolRec.Set("workspace_id", targetWorkspaceID)
	}
	newToolRec.Set("visibility", vis)
	newToolRec.Set("allow_remix", false)
	newToolRec.Set("lifecycle_status", LifecycleActive)
	newToolRec.Set("strict_csp", true)
	newToolRec.Set("allow_external_cdn", sourceRec.GetBool("allow_external_cdn"))
	newToolRec.Set("cross_origin_isolated", sourceRec.GetBool("cross_origin_isolated"))
	newToolRec.Set("allow_microphone", sourceRec.GetBool("allow_microphone"))
	newToolRec.Set("data_readonly", false)
	newToolRec.Set("pinned", false)
	newToolRec.Set("seo_noindex", false)
	if srcThumbHash != "" {
		newToolRec.Set("thumbnail_hash", srcThumbHash)
		newToolRec.Set("thumbnail_mime", srcThumbMime)
	}
	newToolRec.Set("active_version", 1)
	newToolRec.Set("latest_version", 1)
	if err := s.app.Save(newToolRec); err != nil {
		return nil, nil, err
	}

	newVerRec := core.NewRecord(versionsCol)
	newVerRec.Set("tool", newToolRec.Id)
	newVerRec.Set("tool_id", newToolRec.Id)
	newVerRec.Set("tool_slug", newSlug)
	newVerRec.Set("version", 1)
	newVerRec.Set("entry_file", srcVerRec.GetString("entry_file"))
	newVerRec.Set("changelog", fmt.Sprintf("复刻自 %s (v%d)", sourceRec.GetString("slug"), srcVerRec.GetInt("version")))
	newVerRec.Set("source_type", "remix")
	newVerRec.Set("bundle_hash", srcVerRec.GetString("bundle_hash"))
	newVerRec.Set("file_count", srcVerRec.GetInt("file_count"))
	newVerRec.Set("total_bytes", srcVerRec.GetInt("total_bytes"))
	newVerRec.Set("manifest", manifest)
	newVerRec.Set("external_urls", extURLs)
	newVerRec.Set("security_warnings", secWarnings)
	if srcThumbHash != "" {
		newVerRec.Set("thumbnail_hash", srcThumbHash)
		newVerRec.Set("thumbnail_mime", srcThumbMime)
	}
	setVersionPublisher(newVerRec, actor)
	if err := s.app.Save(newVerRec); err != nil {
		_ = s.app.Delete(newToolRec)
		return nil, nil, err
	}
	s.BumpCatalogVersion()

	toolDTO := s.recordToToolDTO(newToolRec, true, actor.IsAdmin)
	verDTO := s.versionRecordToDTO(newVerRec, 1, true)
	return &toolDTO, &verDTO, nil
}

// ExportFullBackupJSON exports all KV entries and virtual tables for a tool as indented JSON.
func (s *CatalogService) ExportFullBackupJSON(slug string) ([]byte, error) {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")

	kv, err := s.svc.ListKV(normSlug)
	if err != nil {
		return nil, err
	}
	if kv == nil {
		kv = []KVEntry{}
	}

	tablesSummary, err := s.svc.ListTables(normSlug)
	if err != nil {
		return nil, err
	}
	tablesMap := make(map[string][]RowDTO, len(tablesSummary))
	for _, t := range tablesSummary {
		rows, rErr := s.svc.ListRows(normSlug, t.Name, 5000)
		if rErr != nil {
			return nil, rErr
		}
		if rows == nil {
			rows = []RowDTO{}
		}
		tablesMap[t.Name] = rows
	}

	payload := map[string]any{
		"slug":             normSlug,
		"name":             toolRec.GetString("name"),
		"active_version":   toolRec.GetInt("active_version"),
		"lifecycle_status": EffectiveLifecycle(toolRec),
		"exported_at":      time.Now().UTC().Format(time.RFC3339),
		"kv":               kv,
		"tables":           tablesMap,
	}
	return json.MarshalIndent(payload, "", "  ")
}
