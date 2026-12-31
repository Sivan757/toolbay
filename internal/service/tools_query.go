package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/scanner"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	versionCacheTTL       = 3 * time.Second
	publicToolsCacheTTL   = 5 * time.Second
	maxVersionCacheItems  = 1024
	batchQuerySlugChunk   = 200
)

type cachedPublicToolsEntry struct {
	catalogVer uint64
	expiresAt  time.Time
	items      []ToolDTO
}

type cachedVersionEntry struct {
	catalogVer uint64
	expiresAt  time.Time
	toolRec    *core.Record
	verRec     *core.Record
	manifest   map[string]cas.FileEntry
}

type cachedToolEntry struct {
	catalogVer uint64
	expiresAt  time.Time
	toolRec    *core.Record
}

// CatalogVersion returns the monotonically increasing catalog mutation counter.
func (s *CatalogService) CatalogVersion() uint64 {
	if s == nil {
		return 0
	}
	v := s.catalogVersion.Load()
	if v == 0 {
		return 1
	}
	return v
}

// BumpCatalogVersion increments the catalog version and clears cached tool/version lookups.
func (s *CatalogService) BumpCatalogVersion() {
	if s == nil {
		return
	}
	s.catalogVersion.Add(1)
	s.versionCacheMu.Lock()
	if s.versionCache != nil {
		clear(s.versionCache)
	}
	s.versionCacheMu.Unlock()
	s.toolCacheMu.Lock()
	if s.toolCache != nil {
		clear(s.toolCache)
	}
	s.toolCacheMu.Unlock()
	s.publicToolsMu.Lock()
	s.publicToolsCache = nil
	s.publicToolsMu.Unlock()
}

