package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/schema"
)

// WorkspaceStorageTotals aggregates storage consumption and object counts across a workspace.
type WorkspaceStorageTotals struct {
	CASBytes       int64 `json:"cas_bytes"`
	KVBytes        int64 `json:"kv_bytes"`
	RowsBytes      int64 `json:"rows_bytes"`
	BlobBytes      int64 `json:"blob_bytes"`
	ThumbnailBytes int64 `json:"thumbnail_bytes"`
	TotalBytes     int64 `json:"total_bytes"`
	ToolCount      int   `json:"tool_count"`
	VersionCount   int   `json:"version_count"`
	RowCount       int   `json:"row_count"`
	KVCount        int   `json:"kv_count"`
	BlobCount      int   `json:"blob_count"`
}

// WorkspaceStorageQuotas summarizes effective workspace limits and soft write-pause hints.
type WorkspaceStorageQuotas struct {
	MaxTools          int   `json:"max_tools"`
	MaxVersions       int   `json:"max_versions"`
	MaxBlobBytes      int64 `json:"max_blob_bytes"`
	IsUnlimited       bool  `json:"is_unlimited"`
	ToolsLimitReached bool  `json:"tools_limit_reached"`
	WritePauseHint    bool  `json:"write_pause_hint"`
	ReadOnlyAppCount  int   `json:"readonly_app_count"`
}

// WorkspaceStorageAppDTO breaks down storage usage and write state for a single app in a workspace.
type WorkspaceStorageAppDTO struct {
	Slug                string `json:"slug"`
	ToolID              string `json:"tool_id"`
	Name                string `json:"name"`
	ActiveVersion       int    `json:"active_version"`
	VersionCount        int    `json:"version_count"`
	CASBytes            int64  `json:"cas_bytes"`
	KVBytes             int64  `json:"kv_bytes"`
	RowsBytes           int64  `json:"rows_bytes"`
	BlobBytes           int64  `json:"blob_bytes"`
	ThumbnailBytes      int64  `json:"thumbnail_bytes"`
	TotalBytes          int64  `json:"total_bytes"`
	HasCurrentThumbnail bool   `json:"has_current_thumbnail"`
	DataReadOnly        bool   `json:"data_readonly"`
	KVReadOnly          bool   `json:"kv_readonly"`
}

// WorkspaceBindingTokenDTO exposes non-secret metadata for API tokens bound to a workspace.
type WorkspaceBindingTokenDTO struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	TokenPrefix  string   `json:"token_prefix"`
	OwnerID      string   `json:"owner_id,omitempty"`
	OwnerName    string   `json:"owner_name,omitempty"`
	Scopes       []string `json:"scopes"`
	AllowedSlugs []string `json:"allowed_slugs"`
	LastUsedAt   string   `json:"last_used_at"`
}

// WorkspaceBindingNotifyRuleDTO exposes notification rule bindings for apps in a workspace.
type WorkspaceBindingNotifyRuleDTO struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ToolSlug       string `json:"tool_slug"`
	TriggerType    string `json:"trigger_type"`
	Enabled        bool   `json:"enabled"`
	LastStatus     string `json:"last_status"`
	ConnectionName string `json:"connection_name"`
}

// WorkspaceStorageBindings collects external credentials and notification bindings in a workspace.
type WorkspaceStorageBindings struct {
	APITokens   []WorkspaceBindingTokenDTO      `json:"api_tokens"`
	NotifyRules []WorkspaceBindingNotifyRuleDTO `json:"notify_rules"`
}

// WorkspaceStorageSummary is the payload for GET /api/v2/workspaces/{id}/storage.
type WorkspaceStorageSummary struct {
	WorkspaceID   string                   `json:"workspace_id"`
	WorkspaceSlug string                   `json:"workspace_slug"`
	WorkspaceName string                   `json:"workspace_name"`
	Totals        WorkspaceStorageTotals   `json:"totals"`
	Quotas        WorkspaceStorageQuotas   `json:"quotas"`
	Apps          []WorkspaceStorageAppDTO `json:"apps"`
	Bindings      WorkspaceStorageBindings `json:"bindings"`
}

