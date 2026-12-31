package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/scanner"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

var (
	headCloseRe = regexp.MustCompile(`(?i)</head>`)
	bodyCloseRe = regexp.MustCompile(`(?i)</body>`)
	ogTitleRe   = regexp.MustCompile(`(?i)property\s*=\s*["']og:title["']`)
	iconLinkRe    = regexp.MustCompile(`(?i)<link[^>]+rel\s*=\s*["'][^"']*icon[^"']*["']`)
	logoPreloadRe = regexp.MustCompile(`(?i)<link\b[^>]*\brel\s*=\s*["']preload["'][^>]*\bhref\s*=\s*["']/_sdk/logo\.png(?:\?[^"']*)?["']`)
)

func (h *sandboxHandler) serveTool(w http.ResponseWriter, r *http.Request, slug, rest string, wildcardMode bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	version := 0
	filepathRel := rest
	if strings.HasPrefix(rest, "v/") {
		vParts := strings.SplitN(strings.TrimPrefix(rest, "v/"), "/", 2)
		vNum, err := strconv.Atoi(vParts[0])
		if err != nil || vNum <= 0 {
			http.NotFound(w, r)
			return
		}
		version = vNum
		if len(vParts) == 1 {
			var target string
			if wildcardMode {
				target = fmt.Sprintf("/v/%d/", version)
			} else {
				target = fmt.Sprintf("/t/%s/v/%d/", slug, version)
			}
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		filepathRel = vParts[1]
	}

	toolRec, verRec, manifest, err := h.svc.GetVersionAndManifest(slug, version)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if newSlug, ok := h.svc.ResolveSlugRedirect(slug); ok {
				var target string
				if wildcardMode && h.wildcardCanonicalDomain != "" {
					scheme := h.wildcardScheme
					if scheme == "" {
						scheme = "https"
					}
					target = fmt.Sprintf("%s://%s.%s/%s", scheme, newSlug, h.wildcardCanonicalDomain, strings.TrimPrefix(rest, "/"))
				} else {
					target = fmt.Sprintf("/t/%s/%s", newSlug, strings.TrimPrefix(rest, "/"))
				}
				if r.URL.RawQuery != "" {
					target += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, target, http.StatusMovedPermanently)
				return
			}
			http.NotFound(w, r)
			return
		}
		http.Error(w, "Failed to load tool", http.StatusInternalServerError)
		return
	}

	entryFile := verRec.GetString("entry_file")
	targetFile := strings.TrimPrefix(filepathRel, "/")
	if targetFile == "" || strings.HasSuffix(targetFile, "/") {
		targetFile = path.Join(targetFile, entryFile)
	}
	targetFile = path.Clean(targetFile)
	if targetFile == "." || strings.HasPrefix(targetFile, "..") {
		http.NotFound(w, r)
		return
	}

	fileEntry, ok := manifest[targetFile]
	if !ok {
		switch targetFile {
		case "favicon.ico":
			serveFaviconFallback(w, r)
			return
		case "apple-touch-icon.png":
			serveEmbeddedAsset(w, r, "image/png", appleTouchIconHash, appleTouchIconPNG)
			return
		case "manifest.webmanifest":
			if version == 0 {
				h.serveToolPWAManifest(w, r, toolRec, verRec, manifest, requestOrigin(r), wildcardMode)
				return
			}
		case "sw.js":
			if version == 0 {
				h.serveToolPWAServiceWorker(w, r, toolRec, wildcardMode)
				return
			}
		}
		http.NotFound(w, r)
		return
	}

	selfOrigin := requestOrigin(r)
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	normSlug := toolRec.GetString("slug")
	ext := strings.ToLower(path.Ext(targetFile))
	isHTML := ext == ".html" || ext == ".htm"

	hasPreviewToken := false
	if previewTok := strings.TrimSpace(r.URL.Query().Get("tb_preview_token")); previewTok != "" {
		if _, err := h.signer.VerifyPreviewToken(previewTok, normSlug); err == nil {
			hasPreviewToken = true
		}
	}
	isPreview := hasPreviewToken || r.URL.Query().Get("_tb_preview") == "1"
	indexable := !isPreview && version == 0 && service.IsToolIndexable(toolRec)

	effLifecycle := service.EffectiveLifecycle(toolRec)
	if effLifecycle == service.LifecycleOffline && !hasPreviewToken {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		if isHTML {
			w.Header().Set("Content-Security-Policy", scanner.BuildCSPForOrigin(true, false, selfOrigin))
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusGone)
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write(renderOfflinePageHTML(
				toolRec.GetString("name"),
				normSlug,
				toolRec.GetString("sunset_notice"),
				toolRec.GetString("redirect_url"),
				toolRec.GetBool("allow_remix"),
				h.studioURL,
			))
			return
		}
		http.Error(w, "Tool is offline", http.StatusGone)
		return
	}

	storedHash := toolRec.GetString("access_code_hash")
	if storedHash != "" {
		unlocked := hasPreviewToken
		if !unlocked {
			if c, err := r.Cookie(passcodeCookieName(normSlug)); err == nil {
				if _, err := h.signer.VerifyPasscodeCookie(c.Value, normSlug, passcodeCookiePrefix(storedHash)); err == nil {
					unlocked = true
				}
			}
		}
		if !unlocked {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			if isHTML {
				w.Header().Set("Content-Security-Policy", scanner.BuildCSPForOrigin(true, false, selfOrigin))
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if r.Method == http.MethodHead {
					return
				}
				unlockPath := "/t/" + normSlug + "/_unlock"
				if wildcardMode {
					unlockPath = "/_unlock"
				}
				_, _ = w.Write(renderPasscodePromptHTML(toolRec.GetString("name"), unlockPath))
				return
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if hasPreviewToken && isHTML {
			if cookieTok, err := h.signer.IssuePasscodeCookie(normSlug, passcodeCookiePrefix(storedHash), 7*24*time.Hour); err == nil {
				setPasscodeCookie(w, r, normSlug, cookieTok)
			}
		}
	}

	if !indexable {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}

	rawBytes, err := h.svc.CAS().GetReadOnlyBytes(fileEntry.Hash)
	if err != nil {
		http.Error(w, "Missing CAS blob", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Security-Policy", scanner.BuildCSPForOrigins(
		toolRec.GetBool("strict_csp"),
		toolRec.GetBool("allow_external_cdn"),
		selfOrigin,
		originFromURL(h.studioURL),
	))
	if toolRec.GetBool("cross_origin_isolated") {
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
	}
	if toolRec.GetBool("allow_microphone") {
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(self), geolocation=(), payment=(), usb=()")
	}

	if isHTML {
		w.Header().Set("Cache-Control", "no-store")
		verNum := verRec.GetInt("version")
		if !isPreview && r.Method == http.MethodGet {
			h.svc.RecordPageViewAsync(normSlug, verNum, dailyVisitorHash(normSlug, r))
		}
		canonicalURL := h.urlResolver.WithFallbackOrigin(selfOrigin).Resolve(normSlug, filepathRel)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		// For unlocked non-preview public HTML, serve from a short-TTL pre-gzipped response cache
		// (token is slug-scoped and valid for 24h; PV/UV was already counted above).
		if !isPreview && storedHash == "" && fileEntry.Hash != "" {
			respEntry, rErr := h.getOrBuildPublicHTMLResponse(
				rawBytes,
				fileEntry.Hash,
				h.svc.CatalogVersion(),
				selfOrigin,
				h.studioURL,
				canonicalURL,
				toolRec,
				verNum,
				version > 0,
				wildcardMode,
				manifest,
				indexable,
			)
			if rErr != nil {
				http.Error(w, "Failed to sign runtime token", http.StatusInternalServerError)
				return
			}
			if r.Method == http.MethodHead {
				return
			}
			if len(respEntry.htmlGzip) > 0 && acceptsEncoding(r, "gzip") {
				w.Header().Set("Content-Encoding", "gzip")
				addVaryHeader(w.Header(), "Accept-Encoding")
				w.Header().Set("Content-Length", strconv.Itoa(len(respEntry.htmlGzip)))
				_, _ = w.Write(respEntry.htmlGzip)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(respEntry.html)))
			_, _ = w.Write(respEntry.html)
			return
		}

		tok, err := h.signer.IssueSandboxToken(normSlug, 24*time.Hour)
		if err != nil {
			http.Error(w, "Failed to sign runtime token", http.StatusInternalServerError)
			return
		}
		rendered := injectSDKContextCached(rawBytes, fileEntry.Hash, h.svc.CatalogVersion(), selfOrigin, h.studioURL, canonicalURL, toolRec, verNum, version > 0, wildcardMode, manifest, tok, isPreview, indexable)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(rendered)
		return
	}

	etag := `"` + fileEntry.Hash + `"`
	w.Header().Set("ETag", etag)
	if targetFile == "sw.js" {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Service-Worker-Allowed", toolPWAScope(normSlug, wildcardMode))
	} else if version > 0 {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if isLongCacheStaticAsset(targetFile, ext) {
		w.Header().Set("Cache-Control", "public, max-age=86400, stale-while-revalidate=604800")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	if MatchesETag(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	ctype := mime.TypeByExtension(ext)
	switch ext {
	case ".wasm":
		ctype = "application/wasm"
	case ".webmanifest":
		ctype = "application/manifest+json; charset=utf-8"
	default:
		if targetFile == "sw.js" {
			ctype = "application/javascript; charset=utf-8"
		}
	}
	if ctype == "" {
		ctype = http.DetectContentType(rawBytes)
	}
	w.Header().Set("Content-Type", ctype)
	if r.Method == http.MethodHead {
		return
	}
	if fileEntry.Hash != "" && len(rawBytes) >= minGzipBytes && len(rawBytes) <= maxStaticGzipObjBytes &&
		isCompressibleContentType(ctype) && acceptsEncoding(r, "gzip") {
		if gzBytes := getOrCompressStaticAsset(fileEntry.Hash, rawBytes); len(gzBytes) > 0 && len(gzBytes) < len(rawBytes) {
			w.Header().Set("Content-Encoding", "gzip")
			addVaryHeader(w.Header(), "Accept-Encoding")
			w.Header().Set("Content-Length", strconv.Itoa(len(gzBytes)))
			_, _ = w.Write(gzBytes)
			return
		}
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(rawBytes)))
	_, _ = w.Write(rawBytes)
}

const (
	htmlSkeletonCacheTTL      = 30 * time.Second
	maxHTMLSkeletonCacheItems = 256
	htmlRespCacheTTL          = 5 * time.Second
	maxHTMLRespCacheItems     = 64
	maxStaticGzipCacheBytes   = 16 * 1024 * 1024
	maxStaticGzipObjBytes     = 2 * 1024 * 1024
)

type htmlRespCacheKey struct {
	htmlSkeletonKey
	signer *token.Signer
}

type htmlRespCacheEntry struct {
	html      []byte
	htmlGzip  []byte
	expiresAt time.Time
}

var (
	htmlRespCacheMu sync.Mutex
	htmlRespCache   = make(map[htmlRespCacheKey]*htmlRespCacheEntry)
	htmlRespSF      singleflight.Group

	staticGzipCacheMu    sync.Mutex
	staticGzipCache      = make(map[string][]byte)
	staticGzipCacheBytes int64
)

func getOrCompressStaticAsset(hash string, raw []byte) []byte {
	staticGzipCacheMu.Lock()
	if cached, ok := staticGzipCache[hash]; ok {
		staticGzipCacheMu.Unlock()
		return cached
	}
	staticGzipCacheMu.Unlock()

	gz := gzipBytesLevel(raw, gzip.BestCompression)
	if len(gz) == 0 || len(gz) >= len(raw) {
		return nil
	}

	staticGzipCacheMu.Lock()
	if existing, ok := staticGzipCache[hash]; ok {
		staticGzipCacheMu.Unlock()
		return existing
	}
	if staticGzipCacheBytes+int64(len(gz)) > maxStaticGzipCacheBytes {
		clear(staticGzipCache)
		staticGzipCacheBytes = 0
	}
	staticGzipCache[hash] = gz
	staticGzipCacheBytes += int64(len(gz))
	staticGzipCacheMu.Unlock()
	return gz
}

func (h *sandboxHandler) getOrBuildPublicHTMLResponse(
	rawBytes []byte,
	fileHash string,
	catalogVer uint64,
	selfOrigin, studioURL, canonicalURL string,
	toolRec *core.Record,
	verNum int,
	isPinnedVersion, wildcardMode bool,
	manifest map[string]cas.FileEntry,
	indexable bool,
) (*htmlRespCacheEntry, error) {
	normSlug := toolRec.GetString("slug")
	key := htmlRespCacheKey{
		htmlSkeletonKey: htmlSkeletonKey{
			slug:            normSlug,
			version:         verNum,
			fileHash:        fileHash,
			selfOrigin:      selfOrigin,
			studioURL:       studioURL,
			canonicalURL:    canonicalURL,
			isPinnedVersion: isPinnedVersion,
			wildcardMode:    wildcardMode,
			isPreview:       false,
			indexable:       indexable,
			catalogVersion:  catalogVer,
		},
		signer: h.signer,
	}

	now := time.Now()
	htmlRespCacheMu.Lock()
	if ent, ok := htmlRespCache[key]; ok {
		if now.Before(ent.expiresAt) {
			htmlRespCacheMu.Unlock()
			return ent, nil
		}
		delete(htmlRespCache, key)
	}
	htmlRespCacheMu.Unlock()

	sfKey := fmt.Sprintf("%p|%s|%d|%s|%s|%s|%t|%t|%t|%d",
		h.signer, normSlug, verNum, fileHash, selfOrigin, canonicalURL, isPinnedVersion, wildcardMode, indexable, catalogVer)
	v, err, _ := htmlRespSF.Do(sfKey, func() (any, error) {
		tok, tErr := h.signer.IssueSandboxToken(normSlug, 24*time.Hour)
		if tErr != nil {
			return nil, tErr
		}
		rendered := injectSDKContextCached(rawBytes, fileHash, catalogVer, selfOrigin, studioURL, canonicalURL, toolRec, verNum, isPinnedVersion, wildcardMode, manifest, tok, false, indexable)
		var gz []byte
		if len(rendered) >= minGzipBytes {
			if compressed := gzipBytesLevel(rendered, 6); len(compressed) < len(rendered) {
				gz = compressed
			}
		}
		ent := &htmlRespCacheEntry{
			html:      rendered,
			htmlGzip:  gz,
			expiresAt: time.Now().Add(htmlRespCacheTTL),
		}
		htmlRespCacheMu.Lock()
		if len(htmlRespCache) >= maxHTMLRespCacheItems {
			clear(htmlRespCache)
		}
		htmlRespCache[key] = ent
		htmlRespCacheMu.Unlock()
		return ent, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*htmlRespCacheEntry), nil
}

type htmlSkeletonKey struct {
	slug            string
	version         int
	fileHash        string
	selfOrigin      string
	studioURL       string
	canonicalURL    string
	isPinnedVersion bool
	wildcardMode    bool
	isPreview       bool
	indexable       bool
	catalogVersion  uint64
}

type htmlSkeletonEntry struct {
	prefix    []byte
	suffix    []byte
	expiresAt time.Time
}

var (
	htmlSkeletonCacheMu sync.Mutex
	htmlSkeletonCache   = make(map[htmlSkeletonKey]*htmlSkeletonEntry)
)

func buildHTMLSkeletonWithScope(html []byte, selfOrigin, studioURL, canonicalURL, pwaScope string, toolRec *core.Record, version int, manifest map[string]cas.FileEntry, indexable bool) (prefix, suffix []byte) {
	iconSnippet := ""
	if !iconLinkRe.Match(html) {
		iconSnippet = fmt.Sprintf(`<link rel="icon" type="image/png" sizes="64x64" href="%s/_sdk/favicon.png?v=%s">`, selfOrigin, faviconHash)
	}
	logoPreloadSnippet := ""
	if logoHash != "" && (bytes.Contains(html, []byte(`"/_sdk/logo.png"`)) || bytes.Contains(html, []byte(`'/_sdk/logo.png'`))) {
		hasLogoPreload := logoPreloadRe.Match(html)
		versionedLogoPath := "/_sdk/logo.png?v=" + logoHash
		html = bytes.ReplaceAll(html, []byte(`"/_sdk/logo.png"`), []byte(`"`+versionedLogoPath+`"`))
		html = bytes.ReplaceAll(html, []byte(`'/_sdk/logo.png'`), []byte(`'`+versionedLogoPath+`'`))
		if !hasLogoPreload {
			logoPreloadSnippet = fmt.Sprintf(`<link rel="preload" as="image" href="%s%s">`, selfOrigin, versionedLogoPath)
		}
	}

	pwaSnippet := BuildSandboxPWAHead(html, selfOrigin, pwaScope, toolRec, version, manifest)
	seoSnippet := BuildSandboxSEOHead(html, SandboxSEOOptions{
		ToolRec:      toolRec,
		CanonicalURL: canonicalURL,
		SelfOrigin:   selfOrigin,
		StudioURL:    studioURL,
		Version:      version,
		Indexable:    indexable,
	})

	beforeCtx := iconSnippet + logoPreloadSnippet + pwaSnippet + seoSnippet + `<script>window.__TOOLBAY_CTX__=`
	afterCtx := fmt.Sprintf(`;</script><script src="%s/_sdk/toolbay.js?v=%s"></script>`, selfOrigin, sdkHash)

	loc := headCloseRe.FindIndex(html)
	if loc == nil {
		loc = bodyCloseRe.FindIndex(html)
	}
	if loc != nil {
		pBuf := make([]byte, 0, loc[0]+len(beforeCtx))
		pBuf = append(pBuf, html[:loc[0]]...)
		pBuf = append(pBuf, beforeCtx...)
		sBuf := make([]byte, 0, len(afterCtx)+len(html)-loc[0])
		sBuf = append(sBuf, afterCtx...)
		sBuf = append(sBuf, html[loc[0]:]...)
		return pBuf, sBuf
	}
	pBuf := []byte(beforeCtx)
	sBuf := make([]byte, 0, len(afterCtx)+len(html))
	sBuf = append(sBuf, afterCtx...)
	sBuf = append(sBuf, html...)
	return pBuf, sBuf
}

func marshalSandboxCtx(selfOrigin, studioURL, pwaScope string, toolRec *core.Record, version int, isPinnedVersion bool, tok string, isPreview bool) []byte {
	slug := toolRec.GetString("slug")
	effLifecycle := service.EffectiveLifecycle(toolRec)
	proxyAllow := service.ParseRecordProxyAllow(toolRec)
	if proxyAllow == nil {
		proxyAllow = []string{}
	}
	ctxPayload := map[string]any{
		"slug":       slug,
		"toolName":   toolRec.GetString("name"),
		"version":    version,
		"readOnly":   toolRec.GetBool("data_readonly") || effLifecycle == service.LifecycleArchived,
		"kvReadOnly": toolRec.GetBool("kv_readonly"),
		"tableAcl":   service.ParseRecordTableACL(toolRec),
		"preview":    isPreview,
		"studioUrl":  studioURL,
		"apiBase":    selfOrigin + "/api/v2/apps/" + slug,
		"blobsBase":  selfOrigin + "/_blobs/" + slug,
		"proxyBase":  selfOrigin + "/_proxy/" + slug,
		"fnBase":     selfOrigin + "/_fn/" + slug,
		"proxyAllow": proxyAllow,
		"token":      tok,
		"pwa": map[string]any{
			"enabled":     !isPreview && !isPinnedVersion,
			"scope":       pwaScope,
			"manifestUrl": fmt.Sprintf("%smanifest.webmanifest?v=%d", pwaScope, version),
			"swUrl":       fmt.Sprintf("%ssw.js?v=%d", pwaScope, version),
		},
		"lifecycle": map[string]any{
			"status":      effLifecycle,
			"sunsetAt":    toolRec.GetString("sunset_at"),
			"notice":      toolRec.GetString("sunset_notice"),
			"redirectUrl": sanitizeHTTPURL(toolRec.GetString("redirect_url")),
			"allowRemix":  toolRec.GetBool("allow_remix"),
			"backupUrl":   selfOrigin + "/api/v2/apps/" + slug + "/backup?token=" + url.QueryEscape(tok),
		},
	}
	ctxJSON, _ := json.Marshal(ctxPayload)
	return ctxJSON
}

func injectSDKContextCached(html []byte, fileHash string, catalogVer uint64, selfOrigin, studioURL, canonicalURL string, toolRec *core.Record, version int, isPinnedVersion, wildcardMode bool, manifest map[string]cas.FileEntry, tok string, isPreview, indexable bool) []byte {
	slug := toolRec.GetString("slug")
	pwaScope := toolPWAScope(slug, wildcardMode)
	key := htmlSkeletonKey{
		slug:            slug,
		version:         version,
		fileHash:        fileHash,
		selfOrigin:      selfOrigin,
		studioURL:       studioURL,
		canonicalURL:    canonicalURL,
		isPinnedVersion: isPinnedVersion,
		wildcardMode:    wildcardMode,
		isPreview:       isPreview,
		indexable:       indexable,
		catalogVersion:  catalogVer,
	}

	var prefix, suffix []byte
	now := time.Now()
	htmlSkeletonCacheMu.Lock()
	if ent, ok := htmlSkeletonCache[key]; ok && now.Before(ent.expiresAt) {
		prefix = ent.prefix
		suffix = ent.suffix
	} else if ok {
		delete(htmlSkeletonCache, key)
	}
	htmlSkeletonCacheMu.Unlock()

	if prefix == nil {
		prefix, suffix = buildHTMLSkeletonWithScope(html, selfOrigin, studioURL, canonicalURL, pwaScope, toolRec, version, manifest, indexable)
		if fileHash != "" {
			htmlSkeletonCacheMu.Lock()
			if len(htmlSkeletonCache) >= maxHTMLSkeletonCacheItems {
				clear(htmlSkeletonCache)
			}
			htmlSkeletonCache[key] = &htmlSkeletonEntry{
				prefix:    prefix,
				suffix:    suffix,
				expiresAt: now.Add(htmlSkeletonCacheTTL),
			}
			htmlSkeletonCacheMu.Unlock()
		}
	}

	ctxJSON := marshalSandboxCtx(selfOrigin, studioURL, pwaScope, toolRec, version, isPinnedVersion, tok, isPreview)
	out := make([]byte, 0, len(prefix)+len(ctxJSON)+len(suffix))
	out = append(out, prefix...)
	out = append(out, ctxJSON...)
	out = append(out, suffix...)
	return out
}

func injectSDKContext(html []byte, selfOrigin, studioURL, canonicalURL string, toolRec *core.Record, version int, isPinnedVersion, wildcardMode bool, manifest map[string]cas.FileEntry, tok string, isPreview, indexable bool) []byte {
	slug := toolRec.GetString("slug")
	pwaScope := toolPWAScope(slug, wildcardMode)
	prefix, suffix := buildHTMLSkeletonWithScope(html, selfOrigin, studioURL, canonicalURL, pwaScope, toolRec, version, manifest, indexable)
	ctxJSON := marshalSandboxCtx(selfOrigin, studioURL, pwaScope, toolRec, version, isPinnedVersion, tok, isPreview)
	out := make([]byte, 0, len(prefix)+len(ctxJSON)+len(suffix))
	out = append(out, prefix...)
	out = append(out, ctxJSON...)
	out = append(out, suffix...)
	return out
}

func isLongCacheStaticAsset(targetFile, ext string) bool {
	if ext == ".wasm" {
		return true
	}
	if !strings.HasPrefix(targetFile, "assets/") {
		return false
	}
	base := path.Base(targetFile)
	stem := strings.TrimSuffix(base, path.Ext(base))
	sep := strings.LastIndexAny(stem, "-.")
	if sep < 0 {
		return false
	}
	hash := stem[sep+1:]
	if len(hash) < 8 {
		return false
	}
	hasDigitOrUpper := false
	for i := 0; i < len(hash); i++ {
		c := hash[i]
		switch {
		case c >= '0' && c <= '9', c >= 'A' && c <= 'Z':
			hasDigitOrUpper = true
		case (c >= 'a' && c <= 'z') || c == '_' || c == '-':
		default:
			return false
		}
	}
	return hasDigitOrUpper
}

func dailyVisitorHash(slug string, r *http.Request) string {
	raw := slug + "|" + service.TodayShanghai() + "|" + ClientIP(r) + "|" + r.UserAgent()
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:16])
}

func sanitizeHTTPURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return ""
	}
	if strings.TrimSpace(u.Host) == "" {
		return ""
	}
	return u.String()
}

