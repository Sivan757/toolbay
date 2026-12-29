package api

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/functions"
	"github.com/Sivan757/toolbay/internal/oauth"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

//go:embed sdk.js
var sdkJS []byte

//go:embed favicon.png
var faviconPNG []byte

//go:embed favicon.ico
var faviconICO []byte

//go:embed brand-logo.png
var brandLogoPNG []byte

var (
	sdkHash     = computeSDKHash(sdkJS)
	faviconHash = computeSDKHash(faviconPNG)
	logoHash    = computeSDKHash(brandLogoPNG)
)

func computeSDKHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:10]
}

// SandboxOptions configures optional capabilities for the ToolBay sandbox server.
type SandboxOptions struct {
	WildcardDomain   string
	StudioURL        string
	CustomDomains    map[string]string
	GitHubToken      string
	GitHubProxy      *SafeGitHubProxy
	AuthProvider     *auth.Provider
	FunctionsService *functions.Service
	OAuthStore       *oauth.Store
}

// NewSandboxServer builds the isolated HTTP server for running tools and tool-scoped data APIs.
func NewSandboxServer(addr string, svc *service.Service, signer *token.Signer, wildcardDomain, studioURL string, customDomains map[string]string) *http.Server {
	return NewSandboxServerWithOptions(addr, svc, signer, SandboxOptions{
		WildcardDomain: wildcardDomain,
		StudioURL:      studioURL,
		CustomDomains:  customDomains,
	})
}

