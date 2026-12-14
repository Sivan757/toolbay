package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

var (
	headSectionRe    = regexp.MustCompile(`(?is)<head\b[^>]*>.*?</head>`)
	metaDescRe       = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']description["']`)
	linkCanonicalRe  = regexp.MustCompile(`(?i)<link\b[^>]*\brel\s*=\s*["']canonical["']`)
	metaRobotsRe     = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']robots["']`)
	ogTypeRe         = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']og:type["']`)
	ogSiteNameRe     = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']og:site_name["']`)
	ogDescRe         = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']og:description["']`)
	ogURLRe          = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']og:url["']`)
	ogImageRe        = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']og:image["']`)
	ogImageWRe       = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']og:image:width["']`)
	ogImageHRe       = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']og:image:height["']`)
	twitterCardRe    = regexp.MustCompile(`(?i)\bname\s*=\s*["']twitter:card["']`)
	twitterTitleRe   = regexp.MustCompile(`(?i)\bname\s*=\s*["']twitter:title["']`)
	twitterDescRe    = regexp.MustCompile(`(?i)\bname\s*=\s*["']twitter:description["']`)
	twitterImageRe   = regexp.MustCompile(`(?i)\bname\s*=\s*["']twitter:image["']`)
	jsonLDRe         = regexp.MustCompile(`(?i)<script\b[^>]*\btype\s*=\s*["']application/ld\+json["']`)
	studioRootDivRe  = regexp.MustCompile(`(?i)<div\s+id\s*=\s*["']root["']\s*>\s*</div>`)
)

// SandboxSEOOptions controls SEO head tag generation for sandboxed tool HTML responses.
type SandboxSEOOptions struct {
	ToolRec      *core.Record
	CanonicalURL string
	SelfOrigin   string
	StudioURL    string
	Version      int
	Indexable    bool
}

// BuildToolCanonicalURL computes the deterministic canonical URL for a tool and optional subpath.
// Priority: (1) customDomains (lexicographically smallest host), (2) wildcardDomain,
// (3) sandboxBaseURL/t/<slug>, (4) fallbackOrigin/t/<slug>.
func BuildToolCanonicalURL(
	slug, subpath, studioURL, sandboxBaseURL, wildcardScheme, wildcardDomain string,
	customDomains map[string]string,
	fallbackOrigin string,
) string {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	if normSlug == "" {
		return ""
	}

	var base string

	// 1. Custom domain mapping (deterministic lexicographically smallest host)
	if len(customDomains) > 0 {
		var matchedHosts []string
		for rawHost, mappedSlug := range customDomains {
			if strings.EqualFold(strings.TrimSpace(mappedSlug), normSlug) {
				h := normalizeCustomDomainHost(rawHost)
				if h != "" {
					matchedHosts = append(matchedHosts, h)
				}
			}
		}
		if len(matchedHosts) > 0 {
			sort.Strings(matchedHosts)
			host := matchedHosts[0]
			scheme := resolveDomainScheme(host, wildcardScheme, studioURL)
			base = scheme + "://" + host
		}
	}

	// 2. Wildcard subdomain
	if base == "" && strings.TrimSpace(wildcardDomain) != "" {
		parsedScheme, parsedDomain := config.ParseWildcardDomain(wildcardDomain)
		if parsedDomain != "" {
			scheme := strings.TrimSpace(wildcardScheme)
			if scheme == "" {
				scheme = parsedScheme
			}
			if scheme == "" {
				scheme = resolveDomainScheme(parsedDomain, "", studioURL)
			}
			base = fmt.Sprintf("%s://%s.%s", scheme, normSlug, parsedDomain)
		}
	}

	// 3. Explicit sandbox base URL
	if base == "" {
		sb := strings.TrimRight(strings.TrimSpace(sandboxBaseURL), "/")
		if sb != "" {
			base = sb + "/t/" + normSlug
		}
	}

	// 4. Fallback origin
	if base == "" {
		fb := strings.TrimRight(strings.TrimSpace(fallbackOrigin), "/")
		if fb != "" {
			base = fb + "/t/" + normSlug
		} else {
			base = "/t/" + normSlug
		}
	}

	cleanSub := normalizeCanonicalSubpath(subpath)
	if cleanSub == "" {
		return base + "/"
	}
	return base + "/" + cleanSub
}

func normalizeCustomDomainHost(raw string) string {
	v := strings.TrimSpace(raw)
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "http://") {
		v = v[7:]
	} else if strings.HasPrefix(lower, "https://") {
		v = v[8:]
	}
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	return stripHostPort(v)
}

func resolveDomainScheme(host, wildcardScheme, studioURL string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if strings.HasPrefix(h, "localhost") || strings.HasPrefix(h, "127.0.0.1") || strings.HasSuffix(h, ".local") {
		return "http"
	}
	if strings.EqualFold(strings.TrimSpace(wildcardScheme), "http") {
		return "http"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(studioURL)), "http://") && strings.TrimSpace(wildcardScheme) == "" {
		return "http"
	}
	return "https"
}

func normalizeCanonicalSubpath(subpath string) string {
	s := strings.TrimSpace(subpath)
	s = strings.TrimLeft(s, "/")
	if s == "" || s == "." || s == "index.html" || s == "index.htm" {
		return ""
	}
	if strings.HasSuffix(s, "/index.html") {
		return strings.TrimSuffix(s, "index.html")
	}
	if strings.HasSuffix(s, "/index.htm") {
		return strings.TrimSuffix(s, "index.htm")
	}
	return s
}

