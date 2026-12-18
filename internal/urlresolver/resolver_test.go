package urlresolver

import "testing"

func TestResolverPriorityAndVersionURLs(t *testing.T) {
	r := New(Options{
		StudioURL:      "https://toolbay.kapukapu.cn",
		SandboxBaseURL: "https://sb.toolbay.kapukapu.cn",
		WildcardScheme: "https",
		WildcardDomain: "app.toolbay.kapukapu.cn",
		CustomDomains: map[string]string{
			"https://z.custom.example:8443/": "home",
			"a.custom.example":               "HOME",
		},
		FallbackOrigin: "http://127.0.0.1:6081",
	})

	if got := r.ToolURL("HOME"); got != "https://a.custom.example/" {
		t.Fatalf("custom domain root mismatch: got %q", got)
	}
	if got := r.VersionURL("home", 3); got != "https://a.custom.example/v/3/" {
		t.Fatalf("custom domain version mismatch: got %q", got)
	}
	if got := r.Resolve("home", "docs/index.html"); got != "https://a.custom.example/docs/" {
		t.Fatalf("custom domain subpath mismatch: got %q", got)
	}
	if got := r.ToolURL("Team-Lunch"); got != "https://team-lunch.app.toolbay.kapukapu.cn/" {
		t.Fatalf("wildcard root mismatch: got %q", got)
	}
	if got := r.VersionURL("Team-Lunch", 2); got != "https://team-lunch.app.toolbay.kapukapu.cn/v/2/" {
		t.Fatalf("wildcard version mismatch: got %q", got)
	}

	pathResolver := New(Options{
		SandboxBaseURL: "https://sb.example/",
		FallbackOrigin: "http://127.0.0.1:6081",
	})
	if got := pathResolver.ToolURL("lab"); got != "https://sb.example/t/lab/" {
		t.Fatalf("sandbox base root mismatch: got %q", got)
	}
	if got := pathResolver.VersionURL("lab", 5); got != "https://sb.example/t/lab/v/5/" {
		t.Fatalf("sandbox base version mismatch: got %q", got)
	}

	localResolver := pathResolver.WithFallbackOrigin("http://127.0.0.1:6081")
	localOnly := New(Options{FallbackOrigin: "http://127.0.0.1:6081"})
	if got := localOnly.Resolve("lab", "about.html"); got != "http://127.0.0.1:6081/t/lab/about.html" {
		t.Fatalf("fallback subpath mismatch: got %q (ref=%v)", got, localResolver.IsConfigured())
	}
}
