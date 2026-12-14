package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/service"
)

func registerManagementAppAPIRoutes(
	authGroup *router.RouterGroup[*core.RequestEvent],
	appsGroup *router.RouterGroup[*core.RequestEvent],
	svc *service.Service,
) {
	// Declarative App API manifest management routes
	authGroup.GET("/tools/{slug}/api-spec", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		normSlug := toolRec.GetString("slug")
		spec, raw, err := svc.GetAppAPISpec(normSlug)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"tool":     normSlug,
			"api_spec": spec,
			"raw":      raw,
		})
	})

	authGroup.PUT("/tools/{slug}/api-spec", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		normSlug := toolRec.GetString("slug")
		rawBody, err := io.ReadAll(io.LimitReader(e.Request.Body, service.MaxAppAPISpecBytes+32*1024))
		if err != nil {
			return e.BadRequestError("failed to read request body", err)
		}
		rawSpec, err := extractAPISpecPayload(rawBody)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		spec, normRaw, err := svc.SetAppAPISpec(normSlug, rawSpec)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"tool":     normSlug,
			"api_spec": spec,
			"raw":      normRaw,
		})
	})

	authGroup.DELETE("/tools/{slug}/api-spec", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		if _, _, err := svc.SetAppAPISpec(toolRec.GetString("slug"), ""); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"cleared": true})
	})

	// Signed Outbound Webhooks management routes
	authGroup.GET("/tools/{slug}/webhooks", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		webhooks, deliveries, err := svc.ListWebhooks(toolRec.GetString("slug"))
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"webhooks":   webhooks,
			"deliveries": deliveries,
		})
	})

	authGroup.POST("/tools/{slug}/webhooks", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		var in service.CreateWebhookInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		res, err := svc.CreateWebhook(toolRec.GetString("slug"), in, actorLabel(actor))
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusCreated, res)
	})

	authGroup.PATCH("/tools/{slug}/webhooks/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		id := e.Request.PathValue("id")
		var in service.UpdateWebhookInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		wh, err := svc.UpdateWebhook(toolRec.GetString("slug"), id, in)
		if err != nil {
			return handleServiceError(e, err, "webhook not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"webhook": wh})
	})

	authGroup.DELETE("/tools/{slug}/webhooks/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		id := e.Request.PathValue("id")
		if err := svc.DeleteWebhook(toolRec.GetString("slug"), id); err != nil {
			return handleServiceError(e, err, "webhook not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.POST("/tools/{slug}/webhooks/{id}/test", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		id := e.Request.PathValue("id")
		deliv, err := svc.TestWebhook(toolRec.GetString("slug"), id)
		if err != nil {
			return handleServiceError(e, err, "webhook not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"delivery": deliv})
	})

	// Per-app declarative runtime API & OpenAPI 3.1 endpoints
	appsGroup.GET("/{slug}/openapi.json", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		doc, err := svc.BuildOpenAPI31Spec(toolRec.GetString("slug"), requestOrigin(e.Request))
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, doc)
	})

	appsGroup.GET("/{slug}/actions", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || (!actor.HasScope("read") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return e.ForbiddenError("当前 API Token 缺少读取权限", nil)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		normSlug := toolRec.GetString("slug")
		spec, err := svc.ListAppActions(normSlug)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"tool":        normSlug,
			"title":       spec.Title,
			"description": spec.Description,
			"actions":     spec.Actions,
		})
	})

	appsGroup.POST("/{slug}/actions/{action}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		normSlug := toolRec.GetString("slug")
		actionName := e.Request.PathValue("action")
		actionSpec, err := svc.GetAppAction(normSlug, actionName)
		if err != nil {
			return handleServiceError(e, err, "action not found")
		}
		if service.IsReadOnlyActionKind(actionSpec.Kind) {
			if actor == nil || !actor.HasScope("data:read") {
				return e.ForbiddenError("当前 API Token 缺少 data:read 权限", nil)
			}
		} else {
			if actor == nil || !actor.HasScope("data:write") {
				return e.ForbiddenError("当前 API Token 缺少 data:write 权限", nil)
			}
		}
		input, err := parseActionInvocationInput(e.Request, *actionSpec)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		res, err := svc.ExecuteAppAction(normSlug, actionName, input, actorLabel(actor))
		if err != nil {
			return handleServiceError(e, err, "action or target record not found")
		}
		return e.JSON(http.StatusOK, res)
	})
}

func extractAPISpecPayload(rawBody []byte) (string, error) {
	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 {
		return "", nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return "", errors.New("invalid JSON payload")
	}
	if rawField, ok := envelope["raw"]; ok {
		var s string
		if err := json.Unmarshal(rawField, &s); err != nil {
			return "", errors.New("raw field must be a JSON string")
		}
		return s, nil
	}
	if specField, ok := envelope["api_spec"]; ok {
		return decodeRawOrObjectJSON(specField)
	}
	return string(trimmed), nil
}

func decodeRawOrObjectJSON(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return s, nil
	}
	return string(trimmed), nil
}

func parseActionInvocationInput(r *http.Request, action service.AppActionSpec) (map[string]any, error) {
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
	if err != nil {
		return nil, errors.New("failed to read request body")
	}
	trimmed := bytes.TrimSpace(rawBytes)
	if len(trimmed) == 0 {
		return map[string]any{}, nil
	}
	var body map[string]any
	if err := json.Unmarshal(trimmed, &body); err != nil {
		return nil, errors.New("invalid JSON payload")
	}
	if body == nil {
		return map[string]any{}, nil
	}
	if len(body) == 1 {
		if nested, ok := body["params"].(map[string]any); ok {
			hasParamsField := false
			for _, p := range action.Params {
				if p.Name == "params" {
					hasParamsField = true
					break
				}
			}
			if !hasParamsField {
				return nested, nil
			}
		}
	}
	return body, nil
}
