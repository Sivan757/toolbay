package api

import (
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