// NewSandboxServerWithOptions builds the isolated HTTP server with explicit sandbox options.
func NewSandboxServerWithOptions(addr string, svc *service.Service, signer *token.Signer, opts SandboxOptions) *http.Server {
	mux := http.NewServeMux()
	normalizedDomains := make(map[string]string, len(opts.CustomDomains))
	for rawHost, rawSlug := range opts.CustomDomains {
		host := stripHostPort(strings.TrimRight(strings.TrimSpace(rawHost), "/"))
		slug := strings.ToLower(strings.TrimSpace(rawSlug))
		if host != "" && slug != "" {
			normalizedDomains[host] = slug
		}
	}
	wScheme, wDomain := config.ParseWildcardDomain(opts.WildcardDomain)
	if wDomain != "" && !strings.Contains(strings.ToLower(opts.WildcardDomain), "://") && strings.HasPrefix(strings.ToLower(strings.TrimSpace(opts.StudioURL)), "http://") {
		wScheme = "http"
	}
	ghProxy := opts.GitHubProxy
	if ghProxy == nil {
		ghProxy = NewSafeGitHubProxy(opts.GitHubToken)
	}
	cleanStudioURL := strings.TrimRight(strings.TrimSpace(opts.StudioURL), "/")
	h := &sandboxHandler{
		svc:                     svc,
		signer:                  signer,
		wildcardScheme:          wScheme,
		wildcardCanonicalDomain: wDomain,
		wildcardHost:            normalizeWildcardHost(opts.WildcardDomain),
		studioURL:               cleanStudioURL,
		customDomains:           normalizedDomains,
		urlResolver: NewURLResolver(URLResolverOptions{
			StudioURL:      cleanStudioURL,
			WildcardScheme: wScheme,
			WildcardDomain: wDomain,
			CustomDomains:  normalizedDomains,
		}),
		limiter:      newRateLimiter(),
		ghProxy:      ghProxy,
		authProvider: opts.AuthProvider,
		fnSvc:        opts.FunctionsService,
		oauthStore:   opts.OAuthStore,
	}

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "role": "sandbox"})
	})

	mux.HandleFunc("GET /_sdk/toolbay.js", func(w http.ResponseWriter, r *http.Request) {
		servePrecompressedEmbeddedJS(w, r, sdkHash, sdkJS, sdkJSGzip)
	})

	mux.HandleFunc("GET /_sdk/favicon.png", func(w http.ResponseWriter, r *http.Request) {
		serveEmbeddedAsset(w, r, "image/png", faviconHash, faviconPNG)
	})

	mux.HandleFunc("GET /_sdk/logo.png", func(w http.ResponseWriter, r *http.Request) {
		serveEmbeddedAsset(w, r, "image/png", logoHash, brandLogoPNG)
	})

	registerSandboxPWARoutes(mux)

	mux.HandleFunc("GET /_sdk/og/default.png", func(w http.ResponseWriter, r *http.Request) {
		pngBytes, err := RenderDefaultOGPNG()
		if err != nil {
			http.Error(w, "failed to render og image", http.StatusInternalServerError)
			return
		}
		serveGeneratedAsset(w, r, "image/png", computeSDKHash(pngBytes), pngBytes, "public, max-age=86400")
	})

	mux.HandleFunc("GET /_sdk/og/{file}", h.handleOGImage)
	mux.HandleFunc("GET /robots.txt", h.handleRobotsTxt)

	mux.HandleFunc("/_unlock", func(w http.ResponseWriter, r *http.Request) {
		slug, _ := h.extractWildcardSlug(r.Host)
		h.handleUnlock(w, r, slug)
	})
	mux.HandleFunc("/_data/", h.handleData)
	mux.HandleFunc("/api/v2/apps/", h.handleData)
	mux.HandleFunc("/_blobs/", h.handleBlobs)
	mux.HandleFunc("/_proxy/", h.handleProxy)
	mux.HandleFunc("/_fn/", h.handleFunction)
	mux.HandleFunc("/t/", h.handleTool)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if slug, ok := h.extractWildcardSlug(r.Host); ok {
			h.serveTool(w, r, slug, strings.TrimPrefix(r.URL.Path, "/"), true)
			return
		}
		if r.URL.Path == "/favicon.ico" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			serveFaviconFallback(w, r)
			return
		}
		if r.URL.Path == "/" {
			writeJSON(w, http.StatusOK, map[string]string{
				"service": "ToolBay Sandbox Runtime",
				"hint":    "Open a tool via /t/<slug>/ or /t/<slug>/v/<version>/",
			})
			return
		}
		http.NotFound(w, r)
	})

	return &http.Server{
		Addr:              addr,
		Handler:           GzipMiddleware(mux),
		ReadHeaderTimeout: 30 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

type sandboxHandler struct {
	svc                     *service.Service
	signer                  *token.Signer
	wildcardScheme          string
	wildcardCanonicalDomain string
	wildcardHost            string
	studioURL               string
	customDomains           map[string]string
	urlResolver             URLResolver
	limiter                 *rateLimiter
	ghProxy                 *SafeGitHubProxy
	authProvider            *auth.Provider
	fnSvc                   *functions.Service
	oauthStore              *oauth.Store
}

func normalizeWildcardHost(raw string) string {
	_, domain := config.ParseWildcardDomain(raw)
	return stripHostPort(domain)
}

func stripHostPort(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return ""
	}
	if parsed, _, err := net.SplitHostPort(h); err == nil {
		return strings.Trim(parsed, "[]")
	}
	if idx := strings.LastIndexByte(h, ':'); idx > 0 && !strings.Contains(h[idx+1:], "]") {
		return strings.Trim(h[:idx], "[]")
	}
	return strings.Trim(h, "[]")
}

func (h *sandboxHandler) extractWildcardSlug(reqHost string) (string, bool) {
	hostOnly := stripHostPort(reqHost)
	if hostOnly != "" {
		if mappedSlug, ok := h.customDomains[hostOnly]; ok && mappedSlug != "" {
			return mappedSlug, true
		}
	}
	if h.wildcardHost == "" {
		return "", false
	}
	suffix := "." + h.wildcardHost
	if !strings.HasSuffix(hostOnly, suffix) {
		return "", false
	}
	slug := strings.TrimSuffix(hostOnly, suffix)
	if slug == "" || strings.Contains(slug, ".") {
		return "", false
	}
	return slug, true
}

