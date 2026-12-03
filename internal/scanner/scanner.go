package scanner

import (
	"regexp"
	"sort"
	"strings"
)

var (
	// Matches http(s)://... and protocol-relative //cdn... inside quotes/parens/whitespace.
	absURLRegex = regexp.MustCompile(`https?://[^\s"'<>` + "`" + `\)]+`)
	protoRelReg = regexp.MustCompile(`(?:src|href)\s*=\s*["'](//[^"'\s<>]+)["']`)
)

// ScanExternalURLs scans text assets for external HTTP(S) or protocol-relative references.
// Standard XML namespace URIs (e.g. w3.org/2000/svg) are excluded to avoid noisy false positives.
func ScanExternalURLs(files map[string][]byte) []string {
	seen := make(map[string]struct{})
	for _, data := range files {
		text := string(data)
		for _, m := range absURLRegex.FindAllString(text, -1) {
			u := trimTrailingPunct(m)
			if isIgnoredNamespaceURL(u) {
				continue
			}
			seen[u] = struct{}{}
		}
		for _, sub := range protoRelReg.FindAllStringSubmatch(text, -1) {
			if len(sub) > 1 {
				seen[sub[1]] = struct{}{}
			}
		}
	}
	if len(seen) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(seen))
	for u := range seen {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

// BuildCSP returns a Content-Security-Policy header enforcing intranet data-exfiltration protection.
func BuildCSP(strictCSP, allowExternalCDN bool) string {
	return BuildCSPForOrigin(strictCSP, allowExternalCDN, "")
}

// BuildCSPForOrigin returns a CSP header allowing the sandbox host origin (needed when
// rendered inside a strict opaque-origin sandboxed iframe) while blocking external connect-src.
func BuildCSPForOrigin(strictCSP, allowExternalCDN bool, selfOrigin string) string {
	if !strictCSP {
		return "default-src * data: blob: 'unsafe-inline' 'unsafe-eval'; frame-ancestors *;"
	}
	selfSources := "'self'"
	if selfOrigin != "" {
		selfSources = "'self' " + selfOrigin
	}
	if allowExternalCDN {
		return "default-src " + selfSources + " data: blob: 'unsafe-inline' 'unsafe-eval'; " +
			"script-src " + selfSources + " https: 'unsafe-inline' 'unsafe-eval'; " +
			"style-src " + selfSources + " https: 'unsafe-inline'; " +
			"img-src " + selfSources + " https: data: blob:; " +
			"font-src " + selfSources + " https: data:; " +
			"connect-src " + selfSources + "; " +
			"frame-ancestors *;"
	}
	return "default-src " + selfSources + " data: blob: 'unsafe-inline' 'unsafe-eval'; " +
		"connect-src " + selfSources + "; " +
		"img-src " + selfSources + " data: blob:; " +
		"font-src " + selfSources + " data:; " +
		"frame-ancestors *;"
}

func trimTrailingPunct(u string) string {
	return strings.TrimRight(u, `.,;:')]}">`)
}

func isIgnoredNamespaceURL(u string) bool {
	lower := strings.ToLower(u)
	return strings.HasPrefix(lower, "http://www.w3.org/") ||
		strings.HasPrefix(lower, "https://www.w3.org/") ||
		strings.HasPrefix(lower, "http://schemas.") ||
		strings.HasPrefix(lower, "https://schemas.")
}