// BuildSandboxSEOHead generates non-duplicate SEO meta, canonical, OpenGraph, Twitter, and JSON-LD head tags.
func BuildSandboxSEOHead(html []byte, opts SandboxSEOOptions) string {
	if opts.ToolRec == nil {
		return ""
	}
	slug := opts.ToolRec.GetString("slug")
	toolName := strings.TrimSpace(opts.ToolRec.GetString("name"))
	if toolName == "" {
		toolName = slug
	}
	category := strings.TrimSpace(opts.ToolRec.GetString("category"))
	toolDesc := strings.TrimSpace(opts.ToolRec.GetString("description"))
	if toolDesc == "" {
		if category != "" {
			toolDesc = fmt.Sprintf("%s（%s）— 兔贝 ToolBay 在线微应用", toolName, category)
		} else {
			toolDesc = fmt.Sprintf("%s — 兔贝 ToolBay 在线微应用", toolName)
		}
	}

	headScope := html
	if m := headSectionRe.Find(html); m != nil {
		headScope = m
	}

	ogImageURL := fmt.Sprintf("%s/_sdk/og/default.png", opts.SelfOrigin)
	if opts.Indexable {
		ogImageURL = fmt.Sprintf("%s/_sdk/og/%s.png?v=%d", opts.SelfOrigin, url.PathEscape(slug), opts.Version)
		if ogHash := strings.TrimSpace(opts.ToolRec.GetString("og_image_hash")); ogHash != "" {
			short := ogHash
			if len(short) > 8 {
				short = short[:8]
			}
			ogImageURL += "&t=" + url.QueryEscape(short)
		}
	}

	escName := stdhtml.EscapeString(toolName)
	escDesc := stdhtml.EscapeString(toolDesc)
	escCanonical := stdhtml.EscapeString(opts.CanonicalURL)
	escImage := stdhtml.EscapeString(ogImageURL)

	var b strings.Builder
	if !opts.Indexable && !metaRobotsRe.Match(headScope) {
		b.WriteString(`<meta name="robots" content="noindex, nofollow">`)
	}
	if !metaDescRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta name="description" content="%s">`, escDesc))
	}
	if opts.CanonicalURL != "" && !linkCanonicalRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<link rel="canonical" href="%s">`, escCanonical))
	}
	if !ogTypeRe.Match(headScope) {
		b.WriteString(`<meta property="og:type" content="website">`)
	}
	if !ogSiteNameRe.Match(headScope) {
		b.WriteString(`<meta property="og:site_name" content="兔贝 ToolBay">`)
	}
	if !ogTitleRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta property="og:title" content="%s">`, escName))
	}
	if !ogDescRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta property="og:description" content="%s">`, escDesc))
	}
	if opts.CanonicalURL != "" && !ogURLRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta property="og:url" content="%s">`, escCanonical))
	}
	if !ogImageRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta property="og:image" content="%s">`, escImage))
	}
	if !ogImageWRe.Match(headScope) {
		b.WriteString(`<meta property="og:image:width" content="1200">`)
	}
	if !ogImageHRe.Match(headScope) {
		b.WriteString(`<meta property="og:image:height" content="630">`)
	}
	if !twitterCardRe.Match(headScope) {
		b.WriteString(`<meta name="twitter:card" content="summary_large_image">`)
	}
	if !twitterTitleRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta name="twitter:title" content="%s">`, escName))
	}
	if !twitterDescRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta name="twitter:description" content="%s">`, escDesc))
	}
	if !twitterImageRe.Match(headScope) {
		b.WriteString(fmt.Sprintf(`<meta name="twitter:image" content="%s">`, escImage))
	}

	if opts.Indexable && !jsonLDRe.Match(headScope) {
		appType := "WebApplication"
		if slug == "home" {
			appType = "SoftwareApplication"
		}
		appCategory := category
		if appCategory == "" {
			appCategory = "UtilitiesApplication"
		}
		ownerName := strings.TrimSpace(opts.ToolRec.GetString("owner_name"))
		if ownerName == "" {
			ownerName = "兔贝官方"
		}
		authorType := "Person"
		if ownerName == "兔贝官方" {
			authorType = "Organization"
		}
		ld := map[string]any{
			"@context":            "https://schema.org",
			"@type":               appType,
			"name":                toolName,
			"description":         toolDesc,
			"url":                 opts.CanonicalURL,
			"applicationCategory": appCategory,
			"operatingSystem":     "Web",
			"inLanguage":          "zh-CN",
			"image":               ogImageURL,
			"offers": map[string]any{
				"@type":         "Offer",
				"price":         "0",
				"priceCurrency": "CNY",
			},
			"author": map[string]any{
				"@type": authorType,
				"name":  ownerName,
			},
		}
		if updated := opts.ToolRec.GetDateTime("updated").String(); updated != "" {
			ld["dateModified"] = updated
		}
		if rawLD, err := safeMarshalJSONLD(ld); err == nil {
			b.WriteString(`<script type="application/ld+json">`)
			b.WriteString(rawLD)
			b.WriteString(`</script>`)
		}
	}

	return b.String()
}

