package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/service"
)

// RegisterNotificationRoutes mounts reusable Connection and per-tool Notification Rule/Delivery endpoints
// matching ADR-0002 §5.3.
func RegisterNotificationRoutes(
	r *router.Router[*core.RequestEvent],
	notifySvc *notify.Service,
	authProvider *auth.Provider,
	svc *service.Service,
) {
	if r == nil || notifySvc == nil {
		return
	}

	authGroup := r.Group("/api/toolbay")
	authGroup.BindFunc(RequireActor(authProvider, svc))

	// --- Reusable Notification Channels (Connections) ---

	authGroup.GET("/connections", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		q := e.Request.URL.Query()
		scopeFilter := strings.TrimSpace(q.Get("scope"))
		wsFilter := strings.TrimSpace(q.Get("workspace_id"))
		if wsFilter == "" {
			wsFilter = strings.TrimSpace(q.Get("workspace"))
		}
		items, err := notifySvc.ListConnections(actor, scopeFilter, wsFilter)
		if err != nil {
			return handleNotifyError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.POST("/connections", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		var in notify.CreateConnectionInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		conn, err := notifySvc.CreateConnection(in, actor)
		if err != nil {
			return handleNotifyError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"connection": conn})
	})

	authGroup.PATCH("/connections/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		id := e.Request.PathValue("id")
		var in notify.UpdateConnectionInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		conn, err := notifySvc.UpdateConnection(id, in, actor)
		if err != nil {
			return handleNotifyError(e, err, "connection not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"connection": conn})
	})

	authGroup.DELETE("/connections/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("delete")) {
			return e.ForbiddenError("当前 API Token 缺少删除权限", nil)
		}
		id := e.Request.PathValue("id")
		if err := notifySvc.DeleteConnection(id, actor); err != nil {
			return handleNotifyError(e, err, "connection not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.POST("/connections/{id}/test", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		id := e.Request.PathValue("id")
		deliv, err := notifySvc.TestConnection(id, actor)
		if err != nil {
			return handleNotifyError(e, err, "connection not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"delivery": deliv})
	})

	// --- Per-Tool Notification Rules & Delivery Logs ---

	authGroup.GET("/tools/{slug}/notifications/rules", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		rules, deliveries, err := notifySvc.ListRules(slug, actor)
		if err != nil {
			return handleNotifyError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"rules":      rules,
			"deliveries": deliveries,
		})
	})

	authGroup.POST("/tools/{slug}/notifications/rules", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		var in notify.CreateRuleInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		rule, err := notifySvc.CreateRule(slug, in, actor)
		if err != nil {
			return handleNotifyError(e, err, "tool not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"rule": rule})
	})

	authGroup.PATCH("/tools/{slug}/notifications/rules/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var in notify.UpdateRuleInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		rule, err := notifySvc.UpdateRule(slug, id, in, actor)
		if err != nil {
			return handleNotifyError(e, err, "notification rule not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"rule": rule})
	})

	authGroup.DELETE("/tools/{slug}/notifications/rules/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("deploy") && !actor.HasScope("delete")) {
			return e.ForbiddenError("当前 API Token 缺少删除权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		if err := notifySvc.DeleteRule(slug, id, actor); err != nil {
			return handleNotifyError(e, err, "notification rule not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.POST("/tools/{slug}/notifications/rules/{id}/test", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		id := e.Request.PathValue("id")
		var body struct {
			RespectCondition bool `json:"respect_condition"`
		}
		if e.Request.Body != nil {
			decErr := json.NewDecoder(io.LimitReader(e.Request.Body, 8*1024)).Decode(&body)
			if decErr != nil && !errors.Is(decErr, io.EOF) {
				return e.BadRequestError("invalid JSON payload", decErr)
			}
		}
		deliv, err := notifySvc.TestRuleWithOptions(slug, id, actor, body.RespectCondition)
		if err != nil {
			return handleNotifyError(e, err, "notification rule not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"delivery": deliv})
	})

	authGroup.GET("/tools/{slug}/notifications/deliveries", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		q := e.Request.URL.Query()
		ruleID := strings.TrimSpace(q.Get("rule_id"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		items, err := notifySvc.ListDeliveries(slug, ruleID, limit, actor)
		if err != nil {
			return handleNotifyError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})
}

func handleNotifyError(e *core.RequestEvent, err error, notFoundMsg string) error {
	if errors.Is(err, notify.ErrConflict) {
		return e.JSON(http.StatusConflict, map[string]any{
			"error":   err.Error(),
			"message": err.Error(),
			"code":    "conflict",
		})
	}
	if errors.Is(err, notify.ErrNotImplemented) {
		return e.JSON(http.StatusNotImplemented, map[string]any{
			"error":   err.Error(),
			"message": err.Error(),
			"code":    "not_implemented",
		})
	}
	if errors.Is(err, notify.ErrValidation) {
		return e.BadRequestError(err.Error(), err)
	}
	if errors.Is(err, notify.ErrForbidden) || errors.Is(err, notify.ErrQuotaExceeded) {
		return e.ForbiddenError(err.Error(), err)
	}
	if errors.Is(err, notify.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
		return e.NotFoundError(notFoundMsg, err)
	}
	return e.BadRequestError(err.Error(), err)
}
