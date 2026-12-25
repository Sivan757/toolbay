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
	"github.com/Sivan757/toolbay/internal/functions"
	"github.com/Sivan757/toolbay/internal/service"
)

// RegisterFunctionsRoutes mounts per-tool request function CRUD, dry-run test, and log endpoints
// under /api/toolbay/tools/{slug}/functions.
func RegisterFunctionsRoutes(
	r *router.Router[*core.RequestEvent],
	fnSvc *functions.Service,
	authProvider *auth.Provider,
	svc *service.Service,
) {
	if r == nil || fnSvc == nil {
		return
	}

	authGroup := r.Group("/api/toolbay")
	authGroup.BindFunc(RequireActor(authProvider, svc))

	authGroup.GET("/tools/{slug}/functions/capabilities", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		return e.JSON(http.StatusOK, map[string]any{
			"capabilities": fnSvc.CapabilitiesForTool(slug, actor),
		})
	})

	authGroup.GET("/tools/{slug}/functions/logs", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		q := e.Request.URL.Query()
		fnID := strings.TrimSpace(q.Get("function_id"))
		status := strings.TrimSpace(q.Get("status"))
		limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
		items, err := fnSvc.ListLogs(slug, fnID, status, limit, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.GET("/tools/{slug}/functions", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		items, canManage, err := fnSvc.ListFunctions(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"items":        items,
			"can_manage":   canManage,
			"capabilities": fnSvc.CapabilitiesForTool(slug, actor),
		})
	})

	authGroup.POST("/tools/{slug}/functions", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		var in functions.CreateFunctionInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 256*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		fn, err := fnSvc.CreateFunction(slug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"function": fn})
	})

	authGroup.GET("/tools/{slug}/functions/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		fn, err := fnSvc.GetFunction(slug, id, actor)
		if err != nil {
			return handleServiceError(e, err, "function not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"function": fn})
	})

	authGroup.PATCH("/tools/{slug}/functions/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var in functions.UpdateFunctionInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 256*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		fn, err := fnSvc.UpdateFunction(slug, id, in, actor)
		if err != nil {
			return handleServiceError(e, err, "function not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"function": fn})
	})

	authGroup.DELETE("/tools/{slug}/functions/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("delete")) {
			return e.ForbiddenError("当前 API Token 缺少删除权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		if err := fnSvc.DeleteFunction(slug, id, actor); err != nil {
			return handleServiceError(e, err, "function not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.POST("/tools/{slug}/functions/{id}/test", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("data:write")) {
			return e.ForbiddenError("当前 API Token 缺少执行权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var in functions.FunctionTestInput
		if e.Request.Body != nil {
			decErr := json.NewDecoder(io.LimitReader(e.Request.Body, 2*1024*1024)).Decode(&in)
			if decErr != nil && !errors.Is(decErr, io.EOF) {
				return e.BadRequestError("invalid JSON payload", decErr)
			}
		}
		res, err := fnSvc.TestFunction(e.Request.Context(), slug, id, in, actor)
		if err != nil {
			return handleServiceError(e, err, "function not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"result": res})
	})

	authGroup.GET("/tools/{slug}/functions/{id}/logs", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		limit, _ := strconv.Atoi(strings.TrimSpace(e.Request.URL.Query().Get("limit")))
		items, err := fnSvc.ListLogs(slug, id, "", limit, actor)
		if err != nil {
			return handleServiceError(e, err, "function not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})
}