func safeMarshalJSONLD(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(raw), "</", `<\/`), nil
}

func safeMarshalBootstrapJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	replacer := strings.NewReplacer(
		"<", `\u003c`,
		">", `\u003e`,
		"&", `\u0026`,
		"\u2028", `\u2028`,
		"\u2029", `\u2029`,
	)
	return replacer.Replace(string(raw)), nil
}

type sitemapURL struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type categoryCount struct {
	Name  string
	Count int
}

type exploreToolItem struct {
	Slug        string
	Name        string
	Description string
	Category    string
	OwnerName   string
	Canonical   string
	Updated     string
}

// RegisterStudioSEORoutes mounts robots.txt, sitemap.xml, og-default.png, and /explore SSR routes on Studio.
func RegisterStudioSEORoutes(r *router.Router[*core.RequestEvent], svc *service.Service, cfg *config.Config) {
	r.GET("/robots.txt", func(e *core.RequestEvent) error {
		baseURL := resolveStudioBaseURL(cfg, e.Request)
		e.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		e.Response.Header().Set("Cache-Control", "public, max-age=3600")
		var b strings.Builder
		b.WriteString("User-agent: *\n")
		b.WriteString("Allow: /\n")
		b.WriteString("Allow: /explore\n")
		b.WriteString("Disallow: /api/\n")
		b.WriteString("Disallow: /_/\n")
		b.WriteString("Disallow: /oauth/\n")
		b.WriteString("Disallow: /console\n")
		if baseURL != "" {
			b.WriteString("Sitemap: " + baseURL + "/sitemap.xml\n")
		}
		_, err := e.Response.Write([]byte(b.String()))
		return err
	})

	r.GET("/sitemap.xml", func(e *core.RequestEvent) error {
		baseURL := resolveStudioBaseURL(cfg, e.Request)
		records, err := svc.ListIndexableToolRecords()
		if err != nil {
			return e.InternalServerError("failed to generate sitemap", err)
		}
		items, cats := buildExploreCatalog(records, baseURL, cfg)

		urls := make([]sitemapURL, 0, 2+len(cats)+len(items))
		if baseURL != "" {
			urls = append(urls,
				sitemapURL{Loc: baseURL + "/", ChangeFreq: "daily", Priority: "1.0"},
				sitemapURL{Loc: baseURL + "/explore", ChangeFreq: "daily", Priority: "0.8"},
			)
			for _, c := range cats {
				urls = append(urls, sitemapURL{
					Loc:        baseURL + "/explore/" + url.PathEscape(c.Name),
					ChangeFreq: "daily",
					Priority:   "0.7",
				})
			}
		}
		for _, item := range items {
			prio := "0.8"
			freq := "weekly"
			if item.Slug == "home" {
				prio = "1.0"
				freq = "daily"
			}
			urls = append(urls, sitemapURL{
				Loc:        item.Canonical,
				LastMod:    item.Updated,
				ChangeFreq: freq,
				Priority:   prio,
			})
		}

		payload, err := xml.MarshalIndent(sitemapURLSet{
			Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
			URLs:  urls,
		}, "", "  ")
		if err != nil {
			return e.InternalServerError("failed to encode sitemap", err)
		}

		e.Response.Header().Set("Content-Type", "application/xml; charset=utf-8")
		e.Response.Header().Set("Cache-Control", "public, max-age=300")
		_, err = e.Response.Write(append([]byte(xml.Header), payload...))
		return err
	})

	r.GET("/og-default.png", func(e *core.RequestEvent) error {
		pngBytes, err := RenderDefaultOGPNG()
		if err != nil {
			return e.InternalServerError("failed to render og image", err)
		}
		etag := `"` + computeSDKHash(pngBytes) + `"`
		e.Response.Header().Set("Content-Type", "image/png")
		e.Response.Header().Set("ETag", etag)
		e.Response.Header().Set("Cache-Control", "public, max-age=86400")
		setHeaderIfEmpty(e.Response.Header(), "X-Content-Type-Options", "nosniff")
		if e.Request.Header.Get("If-None-Match") == etag {
			e.Response.WriteHeader(http.StatusNotModified)
			return nil
		}
		if e.Request.Method == http.MethodHead {
			return nil
		}
		_, err = e.Response.Write(pngBytes)
		return err
	})

	serveExplore := func(e *core.RequestEvent, activeCategory string) error {
		baseURL := resolveStudioBaseURL(cfg, e.Request)
		records, err := svc.ListIndexableToolRecords()
		if err != nil {
			return e.InternalServerError("failed to load directory", err)
		}
		items, cats := buildExploreCatalog(records, baseURL, cfg)

		filtered := items
		if activeCategory != "" {
			filtered = make([]exploreToolItem, 0)
			for _, item := range items {
				if item.Category == activeCategory {
					filtered = append(filtered, item)
				}
			}
			if len(filtered) == 0 {
				e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
				e.Response.Header().Set("X-Robots-Tag", "noindex, nofollow")
				e.Response.Header().Set("Cache-Control", "no-store")
				e.Response.WriteHeader(http.StatusNotFound)
				_, wErr := e.Response.Write(renderExploreNotFoundHTML(baseURL, activeCategory))
				return wErr
			}
		}

		e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		e.Response.Header().Set("Cache-Control", "public, max-age=120")
		_, wErr := e.Response.Write(renderExploreHTML(baseURL, activeCategory, filtered, cats, len(items)))
		return wErr
	}

	r.GET("/explore", func(e *core.RequestEvent) error {
		return serveExplore(e, "")
	})

	r.GET("/explore/{category}", func(e *core.RequestEvent) error {
		rawCat := e.Request.PathValue("category")
		cat, err := url.PathUnescape(rawCat)
		if err != nil {
			cat = rawCat
		}
		cat = strings.TrimSpace(cat)
		return serveExplore(e, cat)
	})
}

