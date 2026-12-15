package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

const oidcTxCookieName = "tb_oidc_tx"

func registerManagementOIDCRoutes(
	r *router.Router[*core.RequestEvent],
	authGroup *router.RouterGroup[*core.RequestEvent],
	adminGroup *router.RouterGroup[*core.RequestEvent],
	svc *service.Service,
	signer *token.Signer,
	cfg *config.Config,
	limiter *rateLimiter,
) {
	// Public OIDC / Feishu login routes
	r.GET("/api/toolbay/auth/oidc/providers", func(e *core.RequestEvent) error {
		items, err := svc.ListPublicOIDCProviders()
		if err != nil {
			return e.InternalServerError("failed to list oidc providers", err)
		}
		if items == nil {
			items = []service.PublicOIDCProviderDTO{}
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	r.GET("/api/toolbay/auth/oidc/{slug}/start", func(e *core.RequestEvent) error {
		e.Response.Header().Set("Cache-Control", "no-store")
		e.Response.Header().Set("Pragma", "no-cache")

		slug := e.Request.PathValue("slug")
		returnTo := e.Request.URL.Query().Get("return_to")
		origin := requestOrigin(e.Request)
		if cfg != nil && strings.TrimSpace(cfg.StudioURL) != "" {
			origin = strings.TrimRight(strings.TrimSpace(cfg.StudioURL), "/")
		}

		authURL, cookieTok, err := svc.StartOIDCLogin(e.Request.Context(), slug, origin, returnTo)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return e.NotFoundError("登录源不存在或未启用", err)
			}
			return e.BadRequestError(err.Error(), err)
		}

		http.SetCookie(e.Response, &http.Cookie{
			Name:     oidcTxCookieName,
			Value:    cookieTok,
			Path:     "/api/toolbay/auth/oidc",
			MaxAge:   600,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isHTTPSRequest(e.Request),
		})
		return e.Redirect(http.StatusFound, authURL)
	})

	r.GET("/api/toolbay/auth/oidc/{slug}/callback", func(e *core.RequestEvent) error {
		e.Response.Header().Set("Cache-Control", "no-store")
		e.Response.Header().Set("Pragma", "no-cache")

		// Always clear transaction cookie immediately upon callback arrival.
		http.SetCookie(e.Response, &http.Cookie{
			Name:     oidcTxCookieName,
			Value:    "",
			Path:     "/api/toolbay/auth/oidc",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isHTTPSRequest(e.Request),
		})

		q := e.Request.URL.Query()
		if idpErr := strings.TrimSpace(q.Get("error")); idpErr != "" {
			msg := strings.TrimSpace(q.Get("error_description"))
			if msg == "" {
				msg = idpErr
			}
			return e.Redirect(http.StatusFound, "/auth/callback#error="+url.QueryEscape(msg))
		}

		var cookieVal string
		if c, err := e.Request.Cookie(oidcTxCookieName); err == nil && c != nil {
			cookieVal = c.Value
		}

		slug := e.Request.PathValue("slug")
		exchangeCode, returnTo, err := svc.CompleteOIDCCallback(
			e.Request.Context(),
			slug,
			q.Get("code"),
			q.Get("state"),
			cookieVal,
			signer,
		)
		if err != nil {
			return e.Redirect(http.StatusFound, "/auth/callback#error="+url.QueryEscape(err.Error()))
		}

		frag := "code=" + url.QueryEscape(exchangeCode) + "&return_to=" + url.QueryEscape(service.SanitizeReturnTo(returnTo))
		return e.Redirect(http.StatusFound, "/auth/callback#"+frag)
	})

	r.POST("/api/toolbay/auth/oidc/exchange", func(e *core.RequestEvent) error {
		e.Response.Header().Set("Cache-Control", "no-store")
		e.Response.Header().Set("Pragma", "no-cache")

		if limiter != nil {
			ip := ClientIP(e.Request)
			if !limiter.allow("oidc_exchange_ip", ip, 30, 15) {
				return e.TooManyRequestsError("登录交换请求过于频繁，请稍后再试", nil)
			}
		}

		var body struct {
			Code string `json:"code"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		res, err := svc.ConsumeOIDCExchangeCode(body.Code)
		if err != nil {
			return e.UnauthorizedError(err.Error(), err)
		}
		return e.JSON(http.StatusOK, res)
	})

	// Authenticated identity inspection
	authGroup.GET("/auth/identities", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		items, err := svc.ListExternalIdentities(actor)
		if err != nil {
			return handleServiceError(e, err, "failed to list external identities")
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	// Platform Admin OIDC provider management
	resolveStudioURL := func(e *core.RequestEvent) string {
		if cfg != nil && strings.TrimSpace(cfg.StudioURL) != "" {
			return strings.TrimRight(strings.TrimSpace(cfg.StudioURL), "/")
		}
		return requestOrigin(e.Request)
	}

	adminGroup.GET("/oidc/providers", func(e *core.RequestEvent) error {
		items, err := svc.ListAdminOIDCProviders(resolveStudioURL(e))
		if err != nil {
			return e.InternalServerError("failed to list oidc providers", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	adminGroup.POST("/oidc/providers", func(e *core.RequestEvent) error {
		var in service.UpsertOIDCProviderInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.CreateOIDCProvider(in, resolveStudioURL(e))
		if err != nil {
			return handleServiceError(e, err, "oidc provider not found")
		}
		return e.JSON(http.StatusCreated, map[string]any{"item": item})
	})

	adminGroup.PATCH("/oidc/providers/{id}", func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		var in service.UpsertOIDCProviderInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 64*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.UpdateOIDCProvider(id, in, resolveStudioURL(e))
		if err != nil {
			return handleServiceError(e, err, "oidc provider not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"item": item})
	})

	adminGroup.DELETE("/oidc/providers/{id}", func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		if err := svc.DeleteOIDCProvider(id); err != nil {
			return handleServiceError(e, err, "oidc provider not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	adminGroup.POST("/oidc/providers/{id}/test", func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		res, err := svc.TestOIDCProvider(e.Request.Context(), id)
		if err != nil {
			return handleServiceError(e, err, "oidc provider not found")
		}
		return e.JSON(http.StatusOK, res)
	})
}
