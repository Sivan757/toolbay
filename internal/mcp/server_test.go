package mcp

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
)

func TestMCPInitializeAndToolsList(t *testing.T) {
	h := NewHandler(nil, &config.Config{SandboxPort: 6081})
	actor := &auth.Actor{ID: "u1", Role: "user"}

	status, resp := h.HandleJSONRPC([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`), "localhost", actor)
	if status != http.StatusOK || resp.Error != nil {
		t.Fatalf("unexpected initialize result: status=%d resp=%+v", status, resp)
	}

	status, resp = h.HandleJSONRPC([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), "localhost", actor)
	if status != http.StatusAccepted {
		t.Fatalf("expected 202 for notification, got %d", status)
	}

	status, resp = h.HandleJSONRPC([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`), "localhost", actor)
	if status != http.StatusOK || resp.Error != nil {
		t.Fatalf("unexpected tools/list result: status=%d resp=%+v", status, resp)
	}
	raw, _ := json.Marshal(resp.Result)
	var parsed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	if len(parsed.Tools) != 6 {
		t.Fatalf("expected 6 MCP tools, got %d", len(parsed.Tools))
	}
}

func TestMCPSandboxURLWildcard(t *testing.T) {
	hWildcard := NewHandler(nil, &config.Config{
		SandboxPort:           6081,
		SandboxWildcardScheme: "https",
		SandboxWildcardDomain: "app.toolbay.kapukapu.cn",
	})
	if got := hWildcard.sandboxURL("toolbay.kapukapu.cn", "team-lunch", 0); got != "https://team-lunch.app.toolbay.kapukapu.cn/" {
		t.Fatalf("unexpected active wildcard URL: %q", got)
	}
	if got := hWildcard.sandboxURL("toolbay.kapukapu.cn", "team-lunch", 2); got != "https://team-lunch.app.toolbay.kapukapu.cn/v/2/" {
		t.Fatalf("unexpected pinned wildcard URL: %q", got)
	}

	hFallback := NewHandler(nil, &config.Config{SandboxPort: 6081})
	if got := hFallback.sandboxURL("localhost", "team-lunch", 0); got != "http://localhost:6081/t/team-lunch/" {
		t.Fatalf("unexpected fallback URL: %q", got)
	}
}
