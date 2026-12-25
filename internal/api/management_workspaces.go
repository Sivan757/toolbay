package api

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/service"
)

func registerManagementWorkspaceRoutes(
	authGroup *router.RouterGroup[*core.RequestEvent],
	v2WorkspacesGroup *router.RouterGroup[*core.RequestEvent],
	svc *service.Service,
) {
	if v2WorkspacesGroup != nil {
		v2WorkspacesGroup.GET("/{idOrSlug}/storage", func(e *core.RequestEvent) error {
			actor := ActorFromEvent(e)
			if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
				return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
			}
			idOrSlug := e.Request.PathValue("idOrSlug")
			summary, err := svc.GetWorkspaceStorage(idOrSlug, actor)
			if err != nil {
				return handleServiceError(e, err, "workspace not found")
			}
			return e.JSON(http.StatusOK, summary)
		})
	}
	authGroup.GET("/workspaces", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		includeAll := parseOptBool(e.Request.URL.Query().Get("all"), false)
		if includeAll && !actor.IsAdmin {
			includeAll = false
		}
		items, err := svc.ListWorkspaces(actor, includeAll)
		if err != nil {
			return handleServiceError(e, err, "failed to list workspaces")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.POST("/workspaces", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		var in service.CreateWorkspaceInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		ws, err := svc.CreateWorkspace(in, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"workspace": ws})
	})

	authGroup.GET("/workspaces/{idOrSlug}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		ws, err := svc.GetWorkspace(idOrSlug, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"workspace": ws})
	})

	authGroup.PATCH("/workspaces/{idOrSlug}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		var in service.UpdateWorkspaceInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		ws, err := svc.UpdateWorkspace(idOrSlug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"workspace": ws})
	})

	authGroup.DELETE("/workspaces/{idOrSlug}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("delete") {
			return e.ForbiddenError("当前 API Token 缺少 delete 权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		if err := svc.DeleteWorkspace(idOrSlug, actor); err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.GET("/workspaces/{idOrSlug}/members", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		items, err := svc.ListWorkspaceMembers(idOrSlug, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.POST("/workspaces/{idOrSlug}/members", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		var in service.AddWorkspaceMemberInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		member, err := svc.AddWorkspaceMember(idOrSlug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace or target user not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"member": member})
	})

	authGroup.PATCH("/workspaces/{idOrSlug}/members/{userId}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		userID := e.Request.PathValue("userId")
		var body struct {
			Role string `json:"role"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		member, err := svc.UpdateWorkspaceMember(idOrSlug, userID, body.Role, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace member not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"member": member})
	})

	authGroup.DELETE("/workspaces/{idOrSlug}/members/{userId}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("delete")) {
			return e.ForbiddenError("当前 API Token 缺少删除权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		userID := e.Request.PathValue("userId")
		if err := svc.RemoveWorkspaceMember(idOrSlug, userID, actor); err != nil {
			return handleServiceError(e, err, "workspace member not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.GET("/workspaces/{idOrSlug}/private-hosts", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		dto, err := svc.GetWorkspacePrivateHosts(idOrSlug, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, dto)
	})

	setWorkspacePrivateHostsHandler := func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.IsAdmin || actor.IsScopedToken() || actor.WorkspaceID != "" {
			return e.ForbiddenError("仅平台管理员可分配工作空间内网主机白名单", nil)
		}
		idOrSlug := e.Request.PathValue("idOrSlug")
		var body struct {
			PrivateHosts []string `json:"private_hosts"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		dto, err := svc.SetWorkspacePrivateHosts(idOrSlug, body.PrivateHosts, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, dto)
	}
	authGroup.PUT("/workspaces/{idOrSlug}/private-hosts", setWorkspacePrivateHostsHandler)
	authGroup.PATCH("/workspaces/{idOrSlug}/private-hosts", setWorkspacePrivateHostsHandler)
}
