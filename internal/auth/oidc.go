package auth

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	OIDCProviderTypeGeneric = "oidc"
	OIDCProviderTypeFeishu  = "feishu"

	FeishuDefaultAuthURL     = "https://accounts.feishu.cn/open-apis/authen/v1/authorize"
	FeishuDefaultTokenURL    = "https://open.feishu.cn/open-apis/authen/v2/oauth/token"
	FeishuDefaultUserInfoURL = "https://open.feishu.cn/open-apis/authen/v1/user_info"

	oidcHTTPTimeout        = 10 * time.Second
	oidcMaxResponseBytes   = 2 * 1024 * 1024 // 2 MiB per ADR-0002 §3.3
	oidcDiscoveryCacheTTL  = 15 * time.Minute
	oidcJWKSCacheTTL       = 15 * time.Minute
	oidcJWKSRefreshBackoff = 10 * time.Second
	oidcClockSkewSeconds   = 60
)

// OIDCProviderConfig holds runtime settings for one OIDC or Feishu OAuth2 provider.
type OIDCProviderConfig struct {
	ID           string
	Slug         string
	Name         string
	ProviderType string // "oidc" | "feishu"
	IssuerURL    string
	ClientID     string
	ClientSecret string
	Scopes       string
	AuthURL      string // optional override
	TokenURL     string // optional override
	UserInfoURL  string // optional override
	JWKSURL      string // optional override
}

