package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/urlresolver"
)

// URLResolver aliases urlresolver.Resolver for HTTP/SEO callers within internal/api.
type URLResolver = urlresolver.Resolver

// URLResolverOptions aliases urlresolver.Options.
type URLResolverOptions = urlresolver.Options

// NewURLResolver constructs an immutable URLResolver from explicit options.
func NewURLResolver(opts URLResolverOptions) URLResolver {
	return urlresolver.New(opts)
}

// NewURLResolverFromConfig constructs an immutable URLResolver from Config and fallbackOrigin.
func NewURLResolverFromConfig(cfg *config.Config, fallbackOrigin string) URLResolver {
	return urlresolver.NewFromConfig(cfg, fallbackOrigin)
}

// BuildToolCanonicalURL preserves compatibility for direct positional callers while delegating to URLResolver.
func BuildToolCanonicalURL(
	slug, subpath, studioURL, sandboxBaseURL, wildcardScheme, wildcardDomain string,
	customDomains map[string]string,
	fallbackOrigin string,
) string {
	return urlresolver.New(urlresolver.Options{
		StudioURL:      studioURL,
		SandboxBaseURL: sandboxBaseURL,
		WildcardScheme: wildcardScheme,
		WildcardDomain: wildcardDomain,
		CustomDomains:  customDomains,
		FallbackOrigin: fallbackOrigin,
	}).Resolve(slug, subpath)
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