// GetWorkspaceStorage returns per-workspace storage usage, quotas, per-app breakdown, and resource bindings.
func (s *WorkspaceService) GetWorkspaceStorage(idOrSlug string, actor *auth.Actor) (*WorkspaceStorageSummary, error) {
	if actor == nil {
		return nil, ErrUnauthorized
	}
	wsRec, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if !s.CanViewWorkspace(actor, wsRec.Id) {
		return nil, ErrForbidden
	}

	toolRecs, err := s.app.FindRecordsByFilter(
		schema.ColTools,
		"workspace_id = {:ws}",
		"-updated",
		500,
		0,
		dbx.Params{"ws": wsRec.Id},
	)
	if err != nil {
		return nil, err
	}

	slugs := make([]string, 0, len(toolRecs))
	slugSet := make(map[string]struct{}, len(toolRecs))
	activeVerBySlug := make(map[string]int, len(toolRecs))
	appCASHashes := make(map[string]map[string]struct{}, len(toolRecs))
	wsCASHashes := make(map[string]struct{})
	fallbackCASBySlug := make(map[string]int64, len(toolRecs))
	var fallbackCASTotal int64
	appThumbHashes := make(map[string]map[string]struct{}, len(toolRecs))
	wsThumbHashes := make(map[string]struct{})
	for _, rec := range toolRecs {
		slug := rec.GetString("slug")
		slugs = append(slugs, slug)
		slugSet[slug] = struct{}{}
		activeVerBySlug[slug] = rec.GetInt("active_version")
		appCASHashes[slug] = make(map[string]struct{})
		hSet := make(map[string]struct{})
		for _, field := range []string{"thumbnail_hash", "og_image_hash"} {
			if h := strings.TrimSpace(rec.GetString(field)); h != "" {
				hSet[h] = struct{}{}
				wsThumbHashes[h] = struct{}{}
			}
		}
		appThumbHashes[slug] = hSet
	}

	verCountBySlug := make(map[string]int, len(slugs))
	hasCurThumbBySlug := make(map[string]bool, len(slugs))
	kvBytesBySlug := make(map[string]int64, len(slugs))
	kvCountBySlug := make(map[string]int, len(slugs))
	rowsBytesBySlug := make(map[string]int64, len(slugs))
	rowCountBySlug := make(map[string]int, len(slugs))
	blobBytesBySlug := make(map[string]int64, len(slugs))
	blobCountBySlug := make(map[string]int, len(slugs))

	if len(slugs) > 0 && s.app.DB() != nil {
		s.collectVersionStorageBatch(
			slugs,
			activeVerBySlug,
			appCASHashes,
			wsCASHashes,
			fallbackCASBySlug,
			&fallbackCASTotal,
			verCountBySlug,
			hasCurThumbBySlug,
			appThumbHashes,
			wsThumbHashes,
		)
		s.collectKVStorageBatch(slugs, kvBytesBySlug, kvCountBySlug)
		s.collectRowsStorageBatch(slugs, rowsBytesBySlug, rowCountBySlug)
		s.collectBlobStorageBatch(slugs, blobBytesBySlug, blobCountBySlug)
	}

	// Cache CAS file size lookups per hash so shared blobs are stat'd once.
	hashSizeCache := make(map[string]int64, len(wsCASHashes)+len(wsThumbHashes))
	for h := range wsCASHashes {
		if _, ok := hashSizeCache[h]; !ok {
			hashSizeCache[h] = s.casBlobSize(h)
		}
	}
	for h := range wsThumbHashes {
		if _, ok := hashSizeCache[h]; !ok {
			hashSizeCache[h] = s.casBlobSize(h)
		}
	}

	apps := make([]WorkspaceStorageAppDTO, 0, len(toolRecs))
	var totals WorkspaceStorageTotals
	totals.ToolCount = len(toolRecs)
	readOnlyAppCount := 0

	for _, rec := range toolRecs {
		slug := rec.GetString("slug")
		var thumbBytes int64
		for h := range appThumbHashes[slug] {
			thumbBytes += hashSizeCache[h]
		}
		casBytes := fallbackCASBySlug[slug]
		for h := range appCASHashes[slug] {
			casBytes += hashSizeCache[h]
		}
		kvBytes := kvBytesBySlug[slug]
		rowsBytes := rowsBytesBySlug[slug]
		blobBytes := blobBytesBySlug[slug]
		totalBytes := casBytes + kvBytes + rowsBytes + blobBytes + thumbBytes
		dataRO := rec.GetBool("data_readonly")
		kvRO := rec.GetBool("kv_readonly")
		if dataRO || kvRO {
			readOnlyAppCount++
		}

		apps = append(apps, WorkspaceStorageAppDTO{
			Slug:                slug,
			ToolID:              rec.Id,
			Name:                rec.GetString("name"),
			ActiveVersion:       rec.GetInt("active_version"),
			VersionCount:        verCountBySlug[slug],
			CASBytes:            casBytes,
			KVBytes:             kvBytes,
			RowsBytes:           rowsBytes,
			BlobBytes:           blobBytes,
			ThumbnailBytes:      thumbBytes,
			TotalBytes:          totalBytes,
			HasCurrentThumbnail: hasCurThumbBySlug[slug],
			DataReadOnly:        dataRO,
			KVReadOnly:          kvRO,
		})

		totals.KVBytes += kvBytes
		totals.RowsBytes += rowsBytes
		totals.BlobBytes += blobBytes
		totals.VersionCount += verCountBySlug[slug]
		totals.RowCount += rowCountBySlug[slug]
		totals.KVCount += kvCountBySlug[slug]
		totals.BlobCount += blobCountBySlug[slug]
	}

	totals.CASBytes = fallbackCASTotal
	for h := range wsCASHashes {
		totals.CASBytes += hashSizeCache[h]
	}
	for h := range wsThumbHashes {
		totals.ThumbnailBytes += hashSizeCache[h]
	}
	totals.TotalBytes = totals.CASBytes + totals.KVBytes + totals.RowsBytes + totals.BlobBytes + totals.ThumbnailBytes

	sort.Slice(apps, func(i, j int) bool {
		if apps[i].TotalBytes != apps[j].TotalBytes {
			return apps[i].TotalBytes > apps[j].TotalBytes
		}
		return apps[i].Slug < apps[j].Slug
	})

	qSummary, qErr := s.svc.ResolveWorkspaceQuota(wsRec.Id, actor)
	if qErr != nil {
		qSummary = QuotaSummary{
			WorkspaceID:  wsRec.Id,
			MaxBlobBytes: s.svc.MaxBlobBytes(),
		}
	}
	if qSummary.MaxBlobBytes <= 0 {
		qSummary.MaxBlobBytes = s.svc.MaxBlobBytes()
	}
	toolsLimitReached := !qSummary.IsUnlimited && qSummary.MaxTools > 0 && totals.ToolCount >= qSummary.MaxTools
	quotas := WorkspaceStorageQuotas{
		MaxTools:          qSummary.MaxTools,
		MaxVersions:       qSummary.MaxVersions,
		MaxBlobBytes:      qSummary.MaxBlobBytes,
		IsUnlimited:       qSummary.IsUnlimited,
		ToolsLimitReached: toolsLimitReached,
		WritePauseHint:    toolsLimitReached || readOnlyAppCount > 0,
		ReadOnlyAppCount:  readOnlyAppCount,
	}

	tokens := s.collectWorkspaceBindingTokens(wsRec.Id, slugSet, actor)
	rules := s.collectWorkspaceBindingNotifyRules(wsRec.Id, slugs)

	return &WorkspaceStorageSummary{
		WorkspaceID:   wsRec.Id,
		WorkspaceSlug: wsRec.GetString("slug"),
		WorkspaceName: wsRec.GetString("name"),
		Totals:        totals,
		Quotas:        quotas,
		Apps:          apps,
		Bindings: WorkspaceStorageBindings{
			APITokens:   tokens,
			NotifyRules: rules,
		},
	}, nil
}