// CanManage reports whether actor is allowed to mutate the given tool and inspect its data.
func CanManage(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil {
		return false
	}
	if !actor.AllowsSlug(toolRec.GetString("slug")) {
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
func (s *CatalogService) ListIndexableToolRecords() ([]*core.Record, error) {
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
func (s *CatalogService) ListTools(actor *auth.Actor, scope string) ([]ToolDTO, error) {
	return s.ListToolsWithWorkspace(actor, scope, "")
}

// ListToolsWithWorkspace returns tools visible to actor, optionally scoped to an explicit workspace ID or slug.
func (s *CatalogService) ListToolsWithWorkspace(actor *auth.Actor, scope string, workspaceRef string) ([]ToolDTO, error) {
	wsRef := strings.TrimSpace(workspaceRef)
	if wsRef != "" {
		ws, err := s.svc.FindWorkspaceRecord(wsRef)
		if err != nil {
			return nil, err
		}
		if actor != nil && !s.svc.CanViewWorkspace(actor, ws.Id) {
			return nil, ErrForbidden
		}
		filter := "workspace_id = {:ws}"
		if actor == nil {
			filter = "workspace_id = {:ws} && visibility = 'public'"
		}
		records, err := s.app.FindRecordsByFilter(schema.ColTools, filter, "-pinned,-updated", 200, 0, dbx.Params{"ws": ws.Id})
		if err != nil {
			return nil, err
		}
		filtered := make([]*core.Record, 0, len(records))
		canManageFlags := make([]bool, 0, len(records))
		for _, rec := range records {
			if actor != nil && !s.svc.CanViewTool(actor, rec) {
				continue
			}
			canManage := s.svc.CanManageTool(actor, rec)
			if scope == "mine" && actor != nil && !actor.IsAdmin && !canManage {
				continue
			}
			filtered = append(filtered, rec)
			canManageFlags = append(canManageFlags, canManage)
		}
		return s.buildToolDTOs(filtered, canManageFlags, actor != nil && actor.IsAdmin), nil
	}

	// Token constrained to a single workspace: enforce workspace boundary automatically.
	if actor != nil && strings.TrimSpace(actor.WorkspaceID) != "" {
		return s.ListToolsWithWorkspace(actor, scope, actor.WorkspaceID)
	}

	// Fast path: cache anonymous global public tool listing keyed by catalogVersion + short TTL.
	if actor == nil {
		curCatVer := s.CatalogVersion()
		now := time.Now()
		s.publicToolsMu.Lock()
		if s.publicToolsCache != nil && s.publicToolsCache.catalogVer == curCatVer && now.Before(s.publicToolsCache.expiresAt) {
			cp := make([]ToolDTO, len(s.publicToolsCache.items))
			copy(cp, s.publicToolsCache.items)
			s.publicToolsMu.Unlock()
			return cp, nil
		}
		s.publicToolsMu.Unlock()
	}

	var (
		filter string
		params dbx.Params
	)
	switch {
	case actor == nil:
		filter = "visibility = 'public'"
	case scope == "mine":
		wsIDs := s.svc.listMemberWorkspaceIDs(actor.ID)
		if len(wsIDs) == 0 {
			return []ToolDTO{}, nil
		}
		params = dbx.Params{}
		parts := make([]string, 0, len(wsIDs))
		for i, wid := range wsIDs {
			key := "ws" + strconv.Itoa(i)
			parts = append(parts, "workspace_id = {:"+key+"}")
			params[key] = wid
		}
		filter = strings.Join(parts, " || ")
	case actor.IsAdmin:
		filter = ""
	default:
		wsIDs := s.svc.listMemberWorkspaceIDs(actor.ID)
		parts := make([]string, 0, len(wsIDs)+1)
		parts = append(parts, "visibility = 'public'")
		if len(wsIDs) > 0 {
			params = dbx.Params{}
		}
		for i, wid := range wsIDs {
			key := "ws" + strconv.Itoa(i)
			parts = append(parts, "workspace_id = {:"+key+"}")
			params[key] = wid
		}
		filter = strings.Join(parts, " || ")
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

	filtered := make([]*core.Record, 0, len(records))
	canManageFlags := make([]bool, 0, len(records))
	for _, rec := range records {
		if actor != nil && actor.IsScopedToken() && scope == "mine" && !actor.AllowsSlug(rec.GetString("slug")) {
			continue
		}
		if actor != nil && !s.svc.CanViewTool(actor, rec) {
			continue
		}
		filtered = append(filtered, rec)
		canManageFlags = append(canManageFlags, s.svc.CanManageTool(actor, rec))
	}
	dtos := s.buildToolDTOs(filtered, canManageFlags, actor != nil && actor.IsAdmin)
	if actor == nil {
		curCatVer := s.CatalogVersion()
		cp := make([]ToolDTO, len(dtos))
		copy(cp, dtos)
		s.publicToolsMu.Lock()
		s.publicToolsCache = &cachedPublicToolsEntry{
			catalogVer: curCatVer,
			expiresAt:  time.Now().Add(publicToolsCacheTTL),
			items:      cp,
		}
		s.publicToolsMu.Unlock()
	}
	return dtos, nil
}

// GetTool returns one tool if actor can view it, attaching detailed stats only when actor can manage it.
func (s *CatalogService) GetTool(slug string, actor *auth.Actor) (*ToolDTO, error) {
	rec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	if !s.svc.CanViewTool(actor, rec) {
		return nil, ErrForbidden
	}
	canManage := s.svc.CanManageTool(actor, rec)
	dtos := s.buildToolDTOs([]*core.Record{rec}, []bool{canManage}, actor != nil && actor.IsAdmin)
	return &dtos[0], nil
}

// RequireView verifies that actor can view the tool (public, owner, workspace member, or admin).
func (s *CatalogService) RequireView(slug string, actor *auth.Actor) (*core.Record, error) {
	rec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	if !s.svc.CanViewTool(actor, rec) {
		return nil, ErrForbidden
	}
	return rec, nil
}

// RequireManage verifies that actor owns the tool, has developer+ role in its workspace, or is an admin.
func (s *CatalogService) RequireManage(slug string, actor *auth.Actor) (*core.Record, error) {
	rec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	if !s.svc.CanManageTool(actor, rec) {
		return nil, ErrForbidden
	}
	return rec, nil
}

// FindToolRecord loads the raw PocketBase record for a tool slug via direct parameterized SQL (no filter regex parsing).
func (s *CatalogService) FindToolRecord(slug string) (*core.Record, error) {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	rec := &core.Record{}
	if err := s.app.RecordQuery(schema.ColTools).AndWhere(dbx.HashExp{"slug": normSlug}).Limit(1).One(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// FindToolRecordCached loads a cloned tool record via the short-TTL, catalogVersion-invalidated cache.
// Use on hot read paths (sandbox runtime, data writes) that do not require an uncached transactional read.
func (s *CatalogService) FindToolRecordCached(slug string) (*core.Record, error) {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	curCatVer := s.CatalogVersion()
	now := time.Now()

	s.toolCacheMu.Lock()
	if s.toolCache != nil {
		if entry, ok := s.toolCache[normSlug]; ok {
			if entry.catalogVer == curCatVer && now.Before(entry.expiresAt) {
				cloned := entry.toolRec.Clone()
				s.toolCacheMu.Unlock()
				return cloned, nil
			}
			delete(s.toolCache, normSlug)
		}
	}
	s.toolCacheMu.Unlock()

	rec, err := s.FindToolRecord(normSlug)
	if err != nil {
		return nil, err
	}
	if s.CatalogVersion() == curCatVer {
		s.toolCacheMu.Lock()
		if s.toolCache == nil {
			s.toolCache = make(map[string]*cachedToolEntry)
		}
		if len(s.toolCache) >= maxVersionCacheItems {
			clear(s.toolCache)
		}
		s.toolCache[normSlug] = &cachedToolEntry{
			catalogVer: curCatVer,
			expiresAt:  time.Now().Add(versionCacheTTL),
			toolRec:    rec.Clone(),
		}
		s.toolCacheMu.Unlock()
	}
	return rec, nil
}

// ListVersions returns all versions of a tool ordered newest first (requires manage access).
func (s *CatalogService) ListVersions(slug string, actor *auth.Actor) ([]VersionDTO, error) {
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
	viewsByVer, openFBByVer := s.svc.versionStatsMap(normSlug)
	out := make([]VersionDTO, 0, len(records))
	for _, r := range records {
		dto := s.versionRecordToDTO(r, activeVer, false)
		dto.ViewsTotal = viewsByVer[dto.Version]
		dto.OpenFeedbackCount = openFBByVer[dto.Version]
		out = append(out, dto)
	}
	return out, nil
}

// GetVersion returns one version record for a tool (version <= 0 means active version).
func (s *CatalogService) GetVersion(slug string, version int) (*core.Record, *core.Record, error) {
	toolRec, verRec, _, err := s.getVersionCached(slug, version, false)
	return toolRec, verRec, err
}

// GetVersionAndManifest returns tool record, version record, and parsed manifest using the short-TTL version cache.
func (s *CatalogService) GetVersionAndManifest(slug string, version int) (*core.Record, *core.Record, map[string]cas.FileEntry, error) {
	return s.getVersionCached(slug, version, true)
}

func (s *CatalogService) getVersionCached(slug string, version int, withManifest bool) (*core.Record, *core.Record, map[string]cas.FileEntry, error) {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	cacheVer := version
	if cacheVer <= 0 {
		cacheVer = 0
	}
	cacheKey := normSlug + "\x00" + strconv.Itoa(cacheVer)
	curCatVer := s.CatalogVersion()
	now := time.Now()

	s.versionCacheMu.Lock()
	if s.versionCache != nil {
		if entry, ok := s.versionCache[cacheKey]; ok {
			if entry.catalogVer == curCatVer && now.Before(entry.expiresAt) {
				toolCopy := entry.toolRec.Clone()
				verCopy := entry.verRec.Clone()
				var manifestCopy map[string]cas.FileEntry
				if withManifest && entry.manifest != nil {
					manifestCopy = make(map[string]cas.FileEntry, len(entry.manifest))
					for k, v := range entry.manifest {
						manifestCopy[k] = v
					}
				}
				s.versionCacheMu.Unlock()
				return toolCopy, verCopy, manifestCopy, nil
			}
			delete(s.versionCache, cacheKey)
		}
	}
	s.versionCacheMu.Unlock()

	toolRec, err := s.FindToolRecordCached(normSlug)
	if err != nil {
		return nil, nil, nil, err
	}
	targetVer := version
	if targetVer <= 0 {
		targetVer = toolRec.GetInt("active_version")
	}
	if targetVer <= 0 {
		return nil, nil, nil, sql.ErrNoRows
	}
	verRec, err := s.app.FindFirstRecordByFilter(
		schema.ColVersions,
		"tool_slug = {:slug} && version = {:ver}",
		dbx.Params{"slug": toolRec.GetString("slug"), "ver": targetVer},
	)
	if err != nil {
		return nil, nil, nil, err
	}
	manifest, mErr := ParseManifest(verRec)
	if mErr != nil && withManifest {
		return nil, nil, nil, mErr
	}

	if s.CatalogVersion() == curCatVer {
		s.versionCacheMu.Lock()
		if s.versionCache == nil {
			s.versionCache = make(map[string]*cachedVersionEntry)
		}
		if len(s.versionCache) >= maxVersionCacheItems {
			clear(s.versionCache)
		}
		s.versionCache[cacheKey] = &cachedVersionEntry{
			catalogVer: curCatVer,
			expiresAt:  time.Now().Add(versionCacheTTL),
			toolRec:    toolRec.Clone(),
			verRec:     verRec.Clone(),
			manifest:   manifest,
		}
		s.versionCacheMu.Unlock()
	}

	var manifestCopy map[string]cas.FileEntry
	if withManifest && manifest != nil {
		manifestCopy = make(map[string]cas.FileEntry, len(manifest))
		for k, v := range manifest {
			manifestCopy[k] = v
		}
	}
	return toolRec, verRec, manifestCopy, nil
}

// ParseManifest extracts the file manifest from a version record.
func ParseManifest(verRec *core.Record) (map[string]cas.FileEntry, error) {
	manifest := make(map[string]cas.FileEntry)
	if err := verRec.UnmarshalJSONField("manifest", &manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}

func (s *CatalogService) recordToToolDTO(rec *core.Record, canManage bool, includeOwnerEmail bool) ToolDTO {
	dtos := s.buildToolDTOs([]*core.Record{rec}, []bool{canManage}, includeOwnerEmail)
	return dtos[0]
}

func countAPISpecActions(rawSpec string) (bool, int) {
	trimmed := strings.TrimSpace(rawSpec)
	if trimmed == "" || len(trimmed) > MaxAppAPISpecBytes {
		return false, 0
	}
	var header struct {
		Actions []json.RawMessage `json:"actions"`
	}
	if err := json.Unmarshal([]byte(trimmed), &header); err != nil || header.Actions == nil {
		return false, 0
	}
	return true, len(header.Actions)
}

type slugVersionPair struct {
	slug    string
	version int
}

type activeVersionMeta struct {
	externalURLs     []string
	securityWarnings []scanner.SecurityWarning
	thumbnailHash    string
}

type batchToolStats struct {
	activeMeta   map[string]activeVersionMeta
	versionCount map[string]int
	tableCount   map[string]int
	rowCount     map[string]int
	kvCount      map[string]int
	views7d      map[string]int
	uv7d         map[string]int
	interactions map[string]int
	openFeedback map[string]int
}

func (s *CatalogService) buildToolDTOs(records []*core.Record, canManageFlags []bool, includeOwnerEmail bool) []ToolDTO {
	if len(records) == 0 {
		return []ToolDTO{}
	}

	activePairs := make([]slugVersionPair, 0, len(records))
	manageSlugs := make([]string, 0, len(records))
	wsIDs := make([]string, 0, len(records))
	for i, rec := range records {
		slug := rec.GetString("slug")
		if activeVer := rec.GetInt("active_version"); activeVer > 0 {
			activePairs = append(activePairs, slugVersionPair{slug: slug, version: activeVer})
		}
		if i < len(canManageFlags) && canManageFlags[i] {
			manageSlugs = append(manageSlugs, slug)
		}
		if wsID := strings.TrimSpace(rec.GetString("workspace_id")); wsID != "" {
			wsIDs = append(wsIDs, wsID)
		}
	}

	stats := s.collectBatchToolStats(activePairs, manageSlugs)
	wsBriefs := s.svc.batchWorkspaceBriefs(wsIDs)
	out := make([]ToolDTO, len(records))
	for i, rec := range records {
		canManage := i < len(canManageFlags) && canManageFlags[i]
		dto := projectToolDTO(rec, canManage, includeOwnerEmail, stats)
		dto.CanonicalURL = s.svc.ResolveToolURL(dto.Slug)
		if dto.WorkspaceID != "" {
			if b, ok := wsBriefs[dto.WorkspaceID]; ok {
				dto.WorkspaceSlug = b.slug
				dto.WorkspaceName = b.name
			}
		}
		out[i] = dto
	}
	return out
}

func projectToolDTO(rec *core.Record, canManage bool, includeOwnerEmail bool, stats batchToolStats) ToolDTO {
	slug := rec.GetString("slug")
	activeVer := rec.GetInt("active_version")
	ownerName := rec.GetString("owner_name")
	if ownerName == "" {
		ownerName = "兔贝官方"
	}
	createdBy := strings.TrimSpace(rec.GetString("created_by"))
	if createdBy == "" {
		createdBy = rec.GetString("owner_id")
	}
	dto := ToolDTO{
		ID:               rec.Id,
		Slug:             slug,
		Name:             rec.GetString("name"),
		Description:      rec.GetString("description"),
		Category:         rec.GetString("category"),
		OwnerID:          rec.GetString("owner_id"),
		CreatedBy:        createdBy,
		OwnerName:        ownerName,
		WorkspaceID:      strings.TrimSpace(rec.GetString("workspace_id")),
		CanManage:        canManage,
		ActiveVersion:    activeVer,
		LatestVersion:    rec.GetInt("latest_version"),
		Visibility:       rec.GetString("visibility"),
		HasPasscode:      rec.GetString("access_code_hash") != "",
		Pinned:           rec.GetBool("pinned"),
		StrictCSP:           rec.GetBool("strict_csp"),
		AllowExternalCDN:    rec.GetBool("allow_external_cdn"),
		CrossOriginIsolated: rec.GetBool("cross_origin_isolated"),
		AllowMicrophone:     rec.GetBool("allow_microphone"),
		DataReadOnly:        rec.GetBool("data_readonly"),
		KVReadOnly:       rec.GetBool("kv_readonly"),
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
	if acl := ParseRecordTableACL(rec); len(acl) > 0 {
		dto.TableACL = acl
	}
	if pa := ParseRecordProxyAllow(rec); len(pa) > 0 {
		dto.ProxyAllow = pa
	}
	if ogHash := strings.TrimSpace(rec.GetString("og_image_hash")); ogHash != "" {
		dto.HasCustomOGImage = true
		if len(ogHash) > 8 {
			dto.OGImageTag = ogHash[:8]
		} else {
			dto.OGImageTag = ogHash
		}
	}
	if thumbHash := strings.TrimSpace(rec.GetString("thumbnail_hash")); thumbHash != "" {
		dto.HasCustomThumbnail = true
		if len(thumbHash) > 8 {
			dto.ThumbnailTag = thumbHash[:8]
		} else {
			dto.ThumbnailTag = thumbHash
		}
	}
	if hasSpec, actionCount := countAPISpecActions(rec.GetString("api_spec")); hasSpec {
		dto.HasAPISpec = true
		dto.APIActionCount = actionCount
	}

	if activeVer > 0 {
		if meta, ok := stats.activeMeta[slug]; ok {
			if meta.thumbnailHash != "" {
				dto.HasCurrentThumbnail = true
				dto.ThumbnailVersion = activeVer
			}
			dto.ExternalURLCount = len(meta.externalURLs)
			dto.SecurityWarningCount = len(meta.securityWarnings)
			if canManage {
				dto.ExternalURLs = meta.externalURLs
				if len(meta.securityWarnings) > 0 {
					dto.SecurityWarnings = meta.securityWarnings
				}
			}
		}
	}

	if canManage {
		dto.VersionCount = stats.versionCount[slug]
		dto.TableCount = stats.tableCount[slug]
		dto.RowCount = stats.rowCount[slug]
		dto.KVCount = stats.kvCount[slug]
		dto.Views7d = stats.views7d[slug]
		dto.UV7d = stats.uv7d[slug]
		dto.Interactions7d = stats.interactions[slug]
		dto.OpenFeedbackCount = stats.openFeedback[slug]
	}
	return dto
}

func (s *CatalogService) collectBatchToolStats(activePairs []slugVersionPair, manageSlugs []string) batchToolStats {
	stats := batchToolStats{}
	if s == nil || s.app == nil || s.app.DB() == nil {
		return stats
	}

	if len(activePairs) > 0 {
		stats.activeMeta = s.queryActiveVersionMetaBatch(activePairs)
	}
	if len(manageSlugs) == 0 {
		return stats
	}

	stats.versionCount = s.querySlugCountBatch(schema.ColVersions, "", manageSlugs)
	stats.tableCount, stats.rowCount = s.queryTableRowStatsBatch(manageSlugs)
	stats.kvCount = s.querySlugCountBatch(schema.ColKV, "", manageSlugs)

	_, _, startDay := dateRangeShanghai(7)
	stats.views7d, stats.interactions = s.queryAnalyticsDailyBatch(manageSlugs, startDay)
	stats.uv7d = s.queryAnalyticsUVBatch(manageSlugs, startDay)
	stats.openFeedback = s.querySlugCountBatch(schema.ColFeedback, "status = 'open'", manageSlugs)
	return stats
}

func buildSlugInClause(prefix string, slugs []string) (string, dbx.Params) {
	placeholders := make([]string, len(slugs))
	params := make(dbx.Params, len(slugs))
	for i, slug := range slugs {
		key := prefix + strconv.Itoa(i)
		placeholders[i] = "{:" + key + "}"
		params[key] = slug
	}
	return strings.Join(placeholders, ","), params
}

func (s *CatalogService) queryActiveVersionMetaBatch(pairs []slugVersionPair) map[string]activeVersionMeta {
	out := make(map[string]activeVersionMeta, len(pairs))
	type row struct {
		ToolSlug         string `db:"tool_slug"`
		ExternalURLs     string `db:"external_urls"`
		SecurityWarnings string `db:"security_warnings"`
		ThumbnailHash    string `db:"thumbnail_hash"`
	}

	for start := 0; start < len(pairs); start += batchQuerySlugChunk {
		end := start + batchQuerySlugChunk
		if end > len(pairs) {
			end = len(pairs)
		}
		chunk := pairs[start:end]

		conds := make([]string, len(chunk))
		params := make(dbx.Params, len(chunk)*2)
		for i, p := range chunk {
			sKey := "s" + strconv.Itoa(i)
			vKey := "v" + strconv.Itoa(i)
			conds[i] = fmt.Sprintf("(tool_slug = {:%s} AND version = {:%s})", sKey, vKey)
			params[sKey] = p.slug
			params[vKey] = p.version
		}

		qSQL := fmt.Sprintf(
			"SELECT tool_slug, COALESCE(external_urls, '') AS external_urls, COALESCE(security_warnings, '') AS security_warnings, COALESCE(thumbnail_hash, '') AS thumbnail_hash FROM %s WHERE %s",
			schema.ColVersions,
			strings.Join(conds, " OR "),
		)
		var rows []row
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			var meta activeVersionMeta
			if r.ExternalURLs != "" {
				_ = json.Unmarshal([]byte(r.ExternalURLs), &meta.externalURLs)
			}
			if r.SecurityWarnings != "" {
				_ = json.Unmarshal([]byte(r.SecurityWarnings), &meta.securityWarnings)
			}
			meta.thumbnailHash = strings.TrimSpace(r.ThumbnailHash)
			out[r.ToolSlug] = meta
		}
	}
	return out
}

func (s *CatalogService) querySlugCountBatch(tableName, extraWhere string, slugs []string) map[string]int {
	out := make(map[string]int, len(slugs))
	type row struct {
		ToolSlug string `db:"tool_slug"`
		Cnt      int    `db:"cnt"`
	}

	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := start + batchQuerySlugChunk
		if end > len(slugs) {
			end = len(slugs)
		}
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		whereClause := fmt.Sprintf("tool_slug IN (%s)", inExpr)
		if extraWhere != "" {
			whereClause += " AND " + extraWhere
		}
		qSQL := fmt.Sprintf("SELECT tool_slug, COUNT(*) AS cnt FROM %s WHERE %s GROUP BY tool_slug", tableName, whereClause)
		var rows []row
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			out[r.ToolSlug] = r.Cnt
		}
	}
	return out
}

func (s *CatalogService) queryTableRowStatsBatch(slugs []string) (map[string]int, map[string]int) {
	tableCounts := make(map[string]int, len(slugs))
	rowCounts := make(map[string]int, len(slugs))
	type row struct {
		ToolSlug   string `db:"tool_slug"`
		TableCount int    `db:"table_count"`
		RowCount   int    `db:"row_count"`
	}

	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := start + batchQuerySlugChunk
		if end > len(slugs) {
			end = len(slugs)
		}
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		qSQL := fmt.Sprintf(
			"SELECT tool_slug, COUNT(DISTINCT table_name) AS table_count, COUNT(*) AS row_count FROM %s WHERE tool_slug IN (%s) GROUP BY tool_slug",
			schema.ColRows,
			inExpr,
		)
		var rows []row
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			tableCounts[r.ToolSlug] = r.TableCount
			rowCounts[r.ToolSlug] = r.RowCount
		}
	}
	return tableCounts, rowCounts
}

func (s *CatalogService) queryAnalyticsDailyBatch(slugs []string, startDay string) (map[string]int, map[string]int) {
	views := make(map[string]int, len(slugs))
	interactions := make(map[string]int, len(slugs))
	type row struct {
		ToolSlug     string `db:"tool_slug"`
		Views        int    `db:"views"`
		Interactions int    `db:"interactions"`
	}

	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := start + batchQuerySlugChunk
		if end > len(slugs) {
			end = len(slugs)
		}
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		params["start"] = startDay
		qSQL := fmt.Sprintf(
			"SELECT tool_slug, COALESCE(SUM(CASE WHEN event_name = 'view' THEN count ELSE 0 END), 0) AS views, COALESCE(SUM(CASE WHEN event_name != 'view' THEN count ELSE 0 END), 0) AS interactions FROM %s WHERE tool_slug IN (%s) AND day >= {:start} GROUP BY tool_slug",
			schema.ColAnalyticsDaily,
			inExpr,
		)
		var rows []row
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			views[r.ToolSlug] = r.Views
			interactions[r.ToolSlug] = r.Interactions
		}
	}
	return views, interactions
}

func (s *CatalogService) queryAnalyticsUVBatch(slugs []string, startDay string) map[string]int {
	uvs := make(map[string]int, len(slugs))
	type row struct {
		ToolSlug string `db:"tool_slug"`
		UV       int    `db:"uv"`
	}

	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := start + batchQuerySlugChunk
		if end > len(slugs) {
			end = len(slugs)
		}
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		params["start"] = startDay
		qSQL := fmt.Sprintf(
			"SELECT tool_slug, COUNT(DISTINCT CASE WHEN visitor_hash != '' THEN visitor_hash END) AS uv FROM %s WHERE tool_slug IN (%s) AND day >= {:start} GROUP BY tool_slug",
			schema.ColAnalyticsVisitors,
			inExpr,
		)
		var rows []row
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			uvs[r.ToolSlug] = r.UV
		}
	}
	return uvs
}

