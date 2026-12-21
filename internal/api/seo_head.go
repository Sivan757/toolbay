package api

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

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
		b.WriteString("Disallow: /apps/\n")
		b.WriteString("Disallow: /mcp-guide\n")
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
		displayCategory := activeCategory
		if activeCategory != "" {
			normFilter := service.NormalizeCategory(activeCategory)
			filtered = make([]exploreToolItem, 0)
			for _, item := range items {
				bucket := service.CategoryFilterBucket(item.Category)
				if item.Category == activeCategory ||
					bucket == activeCategory ||
					(normFilter != "" && (item.Category == normFilter || bucket == normFilter)) {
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
			if normFilter != "" && service.IsCanonicalCategory(normFilter) {
				displayCategory = normFilter
			}
		}

		e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		e.Response.Header().Set("Cache-Control", "public, max-age=120")
		_, wErr := e.Response.Write(renderExploreHTML(baseURL, displayCategory, filtered, cats, len(items)))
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