func (s *WorkspaceService) casBlobSize(hash string) int64 {
	if s.cas == nil || strings.TrimSpace(hash) == "" {
		return 0
	}
	f, err := s.cas.Open(hash)
	if err != nil {
		return 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0
	}
	return info.Size()
}

func (s *WorkspaceService) collectVersionStorageBatch(
	slugs []string,
	activeVerBySlug map[string]int,
	appCASHashes map[string]map[string]struct{},
	wsCASHashes map[string]struct{},
	fallbackCASBySlug map[string]int64,
	fallbackCASTotal *int64,
	verCountBySlug map[string]int,
	hasCurThumbBySlug map[string]bool,
	appThumbHashes map[string]map[string]struct{},
	wsThumbHashes map[string]struct{},
) {
	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := min(start+batchQuerySlugChunk, len(slugs))
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		qSQL := fmt.Sprintf(
			"SELECT tool_slug, version, COALESCE(total_bytes, 0) AS total_bytes, COALESCE(manifest, '') AS manifest, COALESCE(thumbnail_hash, '') AS thumbnail_hash FROM %s WHERE tool_slug IN (%s)",
			schema.ColVersions,
			inExpr,
		)
		rows, err := s.app.DB().NewQuery(qSQL).Bind(params).Rows()
		if err != nil {
			continue
		}
		for rows.Next() {
			var (
				toolSlug      string
				version       int
				totalBytes    int64
				manifestRaw   string
				thumbnailHash string
			)
			if scanErr := rows.Scan(&toolSlug, &version, &totalBytes, &manifestRaw, &thumbnailHash); scanErr != nil {
				continue
			}
			verCountBySlug[toolSlug]++
			var manifest map[string]cas.FileEntry
			validHashes := 0
			if trimmed := strings.TrimSpace(manifestRaw); trimmed != "" && json.Unmarshal([]byte(trimmed), &manifest) == nil && len(manifest) > 0 {
				hSet := appCASHashes[toolSlug]
				if hSet == nil {
					hSet = make(map[string]struct{}, len(manifest))
					appCASHashes[toolSlug] = hSet
				}
				for _, entry := range manifest {
					h := strings.TrimSpace(entry.Hash)
					if h == "" {
						continue
					}
					hSet[h] = struct{}{}
					wsCASHashes[h] = struct{}{}
					validHashes++
				}
			}
			if validHashes == 0 {
				fallbackCASBySlug[toolSlug] += totalBytes
				*fallbackCASTotal += totalBytes
			}
			th := strings.TrimSpace(thumbnailHash)
			if th != "" {
				if hSet, ok := appThumbHashes[toolSlug]; ok {
					hSet[th] = struct{}{}
				}
				wsThumbHashes[th] = struct{}{}
				if activeVerBySlug[toolSlug] > 0 && version == activeVerBySlug[toolSlug] {
					hasCurThumbBySlug[toolSlug] = true
				}
			}
		}
		_ = rows.Close()
	}
}

