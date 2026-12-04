package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

const actorContextKey = "toolbay_actor"

// RegisterManagementRoutes mounts ToolBay public and authenticated REST endpoints onto PocketBase.
func RegisterManagementRoutes(
	r *router.Router[*core.RequestEvent],
	svc *service.Service,
	authProvider *auth.Provider,
	cfg *config.Config,
) {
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

	authGroup.GET("/me", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		return e.JSON(http.StatusOK, map[string]any{
			"authenticated": true,
			"user":          actor,
			"auth_mode":     authProvider.Mode(),
			"auth_pb_host":  authProvider.RemoteHost(),
		})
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
		return e.JSON(http.StatusOK, map[string]any{
			"tool":     tool,
			"versions": versions,
		})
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
		Slug             string `json:"slug"`
		Name             string `json:"name"`
		Description      string `json:"description"`
		Category         string `json:"category"`
		Changelog        string `json:"changelog"`
		Visibility       string `json:"visibility"`
		StrictCSP        *bool  `json:"strict_csp"`
		AllowExternalCDN *bool  `json:"allow_external_cdn"`
		HTML             string `json:"html"`
		Activate         *bool  `json:"activate"`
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
