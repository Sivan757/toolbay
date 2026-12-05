package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/oauth"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/skills"
	"github.com/Sivan757/toolbay/internal/token"
)

const actorContextKey = "toolbay_actor"

// RegisterManagementRoutes mounts ToolBay public and authenticated REST endpoints onto PocketBase.
func RegisterManagementRoutes(
	r *router.Router[*core.RequestEvent],
	svc *service.Service,
	authProvider *auth.Provider,
	signer *token.Signer,
	cfg *config.Config,
) {
	oauthStore := oauth.NewStore()

	// Public discovery, skill, and CLI distribution routes
	r.GET("/.well-known/oauth-authorization-server", func(e *core.RequestEvent) error {
		origin := requestOrigin(e.Request)
		return e.JSON(http.StatusOK, map[string]any{
			"issuer":                            origin,
			"authorization_endpoint":            origin + "/oauth/authorize",
			"token_endpoint":                    origin + "/api/toolbay/oauth/token",
			"device_authorization_endpoint":     origin + "/api/toolbay/oauth/device/code",
			"response_types_supported":          []string{"code"},
			"grant_types_supported":             []string{"authorization_code", "urn:ietf:params:oauth:grant-type:device_code"},
			"code_challenge_methods_supported":  []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
		})
	})

	serveSkill := func(e *core.RequestEvent) error {
		origin := requestOrigin(e.Request)
		e.Response.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		e.Response.Header().Set("Cache-Control", "no-cache")
		_, err := e.Response.Write(skills.RenderSkill(origin))
		return err
	}
	r.GET("/skills/toolbay/SKILL.md", serveSkill)
	r.GET("/skill/toolbay/SKILL.md", serveSkill)

	r.GET("/downloads/toolbay-cli.tgz", func(e *core.RequestEvent) error {
		e.Response.Header().Set("Content-Type", "application/gzip")
		e.Response.Header().Set("Content-Disposition", `attachment; filename="toolbay-cli.tgz"`)
		e.Response.Header().Set("Cache-Control", "public, max-age=300")
		_, err := e.Response.Write(skills.CLITarball())
		return err
	})

	// Public OAuth2 Device Flow & Token exchange routes
	r.POST("/api/toolbay/oauth/device/code", func(e *core.RequestEvent) error {
		var body struct {
			ClientID   string `json:"client_id"`
			DeviceName string `json:"device_name"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			body.ClientID = e.Request.FormValue("client_id")
			body.DeviceName = e.Request.FormValue("device_name")
		}
		rec, err := oauthStore.CreateDeviceCode(body.ClientID, body.DeviceName)
		if err != nil {
			return e.InternalServerError("failed to create device code", err)
		}
		origin := requestOrigin(e.Request)
		return e.JSON(http.StatusOK, map[string]any{
			"device_code":               rec.DeviceCode,
			"user_code":                 rec.UserCode,
			"verification_uri":          origin + "/device",
			"verification_uri_complete": origin + "/device?user_code=" + url.QueryEscape(rec.UserCode),
			"expires_in":                600,
			"interval":                  2,
		})
	})

	r.POST("/api/toolbay/oauth/token", func(e *core.RequestEvent) error {
		params, err := parseOAuthTokenParams(e.Request)
		if err != nil {
			return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid_request", "error_description": err.Error()})
		}
		switch params.GrantType {
		case "authorization_code":
			rec, err := oauthStore.ConsumeAuthCode(params.Code, params.ClientID, params.RedirectURI, params.CodeVerifier)
			if err != nil {
				return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": err.Error()})
			}
			minted, err := svc.CreateAPIToken("CLI · "+rec.DeviceName, []string{"publish", "read", "data"}, &rec.Actor)
			if err != nil {
				return e.JSON(http.StatusInternalServerError, map[string]string{"error": "server_error", "error_description": err.Error()})
			}
			return e.JSON(http.StatusOK, map[string]any{
				"access_token": minted.RawToken,
				"token_type":   "Bearer",
				"scope":        "publish read data",
				"token_id":     minted.Token.ID,
				"user":         rec.Actor,
			})

		case "urn:ietf:params:oauth:grant-type:device_code":
			status, actor, devName, err := oauthStore.PollDeviceCode(params.DeviceCode, params.ClientID)
			if status != "approved" || actor == nil {
				desc := status
				if err != nil {
					desc = err.Error()
				}
				return e.JSON(http.StatusBadRequest, map[string]string{"error": status, "error_description": desc})
			}
			minted, err := svc.CreateAPIToken("CLI · "+devName, []string{"publish", "read", "data"}, actor)
			if err != nil {
				return e.JSON(http.StatusInternalServerError, map[string]string{"error": "server_error", "error_description": err.Error()})
			}
			return e.JSON(http.StatusOK, map[string]any{
				"access_token": minted.RawToken,
				"token_type":   "Bearer",
				"scope":        "publish read data",
				"token_id":     minted.Token.ID,
				"user":         actor,
			})

		default:
			return e.JSON(http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		}
	})

	// Public routes
	r.GET("/api/toolbay/health", func(e *core.RequestEvent) error {
		return e.JSON(http.StatusOK, map[string]any{
			"status":  "ok",
			"version": config.AppVersion,
		})
	})

	r.GET("/api/toolbay/public/config", func(e *core.RequestEvent) error {
		return e.JSON(http.StatusOK, map[string]any{
			"sandbox_port":            cfg.SandboxPort,
			"sandbox_base_url":        cfg.SandboxBaseURL,
			"sandbox_wildcard_domain": cfg.SandboxWildcardDomain,
			"sandbox_wildcard_scheme": cfg.SandboxWildcardScheme,
			"version":                 config.AppVersion,
			"auth_mode":               authProvider.Mode(),
			"auth_pb_host":            authProvider.RemoteHost(),
			"registration_enabled":    true,
		})
	})

	r.GET("/api/toolbay/public/tools", func(e *core.RequestEvent) error {
		tools, err := svc.ListTools(nil, "all")
		if err != nil {
			return e.InternalServerError("failed to list public tools", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": tools})
	})

	// Auth endpoints (register & login via remote shared PocketBase or local fallback)
	r.POST("/api/toolbay/auth/register", func(e *core.RequestEvent) error {
		var in auth.RegisterInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		res, err := authProvider.Register(e.Request.Context(), in)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusCreated, res)
	})

	r.POST("/api/toolbay/auth/login", func(e *core.RequestEvent) error {
		var body struct {
			Identity string `json:"identity"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		res, err := authProvider.Login(e.Request.Context(), body.Identity, body.Password)
		if err != nil {
			return e.UnauthorizedError(err.Error(), err)
		}
		return e.JSON(http.StatusOK, res)
	})

	// Authenticated routes (PocketBase user/superuser JWT OR tb_... API Token)
	authGroup := r.Group("/api/toolbay")
	authGroup.BindFunc(RequireActor(authProvider, svc))

	authGroup.POST("/oauth/authorize", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		var body struct {
			ClientID            string `json:"client_id"`
			RedirectURI         string `json:"redirect_uri"`
			CodeChallenge       string `json:"code_challenge"`
			CodeChallengeMethod string `json:"code_challenge_method"`
			State               string `json:"state"`
			DeviceName          string `json:"device_name"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		code, err := oauthStore.CreateAuthCode(
			body.ClientID,
			body.RedirectURI,
			body.CodeChallenge,
			body.CodeChallengeMethod,
			body.DeviceName,
			*actor,
		)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		u, err := url.Parse(strings.TrimSpace(body.RedirectURI))
		if err != nil {
			return e.BadRequestError("invalid redirect_uri", err)
		}
		q := u.Query()
		q.Set("code", code)
		if body.State != "" {
			q.Set("state", body.State)
		}
		u.RawQuery = q.Encode()
		return e.JSON(http.StatusOK, map[string]any{
			"code":        code,
			"redirect_to": u.String(),
		})
	})

	authGroup.GET("/oauth/device/lookup", func(e *core.RequestEvent) error {
		rec, err := oauthStore.LookupUserCode(e.Request.URL.Query().Get("user_code"))
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"user_code":   rec.UserCode,
			"device_name": rec.DeviceName,
			"client_id":   rec.ClientID,
			"status":      rec.Status,
		})
	})

	authGroup.POST("/oauth/device/approve", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		var body struct {
			UserCode string `json:"user_code"`
			Action   string `json:"action"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		approve := !strings.EqualFold(strings.TrimSpace(body.Action), "deny")
		rec, err := oauthStore.ApproveDevice(body.UserCode, *actor, approve)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"status":    rec.Status,
			"user_code": rec.UserCode,
		})
	})

	authGroup.GET("/me", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		return e.JSON(http.StatusOK, map[string]any{
			"authenticated": true,
			"user":          actor,
			"auth_mode":     authProvider.Mode(),
			"auth_pb_host":  authProvider.RemoteHost(),
		})
	})

	authGroup.GET("/console/overview", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		days, _ := strconv.Atoi(e.Request.URL.Query().Get("days"))
		overview, err := svc.GetConsoleOverview(actor, days)
		if err != nil {
			return handleServiceError(e, err, "failed to load console overview")
		}
		return e.JSON(http.StatusOK, overview)
	})

	authGroup.GET("/tools", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		scope := e.Request.URL.Query().Get("scope")
		tools, err := svc.ListTools(actor, scope)
		if err != nil {
			return e.InternalServerError("failed to list tools", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": tools})
	})

	authGroup.GET("/tools/{slug}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		tool, err := svc.GetTool(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		var versions []service.VersionDTO
		if tool.CanManage {
			versions, err = svc.ListVersions(slug, actor)
			if err != nil {
				return handleServiceError(e, err, "failed to list versions")
			}
		} else {
			versions = []service.VersionDTO{}
		}
		resp := map[string]any{
			"tool":     tool,
			"versions": versions,
		}
		if tool.CanManage && signer != nil {
			if pt, ptErr := signer.IssuePreviewToken(tool.Slug, 2*time.Hour); ptErr == nil {
				resp["preview_token"] = pt
			}
		}
		return e.JSON(http.StatusOK, resp)
	})

	authGroup.GET("/tools/{slug}/analytics", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		days, _ := strconv.Atoi(e.Request.URL.Query().Get("days"))
		res, err := svc.GetToolAnalytics(slug, days)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, res)
	})

	authGroup.GET("/tools/{slug}/feedback", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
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

	authGroup.POST("/tools/publish", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		in, err := parsePublishRequest(e.Request)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		tool, ver, err := svc.Publish(*in, actor)
		if err != nil {
			if errors.Is(err, service.ErrForbidden) {
				return e.ForbiddenError(err.Error(), err)
			}
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusCreated, map[string]any{
			"tool":    tool,
			"version": ver,
		})
	})

	authGroup.PATCH("/tools/{slug}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		var in service.UpdateToolInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 1<<20)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		tool, err := svc.UpdateTool(slug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"tool": tool})
	})

	authGroup.DELETE("/tools/{slug}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		if err := svc.DeleteTool(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.GET("/tools/{slug}/versions", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		versions, err := svc.ListVersions(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": versions})
	})

	authGroup.POST("/tools/{slug}/versions/{version}/activate", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		ver, err := strconv.Atoi(e.Request.PathValue("version"))
		if err != nil || ver <= 0 {
			return e.BadRequestError("invalid version number", err)
		}
		tool, err := svc.ActivateVersion(slug, ver, actor)
		if err != nil {
			return handleServiceError(e, err, "tool or version not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"tool": tool})
	})

	// Online Data Management routes (owner or admin only)
	authGroup.GET("/tools/{slug}/data/summary", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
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

	authGroup.GET("/tools/{slug}/data/tables/{table}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		table := e.Request.PathValue("table")
		limit, _ := strconv.Atoi(e.Request.URL.Query().Get("limit"))
		rows, err := svc.ListRows(slug, table, limit)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": rows})
	})

	authGroup.POST("/tools/{slug}/data/tables/{table}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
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

	authGroup.PATCH("/tools/{slug}/data/tables/{table}/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		table := e.Request.PathValue("table")
		id := e.Request.PathValue("id")
		var body struct {
			Data    map[string]any `json:"data"`
			Replace bool           `json:"replace"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 2*1024*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		row, err := svc.UpdateRow(slug, table, id, body.Data, body.Replace)
		if err != nil {
			return handleServiceError(e, err, "row not found")
		}
		return e.JSON(http.StatusOK, row)
	})

	authGroup.DELETE("/tools/{slug}/data/tables/{table}/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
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

	authGroup.GET("/tools/{slug}/data/export/{table}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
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

	authGroup.PUT("/tools/{slug}/data/kv/{key}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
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

	authGroup.DELETE("/tools/{slug}/data/kv/{key}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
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

	// Personal API Tokens management (scoped per user; admins see all)
	authGroup.GET("/tokens", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		items, err := svc.ListAPITokens(actor)
		if err != nil {
			return e.InternalServerError("failed to list tokens", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.POST("/tokens", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		var body struct {
			Name   string   `json:"name"`
			Scopes []string `json:"scopes"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		res, err := svc.CreateAPIToken(body.Name, body.Scopes, actor)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusCreated, res)
	})

	authGroup.DELETE("/tokens/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		id := e.Request.PathValue("id")
		if err := svc.DeleteAPIToken(id, actor); err != nil {
			return handleServiceError(e, err, "token not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})
}

// RequireActor authenticates either a `tb_...` API token or a remote/local PocketBase JWT.
func RequireActor(authProvider *auth.Provider, svc *service.Service) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		actor, err := ResolveActor(e.Request, authProvider, svc)
		if err != nil || actor == nil {
			return e.UnauthorizedError("请先登录或提供有效的 ToolBay API Token", err)
		}
		e.Set(actorContextKey, actor)
		return e.Next()
	}
}

// ResolveActor extracts and verifies the caller's identity from Bearer JWT or `tb_...` token.
func ResolveActor(r *http.Request, authProvider *auth.Provider, svc *service.Service) (*auth.Actor, error) {
	if raw := ExtractAPIToken(r); raw != "" {
		return svc.ValidateAPIToken(raw)
	}
	if jwt := ExtractBearerJWT(r); jwt != "" {
		return authProvider.VerifyJWT(r.Context(), jwt)
	}
	return nil, errors.New("missing credentials")
}

// ActorFromEvent returns the authenticated Actor from RequestEvent context.
func ActorFromEvent(e *core.RequestEvent) *auth.Actor {
	if v := e.Get(actorContextKey); v != nil {
		if a, ok := v.(*auth.Actor); ok {
			return a
		}
	}
	return nil
}

// ExtractAPIToken reads a `tb_...` token from Authorization Bearer or X-ToolBay-API-Key.
func ExtractAPIToken(r *http.Request) string {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		tok := strings.TrimSpace(authHeader[7:])
		if strings.HasPrefix(tok, "tb_") {
			return tok
		}
	}
	if key := strings.TrimSpace(r.Header.Get("X-ToolBay-API-Key")); strings.HasPrefix(key, "tb_") {
		return key
	}
	return ""
}