func (h *sandboxHandler) handleTool(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/t/")
	if trimmed == "" {
		http.NotFound(w, r)
		return
	}

	parts := strings.SplitN(trimmed, "/", 2)
	slug := parts[0]
	rest := ""
	hasTrailing := false
	if len(parts) == 2 {
		rest = parts[1]
		hasTrailing = true
	}

	if rest == "_unlock" {
		h.handleUnlock(w, r, slug)
		return
	}

	if !hasTrailing {
		target := "/t/" + slug + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	h.serveTool(w, r, slug, rest, false)
}

func (h *sandboxHandler) checkToolUnlockedForAuxiliary(r *http.Request, toolRec *core.Record, normSlug string) bool {
	storedHash := toolRec.GetString("access_code_hash")
	if storedHash == "" {
		return true
	}
	if previewTok := strings.TrimSpace(r.URL.Query().Get("tb_preview_token")); previewTok != "" {
		if _, err := h.signer.VerifyPreviewToken(previewTok, normSlug); err == nil {
			return true
		}
	}
	if c, err := r.Cookie(passcodeCookieName(normSlug)); err == nil {
		if _, err := h.signer.VerifyPasscodeCookie(c.Value, normSlug, passcodeCookiePrefix(storedHash)); err == nil {
			return true
		}
	}
	return false
}

func (h *sandboxHandler) handleProxy(w http.ResponseWriter, r *http.Request) {
	setSandboxCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/_proxy/"), "/")
	parts := strings.Split(rest, "/")

	var slug, owner, repo, subpath string
	switch {
	case len(parts) >= 4 && parts[0] == "github" && parts[1] == "repos":
		hostSlug, ok := h.extractWildcardSlug(r.Host)
		if !ok {
			writeJSONError(w, http.StatusNotFound, "missing tool slug in proxy path")
			return
		}
		slug = hostSlug
		owner = parts[2]
		repo = parts[3]
		if len(parts) > 4 {
			subpath = strings.Join(parts[4:], "/")
		}
	case len(parts) >= 5 && parts[1] == "github" && parts[2] == "repos":
		slug = parts[0]
		if hostSlug, ok := h.extractWildcardSlug(r.Host); ok && hostSlug != slug {
			writeJSONError(w, http.StatusForbidden, "tool slug mismatch for host")
			return
		}
		owner = parts[3]
		repo = parts[4]
		if len(parts) > 5 {
			subpath = strings.Join(parts[5:], "/")
		}
	default:
		writeJSONError(w, http.StatusNotFound, "unknown proxy route")
		return
	}

	if h.svc == nil || h.ghProxy == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}

	toolRec, err := h.svc.FindToolRecord(slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "tool not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to look up tool")
		return
	}
	normSlug := toolRec.GetString("slug")
	if service.EffectiveLifecycle(toolRec) == service.LifecycleOffline {
		writeJSONError(w, http.StatusGone, "此应用已下线")
		return
	}
	if !h.checkToolUnlockedForAuxiliary(r, toolRec, normSlug) {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if !service.HasProxyAllow(toolRec, service.ProxyAllowGitHubRepos) {
		writeJSONError(w, http.StatusForbidden, "proxy allowlist not enabled for this tool")
		return
	}
	if !h.limiter.allow("proxy", ClientIP(r), 30, 10) {
		writeJSONError(w, http.StatusTooManyRequests, "代理请求过于频繁，请稍后再试")
		return
	}

	status, body, ctype, hit, err := h.ghProxy.FetchRepoJSON(r.Context(), owner, repo, subpath)
	if err != nil {
		if errors.Is(err, errProxyInvalidInput) {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}

	if hit {
		w.Header().Set("X-ToolBay-Cache", "HIT")
	} else {
		w.Header().Set("X-ToolBay-Cache", "MISS")
	}
	setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.Header().Set("Content-Type", ctype)
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func (h *sandboxHandler) handleOGImage(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		http.NotFound(w, r)
		return
	}
	file := strings.TrimSpace(r.PathValue("file"))
	var (
		slug  string
		isSVG bool
	)
	switch {
	case strings.HasSuffix(file, ".png"):
		slug = strings.TrimSuffix(file, ".png")
	case strings.HasSuffix(file, ".svg"):
		slug = strings.TrimSuffix(file, ".svg")
		isSVG = true
	default:
		http.NotFound(w, r)
		return
	}
	if slug == "" {
		http.NotFound(w, r)
		return
	}

	toolRec, err := h.svc.FindToolRecord(slug)
	if err != nil || !service.IsToolIndexable(toolRec) {
		http.NotFound(w, r)
		return
	}

	if isSVG {
		svgBytes := RenderOGCardSVG(
			toolRec.GetString("name"),
			toolRec.GetString("slug"),
			toolRec.GetString("description"),
			toolRec.GetString("category"),
		)
		serveGeneratedAsset(w, r, "image/svg+xml; charset=utf-8", computeSDKHash(svgBytes), svgBytes, "public, max-age=3600")
		return
	}

	if ogHash := strings.TrimSpace(toolRec.GetString("og_image_hash")); ogHash != "" {
		if rawOG, gErr := h.svc.CAS().GetBytes(ogHash); gErr == nil {
			ogMime := strings.TrimSpace(toolRec.GetString("og_image_mime"))
			if ogMime == "" {
				ogMime = "image/png"
			}
			serveGeneratedAsset(w, r, ogMime, ogHash, rawOG, "public, max-age=3600")
			return
		}
	}

	pngBytes, err := RenderOGCardPNG(
		toolRec.GetString("slug"),
		toolRec.GetString("name"),
		toolRec.GetString("category"),
	)
	if err != nil {
		http.Error(w, "failed to render og image", http.StatusInternalServerError)
		return
	}
	serveGeneratedAsset(w, r, "image/png", computeSDKHash(pngBytes), pngBytes, "public, max-age=3600")
}

func (h *sandboxHandler) handleRobotsTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")

	if slug, ok := h.extractWildcardSlug(r.Host); ok {
		if h.svc != nil {
			if toolRec, err := h.svc.FindToolRecord(slug); err == nil && service.IsToolIndexable(toolRec) {
				if _, _, manifest, vErr := h.svc.GetVersionAndManifest(slug, 0); vErr == nil {
					if entry, hasRobots := manifest["robots.txt"]; hasRobots {
						if rawRobots, cErr := h.svc.CAS().GetBytes(entry.Hash); cErr == nil {
							if r.Method != http.MethodHead {
								_, _ = w.Write(rawRobots)
							}
							return
						}
					}
				}
				var b strings.Builder
				b.WriteString("User-agent: *\nAllow: /\nDisallow: /api/v2/apps/\nDisallow: /_data/\nDisallow: /_unlock\nDisallow: /v/\n")
				if h.studioURL != "" {
					b.WriteString("Sitemap: " + h.studioURL + "/sitemap.xml\n")
				}
				if r.Method != http.MethodHead {
					_, _ = w.Write([]byte(b.String()))
				}
				return
			}
		}
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
		}
		return
	}

	var b strings.Builder
	b.WriteString("User-agent: *\nAllow: /\nDisallow: /api/v2/apps/\nDisallow: /_data/\nDisallow: /_unlock\nDisallow: /_sdk/\n")
	if h.studioURL != "" {
		b.WriteString("Sitemap: " + h.studioURL + "/sitemap.xml\n")
	}
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(b.String()))
	}
}

func serveGeneratedAsset(w http.ResponseWriter, r *http.Request, contentType, hash string, payload []byte, cacheControl string) {
	setSandboxCORS(w)
	etag := `"` + hash + `"`
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("ETag", etag)
	setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cacheControl)
	if MatchesETag(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(payload)
}

func serveEmbeddedAsset(w http.ResponseWriter, r *http.Request, contentType, hash string, payload []byte) {
	setSandboxCORS(w)
	etag := `"` + hash + `"`
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("ETag", etag)
	setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("v") == hash {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	if MatchesETag(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(payload)
}

func serveFaviconFallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/x-icon")
	setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(faviconICO)
}

func setSandboxCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-ToolBay-Token")
}

func requestOrigin(r *http.Request) string {
	scheme := "http"
	if isHTTPSRequest(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func isHTTPSRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func isMutatingMethod(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch || m == http.MethodDelete
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