// OIDCDiscovery represents the OpenID Connect Discovery metadata document.
type OIDCDiscovery struct {
	Issuer                           string   `json:"issuer"`
	AuthorizationEndpoint            string   `json:"authorization_endpoint"`
	TokenEndpoint                    string   `json:"token_endpoint"`
	UserInfoEndpoint                 string   `json:"userinfo_endpoint"`
	JWKSURI                          string   `json:"jwks_uri"`
	EndSessionEndpoint               string   `json:"end_session_endpoint"`
	IDTokenSigningAlgValuesSupported []string `json:"id_token_signing_alg_values_supported"`
	TokenEndpointAuthMethods         []string `json:"token_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported    []string `json:"code_challenge_methods_supported"`
}

// ResolvedOIDCEndpoints captures the effective endpoints after applying Discovery + explicit DB overrides.
type ResolvedOIDCEndpoints struct {
	Issuer                   string   `json:"issuer,omitempty"`
	AuthorizationEndpoint    string   `json:"authorization_endpoint,omitempty"`
	TokenEndpoint            string   `json:"token_endpoint,omitempty"`
	UserInfoEndpoint         string   `json:"userinfo_endpoint,omitempty"`
	JWKSURI                  string   `json:"jwks_uri,omitempty"`
	EndSessionEndpoint       string   `json:"end_session_endpoint,omitempty"`
	SigningAlgs              []string `json:"signing_algs,omitempty"`
	TokenEndpointAuthMethods []string `json:"token_endpoint_auth_methods,omitempty"`
}

// ExternalProfile represents normalized user attributes returned by OIDC or Feishu OAuth2.
type ExternalProfile struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Handle        string
	AvatarURL     string
	Roles         []string
	RawProfile    map[string]any
}

// OIDCProviderTestResult reports live Discovery / JWKS / endpoint reachability verification results.
type OIDCProviderTestResult struct {
	OK          bool              `json:"ok"`
	Issuer      string            `json:"issuer,omitempty"`
	Endpoints   map[string]string `json:"endpoints,omitempty"`
	SigningAlgs []string          `json:"signing_algs,omitempty"`
	KeyCount    int               `json:"key_count,omitempty"`
	Error       string            `json:"error,omitempty"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwksDocument struct {
	Keys []jwkKey `json:"keys"`
}

type cachedDiscovery struct {
	doc       OIDCDiscovery
	expiresAt time.Time
}

type cachedJWKS struct {
	keys              []jwkKey
	expiresAt         time.Time
	lastForcedRefresh time.Time
}

// OIDCClient performs generic OIDC Discovery, PKCE, JWKS ID token verification, and Feishu OAuth2 exchange.
// Per ADR-0002 §3.3, its HTTP client MUST NOT apply user-level private-IP SSRF blocking because
// enterprise self-hosted IdPs (such as internal Logto) commonly resolve to RFC1918 addresses with valid TLS.
type OIDCClient struct {
	httpClient         *http.Client
	jwksRefreshBackoff time.Duration

	mu             sync.RWMutex
	discoveryCache map[string]cachedDiscovery
	jwksCache      map[string]cachedJWKS
}

// NewOIDCClient creates a platform OIDCClient with a 10s timeout and standard TLS verification.
func NewOIDCClient(httpClient *http.Client) *OIDCClient {
	client := httpClient
	if client == nil {
		client = &http.Client{
			Timeout: oidcHTTPTimeout,
		}
	}
	return &OIDCClient{
		httpClient:         client,
		jwksRefreshBackoff: oidcJWKSRefreshBackoff,
		discoveryCache:     make(map[string]cachedDiscovery),
		jwksCache:          make(map[string]cachedJWKS),
	}
}

// GenerateRandomBase64URL generates n cryptographically random bytes encoded as unpadded base64url.
func GenerateRandomBase64URL(n int) (string, error) {
	if n <= 0 {
		n = 32
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// PKCEChallengeS256 computes the RFC 7636 S256 code_challenge for a code_verifier.
func PKCEChallengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ResolveEndpoints resolves authorization, token, userinfo, and JWKS endpoints from Discovery plus overrides.
func (c *OIDCClient) ResolveEndpoints(ctx context.Context, cfg OIDCProviderConfig, forceRefresh bool) (*ResolvedOIDCEndpoints, error) {
	provType := strings.ToLower(strings.TrimSpace(cfg.ProviderType))
	if provType == "" {
		provType = OIDCProviderTypeGeneric
	}

	if provType == OIDCProviderTypeFeishu {
		ep := &ResolvedOIDCEndpoints{
			Issuer:                "https://open.feishu.cn",
			AuthorizationEndpoint: firstNonEmpty(cfg.AuthURL, FeishuDefaultAuthURL),
			TokenEndpoint:         firstNonEmpty(cfg.TokenURL, FeishuDefaultTokenURL),
			UserInfoEndpoint:      firstNonEmpty(cfg.UserInfoURL, FeishuDefaultUserInfoURL),
		}
		return ep, nil
	}

	if provType != OIDCProviderTypeGeneric {
		return nil, fmt.Errorf("unsupported oidc provider_type %q", cfg.ProviderType)
	}

	ep := &ResolvedOIDCEndpoints{
		Issuer: strings.TrimRight(strings.TrimSpace(cfg.IssuerURL), "/"),
	}
	if ep.Issuer != "" {
		disc, err := c.fetchDiscovery(ctx, ep.Issuer, forceRefresh)
		if err != nil {
			// If explicit manual endpoints are configured, allow fallback; otherwise surface discovery error.
			if strings.TrimSpace(cfg.AuthURL) == "" || strings.TrimSpace(cfg.TokenURL) == "" {
				return nil, err
			}
		} else {
			if strings.TrimSpace(disc.Issuer) != "" {
				ep.Issuer = strings.TrimRight(strings.TrimSpace(disc.Issuer), "/")
			}
			ep.AuthorizationEndpoint = strings.TrimSpace(disc.AuthorizationEndpoint)
			ep.TokenEndpoint = strings.TrimSpace(disc.TokenEndpoint)
			ep.UserInfoEndpoint = strings.TrimSpace(disc.UserInfoEndpoint)
			ep.JWKSURI = strings.TrimSpace(disc.JWKSURI)
			ep.EndSessionEndpoint = strings.TrimSpace(disc.EndSessionEndpoint)
			ep.SigningAlgs = disc.IDTokenSigningAlgValuesSupported
			ep.TokenEndpointAuthMethods = disc.TokenEndpointAuthMethods
		}
	}

	// Explicit DB overrides take precedence only when non-empty.
	if v := strings.TrimSpace(cfg.AuthURL); v != "" {
		ep.AuthorizationEndpoint = v
	}
	if v := strings.TrimSpace(cfg.TokenURL); v != "" {
		ep.TokenEndpoint = v
	}
	if v := strings.TrimSpace(cfg.UserInfoURL); v != "" {
		ep.UserInfoEndpoint = v
	}
	if v := strings.TrimSpace(cfg.JWKSURL); v != "" {
		ep.JWKSURI = v
	}

	if ep.AuthorizationEndpoint == "" {
		return nil, errors.New("oidc authorization_endpoint could not be resolved")
	}
	if ep.TokenEndpoint == "" {
		return nil, errors.New("oidc token_endpoint could not be resolved")
	}
	return ep, nil
}

// BuildAuthorizationURL constructs the IdP authorization redirect URL with exact redirect_uri, PKCE S256, state, and nonce.
func (c *OIDCClient) BuildAuthorizationURL(
	ctx context.Context,
	cfg OIDCProviderConfig,
	redirectURI, state, nonce, codeChallenge string,
) (string, error) {
	if strings.TrimSpace(cfg.ClientID) == "" {
		return "", errors.New("oidc client_id is required")
	}
	if strings.TrimSpace(redirectURI) == "" {
		return "", errors.New("redirect_uri is required")
	}
	ep, err := c.ResolveEndpoints(ctx, cfg, false)
	if err != nil {
		return "", err
	}

	authU, err := url.Parse(ep.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("invalid authorization_endpoint: %w", err)
	}
	q := authU.Query()
	q.Set("response_type", "code")
	q.Set("client_id", strings.TrimSpace(cfg.ClientID))
	q.Set("redirect_uri", redirectURI)
	if state != "" {
		q.Set("state", state)
	}

	provType := strings.ToLower(strings.TrimSpace(cfg.ProviderType))
	if provType == OIDCProviderTypeFeishu {
		if scopes := strings.TrimSpace(cfg.Scopes); scopes != "" {
			q.Set("scope", scopes)
		}
		if codeChallenge != "" {
			q.Set("code_challenge", codeChallenge)
			q.Set("code_challenge_method", "S256")
		}
	} else {
		scopes := strings.TrimSpace(cfg.Scopes)
		if scopes == "" {
			scopes = "openid profile email"
		}
		q.Set("scope", scopes)
		if nonce != "" {
			q.Set("nonce", nonce)
		}
		if codeChallenge != "" {
			q.Set("code_challenge", codeChallenge)
			q.Set("code_challenge_method", "S256")
		}
	}

	authU.RawQuery = q.Encode()
	return authU.String(), nil
}

// ExchangeAndVerify completes the authorization_code exchange and returns a verified ExternalProfile.
func (c *OIDCClient) ExchangeAndVerify(
	ctx context.Context,
	cfg OIDCProviderConfig,
	code, redirectURI, codeVerifier, expectedNonce string,
) (*ExternalProfile, error) {
	if strings.TrimSpace(code) == "" {
		return nil, errors.New("missing authorization code")
	}
	ep, err := c.ResolveEndpoints(ctx, cfg, false)
	if err != nil {
		return nil, err
	}

	provType := strings.ToLower(strings.TrimSpace(cfg.ProviderType))
	if provType == OIDCProviderTypeFeishu {
		return c.exchangeFeishu(ctx, cfg, ep, code, redirectURI, codeVerifier)
	}
	return c.exchangeGenericOIDC(ctx, cfg, ep, code, redirectURI, codeVerifier, expectedNonce)
}

// TestProvider verifies Discovery & JWKS (for generic OIDC) or endpoint reachability (for Feishu).
func (c *OIDCClient) TestProvider(ctx context.Context, cfg OIDCProviderConfig) *OIDCProviderTestResult {
	ep, err := c.ResolveEndpoints(ctx, cfg, true)
	if err != nil {
		return &OIDCProviderTestResult{
			OK:     false,
			Issuer: strings.TrimRight(strings.TrimSpace(cfg.IssuerURL), "/"),
			Error:  err.Error(),
		}
	}
	endpointsMap := map[string]string{}
	if ep.AuthorizationEndpoint != "" {
		endpointsMap["authorization_endpoint"] = ep.AuthorizationEndpoint
	}
	if ep.TokenEndpoint != "" {
		endpointsMap["token_endpoint"] = ep.TokenEndpoint
	}
	if ep.UserInfoEndpoint != "" {
		endpointsMap["userinfo_endpoint"] = ep.UserInfoEndpoint
	}
	if ep.JWKSURI != "" {
		endpointsMap["jwks_uri"] = ep.JWKSURI
	}
	if ep.EndSessionEndpoint != "" {
		endpointsMap["end_session_endpoint"] = ep.EndSessionEndpoint
	}
	res := &OIDCProviderTestResult{
		OK:          true,
		Issuer:      ep.Issuer,
		Endpoints:   endpointsMap,
		SigningAlgs: ep.SigningAlgs,
	}

	provType := strings.ToLower(strings.TrimSpace(cfg.ProviderType))
	if provType == OIDCProviderTypeFeishu {
		// Validate endpoint URL syntax and probe token endpoint reachability (any HTTP status means TLS/DNS OK).
		for name, raw := range map[string]string{
			"auth_url":     ep.AuthorizationEndpoint,
			"token_url":    ep.TokenEndpoint,
			"userinfo_url": ep.UserInfoEndpoint,
		} {
			u, parseErr := url.Parse(raw)
			if parseErr != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				res.OK = false
				res.Error = fmt.Sprintf("invalid %s: %q", name, raw)
				return res
			}
		}
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodHead, ep.TokenEndpoint, nil)
		if reqErr != nil {
			res.OK = false
			res.Error = reqErr.Error()
			return res
		}
		resp, doErr := c.httpClient.Do(req)
		if doErr != nil {
			res.OK = false
			res.Error = fmt.Sprintf("feishu endpoint unreachable: %v", doErr)
			return res
		}
		_ = resp.Body.Close()
		return res
	}

	if ep.JWKSURI == "" {
		res.OK = false
		res.Error = "oidc discovery missing jwks_uri"
		return res
	}
	keys, err := c.fetchJWKS(ctx, ep.JWKSURI, true)
	if err != nil {
		res.OK = false
		res.Error = fmt.Sprintf("failed to fetch JWKS: %v", err)
		return res
	}
	if len(keys) == 0 {
		res.OK = false
		res.Error = "JWKS returned zero keys"
		return res
	}
	res.KeyCount = len(keys)
	return res
}

func (c *OIDCClient) exchangeGenericOIDC(
	ctx context.Context,
	cfg OIDCProviderConfig,
	ep *ResolvedOIDCEndpoints,
	code, redirectURI, codeVerifier, expectedNonce string,
) (*ExternalProfile, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}

	useBasicOnly := prefersClientSecretBasicOnly(ep.TokenEndpointAuthMethods) && cfg.ClientSecret != ""
	if !useBasicOnly {
		form.Set("client_id", cfg.ClientID)
		if cfg.ClientSecret != "" {
			form.Set("client_secret", cfg.ClientSecret)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if useBasicOnly {
		req.SetBasicAuth(cfg.ClientID, cfg.ClientSecret)
	}

	status, body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("oidc token request failed: %w", err)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("oidc token endpoint returned HTTP %d: %s", status, extractOAuthError(body))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
		TokenType   string `json:"token_type"`
		Scope       string `json:"scope"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to decode oidc token response: %w", err)
	}
	if tokenResp.Error != "" {
		return nil, fmt.Errorf("oidc token error %s: %s", tokenResp.Error, tokenResp.ErrorDesc)
	}
	if strings.TrimSpace(tokenResp.IDToken) == "" {
		return nil, errors.New("oidc token response missing id_token")
	}
	if ep.JWKSURI == "" {
		return nil, errors.New("oidc provider missing jwks_uri for id_token verification")
	}

	claimsMap, err := c.VerifyIDToken(ctx, tokenResp.IDToken, ep.JWKSURI, ep.Issuer, cfg.ClientID, expectedNonce, time.Now())
	if err != nil {
		return nil, err
	}

	profile := profileFromClaimsMap(claimsMap)

	// Dynamically enrich from Discovery's userinfo_endpoint (e.g., Logto's /oidc/me).
	if tokenResp.AccessToken != "" && ep.UserInfoEndpoint != "" {
		if uiMap, uiErr := c.fetchUserInfo(ctx, ep.UserInfoEndpoint, tokenResp.AccessToken); uiErr == nil && len(uiMap) > 0 {
			if uiSub := stringClaim(uiMap, "sub"); uiSub != "" && uiSub != profile.Subject {
				return nil, errors.New("oidc userinfo sub mismatch with id_token sub")
			}
			mergeProfileFromClaims(&profile, uiMap)
		}
	}

	if profile.Subject == "" {
		return nil, errors.New("oidc response missing subject")
	}
	return &profile, nil
}

func (c *OIDCClient) exchangeFeishu(
	ctx context.Context,
	cfg OIDCProviderConfig,
	ep *ResolvedOIDCEndpoints,
	code, redirectURI, codeVerifier string,
) (*ExternalProfile, error) {
	payload := map[string]any{
		"grant_type":    "authorization_code",
		"client_id":     cfg.ClientID,
		"client_secret": cfg.ClientSecret,
		"code":          code,
		"redirect_uri":  redirectURI,
	}
	if codeVerifier != "" {
		payload["code_verifier"] = codeVerifier
	}
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.TokenEndpoint, bytes.NewReader(rawPayload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")

	status, body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("feishu token request failed: %w", err)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("feishu token endpoint returned HTTP %d: %s", status, extractOAuthError(body))
	}

	var tokResp struct {
		Code             int    `json:"code"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		AccessToken      string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tokResp); err != nil {
		return nil, fmt.Errorf("failed to decode feishu token response: %w", err)
	}
	if tokResp.Code != 0 || tokResp.Error != "" {
		return nil, fmt.Errorf("feishu token error (%d %s): %s", tokResp.Code, tokResp.Error, tokResp.ErrorDescription)
	}
	if strings.TrimSpace(tokResp.AccessToken) == "" {
		return nil, errors.New("feishu token response missing access_token")
	}

	uiReq, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.UserInfoEndpoint, nil)
	if err != nil {
		return nil, err
	}
	uiReq.Header.Set("Authorization", "Bearer "+tokResp.AccessToken)
	uiReq.Header.Set("Accept", "application/json")

	uiStatus, uiBody, err := c.doRequest(uiReq)
	if err != nil {
		return nil, fmt.Errorf("feishu user_info request failed: %w", err)
	}
	if uiStatus < 200 || uiStatus >= 300 {
		return nil, fmt.Errorf("feishu user_info returned HTTP %d", uiStatus)
	}

	var uiEnvelope struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(uiBody, &uiEnvelope); err != nil {
		return nil, fmt.Errorf("failed to decode feishu user_info response: %w", err)
	}
	if uiEnvelope.Code != 0 {
		return nil, fmt.Errorf("feishu user_info error %d: %s", uiEnvelope.Code, uiEnvelope.Msg)
	}
	data := uiEnvelope.Data
	if data == nil {
		return nil, errors.New("feishu user_info missing data")
	}

	// ADR-0002 §3.3: union_id takes priority (stable across apps), fallback to open_id.
	subject := firstNonEmpty(stringClaim(data, "union_id"), stringClaim(data, "open_id"))
	if subject == "" {
		return nil, errors.New("feishu user_info missing union_id and open_id")
	}
	email := strings.ToLower(strings.TrimSpace(firstNonEmpty(
		stringClaim(data, "enterprise_email"),
		stringClaim(data, "email"),
	)))
	name := firstNonEmpty(stringClaim(data, "name"), stringClaim(data, "en_name"))
	avatar := firstNonEmpty(
		stringClaim(data, "avatar_url"),
		stringClaim(data, "avatar_big"),
		stringClaim(data, "avatar_middle"),
	)
	return &ExternalProfile{
		Subject:       subject,
		Email:         email,
		EmailVerified: email != "", // Feishu enterprise/verified email is treated as verified per ADR-0002 §3.4
		Name:          name,
		Handle:        "",
		AvatarURL:     avatar,
		RawProfile:    data,
	}, nil
}