const (
	studioHTMLCacheTTL      = 10 * time.Second
	maxStudioHTMLCacheItems = 64
)

type studioHTMLCacheKey struct {
	svc            *service.Service
	baseURL        string
	catalogVersion uint64
	rawHTMLHash    string
}

type studioHTMLCacheEntry struct {
	html      []byte
	htmlGzip  []byte
	etag      string
	expiresAt time.Time
}

var (
	studioHTMLCacheMu sync.Mutex
	studioHTMLCache   = make(map[studioHTMLCacheKey]*studioHTMLCacheEntry)
)

// RenderStudioIndexHTML injects SEO head tags, JSON-LD, bootstrap JSON, and semantic <noscript> directory content into Studio index.html.
func RenderStudioIndexHTML(rawIndexHTML []byte, svc *service.Service, cfg *config.Config, req *http.Request) []byte {
	rendered, _ := RenderStudioIndexHTMLWithETag(rawIndexHTML, svc, cfg, req)
	return rendered
}

// RenderStudioIndexHTMLWithPrecompressed renders Studio index.html with a short-TTL catalog-versioned cache,
// precomputed gzip payload, and ETag.
func RenderStudioIndexHTMLWithPrecompressed(rawIndexHTML []byte, svc *service.Service, cfg *config.Config, req *http.Request) ([]byte, []byte, string) {
	baseURL := resolveStudioBaseURL(cfg, req)
	var catalogVer uint64
	var rawHash string
	if svc != nil {
		catalogVer = svc.CatalogVersion()
		rawSum := sha256.Sum256(rawIndexHTML)
		rawHash = hex.EncodeToString(rawSum[:8])
		key := studioHTMLCacheKey{
			svc:            svc,
			baseURL:        baseURL,
			catalogVersion: catalogVer,
			rawHTMLHash:    rawHash,
		}
		now := time.Now()
		studioHTMLCacheMu.Lock()
		if entry, ok := studioHTMLCache[key]; ok {
			if now.Before(entry.expiresAt) {
				cp := append([]byte(nil), entry.html...)
				gz := append([]byte(nil), entry.htmlGzip...)
				etag := entry.etag
				studioHTMLCacheMu.Unlock()
				return cp, gz, etag
			}
			delete(studioHTMLCache, key)
		}
		studioHTMLCacheMu.Unlock()
	}

	var items []exploreToolItem
	var cats []categoryCount
	var publicTools []service.ToolDTO
	if svc != nil {
		if records, err := svc.ListIndexableToolRecords(); err == nil {
			items, cats = buildExploreCatalog(records, baseURL, cfg)
		}
		if listed, err := svc.ListTools(nil, "all"); err == nil && listed != nil {
			publicTools = listed
		}
	}
	if publicTools == nil {
		publicTools = []service.ToolDTO{}
	}

	const (
		studioTitle = "兔贝 ToolBay · AI 微应用创意工坊"
		studioDesc  = "兔贝 ToolBay：把一句话灵感变成可分享的在线小工具。打开即用，自带云端保存，探索创意微应用与 AI 一句话上手指南。"
	)
	homeURL := baseURL + "/"
	ogImageURL := baseURL + "/og-default.png"
	if baseURL == "" {
		homeURL = "/"
		ogImageURL = "/og-default.png"
	}

	headScope := rawIndexHTML
	if m := headSectionRe.Find(rawIndexHTML); m != nil {
		headScope = m
	}

	var headInject strings.Builder
	if !metaDescRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta name="description" content="%s">`, stdhtml.EscapeString(studioDesc)))
	}
	if !linkCanonicalRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<link rel="canonical" href="%s">`, stdhtml.EscapeString(homeURL)))
	}
	headInject.WriteString(`<meta property="og:type" content="website">`)
	headInject.WriteString(`<meta property="og:site_name" content="兔贝 ToolBay">`)
	headInject.WriteString(fmt.Sprintf(`<meta property="og:title" content="%s">`, stdhtml.EscapeString(studioTitle)))
	headInject.WriteString(fmt.Sprintf(`<meta property="og:description" content="%s">`, stdhtml.EscapeString(studioDesc)))
	headInject.WriteString(fmt.Sprintf(`<meta property="og:url" content="%s">`, stdhtml.EscapeString(homeURL)))
	headInject.WriteString(fmt.Sprintf(`<meta property="og:image" content="%s">`, stdhtml.EscapeString(ogImageURL)))
	headInject.WriteString(`<meta property="og:image:width" content="1200">`)
	headInject.WriteString(`<meta property="og:image:height" content="630">`)
	headInject.WriteString(`<meta name="twitter:card" content="summary_large_image">`)
	headInject.WriteString(fmt.Sprintf(`<meta name="twitter:title" content="%s">`, stdhtml.EscapeString(studioTitle)))
	headInject.WriteString(fmt.Sprintf(`<meta name="twitter:description" content="%s">`, stdhtml.EscapeString(studioDesc)))
	headInject.WriteString(fmt.Sprintf(`<meta name="twitter:image" content="%s">`, stdhtml.EscapeString(ogImageURL)))

	listElements := make([]map[string]any, 0, min(len(items), 30))
	for i, item := range items {
		if i >= 30 {
			break
		}
		listElements = append(listElements, map[string]any{
			"@type":    "ListItem",
			"position": i + 1,
			"name":     item.Name,
			"url":      item.Canonical,
		})
	}
	ldGraph := map[string]any{
		"@context": "https://schema.org",
		"@graph": []any{
			map[string]any{
				"@type":       "WebSite",
				"name":        "兔贝 ToolBay",
				"url":         homeURL,
				"description": studioDesc,
				"inLanguage":  "zh-CN",
			},
			map[string]any{
				"@type":           "ItemList",
				"name":            "兔贝 ToolBay 精选在线微应用",
				"numberOfItems":   len(listElements),
				"itemListElement": listElements,
			},
		},
	}
	if rawLD, err := safeMarshalJSONLD(ldGraph); err == nil {
		headInject.WriteString(`<script type="application/ld+json">`)
		headInject.WriteString(rawLD)
		headInject.WriteString(`</script>`)
	}

	bootstrapDoc := map[string]any{
		"config":      buildPublicConfigMap(cfg, svc),
		"publicTools": publicTools,
	}
	if rawBootstrap, err := safeMarshalBootstrapJSON(bootstrapDoc); err == nil {
		headInject.WriteString(`<script id="__TOOLBAY_BOOTSTRAP__" type="application/json">`)
		headInject.WriteString(rawBootstrap)
		headInject.WriteString(`</script>`)
	}

	out := rawIndexHTML
	if loc := headCloseRe.FindIndex(out); loc != nil {
		var buf bytes.Buffer
		buf.Write(out[:loc[0]])
		buf.WriteString(headInject.String())
		buf.Write(out[loc[0]:])
		out = buf.Bytes()
	}

	var noscriptBuf strings.Builder
	noscriptBuf.WriteString(`<div id="root"><noscript><main style="max-width:960px;margin:40px auto;padding:0 20px;font-family:-apple-system,BlinkMacSystemFont,'PingFang SC',sans-serif;color:#171615;">`)
	noscriptBuf.WriteString(`<h1>兔贝 ToolBay · AI 微应用创意工坊</h1>`)
	noscriptBuf.WriteString(`<p>` + stdhtml.EscapeString(studioDesc) + `</p>`)
	noscriptBuf.WriteString(`<nav aria-label="微应用分类目录" style="margin:16px 0;">`)
	exploreHref := "/explore"
	if baseURL != "" {
		exploreHref = baseURL + "/explore"
	}
	noscriptBuf.WriteString(fmt.Sprintf(`<a href="%s" style="margin-right:12px;">全部微应用目录</a>`, stdhtml.EscapeString(exploreHref)))
	for _, c := range cats {
		catHref := "/explore/" + url.PathEscape(c.Name)
		if baseURL != "" {
			catHref = baseURL + catHref
		}
		noscriptBuf.WriteString(fmt.Sprintf(`<a href="%s" style="margin-right:12px;">%s (%d)</a>`, stdhtml.EscapeString(catHref), stdhtml.EscapeString(c.Name), c.Count))
	}
	noscriptBuf.WriteString(`</nav>`)
	if len(items) > 0 {
		noscriptBuf.WriteString(`<ul>`)
		for i, item := range items {
			if i >= 50 {
				break
			}
			noscriptBuf.WriteString(fmt.Sprintf(
				`<li><a href="%s">%s</a> — %s</li>`,
				stdhtml.EscapeString(item.Canonical),
				stdhtml.EscapeString(item.Name),
				stdhtml.EscapeString(item.Description),
			))
		}
		noscriptBuf.WriteString(`</ul>`)
	}
	noscriptBuf.WriteString(`</main></noscript></div>`)

	out = studioRootDivRe.ReplaceAllLiteral(out, []byte(noscriptBuf.String()))

	sum := sha256.Sum256(out)
	etag := fmt.Sprintf(`"studio-%s"`, hex.EncodeToString(sum[:8]))
	gz := gzipBytes(out)

	if svc != nil && svc.CatalogVersion() == catalogVer {
		key := studioHTMLCacheKey{
			svc:            svc,
			baseURL:        baseURL,
			catalogVersion: catalogVer,
			rawHTMLHash:    rawHash,
		}
		studioHTMLCacheMu.Lock()
		if len(studioHTMLCache) >= maxStudioHTMLCacheItems {
			clear(studioHTMLCache)
		}
		studioHTMLCache[key] = &studioHTMLCacheEntry{
			html:      append([]byte(nil), out...),
			htmlGzip:  append([]byte(nil), gz...),
			etag:      etag,
			expiresAt: time.Now().Add(studioHTMLCacheTTL),
		}
		studioHTMLCacheMu.Unlock()
	}

	return out, gz, etag
}