func (s *CatalogService) versionRecordToDTO(rec *core.Record, activeVersion int, includeManifest bool) VersionDTO {
	dto := recordToVersionDTO(rec, activeVersion, includeManifest)
	dto.CanonicalURL = s.svc.ResolveVersionURL(dto.ToolSlug, dto.Version)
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
		PublishedByID:    strings.TrimSpace(rec.GetString("published_by_id")),
		PublishedByName:  strings.TrimSpace(rec.GetString("published_by_name")),
		PublishedVia:     strings.TrimSpace(rec.GetString("published_via")),
		Created:          rec.GetDateTime("created").String(),
	}
	if thumbHash := strings.TrimSpace(rec.GetString("thumbnail_hash")); thumbHash != "" {
		dto.HasThumbnail = true
		if len(thumbHash) > 8 {
			dto.ThumbnailTag = thumbHash[:8]
		} else {
			dto.ThumbnailTag = thumbHash
		}
	}
	if includeManifest {
		var manifest map[string]cas.FileEntry
		_ = rec.UnmarshalJSONField("manifest", &manifest)
		dto.Manifest = manifest
	}
	return dto
}

// BundleExport contains raw un-injected source bytes (either single HTML or a deterministic ZIP archive) for a version.
type BundleExport struct {
	Slug        string
	Version     int
	SourceType  string
	EntryFile   string
	FileCount   int
	TotalBytes  int64
	BundleHash  string
	ContentType string
	Filename    string
	IsZip       bool
	Data        []byte
}

