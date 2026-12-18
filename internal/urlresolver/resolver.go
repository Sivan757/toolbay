package urlresolver

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/Sivan757/toolbay/internal/config"
)

// Options configures immutable canonical URL resolution for ToolBay micro-apps.
type Options struct {
	StudioURL      string
	SandboxBaseURL string
	WildcardScheme string
	WildcardDomain string
	CustomDomains  map[string]string
	FallbackOrigin string
}

// Resolver deterministically computes canonical and version-pinned URLs for tools.
// Safe for concurrent use across goroutines without locks.
type Resolver struct {
	configured     bool
	studioURL      string
	sandboxBaseURL string
	wildcardScheme string
	wildcardDomain string
	fallbackOrigin string
	slugToHost     map[string]string
}

// New constructs an immutable Resolver with pre-sorted custom-domain mappings.
func New(opts Options) Resolver {
	r := Resolver{
		configured:     true,
		studioURL:      strings.TrimRight(strings.TrimSpace(opts.StudioURL), "/"),
		sandboxBaseURL: strings.TrimRight(strings.TrimSpace(opts.SandboxBaseURL), "/"),
		wildcardScheme: strings.TrimSpace(opts.WildcardScheme),
		fallbackOrigin: strings.TrimRight(strings.TrimSpace(opts.FallbackOrigin), "/"),
	}

	if strings.TrimSpace(opts.WildcardDomain) != "" {
		parsedScheme, parsedDomain := config.ParseWildcardDomain(opts.WildcardDomain)
		r.wildcardDomain = parsedDomain
		if r.wildcardScheme == "" {
			if strings.Contains(strings.ToLower(opts.WildcardDomain), "://") && parsedScheme != "" {
				r.wildcardScheme = parsedScheme
			}
		}
	}

	if len(opts.CustomDomains) > 0 {
		grouped := make(map[string][]string)
		for rawHost, mappedSlug := range opts.CustomDomains {
			normSlug := strings.ToLower(strings.TrimSpace(mappedSlug))
			host := NormalizeHost(rawHost)
			if normSlug != "" && host != "" {
				grouped[normSlug] = append(grouped[normSlug], host)
			}
		}
		if len(grouped) > 0 {
			r.slugToHost = make(map[string]string, len(grouped))
			for slug, hosts := range grouped {
				sort.Strings(hosts)
				r.slugToHost[slug] = hosts[0]
			}
		}
	}

	return r
}

// NewFromConfig builds an immutable Resolver from runtime Config and an optional fallback origin.
func NewFromConfig(cfg *config.Config, fallbackOrigin string) Resolver {
	if cfg == nil {
		return New(Options{FallbackOrigin: fallbackOrigin})
	}
	fb := strings.TrimSpace(fallbackOrigin)
	if fb == "" && cfg.SandboxPort > 0 {
		fb = fmt.Sprintf("http://127.0.0.1:%d", cfg.SandboxPort)
	}
	return New(Options{
		StudioURL:      cfg.StudioURL,
		SandboxBaseURL: cfg.SandboxBaseURL,
		WildcardScheme: cfg.SandboxWildcardScheme,
		WildcardDomain: cfg.SandboxWildcardDomain,
		CustomDomains:  cfg.CustomDomains,
		FallbackOrigin: fb,
	})
}

// IsConfigured reports whether the Resolver was initialized via New or NewFromConfig.
func (r Resolver) IsConfigured() bool {
	return r.configured
}

// WithFallbackOrigin returns a shallow copy with an updated fallback origin (e.g. per-request selfOrigin).
func (r Resolver) WithFallbackOrigin(fallbackOrigin string) Resolver {
	r.configured = true
	r.fallbackOrigin = strings.TrimRight(strings.TrimSpace(fallbackOrigin), "/")
	return r
}

// WithStudioURL returns a shallow copy with an updated Studio URL (e.g. inferred from request host).
func (r Resolver) WithStudioURL(studioURL string) Resolver {
	r.configured = true
	r.studioURL = strings.TrimRight(strings.TrimSpace(studioURL), "/")
	return r
}

// ToolURL returns the root canonical URL for a tool (always ending with "/").
func (r Resolver) ToolURL(slug string) string {
	return r.Resolve(slug, "")
}

// VersionURL returns the canonical URL pinned to a specific immutable version (or root URL when version <= 0).
func (r Resolver) VersionURL(slug string, version int) string {
	if version <= 0 {
		return r.ToolURL(slug)
	}
	return r.Resolve(slug, "v/"+strconv.Itoa(version)+"/")
}

// Resolve computes the deterministic canonical URL for a tool and optional subpath.
// Priority: (1) customDomains (lexicographically smallest host), (2) wildcardDomain,
// (3) sandboxBaseURL/t/<slug>, (4) fallbackOrigin/t/<slug>.
func (r Resolver) Resolve(slug, subpath string) string {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	if normSlug == "" {
		return ""
	}

	base := r.resolveToolBase(normSlug)
	cleanSub := NormalizeSubpath(subpath)
	if cleanSub == "" {
		return base + "/"
	}
	return base + "/" + cleanSub
}

func (r Resolver) resolveToolBase(normSlug string) string {
	// 1. Custom domain mapping (pre-sorted lexicographically smallest host)
	if len(r.slugToHost) > 0 {
		if host, ok := r.slugToHost[normSlug]; ok && host != "" {
			scheme := ResolveScheme(host, r.wildcardScheme, r.studioURL)
			return scheme + "://" + host
		}
	}

	// 2. Wildcard subdomain
	if r.wildcardDomain != "" {
		scheme := r.wildcardScheme
		if scheme == "" {
			scheme = ResolveScheme(r.wildcardDomain, "", r.studioURL)
		}
		return fmt.Sprintf("%s://%s.%s", scheme, normSlug, r.wildcardDomain)
	}

	// 3. Explicit sandbox base URL
	if r.sandboxBaseURL != "" {
		return r.sandboxBaseURL + "/t/" + normSlug
	}

	// 4. Fallback origin
	if r.fallbackOrigin != "" {
		return r.fallbackOrigin + "/t/" + normSlug
	}
	return "/t/" + normSlug
}

// NormalizeHost strips scheme, trailing slashes, and port from a custom domain entry.
func NormalizeHost(raw string) string {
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

// ResolveScheme selects http vs https for a custom or wildcard host.
func ResolveScheme(host, wildcardScheme, studioURL string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if strings.HasPrefix(h, "localhost") || strings.HasPrefix(h, "127.0.0.1") || strings.HasSuffix(h, ".local") {
		return "http"
	}
	if strings.EqualFold(strings.TrimSpace(wildcardScheme), "http") {
		return "http"
	}
	if strings.EqualFold(strings.TrimSpace(wildcardScheme), "https") {
		return "https"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(studioURL)), "http://") && strings.TrimSpace(wildcardScheme) == "" {
		return "http"
	}
	return "https"
}

// NormalizeSubpath canonicalizes index.html / index.htm suffixes and leading slashes.
func NormalizeSubpath(subpath string) string {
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