func (s *WorkspaceService) collectKVStorageBatch(slugs []string, bytesBySlug map[string]int64, countBySlug map[string]int) {
	type aggRow struct {
		ToolSlug   string `db:"tool_slug"`
		TotalBytes int64  `db:"total_bytes"`
		Cnt        int    `db:"cnt"`
	}
	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := min(start+batchQuerySlugChunk, len(slugs))
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		qSQL := fmt.Sprintf(
			"SELECT tool_slug, COUNT(*) AS cnt, COALESCE(SUM(LENGTH(CAST(key AS BLOB)) + LENGTH(CAST(COALESCE(value, '') AS BLOB))), 0) AS total_bytes FROM %s WHERE tool_slug IN (%s) GROUP BY tool_slug",
			schema.ColKV,
			inExpr,
		)
		var rows []aggRow
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			bytesBySlug[r.ToolSlug] = r.TotalBytes
			countBySlug[r.ToolSlug] = r.Cnt
		}
	}
}

func (s *WorkspaceService) collectRowsStorageBatch(slugs []string, bytesBySlug map[string]int64, countBySlug map[string]int) {
	type aggRow struct {
		ToolSlug   string `db:"tool_slug"`
		TotalBytes int64  `db:"total_bytes"`
		Cnt        int    `db:"cnt"`
	}
	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := min(start+batchQuerySlugChunk, len(slugs))
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		qSQL := fmt.Sprintf(
			"SELECT tool_slug, COUNT(*) AS cnt, COALESCE(SUM(LENGTH(CAST(COALESCE(data, '') AS BLOB))), 0) AS total_bytes FROM %s WHERE tool_slug IN (%s) GROUP BY tool_slug",
			schema.ColRows,
			inExpr,
		)
		var rows []aggRow
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			bytesBySlug[r.ToolSlug] = r.TotalBytes
			countBySlug[r.ToolSlug] = r.Cnt
		}
	}
}

