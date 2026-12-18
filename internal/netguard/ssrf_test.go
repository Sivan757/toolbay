package netguard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type stubResolver struct {
	ips []net.IPAddr
	err error
}

func (s stubResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	return s.ips, s.err
}

func TestIsBlockedIPAndHostname(t *testing.T) {
	blockedIPs := []string{
		"127.0.0.1",
		"127.255.255.254",
		"::1",
		"10.0.0.1",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.3.179",
		"169.254.169.254",
		"fe80::1",
		"100.64.0.1",
		"100.127.255.254",
		"fc00::1",
		"fd12:3456:789a::1",
		"0.0.0.0",
		"0.1.2.3",
		"::",
		"224.0.0.1",
		"::ffff:127.0.0.1",
		"::ffff:192.168.1.5",
		"::ffff:100.64.0.1",
	}
	for _, raw := range blockedIPs {
		if !IsBlockedIP(net.ParseIP(raw)) {
			t.Errorf("expected IP %s to be blocked", raw)
		}
	}
	if !IsBlockedIP(nil) {
		t.Error("expected nil IP to be blocked")
	}

	allowedIPs := []string{
		"1.1.1.1",
		"8.8.8.8",
		"140.82.112.6",
		"180.127.36.12",
		"2606:4700:4700::1111",
	}
	for _, raw := range allowedIPs {
		if IsBlockedIP(net.ParseIP(raw)) {
			t.Errorf("expected public IP %s to be allowed", raw)
		}
	}

	for _, h := range []string{"", "localhost", "LOCALHOST.", "sub.localhost", "printer.local", "meta.internal"} {
		if !IsBlockedHostname(h) {
			t.Errorf("expected hostname %q to be blocked", h)
		}
	}
	if IsBlockedHostname("open.feishu.cn") {
		t.Error("expected open.feishu.cn to be allowed")
	}
}

func TestValidateOutboundURL(t *testing.T) {
	invalidURLs := []string{
		"",
		"ftp://example.com/hook",
		"https://user:pass@example.com/hook",
		"https://" + strings.Repeat("a", 1005) + ".com",
	}
	for _, u := range invalidURLs {
		if _, err := ValidateOutboundURL(u, false); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("expected ErrInvalidURL for %q, got %v", u, err)
		}
	}

	blockedURLs := []string{
		"http://localhost:6080/api",
		"http://sub.localhost/hook",
		"http://internal.local/hook",
		"http://metadata.internal/latest",
		"http://127.0.0.1:8080/hook",
		"http://192.168.3.179/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.64.1.2/hook",
		"http://[::1]:8080/hook",
		"http://[fd00::1]/hook",
		"http://[fe80::1%25eth0]/hook",
	}
	for _, u := range blockedURLs {
		if _, err := ValidateOutboundURL(u, false); !errors.Is(err, ErrBlockedTarget) {
			t.Errorf("expected ErrBlockedTarget for %q, got %v", u, err)
		}
	}

	if _, err := ValidateOutboundURL("http://127.0.0.1:8080/hook", true); err != nil {
		t.Fatalf("expected loopback URL to pass when allowPrivate=true: %v", err)
	}
	if clean, err := ValidateOutboundURL("  https://hooks.example.com/notify  ", false); err != nil || clean != "https://hooks.example.com/notify" {
		t.Fatalf("unexpected clean URL=%q err=%v", clean, err)
	}
}

func TestSafeDialContextAndRedirectBlocking(t *testing.T) {
	// 1. Mixed public + private DNS resolution (DNS rebinding) must fail before dialing.
	dialFn := SafeDialContext(&net.Dialer{Timeout: time.Second}, stubResolver{
		ips: []net.IPAddr{
			{IP: net.ParseIP("1.1.1.1")},
			{IP: net.ParseIP("100.64.0.10")},
		},
	})
	if _, err := dialFn(context.Background(), "tcp", "rebind.example.com:443"); !errors.Is(err, ErrBlockedTarget) {
		t.Fatalf("expected ErrBlockedTarget on DNS rebinding, got %v", err)
	}

	// 2. Direct literal private IP dial must fail without DNS lookup.
	if _, err := dialFn(context.Background(), "tcp", "127.0.0.1:80"); !errors.Is(err, ErrBlockedTarget) {
		t.Fatalf("expected ErrBlockedTarget on literal loopback IP, got %v", err)
	}

	// 3. Blocked internal hostname must fail before DNS lookup.
	if _, err := dialFn(context.Background(), "tcp", "svc.internal:80"); !errors.Is(err, ErrBlockedTarget) {
		t.Fatalf("expected ErrBlockedTarget on .internal host, got %v", err)
	}

	// 4. NewSafeHTTPClient must not follow 3xx redirects.
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	hop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer hop.Close()

	client := NewSafeHTTPClient(3*time.Second, true)
	resp, err := client.Get(hop.URL)
	if err != nil {
		t.Fatalf("client.Get: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound || redirected {
		t.Fatalf("expected unfollowed 302, got status=%d redirected=%v", resp.StatusCode, redirected)
	}
}
