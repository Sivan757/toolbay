package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func b64url(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func padBigInt(n *big.Int, size int) []byte {
	b := n.Bytes()
	if len(b) >= size {
		return b[len(b)-size:]
	}
	out := make([]byte, size)
	copy(out[size-len(b):], b)
	return out
}

func signECDSAJWT(t *testing.T, priv *ecdsa.PrivateKey, alg, kid string, claims map[string]any) string {
	t.Helper()
	var (
		hasher  crypto.Hash
		keySize int
	)
	switch alg {
	case "ES256":
		hasher = crypto.SHA256
		keySize = 32
	case "ES384":
		hasher = crypto.SHA384
		keySize = 48
	case "ES512":
		hasher = crypto.SHA512
		keySize = 66
	default:
		t.Fatalf("unsupported test alg %s", alg)
	}

	hdr, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kid})
	pay, _ := json.Marshal(claims)
	input := b64url(hdr) + "." + b64url(pay)

	h := hasher.New()
	_, _ = h.Write([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, priv, h.Sum(nil))
	if err != nil {
		t.Fatalf("ecdsa.Sign: %v", err)
	}
	sig := append(padBigInt(r, keySize), padBigInt(s, keySize)...)
	return input + "." + b64url(sig)
}

func ecJWK(pub *ecdsa.PublicKey, alg, kid, crv string, keySize int) map[string]string {
	return map[string]string{
		"kty": "EC",
		"use": "sig",
		"alg": alg,
		"kid": kid,
		"crv": crv,
		"x":   b64url(padBigInt(pub.X, keySize)),
		"y":   b64url(padBigInt(pub.Y, keySize)),
	}
}

func signRSAJWT(t *testing.T, priv *rsa.PrivateKey, alg, kid string, claims map[string]any) string {
	t.Helper()
	var hasher crypto.Hash
	switch alg {
	case "RS256":
		hasher = crypto.SHA256
	case "RS384":
		hasher = crypto.SHA384
	case "RS512":
		hasher = crypto.SHA512
	default:
		t.Fatalf("unsupported RSA alg %s", alg)
	}
	hdr, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kid})
	pay, _ := json.Marshal(claims)
	input := b64url(hdr) + "." + b64url(pay)

	h := hasher.New()
	_, _ = h.Write([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, hasher, h.Sum(nil))
	if err != nil {
		t.Fatalf("rsa.SignPKCS1v15: %v", err)
	}
	return input + "." + b64url(sig)
}

func rsaJWK(pub *rsa.PublicKey, alg, kid string) map[string]string {
	return map[string]string{
		"kty": "RSA",
		"use": "sig",
		"alg": alg,
		"kid": kid,
		"n":   b64url(pub.N.Bytes()),
		"e":   b64url(big.NewInt(int64(pub.E)).Bytes()),
	}
}

func signEdDSAJWT(t *testing.T, priv ed25519.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdr, _ := json.Marshal(map[string]string{"alg": "EdDSA", "typ": "JWT", "kid": kid})
	pay, _ := json.Marshal(claims)
	input := b64url(hdr) + "." + b64url(pay)
	sig := ed25519.Sign(priv, []byte(input))
	return input + "." + b64url(sig)
}

