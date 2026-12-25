package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/workflows"
)

// RegisterWorkflowsRoutes mounts per-tool durable workflow CRUD, trigger, run inspection,
// and event signal endpoints under /api/toolbay/tools/{slug}/workflows.
func RegisterWorkflowsRoutes(
	r *router.Router[*core.RequestEvent],
	wfSvc *workflows.Service,
	authProvider *auth.Provider,
	svc *service.Service,
) {
	if r == nil || wfSvc == nil {
		return
	}

	authGroup := r.Group("/api/toolbay")
	authGroup.BindFunc(RequireActor(authProvider, svc))

	authGroup.GET("/tools/{slug}/workflows/capabilities", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"capabilities": wfSvc.Capabilities(),
		})
	})

	authGroup.POST("/tools/{slug}/workflows/signal", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("data:write")) {
			return e.ForbiddenError("当前 API Token 缺少执行权限", nil)
		}
		slug := e.Request.PathValue("slug")
		var in workflows.SignalEventInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 256*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		res, err := wfSvc.SignalEvent(e.Request.Context(), slug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, res)
	})

	authGroup.GET("/tools/{slug}/workflows", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		items, canManage, err := wfSvc.ListWorkflows(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"items":        items,
			"can_manage":   canManage,
			"capabilities": wfSvc.Capabilities(),
		})
	})

	authGroup.POST("/tools/{slug}/workflows", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		var in workflows.CreateWorkflowInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 256*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		wf, err := wfSvc.CreateWorkflow(slug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"workflow": wf})
	})

	authGroup.GET("/tools/{slug}/workflows/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		wf, err := wfSvc.GetWorkflow(slug, id, actor)
		if err != nil {
			return handleServiceError(e, err, "workflow not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"workflow": wf})
	})

	authGroup.PATCH("/tools/{slug}/workflows/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var in workflows.UpdateWorkflowInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 256*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		wf, err := wfSvc.UpdateWorkflow(slug, id, in, actor)
		if err != nil {
			return handleServiceError(e, err, "workflow not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"workflow": wf})
	})

	authGroup.DELETE("/tools/{slug}/workflows/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("delete")) {
			return e.ForbiddenError("当前 API Token 缺少删除权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		if err := wfSvc.DeleteWorkflow(slug, id, actor); err != nil {
			return handleServiceError(e, err, "workflow not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.POST("/tools/{slug}/workflows/{id}/run", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("data:write")) {
			return e.ForbiddenError("当前 API Token 缺少执行权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var body struct {
			Input any `json:"input"`
		}
		if e.Request.Body != nil {
			decErr := json.NewDecoder(io.LimitReader(e.Request.Body, 256*1024)).Decode(&body)
			if decErr != nil && !errors.Is(decErr, io.EOF) {
				return e.BadRequestError("invalid JSON payload", decErr)
			}
		}
		run, err := wfSvc.TriggerRun(e.Request.Context(), slug, id, body.Input, actor)
		if err != nil {
			return handleServiceError(e, err, "workflow not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"run": run})
	})

	authGroup.GET("/tools/{slug}/workflows/{id}/runs", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		limit, _ := strconv.Atoi(strings.TrimSpace(e.Request.URL.Query().Get("limit")))
		items, err := wfSvc.ListRuns(slug, id, limit, actor)
		if err != nil {
			return handleServiceError(e, err, "workflow not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.GET("/tools/{slug}/workflows/{id}/runs/{runId}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		runID := e.Request.PathValue("runId")
		run, steps, err := wfSvc.GetRunWithSteps(slug, id, runID, actor)
		if err != nil {
			return handleServiceError(e, err, "workflow run not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"run":   run,
			"steps": steps,
		})
	})

	authGroup.POST("/tools/{slug}/workflows/{id}/runs/{runId}/cancel", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("data:write")) {
			return e.ForbiddenError("当前 API Token 缺少执行权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		runID := e.Request.PathValue("runId")
		run, err := wfSvc.CancelRun(slug, id, runID, actor)
		if err != nil {
			return handleServiceError(e, err, "workflow run not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"run": run})
	})
}
