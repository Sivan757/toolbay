package scanner

import (
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

// SecurityWarning describes a potentially risky pattern detected in an uploaded bundle.
type SecurityWarning struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	File     string `json:"file,omitempty"`
}

var (
	// Matches http(s)://... and protocol-relative //cdn... inside quotes/parens/whitespace.
	absURLRegex = regexp.MustCompile(`https?://[^\s"'<>` + "`" + `\)]+`)
	protoRelReg = regexp.MustCompile(`(?:src|href)\s*=\s*["'](//[^"'\s<>]+)["']`)

	passwordInputRe      = regexp.MustCompile(`(?i)(?:<input\b[^>]*\btype\s*=\s*["']?password\b|(?:\.type\s*=|setAttribute\s*\(\s*["']type["']\s*,)\s*["']password["'])`)
	externalFormActionRe = regexp.MustCompile(`(?i)<form\b[^>]*\baction\s*=\s*["']?\s*(?:https?:|//)`)
	cookieAccessRe       = regexp.MustCompile(`\bdocument\.cookie\b`)
	topNavDirectRe       = regexp.MustCompile(`\b(?:top\.location|parent\.location)\b`)
	windowTopRe          = regexp.MustCompile(`\bwindow\.top\b`)
	safeFrameCompareRe   = regexp.MustCompile(`\b(?:window\.top\s*(?:===?|!==?)\s*(?:window\.)?self|(?:window\.)?self\s*(?:===?|!==?)\s*window\.top)\b`)
	dynamicEvalRe        = regexp.MustCompile(`\b(?:eval\s*\(|new\s+Function\s*\()`)
)

// hasTopNavigation reports whether data references top/parent navigation or window.top
// beyond harmless frame-context equality checks (e.g. window.top === window.self).
func hasTopNavigation(data []byte) bool {
	if topNavDirectRe.Match(data) {
		return true
	}
	if !windowTopRe.Match(data) {
		return false
	}
	locs := safeFrameCompareRe.FindAllIndex(data, -1)
	if len(locs) == 0 {
		return true
	}
	cleaned := append([]byte(nil), data...)
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		// Do not strip chained property accesses like foo.window.top === self or window.self === window.top.location.
		if (start > 0 && data[start-1] == '.') || (end < len(data) && data[end] == '.') {
			continue
		}
		for i := start; i < end; i++ {
			cleaned[i] = ' '
		}
	}
	return windowTopRe.Match(cleaned)
}

// ScanSecurityWarnings scans bundle text files for risky patterns such as credential forms or top navigation.
func ScanSecurityWarnings(files map[string][]byte) []SecurityWarning {
	type dedupeKey struct {
		code string
		file string
	}
	seen := make(map[dedupeKey]struct{})
	out := []SecurityWarning{}

	rules := []struct {
		code     string
		severity string
		message  string
		match    func([]byte) bool
	}{
		{
			code:     "password_input",
			severity: "high",
			message:  "检测到密码输入框，请勿收集用户账号密码等敏感凭据",
			match:    passwordInputRe.Match,
		},
		{
			code:     "external_form_action",
			severity: "high",
			message:  "检测到指向外部域名的表单提交地址（form action），运行时将被 CSP 拦截",
			match:    externalFormActionRe.Match,
		},
		{
			code:     "cookie_access",
			severity: "medium",
			message:  "检测到读取或写入 document.cookie 的代码",
			match:    cookieAccessRe.Match,
		},
		{
			code:     "top_navigation",
			severity: "medium",
			message:  "检测到尝试访问或跳转顶层窗口（top/parent）的代码",
			match:    hasTopNavigation,
		},
		{
			code:     "dynamic_eval",
			severity: "medium",
			message:  "检测到动态代码执行（eval / new Function），建议改用静态逻辑",
			match:    dynamicEvalRe.Match,
		},
	}

	for name, data := range files {
		if !isScannableExt(name) {
			continue
		}
		for _, rule := range rules {
			if rule.match(data) {
				k := dedupeKey{code: rule.code, file: name}
				if _, ok := seen[k]; ok {
					continue
				}
				seen[k] = struct{}{}
				out = append(out, SecurityWarning{
					Code:     rule.code,
					Severity: rule.severity,
					Message:  rule.message,
					File:     name,
				})
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		return out[i].File < out[j].File
	})
	return out
}

func isScannableExt(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm", ".js", ".mjs", ".css", ".svg":
		return true
	default:
		return false
	}
}

func severityRank(sev string) int {
	if sev == "high" {
		return 0
	}
	return 1
}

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
	return BuildCSPForOrigins(strictCSP, allowExternalCDN, selfOrigin, "")
}

func normalizeCSPOrigin(raw string) string {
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
	return strings.ToLower(u.Scheme) + "://" + u.Host
}

// BuildCSPForOrigins returns a CSP header allowing the sandbox host origin and, when
// studioOrigin is provided, explicitly allowing ToolBay One Tap login iframes via frame-src.
func BuildCSPForOrigins(strictCSP, allowExternalCDN bool, selfOrigin, studioOrigin string) string {
	if !strictCSP {
		return "default-src * data: blob: 'unsafe-inline' 'unsafe-eval'; frame-ancestors *;"
	}
	selfSources := "'self'"
	if selfOrigin != "" {
		selfSources = "'self' " + selfOrigin
	}
	frameSrcDirective := ""
	if normStudio := normalizeCSPOrigin(studioOrigin); normStudio != "" {
		frameSrcDirective = "frame-src " + selfSources + " " + normStudio + "; "
	}
	if allowExternalCDN {
		return "default-src " + selfSources + " data: blob: 'unsafe-inline' 'unsafe-eval'; " +
			"script-src " + selfSources + " https: 'unsafe-inline' 'unsafe-eval'; " +
			"style-src " + selfSources + " https: 'unsafe-inline'; " +
			"img-src " + selfSources + " https: data: blob:; " +
			"font-src " + selfSources + " https: data:; " +
			"connect-src " + selfSources + "; " +
			frameSrcDirective +
			"worker-src " + selfSources + " blob:; " +
			"manifest-src " + selfSources + "; " +
			"form-action " + selfSources + "; " +
			"base-uri 'none'; " +
			"object-src 'none'; " +
			"frame-ancestors *;"
	}
	return "default-src " + selfSources + " data: blob: 'unsafe-inline' 'unsafe-eval'; " +
		"connect-src " + selfSources + "; " +
		frameSrcDirective +
		"worker-src " + selfSources + " blob:; " +
		"manifest-src " + selfSources + "; " +
		"img-src " + selfSources + " data: blob:; " +
		"font-src " + selfSources + " data:; " +
		"form-action " + selfSources + "; " +
		"base-uri 'none'; " +
		"object-src 'none'; " +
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
