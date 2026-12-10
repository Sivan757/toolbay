package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	defaultGitHubBaseURL = "https://api.github.com"
	defaultProxyCacheTTL = 10 * time.Minute
	notFoundProxyTTL     = 1 * time.Minute
	maxProxyBodyBytes    = 512 * 1024
	maxProxyCacheEntries = 500
)

var (
	ghOwnerRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$`)
	ghRepoRegex  = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,100}$`)

	errProxyInvalidInput = errors.New("invalid proxy request")
	errProxySSRFBlocked  = errors.New("proxy blocked private or non-routable target IP")
)

type proxyCacheEntry struct {
	status      int
	body        []byte
	contentType string
	expiresAt   time.Time
}

// SafeGitHubProxy fetches read-only public GitHub repository metadata with SSRF protection and caching.
type SafeGitHubProxy struct {
	baseURL    string
	token      string
	cacheTTL   time.Duration
	httpClient *http.Client

	mu    sync.Mutex
	cache map[string]proxyCacheEntry
	order []string
}

// NewSafeGitHubProxy constructs a SafeGitHubProxy targeting api.github.com with SSRF-protected transport.
func NewSafeGitHubProxy(token string) *SafeGitHubProxy {
	return NewSafeGitHubProxyWithOptions(defaultGitHubBaseURL, token, defaultProxyCacheTTL, nil)
}

// NewSafeGitHubProxyWithOptions constructs a SafeGitHubProxy with customizable baseURL, TTL, and HTTP client (useful for testing).
func NewSafeGitHubProxyWithOptions(baseURL, token string, cacheTTL time.Duration, client *http.Client) *SafeGitHubProxy {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultGitHubBaseURL
	}
	if cacheTTL <= 0 {
		cacheTTL = defaultProxyCacheTTL
	}
	if client == nil {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		transport := &http.Transport{
			Proxy:                 nil,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          20,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   5 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
		if base == defaultGitHubBaseURL {
			transport.DialContext = ssrfSafeDialContext(dialer)
		} else {
			transport.DialContext = dialer.DialContext
		}
		client = &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &SafeGitHubProxy{
		baseURL:    base,
		token:      strings.TrimSpace(token),
		cacheTTL:   cacheTTL,
		httpClient: client,
		cache:      make(map[string]proxyCacheEntry),
	}
}

func ssrfSafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid target address %q: %w", addr, err)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", host)
		}
		for _, ip := range ips {
			if isBlockedProxyIP(ip.IP) {
				return nil, fmt.Errorf("%w: %s", errProxySSRFBlocked, ip.IP.String())
			}
		}
		var lastErr error
		for _, ip := range ips {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func isBlockedProxyIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

// ParseGitHubRepoSubpath validates GitHub owner, repo, and allowed read-only repo subpath.
func ParseGitHubRepoSubpath(owner, repo, rest string) (string, error) {
	cleanOwner := strings.TrimSpace(owner)
	if !ghOwnerRegex.MatchString(cleanOwner) {
		return "", fmt.Errorf("%w: invalid GitHub owner", errProxyInvalidInput)
	}
	cleanRepo := strings.TrimSpace(repo)
	if !ghRepoRegex.MatchString(cleanRepo) || cleanRepo == "." || cleanRepo == ".." {
		return "", fmt.Errorf("%w: invalid GitHub repository", errProxyInvalidInput)
	}

	raw := strings.Trim(strings.TrimSpace(rest), "/")
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, "?#\x00\\") {
		return "", fmt.Errorf("%w: illegal character in subpath", errProxyInvalidInput)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: invalid path segment in subpath", errProxyInvalidInput)
		}
	}

	switch raw {
	case "readme", "releases", "releases/latest", "languages", "topics", "contents":
		return raw, nil
	}
	if strings.HasPrefix(raw, "contents/") {
		rel := strings.TrimPrefix(raw, "contents/")
		cleaned := path.Clean(rel)
		if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
			return "", fmt.Errorf("%w: invalid contents path", errProxyInvalidInput)
		}
		return "contents/" + cleaned, nil
	}
	return "", fmt.Errorf("%w: subpath %q is not in allowlist", errProxyInvalidInput, raw)
}

// FetchRepoJSON fetches JSON metadata for a GitHub repository subpath with in-memory TTL caching.
func (p *SafeGitHubProxy) FetchRepoJSON(ctx context.Context, owner, repo, subpath string) (status int, body []byte, contentType string, cacheHit bool, err error) {
	if p == nil {
		return 0, nil, "", false, errors.New("proxy is not initialized")
	}
	normSubpath, err := ParseGitHubRepoSubpath(owner, repo, subpath)
	if err != nil {
		return 0, nil, "", false, err
	}

	cacheKey := strings.ToLower(owner) + "/" + strings.ToLower(repo) + "/" + normSubpath
	if entry, ok := p.getCached(cacheKey); ok {
		return entry.status, entry.body, entry.contentType, true, nil
	}

	targetURL := p.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	if normSubpath != "" {
		segs := strings.Split(normSubpath, "/")
		for i, seg := range segs {
			segs[i] = url.PathEscape(seg)
		}
		targetURL += "/" + strings.Join(segs, "/")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, nil, "", false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ToolBay-Proxy/1.0")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return 0, nil, "", false, fmt.Errorf("upstream request failed: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxProxyBodyBytes+1))
	if err != nil {
		return 0, nil, "", false, fmt.Errorf("failed to read upstream response: %w", err)
	}
	if len(rawBody) > maxProxyBodyBytes {
		return 0, nil, "", false, fmt.Errorf("upstream response exceeds %d bytes", maxProxyBodyBytes)
	}

	ctype := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ctype == "" {
		ctype = "application/json; charset=utf-8"
	}

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
		ttl := p.cacheTTL
		if resp.StatusCode == http.StatusNotFound && ttl > notFoundProxyTTL {
			ttl = notFoundProxyTTL
		}
		p.putCached(cacheKey, proxyCacheEntry{
			status:      resp.StatusCode,
			body:        rawBody,
			contentType: ctype,
			expiresAt:   time.Now().Add(ttl),
		})
	}
	return resp.StatusCode, rawBody, ctype, false, nil
}

func (p *SafeGitHubProxy) getCached(key string) (proxyCacheEntry, bool) {
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.cache[key]
	if !ok {
		return proxyCacheEntry{}, false
	}
	if !now.Before(entry.expiresAt) {
		delete(p.cache, key)
		return proxyCacheEntry{}, false
	}
	return entry, true
}

func (p *SafeGitHubProxy) putCached(key string, entry proxyCacheEntry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.cache[key]; !exists {
		for len(p.cache) >= maxProxyCacheEntries && len(p.order) > 0 {
			oldest := p.order[0]
			p.order = p.order[1:]
			delete(p.cache, oldest)
		}
		p.order = append(p.order, key)
	}
	p.cache[key] = entry
}
