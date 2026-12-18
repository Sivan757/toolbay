package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrInvalidURL indicates a malformed, oversized, or disallowed outbound URL.
	ErrInvalidURL = errors.New("invalid outbound url")
	// ErrBlockedTarget indicates an SSRF-blocked private, loopback, link-local, or non-routable target.
	ErrBlockedTarget = errors.New("blocked private or non-routable target")

	_, cgnatCIDR, _       = net.ParseCIDR("100.64.0.0/10")
	_, ulaCIDR, _         = net.ParseCIDR("fc00::/7")
	_, thisNetworkCIDR, _ = net.ParseCIDR("0.0.0.0/8")
)

// IPResolver abstracts DNS lookup for deterministic SSRF testing.
type IPResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

func parseIPStripZone(host string) net.IP {
	clean := strings.TrimSpace(host)
	if idx := strings.IndexByte(clean, '%'); idx >= 0 {
		clean = clean[:idx]
	}
	return net.ParseIP(clean)
}

// IsLoopbackLiteral reports whether host is an IP literal belonging to a loopback range.
func IsLoopbackLiteral(host string) bool {
	ip := parseIPStripZone(host)
	return ip != nil && ip.IsLoopback()
}

// IsBlockedIP reports whether ip belongs to loopback, RFC1918 private, link-local,
// "this network" (0.0.0.0/8), CGNAT (100.64.0.0/10), IPv6 ULA (fc00::/7), multicast,
// or unspecified address ranges.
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

// IsBlockedHostname reports whether host is empty or a reserved local/internal hostname.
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

// ValidateOutboundURL validates a user-supplied outbound HTTP(S) URL against SSRF rules.
func ValidateOutboundURL(rawURL string, allowPrivate bool) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", fmt.Errorf("%w: url is required", ErrInvalidURL)
	}
	if len(trimmed) > 1000 {
		return "", fmt.Errorf("%w: url exceeds 1000 characters", ErrInvalidURL)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("%w: url must use https:// or http://", ErrInvalidURL)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: url must not contain embedded credentials", ErrInvalidURL)
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return "", fmt.Errorf("%w: url must include a valid host", ErrInvalidURL)
	}
	if !allowPrivate {
		if IsBlockedHostname(host) {
			return "", fmt.Errorf("%w: host %q is not allowed", ErrBlockedTarget, host)
		}
		if ip := parseIPStripZone(host); ip != nil && IsBlockedIP(ip) {
			return "", fmt.Errorf("%w: IP %s is not allowed", ErrBlockedTarget, ip.String())
		}
	}
	return u.String(), nil
}

// SafeDialContext resolves hostnames at connection time, rejects private/non-routable hosts or IPs
// (including DNS rebinding responses with mixed public and private records), and dials verified IPs directly.
func SafeDialContext(dialer *net.Dialer, resolver IPResolver) func(ctx context.Context, network, addr string) (net.Conn, error) {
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
			return nil, fmt.Errorf("%w: host %s", ErrBlockedTarget, host)
		}
		if ip := parseIPStripZone(host); ip != nil {
			if IsBlockedIP(ip) {
				return nil, fmt.Errorf("%w: IP %s", ErrBlockedTarget, ip.String())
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
				return nil, fmt.Errorf("%w: IP %s", ErrBlockedTarget, ip.IP.String())
			}
		}
		var lastErr error
		for _, ip := range ips {
			target := ip.IP.String()
			if ip.Zone != "" {
				target += "%" + ip.Zone
			}
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(target, port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

// NewSafeHTTPClient builds an outbound HTTP client with SSRF-protected dialing and disabled 3xx redirects.
func NewSafeHTTPClient(timeout time.Duration, allowPrivate bool) *http.Client {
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
		transport.DialContext = SafeDialContext(dialer, net.DefaultResolver)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
