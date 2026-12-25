package functions

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	validHTTPMethods = map[string]struct{}{
		"GET":    {},
		"POST":   {},
		"PUT":    {},
		"PATCH":  {},
		"DELETE": {},
	}
	routeSegmentRe = regexp.MustCompile(`^[a-zA-Z0-9._~:-]+$`)
)

// NormalizeRoute validates and canonicalizes a function route pattern (e.g. "/chat" or "/hook/*").
func NormalizeRoute(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: route is required", ErrValidation)
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	if len(trimmed) > 128 {
		return "", fmt.Errorf("%w: route cannot exceed 128 characters", ErrValidation)
	}
	if strings.ContainsAny(trimmed, "?#\\ \t\r\n") {
		return "", fmt.Errorf("%w: route %q contains invalid characters", ErrValidation, raw)
	}
	cleaned := path.Clean(trimmed)
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	if cleaned == "/" {
		return "/", nil
	}
	if cleaned == "/*" {
		return "/*", nil
	}
	segs := strings.Split(strings.TrimPrefix(cleaned, "/"), "/")
	for i, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: invalid route segment in %q", ErrValidation, raw)
		}
		if seg == "*" {
			if i != len(segs)-1 {
				return "", fmt.Errorf("%w: wildcard '*' is only allowed as the final route segment", ErrValidation)
			}
			continue
		}
		if strings.Contains(seg, "*") {
			return "", fmt.Errorf("%w: partial wildcard segment %q is not supported; use '/*'", ErrValidation, seg)
		}
		if !routeSegmentRe.MatchString(seg) {
			return "", fmt.Errorf("%w: route segment %q contains unsupported characters", ErrValidation, seg)
		}
	}
	return "/" + strings.Join(segs, "/"), nil
}

// NormalizeMethods validates and deduplicates HTTP methods for a function.
func NormalizeMethods(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{"POST"}, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, m := range raw {
		up := strings.ToUpper(strings.TrimSpace(m))
		if up == "" {
			continue
		}
		if _, ok := validHTTPMethods[up]; !ok {
			return nil, fmt.Errorf("%w: unsupported HTTP method %q (allowed: GET, POST, PUT, PATCH, DELETE)", ErrValidation, m)
		}
		if _, dup := seen[up]; dup {
			continue
		}
		seen[up] = struct{}{}
		out = append(out, up)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: at least one HTTP method is required", ErrValidation)
	}
	sort.Strings(out)
	return out, nil
}

// NormalizeAuthMode validates and defaults function auth_mode.
func NormalizeAuthMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return AuthModeVisitor, nil
	}
	switch mode {
	case AuthModePublic, AuthModeVisitor, AuthModeWorkspace, AuthModeToken:
		return mode, nil
	default:
		return "", fmt.Errorf("%w: invalid auth_mode %q (must be public, visitor, workspace, or token)", ErrValidation, raw)
	}
}

// MatchRoute checks whether pattern matches reqPath (normalized with leading slash).
// Exact matches return (true, true, nil); prefix wildcard matches return (true, false, {"*": tail}).
func MatchRoute(pattern, reqPath string) (matched bool, exact bool, params map[string]string) {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return false, false, nil
	}
	rp := strings.TrimSpace(reqPath)
	if rp == "" {
		rp = "/"
	}
	if !strings.HasPrefix(rp, "/") {
		rp = "/" + rp
	}
	if len(rp) > 1 {
		rp = strings.TrimRight(rp, "/")
	}
	if p == rp {
		return true, true, map[string]string{}
	}
	if p == "/*" {
		tail := strings.TrimPrefix(rp, "/")
		return true, false, map[string]string{"*": tail}
	}
	if strings.HasSuffix(p, "/*") {
		prefix := strings.TrimSuffix(p, "/*")
		if rp == prefix {
			return true, false, map[string]string{"*": ""}
		}
		if strings.HasPrefix(rp, prefix+"/") {
			tail := strings.TrimPrefix(rp, prefix+"/")
			return true, false, map[string]string{"*": tail}
		}
	}
	return false, false, nil
}

func methodAllowed(methods []string, method string) bool {
	up := strings.ToUpper(strings.TrimSpace(method))
	for _, m := range methods {
		if strings.EqualFold(m, up) {
			return true
		}
	}
	return false
}