// ExtractBearerJWT extracts a non-tb_ Bearer JWT from Authorization header.
func ExtractBearerJWT(r *http.Request) string {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		tok := strings.TrimSpace(authHeader[7:])
		if tok != "" && !strings.HasPrefix(tok, "tb_") {
			return tok
		}
	}
	return ""
}

func handleServiceError(e *core.RequestEvent, err error, notFoundMsg string) error {
	if errors.Is(err, service.ErrForbidden) {
		return e.ForbiddenError(err.Error(), err)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return e.NotFoundError(notFoundMsg, err)
	}
	return e.BadRequestError(err.Error(), err)
}

func actorLabel(actor *auth.Actor) string {
	if actor == nil {
		return "anonymous"
	}
	if actor.Email != "" {
		return actor.Email
	}
	return actor.ID
}

func parsePublishRequest(r *http.Request) (*service.PublishInput, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(cas.MaxZipTotalBytes + 2*1024*1024); err != nil {
			return nil, fmt.Errorf("invalid multipart upload: %w", err)
		}
		in := &service.PublishInput{
			Slug:        r.FormValue("slug"),
			Name:        r.FormValue("name"),
			Description: r.FormValue("description"),
			Category:    r.FormValue("category"),
			Changelog:   r.FormValue("changelog"),
			Visibility:  r.FormValue("visibility"),
			Activate:    parseOptBool(r.FormValue("activate"), true),
		}
		if v := strings.TrimSpace(r.FormValue("strict_csp")); v != "" {
			b := parseOptBool(v, true)
			in.StrictCSP = &b
		}
		if v := strings.TrimSpace(r.FormValue("allow_external_cdn")); v != "" {
			b := parseOptBool(v, false)
			in.AllowExternalCDN = &b
		}
		if r.MultipartForm != nil {
			if vals, ok := r.MultipartForm.Value["passcode"]; ok && len(vals) > 0 {
				p := vals[0]
				in.Passcode = &p
			}
		}

		file, header, err := r.FormFile("file")
		if err == nil {
			defer file.Close()
			data, readErr := io.ReadAll(io.LimitReader(file, cas.MaxZipTotalBytes+1024))
			if readErr != nil {
				return nil, readErr
			}
			lowerName := strings.ToLower(header.Filename)
			if strings.HasSuffix(lowerName, ".zip") || (len(data) >= 4 && data[0] == 'P' && data[1] == 'K') {
				in.ZIPBytes = data
				in.SourceType = "zip"
			} else {
				in.HTMLBytes = data
				in.SourceType = "html"
			}
			return in, nil
		}

		if html := r.FormValue("html"); strings.TrimSpace(html) != "" {
			in.HTMLBytes = []byte(html)
			in.SourceType = "html"
			return in, nil
		}
		return nil, errors.New("missing uploaded file or html field")
	}

	var body struct {
		Slug             string  `json:"slug"`
		Name             string  `json:"name"`
		Description      string  `json:"description"`
		Category         string  `json:"category"`
		Changelog        string  `json:"changelog"`
		Visibility       string  `json:"visibility"`
		Passcode         *string `json:"passcode"`
		StrictCSP        *bool   `json:"strict_csp"`
		AllowExternalCDN *bool   `json:"allow_external_cdn"`
		HTML             string  `json:"html"`
		Activate         *bool   `json:"activate"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, cas.MaxHTMLBytes+1024*1024)).Decode(&body); err != nil {
		return nil, errors.New("invalid JSON publish body")
	}
	activate := true
	if body.Activate != nil {
		activate = *body.Activate
	}
	return &service.PublishInput{
		Slug:             body.Slug,
		Name:             body.Name,
		Description:      body.Description,
		Category:         body.Category,
		Changelog:        body.Changelog,
		Visibility:       body.Visibility,
		Passcode:         body.Passcode,
		StrictCSP:        body.StrictCSP,
		AllowExternalCDN: body.AllowExternalCDN,
		SourceType:       "html",
		HTMLBytes:        []byte(body.HTML),
		Activate:         activate,
	}, nil
}

func parseOptBool(raw string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

type oauthTokenParams struct {
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	ClientID     string `json:"client_id"`
	CodeVerifier string `json:"code_verifier"`
	DeviceCode   string `json:"device_code"`
}

func parseOAuthTokenParams(r *http.Request) (*oauthTokenParams, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var p oauthTokenParams
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&p); err != nil {
			return nil, err
		}
		return &p, nil
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return &oauthTokenParams{
		GrantType:    r.FormValue("grant_type"),
		Code:         r.FormValue("code"),
		RedirectURI:  r.FormValue("redirect_uri"),
		ClientID:     r.FormValue("client_id"),
		CodeVerifier: r.FormValue("code_verifier"),
		DeviceCode:   r.FormValue("device_code"),
	}, nil
}