// ExportVersionBundle exports the raw un-injected source bundle for a tool version (requires manage access).
func (s *CatalogService) ExportVersionBundle(slug string, version int, actor *auth.Actor, forceZip bool) (*BundleExport, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	_, verRec, manifest, err := s.GetVersionAndManifest(normSlug, version)
	if err != nil {
		return nil, err
	}
	if len(manifest) == 0 {
		return nil, errors.New("version bundle manifest is empty")
	}

	verNum := verRec.GetInt("version")
	sourceType := strings.TrimSpace(verRec.GetString("source_type"))
	if sourceType == "" {
		if len(manifest) == 1 {
			sourceType = "html"
		} else {
			sourceType = "zip"
		}
	}
	entryFile := strings.TrimSpace(verRec.GetString("entry_file"))
	if entryFile == "" {
		entryFile = "index.html"
	}
	bundleHash := strings.TrimSpace(verRec.GetString("bundle_hash"))
	totalBytes := int64(verRec.GetInt("total_bytes"))
	if totalBytes <= 0 {
		for _, entry := range manifest {
			totalBytes += entry.Size
		}
	}

	if !forceZip && sourceType == "html" && len(manifest) == 1 {
		entry, ok := manifest[entryFile]
		if !ok {
			for k, v := range manifest {
				entryFile = k
				entry = v
				ok = true
				break
			}
		}
		if !ok {
			return nil, errors.New("version bundle entry not found")
		}
		raw, err := s.cas.GetBytes(entry.Hash)
		if err != nil {
			return nil, fmt.Errorf("read bundle blob: %w", err)
		}
		return &BundleExport{
			Slug:        normSlug,
			Version:     verNum,
			SourceType:  sourceType,
			EntryFile:   entryFile,
			FileCount:   1,
			TotalBytes:  totalBytes,
			BundleHash:  bundleHash,
			ContentType: "text/html; charset=utf-8",
			Filename:    fmt.Sprintf("%s-v%d.html", normSlug, verNum),
			IsZip:       false,
			Data:        raw,
		}, nil
	}

	zipBytes, err := s.cas.ExportZIP(manifest)
	if err != nil {
		return nil, err
	}
	return &BundleExport{
		Slug:        normSlug,
		Version:     verNum,
		SourceType:  sourceType,
		EntryFile:   entryFile,
		FileCount:   len(manifest),
		TotalBytes:  totalBytes,
		BundleHash:  bundleHash,
		ContentType: "application/zip",
		Filename:    fmt.Sprintf("%s-v%d.zip", normSlug, verNum),
		IsZip:       true,
		Data:        zipBytes,
	}, nil
}