// VerifyIDToken verifies a JWS ID token against JWKS (supporting ES256, ES384, ES512, RS256, RS384, RS512, EdDSA)
// and validates iss, aud, exp, nbf, nonce, and sub claims.
func (c *OIDCClient) VerifyIDToken(
	ctx context.Context,
	rawIDToken, jwksURI, expectedIssuer, expectedAudience, expectedNonce string,
	now time.Time,
) (map[string]any, error) {
	parts := strings.Split(strings.TrimSpace(rawIDToken), ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed id_token: expected 3 JWS segments")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid id_token header encoding")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, errors.New("invalid id_token header JSON")
	}

	alg := strings.TrimSpace(hdr.Alg)
	if !isSupportedAsymmetricJWSAlg(alg) {
		return nil, fmt.Errorf("rejected unsupported or insecure id_token alg %q", alg)
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid id_token signature encoding")
	}
	signingInput := parts[0] + "." + parts[1]

	if err := c.verifyJWSSignature(ctx, jwksURI, alg, strings.TrimSpace(hdr.Kid), signingInput, sigBytes); err != nil {
		return nil, err
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid id_token payload encoding")
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("invalid id_token payload JSON")
	}

	// Validate sub
	sub := stringClaim(claims, "sub")
	if sub == "" {
		return nil, errors.New("id_token missing sub claim")
	}

	// Validate iss
	iss := strings.TrimRight(stringClaim(claims, "iss"), "/")
	wantIss := strings.TrimRight(strings.TrimSpace(expectedIssuer), "/")
	if wantIss != "" && iss != wantIss {
		return nil, fmt.Errorf("id_token issuer mismatch: got %q want %q", iss, wantIss)
	}

	// Validate aud (string or []string) & azp
	if strings.TrimSpace(expectedAudience) != "" {
		auds := audienceClaim(claims["aud"])
		matchedAud := false
		for _, a := range auds {
			if a == expectedAudience {
				matchedAud = true
				break
			}
		}
		if !matchedAud {
			return nil, fmt.Errorf("id_token audience mismatch: %v does not contain %q", auds, expectedAudience)
		}
		if len(auds) > 1 {
			if azp := stringClaim(claims, "azp"); azp != "" && azp != expectedAudience {
				return nil, fmt.Errorf("id_token azp mismatch: got %q want %q", azp, expectedAudience)
			}
		}
	}

	// Validate exp and optional nbf with small clock skew tolerance.
	nowUnix := now.Unix()
	exp, hasExp := int64Claim(claims, "exp")
	if !hasExp || exp <= 0 {
		return nil, errors.New("id_token missing exp claim")
	}
	if nowUnix > exp+oidcClockSkewSeconds {
		return nil, errors.New("id_token is expired")
	}
	if nbf, hasNbf := int64Claim(claims, "nbf"); hasNbf && nowUnix+oidcClockSkewSeconds < nbf {
		return nil, errors.New("id_token is not yet valid")
	}

	// Validate nonce
	if expectedNonce != "" {
		gotNonce := stringClaim(claims, "nonce")
		if gotNonce != expectedNonce {
			return nil, errors.New("id_token nonce mismatch")
		}
	}

	return claims, nil
}

