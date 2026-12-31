package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
)

func TestOneTapPromptHeadersAndSandboxAuthTxHandoff(t *testing.T) {
	svc, authProvider, signer, mux, sandboxSrv := makeAPITestEnv(t)

	doJSON := func(method, path, bearer string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "onetap-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "OneTapOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	regUser, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "onetap-user@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "AliceOneTap",
	})
	if err != nil {
		t.Fatalf("register user: %v", err)
	}
	_, _ = svc.EnsureUserProfile(&regOwner.User, "")
	_, _ = svc.EnsureUserProfile(&regUser.User, "")

	pubRec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", regOwner.Token, map[string]any{
		"slug":        "onetap-demo",
		"name":        "OneTap 演示",
		"description": "用于测试 One Tap 与 COOP 事务登录",
		"category":    "效率",
		"visibility":  "public",
		"html":        "<html><body><h1>OneTap Demo</h1></body></html>",
	})
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("publish onetap-demo: %d %s", pubRec.Code, pubRec.Body.String())
	}

	origin := "https://onetap-demo.app.toolbay.kapukapu.cn"
	sbTok, err := signer.IssueSandboxToken("onetap-demo", time.Hour)
	if err != nil {
		t.Fatalf("issue sandbox token: %v", err)
	}

	// 1. Sandbox HTML response emits frame-src allowing Studio origin for One Tap iframe.
	reqHTML := httptest.NewRequest(http.MethodGet, origin+"/", nil)
	recHTML := httptest.NewRecorder()
	sandboxSrv.Handler.ServeHTTP(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK {
		t.Fatalf("sandbox HTML status=%d body=%s", recHTML.Code, recHTML.Body.String())
	}
	if csp := recHTML.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-src 'self' https://onetap-demo.app.toolbay.kapukapu.cn https://toolbay.kapukapu.cn;") {
		t.Fatalf("expected sandbox CSP to include Studio frame-src, got: %s", csp)
	}

	// 2. GET /oauth/sandbox-prompt rejects invalid/disallowed origin with 403 + frame-ancestors 'none'.
	reqBad := httptest.NewRequest(http.MethodGet, "/oauth/sandbox-prompt?slug=onetap-demo&origin=https://evil.example.com&state=s1", nil)
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for evil origin, got %d", recBad.Code)
	}
	if csp := recBad.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("expected frame-ancestors 'none' on denied prompt, got: %s", csp)
	}

	// 3. GET /oauth/sandbox-prompt allows validated app origin with CSP nonce and no-store.
	reqPrompt := httptest.NewRequest(http.MethodGet, "/oauth/sandbox-prompt?slug=onetap-demo&origin="+origin+"&state=st-1&mode=probe", nil)
	recPrompt := httptest.NewRecorder()
	mux.ServeHTTP(recPrompt, reqPrompt)
	if recPrompt.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid prompt, got %d %s", recPrompt.Code, recPrompt.Body.String())
	}
	promptCSP := recPrompt.Header().Get("Content-Security-Policy")
	if !strings.Contains(promptCSP, "frame-ancestors "+origin+";") || !strings.Contains(promptCSP, "script-src 'nonce-") {
		t.Fatalf("unexpected One Tap CSP: %s", promptCSP)
	}
	if recPrompt.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", recPrompt.Header().Get("Cache-Control"))
	}
	if !strings.Contains(recPrompt.Body.String(), "使用兔贝账号登录") {
		t.Fatalf("unexpected One Tap HTML body")
	}
	if !strings.Contains(recPrompt.Body.String(), "使用其他账号") || !strings.Contains(recPrompt.Body.String(), "switch_account=1") {
		t.Fatalf("expected One Tap HTML to include switch account support")
	}

	// 4. Full tx -> pending poll -> sandbox-authorize (tx_id) -> approved poll (sets HttpOnly cookie) -> expired replay.
	txID := "tx_onetap_0123456789abcdef"
	pollSecret := "poll_secret_0123456789abcdef0123456789"
	doSandboxJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, origin+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-ToolBay-Token", sbTok)
		rec := httptest.NewRecorder()
		sandboxSrv.Handler.ServeHTTP(rec, req)
		return rec
	}

	txRec := doSandboxJSON(http.MethodPost, "/_data/onetap-demo/auth/tx", map[string]string{
		"tx_id":       txID,
		"poll_secret": pollSecret,
	})
	if txRec.Code != http.StatusOK {
		t.Fatalf("auth/tx failed: %d %s", txRec.Code, txRec.Body.String())
	}
	// Duplicate tx_id rejected with 409.
	if dupRec := doSandboxJSON(http.MethodPost, "/_data/onetap-demo/auth/tx", map[string]string{"tx_id": txID, "poll_secret": pollSecret}); dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate tx_id, got %d", dupRec.Code)
	}

	// Pending poll.
	p1 := doSandboxJSON(http.MethodPost, "/_data/onetap-demo/auth/poll", map[string]string{"tx_id": txID, "poll_secret": pollSecret})
	if p1.Code != http.StatusOK || !strings.Contains(p1.Body.String(), `"pending"`) {
		t.Fatalf("expected pending poll, got %d %s", p1.Code, p1.Body.String())
	}

	// Authorize with tx_id.
	authRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", regUser.Token, map[string]any{
		"slug":     "onetap-demo",
		"origin":   origin,
		"scopes":   []string{"id", "profile"},
		"remember": true,
		"tx_id":    txID,
	})
	if authRec.Code != http.StatusOK {
		t.Fatalf("sandbox-authorize with tx_id failed: %d %s", authRec.Code, authRec.Body.String())
	}
	var authResp struct {
		TxDelivered bool `json:"tx_delivered"`
	}
	if err := json.Unmarshal(authRec.Body.Bytes(), &authResp); err != nil || !authResp.TxDelivered {
		t.Fatalf("expected tx_delivered=true, got %s", authRec.Body.String())
	}

	// Approved poll sets HttpOnly tb_vauth_onetap-demo cookie and returns visitor user.
	p2 := doSandboxJSON(http.MethodPost, "/_data/onetap-demo/auth/poll", map[string]string{"tx_id": txID, "poll_secret": pollSecret})
	if p2.Code != http.StatusOK || !strings.Contains(p2.Body.String(), `"approved"`) || !strings.Contains(p2.Body.String(), `"AliceOneTap"`) {
		t.Fatalf("expected approved poll with AliceOneTap, got %d %s", p2.Code, p2.Body.String())
	}
	var gotCookie *http.Cookie
	for _, c := range p2.Result().Cookies() {
		if c.Name == visitorAuthCookieName("onetap-demo") {
			gotCookie = c
			break
		}
	}
	if gotCookie == nil || !gotCookie.HttpOnly || gotCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected HttpOnly SameSite=Lax visitor auth cookie, got %+v", gotCookie)
	}

	// Replay poll returns expired (single-use).
	p3 := doSandboxJSON(http.MethodPost, "/_data/onetap-demo/auth/poll", map[string]string{"tx_id": txID, "poll_secret": pollSecret})
	if p3.Code != http.StatusOK || !strings.Contains(p3.Body.String(), `"expired"`) {
		t.Fatalf("expected expired after single-use poll, got %d %s", p3.Code, p3.Body.String())
	}

	// 5. Deny flow: register tx -> sandbox-deny -> poll returns denied.
	txDeny := "tx_deny_onetap_0123456789ab"
	if rec := doSandboxJSON(http.MethodPost, "/_data/onetap-demo/auth/tx", map[string]string{"tx_id": txDeny, "poll_secret": pollSecret}); rec.Code != http.StatusOK {
		t.Fatalf("auth/tx deny failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-deny", "", map[string]string{
		"tx_id":  txDeny,
		"slug":   "onetap-demo",
		"origin": origin,
	}); rec.Code != http.StatusOK {
		t.Fatalf("sandbox-deny failed: %d %s", rec.Code, rec.Body.String())
	}
	pDeny := doSandboxJSON(http.MethodPost, "/_data/onetap-demo/auth/poll", map[string]string{"tx_id": txDeny, "poll_secret": pollSecret})
	if pDeny.Code != http.StatusOK || !strings.Contains(pDeny.Body.String(), `"denied"`) {
		t.Fatalf("expected denied poll, got %d %s", pDeny.Code, pDeny.Body.String())
	}
}
