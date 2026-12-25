package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrInvalidURL indicates a malformed, oversized, or disallowed outbound URL.
	ErrInvalidURL = errors.New("invalid outbound url")
	// ErrBlockedTarget indicates an SSRF-blocked private, loopback, link-local, metadata, or non-routable target.
	ErrBlockedTarget = errors.New("blocked private or non-routable target")

	_, cgnatCIDR, _       = net.ParseCIDR("100.64.0.0/10")
	_, ulaCIDR, _         = net.ParseCIDR("fc00::/7")
	_, thisNetworkCIDR, _ = net.ParseCIDR("0.0.0.0/8")

	// Always-blocked cloud metadata & link-local CIDRs (never permitted even with allowPrivate=true).
	_, ipv4LinkLocalCIDR, _ = net.ParseCIDR("169.254.0.0/16")
	_, ipv6LinkLocalCIDR, _ = net.ParseCIDR("fe80::/10")
	_, awsIPv6IMDSCIDR, _   = net.ParseCIDR("fd00:ec2::254/128")
	_, alibabaIMDSCIDR, _   = net.ParseCIDR("100.100.100.200/32")
)

// IPResolver abstracts DNS lookup for deterministic SSRF testing.
type IPResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// DialPolicy customizes SSRF dialing for hosts explicitly authorized on private intranet allowlists.
type DialPolicy struct {
	// AllowPrivateHost returns true when host is authorized to reach RFC1918 / intranet private targets.
	AllowPrivateHost func(host string) bool
	// AllowLoopback permits dialing 127.0.0.0/8, ::1, and localhost when AllowPrivateHost also allows it.
	// MUST remain false in production sandbox runtimes; intended only for dev/test webhook loopback mocks.
	AllowLoopback bool
	// BlockedPorts optionally denies dialing loopback targets on specific local service ports (e.g. ToolBay admin/sandbox ports).
	BlockedPorts []int
}

func parseIPStripZone(host string) net.IP {
	clean := strings.TrimSpace(host)
	clean = strings.TrimPrefix(clean, "[")
	clean = strings.TrimSuffix(clean, "]")
	if idx := strings.IndexByte(clean, '%'); idx >= 0 {
		clean = clean[:idx]
	}
	return net.ParseIP(clean)
}

func normalizeIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4
	}
	return ip
}

// IsLoopbackLiteral reports whether host is an IP literal belonging to a loopback range.
func IsLoopbackLiteral(host string) bool {
	ip := parseIPStripZone(host)
	return ip != nil && ip.IsLoopback()
}

// IsAlwaysBlockedIP reports whether ip is a cloud metadata or link-local address that must ALWAYS
// be blocked even when private network access is enabled (169.254.0.0/16, fe80::/10, fd00:ec2::254,
// 100.100.100.200, and IPv4-mapped IPv6 equivalents).
func IsAlwaysBlockedIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return true
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if ipv4LinkLocalCIDR != nil && ipv4LinkLocalCIDR.Contains(ip) {
		return true
	}
	if ipv6LinkLocalCIDR != nil && ipv6LinkLocalCIDR.Contains(ip) {
		return true
	}
	if awsIPv6IMDSCIDR != nil && awsIPv6IMDSCIDR.Contains(ip) {
		return true
	}
	if alibabaIMDSCIDR != nil && alibabaIMDSCIDR.Contains(ip) {
		return true
	}
	return false
}

// IsAlwaysBlockedHostname reports whether host is a well-known cloud metadata hostname or
// an IP literal matching IsAlwaysBlockedIP.
func IsAlwaysBlockedHostname(host string) bool {
	lower := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if lower == "" {
		return false
	}
	if ip := parseIPStripZone(lower); ip != nil {
		return IsAlwaysBlockedIP(ip)
	}
	switch lower {
	case "metadata.google.internal",
		"metadata.goog",
		"metadata.tencentyun.com",
		"instance-data",
		"instance-data.ec2.internal",
		"metadata.azure.internal":
		return true
	}
	return strings.HasSuffix(lower, ".metadata.google.internal") ||
		strings.HasSuffix(lower, ".metadata.goog")
}

// IsHardBlockedAllowlistIP reports whether ip must NEVER be reachable via a platform/workspace
// private host allowlist (metadata, link-local, loopback 127.0.0.0/8 & ::1, unspecified 0.0.0.0/8 & ::, multicast).
func IsHardBlockedAllowlistIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return true
	}
	if IsAlwaysBlockedIP(ip) {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if thisNetworkCIDR != nil && thisNetworkCIDR.Contains(ip) {
		return true
	}
	return false
}