func isSupportedAsymmetricJWSAlg(alg string) bool {
	switch alg {
	case "ES256", "ES384", "ES512", "RS256", "RS384", "RS512", "EdDSA":
		return true
	default:
		return false
	}
}

func (c *OIDCClient) verifyJWSSignature(ctx context.Context, jwksURI, alg, kid, signingInput string, sig []byte) error {
	keys, err := c.fetchJWKS(ctx, jwksURI, false)
	if err != nil {
		return fmt.Errorf("failed to load JWKS: %w", err)
	}

	if ok, foundCandidate := verifyWithKeySet(keys, alg, kid, signingInput, sig); ok {
		return nil
	} else if !foundCandidate && kid != "" {
		// Rate-limited single refresh for unknown kid (e.g., IdP key rotation).
		if refreshed, refreshedOK, refreshErr := c.refreshJWKSIfAllowed(ctx, jwksURI); refreshErr == nil && refreshedOK {
			if ok2, _ := verifyWithKeySet(refreshed, alg, kid, signingInput, sig); ok2 {
				return nil
			}
		}
		return fmt.Errorf("no matching JWK found for kid %q and alg %q", kid, alg)
	}
	return errors.New("id_token signature verification failed")
}

func verifyWithKeySet(keys []jwkKey, alg, kid, signingInput string, sig []byte) (verified bool, foundCandidate bool) {
	for _, k := range keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		if kid != "" && k.Kid != kid {
			continue
		}
		if k.Alg != "" && k.Alg != alg {
			continue
		}
		if !jwkMatchesAlg(k, alg) {
			continue
		}
		foundCandidate = true
		if err := verifyJWKSignature(k, alg, signingInput, sig); err == nil {
			return true, true
		}
	}
	return false, foundCandidate
}

