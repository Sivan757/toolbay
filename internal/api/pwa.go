package api

import (
	_ "embed"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/service"
)

//go:embed pwa_sw.js
var pwaSWJS []byte

//go:embed pwa-192.png
var pwaIcon192PNG []byte

//go:embed pwa-512.png
var pwaIcon512PNG []byte

//go:embed pwa-maskable-512.png
var pwaIconMaskable512PNG []byte

//go:embed apple-touch-icon.png
var appleTouchIconPNG []byte

var (
	pwaSWHash              = computeSDKHash(pwaSWJS)
	pwaIcon192Hash         = computeSDKHash(pwaIcon192PNG)
	pwaIcon512Hash         = computeSDKHash(pwaIcon512PNG)
	pwaIconMaskable512Hash = computeSDKHash(pwaIconMaskable512PNG)
	appleTouchIconHash     = computeSDKHash(appleTouchIconPNG)

	linkManifestRe      = regexp.MustCompile(`(?i)<link\b[^>]*\brel\s*=\s*["'][^"']*\bmanifest\b[^"']*["']`)
	appleTouchIconRe    = regexp.MustCompile(`(?i)<link\b[^>]*\brel\s*=\s*["'][^"']*apple-touch-icon[^"']*["']`)
	metaThemeColorRe    = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']theme-color["'][^>]*>`)
	metaThemeColorValRe = regexp.MustCompile(`(?i)\bcontent\s*=\s*["']([^"']+)["']`)
	metaMobileWebAppRe  = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']mobile-web-app-capable["']`)
	metaAppleWebAppRe   = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']apple-mobile-web-app-capable["']`)
	metaAppleStatusRe   = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']apple-mobile-web-app-status-bar-style["']`)
	metaAppleTitleRe    = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']apple-mobile-web-app-title["']`)
	safeColorValueRe    = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|(?:rgb|rgba|hsl|hsla)\([0-9.,%\s/]+\)|[a-zA-Z]{3,20})$`)
)

const defaultPWAThemeColor = "#FAF8F5"

type pwaManifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

type pwaWebManifest struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	ShortName       string            `json:"short_name"`
	Description     string            `json:"description"`
	Lang            string            `json:"lang"`
	StartURL        string            `json:"start_url"`
	Scope           string            `json:"scope"`
	Display         string            `json:"display"`
	BackgroundColor string            `json:"background_color"`
	ThemeColor      string            `json:"theme_color"`
	Icons           []pwaManifestIcon `json:"icons"`
}

func registerSandboxPWARoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /_sdk/pwa/icon-192.png", func(w http.ResponseWriter, r *http.Request) {
		serveEmbeddedAsset(w, r, "image/png", pwaIcon192Hash, pwaIcon192PNG)
	})
	mux.HandleFunc("GET /_sdk/pwa/icon-512.png", func(w http.ResponseWriter, r *http.Request) {
		serveEmbeddedAsset(w, r, "image/png", pwaIcon512Hash, pwaIcon512PNG)
	})
	mux.HandleFunc("GET /_sdk/pwa/icon-maskable-512.png", func(w http.ResponseWriter, r *http.Request) {
		serveEmbeddedAsset(w, r, "image/png", pwaIconMaskable512Hash, pwaIconMaskable512PNG)
	})
	mux.HandleFunc("GET /_sdk/pwa/apple-touch-icon.png", func(w http.ResponseWriter, r *http.Request) {
		serveEmbeddedAsset(w, r, "image/png", appleTouchIconHash, appleTouchIconPNG)
	})
}

func toolPWAScope(slug string, wildcardMode bool) string {
	if wildcardMode {
		return "/"
	}
	return "/t/" + slug + "/"
}

func truncatePWARunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= maxRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}

func extractThemeColor(html []byte) string {
	headScope := html
	if m := headSectionRe.Find(html); m != nil {
		headScope = m
	}
	tag := metaThemeColorRe.Find(headScope)
	if tag == nil {
		return defaultPWAThemeColor
	}
	m := metaThemeColorValRe.FindSubmatch(tag)
	if len(m) < 2 {
		return defaultPWAThemeColor
	}
	val := strings.TrimSpace(string(m[1]))
	if !safeColorValueRe.MatchString(val) {
		return defaultPWAThemeColor
	}
	return val
}

func resolveBundleIconURL(scope string, manifest map[string]cas.FileEntry, candidates ...string) string {
	for _, name := range candidates {
		if entry, ok := manifest[name]; ok {
			v := entry.Hash
			if len(v) > 10 {
				v = v[:10]
			}
			return scope + name + "?v=" + v
		}
	}
	return ""
}