// IsHardBlockedAllowlistHost reports whether host is forbidden from appearing in private host allowlists
// or being dialed by sandboxed code even if misconfigured in an allowlist.
func IsHardBlockedAllowlistHost(host string) bool {
	lower := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if lower == "" {
		return true
	}
	if IsAlwaysBlockedHostname(lower) {
		return true
	}
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return true
	}
	if ip := parseIPStripZone(lower); ip != nil {
		return IsHardBlockedAllowlistIP(ip)
	}
	return false
}

// ValidatePrivateAllowlistHost normalizes a candidate private allowlist hostname and rejects
// hard-blocked cloud metadata, link-local, loopback, and unspecified targets.
func ValidatePrivateAllowlistHost(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	if h == "" {
		return "", fmt.Errorf("%w: host is required", ErrInvalidURL)
	}
	if strings.Contains(h, "://") {
		u, err := url.Parse(h)
		if err != nil || u.Hostname() == "" {
			return "", fmt.Errorf("%w: invalid host %q", ErrInvalidURL, raw)
		}
		h = strings.ToLower(strings.TrimSpace(u.Hostname()))
	} else {
		h = strings.TrimRight(h, "/")
		if strings.ContainsAny(h, "/?#\\ \t") {
			return "", fmt.Errorf("%w: host %q must be a bare hostname or IP", ErrInvalidURL, raw)
		}
		if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
			h = strings.Trim(h, "[]")
		} else if parsedHost, _, err := net.SplitHostPort(h); err == nil && parsedHost != "" {
			h = strings.Trim(parsedHost, "[]")
		}
	}
	h = strings.TrimRight(strings.ToLower(strings.TrimSpace(h)), ".")
	if h == "" || strings.Contains(h, "*") {
		return "", fmt.Errorf("%w: host %q is invalid or uses wildcards", ErrInvalidURL, raw)
	}
	if IsHardBlockedAllowlistHost(h) {
		return "", fmt.Errorf("%w: host %q is permanently blocked by security policy", ErrBlockedTarget, h)
	}
	return h, nil
}

// FilterPrivateHostAllowlist normalizes, deduplicates, and strips any hard-blocked hosts
// (cloud metadata, link-local, loopback, unspecified) from a private host allowlist.
func FilterPrivateHostAllowlist(hosts []string) []string {
	if len(hosts) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(hosts))
	out := make([]string, 0, len(hosts))
	for _, raw := range hosts {
		h, err := ValidatePrivateAllowlistHost(raw)
		if err != nil {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	return out
}

// IsBlockedIP reports whether ip belongs to loopback, RFC1918 private, link-local,
// "this network" (0.0.0.0/8), CGNAT (100.64.0.0/10), IPv6 ULA (fc00::/7), multicast,
// cloud metadata, or unspecified address ranges.
func IsBlockedIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return true
	}
	if IsAlwaysBlockedIP(ip) {
		return true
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

// IsBlockedHostname reports whether host is empty, a cloud metadata hostname, or a reserved local/internal hostname.
func IsBlockedHostname(host string) bool {
	lower := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if lower == "" {
		return true
	}
	if IsAlwaysBlockedHostname(lower) {
		return true
	}
	return lower == "localhost" ||
		strings.HasSuffix(lower, ".localhost") ||
		strings.HasSuffix(lower, ".local") ||
		strings.HasSuffix(lower, ".internal")
}

// ValidateOutboundURL validates a user-supplied outbound HTTP(S) URL against SSRF rules.
// Cloud metadata and link-local targets are ALWAYS rejected even when allowPrivate is true.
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
	// Always block cloud metadata and link-local addresses regardless of allowPrivate.
	if IsAlwaysBlockedHostname(host) {
		return "", fmt.Errorf("%w: cloud metadata host %q is permanently blocked", ErrBlockedTarget, host)
	}
	if ip := parseIPStripZone(host); ip != nil && IsAlwaysBlockedIP(ip) {
		return "", fmt.Errorf("%w: cloud metadata or link-local IP %s is permanently blocked", ErrBlockedTarget, ip.String())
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

// ValidateSandboxOutboundURL validates an outbound HTTP(S) URL for sandboxed scripts and streaming proxies.
// In addition to standard SSRF rules, it ALWAYS blocks cloud metadata, link-local, loopback, and unspecified
// addresses even when allowPrivate is true (unless allowLoopbackForTest is explicitly set by unit tests).
func ValidateSandboxOutboundURL(rawURL string, allowPrivate bool, allowLoopbackForTest bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: url is required", ErrInvalidURL)
	}
	if len(trimmed) > 2048 {
		return nil, fmt.Errorf("%w: url exceeds 2048 characters", ErrInvalidURL)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return nil, fmt.Errorf("%w: url must use https:// or http://", ErrInvalidURL)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: url must not contain embedded credentials", ErrInvalidURL)
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return nil, fmt.Errorf("%w: url must include a valid host", ErrInvalidURL)
	}
	if IsAlwaysBlockedHostname(host) {
		return nil, fmt.Errorf("%w: cloud metadata host %q is permanently blocked", ErrBlockedTarget, host)
	}
	if ip := parseIPStripZone(host); ip != nil && IsAlwaysBlockedIP(ip) {
		return nil, fmt.Errorf("%w: cloud metadata or link-local IP %s is permanently blocked", ErrBlockedTarget, ip.String())
	}
	if !allowLoopbackForTest {
		if IsHardBlockedAllowlistHost(host) {
			return nil, fmt.Errorf("%w: host %q is permanently blocked", ErrBlockedTarget, host)
		}
		if ip := parseIPStripZone(host); ip != nil && IsHardBlockedAllowlistIP(ip) {
			return nil, fmt.Errorf("%w: IP %s is permanently blocked", ErrBlockedTarget, ip.String())
		}
	}
	if !allowPrivate {
		if IsBlockedHostname(host) {
			return nil, fmt.Errorf("%w: host %q is not allowed", ErrBlockedTarget, host)
		}
		if ip := parseIPStripZone(host); ip != nil && IsBlockedIP(ip) {
			return nil, fmt.Errorf("%w: IP %s is not allowed", ErrBlockedTarget, ip.String())
		}
	}
	return u, nil
}

func isBlockedPort(portStr string, blocked []int) bool {
	if len(blocked) == 0 {
		return false
	}
	p, err := strconv.Atoi(portStr)
	if err != nil {
		return false
	}
	for _, b := range blocked {
		if b > 0 && p == b {
			return true
		}
	}
	return false
}

// SafeDialContext resolves hostnames at connection time, rejects private/non-routable hosts or IPs
// (including DNS rebinding responses with mixed public and private records), and dials verified IPs directly.
func SafeDialContext(dialer *net.Dialer, resolver IPResolver) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return SafeDialContextWithPolicy(dialer, resolver, DialPolicy{})
}