// RenderStudioIndexHTMLWithETag renders Studio index.html with a short-TTL catalog-versioned cache and precomputed ETag.
func RenderStudioIndexHTMLWithETag(rawIndexHTML []byte, svc *service.Service, cfg *config.Config, req *http.Request) ([]byte, string) {
	rendered, _, etag := RenderStudioIndexHTMLWithPrecompressed(rawIndexHTML, svc, cfg, req)
	return rendered, etag
}

func resolveStudioBaseURL(cfg *config.Config, r *http.Request) string {
	if cfg != nil && strings.TrimSpace(cfg.StudioURL) != "" {
		return strings.TrimRight(strings.TrimSpace(cfg.StudioURL), "/")
	}
	if r != nil && strings.TrimSpace(r.Host) != "" {
		return requestOrigin(r)
	}
	return ""
}

func resolveSandboxFallbackOrigin(cfg *config.Config, studioBaseURL string) string {
	if cfg == nil {
		return studioBaseURL
	}
	if sb := strings.TrimRight(strings.TrimSpace(cfg.SandboxBaseURL), "/"); sb != "" {
		return sb
	}
	if studioBaseURL != "" && cfg.SandboxPort > 0 {
		if u, err := url.Parse(studioBaseURL); err == nil && u.Host != "" {
			hostOnly := stripHostPort(u.Host)
			if hostOnly == "localhost" || hostOnly == "127.0.0.1" {
				return fmt.Sprintf("%s://%s:%d", u.Scheme, hostOnly, cfg.SandboxPort)
			}
		}
	}
	return studioBaseURL
}

