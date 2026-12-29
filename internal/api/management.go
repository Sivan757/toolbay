package api

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/errcode"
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
	RegisterManagementRoutesWithStore(r, svc, authProvider, signer, cfg, nil)
}

// RegisterManagementRoutesWithStore mounts ToolBay REST endpoints using a shared oauth.Store
// so sandbox visitor login transactions can complete cleanly across COOP redirects.
func RegisterManagementRoutesWithStore(
	r *router.Router[*core.RequestEvent],
	svc *service.Service,
	authProvider *auth.Provider,
	signer *token.Signer,
	cfg *config.Config,
	oauthStore *oauth.Store,
) {
	if oauthStore == nil {
		oauthStore = oauth.NewStore()
	}
	limiter := newRateLimiter()
	antiSpam := NewAntiSpam(cfg.Secret, cfg.TurnstileSiteKey, cfg.TurnstileSecretKey)


	// Public discovery, skill, and CLI distribution routes
	r.GET("/.well-known/oauth-authorization-server", func(e *core.RequestEvent) error {
		origin := requestOrigin(e.Request)
		return e.JSON(http.StatusOK, map[string]any{
			"issuer":                                origin,
			"authorization_endpoint":                origin + "/oauth/authorize",
			"token_endpoint":                        origin + "/api/toolbay/oauth/token",
			"device_authorization_endpoint":         origin + "/api/toolbay/oauth/device/code",
			"response_types_supported":              []string{"code"},
			"grant_types_supported":                 []string{"authorization_code", "urn:ietf:params:oauth:grant-type:device_code"},
			"code_challenge_methods_supported":      []string{"S256"},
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

	serveSkillManifest := func(e *core.RequestEvent) error {
		origin := requestOrigin(e.Request)
		e.Response.Header().Set("Cache-Control", "no-cache")
		return e.JSON(http.StatusOK, skills.BuildManifest(origin, config.AppVersion))
	}
	r.GET("/skills/toolbay/manifest.json", serveSkillManifest)

	r.GET("/downloads/toolbay-cli.tgz", func(e *core.RequestEvent) error {
		e.Response.Header().Set("Content-Type", "application/gzip")
		e.Response.Header().Set("Content-Disposition", `attachment; filename="toolbay-cli.tgz"`)
		e.Response.Header().Set("Cache-Control", "public, max-age=300")
		_, err := e.Response.Write(skills.CLITarball())
		return err
	})

	// Public routes
	r.GET("/api/toolbay/health", func(e *core.RequestEvent) error {
		return e.JSON(http.StatusOK, map[string]any{
			"status":  "ok",
			"version": config.AppVersion,
		})
	})

	r.GET("/api/v2/openapi.json", func(e *core.RequestEvent) error {
		return e.JSON(http.StatusOK, BuildPlatformOpenAPIv2(requestOrigin(e.Request), config.AppVersion))
	})

	r.GET("/api/toolbay/public/config", func(e *core.RequestEvent) error {
		e.Response.Header().Set("Cache-Control", "public, max-age=30, stale-while-revalidate=60")
		return e.JSON(http.StatusOK, buildPublicConfigMap(cfg, svc))
	})

	r.GET("/api/toolbay/public/tools", func(e *core.RequestEvent) error {
		etag := fmt.Sprintf(`"pub-tools-%d"`, svc.CatalogVersion())
		e.Response.Header().Set("ETag", etag)
		e.Response.Header().Set("Cache-Control", "public, max-age=10, stale-while-revalidate=30")
		if MatchesETag(e.Request.Header.Get("If-None-Match"), etag) {
			e.Response.WriteHeader(http.StatusNotModified)
			return nil
		}
		tools, err := svc.ListTools(nil, "all")
		if err != nil {
			return e.InternalServerError("failed to list public tools", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": tools})
	})

	servePublicThumbnail := func(e *core.RequestEvent) error {
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.FindToolRecordCached(slug)
		if err != nil || toolRec == nil {
			return e.NotFoundError("thumbnail not found", nil)
		}
		// Strict privacy guard: never expose thumbnails for private or passcode-protected tools publicly.
		if toolRec.GetString("visibility") != "public" || toolRec.GetString("access_code_hash") != "" {
			return e.NotFoundError("thumbnail not found", nil)
		}
		hash, mimeType, ok := svc.ResolveToolThumbnail(toolRec)
		if !ok {
			return e.NotFoundError("thumbnail not found", nil)
		}
		rawBytes, err := svc.CAS().GetReadOnlyBytes(hash)
		if err != nil {
			return e.NotFoundError("thumbnail not found", nil)
		}
		return serveCachedThumbnailResponse(e, hash, mimeType, rawBytes, true)
	}
	r.GET("/api/toolbay/public/tools/{slug}/thumbnail", servePublicThumbnail)
	r.HEAD("/api/toolbay/public/tools/{slug}/thumbnail", servePublicThumbnail)

	// Authenticated routes (PocketBase user/superuser JWT OR tb_... API Token)
	authGroup := r.Group("/api/toolbay")
	authGroup.BindFunc(RequireActor(authProvider, svc))

	v2AppsGroup := r.Group("/api/v2/apps")
	v2AppsGroup.BindFunc(RequireActor(authProvider, svc))

	v2ToolsGroup := r.Group("/api/v2/tools")
	v2ToolsGroup.BindFunc(RequireActor(authProvider, svc))

	v2WorkspacesGroup := r.Group("/api/v2/workspaces")
	v2WorkspacesGroup.BindFunc(RequireActor(authProvider, svc))

	adminGroup := authGroup.Group("/admin")
	adminGroup.BindFunc(func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.IsAdmin || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
			return e.ForbiddenError("需要管理员权限", nil)
		}
		return e.Next()
	})

	registerManagementAuthRoutes(r, authGroup, svc, authProvider, signer, cfg, oauthStore, limiter, antiSpam)
	registerManagementOIDCRoutes(r, authGroup, adminGroup, svc, signer, cfg, limiter)
	registerManagementWorkspaceRoutes(authGroup, v2WorkspacesGroup, svc)
	registerManagementToolRoutes(authGroup, v2ToolsGroup, svc, signer, limiter)
	registerManagementDataRoutes(authGroup, v2AppsGroup, svc, cfg)
	registerManagementAppAPIRoutes(authGroup, v2AppsGroup, svc)
	registerManagementAdminRoutes(adminGroup, svc, antiSpam, cfg)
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
	switch {
	case errors.Is(err, errcode.ErrConflict):
		return e.JSON(http.StatusConflict, map[string]any{
			"error":   err.Error(),
			"message": err.Error(),
			"code":    "conflict",
		})
	case errors.Is(err, errcode.ErrNotImplemented):
		return e.JSON(http.StatusNotImplemented, map[string]any{
			"error":   err.Error(),
			"message": err.Error(),
			"code":    "not_implemented",
		})
	case errors.Is(err, errcode.ErrValidation):
		return e.BadRequestError(err.Error(), err)
	case errors.Is(err, errcode.ErrUnauthorized):
		return e.UnauthorizedError(err.Error(), err)
	case errors.Is(err, errcode.ErrForbidden), errors.Is(err, errcode.ErrQuotaExceeded):
		return e.ForbiddenError(err.Error(), err)
	case errors.Is(err, errcode.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		return e.NotFoundError(notFoundMsg, err)
	default:
		return e.InternalServerError("internal server error", err)
	}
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

func parseOptBool(raw string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func buildPublicConfigMap(cfg *config.Config, svc *service.Service) map[string]any {
	var settings service.RuntimeSettings
	if svc != nil {
		settings = svc.GetRuntimeSettings()
	}
	var (
		sandboxPort           int
		sandboxBaseURL        string
		sandboxWildcardDomain string
		sandboxWildcardScheme string
		turnstileSiteKey      string
		authMode              = "local_pb"
		passwordLoginEnabled  = true
		customDomains         = map[string]string{}
	)
	if cfg != nil {
		sandboxPort = cfg.SandboxPort
		sandboxBaseURL = cfg.SandboxBaseURL
		sandboxWildcardDomain = cfg.SandboxWildcardDomain
		sandboxWildcardScheme = cfg.SandboxWildcardScheme
		turnstileSiteKey = strings.TrimSpace(cfg.TurnstileSiteKey)
		passwordLoginEnabled = !cfg.DisablePasswordLogin
		if strings.TrimSpace(cfg.AuthPBURL) != "" {
			authMode = "remote_pb"
		}
		if cfg.CustomDomains != nil {
			customDomains = cfg.CustomDomains
		}
	}
	oidcProviders := []service.PublicOIDCProviderDTO{}
	if svc != nil {
		if items, err := svc.ListPublicOIDCProviders(); err == nil && items != nil {
			oidcProviders = items
		}
	}
	return map[string]any{
		"sandbox_port":            sandboxPort,
		"sandbox_base_url":        sandboxBaseURL,
		"sandbox_wildcard_domain": sandboxWildcardDomain,
		"sandbox_wildcard_scheme": sandboxWildcardScheme,
		"custom_domains":          customDomains,
		"version":                 config.AppVersion,
		"runtime_profile":         activeRuntimeProfile(cfg),
		"auth_mode":               authMode,
		"registration_enabled":    passwordLoginEnabled,
		"password_login_enabled":  passwordLoginEnabled,
		"oidc_providers":          oidcProviders,
		"turnstile_site_key":      turnstileSiteKey,
		"require_invite":          settings.RequireInvite,
		"default_max_tools":       settings.DefaultMaxTools,
		"default_max_versions":    settings.DefaultMaxVersions,
	}
}
