package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func registerManagementToolRoutes(
	authGroup *router.RouterGroup[*core.RequestEvent],
	v2ToolsGroup *router.RouterGroup[*core.RequestEvent],
	svc *service.Service,
	signer *token.Signer,
	limiter *rateLimiter,
) {
	authGroup.GET("/console/overview", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		days, _ := strconv.Atoi(e.Request.URL.Query().Get("days"))
		workspace := strings.TrimSpace(e.Request.URL.Query().Get("workspace_id"))
		overview, err := svc.GetConsoleOverviewWithWorkspace(actor, days, workspace)
		if err != nil {
			return handleServiceError(e, err, "failed to load console overview")
		}
		return e.JSON(http.StatusOK, overview)
	})

	authGroup.GET("/tools", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		scope := e.Request.URL.Query().Get("scope")
		workspace := strings.TrimSpace(e.Request.URL.Query().Get("workspace_id"))
		tools, err := svc.ListToolsWithWorkspace(actor, scope, workspace)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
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
			return handleServiceError(e, err, "workspace or tool not found")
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

	servePrivateThumbnail := func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.FindToolRecord(slug)
		if err != nil || !svc.CanViewTool(actor, toolRec) {
			return e.NotFoundError("thumbnail not found", nil)
		}
		if toolRec.GetString("access_code_hash") != "" && !svc.CanManageTool(actor, toolRec) {
			return e.NotFoundError("thumbnail not found", nil)
		}
		hash, mimeType, ok := svc.ResolveToolThumbnail(toolRec)
		if !ok {
			return e.NotFoundError("thumbnail not found", nil)
		}
		rawBytes, err := svc.CAS().GetBytes(hash)
		if err != nil {
			return e.NotFoundError("thumbnail not found", nil)
		}
		return serveCachedThumbnailResponse(e, hash, mimeType, rawBytes, false)
	}
	authGroup.GET("/tools/{slug}/thumbnail", servePrivateThumbnail)
	authGroup.HEAD("/tools/{slug}/thumbnail", servePrivateThumbnail)

	authGroup.PUT("/tools/{slug}/thumbnail", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		if _, err := svc.RequireManage(slug, actor); err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		version, err := parseOptionalVersionQuery(e.Request)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		data, err := readThumbnailUpload(e.Request)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		tool, err := svc.SetToolThumbnail(slug, version, data, actor)
		if err != nil {
			return handleServiceError(e, err, "tool or version not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"tool": tool})
	})

	authGroup.DELETE("/tools/{slug}/thumbnail", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		slug := e.Request.PathValue("slug")
		version, err := parseOptionalVersionQuery(e.Request)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		tool, err := svc.ClearToolThumbnail(slug, version, actor)
		if err != nil {
			return handleServiceError(e, err, "tool or version not found")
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

	authGroup.POST("/tools/{slug}/rename", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		if actor == nil || !actor.HasScope("deploy") {
			return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
		}
		oldSlug := e.Request.PathValue("slug")
		var body struct {
			Slug    string `json:"slug"`
			NewSlug string `json:"new_slug"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		targetSlug := strings.TrimSpace(body.NewSlug)
		if targetSlug == "" {
			targetSlug = strings.TrimSpace(body.Slug)
		}
		tool, err := svc.RenameToolSlug(oldSlug, targetSlug, actor)
		if err != nil {
			return handleServiceError(e, err, "tool not found")
		}
		return e.JSON(http.StatusOK, map[string]any{
			"tool":     tool,
			"old_slug": strings.ToLower(strings.TrimSpace(oldSlug)),
			"new_slug": tool.Slug,
		})
	})

	parseVersionParam := func(raw string) (int, error) {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" || v == "0" || v == "latest" || v == "active" {
			return 0, nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid version %q", raw)
		}
		return n, nil
	}

	// Live Split Studio: CAS source file tree, single file reader, and inline hot-edit publisher (/api/v2/tools/*)
	if v2ToolsGroup != nil {
		v2ToolsGroup.GET("/{slug}/versions/{version}/files", func(e *core.RequestEvent) error {
			actor := ActorFromEvent(e)
			if actor == nil || !actor.HasScope("read") {
				return e.ForbiddenError("当前 API Token 缺少 read 权限", nil)
			}
			ver, err := parseVersionParam(e.Request.PathValue("version"))
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			res, err := svc.ListVersionFiles(e.Request.PathValue("slug"), ver, actor)
			if err != nil {
				return handleServiceError(e, err, "tool or version not found")
			}
			return e.JSON(http.StatusOK, res)
		})

		v2ToolsGroup.GET("/{slug}/versions/{version}/file", func(e *core.RequestEvent) error {
			actor := ActorFromEvent(e)
			if actor == nil || !actor.HasScope("read") {
				return e.ForbiddenError("当前 API Token 缺少 read 权限", nil)
			}
			ver, err := parseVersionParam(e.Request.PathValue("version"))
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			relPath := e.Request.URL.Query().Get("path")
			res, err := svc.ReadVersionFile(e.Request.PathValue("slug"), ver, relPath, actor)
			if err != nil {
				return handleServiceError(e, err, "file not found")
			}
			return e.JSON(http.StatusOK, res)
		})

		v2ToolsGroup.POST("/{slug}/versions/{version}/files", func(e *core.RequestEvent) error {
			actor := ActorFromEvent(e)
			if actor == nil || !actor.HasScope("deploy") {
				return e.ForbiddenError("当前 API Token 缺少 deploy 权限", nil)
			}
			ver, err := parseVersionParam(e.Request.PathValue("version"))
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			var in service.HotEditVersionInput
			if err := json.NewDecoder(io.LimitReader(e.Request.Body, 12*1024*1024)).Decode(&in); err != nil {
				return e.BadRequestError("invalid JSON payload", err)
			}
			tool, version, err := svc.HotEditVersion(e.Request.PathValue("slug"), ver, in, actor)
			if err != nil {
				return handleServiceError(e, err, "tool or version not found")
			}
			return e.JSON(http.StatusCreated, map[string]any{
				"tool":    tool,
				"version": version,
			})
		})
	}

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

	authGroup.GET("/tools/{slug}/bundle", func(e *core.RequestEvent) error {
		return serveToolBundle(e, svc, 0)
	})

	authGroup.GET("/tools/{slug}/versions/{version}/bundle", func(e *core.RequestEvent) error {
		ver, err := strconv.Atoi(e.Request.PathValue("version"))
		if err != nil || ver <= 0 {
			return e.BadRequestError("invalid version number", err)
		}
		return serveToolBundle(e, svc, ver)
	})
}

func serveToolBundle(e *core.RequestEvent, svc *service.Service, explicitVersion int) error {
	actor := ActorFromEvent(e)
	if actor == nil || !actor.HasScope("read") {
		return e.ForbiddenError("当前 API Token 缺少 read 权限", nil)
	}
	slug := e.Request.PathValue("slug")
	version := explicitVersion
	if version <= 0 {
		var err error
		version, err = parseOptionalVersionQuery(e.Request)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
	}
	format := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("format")))
	if format != "" && format != "auto" && format != "zip" {
		return e.BadRequestError("format must be auto or zip", nil)
	}

	bundle, err := svc.ExportVersionBundle(slug, version, actor, format == "zip")
	if err != nil {
		return handleServiceError(e, err, "tool or version not found")
	}

	e.Response.Header().Set("Content-Type", bundle.ContentType)
	e.Response.Header().Set("Content-Length", strconv.Itoa(len(bundle.Data)))
	e.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, bundle.Filename))
	e.Response.Header().Set("X-Content-Type-Options", "nosniff")
	e.Response.Header().Set("Cache-Control", "private, no-store")
	if bundle.BundleHash != "" {
		e.Response.Header().Set("ETag", fmt.Sprintf(`"bundle-%s"`, bundle.BundleHash))
		e.Response.Header().Set("X-ToolBay-Bundle-Hash", bundle.BundleHash)
	}
	e.Response.Header().Set("X-ToolBay-Slug", bundle.Slug)
	e.Response.Header().Set("X-ToolBay-Version", strconv.Itoa(bundle.Version))
	e.Response.Header().Set("X-ToolBay-Source-Type", bundle.SourceType)
	e.Response.Header().Set("X-ToolBay-Entry-File", bundle.EntryFile)
	e.Response.Header().Set("X-ToolBay-File-Count", strconv.Itoa(bundle.FileCount))
	e.Response.WriteHeader(http.StatusOK)
	if e.Request.Method == http.MethodHead {
		return nil
	}
	_, writeErr := e.Response.Write(bundle.Data)
	return writeErr
}

func parseOptionalVersionQuery(r *http.Request) (int, error) {
	vStr := strings.TrimSpace(r.URL.Query().Get("version"))
	if vStr == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(vStr)
	if err != nil || v <= 0 {
		return 0, errors.New("invalid version parameter")
	}
	return v, nil
}

func serveCachedThumbnailResponse(e *core.RequestEvent, hash, mimeType string, data []byte, isPublic bool) error {
	etag := fmt.Sprintf(`"thumb-%s"`, hash)
	hParam := strings.TrimSpace(e.Request.URL.Query().Get("h"))
	scope := "private"
	if isPublic {
		scope = "public"
	}
	cacheControl := scope + ", max-age=300"
	if len(hParam) >= 8 && strings.HasPrefix(hash, hParam) {
		cacheControl = scope + ", max-age=31536000, immutable"
	}
	e.Response.Header().Set("Content-Type", mimeType)
	e.Response.Header().Set("X-Content-Type-Options", "nosniff")
	e.Response.Header().Set("ETag", etag)
	e.Response.Header().Set("Cache-Control", cacheControl)
	if MatchesETag(e.Request.Header.Get("If-None-Match"), etag) {
		e.Response.WriteHeader(http.StatusNotModified)
		return nil
	}
	if e.Request.Method == http.MethodHead {
		e.Response.Header().Set("Content-Length", strconv.Itoa(len(data)))
		return nil
	}
	e.Response.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, err := e.Response.Write(data)
	return err
}

func readImageUpload(r *http.Request, maxBytes int64, fieldNames ...string) ([]byte, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxBytes + 1024*1024); err != nil {
			return nil, fmt.Errorf("invalid multipart upload: %w", err)
		}
		for _, field := range fieldNames {
			if f, _, err := r.FormFile(field); err == nil {
				defer f.Close()
				return io.ReadAll(io.LimitReader(f, maxBytes+1))
			}
		}
		return nil, fmt.Errorf("missing %s multipart field", strings.Join(fieldNames, " or "))
	}
	return io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
}

func readOGImageUpload(r *http.Request) ([]byte, error) {
	return readImageUpload(r, service.MaxOGImageBytes, "file", "og_image")
}

func readThumbnailUpload(r *http.Request) ([]byte, error) {
	return readImageUpload(r, service.MaxThumbnailBytes, "file", "thumbnail", "thumb")
}

func parsePublishRequest(r *http.Request) (*service.PublishInput, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(cas.MaxZipTotalBytes + service.MaxOGImageBytes + service.MaxThumbnailBytes + 2*1024*1024); err != nil {
			return nil, fmt.Errorf("invalid multipart upload: %w", err)
		}
		in := &service.PublishInput{
			Slug:          r.FormValue("slug"),
			Name:          r.FormValue("name"),
			Description:   r.FormValue("description"),
			Category:      r.FormValue("category"),
			Changelog:     r.FormValue("changelog"),
			Visibility:    r.FormValue("visibility"),
			WorkspaceID:   r.FormValue("workspace_id"),
			WorkspaceSlug: r.FormValue("workspace_slug"),
			Activate:      parseOptBool(r.FormValue("activate"), true),
		}
		if v := strings.TrimSpace(r.FormValue("strict_csp")); v != "" {
			b := parseOptBool(v, true)
			in.StrictCSP = &b
		}
		if v := strings.TrimSpace(r.FormValue("allow_external_cdn")); v != "" {
			b := parseOptBool(v, false)
			in.AllowExternalCDN = &b
		}
		if v := strings.TrimSpace(r.FormValue("cross_origin_isolated")); v != "" {
			b := parseOptBool(v, false)
			in.CrossOriginIsolated = &b
		}
		if v := strings.TrimSpace(r.FormValue("allow_microphone")); v != "" {
			b := parseOptBool(v, false)
			in.AllowMicrophone = &b
		}
		if v := strings.TrimSpace(r.FormValue("allow_remix")); v != "" {
			b := parseOptBool(v, false)
			in.AllowRemix = &b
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
		for _, thumbField := range []string{"thumbnail", "thumb"} {
			if thumbFile, _, thumbErr := r.FormFile(thumbField); thumbErr == nil {
				thumbData, readErr := io.ReadAll(io.LimitReader(thumbFile, service.MaxThumbnailBytes+1))
				_ = thumbFile.Close()
				if readErr != nil {
					return nil, readErr
				}
				in.ThumbnailBytes = thumbData
				break
			}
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
		WorkspaceID      string            `json:"workspace_id"`
		WorkspaceSlug    string            `json:"workspace_slug"`
		Passcode         *string           `json:"passcode"`
		StrictCSP           *bool             `json:"strict_csp"`
		AllowExternalCDN    *bool             `json:"allow_external_cdn"`
		CrossOriginIsolated *bool             `json:"cross_origin_isolated"`
		AllowMicrophone     *bool             `json:"allow_microphone"`
		AllowRemix          *bool             `json:"allow_remix"`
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
		WorkspaceID:        body.WorkspaceID,
		WorkspaceSlug:      body.WorkspaceSlug,
		Passcode:           body.Passcode,
		StrictCSP:           body.StrictCSP,
		AllowExternalCDN:    body.AllowExternalCDN,
		CrossOriginIsolated: body.CrossOriginIsolated,
		AllowMicrophone:     body.AllowMicrophone,
		AllowRemix:          body.AllowRemix,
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
