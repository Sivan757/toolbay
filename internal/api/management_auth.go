package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/oauth"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func registerManagementAuthRoutes(
	r *router.Router[*core.RequestEvent],
	authGroup *router.RouterGroup[*core.RequestEvent],
	svc *service.Service,
	authProvider *auth.Provider,
	signer *token.Signer,
	cfg *config.Config,
	oauthStore *oauth.Store,
	limiter *rateLimiter,
	antiSpam *AntiSpam,
) {
	// Public OAuth2 Device Flow, One Tap prompt & Token exchange routes
	registerOneTapPromptRoute(r, svc, cfg)

	r.POST("/api/toolbay/oauth/sandbox-deny", func(e *core.RequestEvent) error {
		ip := ClientIP(e.Request)
		if !limiter.allow("sandbox_deny_ip", ip, 30, 10) {
			return e.TooManyRequestsError("请求过于频繁，请稍后再试", nil)
		}
		var body struct {
			TxID   string `json:"tx_id"`
			Slug   string `json:"slug"`
			Origin string `json:"origin"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		toolRec, err := svc.FindToolRecordCached(body.Slug)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return e.NotFoundError("tool not found", err)
			}
			return e.InternalServerError("failed to look up tool", err)
		}
		normSlug := toolRec.GetString("slug")
		if !isAllowedSandboxOrigin(body.Origin, normSlug, cfg) {
			return e.BadRequestError("origin is not an allowed sandbox origin for this tool", nil)
		}
		if oauthStore != nil && strings.TrimSpace(body.TxID) != "" {
			oauthStore.DenySandboxAuthTx(body.TxID, normSlug, body.Origin)
		}
		return e.JSON(http.StatusOK, map[string]bool{"denied": true})
	})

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
			minted, err := svc.CreateAPIToken("CLI · "+rec.DeviceName, []string{"deploy", "read", "data", "delete"}, &rec.Actor)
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
			minted, err := svc.CreateAPIToken("CLI · "+devName, []string{"deploy", "read", "data", "delete"}, actor)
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

	r.GET("/api/toolbay/auth/challenge", func(e *core.RequestEvent) error {
		requestedMode := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("mode")))
		if antiSpam.TurnstileEnabled() && requestedMode != "pow" {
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
		if cfg != nil && cfg.DisablePasswordLogin {
			return e.ForbiddenError("已禁用邮箱密码注册，请使用统一登录", nil)
		}
		settings := svc.GetRuntimeSettings()
		ipRate, ipBurst, globalRate, globalBurst := resolveRegisterRateLimits(cfg, settings.RequireInvite)
		ipBucket := "register_ip"
		globalBucket := "register_global"
		if settings.RequireInvite {
			ipBucket = "register_ip_invite"
			globalBucket = "register_global_invite"
		}
		ip := ClientIP(e.Request)
		if !limiter.allowPerHour(ipBucket, ip, float64(ipRate), ipBurst) {
			return e.TooManyRequestsError("当前 IP 注册请求过于频繁，请稍后再试", nil)
		}
		if !limiter.allowPerHour(globalBucket, "global", float64(globalRate), globalBurst) {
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
			if strings.TrimSpace(body.TurnstileToken) != "" {
				if err := antiSpam.VerifyTurnstile(e.Request.Context(), body.TurnstileToken, ip); err != nil {
					return e.BadRequestError(err.Error(), err)
				}
			} else if strings.TrimSpace(body.PoWChallenge) != "" || strings.TrimSpace(body.PoWNonce) != "" {
				// Graceful local safety fallback when external captcha script is unreachable (e.g. mobile WeChat WebView).
				if err := antiSpam.VerifyPoW(body.PoWChallenge, body.PoWNonce); err != nil {
					return e.BadRequestError(err.Error(), err)
				}
			} else {
				return e.BadRequestError("请完成人机验证", nil)
			}
		} else {
			if err := antiSpam.VerifyPoW(body.PoWChallenge, body.PoWNonce); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
		}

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
		_, _ = svc.EnsurePersonalWorkspace(res.User.ID, res.User.Name)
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
		if cfg != nil && cfg.DisablePasswordLogin && !res.User.IsAdmin {
			return e.ForbiddenError("已禁用普通邮箱密码登录，请使用统一登录", nil)
		}
		_, _ = svc.EnsureUserProfile(&res.User, "")
		_, _ = svc.EnsurePersonalWorkspace(res.User.ID, res.User.Name)
		return e.JSON(http.StatusOK, res)
	})

	authGroup.POST("/oauth/authorize", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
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
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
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

	authGroup.GET("/oauth/sandbox-info", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权查看应用授权信息", nil)
		}
		slug := strings.TrimSpace(e.Request.URL.Query().Get("slug"))
		if slug == "" {
			return e.BadRequestError("缺少应用标识 slug", nil)
		}
		toolRec, err := svc.FindToolRecord(slug)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return e.NotFoundError("应用不存在", err)
			}
			return e.InternalServerError("查询应用信息失败", err)
		}
		if service.EffectiveLifecycle(toolRec) == service.LifecycleOffline {
			return e.JSON(http.StatusGone, map[string]string{"error": "此应用已下线"})
		}
		grant, err := svc.GetVisitorGrant(actor.ID, toolRec.Id)
		if err != nil {
			return e.InternalServerError("查询授权状态失败", err)
		}
		granted := grant != nil
		grantedScopes := []string{}
		if grant != nil {
			grantedScopes = grant.Scopes
		}
		hasThumb, thumbTag := service.ToolThumbnailMeta(toolRec)
		resp := map[string]any{
			"slug":                 toolRec.GetString("slug"),
			"tool_id":              toolRec.Id,
			"tool_name":            toolRec.GetString("name"),
			"description":          toolRec.GetString("description"),
			"category":             toolRec.GetString("category"),
			"owner_name":           toolRec.GetString("owner_name"),
			"has_custom_thumbnail": hasThumb,
			"granted":              granted,
			"granted_scopes":       grantedScopes,
			"user": service.VisitorIdentity{
				ID:     actor.ID,
				Name:   actor.Name,
				Handle: actor.Handle,
				Avatar: actor.Avatar,
			},
		}
		if thumbTag != "" {
			resp["thumbnail_tag"] = thumbTag
		}
		return e.JSON(http.StatusOK, resp)
	})

	authGroup.POST("/oauth/sandbox-authorize", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权进行沙盒访客授权", nil)
		}
		var body struct {
			Slug     string   `json:"slug"`
			Origin   string   `json:"origin"`
			Scopes   []string `json:"scopes"`
			Remember *bool    `json:"remember"`
			Silent   bool     `json:"silent"`
			TxID     string   `json:"tx_id"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		reqScopes, err := service.NormalizeVisitorScopes(body.Scopes)
		if err != nil {
			return handleServiceError(e, err, "invalid scopes")
		}
		remember := true
		if body.Remember != nil {
			remember = *body.Remember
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

		if body.Silent {
			grant, gErr := svc.GetVisitorGrant(actor.ID, toolRec.Id)
			if gErr != nil {
				return e.InternalServerError("查询授权状态失败", gErr)
			}
			if grant == nil || !service.VisitorScopesCover(grant.Scopes, reqScopes) {
				return e.JSON(http.StatusForbidden, map[string]any{
					"error":            "consent_required",
					"consent_required": true,
				})
			}
			_ = svc.TouchVisitorGrant(actor.ID, toolRec.Id, normSlug, body.Origin)
		} else if remember {
			if _, uErr := svc.UpsertVisitorGrant(actor.ID, toolRec.Id, normSlug, reqScopes, body.Origin); uErr != nil {
				return e.InternalServerError("保存授权记录失败", uErr)
			}
		}

		visUser := service.VisitorIdentity{ID: actor.ID}
		if service.VisitorScopesHas(reqScopes, service.VisitorScopeProfile) {
			visUser.Name = actor.Name
			visUser.Handle = actor.Handle
			visUser.Avatar = actor.Avatar
		}
		code, err := signer.IssueVisitorCode(normSlug, visUser.ID, visUser.Name, visUser.Handle, visUser.Avatar, 2*time.Minute)
		if err != nil {
			return e.InternalServerError("failed to issue visitor auth code", err)
		}
		txDelivered := false
		if strings.TrimSpace(body.TxID) != "" && oauthStore != nil {
			txDelivered = oauthStore.CompleteSandboxAuthTx(body.TxID, normSlug, body.Origin, code)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"code":         code,
			"slug":         normSlug,
			"tool_name":    toolRec.GetString("name"),
			"scopes":       reqScopes,
			"user":         visUser,
			"tx_delivered": txDelivered,
		})
	})

	authGroup.GET("/auth/grants", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权查看已授权应用", nil)
		}
		items, err := svc.ListVisitorGrants(actor.ID)
		if err != nil {
			return handleServiceError(e, err, "获取授权列表失败")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.DELETE("/auth/grants/{slugOrToolId}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权撤销应用授权", nil)
		}
		target := e.Request.PathValue("slugOrToolId")
		if err := svc.RevokeVisitorGrant(actor.ID, target); err != nil {
			return handleServiceError(e, err, "未找到对应的应用授权记录")
		}
		return e.JSON(http.StatusOK, map[string]bool{"revoked": true})
	})

	authGroup.PATCH("/me", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权修改个人资料", nil)
		}
		var body service.SelfProfileUpdateInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("请求格式不正确", err)
		}
		updated, err := svc.UpdateSelfProfile(actor, body)
		if err != nil {
			return handleServiceError(e, err, "个人资料不存在")
		}
		if authProvider != nil {
			authProvider.InvalidateUser(actor.ID)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"user": updated,
		})
	})

	authGroup.GET("/me", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		_, _ = svc.EnsureUserProfile(actor, "")
		quota, _ := svc.ResolveUserQuota(actor)
		workspaces, _ := svc.ListWorkspaces(actor, false)
		if workspaces == nil {
			workspaces = []service.WorkspaceDTO{}
		}
		defaultWSID := svc.ResolveActorDefaultWorkspaceID(actor)
		resp := map[string]any{
			"authenticated":        true,
			"user":                 actor,
			"auth_mode":            authProvider.Mode(),
			"quota":                quota,
			"workspaces":           workspaces,
			"default_workspace_id": defaultWSID,
		}
		if actor != nil && actor.IsAdmin {
			resp["auth_pb_host"] = authProvider.RemoteHost()
		}
		return e.JSON(http.StatusOK, resp)
	})

	// Personal API Tokens management (defaults to caller's own tokens; platform admins can pass ?all=true)
	authGroup.GET("/tokens", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权查看或管理 API Token", nil)
		}
		includeAll := parseOptBool(e.Request.URL.Query().Get("all"), false)
		if includeAll && !actor.IsAdmin {
			includeAll = false
		}
		items, err := svc.ListAPITokensWithOptions(actor, includeAll)
		if err != nil {
			return handleServiceError(e, err, "failed to list tokens")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	authGroup.POST("/tokens", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权创建新的 API Token", nil)
		}
		var body struct {
			Name         string   `json:"name"`
			Scopes       []string `json:"scopes"`
			Slug         string   `json:"slug"`
			AllowedSlugs []string `json:"allowed_slugs"`
			WorkspaceID  string   `json:"workspace_id"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		allowedSlugs := append([]string(nil), body.AllowedSlugs...)
		if strings.TrimSpace(body.Slug) != "" {
			allowedSlugs = append(allowedSlugs, body.Slug)
		}
		res, err := svc.CreateAPITokenWithWorkspace(body.Name, body.Scopes, allowedSlugs, body.WorkspaceID, actor)
		if err != nil {
			return handleServiceError(e, err, "tool or workspace not found")
		}
		return e.JSON(http.StatusCreated, res)
	})

	authGroup.DELETE("/tokens/{id}", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("受限 API Token 无权吊销 API Token", nil)
		}
		id := e.Request.PathValue("id")
		if err := svc.DeleteAPIToken(id, actor); err != nil {
			return handleServiceError(e, err, "token not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})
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

// resolveRegisterRateLimits selects registration rate limits based on invite-only mode and optional config overrides.
// Invite-only mode relaxes burst ceilings so launch traffic (e.g. shared office Wi-Fi or 100-seat invite waves) is not blocked.
func resolveRegisterRateLimits(cfg *config.Config, requireInvite bool) (ipRate, ipBurst, globalRate, globalBurst int) {
	if requireInvite {
		ipRate, ipBurst = 15, 8
		globalRate, globalBurst = 120, 40
	} else {
		ipRate, ipBurst = 3, 2
		globalRate, globalBurst = 20, 8
	}
	if cfg != nil {
		if cfg.RegisterIPPerHour > 0 {
			ipRate = cfg.RegisterIPPerHour
		}
		if cfg.RegisterIPBurst > 0 {
			ipBurst = cfg.RegisterIPBurst
		}
		if cfg.RegisterGlobalPerHour > 0 {
			globalRate = cfg.RegisterGlobalPerHour
		}
		if cfg.RegisterGlobalBurst > 0 {
			globalBurst = cfg.RegisterGlobalBurst
		}
	}
	return ipRate, ipBurst, globalRate, globalBurst
}