func TestOIDCLogtoES384DynamicDiscoveryAndEmptyEmailSocialUser(t *testing.T) {
	// Simulate live Logto constraints: ES384-only (P-384), non-standard userinfo_endpoint (/oidc/me),
	// loopback/private IP allowed for platform OIDC, PKCE S256, nonce check, empty-email social user.
	p384Key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatalf("generate P-384 key: %v", err)
	}

	const (
		clientID     = "toolbay_logto_client"
		clientSecret = "toolbay_logto_secret_xyz"
		redirectURI  = "https://toolbay.platform.zealwon.com/api/toolbay/auth/oidc/logto/callback"
		expectedCode = "auth_code_12345"
		nonce        = "nonce_xyz_999"
	)
	verifier := "pkce_verifier_secret_0123456789abcdef0123456789"
	expectedChallenge := PKCEChallengeS256(verifier)

	var (
		userInfoCalled atomic.Bool
		srvURL         string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oidc/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                srvURL + "/oidc",
				"authorization_endpoint":                srvURL + "/oidc/auth",
				"token_endpoint":                        srvURL + "/oidc/token",
				"userinfo_endpoint":                     srvURL + "/oidc/me", // Logto non-standard userinfo path
				"jwks_uri":                              srvURL + "/oidc/jwks",
				"end_session_endpoint":                  srvURL + "/oidc/session/end",
				"id_token_signing_alg_values_supported": []string{"ES384"},
				"code_challenge_methods_supported":      []string{"S256"},
			})
		case "/oidc/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []any{ecJWK(&p384Key.PublicKey, "ES384", "logto-es384-k1", "P-384", 48)},
			})
		case "/oidc/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			if r.FormValue("code") != expectedCode || r.FormValue("redirect_uri") != redirectURI {
				http.Error(w, "invalid code/redirect_uri", http.StatusBadRequest)
				return
			}
			if r.FormValue("client_id") != clientID || r.FormValue("client_secret") != clientSecret {
				http.Error(w, "invalid client credentials", http.StatusUnauthorized)
				return
			}
			if PKCEChallengeS256(r.FormValue("code_verifier")) != expectedChallenge {
				http.Error(w, "pkce mismatch", http.StatusBadRequest)
				return
			}
			idTok := signECDSAJWT(t, p384Key, "ES384", "logto-es384-k1", map[string]any{
				"iss":   srvURL + "/oidc",
				"sub":   "logto_sub_feishu_01",
				"aud":   clientID,
				"nonce": nonce,
				"iat":   time.Now().Unix(),
				"exp":   time.Now().Add(10 * time.Minute).Unix(),
			})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "logto_at_01",
				"token_type":   "Bearer",
				"id_token":     idTok,
			})
		case "/oidc/me":
			userInfoCalled.Store(true)
			if r.Header.Get("Authorization") != "Bearer logto_at_01" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			// Social-only user with EMPTY email, avatar picture, username, and roles.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":      "logto_sub_feishu_01",
				"name":     "飞书用户张三",
				"username": "zhangsan_fs",
				"picture":  "https://s1-imfile.feishucdn.com/avatar/zhangsan.png",
				"email":    "",
				"roles":    []string{"platform_admin"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	// Default NewOIDCClient must reach 127.0.0.1 (non-SSRF-blocked platform IdP client).
	client := NewOIDCClient(nil)
	cfg := OIDCProviderConfig{
		Slug:         "logto",
		Name:         "飞书 / 公司统一登录",
		ProviderType: OIDCProviderTypeGeneric,
		IssuerURL:    srvURL + "/oidc",
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes:       "openid profile email",
	}

	// Verify BuildAuthorizationURL uses discovery authorization_endpoint and PKCE S256 + state + nonce.
	authURLStr, err := client.BuildAuthorizationURL(context.Background(), cfg, redirectURI, "st_1", nonce, expectedChallenge)
	if err != nil {
		t.Fatalf("BuildAuthorizationURL: %v", err)
	}
	parsedAuth, err := url.Parse(authURLStr)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	if parsedAuth.Path != "/oidc/auth" {
		t.Fatalf("expected discovery auth path /oidc/auth, got %s", parsedAuth.Path)
	}
	q := parsedAuth.Query()
	if q.Get("code_challenge") != expectedChallenge || q.Get("code_challenge_method") != "S256" || q.Get("state") != "st_1" || q.Get("nonce") != nonce || q.Get("redirect_uri") != redirectURI {
		t.Fatalf("unexpected authorize query params: %v", q)
	}

	// Verify ExchangeAndVerify succeeds with ES384 ID token + /oidc/me userinfo + empty email.
	profile, err := client.ExchangeAndVerify(context.Background(), cfg, expectedCode, redirectURI, verifier, nonce)
	if err != nil {
		t.Fatalf("ExchangeAndVerify: %v", err)
	}
	if !userInfoCalled.Load() {
		t.Fatal("expected dynamic userinfo_endpoint /oidc/me to be called")
	}
	if profile.Subject != "logto_sub_feishu_01" || profile.Name != "飞书用户张三" || profile.Handle != "zhangsan_fs" || profile.AvatarURL != "https://s1-imfile.feishucdn.com/avatar/zhangsan.png" {
		t.Fatalf("unexpected profile: %+v", profile)
	}
	if profile.Email != "" || profile.EmailVerified {
		t.Fatalf("expected empty unverified email for social user, got %q verified=%v", profile.Email, profile.EmailVerified)
	}
	if len(profile.Roles) != 1 || profile.Roles[0] != "platform_admin" {
		t.Fatalf("expected roles=[platform_admin], got %v", profile.Roles)
	}

	// Verify TestProvider reports discovered endpoints & key count.
	testRes := client.TestProvider(context.Background(), cfg)
	if !testRes.OK || testRes.KeyCount != 1 || testRes.Endpoints["userinfo_endpoint"] != srvURL+"/oidc/me" || testRes.Endpoints["end_session_endpoint"] != srvURL+"/oidc/session/end" {
		t.Fatalf("unexpected TestProvider result: %+v", testRes)
	}
}

