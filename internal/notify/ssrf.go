package notify

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	_, cgnatCIDR, _       = net.ParseCIDR("100.64.0.0/10")
	_, ulaCIDR, _         = net.ParseCIDR("fc00::/7")
	_, thisNetworkCIDR, _ = net.ParseCIDR("0.0.0.0/8")
)

// IsBlockedIP reports whether ip belongs to loopback, RFC1918 private, link-local,
// CGNAT (100.64.0.0/10), IPv6 ULA (fc00::/7), multicast, or unspecified address ranges.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	if thisNetworkCIDR != nil && thisNetworkCIDR.Contains(ip) {
		return true
	}
	if cgnatCIDR != nil && cgnatCIDR.Contains(ip) {
		return true
	}
	if ulaCIDR != nil && ulaCIDR.Contains(ip) {
		return true
	}
	return false
}

// IsBlockedHostname reports whether host is a reserved local/internal hostname.
func IsBlockedHostname(host string) bool {
	lower := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if lower == "" {
		return true
	}
	return lower == "localhost" ||
		strings.HasSuffix(lower, ".localhost") ||
		strings.HasSuffix(lower, ".local") ||
		strings.HasSuffix(lower, ".internal")
}

// ValidateOutboundURL validates a user-supplied webhook URL against SSRF rules.
func ValidateOutboundURL(rawURL string, allowPrivate bool) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", fmt.Errorf("%w: webhook url is required", ErrValidation)
	}
	if len(trimmed) > 1000 {
		return "", fmt.Errorf("%w: webhook url exceeds 1000 characters", ErrValidation)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: invalid webhook url: %v", ErrValidation, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("%w: webhook url must use https:// or http://", ErrValidation)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: webhook url must not contain embedded credentials", ErrValidation)
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return "", fmt.Errorf("%w: webhook url must include a valid host", ErrValidation)
	}
	if !allowPrivate {
		if IsBlockedHostname(host) {
			return "", fmt.Errorf("%w: webhook url cannot target private or local host %q", ErrValidation, host)
		}
		if ip := net.ParseIP(host); ip != nil && IsBlockedIP(ip) {
			return "", fmt.Errorf("%w: webhook url cannot target private or non-routable IP %s", ErrValidation, ip.String())
		}
	}
	return u.String(), nil
}

// ValidateFeishuWebhookURL validates a Feishu/Lark custom bot webhook URL against the official domain allowlist.
// When allowPrivate is true (dev/test environments), loopback hosts are also accepted for local mock servers.
func ValidateFeishuWebhookURL(rawURL string, allowPrivate bool) (string, error) {
	clean, err := ValidateOutboundURL(rawURL, allowPrivate)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(clean)
	if err != nil {
		return "", fmt.Errorf("%w: invalid feishu webhook url: %v", ErrValidation, err)
	}
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(u.Hostname()), "."))
	scheme := strings.ToLower(u.Scheme)

	isOfficialHost := host == "open.feishu.cn" || host == "open.larksuite.com"
	isLoopbackTestHost := allowPrivate && (host == "localhost" || isLoopbackLiteral(host))

	if !isOfficialHost && !isLoopbackTestHost {
		return "", fmt.Errorf("%w: feishu webhook host %q is not allowed (must be open.feishu.cn or open.larksuite.com)", ErrValidation, host)
	}
	if isOfficialHost {
		if scheme != "https" {
			return "", fmt.Errorf("%w: feishu webhook url must use https://", ErrValidation)
		}
		const hookPrefix = "/open-apis/bot/v2/hook/"
		if !strings.HasPrefix(u.Path, hookPrefix) || strings.Trim(strings.TrimPrefix(u.Path, hookPrefix), "/") == "" {
			return "", fmt.Errorf("%w: feishu webhook path must start with %s<token>", ErrValidation, hookPrefix)
		}
	}
	return u.String(), nil
}

func isLoopbackLiteral(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// NewOutboundHTTPClient builds an HTTP client with SSRF-protected dialing and disabled redirects.
func NewOutboundHTTPClient(timeout time.Duration, allowPrivate bool) *http.Client {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if allowPrivate {
		transport.DialContext = dialer.DialContext
	} else {
		transport.DialContext = SSRFSafeDialContext(dialer, net.DefaultResolver)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// IPResolver abstracts DNS lookup for deterministic SSRF testing.
type IPResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// SSRFSafeDialContext resolves hostnames and refuses to connect if ANY resolved IP is private or non-routable.
func SSRFSafeDialContext(dialer *net.Dialer, resolver IPResolver) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	if dialer == nil {
		dialer = &net.Dialer{Timeout: 5 * time.Second}
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid target address %q: %w", addr, err)
		}
		if IsBlockedHostname(host) {
			return nil, fmt.Errorf("notification blocked private or local host: %s", host)
		}
		if ip := net.ParseIP(host); ip != nil {
			if IsBlockedIP(ip) {
				return nil, fmt.Errorf("notification blocked private or non-routable target IP: %s", ip.String())
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		}
		ips, err := resolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", host)
		}
		for _, ip := range ips {
			if IsBlockedIP(ip.IP) {
				return nil, fmt.Errorf("notification blocked private or non-routable target IP: %s", ip.IP.String())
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