// BuildSandboxPWAHead generates non-duplicate PWA manifest, theme-color, and Apple/mobile web app head tags.
func BuildSandboxPWAHead(html []byte, selfOrigin, scope string, toolRec *core.Record, version int, manifest map[string]cas.FileEntry) string {
	if toolRec == nil || scope == "" {
		return ""
	}
	slug := toolRec.GetString("slug")
	toolName := strings.TrimSpace(toolRec.GetString("name"))
	if toolName == "" {
		toolName = slug
	}
	shortName := truncatePWARunes(toolName, 12)
	escShortName := stdhtml.EscapeString(shortName)

	headScope := html
	if m := headSectionRe.Find(html); m != nil {
		headScope = m
	}

	var b strings.Builder
	if !linkManifestRe.Match(headScope) {
		manifestHref := fmt.Sprintf("%smanifest.webmanifest?v=%d", scope, version)
		if _, hasJSON := manifest["manifest.json"]; hasJSON {
			if _, hasWebManifest := manifest["manifest.webmanifest"]; !hasWebManifest {
				manifestHref = fmt.Sprintf("%smanifest.json?v=%d", scope, version)
			}
		}
		b.WriteString(fmt.Sprintf(`<link rel="manifest" href="%s" crossorigin="use-credentials">`, stdhtml.EscapeString(manifestHref)))
	}
	if !metaThemeColorRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta name="theme-color" content="%s">`, defaultPWAThemeColor))
	}
	if !metaMobileWebAppRe.Match(headScope) {
		b.WriteString(`<meta name="mobile-web-app-capable" content="yes">`)
	}
	if !metaAppleWebAppRe.Match(headScope) {
		b.WriteString(`<meta name="apple-mobile-web-app-capable" content="yes">`)
	}
	if !metaAppleStatusRe.Match(headScope) {
		b.WriteString(`<meta name="apple-mobile-web-app-status-bar-style" content="default">`)
	}
	if !metaAppleTitleRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta name="apple-mobile-web-app-title" content="%s">`, escShortName))
	}
	if !appleTouchIconRe.Match(headScope) {
		appleIconHref := resolveBundleIconURL(scope, manifest, "apple-touch-icon.png", "icon-192.png", "pwa-192x192.png")
		if appleIconHref == "" {
			appleIconHref = fmt.Sprintf("%s/_sdk/pwa/apple-touch-icon.png?v=%s", selfOrigin, appleTouchIconHash)
		}
		b.WriteString(fmt.Sprintf(`<link rel="apple-touch-icon" sizes="180x180" href="%s">`, stdhtml.EscapeString(appleIconHref)))
	}
	return b.String()
}

func (h *sandboxHandler) serveToolPWAManifest(
	w http.ResponseWriter,
	r *http.Request,
	toolRec *core.Record,
	verRec *core.Record,
	manifest map[string]cas.FileEntry,
	selfOrigin string,
	wildcardMode bool,
) {
	if service.EffectiveLifecycle(toolRec) == service.LifecycleOffline {
		http.Error(w, "Tool is offline", http.StatusGone)
		return
	}

	normSlug := toolRec.GetString("slug")
	scope := toolPWAScope(normSlug, wildcardMode)
	toolName := strings.TrimSpace(toolRec.GetString("name"))
	if toolName == "" {
		toolName = normSlug
	}
	shortName := truncatePWARunes(toolName, 12)
	desc := strings.TrimSpace(toolRec.GetString("description"))
	if desc == "" {
		desc = fmt.Sprintf("%s — 兔贝 ToolBay 微应用", toolName)
	}

	themeColor := defaultPWAThemeColor
	if verRec != nil && h.svc != nil {
		entryFile := verRec.GetString("entry_file")
		if entry, ok := manifest[entryFile]; ok {
			if rawHTML, err := h.svc.CAS().GetBytes(entry.Hash); err == nil {
				themeColor = extractThemeColor(rawHTML)
			}
		}
	}

	icon192 := resolveBundleIconURL(scope, manifest, "pwa-192x192.png", "icon-192.png")
	if icon192 == "" {
		icon192 = fmt.Sprintf("%s/_sdk/pwa/icon-192.png?v=%s", selfOrigin, pwaIcon192Hash)
	}
	icon512 := resolveBundleIconURL(scope, manifest, "pwa-512x512.png", "icon-512.png")
	if icon512 == "" {
		icon512 = fmt.Sprintf("%s/_sdk/pwa/icon-512.png?v=%s", selfOrigin, pwaIcon512Hash)
	}
	iconMaskable := resolveBundleIconURL(scope, manifest, "pwa-maskable-512x512.png", "icon-maskable-512.png")
	if iconMaskable == "" {
		iconMaskable = fmt.Sprintf("%s/_sdk/pwa/icon-maskable-512.png?v=%s", selfOrigin, pwaIconMaskable512Hash)
	}

	doc := pwaWebManifest{
		ID:              scope,
		Name:            toolName,
		ShortName:       shortName,
		Description:     desc,
		Lang:            "zh-CN",
		StartURL:        scope,
		Scope:           scope,
		Display:         "standalone",
		BackgroundColor: themeColor,
		ThemeColor:      themeColor,
		Icons: []pwaManifestIcon{
			{Src: icon192, Sizes: "192x192", Type: "image/png", Purpose: "any"},
			{Src: icon512, Sizes: "512x512", Type: "image/png", Purpose: "any"},
			{Src: iconMaskable, Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
		},
	}

	payload, err := json.Marshal(doc)
	if err != nil {
		http.Error(w, "failed to render manifest", http.StatusInternalServerError)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	serveGeneratedAsset(w, r, "application/manifest+json; charset=utf-8", computeSDKHash(payload), payload, "public, max-age=300")
}

func (h *sandboxHandler) serveToolPWAServiceWorker(
	w http.ResponseWriter,
	r *http.Request,
	toolRec *core.Record,
	wildcardMode bool,
) {
	if service.EffectiveLifecycle(toolRec) == service.LifecycleOffline {
		http.Error(w, "Tool is offline", http.StatusGone)
		return
	}
	normSlug := toolRec.GetString("slug")
	scope := toolPWAScope(normSlug, wildcardMode)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Service-Worker-Allowed", scope)
	w.Header().Set("ETag", `"`+pwaSWHash+`"`)
	if r.Header.Get("If-None-Match") == `"`+pwaSWHash+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(pwaSWJS)
}
