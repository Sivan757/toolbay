package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

func registerManagementDataRoutes(
	authGroup *router.RouterGroup[*core.RequestEvent],
	v2AppsGroup *router.RouterGroup[*core.RequestEvent],
	svc *service.Service,
	cfg *config.Config,
) {
	authGroup.PUT("/tools/{slug}/table-acl", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		var body struct {
			Table string `json:"table"`
			Mode  string `json:"mode"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		tool, err := svc.SetTableACL(slug, body.Table, body.Mode, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"tool": tool})
	})

	authGroup.GET("/tools/{slug}/analytics", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("analytics:read") {
			return e.ForbiddenError("当前 API Token 缺少 analytics:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		q := e.Request.URL.Query()
		days, _ := strconv.Atoi(q.Get("days"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		var groupBy []string
		for _, raw := range q["group_by"] {
			for _, part := range strings.Split(raw, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					groupBy = append(groupBy, trimmed)
				}
			}
		}
		res, err := svc.GetToolAnalyticsWithOptions(slug, service.ToolAnalyticsQuery{
			Days:    days,
			Event:   strings.TrimSpace(q.Get("event")),
			GroupBy: groupBy,
			Limit:   limit,
		})
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, res)
	})

	authGroup.GET("/tools/{slug}/feedback", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:read") {
			return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		version, _ := strconv.Atoi(e.Request.URL.Query().Get("version"))
		status := e.Request.URL.Query().Get("status")
		items, counts, err := svc.ListFeedback(slug, version, status)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"items":  items,
			"counts": counts,
		})
	})

	authGroup.PATCH("/tools/{slug}/feedback/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		id := e.Request.PathValue("id")
		var body struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.UpdateFeedbackStatus(slug, id, body.Status)
		if err != nil {
			return handleServiceError(e, err, "feedback not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"item": item})
	})

	authGroup.DELETE("/tools/{slug}/feedback/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		id := e.Request.PathValue("id")
		if err := svc.DeleteFeedback(slug, id); err != nil {
			return handleServiceError(e, err, "feedback not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	// Unified v2.0 Data Management routes (/api/v2/apps/{slug}/*); legacy /api/toolbay/tools/{slug}/data/* retired.
	v2AppsGroup.GET("/{slug}/summary", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:read") {
			return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		summary, err := svc.GetDataSummary(slug)
		if err != nil {
			return e.InternalServerError("failed to load data summary", err)
		}
		return e.JSON(http.StatusOK, summary)
	})

	v2AppsGroup.GET("/{slug}/tables/{table}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:read") {
			return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		normSlug := toolRec.GetString("slug")
		table := e.Request.PathValue("table")
		q := e.Request.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		opts := service.RowQueryOptions{
			Where:  parseWhereQueryParams(q),
			Query:  strings.TrimSpace(q.Get("q")),
			Sort:   strings.TrimSpace(q.Get("sort")),
			Limit:  limit,
			Offset: offset,
		}
		rows, total, err := svc.QueryRows(normSlug, table, opts)
		if err != nil {
			return handleServiceError(e, err, "table not found")
		}
		effLimit := limit
		if effLimit <= 0 {
			effLimit = 50
		} else if effLimit > 500 {
			effLimit = 500
		}
		effOffset := offset
		if effOffset < 0 {
			effOffset = 0
		}
		return e.JSON(http.StatusOK, map[string]any{
			"tool":   normSlug,
			"table":  table,
			"rows":   rows,
			"items":  rows,
			"total":  total,
			"limit":  effLimit,
			"offset": effOffset,
		})
	})

	v2AppsGroup.POST("/{slug}/tables/{table}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		table := e.Request.PathValue("table")
		var body struct {
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 2*1024*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		row, err := svc.AddRow(slug, table, body.Data, actorLabel(actor))
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusCreated, row)
	})

	v2AppsGroup.PATCH("/{slug}/tables/{table}/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		table := e.Request.PathValue("table")
		id := e.Request.PathValue("id")
		var body struct {
			Data            map[string]any `json:"data"`
			Replace         bool           `json:"replace"`
			ExpectedUpdated string         `json:"expected_updated"`
			Expect          map[string]any `json:"expect"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 2*1024*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		row, err := svc.UpdateRowWithOptions(slug, table, id, service.UpdateRowOptions{
			Patch:           body.Data,
			Replace:         body.Replace,
			ExpectedUpdated: body.ExpectedUpdated,
			Expect:          body.Expect,
		})
		if err != nil {
			return handleServiceError(e, err, "row not found")
		}
		return e.JSON(http.StatusOK, row)
	})

	v2AppsGroup.DELETE("/{slug}/tables/{table}/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		table := e.Request.PathValue("table")
		id := e.Request.PathValue("id")
		if err := svc.DeleteRow(slug, table, id); err != nil {
			return handleServiceError(e, err, "row not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	v2AppsGroup.GET("/{slug}/export/{table}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:read") {
			return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		table := e.Request.PathValue("table")
		format := strings.ToLower(e.Request.URL.Query().Get("format"))
		if format == "json" {
			payload, err := svc.ExportTableJSON(slug, table)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			e.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
			e.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.json"`, slug, table))
			_, err = e.Response.Write(payload)
			return err
		}
		payload, err := svc.ExportTableCSV(slug, table)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		e.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
		e.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.csv"`, slug, table))
		_, err = e.Response.Write(payload)
		return err
	})

	v2AppsGroup.GET("/{slug}/kv", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:read") {
			return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		items, err := svc.ListKV(slug)
		if err != nil {
			return e.InternalServerError("failed to list kv", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	v2AppsGroup.GET("/{slug}/kv/{key}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:read") {
			return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		entry, err := svc.GetKV(slug, e.Request.PathValue("key"))
		if err != nil {
			return handleServiceError(e, err, "key not found")
		}
		return e.JSON(http.StatusOK, entry)
	})

	v2AppsGroup.PUT("/{slug}/kv/{key}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		key := e.Request.PathValue("key")
		var body struct {
			Value any `json:"value"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 2*1024*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		entry, err := svc.SetKV(slug, key, body.Value, actorLabel(actor))
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusOK, entry)
	})

	v2AppsGroup.DELETE("/{slug}/kv/{key}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		key := e.Request.PathValue("key")
		if err := svc.DeleteKV(slug, key); err != nil {
			return handleServiceError(e, err, "key not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.GET("/tools/{slug}/blobs", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:read") {
			return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		normSlug := toolRec.GetString("slug")
		items, err := svc.ListToolBlobs(normSlug, sandboxOriginForTool(cfg, normSlug))
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.DELETE("/tools/{slug}/blobs/{packageId}/{version}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("data:write") {
			return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		pkgID := e.Request.PathValue("packageId")
		version := e.Request.PathValue("version")
		if err := svc.DeleteBlobRelease(slug, pkgID, version, actor, nil); err != nil {
			return handleServiceError(e, err, "blob release not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})
}

func parseWhereQueryParams(q url.Values) map[string]string {
	where := make(map[string]string)
	for _, raw := range q["where"] {
		for _, part := range strings.Split(raw, ",") {
			item := strings.TrimSpace(part)
			if item == "" {
				continue
			}
			idx := strings.IndexAny(item, ":=")
			if idx <= 0 {
				continue
			}
			k := strings.TrimSpace(item[:idx])
			v := strings.TrimSpace(item[idx+1:])
			if k != "" {
				where[k] = v
			}
		}
	}
	return where
}

func sandboxOriginForTool(cfg *config.Config, normSlug string) string {
	if cfg == nil {
		return ""
	}
	if cfg.SandboxWildcardDomain != "" {
		scheme := cfg.SandboxWildcardScheme
		if scheme == "" {
			scheme = "https"
		}
		return scheme + "://" + normSlug + "." + cfg.SandboxWildcardDomain
	}
	if cfg.SandboxBaseURL != "" {
		return strings.TrimRight(cfg.SandboxBaseURL, "/")
	}
	return ""
}