func renderOfflinePageHTML(toolName, slug, notice, redirectURL string, allowRemix bool, studioURL string) []byte {
	displayName := strings.TrimSpace(toolName)
	if displayName == "" {
		displayName = slug
	}
	if displayName == "" {
		displayName = "此微应用"
	}
	safeName := stdhtml.EscapeString(displayName)

	var noticeBlock string
	if trimmedNotice := strings.TrimSpace(notice); trimmedNotice != "" {
		noticeBlock = fmt.Sprintf(`<div class="notice">%s</div>`, stdhtml.EscapeString(trimmedNotice))
	}

	var actions []string
	if validRedirect := sanitizeHTTPURL(redirectURL); validRedirect != "" {
		actions = append(actions, fmt.Sprintf(`<a class="btn btn-primary" href="%s" rel="noopener noreferrer">前往作者提供的新地址 →</a>`, stdhtml.EscapeString(validRedirect)))
	}
	cleanStudio := strings.TrimRight(strings.TrimSpace(studioURL), "/")
	if allowRemix && cleanStudio != "" {
		remixHref := cleanStudio + "/?remix=" + url.QueryEscape(slug)
		actions = append(actions, fmt.Sprintf(`<a class="btn btn-secondary" href="%s" rel="noopener noreferrer">复刻副本到我的 兔贝 ToolBay</a>`, stdhtml.EscapeString(remixHref)))
	}
	actionsBlock := ""
	if len(actions) > 0 {
		actionsBlock = `<div class="actions">` + strings.Join(actions, "") + `</div>`
	}

	footerBlock := ""
	if cleanStudio != "" {
		footerBlock = fmt.Sprintf(`<div class="footer"><a class="home-link" href="%s">返回 兔贝 ToolBay 广场</a></div>`, stdhtml.EscapeString(cleanStudio))
	}

	page := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<link rel="icon" type="image/png" href="/_sdk/favicon.png">
<title>「%s」已停止服务</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:20px;background:#FAF8F5;color:#171615;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;font-size:14px;line-height:1.6}
.card{width:100%%;max-width:440px;background:#FFFFFF;border:1px solid #E5E5E2;border-radius:16px;padding:28px 24px;box-shadow:0 10px 30px rgba(23,22,21,.06)}
.badge{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;background:#FAF8F5;color:#4B5563;font-size:13px;font-weight:600;margin-bottom:14px}
h1{margin:0 0 10px;font-size:20px;font-weight:650;color:#171615;line-height:1.4;word-break:break-word}
.desc{margin:0 0 16px;font-size:14px;color:#57534E}
.notice{margin:0 0 18px;padding:12px 14px;border-radius:10px;background:#FAF8F5;border:1px solid #E7E5E4;color:#292524;font-size:14px;white-space:pre-wrap;word-break:break-word}
.actions{display:flex;flex-direction:column;gap:10px;margin-top:6px}
.btn{display:flex;align-items:center;justify-content:center;width:100%%;min-height:42px;padding:10px 16px;border-radius:10px;font-size:14px;font-weight:600;text-decoration:none;text-align:center;transition:opacity .15s ease}
.btn:hover{opacity:.92}
.btn-primary{background:#2347E5;color:#FFFFFF}
.btn-secondary{background:#F3F4F6;color:#171615;border:1px solid #E5E7EB}
.footer{margin-top:18px;padding-top:14px;border-top:1px solid #F1F1EE;text-align:center;font-size:13px}
.home-link{color:#57534E;text-decoration:none;font-weight:500}
.home-link:hover{color:#171615;text-decoration:underline}
</style>
</head>
<body>
<div class="card">
  <img src="/_sdk/logo.png" alt="兔贝 ToolBay" width="44" height="44" style="display:block;border-radius:11px;margin-bottom:14px">
  <div class="badge">服务已下线 · 兔贝 ToolBay</div>
  <h1>「%s」已停止服务</h1>
  <p class="desc">该微应用已由作者下线，当前无法继续访问其运行内容与在线数据。</p>
  %s
  %s
  %s
</div>
</body>
</html>`, safeName, safeName, noticeBlock, actionsBlock, footerBlock)
	return []byte(page)
}

func renderPasscodePromptHTML(toolName, unlockPath string) []byte {
	safeName := stdhtml.EscapeString(toolName)
	if safeName == "" {
		safeName = "受保护的微应用"
	}
	unlockJSON, _ := json.Marshal(unlockPath)
	page := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<link rel="icon" type="image/png" href="/_sdk/favicon.png">
<title>%s · 访问验证</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px;background:#FAF8F5;color:#171615;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif}
.card{width:100%%;max-width:380px;background:#ffffff;border:1px solid #e5e5e2;border-radius:16px;padding:28px 24px;box-shadow:0 10px 30px rgba(23,22,21,.06)}
.badge{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;background:#FAF8F5;color:#57534E;font-size:12px;font-weight:600;margin-bottom:14px}
h1{margin:0 0 8px;font-size:19px;font-weight:650;color:#171615}
p{margin:0 0 18px;font-size:13px;line-height:1.5;color:#57534E}
input{width:100%%;height:42px;padding:0 12px;border:1px solid #d1d5db;border-radius:10px;font-size:14px;outline:none;background:#FAF8F5;color:#171615}
input:focus{border-color:#171615;background:#ffffff}
button{margin-top:12px;width:100%%;height:42px;border:none;border-radius:10px;background:#171615;color:#ffffff;font-size:14px;font-weight:600;cursor:pointer}
button:disabled{opacity:.6;cursor:not-allowed}
.err{margin-top:10px;font-size:12px;color:#dc2626;min-height:18px}
</style>
</head>
<body>
<div class="card">
  <img src="/_sdk/logo.png" alt="兔贝 ToolBay" width="44" height="44" style="display:block;border-radius:11px;margin-bottom:14px">
  <div class="badge">兔贝 ToolBay 访问保护</div>
  <h1>%s</h1>
  <p>此微应用已设置访问密码，请输入密码后继续使用。</p>
  <form id="unlockForm">
    <input id="passInput" type="password" placeholder="请输入访问密码" autocomplete="current-password" required autofocus>
    <button id="submitBtn" type="submit">验证并打开</button>
    <div id="errMsg" class="err"></div>
  </form>
</div>
<script>
(function(){
  var form = document.getElementById('unlockForm');
  var input = document.getElementById('passInput');
  var btn = document.getElementById('submitBtn');
  var errEl = document.getElementById('errMsg');
  var endpoint = %s;
  form.addEventListener('submit', async function(e){
    e.preventDefault();
    errEl.textContent = '';
    btn.disabled = true;
    try {
      var res = await fetch(endpoint, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({ passcode: input.value })
      });
      if (!res.ok) {
        var data = {};
        try { data = await res.json(); } catch(_) {}
        errEl.textContent = data.error || '访问密码不正确';
        btn.disabled = false;
        input.focus();
        return;
      }
      window.location.reload();
    } catch (_) {
      errEl.textContent = '网络请求失败，请重试';
      btn.disabled = false;
    }
  });
})();
</script>
</body>
</html>`, safeName, safeName, string(unlockJSON))
	return []byte(page)
}
