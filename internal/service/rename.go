package service

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

// ResolveSlugRedirect resolves a previously renamed slug via tb_slug_redirects to the tool's current canonical slug.
func (s *CatalogService) ResolveSlugRedirect(oldSlug string) (string, bool) {
	norm := strings.ToLower(strings.TrimSpace(oldSlug))
	if norm == "" {
		return "", false
	}
	redir, err := s.app.FindFirstRecordByFilter(
		schema.ColSlugRedirects,
		"old_slug = {:s}",
		dbx.Params{"s": norm},
	)
	if err != nil || redir == nil {
		return "", false
	}
	toolID := strings.TrimSpace(redir.GetString("tool_id"))
	if toolID == "" {
		return "", false
	}
	toolRec, err := s.app.FindRecordById(schema.ColTools, toolID)
	if err != nil || toolRec == nil {
		return "", false
	}
	curSlug := strings.ToLower(strings.TrimSpace(toolRec.GetString("slug")))
	if curSlug == "" || curSlug == norm {
		return "", false
	}
	return curSlug, true
}

// RenameToolSlug changes a micro-app's URL slug while preserving 100% of child-table records
// (linked via immutable tool_id), updating scoped API token slugs, and recording a 301 redirect in tb_slug_redirects.
func (s *CatalogService) RenameToolSlug(oldSlug, rawNewSlug string, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(oldSlug, actor)
	if err != nil {
		return nil, err
	}
	curSlug := strings.ToLower(strings.TrimSpace(toolRec.GetString("slug")))
	newSlug, err := NormalizeSlug(rawNewSlug)
	if err != nil {
		return nil, err
	}
	if newSlug == curSlug {
		dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
		return &dto, nil
	}

	// Flush buffered analytics before migrating tool_slug display columns so nothing is lost in flight.
	_ = s.svc.FlushAnalytics()

	// Reject collision with an existing tool.
	if existing, fErr := s.FindToolRecord(newSlug); fErr == nil && existing != nil && existing.Id != toolRec.Id {
		return nil, fmt.Errorf("%w: 目标访问路径 %q 已被其他应用占用", ErrConflict, newSlug)
	} else if fErr != nil && !errors.Is(fErr, sql.ErrNoRows) {
		return nil, fErr
	}

	// Reject collision with another tool's active 301 redirect; if it belongs to this tool, reclaim it cleanly.
	if redir, rErr := s.app.FindFirstRecordByFilter(schema.ColSlugRedirects, "old_slug = {:s}", dbx.Params{"s": newSlug}); rErr == nil && redir != nil {
		if strings.TrimSpace(redir.GetString("tool_id")) != toolRec.Id {
			return nil, fmt.Errorf("%w: 目标访问路径 %q 正被其他应用的旧链重定向占用", ErrConflict, newSlug)
		}
		if err := s.app.Delete(redir); err != nil {
			return nil, err
		}
	}

	toolID := toolRec.Id
	toolRec.Set("slug", newSlug)
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}

	// Synchronize tool_id + tool_slug across all 10 child tables atomically.
	childTables := []string{
		schema.ColVersions,
		schema.ColKV,
		schema.ColRows,
		schema.ColFeedback,
		schema.ColAnalyticsDaily,
		schema.ColAnalyticsVisitors,
		schema.ColAnalyticsProps,
		schema.ColBlobPackages,
		schema.ColBlobReleases,
		schema.ColNotifyRules,
		schema.ColJobs,
		schema.ColJobRuns,
		schema.ColFunctions,
		schema.ColFunctionLogs,
		schema.ColWorkflows,
		schema.ColWorkflowRuns,
	}
	for _, tbl := range childTables {
		if _, colErr := s.app.FindCollectionByNameOrId(tbl); colErr != nil {
			continue
		}
		if _, err := s.app.DB().NewQuery(
			"UPDATE "+tbl+" SET tool_id = {:tid}, tool_slug = {:newSlug} WHERE tool_id = {:tid} OR lower(tool_slug) = {:oldSlug}",
		).Bind(dbx.Params{"tid": toolID, "newSlug": newSlug, "oldSlug": curSlug}).Execute(); err != nil {
			return nil, fmt.Errorf("update %s on rename: %w", tbl, err)
		}
	}

	// Keep tb_api_tokens.allowed_slugs and allowed_tool_ids aligned with the renamed tool.
	if tokens, tErr := s.app.FindRecordsByFilter(schema.ColAPITokens, "", "", 5000, 0); tErr == nil {
		for _, tok := range tokens {
			var slugs []string
			var ids []string
			_ = tok.UnmarshalJSONField("allowed_slugs", &slugs)
			_ = tok.UnmarshalJSONField("allowed_tool_ids", &ids)
			hasID := false
			for _, id := range ids {
				if strings.TrimSpace(id) == toolID {
					hasID = true
					break
				}
			}
			changed := false
			newSlugs := make([]string, 0, len(slugs))
			matchedOld := false
			for _, sl := range slugs {
				if strings.EqualFold(strings.TrimSpace(sl), curSlug) {
					newSlugs = append(newSlugs, newSlug)
					matchedOld = true
					changed = true
				} else {
					newSlugs = append(newSlugs, sl)
				}
			}
			if matchedOld && !hasID {
				ids = append(ids, toolID)
				changed = true
			}
			if changed {
				tok.Set("allowed_slugs", newSlugs)
				tok.Set("allowed_tool_ids", ids)
				_ = s.app.Save(tok)
			}
		}
	}

	// Upsert old_slug -> tool_id redirect for permanent 301 forwarding.
	if redirCol, colErr := s.app.FindCollectionByNameOrId(schema.ColSlugRedirects); colErr == nil && redirCol != nil {
		existingRedir, _ := s.app.FindFirstRecordByFilter(schema.ColSlugRedirects, "old_slug = {:s}", dbx.Params{"s": curSlug})
		if existingRedir == nil {
			existingRedir = core.NewRecord(redirCol)
			existingRedir.Set("old_slug", curSlug)
		}
		existingRedir.Set("tool_id", toolID)
		if err := s.app.Save(existingRedir); err != nil {
			return nil, fmt.Errorf("save slug redirect: %w", err)
		}
	}

	s.svc.InvalidateRowCount(curSlug)
	s.svc.InvalidateRowCount(newSlug)
	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}