func jwkMatchesAlg(k jwkKey, alg string) bool {
	switch alg {
	case "ES256":
		return k.Kty == "EC" && k.Crv == "P-256"
	case "ES384":
		return k.Kty == "EC" && k.Crv == "P-384"
	case "ES512":
		return k.Kty == "EC" && k.Crv == "P-521"
	case "RS256", "RS384", "RS512":
		return k.Kty == "RSA"
	case "EdDSA":
		return k.Kty == "OKP" && k.Crv == "Ed25519"
	default:
		return false
	}
}

func verifyJWKSignature(k jwkKey, alg, signingInput string, sig []byte) error {
	switch alg {
	case "ES256", "ES384", "ES512":
		return verifyECDSAJWK(k, alg, signingInput, sig)
	case "RS256", "RS384", "RS512":
		return verifyRSAJWK(k, alg, signingInput, sig)
	case "EdDSA":
		return verifyEdDSAJWK(k, signingInput, sig)
	default:
		return fmt.Errorf("unsupported alg %q", alg)
	}
}

func verifyECDSAJWK(k jwkKey, alg, signingInput string, sig []byte) error {
	var (
		curve     elliptic.Curve
		ecdhCurve ecdh.Curve
		hasher    crypto.Hash
		keySize   int
	)
	switch alg {
	case "ES256":
		curve = elliptic.P256()
		ecdhCurve = ecdh.P256()
		hasher = crypto.SHA256
		keySize = 32
	case "ES384":
		curve = elliptic.P384()
		ecdhCurve = ecdh.P384()
		hasher = crypto.SHA384
		keySize = 48
	case "ES512":
		curve = elliptic.P521()
		ecdhCurve = ecdh.P521()
		hasher = crypto.SHA512
		keySize = 66
	default:
		return fmt.Errorf("unsupported ECDSA alg %q", alg)
	}

	xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil || len(xBytes) == 0 || len(xBytes) > keySize {
		return errors.New("invalid EC JWK x coordinate")
	}
	yBytes, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil || len(yBytes) == 0 || len(yBytes) > keySize {
		return errors.New("invalid EC JWK y coordinate")
	}

	// Validate the uncompressed point is strictly on the curve using crypto/ecdh.
	uncompressed := make([]byte, 1+2*keySize)
	uncompressed[0] = 0x04
	copy(uncompressed[1+keySize-len(xBytes):1+keySize], xBytes)
	copy(uncompressed[1+2*keySize-len(yBytes):], yBytes)
	if _, err := ecdhCurve.NewPublicKey(uncompressed); err != nil {
		return fmt.Errorf("EC JWK point not on curve %s: %w", k.Crv, err)
	}

	// RFC 7515 §3.4: JWS ECDSA signature is raw fixed-width R || S (2*keySize bytes).
	if len(sig) != 2*keySize {
		return fmt.Errorf("invalid %s signature length: got %d want %d", alg, len(sig), 2*keySize)
	}

	pub := &ecdsa.PublicKey{
		Curve: curve,
		X:     new(big.Int).SetBytes(xBytes),
		Y:     new(big.Int).SetBytes(yBytes),
	}
	rInt := new(big.Int).SetBytes(sig[:keySize])
	sInt := new(big.Int).SetBytes(sig[keySize:])

	h := hasher.New()
	_, _ = h.Write([]byte(signingInput))
	digest := h.Sum(nil)
	if !ecdsa.Verify(pub, digest, rInt, sInt) {
		return errors.New("ECDSA signature verification failed")
	}
	return nil
}