func TestOIDCJWKSMultiAlgorithmAndSecurityRejections(t *testing.T) {
	p256Key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p384Key, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	p521Key, _ := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	edPub, edPriv, _ := ed25519.GenerateKey(rand.Reader)

	var rotated atomic.Bool
	var jwksHits atomic.Int32
	p384Rotated, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jwksHits.Add(1)
		keys := []any{
			ecJWK(&p256Key.PublicKey, "ES256", "k-es256", "P-256", 32),
			ecJWK(&p384Key.PublicKey, "ES384", "k-es384", "P-384", 48),
			ecJWK(&p521Key.PublicKey, "ES512", "k-es512", "P-521", 66),
			rsaJWK(&rsaKey.PublicKey, "RS256", "k-rs256"),
			map[string]string{"kty": "OKP", "use": "sig", "alg": "EdDSA", "kid": "k-eddsa", "crv": "Ed25519", "x": b64url(edPub)},
		}
		if rotated.Load() {
			keys = append(keys, ecJWK(&p384Rotated.PublicKey, "ES384", "k-es384-v2", "P-384", 48))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	defer srv.Close()

	client := NewOIDCClient(srv.Client())
	now := time.Now()
	baseClaims := func() map[string]any {
		return map[string]any{
			"iss":   "https://idp.example.com",
			"sub":   "user_42",
			"aud":   []string{"app_1", "app_2"},
			"azp":   "app_1",
			"nonce": "n_ok",
			"exp":   now.Add(5 * time.Minute).Unix(),
		}
	}

	// Verify all required asymmetric algorithms pass.
	validTokens := map[string]string{
		"ES256": signECDSAJWT(t, p256Key, "ES256", "k-es256", baseClaims()),
		"ES384": signECDSAJWT(t, p384Key, "ES384", "k-es384", baseClaims()),
		"ES512": signECDSAJWT(t, p521Key, "ES512", "k-es512", baseClaims()),
		"RS256": signRSAJWT(t, rsaKey, "RS256", "k-rs256", baseClaims()),
		"EdDSA": signEdDSAJWT(t, edPriv, "k-eddsa", baseClaims()),
	}
	for alg, tok := range validTokens {
		if _, err := client.VerifyIDToken(context.Background(), tok, srv.URL, "https://idp.example.com", "app_1", "n_ok", now); err != nil {
			t.Fatalf("expected %s token to verify, got err: %v", alg, err)
		}
	}

	// Reject alg=none attack.
	noneHdr, _ := json.Marshal(map[string]string{"alg": "none", "typ": "JWT"})
	payRaw, _ := json.Marshal(baseClaims())
	noneTok := b64url(noneHdr) + "." + b64url(payRaw) + "."
	if _, err := client.VerifyIDToken(context.Background(), noneTok, srv.URL, "https://idp.example.com", "app_1", "n_ok", now); err == nil {
		t.Fatal("expected alg=none to be rejected")
	}

	// Reject HS256 symmetric algorithm confusion attack.
	hsHdr, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT", "kid": "k-rs256"})
	hsInput := b64url(hsHdr) + "." + b64url(payRaw)
	mac := hmac.New(sha256.New, []byte("public-key-as-hmac-secret"))
	_, _ = mac.Write([]byte(hsInput))
	hsTok := hsInput + "." + b64url(mac.Sum(nil))
	if _, err := client.VerifyIDToken(context.Background(), hsTok, srv.URL, "https://idp.example.com", "app_1", "n_ok", now); err == nil {
		t.Fatal("expected HS256 algorithm confusion to be rejected")
	}

	// Reject wrong nonce, wrong audience, wrong issuer, and expired token.
	es384Tok := validTokens["ES384"]
	if _, err := client.VerifyIDToken(context.Background(), es384Tok, srv.URL, "https://idp.example.com", "app_1", "wrong_nonce", now); err == nil {
		t.Fatal("expected wrong nonce to fail")
	}
	if _, err := client.VerifyIDToken(context.Background(), es384Tok, srv.URL, "https://idp.example.com", "other_client", "n_ok", now); err == nil {
		t.Fatal("expected wrong aud to fail")
	}
	if _, err := client.VerifyIDToken(context.Background(), es384Tok, srv.URL, "https://evil.example.com", "app_1", "n_ok", now); err == nil {
		t.Fatal("expected wrong iss to fail")
	}
	expiredClaims := baseClaims()
	expiredClaims["exp"] = now.Add(-10 * time.Minute).Unix()
	expiredTok := signECDSAJWT(t, p384Key, "ES384", "k-es384", expiredClaims)
	if _, err := client.VerifyIDToken(context.Background(), expiredTok, srv.URL, "https://idp.example.com", "app_1", "n_ok", now); err == nil {
		t.Fatal("expected expired id_token to fail")
	}

	// Unknown kid triggers a single rate-limited JWKS refresh (key rotation).
	rotated.Store(true)
	rotatedTok := signECDSAJWT(t, p384Rotated, "ES384", "k-es384-v2", baseClaims())
	hitsBefore := jwksHits.Load()
	if _, err := client.VerifyIDToken(context.Background(), rotatedTok, srv.URL, "https://idp.example.com", "app_1", "n_ok", now); err != nil {
		t.Fatalf("expected rotated ES384 kid to verify via JWKS refresh: %v", err)
	}
	if jwksHits.Load() != hitsBefore+1 {
		t.Fatalf("expected exactly 1 JWKS refresh, hits before=%d after=%d", hitsBefore, jwksHits.Load())
	}

	// Repeated unknown kids within backoff window must NOT trigger extra fetches.
	bogusTok := signECDSAJWT(t, p384Rotated, "ES384", "k-never-exists", baseClaims())
	if _, err := client.VerifyIDToken(context.Background(), bogusTok, srv.URL, "https://idp.example.com", "app_1", "n_ok", now); err == nil {
		t.Fatal("expected unknown kid to fail")
	}
	if jwksHits.Load() != hitsBefore+1 {
		t.Fatalf("expected JWKS refresh to be rate-limited, hits=%d", jwksHits.Load())
	}

	_ = sha512.New384 // keep reference clear
}

func TestFeishuOAuth2ExchangeAndSubjectPriority(t *testing.T) {
	var useOpenIDOnly atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/authen/v2/oauth/token":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if body["grant_type"] != "authorization_code" || body["client_id"] != "cli_feishu" || body["client_secret"] != "sec_feishu" {
				http.Error(w, "bad creds", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":         0,
				"access_token": "fs_access_tok",
				"token_type":   "Bearer",
			})
		case "/open-apis/authen/v1/user_info":
			if r.Header.Get("Authorization") != "Bearer fs_access_tok" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			data := map[string]any{
				"open_id":          "ou_fallback_1",
				"name":             "李四",
				"avatar_url":       "https://s1-imfile.feishucdn.com/avatar/lisi.png",
				"enterprise_email": "lisi@zealwon.com",
			}
			if !useOpenIDOnly.Load() {
				data["union_id"] = "on_primary_1"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"msg":  "success",
				"data": data,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewOIDCClient(srv.Client())
	cfg := OIDCProviderConfig{
		Slug:         "feishu",
		Name:         "飞书登录",
		ProviderType: OIDCProviderTypeFeishu,
		ClientID:     "cli_feishu",
		ClientSecret: "sec_feishu",
		AuthURL:      srv.URL + "/open-apis/authen/v1/authorize",
		TokenURL:     srv.URL + "/open-apis/authen/v2/oauth/token",
		UserInfoURL:  srv.URL + "/open-apis/authen/v1/user_info",
	}

	profile, err := client.ExchangeAndVerify(context.Background(), cfg, "fs_code_1", "https://toolbay.example/api/toolbay/auth/oidc/feishu/callback", "verifier_1", "")
	if err != nil {
		t.Fatalf("feishu exchange failed: %v", err)
	}
	if profile.Subject != "on_primary_1" || profile.Email != "lisi@zealwon.com" || !profile.EmailVerified || profile.Name != "李四" || profile.AvatarURL != "https://s1-imfile.feishucdn.com/avatar/lisi.png" {
		t.Fatalf("unexpected feishu profile: %+v", profile)
	}

	// Fallback to open_id when union_id is absent.
	useOpenIDOnly.Store(true)
	profile2, err := client.ExchangeAndVerify(context.Background(), cfg, "fs_code_2", "https://toolbay.example/api/toolbay/auth/oidc/feishu/callback", "", "")
	if err != nil {
		t.Fatalf("feishu fallback exchange failed: %v", err)
	}
	if profile2.Subject != "ou_fallback_1" {
		t.Fatalf("expected open_id fallback ou_fallback_1, got %q", profile2.Subject)
	}
}
