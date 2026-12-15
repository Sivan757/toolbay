package service

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/secretbox"
	"github.com/Sivan757/toolbay/internal/token"
)

func testSignES384(t *testing.T, priv *ecdsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdr, _ := json.Marshal(map[string]string{"alg": "ES384", "typ": "JWT", "kid": kid})
	pay, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pay)
	h := crypto.SHA384.New()
	_, _ = h.Write([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, priv, h.Sum(nil))
	if err != nil {
		t.Fatalf("ecdsa.Sign: %v", err)
	}
	pad := func(n *big.Int) []byte {
		b := n.Bytes()
		if len(b) >= 48 {
			return b[len(b)-48:]
		}
		out := make([]byte, 48)
		copy(out[48-len(b):], b)
		return out
	}
	sig := append(pad(r), pad(s)...)
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestOIDCBootstrapEncryptionMaskingAndEndToEndFlow(t *testing.T) {
	svc := newTestService(t)
	const secret = "0123456789abcdef0123456789abcdef"

	p384Key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatalf("generate P-384 key: %v", err)
	}
	pad48 := func(n *big.Int) string {
		b := n.Bytes()
		out := make([]byte, 48)
		copy(out[48-len(b):], b)
		return base64.RawURLEncoding.EncodeToString(out)
	}

	var (
		srvURL      string
		nextSub     = "logto_social_sub_1"
		nextEmail   = ""
		nextVerif   = false
		nextName    = "飞书同学"
		nextHandle  = "feishu_user"
		nextPicture = "https://cdn.feishu.cn/avatar/u1.png"
		nextRoles   = []string{}
		lastNonce   string
	)

	mockIDP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oidc/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                srvURL + "/oidc",
				"authorization_endpoint":                srvURL + "/oidc/auth",
				"token_endpoint":                        srvURL + "/oidc/token",
				"userinfo_endpoint":                     srvURL + "/oidc/me",
				"jwks_uri":                              srvURL + "/oidc/jwks",
				"id_token_signing_alg_values_supported": []string{"ES384"},
			})
		case "/oidc/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []any{
					map[string]string{
						"kty": "EC", "use": "sig", "alg": "ES384", "kid": "k1", "crv": "P-384",
						"x": pad48(p384Key.PublicKey.X),
						"y": pad48(p384Key.PublicKey.Y),
					},
				},
			})
		case "/oidc/token":
			_ = r.ParseForm()
			if r.FormValue("client_secret") != "logto-super-secret-9988" {
				http.Error(w, "wrong client_secret", http.StatusUnauthorized)
				return
			}
			idTok := testSignES384(t, p384Key, "k1", map[string]any{
				"iss":   srvURL + "/oidc",
				"sub":   nextSub,
				"aud":   "logto_cid_1",
				"nonce": lastNonce,
				"exp":   time.Now().Add(5 * time.Minute).Unix(),
			})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "at_1",
				"id_token":     idTok,
			})
		case "/oidc/me":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":            nextSub,
				"name":           nextName,
				"username":       nextHandle,
				"picture":        nextPicture,
				"email":          nextEmail,
				"email_verified": nextVerif,
				"roles":          nextRoles,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockIDP.Close()
	srvURL = mockIDP.URL

	cfg := &config.Config{
		Secret:            secret,
		StudioURL:         "https://toolbay.platform.zealwon.com",
		OIDCSlug:          "logto",
		OIDCName:          "飞书 / 公司统一登录",
		OIDCType:          "oidc",
		OIDCIssuer:        srvURL + "/oidc",
		OIDCClientID:      "logto_cid_1",
		OIDCClientSecret:  "logto-super-secret-9988",
		OIDCScopes:        "openid profile email",
		OIDCAutoRegister:  true,
		OIDCAutoLinkEmail: true,
		OIDCAdminEmails:   []string{"boss@zealwon.com"},
		OIDCAdminRoles:    []string{"toolbay_admin"},
		SessionTTLHours:   168,
	}
	if err := svc.BootstrapOIDCProviders(cfg); err != nil {
		t.Fatalf("BootstrapOIDCProviders: %v", err)
	}

	// Verify secret is AES-256-GCM encrypted in DB and masked in Admin DTO.
	rawRec, err := svc.App().FindFirstRecordByFilter(schema.ColOIDCProviders, "slug = 'logto'")
	if err != nil {
		t.Fatalf("find logto provider: %v", err)
	}
	if !secretbox.IsEncrypted(rawRec.GetString("client_secret_enc")) {
		t.Fatalf("expected enc:v1: encrypted client_secret_enc, got %q", rawRec.GetString("client_secret_enc"))
	}
	adminList, err := svc.ListAdminOIDCProviders(cfg.StudioURL)
	if err != nil || len(adminList) != 1 {
		t.Fatalf("ListAdminOIDCProviders: %+v err=%v", adminList, err)
	}
	if !adminList[0].HasClientSecret || adminList[0].ClientSecretPreview != "••••9988" || adminList[0].CallbackURL != "https://toolbay.platform.zealwon.com/api/toolbay/auth/oidc/logto/callback" {
		t.Fatalf("unexpected admin provider DTO: %+v", adminList[0])
	}

	// PATCH omitting client_secret MUST preserve original encrypted secret.
	updatedName := "公司统一登录 (Logto)"
	updatedDTO, err := svc.UpdateOIDCProvider(adminList[0].ID, UpsertOIDCProviderInput{Name: &updatedName}, cfg.StudioURL)
	if err != nil {
		t.Fatalf("UpdateOIDCProvider: %v", err)
	}
	if updatedDTO.ClientSecretPreview != "••••9988" || updatedDTO.Source != "db" {
		t.Fatalf("expected preserved secret & source=db, got %+v", updatedDTO)
	}

	// Re-running BootstrapOIDCProviders must NOT clobber admin-edited DB provider.
	cfg.OIDCName = "Should Not Overwrite DB"
	if err := svc.BootstrapOIDCProviders(cfg); err != nil {
		t.Fatalf("second BootstrapOIDCProviders: %v", err)
	}
	pubList, err := svc.ListPublicOIDCProviders()
	if err != nil || len(pubList) != 1 || pubList[0].Name != updatedName {
		t.Fatalf("expected DB-edited provider name preserved, got %+v err=%v", pubList, err)
	}

	// 1. Full social login with EMPTY email + avatar + open-redirect sanitization + Studio Session JWT.
	signer := token.NewSigner(secret)
	authProvider := auth.NewProvider(svc.App(), "")
	authProvider.SetSessionSigner(signer)

	authURLStr, cookieTok, err := svc.StartOIDCLogin(context.Background(), "logto", cfg.StudioURL, "/oauth/sandbox?slug=meal")
	if err != nil {
		t.Fatalf("StartOIDCLogin: %v", err)
	}
	u, _ := url.Parse(authURLStr)
	state := u.Query().Get("state")
	lastNonce = u.Query().Get("nonce")

	// Cookie mismatch must fail and consume state.
	if _, _, err := svc.CompleteOIDCCallback(context.Background(), "logto", "c1", state, "wrong-cookie", signer); err == nil {
		t.Fatal("expected mismatched cookie to fail")
	}
	// Replaying consumed state must fail even with correct cookie.
	if _, _, err := svc.CompleteOIDCCallback(context.Background(), "logto", "c1", state, cookieTok, signer); err == nil {
		t.Fatal("expected consumed state replay to fail")
	}

	// Fresh login succeeds for empty-email social user.
	authURLStr, cookieTok, err = svc.StartOIDCLogin(context.Background(), "logto", cfg.StudioURL, "/oauth/sandbox?slug=meal")
	if err != nil {
		t.Fatalf("StartOIDCLogin 2: %v", err)
	}
	u, _ = url.Parse(authURLStr)
	state = u.Query().Get("state")
	lastNonce = u.Query().Get("nonce")

	exCode, retTo, err := svc.CompleteOIDCCallback(context.Background(), "logto", "c2", state, cookieTok, signer)
	if err != nil {
		t.Fatalf("CompleteOIDCCallback: %v", err)
	}
	if retTo != "/oauth/sandbox?slug=meal" {
		t.Fatalf("expected return_to preserved, got %q", retTo)
	}

	exRes, err := svc.ConsumeOIDCExchangeCode(exCode)
	if err != nil {
		t.Fatalf("ConsumeOIDCExchangeCode: %v", err)
	}
	// Single-use exchange code must reject replay.
	if _, err := svc.ConsumeOIDCExchangeCode(exCode); err == nil {
		t.Fatal("expected one-time exchange code replay to fail")
	}
	if !strings.HasPrefix(exRes.User.ID, "usr_") || len(exRes.User.ID) != 19 || exRes.User.Email != "" || exRes.User.Avatar != nextPicture || exRes.User.IsAdmin {
		t.Fatalf("unexpected provisioned social user: %+v", exRes.User)
	}

	// Studio Session JWT verifies via auth.Provider and includes avatar + personal workspace.
	verifiedActor, err := authProvider.VerifyJWT(context.Background(), exRes.Token)
	if err != nil {
		t.Fatalf("VerifyJWT Studio Session: %v", err)
	}
	if verifiedActor.ID != exRes.User.ID || verifiedActor.Avatar != nextPicture {
		t.Fatalf("unexpected verified actor: %+v", verifiedActor)
	}
	wsList, err := svc.ListWorkspaces(verifiedActor, false)
	if err != nil || len(wsList) != 1 || wsList[0].Kind != WorkspaceKindPersonal {
		t.Fatalf("expected auto-created personal workspace, got %+v err=%v", wsList, err)
	}

	// Verify Visitor Auth avatar passthrough using signer.
	vCode, err := signer.IssueVisitorCode("meal", verifiedActor.ID, verifiedActor.Name, verifiedActor.Handle, verifiedActor.Avatar, time.Minute)
	if err != nil {
		t.Fatalf("IssueVisitorCode: %v", err)
	}
	vClaims, err := signer.VerifyVisitorCode(vCode, "meal")
	if err != nil || vClaims.Avatar != nextPicture {
		t.Fatalf("expected avatar passthrough in visitor claims, got %+v err=%v", vClaims, err)
	}

	// 2. Unverified email MUST NOT auto-link to an existing account; verified email MUST auto-link.
	existingActor := &auth.Actor{ID: "u_existing_1", Email: "boss@zealwon.com", Name: "Boss Existing", Role: "user"}
	if _, err := svc.EnsureUserProfile(existingActor, ""); err != nil {
		t.Fatalf("EnsureUserProfile existing: %v", err)
	}

	// Attempt login with UNVERIFIED boss@zealwon.com -> must NOT link to u_existing_1 and must NOT grant admin!
	nextSub = "logto_attacker_sub"
	nextEmail = "boss@zealwon.com"
	nextVerif = false
	nextName = "Unverified Attacker"
	nextRoles = nil
	authURLStr, cookieTok, _ = svc.StartOIDCLogin(context.Background(), "logto", cfg.StudioURL, "//evil.com/phish")
	u, _ = url.Parse(authURLStr)
	state = u.Query().Get("state")
	lastNonce = u.Query().Get("nonce")
	exCode2, retTo2, err := svc.CompleteOIDCCallback(context.Background(), "logto", "c3", state, cookieTok, signer)
	if err != nil {
		t.Fatalf("CompleteOIDCCallback unverified: %v", err)
	}
	if retTo2 != "/" {
		t.Fatalf("expected open-redirect //evil.com sanitized to /, got %q", retTo2)
	}
	exRes2, _ := svc.ConsumeOIDCExchangeCode(exCode2)
	if exRes2.User.ID == existingActor.ID || exRes2.User.IsAdmin {
		t.Fatalf("SECURITY VIOLATION: unverified email auto-linked or escalated admin: %+v", exRes2.User)
	}

	// Login with VERIFIED boss@zealwon.com -> MUST link to existingActor (NOT the unverified attacker) and grant platform_admin via admin_emails!
	nextSub = "logto_boss_sub"
	nextEmail = "Boss@Zealwon.com"
	nextVerif = true
	nextName = "Boss Real"
	authURLStr, cookieTok, _ = svc.StartOIDCLogin(context.Background(), "logto", cfg.StudioURL, "/console")
	u, _ = url.Parse(authURLStr)
	state = u.Query().Get("state")
	lastNonce = u.Query().Get("nonce")
	exCode3, _, err := svc.CompleteOIDCCallback(context.Background(), "logto", "c4", state, cookieTok, signer)
	if err != nil {
		t.Fatalf("CompleteOIDCCallback verified boss: %v", err)
	}
	exRes3, _ := svc.ConsumeOIDCExchangeCode(exCode3)
	if exRes3.User.ID != existingActor.ID || !exRes3.User.IsAdmin || exRes3.User.Role != "admin" {
		t.Fatalf("expected verified email auto-link + admin grant to %s, got %+v", existingActor.ID, exRes3.User)
	}

	// Role-based admin mapping (`admin_roles: ["toolbay_admin"]`) with empty email.
	nextSub = "logto_role_admin_sub"
	nextEmail = ""
	nextVerif = false
	nextName = "Role Admin"
	nextRoles = []string{"toolbay_admin"}
	authURLStr, cookieTok, _ = svc.StartOIDCLogin(context.Background(), "logto", cfg.StudioURL, "/")
	u, _ = url.Parse(authURLStr)
	state = u.Query().Get("state")
	lastNonce = u.Query().Get("nonce")
	exCode4, _, err := svc.CompleteOIDCCallback(context.Background(), "logto", "c5", state, cookieTok, signer)
	if err != nil {
		t.Fatalf("CompleteOIDCCallback role admin: %v", err)
	}
	exRes4, _ := svc.ConsumeOIDCExchangeCode(exCode4)
	if !exRes4.User.IsAdmin {
		t.Fatalf("expected admin_roles claim to grant admin, got %+v", exRes4.User)
	}

	// Disabling auto_register rejects brand-new unknown users.
	autoRegFalse := false
	if _, err := svc.UpdateOIDCProvider(adminList[0].ID, UpsertOIDCProviderInput{AutoRegister: &autoRegFalse}, cfg.StudioURL); err != nil {
		t.Fatalf("disable auto_register: %v", err)
	}
	nextSub = "logto_brand_new_blocked"
	nextEmail = ""
	nextRoles = nil
	authURLStr, cookieTok, _ = svc.StartOIDCLogin(context.Background(), "logto", cfg.StudioURL, "/")
	u, _ = url.Parse(authURLStr)
	state = u.Query().Get("state")
	lastNonce = u.Query().Get("nonce")
	if _, _, err := svc.CompleteOIDCCallback(context.Background(), "logto", "c6", state, cookieTok, signer); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when auto_register=false, got %v", err)
	}

	// Verify ListExternalIdentities returns linked identity for verified boss user.
	identities, err := svc.ListExternalIdentities(&exRes3.User)
	if err != nil || len(identities) != 1 || identities[0].ProviderSlug != "logto" || identities[0].Subject != "logto_boss_sub" {
		t.Fatalf("unexpected external identities: %+v err=%v", identities, err)
	}

	// Verify TestOIDCProvider reports live discovered endpoints & JWKS key count.
	testRes, err := svc.TestOIDCProvider(context.Background(), adminList[0].ID)
	if err != nil || !testRes.OK || testRes.KeyCount != 1 || testRes.Endpoints["userinfo_endpoint"] != srvURL+"/oidc/me" {
		t.Fatalf("unexpected TestOIDCProvider result: %+v err=%v", testRes, err)
	}

	// Verify multi-provider JSON bootstrap (adding a Feishu provider alongside Logto).
	multiCfg := &config.Config{
		Secret: secret,
		OIDCProvidersJSON: `[{
			"slug": "feishu",
			"name": "飞书登录",
			"provider_type": "feishu",
			"client_id": "cli_fs_1",
			"client_secret": "fs_sec_5678",
			"auto_register": true,
			"auto_link_email": true,
			"display_order": 2
		}]`,
	}
	if err := svc.BootstrapOIDCProviders(multiCfg); err != nil {
		t.Fatalf("BootstrapOIDCProviders multi JSON: %v", err)
	}
	pubAfterMulti, err := svc.ListPublicOIDCProviders()
	if err != nil || len(pubAfterMulti) != 2 {
		t.Fatalf("expected 2 public providers after multi bootstrap, got %+v err=%v", pubAfterMulti, err)
	}

	// Delete provider cleans up both provider and bound external identities.
	if err := svc.DeleteOIDCProvider(adminList[0].ID); err != nil {
		t.Fatalf("DeleteOIDCProvider: %v", err)
	}
	identitiesAfterDel, err := svc.ListExternalIdentities(&exRes3.User)
	if err != nil || len(identitiesAfterDel) != 0 {
		t.Fatalf("expected external identities removed on provider delete, got %+v err=%v", identitiesAfterDel, err)
	}
}