func verifyRSAJWK(k jwkKey, alg, signingInput string, sig []byte) error {
	var hasher crypto.Hash
	switch alg {
	case "RS256":
		hasher = crypto.SHA256
	case "RS384":
		hasher = crypto.SHA384
	case "RS512":
		hasher = crypto.SHA512
	default:
		return fmt.Errorf("unsupported RSA alg %q", alg)
	}

	nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil || len(nBytes) == 0 {
		return errors.New("invalid RSA JWK modulus")
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 8 {
		return errors.New("invalid RSA JWK exponent")
	}
	nInt := new(big.Int).SetBytes(nBytes)
	if nInt.BitLen() < 1024 {
		return errors.New("RSA JWK modulus too small")
	}
	eInt := new(big.Int).SetBytes(eBytes)
	if !eInt.IsInt64() {
		return errors.New("invalid RSA JWK exponent")
	}
	eVal := int(eInt.Int64())
	if eVal < 3 || eVal%2 == 0 {
		return errors.New("invalid RSA JWK exponent value")
	}

	pub := &rsa.PublicKey{N: nInt, E: eVal}
	h := hasher.New()
	_, _ = h.Write([]byte(signingInput))
	digest := h.Sum(nil)
	return rsa.VerifyPKCS1v15(pub, hasher, digest, sig)
}

func verifyEdDSAJWK(k jwkKey, signingInput string, sig []byte) error {
	if k.Crv != "Ed25519" {
		return fmt.Errorf("unsupported OKP curve %q", k.Crv)
	}
	xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil || len(xBytes) != ed25519.PublicKeySize {
		return errors.New("invalid Ed25519 JWK public key")
	}
	if !ed25519.Verify(ed25519.PublicKey(xBytes), []byte(signingInput), sig) {
		return errors.New("Ed25519 signature verification failed")
	}
	return nil
}

func (c *OIDCClient) fetchDiscovery(ctx context.Context, issuerURL string, forceRefresh bool) (OIDCDiscovery, error) {
	normIssuer := strings.TrimRight(strings.TrimSpace(issuerURL), "/")
	if normIssuer == "" {
		return OIDCDiscovery{}, errors.New("oidc issuer_url is empty")
	}

	if !forceRefresh {
		c.mu.RLock()
		cached, ok := c.discoveryCache[normIssuer]
		c.mu.RUnlock()
		if ok && time.Now().Before(cached.expiresAt) {
			return cached.doc, nil
		}
	}

	wellKnown := normIssuer + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return OIDCDiscovery{}, err
	}
	req.Header.Set("Accept", "application/json")

	status, body, err := c.doRequest(req)
	if err != nil {
		return OIDCDiscovery{}, fmt.Errorf("oidc discovery fetch failed: %w", err)
	}
	if status < 200 || status >= 300 {
		return OIDCDiscovery{}, fmt.Errorf("oidc discovery returned HTTP %d", status)
	}

	var doc OIDCDiscovery
	if err := json.Unmarshal(body, &doc); err != nil {
		return OIDCDiscovery{}, fmt.Errorf("failed to parse oidc discovery document: %w", err)
	}

	c.mu.Lock()
	c.discoveryCache[normIssuer] = cachedDiscovery{
		doc:       doc,
		expiresAt: time.Now().Add(oidcDiscoveryCacheTTL),
	}
	c.mu.Unlock()
	return doc, nil
}

