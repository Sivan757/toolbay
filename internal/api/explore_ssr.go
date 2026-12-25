package api

import (
	"fmt"
	stdhtml "html"
	"net/url"
	"sort"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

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

func buildExploreCatalog(records []*core.Record, studioBaseURL string, cfg *config.Config) ([]exploreToolItem, []categoryCount) {
	fallbackOrigin := resolveSandboxFallbackOrigin(cfg, studioBaseURL)
	resolver := NewURLResolverFromConfig(cfg, fallbackOrigin).WithStudioURL(studioBaseURL)

	items := make([]exploreToolItem, 0, len(records))
	catMap := make(map[string]int)

	for _, rec := range records {
		slug := rec.GetString("slug")
		name := strings.TrimSpace(rec.GetString("name"))
		if name == "" {
			name = slug
		}
		cat := service.NormalizeCategory(rec.GetString("category"))
		bucket := service.CategoryFilterBucket(cat)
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
		canonical := resolver.ToolURL(slug)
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
		if bucket != "" {
			catMap[bucket]++
		}
	}

	cats := make([]categoryCount, 0, len(catMap))
	for name, cnt := range catMap {
		cats = append(cats, categoryCount{Name: name, Count: cnt})
	}
	sort.Slice(cats, func(i, j int) bool {
		oi, oj := service.CategoryOrderIndex(cats[i].Name), service.CategoryOrderIndex(cats[j].Name)
		if oi != oj {
			return oi < oj
		}
		if cats[i].Count != cats[j].Count {
			return cats[i].Count > cats[j].Count
		}
		return cats[i].Name < cats[j].Name
	})
	return items, cats
}

// buildExploreCatalogFromDTOs derives the indexable explore catalog directly from public ToolDTOs
// so Studio SSR does not issue a duplicate tb_tools query.
func buildExploreCatalogFromDTOs(tools []service.ToolDTO, studioBaseURL string, cfg *config.Config) ([]exploreToolItem, []categoryCount) {
	fallbackOrigin := resolveSandboxFallbackOrigin(cfg, studioBaseURL)
	resolver := NewURLResolverFromConfig(cfg, fallbackOrigin).WithStudioURL(studioBaseURL)

	items := make([]exploreToolItem, 0, len(tools))
	catMap := make(map[string]int)

	for _, tool := range tools {
		if tool.Visibility != "public" || tool.HasPasscode || tool.LifecycleStatus != service.LifecycleActive || !tool.AllowIndex {
			continue
		}
		slug := tool.Slug
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			name = slug
		}
		cat := service.NormalizeCategory(tool.Category)
		bucket := service.CategoryFilterBucket(cat)
		desc := strings.TrimSpace(tool.Description)
		if desc == "" {
			if cat != "" {
				desc = fmt.Sprintf("%s（%s）— 打开即用的兔贝 ToolBay 在线微应用", name, cat)
			} else {
				desc = fmt.Sprintf("%s — 打开即用的兔贝 ToolBay 在线微应用", name)
			}
		}
		ownerName := strings.TrimSpace(tool.OwnerName)
		if ownerName == "" {
			ownerName = "兔贝官方"
		}
		canonical := resolver.ToolURL(slug)
		var updatedDay string
		if len(tool.Updated) >= 10 {
			updatedDay = tool.Updated[:10]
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
		if bucket != "" {
			catMap[bucket]++
		}
	}

	cats := make([]categoryCount, 0, len(catMap))
	for name, cnt := range catMap {
		cats = append(cats, categoryCount{Name: name, Count: cnt})
	}
	sort.Slice(cats, func(i, j int) bool {
		oi, oj := service.CategoryOrderIndex(cats[i].Name), service.CategoryOrderIndex(cats[j].Name)
		if oi != oj {
			return oi < oj
		}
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