func (s *WorkspaceService) collectBlobStorageBatch(slugs []string, bytesBySlug map[string]int64, countBySlug map[string]int) {
	type aggRow struct {
		ToolSlug   string `db:"tool_slug"`
		TotalBytes int64  `db:"total_bytes"`
		Cnt        int    `db:"cnt"`
	}
	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := min(start+batchQuerySlugChunk, len(slugs))
		inExpr, params := buildSlugInClause("s", slugs[start:end])
		qSQL := fmt.Sprintf(
			"SELECT tool_slug, COUNT(*) AS cnt, COALESCE(SUM(COALESCE(size, 0)), 0) AS total_bytes FROM %s WHERE tool_slug IN (%s) GROUP BY tool_slug",
			schema.ColBlobReleases,
			inExpr,
		)
		var rows []aggRow
		if err := s.app.DB().NewQuery(qSQL).Bind(params).All(&rows); err != nil {
			continue
		}
		for _, r := range rows {
			bytesBySlug[r.ToolSlug] = r.TotalBytes
			countBySlug[r.ToolSlug] = r.Cnt
		}
	}
}

func (s *WorkspaceService) collectWorkspaceBindingTokens(wsID string, slugSet map[string]struct{}, actor *auth.Actor) []WorkspaceBindingTokenDTO {
	out := []WorkspaceBindingTokenDTO{}
	canSeeAll := s.CanManageWorkspace(actor, wsID)
	filter := "owner_id = {:uid}"
	params := dbx.Params{"uid": actor.ID}
	if canSeeAll {
		filter = ""
		params = nil
	}
	var (
		records []*core.Record
		err     error
	)
	if params != nil {
		records, err = s.app.FindRecordsByFilter(schema.ColAPITokens, filter, "-created", 200, 0, params)
	} else {
		records, err = s.app.FindRecordsByFilter(schema.ColAPITokens, filter, "-created", 200, 0)
	}
	if err != nil {
		return out
	}

	ownerProfiles := s.loadUserProfileLabels(records)
	for _, r := range records {
		tokWS := strings.TrimSpace(r.GetString("workspace_id"))
		var allowedSlugs []string
		_ = r.UnmarshalJSONField("allowed_slugs", &allowedSlugs)
		if allowedSlugs == nil {
			allowedSlugs = []string{}
		}
		matched := tokWS == wsID
		if !matched && tokWS == "" && len(allowedSlugs) > 0 {
			for _, sl := range allowedSlugs {
				if _, ok := slugSet[sl]; ok {
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		var scopes []string
		_ = r.UnmarshalJSONField("scopes", &scopes)
		if scopes == nil {
			scopes = []string{}
		}
		ownerID := strings.TrimSpace(r.GetString("owner_id"))
		ownerName := strings.TrimSpace(r.GetString("owner_name"))
		if p, ok := ownerProfiles[ownerID]; ok && p.name != "" {
			ownerName = p.name
		}
		out = append(out, WorkspaceBindingTokenDTO{
			ID:           r.Id,
			Name:         r.GetString("name"),
			TokenPrefix:  r.GetString("token_prefix"),
			OwnerID:      ownerID,
			OwnerName:    ownerName,
			Scopes:       scopes,
			AllowedSlugs: allowedSlugs,
			LastUsedAt:   r.GetString("last_used_at"),
		})
	}
	return out
}

func (s *WorkspaceService) collectWorkspaceBindingNotifyRules(wsID string, slugs []string) []WorkspaceBindingNotifyRuleDTO {
	out := []WorkspaceBindingNotifyRuleDTO{}
	seen := make(map[string]struct{})
	var records []*core.Record

	if byWS, err := s.app.FindRecordsByFilter(
		schema.ColNotifyRules,
		"workspace_id = {:ws}",
		"-updated",
		200,
		0,
		dbx.Params{"ws": wsID},
	); err == nil {
		for _, r := range byWS {
			if _, ok := seen[r.Id]; !ok {
				seen[r.Id] = struct{}{}
				records = append(records, r)
			}
		}
	}

	for start := 0; start < len(slugs); start += batchQuerySlugChunk {
		end := min(start+batchQuerySlugChunk, len(slugs))
		chunk := slugs[start:end]
		conds := make([]string, len(chunk))
		params := make(dbx.Params, len(chunk))
		for i, sl := range chunk {
			key := "s" + strconv.Itoa(i)
			conds[i] = "tool_slug = {:" + key + "}"
			params[key] = sl
		}
		if bySlug, err := s.app.FindRecordsByFilter(
			schema.ColNotifyRules,
			strings.Join(conds, " || "),
			"-updated",
			200,
			0,
			params,
		); err == nil {
			for _, r := range bySlug {
				if _, ok := seen[r.Id]; !ok {
					seen[r.Id] = struct{}{}
					records = append(records, r)
				}
			}
		}
	}

	if len(records) == 0 {
		return out
	}

	connIDs := make([]string, 0, len(records))
	connSeen := make(map[string]struct{}, len(records))
	for _, r := range records {
		cid := strings.TrimSpace(r.GetString("connection_id"))
		if cid != "" {
			if _, ok := connSeen[cid]; !ok {
				connSeen[cid] = struct{}{}
				connIDs = append(connIDs, cid)
			}
		}
	}
	connNames := make(map[string]string, len(connIDs))
	for start := 0; start < len(connIDs); start += batchQuerySlugChunk {
		end := min(start+batchQuerySlugChunk, len(connIDs))
		chunk := connIDs[start:end]
		conds := make([]string, len(chunk))
		params := make(dbx.Params, len(chunk))
		for i, cid := range chunk {
			key := "c" + strconv.Itoa(i)
			conds[i] = "id = {:" + key + "}"
			params[key] = cid
		}
		if conns, err := s.app.FindRecordsByFilter(
			schema.ColConnections,
			strings.Join(conds, " || "),
			"",
			len(chunk),
			0,
			params,
		); err == nil {
			for _, c := range conns {
				connNames[c.Id] = c.GetString("name")
			}
		}
	}

	for _, r := range records {
		out = append(out, WorkspaceBindingNotifyRuleDTO{
			ID:             r.Id,
			Name:           r.GetString("name"),
			ToolSlug:       r.GetString("tool_slug"),
			TriggerType:    r.GetString("trigger_type"),
			Enabled:        r.GetBool("enabled"),
			LastStatus:     r.GetString("last_status"),
			ConnectionName: connNames[strings.TrimSpace(r.GetString("connection_id"))],
		})
	}
	return out
}