func (c *OIDCClient) fetchJWKS(ctx context.Context, jwksURI string, forceRefresh bool) ([]jwkKey, error) {
	normURI := strings.TrimSpace(jwksURI)
	if normURI == "" {
		return nil, errors.New("jwks_uri is empty")
	}

	if !forceRefresh {
		c.mu.RLock()
		cached, ok := c.jwksCache[normURI]
		c.mu.RUnlock()
		if ok && time.Now().Before(cached.expiresAt) {
			return cached.keys, nil
		}
	}

	keys, err := c.downloadJWKS(ctx, normURI)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	existing := c.jwksCache[normURI]
	c.jwksCache[normURI] = cachedJWKS{
		keys:              keys,
		expiresAt:         time.Now().Add(oidcJWKSCacheTTL),
		lastForcedRefresh: existing.lastForcedRefresh,
	}
	c.mu.Unlock()
	return keys, nil
}

func (c *OIDCClient) refreshJWKSIfAllowed(ctx context.Context, jwksURI string) ([]jwkKey, bool, error) {
	normURI := strings.TrimSpace(jwksURI)
	now := time.Now()
	c.mu.Lock()
	existing := c.jwksCache[normURI]
	if !existing.lastForcedRefresh.IsZero() && now.Sub(existing.lastForcedRefresh) < c.jwksRefreshBackoff {
		c.mu.Unlock()
		return nil, false, nil
	}
	existing.lastForcedRefresh = now
	c.jwksCache[normURI] = existing
	c.mu.Unlock()

	keys, err := c.downloadJWKS(ctx, normURI)
	if err != nil {
		return nil, false, err
	}
	c.mu.Lock()
	c.jwksCache[normURI] = cachedJWKS{
		keys:              keys,
		expiresAt:         time.Now().Add(oidcJWKSCacheTTL),
		lastForcedRefresh: now,
	}
	c.mu.Unlock()
	return keys, true, nil
}