func TestConfigOIDCAndNotifyTickClamping(t *testing.T) {
	t.Setenv("TOOLBAY_DATA_DIR", t.TempDir())
	t.Setenv("TOOLBAY_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("TOOLBAY_STUDIO_URL", "https://toolbay.platform.zealwon.com/")
	t.Setenv("TOOLBAY_OIDC_SLUG", "LOGTO")
	t.Setenv("TOOLBAY_OIDC_NAME", "飞书 / 公司统一登录")
	t.Setenv("TOOLBAY_OIDC_TYPE", "OIDC")
	t.Setenv("TOOLBAY_OIDC_ISSUER", "https://logto.dev.kapukapu.cn/oidc/")
	t.Setenv("TOOLBAY_OIDC_CLIENT_ID", "cid_1")
	t.Setenv("TOOLBAY_OIDC_CLIENT_SECRET", "sec_1")
	t.Setenv("TOOLBAY_OIDC_ADMIN_EMAILS", "Admin@Zealwon.com, ops@zealwon.com")
	t.Setenv("TOOLBAY_OIDC_ADMIN_ROLES", "platform_admin, superadmin")
	t.Setenv("TOOLBAY_DISABLE_PASSWORD_LOGIN", "true")
	t.Setenv("TOOLBAY_SESSION_TTL_HOURS", "72")
	t.Setenv("TOOLBAY_NOTIFY_TICK_SECONDS", "2")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.StudioURL != "https://toolbay.platform.zealwon.com" ||
		cfg.OIDCSlug != "logto" ||
		cfg.OIDCType != "oidc" ||
		cfg.OIDCIssuer != "https://logto.dev.kapukapu.cn/oidc" ||
		!cfg.DisablePasswordLogin ||
		cfg.SessionTTLHours != 72 ||
		cfg.NotifyTickSeconds != 5 {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
	if len(cfg.OIDCAdminEmails) != 2 || cfg.OIDCAdminEmails[0] != "admin@zealwon.com" {
		t.Fatalf("unexpected OIDCAdminEmails: %v", cfg.OIDCAdminEmails)
	}
	if len(cfg.OIDCAdminRoles) != 2 || cfg.OIDCAdminRoles[0] != "platform_admin" {
		t.Fatalf("unexpected OIDCAdminRoles: %v", cfg.OIDCAdminRoles)
	}

	t.Setenv("TOOLBAY_NOTIFY_TICK_SECONDS", "120")
	cfgHigh, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load high tick: %v", err)
	}
	if cfgHigh.NotifyTickSeconds != 60 {
		t.Fatalf("expected NotifyTickSeconds clamped to 60, got %d", cfgHigh.NotifyTickSeconds)
	}
}

func TestSanitizeReturnTo(t *testing.T) {
	cases := map[string]string{
		"":                       "/",
		"/":                      "/",
		"/console":               "/console",
		"/oauth/sandbox?slug=a":  "/oauth/sandbox?slug=a",
		"//evil.com/path":        "/",
		"https://evil.com/path":  "/",
		"/\\evil.com":            "/",
		"/api/toolbay/me":        "/",
		"/API/toolbay/auth/oidc": "/",
		"/console\r\nSet-Cookie": "/",
	}
	for in, want := range cases {
		if got := SanitizeReturnTo(in); got != want {
			t.Errorf("SanitizeReturnTo(%q) = %q, want %q", in, got, want)
		}
	}
}
