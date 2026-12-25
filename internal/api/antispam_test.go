package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func solvePoWForTest(challenge string, difficulty int) string {
	for i := 0; ; i++ {
		nonce := strconv.Itoa(i)
		sum := sha256.Sum256([]byte(challenge + ":" + nonce))
		if leadingZeroBits(sum[:]) >= difficulty {
			return nonce
		}
	}
}

func TestPoWChallengeVerifyExpiryAndReplay(t *testing.T) {
	now := time.Unix(1700000000, 0)
	as := NewAntiSpam("test-secret-0123456789", "", "")
	as.nowFunc = func() time.Time { return now }

	if as.TurnstileEnabled() {
		t.Fatal("expected turnstile to be disabled when keys are empty")
	}

	ch, err := as.IssuePoWChallenge(10)
	if err != nil {
		t.Fatalf("issue pow challenge: %v", err)
	}
	nonce := solvePoWForTest(ch, 10)

	// Invalid nonce fails and does NOT burn the challenge
	if err := as.VerifyPoW(ch, "wrong-nonce-xyz"); err == nil {
		t.Fatal("expected wrong nonce to fail")
	}

	// Tampered signature fails
	if err := as.VerifyPoW(ch+"00", nonce); err == nil {
		t.Fatal("expected tampered challenge to fail")
	}

	// Valid nonce passes
	if err := as.VerifyPoW(ch, nonce); err != nil {
		t.Fatalf("expected valid pow to pass, got: %v", err)
	}

	// Replay with same challenge must fail
	if err := as.VerifyPoW(ch, nonce); err == nil {
		t.Fatal("expected replayed pow challenge to be rejected")
	}

	// Expired challenge must fail
	ch2, err := as.IssuePoWChallenge(8)
	if err != nil {
		t.Fatalf("issue second challenge: %v", err)
	}
	nonce2 := solvePoWForTest(ch2, 8)
	now = now.Add(6 * time.Minute)
	if err := as.VerifyPoW(ch2, nonce2); err == nil {
		t.Fatal("expected expired pow challenge to fail")
	}
}