func buildExploreCatalog(records []*core.Record, studioBaseURL string, cfg *config.Config) ([]exploreToolItem, []categoryCount) {
	var (
		sandboxBaseURL string
		wildcardScheme string
		wildcardDomain string
		customDomains  map[string]string
	)
	if cfg != nil {
		sandboxBaseURL = cfg.SandboxBaseURL
		wildcardScheme = cfg.SandboxWildcardScheme
		wildcardDomain = cfg.SandboxWildcardDomain
		customDomains = cfg.CustomDomains
	}
	fallbackOrigin := resolveSandboxFallbackOrigin(cfg, studioBaseURL)

	items := make([]exploreToolItem, 0, len(records))
	catMap := make(map[string]int)

	for _, rec := range records {
		slug := rec.GetString("slug")
		name := strings.TrimSpace(rec.GetString("name"))
		if name == "" {
			name = slug
		}
		cat := strings.TrimSpace(rec.GetString("category"))
		desc := strings.TrimSpace(rec.GetString("description"))
		if desc == "" {
			if cat != "" {
				desc = fmt.Sprintf("%s（%s）— 打开即用的兔贝 ToolBay 在线微应用", name, cat)
			} else {
				desc = fmt.Sprintf("%s — 打开即用的兔贝 ToolBay 在线微应用", name)
			}
		}
		ownerName := strings.TrimSpace(rec.GetString("owner_name"))
		if ownerName == "" {
			ownerName = "兔贝官方"
		}
		canonical := BuildToolCanonicalURL(
			slug,
			"",
			studioBaseURL,
			sandboxBaseURL,
			wildcardScheme,
			wildcardDomain,
			customDomains,
			fallbackOrigin,
		)
		var updatedDay string
		if dt := rec.GetDateTime("updated"); !dt.IsZero() {
			updatedDay = dt.Time().UTC().Format("2006-01-02")
		}

		items = append(items, exploreToolItem{
			Slug:        slug,
			Name:        name,
			Description: desc,
			Category:    cat,
			OwnerName:   ownerName,
			Canonical:   canonical,
			Updated:     updatedDay,
		})
		if cat != "" {
			catMap[cat]++
		}
	}

	cats := make([]categoryCount, 0, len(catMap))
	for name, cnt := range catMap {
		cats = append(cats, categoryCount{Name: name, Count: cnt})
	}
	sort.Slice(cats, func(i, j int) bool {
		if cats[i].Count != cats[j].Count {
			return cats[i].Count > cats[j].Count
		}
		return cats[i].Name < cats[j].Name
	})
	return items, cats
}

