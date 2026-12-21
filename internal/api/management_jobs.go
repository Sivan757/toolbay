package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/jobs"
	"github.com/Sivan757/toolbay/internal/service"
)

// RegisterJobsRoutes mounts per-tool sandboxed scheduled job endpoints under /api/toolbay/tools/{slug}/jobs.
func RegisterJobsRoutes(
	r *router.Router[*core.RequestEvent],
	jobsSvc *jobs.Service,
	authProvider *auth.Provider,
	svc *service.Service,
) {
	if r == nil || jobsSvc == nil {
		return
	}

	authGroup := r.Group("/api/toolbay")
	authGroup.BindFunc(RequireActor(authProvider, svc))

	authGroup.GET("/tools/{slug}/jobs/capabilities", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"capabilities": jobsSvc.Capabilities(actor),
		})
	})

	authGroup.GET("/tools/{slug}/jobs", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		items, canManage, err := jobsSvc.ListJobs(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"items":        items,
			"can_manage":   canManage,
			"capabilities": jobsSvc.Capabilities(actor),
		})
	})

	authGroup.POST("/tools/{slug}/jobs", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		var in jobs.CreateJobInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 128*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		job, err := jobsSvc.CreateJob(slug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"job": job})
	})

	authGroup.GET("/tools/{slug}/jobs/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		job, err := jobsSvc.GetJob(slug, id, actor)
		if err != nil {
			return handleServiceError(e, err, "scheduled job not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"job": job})
	})

	authGroup.PATCH("/tools/{slug}/jobs/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var in jobs.UpdateJobInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 128*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		job, err := jobsSvc.UpdateJob(slug, id, in, actor)
		if err != nil {
			return handleServiceError(e, err, "scheduled job not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"job": job})
	})

	authGroup.DELETE("/tools/{slug}/jobs/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("delete")) {
			return e.ForbiddenError("当前 API Token 缺少删除权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		if err := jobsSvc.DeleteJob(slug, id, actor); err != nil {
			return handleServiceError(e, err, "scheduled job not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.POST("/tools/{slug}/jobs/{id}/run", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("data:write")) {
			return e.ForbiddenError("当前 API Token 缺少执行权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var body struct {
			DryRun bool `json:"dry_run"`
		}
		if e.Request.Body != nil {
			_ = json.NewDecoder(io.LimitReader(e.Request.Body, 8*1024)).Decode(&body)
		}
		run, err := jobsSvc.RunManual(e.Request.Context(), slug, id, body.DryRun, actor)
		if err != nil {
			return handleServiceError(e, err, "scheduled job not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"run": run})
	})

	authGroup.GET("/tools/{slug}/jobs/{id}/runs", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		limit, _ := strconv.Atoi(strings.TrimSpace(e.Request.URL.Query().Get("limit")))
		runs, err := jobsSvc.ListRuns(slug, id, limit, actor)
		if err != nil {
			return handleServiceError(e, err, "scheduled job not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": runs})
	})
}
