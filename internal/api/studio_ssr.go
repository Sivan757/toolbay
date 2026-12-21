package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

var studioRootDivRe = regexp.MustCompile(`(?i)<div\s+id\s*=\s*["']root["']\s*>\s*</div>`)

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
	if !ogTypeRe.Match(headScope) {
		headInject.WriteString(`<meta property="og:type" content="website">`)
	}
	if !ogSiteNameRe.Match(headScope) {
		headInject.WriteString(`<meta property="og:site_name" content="兔贝 ToolBay">`)
	}
	if !ogTitleRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta property="og:title" content="%s">`, stdhtml.EscapeString(studioTitle)))
	}
	if !ogDescRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta property="og:description" content="%s">`, stdhtml.EscapeString(studioDesc)))
	}
	if !ogURLRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta property="og:url" content="%s">`, stdhtml.EscapeString(homeURL)))
	}
	if !ogImageRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta property="og:image" content="%s">`, stdhtml.EscapeString(ogImageURL)))
	}
	if !ogImageWRe.Match(headScope) {
		headInject.WriteString(`<meta property="og:image:width" content="1200">`)
	}
	if !ogImageHRe.Match(headScope) {
		headInject.WriteString(`<meta property="og:image:height" content="630">`)
	}
	if !twitterCardRe.Match(headScope) {
		headInject.WriteString(`<meta name="twitter:card" content="summary_large_image">`)
	}
	if !twitterTitleRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta name="twitter:title" content="%s">`, stdhtml.EscapeString(studioTitle)))
	}
	if !twitterDescRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta name="twitter:description" content="%s">`, stdhtml.EscapeString(studioDesc)))
	}
	if !twitterImageRe.Match(headScope) {
		headInject.WriteString(fmt.Sprintf(`<meta name="twitter:image" content="%s">`, stdhtml.EscapeString(ogImageURL)))
	}

	preloadedThumbs := 0
	for _, tool := range publicTools {
		if preloadedThumbs >= 3 {
			break
		}
		if tool.HasPasscode || tool.Visibility == "private" {
			continue
		}
		tag := tool.ThumbnailTag
		if tag == "" {
			tag = tool.OGImageTag
		}
		if tag == "" || tool.Slug == "" {
			continue
		}
		thumbHref := fmt.Sprintf("/api/toolbay/public/tools/%s/thumbnail?h=%s", url.PathEscape(tool.Slug), url.QueryEscape(tag))
		if preloadedThumbs == 0 {
			headInject.WriteString(fmt.Sprintf(`<link rel="preload" as="image" href="%s" fetchpriority="high">`, stdhtml.EscapeString(thumbHref)))
		} else {
			headInject.WriteString(fmt.Sprintf(`<link rel="preload" as="image" href="%s">`, stdhtml.EscapeString(thumbHref)))
		}
		preloadedThumbs++
	}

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