func renderExploreHTML(baseURL, activeCategory string, items []exploreToolItem, cats []categoryCount, totalCount int) []byte {
	canonicalURL := baseURL + "/explore"
	pageTitle := "探索微应用目录 · 兔贝 ToolBay"
	pageDesc := "浏览兔贝 ToolBay 精选在线微应用与实用小工具，涵盖效率、创意、日常工具等分类，点击即可打开使用。"
	if activeCategory != "" {
		canonicalURL = baseURL + "/explore/" + url.PathEscape(activeCategory)
		pageTitle = fmt.Sprintf("%s微应用目录 · 兔贝 ToolBay", activeCategory)
		pageDesc = fmt.Sprintf("探索兔贝 ToolBay「%s」分类下的 %d 个精选在线微应用，点开即用。", activeCategory, len(items))
	}
	ogImageURL := baseURL + "/og-default.png"
	if baseURL == "" {
		ogImageURL = "/og-default.png"
	}

	listElements := make([]map[string]any, 0, len(items))
	for i, item := range items {
		listElements = append(listElements, map[string]any{
			"@type":    "ListItem",
			"position": i + 1,
			"name":     item.Name,
			"url":      item.Canonical,
		})
	}
	breadcrumbItems := []map[string]any{
		{"@type": "ListItem", "position": 1, "name": "首页", "item": baseURL + "/"},
		{"@type": "ListItem", "position": 2, "name": "微应用目录", "item": baseURL + "/explore"},
	}
	if activeCategory != "" {
		breadcrumbItems = append(breadcrumbItems, map[string]any{
			"@type":    "ListItem",
			"position": 3,
			"name":     activeCategory,
			"item":     canonicalURL,
		})
	}

	ldGraph := map[string]any{
		"@context": "https://schema.org",
		"@graph": []any{
			map[string]any{
				"@type":       "CollectionPage",
				"name":        pageTitle,
				"description": pageDesc,
				"url":         canonicalURL,
				"inLanguage":  "zh-CN",
			},
			map[string]any{
				"@type":           "BreadcrumbList",
				"itemListElement": breadcrumbItems,
			},
			map[string]any{
				"@type":           "ItemList",
				"name":            pageTitle,
				"numberOfItems":   len(listElements),
				"itemListElement": listElements,
			},
		},
	}
	ldScript := ""
	if rawLD, err := safeMarshalJSONLD(ldGraph); err == nil {
		ldScript = `<script type="application/ld+json">` + rawLD + `</script>`
	}

	var catPills strings.Builder
	allActive := ""
	if activeCategory == "" {
		allActive = " active"
	}
	catPills.WriteString(fmt.Sprintf(`<a class="pill%s" href="/explore">全部 (%d)</a>`, allActive, totalCount))
	for _, c := range cats {
		cls := ""
		if c.Name == activeCategory {
			cls = " active"
		}
		catPills.WriteString(fmt.Sprintf(
			`<a class="pill%s" href="/explore/%s">%s (%d)</a>`,
			cls,
			url.PathEscape(c.Name),
			stdhtml.EscapeString(c.Name),
			c.Count,
		))
	}

	var cards strings.Builder
	if len(items) == 0 {
		cards.WriteString(`<div class="empty">当前暂无公开微应用，前往 <a href="/">兔贝广场</a> 创建你的第一个小工具吧。</div>`)
	} else {
		for _, item := range items {
			catBadge := ""
			if item.Category != "" {
				catBadge = fmt.Sprintf(`<span class="cat-badge">%s</span>`, stdhtml.EscapeString(item.Category))
			}
			cards.WriteString(fmt.Sprintf(`<article class="card">
  <div class="card-top">
    %s
    <span class="owner">%s</span>
  </div>
  <h2><a href="%s" target="_blank" rel="noopener noreferrer">%s</a></h2>
  <p>%s</p>
  <div class="card-foot">
    <a class="open-btn" href="%s" target="_blank" rel="noopener noreferrer">打开使用 ↗</a>
  </div>
</article>`,
				catBadge,
				stdhtml.EscapeString(item.OwnerName),
				stdhtml.EscapeString(item.Canonical),
				stdhtml.EscapeString(item.Name),
				stdhtml.EscapeString(item.Description),
				stdhtml.EscapeString(item.Canonical),
			))
		}
	}

	heading := "探索兔贝微应用目录"
	if activeCategory != "" {
		heading = activeCategory + " · 微应用目录"
	}

	doc := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>%s</title>
  <meta name="description" content="%s">
  <link rel="canonical" href="%s">
  <link rel="icon" type="image/png" sizes="64x64" href="/favicon-64x64.png">
  <meta property="og:type" content="website">
  <meta property="og:site_name" content="兔贝 ToolBay">
  <meta property="og:title" content="%s">
  <meta property="og:description" content="%s">
  <meta property="og:url" content="%s">
  <meta property="og:image" content="%s">
  <meta property="og:image:width" content="1200">
  <meta property="og:image:height" content="630">
  <meta name="twitter:card" content="summary_large_image">
  <meta name="twitter:title" content="%s">
  <meta name="twitter:description" content="%s">
  <meta name="twitter:image" content="%s">
  %s
  <style>
    *, *::before, *::after { box-sizing: border-box; }
    body { margin: 0; min-height: 100vh; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif; font-size: 14px; line-height: 1.65; color: #171615; background-color: #FAF8F5; background-image: radial-gradient(#E4DFD5 1.1px, transparent 1.1px); background-size: 24px 24px; }
    a { color: inherit; text-decoration: none; }
    .topbar { position: sticky; top: 0; z-index: 20; background: rgba(250, 248, 245, 0.9); backdrop-filter: blur(12px); border-bottom: 1px solid #E8E4DC; }
    .topbar-inner { max-width: 1080px; margin: 0 auto; padding: 12px 20px; display: flex; align-items: center; justify-content: space-between; gap: 16px; }
    .brand { display: inline-flex; align-items: center; gap: 10px; font-weight: 800; font-size: 16px; }
    .brand img { width: 30px; height: 30px; border-radius: 8px; display: block; }
    .nav-cta { display: inline-flex; align-items: center; padding: 7px 16px; border-radius: 999px; background: #171615; color: #FFFFFF; font-size: 13px; font-weight: 700; }
    .nav-cta:hover { background: #2347E5; }
    .container { max-width: 1080px; margin: 0 auto; padding: 36px 20px 64px; }
    .crumb { display: flex; align-items: center; gap: 8px; font-size: 13px; color: #7A766E; margin-bottom: 14px; }
    .crumb a:hover { color: #2347E5; }
    h1 { margin: 0 0 10px; font-size: clamp(1.65rem, 3vw, 2.25rem); font-weight: 800; letter-spacing: -0.02em; }
    .lead { margin: 0 0 24px; font-size: 15px; color: #54514B; max-width: 680px; }
    .pills { display: flex; flex-wrap: wrap; gap: 10px; margin-bottom: 28px; }
    .pill { display: inline-flex; align-items: center; padding: 6px 14px; border-radius: 999px; background: #FFFFFF; border: 1px solid #E8E4DC; font-size: 13px; font-weight: 600; color: #54514B; transition: all .15s ease; }
    .pill:hover { border-color: #2347E5; color: #2347E5; }
    .pill.active { background: #2347E5; border-color: #2347E5; color: #FFFFFF; }
    .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(290px, 1fr)); gap: 18px; }
    .card { background: #FFFFFF; border: 1px solid #E8E4DC; border-radius: 18px; padding: 22px; display: flex; flex-direction: column; gap: 12px; box-shadow: 0 2px 10px rgba(23,22,21,.03); transition: transform .16s ease, box-shadow .16s ease; }
    .card:hover { transform: translateY(-2px); box-shadow: 0 8px 24px rgba(23,22,21,.07); }
    .card-top { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
    .cat-badge { display: inline-flex; padding: 3px 10px; border-radius: 999px; background: #EEF2FF; color: #2347E5; font-size: 12px; font-weight: 700; }
    .owner { font-size: 12.5px; color: #7A766E; }
    .card h2 { margin: 0; font-size: 17px; font-weight: 800; line-height: 1.35; }
    .card h2 a:hover { color: #2347E5; }
    .card p { margin: 0; font-size: 13.5px; color: #54514B; flex: 1; }
    .card-foot { padding-top: 6px; }
    .open-btn { display: inline-flex; align-items: center; padding: 7px 14px; border-radius: 999px; background: #F5F2EC; border: 1px solid #E8E4DC; font-size: 13px; font-weight: 700; color: #171615; }
    .open-btn:hover { background: #171615; border-color: #171615; color: #FFFFFF; }
    .empty { background: #FFFFFF; border: 1px solid #E8E4DC; border-radius: 16px; padding: 28px; color: #54514B; }
    .empty a { color: #2347E5; font-weight: 700; }
  </style>
</head>
<body>
  <header class="topbar">
    <div class="topbar-inner">
      <a class="brand" href="/">
        <img src="/brand-logo.png" alt="兔贝 ToolBay" width="30" height="30">
        <span>兔贝 ToolBay</span>
      </a>
      <a class="nav-cta" href="/">进入创意工坊 →</a>
    </div>
  </header>
  <main class="container">
    <nav class="crumb" aria-label="面包屑导航">
      <a href="/">首页</a>
      <span>/</span>
      <a href="/explore">微应用目录</a>
    </nav>
    <h1>%s</h1>
    <p class="lead">%s</p>
    <div class="pills">%s</div>
    <section class="grid" aria-label="微应用列表">
      %s
    </section>
  </main>
</body>
</html>`,
		stdhtml.EscapeString(pageTitle),
		stdhtml.EscapeString(pageDesc),
		stdhtml.EscapeString(canonicalURL),
		stdhtml.EscapeString(pageTitle),
		stdhtml.EscapeString(pageDesc),
		stdhtml.EscapeString(canonicalURL),
		stdhtml.EscapeString(ogImageURL),
		stdhtml.EscapeString(pageTitle),
		stdhtml.EscapeString(pageDesc),
		stdhtml.EscapeString(ogImageURL),
		ldScript,
		stdhtml.EscapeString(heading),
		stdhtml.EscapeString(pageDesc),
		catPills.String(),
		cards.String(),
	)
	return []byte(doc)
}

func renderExploreNotFoundHTML(baseURL, category string) []byte {
	escCat := stdhtml.EscapeString(category)
	homeHref := "/"
	exploreHref := "/explore"
	if baseURL != "" {
		homeHref = baseURL + "/"
		exploreHref = baseURL + "/explore"
	}
	return []byte(fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="robots" content="noindex, nofollow">
  <title>未找到分类「%s」· 兔贝 ToolBay</title>
  <style>
    body { margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 24px; background: #FAF8F5; color: #171615; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif; font-size: 14px; }
    .card { max-width: 440px; width: 100%%; background: #FFFFFF; border: 1px solid #E8E4DC; border-radius: 18px; padding: 28px; text-align: center; }
    h1 { margin: 0 0 10px; font-size: 20px; }
    p { margin: 0 0 20px; color: #54514B; }
    .links { display: flex; gap: 12px; justify-content: center; flex-wrap: wrap; }
    a { padding: 8px 16px; border-radius: 999px; border: 1px solid #E8E4DC; text-decoration: none; color: #171615; font-weight: 700; }
    a.primary { background: #2347E5; border-color: #2347E5; color: #FFFFFF; }
  </style>
</head>
<body>
  <div class="card">
    <h1>未找到「%s」分类</h1>
    <p>该分类下暂无公开可访问的微应用。</p>
    <div class="links">
      <a class="primary" href="%s">浏览全部目录</a>
      <a href="%s">返回首页</a>
    </div>
  </div>
</body>
</html>`, escCat, escCat, stdhtml.EscapeString(exploreHref), stdhtml.EscapeString(homeHref)))
}