func TestTurnstileMockSuccessAndFailure(t *testing.T) {
	var gotSecret, gotToken, gotIP string
	shouldSucceed := true

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		gotSecret = r.FormValue("secret")
		gotToken = r.FormValue("response")
		gotIP = r.FormValue("remoteip")
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{"success": shouldSucceed}
		if !shouldSucceed {
			resp["error-codes"] = []string{"invalid-input-response"}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	as := NewAntiSpam("secret", "site-key-123", "secret-key-456")
	as.turnstileVerifyURL = srv.URL

	if !as.TurnstileEnabled() || as.TurnstileSiteKey() != "site-key-123" {
		t.Fatal("expected turnstile to be enabled with site key")
	}

	// Empty token rejected before HTTP call
	if err := as.VerifyTurnstile(context.Background(), "   ", "1.2.3.4"); err == nil {
		t.Fatal("expected empty token to fail")
	}

	// Valid response succeeds
	if err := as.VerifyTurnstile(context.Background(), "tok-abc", "1.2.3.4"); err != nil {
		t.Fatalf("expected turnstile verify to succeed, got %v", err)
	}
	if gotSecret != "secret-key-456" || gotToken != "tok-abc" || gotIP != "1.2.3.4" {
		t.Fatalf("unexpected form fields: secret=%q token=%q ip=%q", gotSecret, gotToken, gotIP)
	}

	// Failed verification returns error
	shouldSucceed = false
	if err := as.VerifyTurnstile(context.Background(), "tok-bad", "1.2.3.4"); err == nil {
		t.Fatal("expected turnstile failure response to return error")
	}
}

func TestHourlyRateLimiterBucketRetention(t *testing.T) {
	now := time.Unix(1700000000, 0)
	lim := newRateLimiter()
	lim.nowFunc = func() time.Time { return now }
	lim.lastGC = now

	// 3/hr, burst 2: first 2 succeed, 3rd fails
	if !lim.allowPerHour("register_ip", "10.0.0.1", 3, 2) {
		t.Fatal("expected 1st request allowed")
	}
	if !lim.allowPerHour("register_ip", "10.0.0.1", 3, 2) {
		t.Fatal("expected 2nd request allowed")
	}
	if lim.allowPerHour("register_ip", "10.0.0.1", 3, 2) {
		t.Fatal("expected 3rd burst request denied")
	}

	// Advance 12 minutes (> old 10m GC threshold, < 20m refill for 1 token and < 45m eviction)
	// Trigger GC via a different IP so GC runs while 10.0.0.1's bucket is checked for retention.
	now = now.Add(12 * time.Minute)
	if !lim.allowPerHour("register_ip", "10.0.0.2", 3, 2) {
		t.Fatal("expected other IP allowed")
	}
	if _, ok := lim.buckets["register_ip:10.0.0.1"]; !ok {
		t.Fatal("expected hourly bucket to be retained after 12m (not evicted prematurely)")
	}
	// At 12m, 10.0.0.1 has refilled 12/60 * 3 = 0.6 tokens (< 1.0), so still denied!
	if lim.allowPerHour("register_ip", "10.0.0.1", 3, 2) {
		t.Fatal("expected 10.0.0.1 still rate-limited at 12m (0.6 tokens)")
	}

	// Advance another 9 minutes (total 21m > 20m needed for 1 token) -> 1 token available
	now = now.Add(9 * time.Minute)
	if !lim.allowPerHour("register_ip", "10.0.0.1", 3, 2) {
		t.Fatal("expected 10.0.0.1 allowed after 21m")
	}

	// Advance past eviction window (> 45m idle) -> bucket GC'd
	now = now.Add(60 * time.Minute)
	lim.allowPerHour("register_ip", "10.0.0.3", 3, 2)
	if _, ok := lim.buckets["register_ip:10.0.0.1"]; ok {
		t.Fatal("expected idle hourly bucket to be evicted after evictAfter elapsed")
	}
}

func TestManagementAntiSpamInviteQuotaAndAdminRoutes(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() {
		_ = app.ResetBootstrapState()
	})

	cfg := &config.Config{
		DataDir:            dir,
		AdminEmail:         "admin@toolbay.local",
		AdminPassword:      "test-password-123",
		Secret:             "0123456789abcdef0123456789abcdef",
		MaxToolsPerUser:    5,
		MaxVersionsPerTool: 3,
		RequireInviteCode:  false,
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, URLResolver{}))
	svc.ConfigureQuotas(cfg.MaxToolsPerUser, cfg.MaxVersionsPerTool, cfg.RequireInviteCode)
	authProvider := auth.NewProvider(app, "")
	signer := token.NewSigner(cfg.Secret)
	authProvider.SetSessionSigner(signer)

	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	RegisterManagementRoutes(router, svc, authProvider, signer, cfg)
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatalf("build mux: %v", err)
	}

	doReq := func(method, path, bearer, ip string, body any) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if ip != "" {
			req.Header.Set("X-Real-IP", ip)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. public/config must omit auth_pb_host and include new fields
	rec := doReq(http.MethodGet, "/api/toolbay/public/config", "", "1.1.1.1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public/config status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pubCfg map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &pubCfg); err != nil {
		t.Fatalf("unmarshal public/config: %v", err)
	}
	if _, exists := pubCfg["auth_pb_host"]; exists {
		t.Fatal("public/config must NOT expose auth_pb_host")
	}
	if pubCfg["default_max_tools"] != float64(5) || pubCfg["default_max_versions"] != float64(3) || pubCfg["require_invite"] != false {
		t.Fatalf("unexpected public/config values: %+v", pubCfg)
	}

	// 2. auth/challenge issues PoW when Turnstile is unconfigured
	rec = doReq(http.MethodGet, "/api/toolbay/auth/challenge", "", "1.1.1.1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("auth/challenge status=%d", rec.Code)
	}
	var chResp struct {
		Mode       string `json:"mode"`
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &chResp); err != nil {
		t.Fatalf("unmarshal challenge: %v", err)
	}
	if chResp.Mode != "pow" || chResp.Challenge == "" || chResp.Difficulty != 16 {
		t.Fatalf("unexpected challenge response: %+v", chResp)
	}

	// 3. Honeypot rejects with 400
	rec = doReq(http.MethodPost, "/api/toolbay/auth/register", "", "1.1.1.2", map[string]any{
		"email":    "bot@example.com",
		"password": "password123",
		"website":  "https://spam.example",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on honeypot trigger, got %d", rec.Code)
	}

	// 3b. Missing terms acceptance rejects with 400 without consuming PoW
	rec = doReq(http.MethodPost, "/api/toolbay/auth/register", "", "1.1.1.21", map[string]any{
		"email":          "no-terms@example.com",
		"password":       "password123",
		"pow_challenge":  chResp.Challenge,
		"pow_nonce":      solvePoWForTest(chResp.Challenge, chResp.Difficulty),
		"accepted_terms": false,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when terms not accepted, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 4. Valid PoW registration with accepted_terms=true succeeds (201) and stamps terms fields
	nonce := solvePoWForTest(chResp.Challenge, chResp.Difficulty)
	rec = doReq(http.MethodPost, "/api/toolbay/auth/register", "", "1.1.1.3", map[string]any{
		"email":            "alice@example.com",
		"password":         "password123",
		"password_confirm": "password123",
		"name":             "Alice",
		"pow_challenge":    chResp.Challenge,
		"pow_nonce":        nonce,
		"accepted_terms":   true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on valid register, got %d (%s)", rec.Code, rec.Body.String())
	}
	var regAuth auth.AuthResult
	if err := json.Unmarshal(rec.Body.Bytes(), &regAuth); err != nil {
		t.Fatalf("unmarshal register auth: %v", err)
	}
	profileRec, err := app.FindFirstRecordByFilter(schema.ColUserProfiles, "user_id = {:uid}", map[string]any{"uid": regAuth.User.ID})
	if err != nil || profileRec.GetString("terms_version") != service.CurrentTermsVersion || profileRec.GetString("terms_accepted_at") == "" {
		t.Fatalf("expected terms acceptance recorded on tb_user_profiles, err=%v rec=%v", err, profileRec)
	}

	// 5. /me for regular user returns quota and omits auth_pb_host
	rec = doReq(http.MethodGet, "/api/toolbay/me", regAuth.Token, "1.1.1.3", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status=%d", rec.Code)
	}
	var meUser map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &meUser)
	if _, exists := meUser["auth_pb_host"]; exists {
		t.Fatal("non-admin /me must NOT include auth_pb_host")
	}
	if meUser["quota"] == nil {
		t.Fatal("expected quota on /me")
	}

	// 6. Non-admin hitting /admin/settings returns 403
	rec = doReq(http.MethodGet, "/api/toolbay/admin/settings", regAuth.Token, "1.1.1.3", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin /admin/settings, got %d", rec.Code)
	}

	// 7. Admin login -> /me includes auth_pb_host -> /admin/invites + /admin/settings work
	rec = doReq(http.MethodPost, "/api/toolbay/auth/login", "", "1.1.1.4", map[string]string{
		"identity": cfg.AdminEmail,
		"password": cfg.AdminPassword,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login status=%d (%s)", rec.Code, rec.Body.String())
	}
	var adminAuth auth.AuthResult
	_ = json.Unmarshal(rec.Body.Bytes(), &adminAuth)

	rec = doReq(http.MethodGet, "/api/toolbay/me", adminAuth.Token, "1.1.1.4", nil)
	var meAdmin map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &meAdmin)
	if _, exists := meAdmin["auth_pb_host"]; !exists {
		t.Fatal("admin /me must include auth_pb_host")
	}

	// Create invite code & enable require_invite
	rec = doReq(http.MethodPost, "/api/toolbay/admin/invites", adminAuth.Token, "1.1.1.4", map[string]any{
		"note":     "VIP",
		"max_uses": 1,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invite status=%d (%s)", rec.Code, rec.Body.String())
	}
	var invResp struct {
		Item service.InviteCodeItem `json:"item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &invResp)
	if !strings.HasPrefix(invResp.Item.Code, "TB-") {
		t.Fatalf("expected auto-generated TB-XXXXXX code, got %q", invResp.Item.Code)
	}

	rec = doReq(http.MethodPatch, "/api/toolbay/admin/settings", adminAuth.Token, "1.1.1.4", map[string]any{
		"require_invite": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch settings status=%d (%s)", rec.Code, rec.Body.String())
	}

	// Registration without invite fails when require_invite=true
	rec = doReq(http.MethodGet, "/api/toolbay/auth/challenge", "", "1.1.1.5", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &chResp)
	nonce = solvePoWForTest(chResp.Challenge, chResp.Difficulty)
	rec = doReq(http.MethodPost, "/api/toolbay/auth/register", "", "1.1.1.5", map[string]any{
		"email":          "bob@example.com",
		"password":       "password123",
		"pow_challenge":  chResp.Challenge,
		"pow_nonce":      nonce,
		"accepted_terms": true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when invite required but missing, got %d", rec.Code)
	}

	// Registration with valid invite succeeds (note: previous PoW was not burned because invite validation failed before Register? Wait - PoW WAS consumed! Get fresh challenge!)
	rec = doReq(http.MethodGet, "/api/toolbay/auth/challenge", "", "1.1.1.5", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &chResp)
	nonce = solvePoWForTest(chResp.Challenge, chResp.Difficulty)
	rec = doReq(http.MethodPost, "/api/toolbay/auth/register", "", "1.1.1.5", map[string]any{
		"email":          "bob@example.com",
		"password":       "password123",
		"invite_code":    invResp.Item.Code,
		"pow_challenge":  chResp.Challenge,
		"pow_nonce":      nonce,
		"accepted_terms": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with valid invite, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Under invite-only mode, per-IP burst defaults to 8 (for shared office Wi-Fi); the 9th request from 1.1.1.5 hits 429.
	for i := 3; i <= 8; i++ {
		rec = doReq(http.MethodPost, "/api/toolbay/auth/register", "", "1.1.1.5", map[string]any{
			"email":    "charlie@example.com",
			"password": "password123",
		})
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("did not expect 429 on invite-mode request #%d (burst=8)", i)
		}
	}
	rec = doReq(http.MethodPost, "/api/toolbay/auth/register", "", "1.1.1.5", map[string]any{
		"email":    "charlie@example.com",
		"password": "password123",
	})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 9th invite-mode register from same IP, got %d", rec.Code)
	}
}

func TestClientIPAntiSpoofingAndRateLimiterHardCap(t *testing.T) {
	// 1. Behind local reverse proxy (127.0.0.1), attacker-prepended forged XFF must NOT override real right-most public IP.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.42")
	if got := ClientIP(req); got != "203.0.113.42" {
		t.Fatalf("ClientIP behind localhost proxy = %q, want 203.0.113.42", got)
	}

	// 2. Direct public connection (not via private/local proxy) must ignore forged XFF/X-Real-IP completely.
	directReq := httptest.NewRequest(http.MethodGet, "/", nil)
	directReq.RemoteAddr = "198.51.100.77:44321"
	directReq.Header.Set("X-Forwarded-For", "1.2.3.4")
	directReq.Header.Set("X-Real-IP", "5.6.7.8")
	if got := ClientIP(directReq); got != "198.51.100.77" {
		t.Fatalf("ClientIP on direct public peer = %q, want 198.51.100.77", got)
	}

	// 3. RateLimiter map must stay bounded under random-IP flood.
	lim := newRateLimiter()
	for i := 0; i < maxRateLimitBuckets+250; i++ {
		_ = lim.allow("flood", "ip-"+strconv.Itoa(i), 60, 1)
	}
	lim.mu.Lock()
	count := len(lim.buckets)
	lim.mu.Unlock()
	if count > maxRateLimitBuckets {
		t.Fatalf("rateLimiter buckets exceeded hard cap: got %d > %d", count, maxRateLimitBuckets)
	}
}

func TestTurnstilePoWFallbackAndRegisterLimitProfiles(t *testing.T) {
	// Open mode defaults vs invite mode defaults vs explicit config overrides.
	ipR, ipB, gR, gB := resolveRegisterRateLimits(nil, false)
	if ipR != 3 || ipB != 2 || gR != 20 || gB != 8 {
		t.Fatalf("unexpected open register limits: %d/%d %d/%d", ipR, ipB, gR, gB)
	}
	ipR, ipB, gR, gB = resolveRegisterRateLimits(nil, true)
	if ipR != 15 || ipB != 8 || gR != 120 || gB != 40 {
		t.Fatalf("unexpected invite register limits: %d/%d %d/%d", ipR, ipB, gR, gB)
	}
	overrideCfg := &config.Config{RegisterIPPerHour: 25, RegisterIPBurst: 10, RegisterGlobalPerHour: 300, RegisterGlobalBurst: 60}
	ipR, ipB, gR, gB = resolveRegisterRateLimits(overrideCfg, false)
	if ipR != 25 || ipB != 10 || gR != 300 || gB != 60 {
		t.Fatalf("unexpected overridden register limits: %d/%d %d/%d", ipR, ipB, gR, gB)
	}

	// Verify Turnstile-enabled server accepts ?mode=pow fallback for mobile/WeChat clients where Turnstile script is blocked.
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:            dir,
		AdminEmail:         "admin@toolbay.local",
		AdminPassword:      "test-password-123",
		Secret:             "0123456789abcdef0123456789abcdef",
		TurnstileSiteKey:   "site-key-test",
		TurnstileSecretKey: "secret-key-test",
		MaxToolsPerUser:    1,
		MaxVersionsPerTool: 3,
		RequireInviteCode:  false,
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, URLResolver{}))
	svc.ConfigureQuotas(cfg.MaxToolsPerUser, cfg.MaxVersionsPerTool, cfg.RequireInviteCode)
	authProvider := auth.NewProvider(app, "")
	signer := token.NewSigner(cfg.Secret)
	authProvider.SetSessionSigner(signer)
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	RegisterManagementRoutes(r, svc, authProvider, signer, cfg)
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatalf("build mux: %v", err)
	}

	// Default challenge returns turnstile; ?mode=pow returns PoW challenge.
	reqDefault := httptest.NewRequest(http.MethodGet, "/api/toolbay/auth/challenge", nil)
	recDefault := httptest.NewRecorder()
	mux.ServeHTTP(recDefault, reqDefault)
	if !strings.Contains(recDefault.Body.String(), `"mode":"turnstile"`) {
		t.Fatalf("expected turnstile challenge by default, got %s", recDefault.Body.String())
	}

	reqPow := httptest.NewRequest(http.MethodGet, "/api/toolbay/auth/challenge?mode=pow", nil)
	recPow := httptest.NewRecorder()
	mux.ServeHTTP(recPow, reqPow)
	var chResp struct {
		Mode       string `json:"mode"`
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	if err := json.Unmarshal(recPow.Body.Bytes(), &chResp); err != nil || chResp.Mode != "pow" || chResp.Challenge == "" {
		t.Fatalf("expected pow fallback challenge, got status=%d body=%s", recPow.Code, recPow.Body.String())
	}

	// Submitting valid PoW registers cleanly even though Turnstile is configured.
	payload, _ := json.Marshal(map[string]any{
		"email":            "wechat-user@example.com",
		"password":         "password123",
		"password_confirm": "password123",
		"name":             "WeChat Reader",
		"pow_challenge":    chResp.Challenge,
		"pow_nonce":        solvePoWForTest(chResp.Challenge, chResp.Difficulty),
		"accepted_terms":   true,
	})
	reqReg := httptest.NewRequest(http.MethodPost, "/api/toolbay/auth/register", bytes.NewReader(payload))
	reqReg.Header.Set("Content-Type", "application/json")
	reqReg.Header.Set("X-Real-IP", "203.0.113.88")
	recReg := httptest.NewRecorder()
	mux.ServeHTTP(recReg, reqReg)
	if recReg.Code != http.StatusCreated {
		t.Fatalf("expected 201 via PoW fallback when Turnstile enabled, got %d: %s", recReg.Code, recReg.Body.String())
	}
}
