package scanner

import (
	"strings"
	"testing"
)

func TestScanExternalURLs(t *testing.T) {
	files := map[string][]byte{
		"index.html": []byte(`
			<svg xmlns="http://www.w3.org/2000/svg"></svg>
			<script src="https://cdn.jsdelivr.net/npm/vue@3"></script>
			<link href="//fonts.googleapis.com/css2?family=Inter" rel="stylesheet" />
			<script>fetch('https://api.example.com/collect');</script>
		`),
	}
	urls := ScanExternalURLs(files)
	if len(urls) != 3 {
		t.Fatalf("expected 3 external URLs (ignoring w3.org xmlns), got %v", urls)
	}
}

func TestBuildCSP(t *testing.T) {
	strict := BuildCSPForOrigin(true, false, "http://10.0.0.1:6081")
	if !strings.Contains(strict, "connect-src 'self' http://10.0.0.1:6081") {
		t.Fatalf("unexpected strict CSP: %s", strict)
	}
	if strings.Contains(strict, "https:") {
		t.Fatalf("strict intranet CSP should not allow https: scripts: %s", strict)
	}

	withCDN := BuildCSPForOrigin(true, true, "http://10.0.0.1:6081")
	if !strings.Contains(withCDN, "script-src 'self' http://10.0.0.1:6081 https:") {
		t.Fatalf("expected CDN CSP to allow https scripts: %s", withCDN)
	}
	if !strings.Contains(withCDN, "connect-src 'self' http://10.0.0.1:6081;") {
		t.Fatalf("CDN mode must still lock down connect-src: %s", withCDN)
	}
}