func (c *OIDCClient) downloadJWKS(ctx context.Context, jwksURI string) ([]jwkKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	status, body, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("JWKS endpoint returned HTTP %d", status)
	}
	var doc jwksDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("failed to parse JWKS document: %w", err)
	}
	return doc.Keys, nil
}

func (c *OIDCClient) fetchUserInfo(ctx context.Context, userInfoURL, accessToken string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userInfoURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	status, body, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("userinfo endpoint returned HTTP %d", status)
	}
	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, err
	}
	return claims, nil
}

func (c *OIDCClient) doRequest(req *http.Request) (int, []byte, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, oidcMaxResponseBytes))
	return resp.StatusCode, body, err
}

func profileFromClaimsMap(claims map[string]any) ExternalProfile {
	p := ExternalProfile{
		Subject:    stringClaim(claims, "sub"),
		RawProfile: make(map[string]any, len(claims)),
	}
	mergeProfileFromClaims(&p, claims)
	return p
}

func mergeProfileFromClaims(p *ExternalProfile, claims map[string]any) {
	if p == nil || len(claims) == 0 {
		return
	}
	if p.RawProfile == nil {
		p.RawProfile = make(map[string]any, len(claims))
	}
	for k, v := range claims {
		p.RawProfile[k] = v
	}
	if p.Subject == "" {
		p.Subject = stringClaim(claims, "sub")
	}
	if name := firstNonEmpty(stringClaim(claims, "name"), stringClaim(claims, "nickname")); name != "" {
		p.Name = name
	}
	if handle := firstNonEmpty(stringClaim(claims, "preferred_username"), stringClaim(claims, "username")); handle != "" {
		p.Handle = handle
	}
	if avatar := firstNonEmpty(stringClaim(claims, "picture"), stringClaim(claims, "avatar_url"), stringClaim(claims, "avatar")); avatar != "" {
		p.AvatarURL = avatar
	}
	if email := strings.ToLower(strings.TrimSpace(stringClaim(claims, "email"))); email != "" {
		verified, hasVerified := boolClaim(claims, "email_verified")
		if p.Email == "" || email != p.Email {
			p.Email = email
			p.EmailVerified = hasVerified && verified
		} else if hasVerified && verified {
			p.EmailVerified = true
		}
	}
	if roles := extractRolesClaim(claims); len(roles) > 0 {
		seen := make(map[string]struct{}, len(p.Roles)+len(roles))
		for _, r := range p.Roles {
			seen[r] = struct{}{}
		}
		for _, r := range roles {
			if _, ok := seen[r]; !ok {
				seen[r] = struct{}{}
				p.Roles = append(p.Roles, r)
			}
		}
	}
}

func extractRolesClaim(claims map[string]any) []string {
	var out []string
	seen := make(map[string]struct{})
	add := func(v string) {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	for _, key := range []string{"roles", "role"} {
		raw, ok := claims[key]
		if !ok || raw == nil {
			continue
		}
		switch val := raw.(type) {
		case string:
			add(val)
		case []any:
			for _, item := range val {
				if s, ok := item.(string); ok {
					add(s)
				}
			}
		case []string:
			for _, s := range val {
				add(s)
			}
		}
	}
	return out
}

func prefersClientSecretBasicOnly(methods []string) bool {
	if len(methods) == 0 {
		return false
	}
	hasBasic := false
	hasPost := false
	for _, m := range methods {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "client_secret_basic":
			hasBasic = true
		case "client_secret_post":
			hasPost = true
		}
	}
	return hasBasic && !hasPost
}

func extractOAuthError(body []byte) string {
	var parsed struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		Message          string `json:"message"`
		Msg              string `json:"msg"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		if parsed.ErrorDescription != "" {
			return parsed.Error + ": " + parsed.ErrorDescription
		}
		if parsed.Error != "" {
			return parsed.Error
		}
		if parsed.Message != "" {
			return parsed.Message
		}
		if parsed.Msg != "" {
			return parsed.Msg
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func stringClaim(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func boolClaim(m map[string]any, key string) (bool, bool) {
	if m == nil {
		return false, false
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return false, false
	}
	switch v := raw.(type) {
	case bool:
		return v, true
	case string:
		low := strings.ToLower(strings.TrimSpace(v))
		if low == "true" || low == "1" {
			return true, true
		}
		if low == "false" || low == "0" {
			return false, true
		}
	}
	return false, false
}

func int64Claim(m map[string]any, key string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	}
	return 0, false
}

func audienceClaim(raw any) []string {
	switch v := raw.(type) {
	case string:
		if s := strings.TrimSpace(v); s != "" {
			return []string{s}
		}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case []string:
		return v
	}
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// Keep sha512 linked so crypto.SHA384 and crypto.SHA512 are always registered in stdlib.
var _ = sha512.New384
