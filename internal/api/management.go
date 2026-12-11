package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
	limiter := newRateLimiter()
	antiSpam := NewAntiSpam(cfg.Secret, cfg.TurnstileSiteKey, cfg.TurnstileSecretKey)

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

	serveSkillRef := func(e *core.RequestEvent) error {
		origin := requestOrigin(e.Request)
		content, ok := skills.RenderReference(e.Request.PathValue("name"), origin)
		if !ok {
			return e.NotFoundError("skill reference not found", nil)
		}
		e.Response.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		e.Response.Header().Set("Cache-Control", "no-cache")
		_, err := e.Response.Write(content)
		return err
	}
	r.GET("/skills/toolbay/references/{name}", serveSkillRef)
	r.GET("/skill/toolbay/references/{name}", serveSkillRef)

	serveSkillManifest := func(e *core.RequestEvent) error {
		origin := requestOrigin(e.Request)
		e.Response.Header().Set("Cache-Control", "no-cache")
		return e.JSON(http.StatusOK, skills.BuildManifest(origin, config.AppVersion))
	}
	r.GET("/skills/toolbay/manifest.json", serveSkillManifest)
	r.GET("/skill/toolbay/manifest.json", serveSkillManifest)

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
		settings := svc.GetRuntimeSettings()
		customDomains := cfg.CustomDomains
		if customDomains == nil {
			customDomains = map[string]string{}
		}
		return e.JSON(http.StatusOK, map[string]any{
			"sandbox_port":            cfg.SandboxPort,
			"sandbox_base_url":        cfg.SandboxBaseURL,
			"sandbox_wildcard_domain": cfg.SandboxWildcardDomain,
			"sandbox_wildcard_scheme": cfg.SandboxWildcardScheme,
			"custom_domains":          customDomains,
			"version":                 config.AppVersion,
			"auth_mode":               authProvider.Mode(),
			"registration_enabled":    true,
			"turnstile_site_key":      antiSpam.TurnstileSiteKey(),
			"require_invite":          settings.RequireInvite,
			"default_max_tools":       settings.DefaultMaxTools,
			"default_max_versions":    settings.DefaultMaxVersions,
		})
	})

	r.GET("/api/toolbay/public/tools", func(e *core.RequestEvent) error {
		tools, err := svc.ListTools(nil, "all")
		if err != nil {
			return e.InternalServerError("failed to list public tools", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": tools})
	})

	r.GET("/api/toolbay/auth/challenge", func(e *core.RequestEvent) error {
		if antiSpam.TurnstileEnabled() {
			return e.JSON(http.StatusOK, map[string]any{
				"mode":               "turnstile",
				"turnstile_site_key": antiSpam.TurnstileSiteKey(),
			})
		}
		challenge, err := antiSpam.IssuePoWChallenge(DefaultPoWDifficulty)
		if err != nil {
			return e.InternalServerError("failed to issue auth challenge", err)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"mode":       "pow",
			"challenge":  challenge,
			"difficulty": DefaultPoWDifficulty,
		})
	})

	// Auth endpoints (register & login via remote shared PocketBase or local fallback)
	r.POST("/api/toolbay/auth/register", func(e *core.RequestEvent) error {
		ip := ClientIP(e.Request)
		if !limiter.allowPerHour("register_ip", ip, 3, 2) {
			return e.TooManyRequestsError("当前 IP 注册请求过于频繁，请稍后再试", nil)
		}
		if !limiter.allowPerHour("register_global", "global", 20, 8) {
			return e.TooManyRequestsError("当前注册请求过于频繁，请稍后再试", nil)
		}

		var body struct {
			Email           string `json:"email"`
			Password        string `json:"password"`
			PasswordConfirm string `json:"password_confirm"`
			Name            string `json:"name"`
			Handle          string `json:"handle"`
			InviteCode      string `json:"invite_code"`
			TurnstileToken  string `json:"turnstile_token"`
			PoWChallenge    string `json:"pow_challenge"`
			PoWNonce        string `json:"pow_nonce"`
			Website         string `json:"website"`
			AcceptedTerms   bool   `json:"accepted_terms"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		if strings.TrimSpace(body.Website) != "" {
			return e.BadRequestError("invalid registration request", nil)
		}
		if !body.AcceptedTerms {
			return e.BadRequestError("请先阅读并同意《用户服务协议》与《隐私保护政策》", nil)
		}

		if antiSpam.TurnstileEnabled() {
			if err := antiSpam.VerifyTurnstile(e.Request.Context(), body.TurnstileToken, ip); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
		} else {
			if err := antiSpam.VerifyPoW(body.PoWChallenge, body.PoWNonce); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
		}

		settings := svc.GetRuntimeSettings()
		var normInviteCode string
		if settings.RequireInvite || strings.TrimSpace(body.InviteCode) != "" {
			norm, err := svc.ValidateInviteCode(body.InviteCode)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			normInviteCode = norm
		}

		res, err := authProvider.Register(e.Request.Context(), auth.RegisterInput{
			Email:           body.Email,
			Password:        body.Password,
			PasswordConfirm: body.PasswordConfirm,
			Name:            body.Name,
			Handle:          body.Handle,
		})
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		if normInviteCode != "" {
			_ = svc.ConsumeInviteCode(normInviteCode)
		}
		_, _ = svc.EnsureUserProfile(&res.User, normInviteCode)
		_ = svc.RecordTermsAcceptance(&res.User, service.CurrentTermsVersion)
		return e.JSON(http.StatusCreated, res)
	})

	r.POST("/api/toolbay/auth/login", func(e *core.RequestEvent) error {
		ip := ClientIP(e.Request)
		if !limiter.allow("login_ip", ip, 10, 6) {
			return e.TooManyRequestsError("登录尝试过于频繁，请稍后再试", nil)
		}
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
		_, _ = svc.EnsureUserProfile(&res.User, "")
		return e.JSON(http.StatusOK, res)
	})

	// Authenticated routes (PocketBase user/superuser JWT OR tb_... API Token)
	authGroup := r.Group("/api/toolbay")
	authGroup.BindFunc(RequireActor(authProvider, svc))

	authGroup.POST("/oauth/authorize", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor != nil && actor.IsScopedToken() {
			return e.ForbiddenError("受限 API Token 无权进行 OAuth 授权", nil)
		}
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
		if actor != nil && actor.IsScopedToken() {
			return e.ForbiddenError("受限 API Token 无权审批设备授权", nil)
		}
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

	authGroup.POST("/oauth/sandbox-authorize", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() {
			return e.ForbiddenError("受限 API Token 无权进行沙盒访客授权", nil)
		}
		var body struct {
			Slug   string `json:"slug"`
			Origin string `json:"origin"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		toolRec, err := svc.FindToolRecord(body.Slug)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return e.NotFoundError("tool not found", err)
			}
			return e.InternalServerError("failed to look up tool", err)
		}
		normSlug := toolRec.GetString("slug")
		if service.EffectiveLifecycle(toolRec) == service.LifecycleOffline {
			return e.JSON(http.StatusGone, map[string]string{"error": "此应用已下线"})
		}
		if !isAllowedSandboxOrigin(body.Origin, normSlug, cfg) {
			return e.BadRequestError("origin is not an allowed sandbox origin for this tool", nil)
		}
		if signer == nil {
			return e.InternalServerError("token signer is unavailable", nil)
		}
		code, err := signer.IssueVisitorCode(normSlug, actor.ID, actor.Name, actor.Handle, 2*time.Minute)
		if err != nil {
			return e.InternalServerError("failed to issue visitor auth code", err)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"code":      code,
			"slug":      normSlug,
			"tool_name": toolRec.GetString("name"),
			"user": service.VisitorIdentity{
				ID:     actor.ID,
				Name:   actor.Name,
				Handle: actor.Handle,
				Avatar: "",
			},
		})
	})

	authGroup.GET("/me", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		_, _ = svc.EnsureUserProfile(actor, "")
		quota, _ := svc.ResolveUserQuota(actor)
		resp := map[string]any{
			"authenticated": true,
			"user":          actor,
			"auth_mode":     authProvider.Mode(),
			"quota":         quota,
		}
		if actor != nil && actor.IsAdmin {
			resp["auth_pb_host"] = authProvider.RemoteHost()
		}
		return e.JSON(http.StatusOK, resp)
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

	authGroup.POST("/tools/publish", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		if !actor.IsAdmin {
			actorKey := actor.ID
			if actorKey == "" {
				actorKey = ClientIP(e.Request)
			}
			if !limiter.allowPerHour("publish_actor", actorKey, 20, 10) {
				return e.TooManyRequestsError("发布请求过于频繁，请稍后再试", nil)
			}
		}
		in, err := parsePublishRequest(e.Request)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		tool, ver, err := svc.Publish(*in, actor)
		if err != nil {
			if errors.Is(err, service.ErrForbidden) || errors.Is(err, service.ErrQuotaExceeded) {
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
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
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

	authGroup.PUT("/tools/{slug}/og-image", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		data, err := readOGImageUpload(e.Request)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		tool, err := svc.SetToolOGImage(slug, data, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"tool": tool})
	})

	authGroup.DELETE("/tools/{slug}/og-image", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		tool, err := svc.ClearToolOGImage(slug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"tool": tool})
	})

	authGroup.DELETE("/tools/{slug}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("delete") {
			return e.ForbiddenError("当前 API Token 缺少 delete 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		force := parseOptBool(e.Request.URL.Query().Get("force"), false) && actor != nil && actor.IsAdmin
		if err := svc.DeleteToolWithOptions(slug, actor, force); err != nil {
			if errors.Is(err, service.ErrSunsetRequired) {
				return e.JSON(http.StatusConflict, map[string]any{
					"error":           err.Error(),
					"message":         err.Error(),
					"code":            "sunset_required",
					"requires_sunset": true,
				})
			}
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	authGroup.POST("/tools/{slug}/lifecycle", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		var in service.SetLifecycleInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		tool, err := svc.SetLifecycle(slug, in, actor)
		if err != nil {
			if errors.Is(err, service.ErrSunsetRequired) {
				return e.JSON(http.StatusConflict, map[string]any{
					"error":           err.Error(),
					"message":         err.Error(),
					"code":            "sunset_required",
					"requires_sunset": true,
				})
			}
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"tool": tool})
	})

	authGroup.POST("/tools/{slug}/remix", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		if !actor.IsAdmin {
			actorKey := actor.ID
			if actorKey == "" {
				actorKey = ClientIP(e.Request)
			}
			if !limiter.allowPerHour("publish_actor", actorKey, 20, 10) {
				return e.TooManyRequestsError("发布请求过于频繁，请稍后再试", nil)
			}
		}
		slug := e.Request.PathValue("slug")
		var in service.RemixInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		if actor.IsScopedToken() && !actor.AllowsSlug(in.NewSlug) {
			return e.ForbiddenError("受限 API Token 无权复刻到其他应用路径", nil)
		}
		tool, ver, err := svc.RemixTool(slug, in, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{
			"tool":    tool,
			"version": ver,
		})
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
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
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

	authGroup.GET("/tools/{slug}/data/tables/{table}", func(e *core.RequestEvent) error {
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

	authGroup.POST("/tools/{slug}/data/tables/{table}", func(e *core.RequestEvent) error {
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

	authGroup.PATCH("/tools/{slug}/data/tables/{table}/{id}", func(e *core.RequestEvent) error {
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

	authGroup.DELETE("/tools/{slug}/data/tables/{table}/{id}", func(e *core.RequestEvent) error {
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

	authGroup.GET("/tools/{slug}/data/export/{table}", func(e *core.RequestEvent) error {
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

	authGroup.PUT("/tools/{slug}/data/kv/{key}", func(e *core.RequestEvent) error {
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

	authGroup.DELETE("/tools/{slug}/data/kv/{key}", func(e *core.RequestEvent) error {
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
	appsGroup := r.Group("/api/apps")
	appsGroup.BindFunc(RequireActor(authProvider, svc))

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

	// Personal API Tokens management (scoped per user; admins see all)
	authGroup.GET("/tokens", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() {
			return e.ForbiddenError("受限 API Token 无权查看或管理 API Token", nil)
		}
		items, err := svc.ListAPITokens(actor)
		if err != nil {
			return handleServiceError(e, err, "failed to list tokens")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.POST("/tokens", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() {
			return e.ForbiddenError("受限 API Token 无权创建新的 API Token", nil)
		}
		var body struct {
			Name         string   `json:"name"`
			Scopes       []string `json:"scopes"`
			Slug         string   `json:"slug"`
			AllowedSlugs []string `json:"allowed_slugs"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		allowedSlugs := append([]string(nil), body.AllowedSlugs...)
		if strings.TrimSpace(body.Slug) != "" {
			allowedSlugs = append(allowedSlugs, body.Slug)
		}
		res, err := svc.CreateAPITokenWithOptions(body.Name, body.Scopes, allowedSlugs, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusCreated, res)
	})

	authGroup.DELETE("/tokens/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() {
			return e.ForbiddenError("受限 API Token 无权吊销 API Token", nil)
		}
		id := e.Request.PathValue("id")
		if err := svc.DeleteAPIToken(id, actor); err != nil {
			return handleServiceError(e, err, "token not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	// Admin-only routes (runtime settings, invite codes, per-user quotas)
	adminGroup := authGroup.Group("/admin")
	adminGroup.BindFunc(func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.IsAdmin || actor.IsScopedToken() {
			return e.ForbiddenError("需要管理员权限", nil)
		}
		return e.Next()
	})

	adminGroup.GET("/settings", func(e *core.RequestEvent) error {
		settings := svc.GetRuntimeSettings()
		return e.JSON(http.StatusOK, map[string]any{
			"require_invite":       settings.RequireInvite,
			"default_max_tools":    settings.DefaultMaxTools,
			"default_max_versions": settings.DefaultMaxVersions,
			"turnstile_enabled":    antiSpam.TurnstileEnabled(),
			"turnstile_site_key":   antiSpam.TurnstileSiteKey(),
		})
	})

	adminGroup.PATCH("/settings", func(e *core.RequestEvent) error {
		var in service.UpdateRuntimeSettingsInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		settings, err := svc.UpdateRuntimeSettings(in)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"require_invite":       settings.RequireInvite,
			"default_max_tools":    settings.DefaultMaxTools,
			"default_max_versions": settings.DefaultMaxVersions,
			"turnstile_enabled":    antiSpam.TurnstileEnabled(),
			"turnstile_site_key":   antiSpam.TurnstileSiteKey(),
		})
	})

	adminGroup.GET("/invites", func(e *core.RequestEvent) error {
		items, err := svc.ListInviteCodes()
		if err != nil {
			return e.InternalServerError("failed to list invite codes", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	adminGroup.POST("/invites", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		var in service.CreateInviteCodeInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.CreateInviteCode(in, actor.ID)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusCreated, map[string]any{"item": item})
	})

	adminGroup.PATCH("/invites/{id}", func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		var in service.UpdateInviteCodeInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.UpdateInviteCode(id, in)
		if err != nil {
			return handleServiceError(e, err, "invite code not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"item": item})
	})

	adminGroup.DELETE("/invites/{id}", func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		if err := svc.DeleteInviteCode(id); err != nil {
			return handleServiceError(e, err, "invite code not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	adminGroup.GET("/users", func(e *core.RequestEvent) error {
		items, err := svc.ListUserProfiles()
		if err != nil {
			return e.InternalServerError("failed to list user profiles", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	adminGroup.PATCH("/users/{userId}", func(e *core.RequestEvent) error {
		userID := e.Request.PathValue("userId")
		var in service.UpdateUserProfileQuotaInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.UpdateUserProfileQuota(userID, in)
		if err != nil {
			return handleServiceError(e, err, "user profile not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"item": item})
	})

	adminGroup.GET("/system", func(e *core.RequestEvent) error {
		stats, err := svc.GetSystemHealthStats()
		if err != nil {
			return e.InternalServerError("failed to collect system health stats", err)
		}
		return e.JSON(http.StatusOK, stats)
	})

	adminGroup.POST("/gc", func(e *core.RequestEvent) error {
		minAge := 15 * time.Minute
		if q := strings.TrimSpace(e.Request.URL.Query().Get("min_age_minutes")); q != "" {
			mins, err := strconv.Atoi(q)
			if err != nil || mins < 0 {
				return e.BadRequestError("invalid min_age_minutes query parameter", err)
			}
			minAge = time.Duration(mins) * time.Minute
		} else if e.Request.Body != nil {
			rawBody, readErr := io.ReadAll(io.LimitReader(e.Request.Body, 4096))
			if readErr == nil && len(strings.TrimSpace(string(rawBody))) > 0 {
				var body struct {
					MinAgeMinutes *int `json:"min_age_minutes"`
				}
				if err := json.Unmarshal(rawBody, &body); err != nil {
					return e.BadRequestError("invalid JSON payload", err)
				}
				if body.MinAgeMinutes != nil {
					if *body.MinAgeMinutes < 0 {
						return e.BadRequestError("min_age_minutes must be >= 0", nil)
					}
					minAge = time.Duration(*body.MinAgeMinutes) * time.Minute
				}
			}
		}

		res, err := svc.RunCASGC(minAge)
		if err != nil {
			return e.InternalServerError("failed to run CAS garbage collection", err)
		}
		return e.JSON(http.StatusOK, res)
	})

	adminGroup.GET("/backup", func(e *core.RequestEvent) error {
		tmpDir, err := os.MkdirTemp("", "toolbay-backup-*")
		if err != nil {
			return e.InternalServerError("failed to allocate backup workspace", err)
		}
		defer os.RemoveAll(tmpDir)

		filename := fmt.Sprintf("toolbay-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
		snapPath := filepath.Join(tmpDir, filename)
		if err := svc.CreateDBBackupSnapshot(snapPath); err != nil {
			return e.InternalServerError("failed to create database backup", err)
		}

		f, err := os.Open(snapPath)
		if err != nil {
			return e.InternalServerError("failed to open database backup", err)
		}
		defer f.Close()

		if info, statErr := f.Stat(); statErr == nil {
			e.Response.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		}
		e.Response.Header().Set("Content-Type", "application/octet-stream")
		e.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		e.Response.Header().Set("Cache-Control", "no-store")
		e.Response.WriteHeader(http.StatusOK)
		_, err = io.Copy(e.Response, f)
		return err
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
	if errors.Is(err, service.ErrConflict) {
		return e.JSON(http.StatusConflict, map[string]any{
			"error":   err.Error(),
			"message": err.Error(),
			"code":    "conflict",
		})
	}
	if errors.Is(err, service.ErrValidation) {
		return e.BadRequestError(err.Error(), err)
	}
	if errors.Is(err, service.ErrForbidden) || errors.Is(err, service.ErrQuotaExceeded) {
		return e.ForbiddenError(err.Error(), err)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return e.NotFoundError(notFoundMsg, err)
	}
	return e.BadRequestError(err.Error(), err)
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

func actorLabel(actor *auth.Actor) string {
	if actor == nil {
		return "anonymous"
	}
	if actor.Email != "" {
		return actor.Email
	}
	return actor.ID
}

func readOGImageUpload(r *http.Request) ([]byte, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(service.MaxOGImageBytes + 1024*1024); err != nil {
			return nil, fmt.Errorf("invalid multipart upload: %w", err)
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			f, _, err = r.FormFile("og_image")
		}
		if err != nil {
			return nil, errors.New("missing file or og_image multipart field")
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, service.MaxOGImageBytes+1))
	}
	return io.ReadAll(io.LimitReader(r.Body, service.MaxOGImageBytes+1))
}

func parsePublishRequest(r *http.Request) (*service.PublishInput, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(cas.MaxZipTotalBytes + service.MaxOGImageBytes + 2*1024*1024); err != nil {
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
		if v := strings.TrimSpace(r.FormValue("allow_index")); v != "" {
			b := parseOptBool(v, true)
			in.AllowIndex = &b
		}
		if v := strings.TrimSpace(r.FormValue("kv_readonly")); v != "" {
			b := parseOptBool(v, false)
			in.KVReadOnly = &b
		}
		if v := strings.TrimSpace(r.FormValue("table_acl")); v != "" {
			acl, err := service.ParseTableACLString(v)
			if err != nil {
				return nil, err
			}
			in.TableACL = acl
		}
		if ogFile, _, ogErr := r.FormFile("og_image"); ogErr == nil {
			ogData, readErr := io.ReadAll(io.LimitReader(ogFile, service.MaxOGImageBytes+1))
			_ = ogFile.Close()
			if readErr != nil {
				return nil, readErr
			}
			in.OGImageBytes = ogData
		}
		if r.MultipartForm != nil {
			if vals, ok := r.MultipartForm.Value["passcode"]; ok && len(vals) > 0 {
				p := vals[0]
				in.Passcode = &p
			}
			if vals, ok := r.MultipartForm.Value["api_spec"]; ok && len(vals) > 0 {
				in.HasExplicitAPISpec = true
				in.APISpecRaw = vals[0]
			}
			if vals, ok := r.MultipartForm.Value["proxy_allow"]; ok && len(vals) > 0 {
				var parsed []string
				var pErr error
				if len(vals) == 1 {
					parsed, pErr = service.ParseProxyAllowString(vals[0])
				} else {
					parsed, pErr = service.NormalizeProxyAllow(vals)
				}
				if pErr != nil {
					return nil, pErr
				}
				in.ProxyAllow = parsed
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
		Slug             string            `json:"slug"`
		Name             string            `json:"name"`
		Description      string            `json:"description"`
		Category         string            `json:"category"`
		Changelog        string            `json:"changelog"`
		Visibility       string            `json:"visibility"`
		Passcode         *string           `json:"passcode"`
		StrictCSP        *bool             `json:"strict_csp"`
		AllowExternalCDN *bool             `json:"allow_external_cdn"`
		AllowIndex       *bool             `json:"allow_index"`
		KVReadOnly       *bool             `json:"kv_readonly"`
		TableACL         map[string]string `json:"table_acl"`
		ProxyAllow       []string          `json:"proxy_allow"`
		APISpec          json.RawMessage   `json:"api_spec"`
		HTML             string            `json:"html"`
		Activate         *bool             `json:"activate"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, cas.MaxHTMLBytes+1024*1024)).Decode(&body); err != nil {
		return nil, errors.New("invalid JSON publish body")
	}
	activate := true
	if body.Activate != nil {
		activate = *body.Activate
	}
	var apiSpecRaw string
	hasExplicitAPISpec := false
	if len(bytes.TrimSpace(body.APISpec)) > 0 {
		hasExplicitAPISpec = true
		decoded, err := decodeRawOrObjectJSON(body.APISpec)
		if err != nil {
			return nil, errors.New("invalid api_spec field")
		}
		apiSpecRaw = decoded
	}
	return &service.PublishInput{
		Slug:               body.Slug,
		Name:               body.Name,
		Description:        body.Description,
		Category:           body.Category,
		Changelog:          body.Changelog,
		Visibility:         body.Visibility,
		Passcode:           body.Passcode,
		StrictCSP:          body.StrictCSP,
		AllowExternalCDN:   body.AllowExternalCDN,
		AllowIndex:         body.AllowIndex,
		KVReadOnly:         body.KVReadOnly,
		TableACL:           body.TableACL,
		ProxyAllow:         body.ProxyAllow,
		APISpecRaw:         apiSpecRaw,
		HasExplicitAPISpec: hasExplicitAPISpec,
		SourceType:         "html",
		HTMLBytes:          []byte(body.HTML),
		Activate:           activate,
	}, nil
}

func parseOptBool(raw string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func isAllowedSandboxOrigin(rawOrigin, normSlug string, cfg *config.Config) bool {
	trimmed := strings.TrimSpace(rawOrigin)
	if trimmed == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	if strings.TrimSpace(u.Host) == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Path != "" && u.Path != "/" {
		return false
	}

	hostOnly := stripHostPort(u.Host)
	if hostOnly == "localhost" || hostOnly == "127.0.0.1" || hostOnly == "::1" {
		return true
	}
	if cfg == nil {
		return false
	}
	if cfg.SandboxWildcardDomain != "" {
		wildcardHost := stripHostPort(cfg.SandboxWildcardDomain)
		if wildcardHost != "" && hostOnly == normSlug+"."+wildcardHost {
			if cfg.SandboxWildcardScheme == "" || strings.EqualFold(u.Scheme, cfg.SandboxWildcardScheme) || strings.EqualFold(u.Scheme, "https") {
				return true
			}
		}
	}
	for rawDomain, mappedSlug := range cfg.CustomDomains {
		if stripHostPort(rawDomain) == hostOnly && strings.EqualFold(strings.TrimSpace(mappedSlug), normSlug) {
			return true
		}
	}
	if cfg.SandboxBaseURL != "" {
		if baseU, err := url.Parse(cfg.SandboxBaseURL); err == nil {
			if strings.EqualFold(u.Scheme, baseU.Scheme) && strings.EqualFold(u.Host, baseU.Host) {
				return true
			}
		}
	}
	return false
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