// SafeDialContextWithPolicy resolves hostnames at connection time and enforces SSRF rules alongside
// optional private-host allowlist policy. Cloud metadata and link-local targets are ALWAYS blocked;
// loopback/unspecified targets are also ALWAYS blocked unless policy.AllowLoopback is explicitly true.
func SafeDialContextWithPolicy(dialer *net.Dialer, resolver IPResolver, policy DialPolicy) func(ctx context.Context, network, addr string) (net.Conn, error) {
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
		if IsAlwaysBlockedHostname(host) {
			return nil, fmt.Errorf("%w: cloud metadata host %s", ErrBlockedTarget, host)
		}
		allowPrivate := policy.AllowPrivateHost != nil && policy.AllowPrivateHost(host)
		if !policy.AllowLoopback && IsHardBlockedAllowlistHost(host) {
			return nil, fmt.Errorf("%w: host %s", ErrBlockedTarget, host)
		}
		if !allowPrivate && IsBlockedHostname(host) {
			return nil, fmt.Errorf("%w: host %s", ErrBlockedTarget, host)
		}
		if ip := parseIPStripZone(host); ip != nil {
			if IsAlwaysBlockedIP(ip) {
				return nil, fmt.Errorf("%w: cloud metadata IP %s", ErrBlockedTarget, ip.String())
			}
			if !policy.AllowLoopback && IsHardBlockedAllowlistIP(ip) {
				return nil, fmt.Errorf("%w: IP %s", ErrBlockedTarget, ip.String())
			}
			if !allowPrivate && IsBlockedIP(ip) {
				return nil, fmt.Errorf("%w: IP %s", ErrBlockedTarget, ip.String())
			}
			if ip.IsLoopback() && isBlockedPort(port, policy.BlockedPorts) {
				return nil, fmt.Errorf("%w: loopback port %s is blocked", ErrBlockedTarget, port)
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
			if IsAlwaysBlockedIP(ip.IP) {
				return nil, fmt.Errorf("%w: cloud metadata IP %s", ErrBlockedTarget, ip.IP.String())
			}
			if !policy.AllowLoopback && IsHardBlockedAllowlistIP(ip.IP) {
				return nil, fmt.Errorf("%w: IP %s", ErrBlockedTarget, ip.IP.String())
			}
			if !allowPrivate && IsBlockedIP(ip.IP) {
				return nil, fmt.Errorf("%w: IP %s", ErrBlockedTarget, ip.IP.String())
			}
			if ip.IP.IsLoopback() && isBlockedPort(port, policy.BlockedPorts) {
				return nil, fmt.Errorf("%w: loopback port %s is blocked", ErrBlockedTarget, port)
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
// Even when allowPrivate is true, cloud metadata and link-local IP ranges remain permanently blocked.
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
		transport.DialContext = SafeDialContextWithPolicy(dialer, net.DefaultResolver, DialPolicy{
			AllowPrivateHost: func(string) bool { return true },
			AllowLoopback:    true,
		})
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
