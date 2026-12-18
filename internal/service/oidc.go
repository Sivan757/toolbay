package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/secretbox"
	"github.com/Sivan757/toolbay/internal/token"
)

const (
	oidcTxTTL       = 10 * time.Minute
	oidcExchangeTTL = 30 * time.Second
	userIDAlphabet  = "abcdefghijklmnopqrstuvwxyz0123456789"
)

var (
	oidcSlugRegex     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,47}$`)
	oidcHandleCleanRe = regexp.MustCompile(`[^a-z0-9_-]+`)
)

// PublicOIDCProviderDTO exposes enabled external login providers to the Studio login UI.
type PublicOIDCProviderDTO struct {
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	ProviderType string `json:"provider_type"` // "oidc" | "feishu"
	Icon         string `json:"icon,omitempty"`
}

// AdminOIDCProviderDTO represents an OIDC/OAuth2 provider for Platform Admin management with masked secrets.
type AdminOIDCProviderDTO struct {
	ID                  string   `json:"id"`
	Slug                string   `json:"slug"`
	Name                string   `json:"name"`
	ProviderType        string   `json:"provider_type"`
	Enabled             bool     `json:"enabled"`
	IssuerURL           string   `json:"issuer_url"`
	ClientID            string   `json:"client_id"`
	HasClientSecret     bool     `json:"has_client_secret"`
	ClientSecretPreview string   `json:"client_secret_preview"`
	Scopes              string   `json:"scopes"`
	AuthURL             string   `json:"auth_url,omitempty"`
	TokenURL            string   `json:"token_url,omitempty"`
	UserInfoURL         string   `json:"userinfo_url,omitempty"`
	JWKSURL             string   `json:"jwks_url,omitempty"`
	AutoRegister        bool     `json:"auto_register"`
	AutoLinkEmail       bool     `json:"auto_link_email"`
	AdminEmails         []string `json:"admin_emails"`
	AdminRoles          []string `json:"admin_roles"`
	Icon                string   `json:"icon,omitempty"`
	DisplayOrder        int      `json:"display_order"`
	Source              string   `json:"source"` // "db" | "env"
	CallbackURL         string   `json:"callback_url,omitempty"`
	Created             string   `json:"created"`
	Updated             string   `json:"updated"`
}

// ExternalIdentityDTO represents one external IdP link belonging to a ToolBay user.
type ExternalIdentityDTO struct {
	ID           string `json:"id"`
	ProviderSlug string `json:"provider_slug"`
	Subject      string `json:"subject"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	AvatarURL    string `json:"avatar_url,omitempty"`
	LastLoginAt  string `json:"last_login_at"`
	Created      string `json:"created"`
}

// UpsertOIDCProviderInput captures create or partial-update fields for an OIDC/Feishu provider.
type UpsertOIDCProviderInput struct {
	Slug          *string   `json:"slug"`
	Name          *string   `json:"name"`
	ProviderType  *string   `json:"provider_type"`
	Enabled       *bool     `json:"enabled"`
	IssuerURL     *string   `json:"issuer_url"`
	ClientID      *string   `json:"client_id"`
	ClientSecret  *string   `json:"client_secret"`
	Scopes        *string   `json:"scopes"`
	AuthURL       *string   `json:"auth_url"`
	TokenURL      *string   `json:"token_url"`
	UserInfoURL   *string   `json:"userinfo_url"`
	JWKSURL       *string   `json:"jwks_url"`
	AutoRegister  *bool     `json:"auto_register"`
	AutoLinkEmail *bool     `json:"auto_link_email"`
	AdminEmails   *[]string `json:"admin_emails"`
	AdminRoles    *[]string `json:"admin_roles"`
	Icon          *string   `json:"icon"`
	DisplayOrder  *int      `json:"display_order"`
}

// OIDCExchangeResult is returned by POST /api/toolbay/auth/oidc/exchange.
type OIDCExchangeResult struct {
	Token    string     `json:"token"`
	User     auth.Actor `json:"user"`
	ReturnTo string     `json:"return_to"`
}

type oidcAuthTx struct {
	State        string
	Nonce        string
	CodeVerifier string
	CookieToken  string
	ProviderSlug string
	RedirectURI  string
	ReturnTo     string
	ExpiresAt    time.Time
}

type oidcExchangeEntry struct {
	Result    OIDCExchangeResult
	ExpiresAt time.Time
}

// ConfigureOIDC supplies platform secret, studio URL, and session TTL for OIDC operations.
func (s *IdentityQuotaService) ConfigureOIDC(cfg *config.Config) {
	if s == nil || cfg == nil {
		return
	}
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	if cfg.Secret != "" {
		s.oidcSecret = cfg.Secret
	}
	if cfg.StudioURL != "" {
		s.oidcStudioURL = strings.TrimRight(strings.TrimSpace(cfg.StudioURL), "/")
	}
	if cfg.SessionTTLHours > 0 {
		s.oidcSessionTTL = time.Duration(cfg.SessionTTLHours) * time.Hour
	} else if s.oidcSessionTTL <= 0 {
		s.oidcSessionTTL = 168 * time.Hour
	}
	if s.oidcClient == nil {
		s.oidcClient = auth.NewOIDCClient(nil)
	}
	s.svc.ensureDefaultURLResolver(cfg)
}

// SetOIDCClient overrides the underlying OIDC HTTP client (primarily for tests).
func (s *IdentityQuotaService) SetOIDCClient(client *auth.OIDCClient) {
	if s == nil {
		return
	}
	s.oidcMu.Lock()
	s.oidcClient = client
	s.oidcMu.Unlock()
}

func (s *IdentityQuotaService) getOIDCClient() *auth.OIDCClient {
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	if s.oidcClient == nil {
		s.oidcClient = auth.NewOIDCClient(nil)
	}
	return s.oidcClient
}

func (s *IdentityQuotaService) getOIDCSecret() string {
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	return s.oidcSecret
}

func (s *IdentityQuotaService) getOIDCStudioURL(fallbackOrigin string) string {
	s.oidcMu.Lock()
	configured := s.oidcStudioURL
	s.oidcMu.Unlock()
	if configured != "" {
		return configured
	}
	return strings.TrimRight(strings.TrimSpace(fallbackOrigin), "/")
}

// SessionTTL returns the configured Studio Session JWT TTL (default 7 days).
func (s *IdentityQuotaService) SessionTTL() time.Duration {
	s.oidcMu.Lock()
	ttl := s.oidcSessionTTL
	s.oidcMu.Unlock()
	if ttl <= 0 {
		return 168 * time.Hour
	}
	return ttl
}

// SanitizeReturnTo enforces open-redirect protection per ADR-0002 §3.4:
// only single-leading-slash relative paths outside /api/ are accepted; invalid inputs fall back to "/".
func SanitizeReturnTo(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || strings.HasPrefix(v, "/\\") {
		return "/"
	}
	if strings.ContainsAny(v, "\r\n\x00") {
		return "/"
	}
	lower := strings.ToLower(v)
	if lower == "/api" || strings.HasPrefix(lower, "/api/") {
		return "/"
	}
	return v
}

// BuildOIDCCallbackURL builds the deterministic fixed callback URL per ADR-0002 §3.3.
func BuildOIDCCallbackURL(studioURL, slug string) string {
	base := strings.TrimRight(strings.TrimSpace(studioURL), "/")
	if base == "" {
		return "/api/toolbay/auth/oidc/" + strings.ToLower(strings.TrimSpace(slug)) + "/callback"
	}
	return base + "/api/toolbay/auth/oidc/" + strings.ToLower(strings.TrimSpace(slug)) + "/callback"
}

// BootstrapOIDCProviders idempotently seeds/updates env-configured OIDC/Feishu providers
// without overwriting admin-edited DB-sourced providers.
func (s *IdentityQuotaService) BootstrapOIDCProviders(cfg *config.Config) error {
	if s == nil || s.app == nil || cfg == nil {
		return nil
	}
	s.ConfigureOIDC(cfg)

	type envProviderSpec struct {
		Slug          string   `json:"slug"`
		Name          string   `json:"name"`
		ProviderType  string   `json:"provider_type"`
		Enabled       *bool    `json:"enabled"`
		IssuerURL     string   `json:"issuer_url"`
		ClientID      string   `json:"client_id"`
		ClientSecret  string   `json:"client_secret"`
		Scopes        string   `json:"scopes"`
		AuthURL       string   `json:"auth_url"`
		TokenURL      string   `json:"token_url"`
		UserInfoURL   string   `json:"userinfo_url"`
		JWKSURL       string   `json:"jwks_url"`
		AutoRegister  *bool    `json:"auto_register"`
		AutoLinkEmail *bool    `json:"auto_link_email"`
		AdminEmails   []string `json:"admin_emails"`
		AdminRoles    []string `json:"admin_roles"`
		Icon          string   `json:"icon"`
		DisplayOrder  int      `json:"display_order"`
	}

	var specs []envProviderSpec
	if (cfg.OIDCIssuer != "" || cfg.OIDCType == auth.OIDCProviderTypeFeishu) && cfg.OIDCClientID != "" {
		en := true
		ar := cfg.OIDCAutoRegister
		al := cfg.OIDCAutoLinkEmail
		specs = append(specs, envProviderSpec{
			Slug:          cfg.OIDCSlug,
			Name:          cfg.OIDCName,
			ProviderType:  cfg.OIDCType,
			Enabled:       &en,
			IssuerURL:     cfg.OIDCIssuer,
			ClientID:      cfg.OIDCClientID,
			ClientSecret:  cfg.OIDCClientSecret,
			Scopes:        cfg.OIDCScopes,
			AutoRegister:  &ar,
			AutoLinkEmail: &al,
			AdminEmails:   cfg.OIDCAdminEmails,
			AdminRoles:    cfg.OIDCAdminRoles,
			DisplayOrder:  0,
		})
	}

	if strings.TrimSpace(cfg.OIDCProvidersJSON) != "" {
		var extra []envProviderSpec
		if err := json.Unmarshal([]byte(cfg.OIDCProvidersJSON), &extra); err != nil {
			return fmt.Errorf("parse TOOLBAY_OIDC_PROVIDERS_JSON: %w", err)
		}
		specs = append(specs, extra...)
	}

	if len(specs) == 0 {
		return nil
	}
	col, err := s.app.FindCollectionByNameOrId(schema.ColOIDCProviders)
	if err != nil {
		return err
	}

	for idx, spec := range specs {
		slug := strings.ToLower(strings.TrimSpace(spec.Slug))
		if slug == "" {
			slug = fmt.Sprintf("oidc-%d", idx+1)
		}
		if !oidcSlugRegex.MatchString(slug) {
			return fmt.Errorf("invalid env OIDC provider slug %q", slug)
		}
		provType := strings.ToLower(strings.TrimSpace(spec.ProviderType))
		if provType == "" {
			provType = auth.OIDCProviderTypeGeneric
		}
		if provType != auth.OIDCProviderTypeGeneric && provType != auth.OIDCProviderTypeFeishu {
			return fmt.Errorf("invalid env OIDC provider_type %q for %s", provType, slug)
		}
		if strings.TrimSpace(spec.ClientID) == "" {
			continue
		}

		existing, findErr := s.app.FindFirstRecordByFilter(
			schema.ColOIDCProviders,
			"slug = {:slug}",
			dbx.Params{"slug": slug},
		)
		if findErr == nil && existing != nil {
			if existing.GetString("source") == "db" {
				// Preserve admin-managed DB configuration.
				continue
			}
		} else if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
			return findErr
		} else {
			existing = core.NewRecord(col)
			existing.Set("slug", slug)
		}

		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = "SSO 登录"
		}
		enabled := true
		if spec.Enabled != nil {
			enabled = *spec.Enabled
		}
		autoReg := true
		if spec.AutoRegister != nil {
			autoReg = *spec.AutoRegister
		}
		autoLink := true
		if spec.AutoLinkEmail != nil {
			autoLink = *spec.AutoLinkEmail
		}
		scopes := strings.TrimSpace(spec.Scopes)
		if scopes == "" && provType == auth.OIDCProviderTypeGeneric {
			scopes = "openid profile email"
		}

		existing.Set("name", name)
		existing.Set("provider_type", provType)
		existing.Set("enabled", enabled)
		existing.Set("issuer_url", strings.TrimRight(strings.TrimSpace(spec.IssuerURL), "/"))
		existing.Set("client_id", strings.TrimSpace(spec.ClientID))
		if strings.TrimSpace(spec.ClientSecret) != "" {
			enc, encErr := s.encryptOIDCSecret(spec.ClientSecret)
			if encErr != nil {
				return encErr
			}
			existing.Set("client_secret_enc", enc)
		}
		existing.Set("scopes", scopes)
		existing.Set("auth_url", strings.TrimSpace(spec.AuthURL))
		existing.Set("token_url", strings.TrimSpace(spec.TokenURL))
		existing.Set("userinfo_url", strings.TrimSpace(spec.UserInfoURL))
		existing.Set("jwks_url", strings.TrimSpace(spec.JWKSURL))
		existing.Set("auto_register", autoReg)
		existing.Set("auto_link_email", autoLink)
		existing.Set("admin_emails", normalizeLowerStringList(spec.AdminEmails))
		existing.Set("admin_roles", normalizeStringList(spec.AdminRoles))
		existing.Set("icon", strings.TrimSpace(spec.Icon))
		existing.Set("display_order", spec.DisplayOrder)
		existing.Set("source", "env")

		if saveErr := s.app.Save(existing); saveErr != nil {
			return fmt.Errorf("save env OIDC provider %s: %w", slug, saveErr)
		}
	}
	return nil
}

// ListPublicOIDCProviders returns enabled external login providers for public login UIs.
func (s *IdentityQuotaService) ListPublicOIDCProviders() ([]PublicOIDCProviderDTO, error) {
	if s == nil || s.app == nil {
		return []PublicOIDCProviderDTO{}, nil
	}
	records, err := s.app.FindRecordsByFilter(
		schema.ColOIDCProviders,
		"enabled = true",
		"+display_order,+created",
		100,
		0,
	)
	if err != nil {
		return []PublicOIDCProviderDTO{}, err
	}
	out := make([]PublicOIDCProviderDTO, 0, len(records))
	for _, r := range records {
		out = append(out, PublicOIDCProviderDTO{
			Slug:         r.GetString("slug"),
			Name:         r.GetString("name"),
			ProviderType: r.GetString("provider_type"),
			Icon:         r.GetString("icon"),
		})
	}
	return out, nil
}

// ListAdminOIDCProviders returns all configured OIDC/Feishu providers with masked secrets.
func (s *IdentityQuotaService) ListAdminOIDCProviders(studioURL string) ([]AdminOIDCProviderDTO, error) {
	records, err := s.app.FindRecordsByFilter(
		schema.ColOIDCProviders,
		"",
		"+display_order,+created",
		200,
		0,
	)
	if err != nil {
		return nil, err
	}
	effectiveStudio := s.getOIDCStudioURL(studioURL)
	out := make([]AdminOIDCProviderDTO, 0, len(records))
	for _, r := range records {
		out = append(out, s.recordToAdminOIDCProviderDTO(r, effectiveStudio))
	}
	return out, nil
}

// CreateOIDCProvider creates a new DB-managed OIDC or Feishu provider.
func (s *IdentityQuotaService) CreateOIDCProvider(in UpsertOIDCProviderInput, studioURL string) (*AdminOIDCProviderDTO, error) {
	slug := ""
	if in.Slug != nil {
		slug = strings.ToLower(strings.TrimSpace(*in.Slug))
	}
	if !oidcSlugRegex.MatchString(slug) {
		return nil, fmt.Errorf("%w: provider slug 需为 2-48 位小写字母、数字或连字符", ErrValidation)
	}
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("%w: 显示名称长度需在 1 到 120 个字符之间", ErrValidation)
	}
	provType := auth.OIDCProviderTypeGeneric
	if in.ProviderType != nil && strings.TrimSpace(*in.ProviderType) != "" {
		provType = strings.ToLower(strings.TrimSpace(*in.ProviderType))
	}
	if provType != auth.OIDCProviderTypeGeneric && provType != auth.OIDCProviderTypeFeishu {
		return nil, fmt.Errorf("%w: provider_type 仅支持 oidc 或 feishu", ErrValidation)
	}
	clientID := ""
	if in.ClientID != nil {
		clientID = strings.TrimSpace(*in.ClientID)
	}
	if clientID == "" {
		return nil, fmt.Errorf("%w: client_id 不能为空", ErrValidation)
	}
	issuerURL := ""
	if in.IssuerURL != nil {
		issuerURL = strings.TrimRight(strings.TrimSpace(*in.IssuerURL), "/")
	}
	authURL := derefTrim(in.AuthURL)
	tokenURL := derefTrim(in.TokenURL)
	if provType == auth.OIDCProviderTypeGeneric && issuerURL == "" && (authURL == "" || tokenURL == "") {
		return nil, fmt.Errorf("%w: 通用 OIDC 需填写 issuer_url（或同时填写 auth_url 与 token_url）", ErrValidation)
	}

	if _, dupErr := s.app.FindFirstRecordByFilter(
		schema.ColOIDCProviders,
		"slug = {:slug}",
		dbx.Params{"slug": slug},
	); dupErr == nil {
		return nil, fmt.Errorf("%w: 登录源 slug %q 已存在", ErrConflict, slug)
	} else if !errors.Is(dupErr, sql.ErrNoRows) {
		return nil, dupErr
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColOIDCProviders)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("slug", slug)
	rec.Set("name", name)
	rec.Set("provider_type", provType)
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	rec.Set("enabled", enabled)
	rec.Set("issuer_url", issuerURL)
	rec.Set("client_id", clientID)
	if in.ClientSecret != nil && strings.TrimSpace(*in.ClientSecret) != "" {
		enc, encErr := s.encryptOIDCSecret(*in.ClientSecret)
		if encErr != nil {
			return nil, encErr
		}
		rec.Set("client_secret_enc", enc)
	}
	scopes := derefTrim(in.Scopes)
	if scopes == "" && provType == auth.OIDCProviderTypeGeneric {
		scopes = "openid profile email"
	}
	rec.Set("scopes", scopes)
	rec.Set("auth_url", authURL)
	rec.Set("token_url", tokenURL)
	rec.Set("userinfo_url", derefTrim(in.UserInfoURL))
	rec.Set("jwks_url", derefTrim(in.JWKSURL))
	autoReg := true
	if in.AutoRegister != nil {
		autoReg = *in.AutoRegister
	}
	rec.Set("auto_register", autoReg)
	autoLink := true
	if in.AutoLinkEmail != nil {
		autoLink = *in.AutoLinkEmail
	}
	rec.Set("auto_link_email", autoLink)
	if in.AdminEmails != nil {
		rec.Set("admin_emails", normalizeLowerStringList(*in.AdminEmails))
	} else {
		rec.Set("admin_emails", []string{})
	}
	if in.AdminRoles != nil {
		rec.Set("admin_roles", normalizeStringList(*in.AdminRoles))
	} else {
		rec.Set("admin_roles", []string{})
	}
	rec.Set("icon", derefTrim(in.Icon))
	if in.DisplayOrder != nil {
		rec.Set("display_order", *in.DisplayOrder)
	}
	rec.Set("source", "db")

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := s.recordToAdminOIDCProviderDTO(rec, s.getOIDCStudioURL(studioURL))
	return &dto, nil
}

// UpdateOIDCProvider partially updates an OIDC provider, preserving client_secret_enc when omitted or empty.
func (s *IdentityQuotaService) UpdateOIDCProvider(id string, in UpsertOIDCProviderInput, studioURL string) (*AdminOIDCProviderDTO, error) {
	rec, err := s.app.FindRecordById(schema.ColOIDCProviders, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return nil, fmt.Errorf("%w: 显示名称长度需在 1 到 120 个字符之间", ErrValidation)
		}
		rec.Set("name", name)
	}
	if in.ProviderType != nil {
		pt := strings.ToLower(strings.TrimSpace(*in.ProviderType))
		if pt != auth.OIDCProviderTypeGeneric && pt != auth.OIDCProviderTypeFeishu {
			return nil, fmt.Errorf("%w: provider_type 仅支持 oidc 或 feishu", ErrValidation)
		}
		rec.Set("provider_type", pt)
	}
	if in.Enabled != nil {
		rec.Set("enabled", *in.Enabled)
	}
	if in.IssuerURL != nil {
		rec.Set("issuer_url", strings.TrimRight(strings.TrimSpace(*in.IssuerURL), "/"))
	}
	if in.ClientID != nil {
		cid := strings.TrimSpace(*in.ClientID)
		if cid == "" {
			return nil, fmt.Errorf("%w: client_id 不能为空", ErrValidation)
		}
		rec.Set("client_id", cid)
	}
	// Preserve existing encrypted secret unless a non-empty replacement is submitted.
	if in.ClientSecret != nil && strings.TrimSpace(*in.ClientSecret) != "" {
		enc, encErr := s.encryptOIDCSecret(*in.ClientSecret)
		if encErr != nil {
			return nil, encErr
		}
		rec.Set("client_secret_enc", enc)
	}
	if in.Scopes != nil {
		rec.Set("scopes", strings.TrimSpace(*in.Scopes))
	}
	if in.AuthURL != nil {
		rec.Set("auth_url", strings.TrimSpace(*in.AuthURL))
	}
	if in.TokenURL != nil {
		rec.Set("token_url", strings.TrimSpace(*in.TokenURL))
	}
	if in.UserInfoURL != nil {
		rec.Set("userinfo_url", strings.TrimSpace(*in.UserInfoURL))
	}
	if in.JWKSURL != nil {
		rec.Set("jwks_url", strings.TrimSpace(*in.JWKSURL))
	}
	if in.AutoRegister != nil {
		rec.Set("auto_register", *in.AutoRegister)
	}
	if in.AutoLinkEmail != nil {
		rec.Set("auto_link_email", *in.AutoLinkEmail)
	}
	if in.AdminEmails != nil {
		rec.Set("admin_emails", normalizeLowerStringList(*in.AdminEmails))
	}
	if in.AdminRoles != nil {
		rec.Set("admin_roles", normalizeStringList(*in.AdminRoles))
	}
	if in.Icon != nil {
		rec.Set("icon", strings.TrimSpace(*in.Icon))
	}
	if in.DisplayOrder != nil {
		rec.Set("display_order", *in.DisplayOrder)
	}
	rec.Set("source", "db")

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := s.recordToAdminOIDCProviderDTO(rec, s.getOIDCStudioURL(studioURL))
	return &dto, nil
}

// DeleteOIDCProvider deletes an OIDC provider record and any external identity links bound to it.
func (s *IdentityQuotaService) DeleteOIDCProvider(id string) error {
	rec, err := s.app.FindRecordById(schema.ColOIDCProviders, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if links, lErr := s.app.FindRecordsByFilter(
		schema.ColExternalIdentities,
		"provider_id = {:pid}",
		"",
		5000,
		0,
		dbx.Params{"pid": rec.Id},
	); lErr == nil {
		for _, link := range links {
			_ = s.app.Delete(link)
		}
	}
	return s.app.Delete(rec)
}

// TestOIDCProvider verifies live OIDC Discovery/JWKS or Feishu endpoint reachability.
func (s *IdentityQuotaService) TestOIDCProvider(ctx context.Context, id string) (*auth.OIDCProviderTestResult, error) {
	rec, err := s.app.FindRecordById(schema.ColOIDCProviders, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	provCfg, err := s.recordToOIDCProviderConfig(rec)
	if err != nil {
		return &auth.OIDCProviderTestResult{
			OK:     false,
			Issuer: rec.GetString("issuer_url"),
			Error:  err.Error(),
		}, nil
	}
	return s.getOIDCClient().TestProvider(ctx, provCfg), nil
}

// StartOIDCLogin initiates an OIDC/Feishu login transaction with PKCE S256, state, nonce, and HttpOnly tx cookie.
func (s *IdentityQuotaService) StartOIDCLogin(ctx context.Context, slug, requestOrigin, returnTo string) (authURL string, cookieToken string, err error) {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColOIDCProviders,
		"slug = {:slug} && enabled = true",
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return "", "", err
	}
	provCfg, err := s.recordToOIDCProviderConfig(rec)
	if err != nil {
		return "", "", err
	}

	studioBase := s.getOIDCStudioURL(requestOrigin)
	if studioBase == "" {
		return "", "", errors.New("unable to determine studio URL for OIDC redirect_uri")
	}
	redirectURI := BuildOIDCCallbackURL(studioBase, normSlug)

	state, err := auth.GenerateRandomBase64URL(32)
	if err != nil {
		return "", "", err
	}
	nonce, err := auth.GenerateRandomBase64URL(32)
	if err != nil {
		return "", "", err
	}
	verifier, err := auth.GenerateRandomBase64URL(32)
	if err != nil {
		return "", "", err
	}
	cookieTok, err := auth.GenerateRandomBase64URL(32)
	if err != nil {
		return "", "", err
	}
	challenge := auth.PKCEChallengeS256(verifier)

	authURL, err = s.getOIDCClient().BuildAuthorizationURL(ctx, provCfg, redirectURI, state, nonce, challenge)
	if err != nil {
		return "", "", err
	}

	now := time.Now()
	s.oidcMu.Lock()
	if s.oidcTxs == nil {
		s.oidcTxs = make(map[string]oidcAuthTx)
	}
	for k, tx := range s.oidcTxs {
		if now.After(tx.ExpiresAt) {
			delete(s.oidcTxs, k)
		}
	}
	s.oidcTxs[state] = oidcAuthTx{
		State:        state,
		Nonce:        nonce,
		CodeVerifier: verifier,
		CookieToken:  cookieTok,
		ProviderSlug: normSlug,
		RedirectURI:  redirectURI,
		ReturnTo:     SanitizeReturnTo(returnTo),
		ExpiresAt:    now.Add(oidcTxTTL),
	}
	s.oidcMu.Unlock()

	return authURL, cookieTok, nil
}

// CompleteOIDCCallback validates state+cookie, exchanges code with IdP, upserts identity/profile/personal workspace,
// mints a Studio Session JWT, and returns a 30-second one-time exchange code.
func (s *IdentityQuotaService) CompleteOIDCCallback(
	ctx context.Context,
	slug, code, state, cookieToken string,
	signer *token.Signer,
) (exchangeCode string, returnTo string, err error) {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	cleanState := strings.TrimSpace(state)
	cleanCode := strings.TrimSpace(code)
	cleanCookie := strings.TrimSpace(cookieToken)

	if cleanState == "" || cleanCode == "" {
		return "", "/", errors.New("缺少授权回调参数 code 或 state")
	}
	if cleanCookie == "" {
		return "", "/", errors.New("登录会话 Cookie 缺失，请重新发起登录")
	}

	// Atomically pop and invalidate the transaction so state cannot be replayed.
	s.oidcMu.Lock()
	tx, ok := s.oidcTxs[cleanState]
	if ok {
		delete(s.oidcTxs, cleanState)
	}
	s.oidcMu.Unlock()

	if !ok || time.Now().After(tx.ExpiresAt) {
		return "", "/", errors.New("登录状态已过期或无效，请重新登录")
	}
	if tx.ProviderSlug != normSlug {
		return "", tx.ReturnTo, errors.New("登录源与回调地址不匹配")
	}
	if subtle.ConstantTimeCompare([]byte(tx.CookieToken), []byte(cleanCookie)) != 1 {
		return "", tx.ReturnTo, errors.New("登录防伪校验失败（Cookie 不匹配），请重新登录")
	}

	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColOIDCProviders,
		"slug = {:slug} && enabled = true",
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return "", tx.ReturnTo, errors.New("该外部登录源已停用或不存在")
	}
	provCfg, err := s.recordToOIDCProviderConfig(rec)
	if err != nil {
		return "", tx.ReturnTo, err
	}

	profile, err := s.getOIDCClient().ExchangeAndVerify(ctx, provCfg, cleanCode, tx.RedirectURI, tx.CodeVerifier, tx.Nonce)
	if err != nil {
		return "", tx.ReturnTo, fmt.Errorf("外部身份验证失败: %w", err)
	}

	actor, err := s.resolveOrProvisionExternalUser(rec, profile)
	if err != nil {
		return "", tx.ReturnTo, err
	}

	if signer == nil {
		return "", tx.ReturnTo, errors.New("token signer unavailable")
	}
	sessionJWT, err := signer.IssueStudioSession(token.StudioSessionClaims{
		UserID: actor.ID,
		Email:  actor.Email,
		Name:   actor.Name,
		Handle: actor.Handle,
		Avatar: actor.Avatar,
		Role:   actor.Role,
	}, s.SessionTTL())
	if err != nil {
		return "", tx.ReturnTo, fmt.Errorf("签发登录会话失败: %w", err)
	}

	oneTimeCode, err := auth.GenerateRandomBase64URL(32)
	if err != nil {
		return "", tx.ReturnTo, err
	}

	now := time.Now()
	s.oidcMu.Lock()
	if s.oidcExchanges == nil {
		s.oidcExchanges = make(map[string]oidcExchangeEntry)
	}
	for k, ex := range s.oidcExchanges {
		if now.After(ex.ExpiresAt) {
			delete(s.oidcExchanges, k)
		}
	}
	s.oidcExchanges[oneTimeCode] = oidcExchangeEntry{
		Result: OIDCExchangeResult{
			Token:    sessionJWT,
			User:     *actor,
			ReturnTo: tx.ReturnTo,
		},
		ExpiresAt: now.Add(oidcExchangeTTL),
	}
	s.oidcMu.Unlock()

	return oneTimeCode, tx.ReturnTo, nil
}

// ConsumeOIDCExchangeCode atomically exchanges a one-time callback code for a Studio Session JWT.
func (s *IdentityQuotaService) ConsumeOIDCExchangeCode(code string) (*OIDCExchangeResult, error) {
	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		return nil, errors.New("missing exchange code")
	}
	s.oidcMu.Lock()
	entry, ok := s.oidcExchanges[cleanCode]
	if ok {
		delete(s.oidcExchanges, cleanCode)
	}
	s.oidcMu.Unlock()
	if !ok || time.Now().After(entry.ExpiresAt) {
		return nil, errors.New("登录交换码无效或已过期，请重新登录")
	}
	res := entry.Result
	return &res, nil
}

// ListExternalIdentities returns all external IdP accounts linked to actor.
func (s *IdentityQuotaService) ListExternalIdentities(actor *auth.Actor) ([]ExternalIdentityDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	records, err := s.app.FindRecordsByFilter(
		schema.ColExternalIdentities,
		"user_id = {:uid}",
		"-last_login_at,-created",
		100,
		0,
		dbx.Params{"uid": actor.ID},
	)
	if err != nil {
		return nil, err
	}
	out := make([]ExternalIdentityDTO, 0, len(records))
	for _, r := range records {
		out = append(out, ExternalIdentityDTO{
			ID:           r.Id,
			ProviderSlug: r.GetString("provider_slug"),
			Subject:      r.GetString("subject"),
			Email:        r.GetString("email"),
			Name:         r.GetString("name"),
			AvatarURL:    r.GetString("avatar_url"),
			LastLoginAt:  r.GetString("last_login_at"),
			Created:      r.GetDateTime("created").String(),
		})
	}
	return out, nil
}

func (s *IdentityQuotaService) resolveOrProvisionExternalUser(providerRec *core.Record, profile *auth.ExternalProfile) (*auth.Actor, error) {
	if profile == nil || strings.TrimSpace(profile.Subject) == "" {
		return nil, errors.New("外部账号缺少唯一主体标识")
	}
	providerID := providerRec.Id
	providerSlug := providerRec.GetString("slug")
	subject := strings.TrimSpace(profile.Subject)
	emailLower := strings.ToLower(strings.TrimSpace(profile.Email))

	// 1. Lookup existing link in tb_external_identities(provider_id, subject).
	extRec, extErr := s.app.FindFirstRecordByFilter(
		schema.ColExternalIdentities,
		"provider_id = {:pid} && subject = {:sub}",
		dbx.Params{"pid": providerID, "sub": subject},
	)
	if extErr != nil && !errors.Is(extErr, sql.ErrNoRows) {
		return nil, extErr
	}

	var userID string
	if extRec != nil {
		userID = strings.TrimSpace(extRec.GetString("user_id"))
	}

	// 2. Verified email auto-link (ONLY when auto_link_email && email != "" && email_verified == true).
	if userID == "" && providerRec.GetBool("auto_link_email") && emailLower != "" && profile.EmailVerified {
		var matchedUID string
		if err := s.app.DB().NewQuery(
			"SELECT user_id FROM "+schema.ColUserProfiles+" WHERE LOWER(email) = {:email} LIMIT 1",
		).Bind(dbx.Params{"email": emailLower}).Row(&matchedUID); err == nil && matchedUID != "" {
			userID = matchedUID
		} else if localUser, err := s.app.FindAuthRecordByEmail("users", emailLower); err == nil && localUser != nil {
			userID = localUser.Id
		}
	}

	// 3. JIT provisioning (supports empty-email social users).
	if userID == "" {
		if !providerRec.GetBool("auto_register") {
			return nil, fmt.Errorf("%w: 该登录源未开启自动建号，请联系管理员开通账号", ErrForbidden)
		}
		generated, genErr := generateExternalUserID()
		if genErr != nil {
			return nil, genErr
		}
		userID = generated
	}

	// 4. Determine platform admin mapping.
	grantAdmin := false
	var adminEmails []string
	_ = providerRec.UnmarshalJSONField("admin_emails", &adminEmails)
	if emailLower != "" && profile.EmailVerified {
		for _, ae := range adminEmails {
			if strings.EqualFold(strings.TrimSpace(ae), emailLower) {
				grantAdmin = true
				break
			}
		}
	}
	if !grantAdmin && len(profile.Roles) > 0 {
		var adminRoles []string
		_ = providerRec.UnmarshalJSONField("admin_roles", &adminRoles)
		for _, ar := range adminRoles {
			target := strings.TrimSpace(ar)
			if target == "" {
				continue
			}
			for _, pr := range profile.Roles {
				if strings.EqualFold(strings.TrimSpace(pr), target) {
					grantAdmin = true
					break
				}
			}
			if grantAdmin {
				break
			}
		}
	}

	// 5. Upsert tb_user_profiles & enforce suspended check.
	profRec, profErr := s.app.FindFirstRecordByFilter(
		schema.ColUserProfiles,
		"user_id = {:uid}",
		dbx.Params{"uid": userID},
	)
	if profErr != nil && !errors.Is(profErr, sql.ErrNoRows) {
		return nil, profErr
	}
	if profRec != nil && strings.EqualFold(strings.TrimSpace(profRec.GetString("status")), "suspended") {
		return nil, fmt.Errorf("%w: 该账号已被停用，请联系平台管理员", ErrForbidden)
	}

	normHandle := sanitizeExternalHandle(profile.Handle)
	displayName := strings.TrimSpace(profile.Name)
	if displayName == "" {
		if normHandle != "" {
			displayName = normHandle
		} else if emailLower != "" {
			displayName = strings.Split(emailLower, "@")[0]
		} else if profRec != nil && strings.TrimSpace(profRec.GetString("name")) != "" {
			displayName = strings.TrimSpace(profRec.GetString("name"))
		} else {
			displayName = "用户"
		}
	}
	if utf8.RuneCountInString(displayName) > 120 {
		displayName = string([]rune(displayName)[:120])
	}

	if profRec == nil {
		col, colErr := s.app.FindCollectionByNameOrId(schema.ColUserProfiles)
		if colErr != nil {
			return nil, colErr
		}
		profRec = core.NewRecord(col)
		profRec.Set("user_id", userID)
		profRec.Set("max_tools", 0)
		profRec.Set("max_versions", 0)
		profRec.Set("can_invite", false)
		profRec.Set("status", "active")
		profRec.Set("platform_role", "user")
	}

	// Only persist verified emails onto tb_user_profiles so unverified IdP claims cannot squat
	// another user's email for future auto-linking or email-based workspace invitations.
	if emailLower != "" && profile.EmailVerified {
		profRec.Set("email", emailLower)
	}
	if displayName != "" {
		profRec.Set("name", displayName)
	}
	if normHandle != "" {
		profRec.Set("handle", normHandle)
	}
	if avatar := strings.TrimSpace(profile.AvatarURL); avatar != "" {
		if len(avatar) <= 500 {
			profRec.Set("avatar_url", avatar)
		}
	}
	if grantAdmin {
		profRec.Set("platform_role", "admin")
	} else if strings.TrimSpace(profRec.GetString("platform_role")) == "" {
		profRec.Set("platform_role", "user")
	}
	if strings.TrimSpace(profRec.GetString("status")) == "" {
		profRec.Set("status", "active")
	}
	if err := s.app.Save(profRec); err != nil {
		return nil, err
	}

	// 6. Ensure personal workspace exists and default_workspace_id is linked.
	if ws, wsErr := s.svc.EnsurePersonalWorkspace(userID, profRec.GetString("name")); wsErr == nil && ws != nil {
		if strings.TrimSpace(profRec.GetString("default_workspace_id")) == "" {
			profRec.Set("default_workspace_id", ws.Id)
			_ = s.app.Save(profRec)
		}
	}

	// 7. Upsert tb_external_identities.
	nowRFC := time.Now().UTC().Format(time.RFC3339)
	if extRec == nil {
		extCol, colErr := s.app.FindCollectionByNameOrId(schema.ColExternalIdentities)
		if colErr != nil {
			return nil, colErr
		}
		extRec = core.NewRecord(extCol)
		extRec.Set("provider_id", providerID)
		extRec.Set("provider_slug", providerSlug)
		extRec.Set("subject", subject)
		extRec.Set("user_id", userID)
	} else {
		extRec.Set("provider_slug", providerSlug)
		extRec.Set("user_id", userID)
	}
	extRec.Set("email", emailLower)
	extRec.Set("name", displayName)
	if avatar := strings.TrimSpace(profile.AvatarURL); len(avatar) <= 500 {
		extRec.Set("avatar_url", avatar)
	}
	extRec.Set("raw_profile", truncateRawProfile(profile.RawProfile))
	extRec.Set("last_login_at", nowRFC)
	if err := s.app.Save(extRec); err != nil {
		return nil, err
	}

	role := strings.ToLower(strings.TrimSpace(profRec.GetString("platform_role")))
	if role == "" {
		role = "user"
	}
	return &auth.Actor{
		ID:      userID,
		Email:   profRec.GetString("email"),
		Name:    profRec.GetString("name"),
		Handle:  profRec.GetString("handle"),
		Avatar:  profRec.GetString("avatar_url"),
		Role:    role,
		IsAdmin: role == "admin",
	}, nil
}

func (s *IdentityQuotaService) encryptOIDCSecret(plain string) (string, error) {
	trimmed := strings.TrimSpace(plain)
	if trimmed == "" {
		return "", nil
	}
	secret := s.getOIDCSecret()
	if secret == "" {
		return "", errors.New("platform secret is not configured for secretbox encryption")
	}
	return secretbox.EncryptString(secret, trimmed)
}

func (s *IdentityQuotaService) decryptOIDCSecret(encoded string) (string, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return "", nil
	}
	if !secretbox.IsEncrypted(trimmed) {
		return trimmed, nil
	}
	secret := s.getOIDCSecret()
	if secret == "" {
		return "", errors.New("platform secret is not configured for secretbox decryption")
	}
	return secretbox.DecryptString(secret, trimmed)
}

func (s *IdentityQuotaService) recordToOIDCProviderConfig(rec *core.Record) (auth.OIDCProviderConfig, error) {
	secretPlain, err := s.decryptOIDCSecret(rec.GetString("client_secret_enc"))
	if err != nil {
		return auth.OIDCProviderConfig{}, fmt.Errorf("decrypt client_secret for %s: %w", rec.GetString("slug"), err)
	}
	return auth.OIDCProviderConfig{
		ID:           rec.Id,
		Slug:         rec.GetString("slug"),
		Name:         rec.GetString("name"),
		ProviderType: rec.GetString("provider_type"),
		IssuerURL:    rec.GetString("issuer_url"),
		ClientID:     rec.GetString("client_id"),
		ClientSecret: secretPlain,
		Scopes:       rec.GetString("scopes"),
		AuthURL:      rec.GetString("auth_url"),
		TokenURL:     rec.GetString("token_url"),
		UserInfoURL:  rec.GetString("userinfo_url"),
		JWKSURL:      rec.GetString("jwks_url"),
	}, nil
}

func (s *IdentityQuotaService) recordToAdminOIDCProviderDTO(rec *core.Record, studioURL string) AdminOIDCProviderDTO {
	var adminEmails []string
	_ = rec.UnmarshalJSONField("admin_emails", &adminEmails)
	if adminEmails == nil {
		adminEmails = []string{}
	}
	var adminRoles []string
	_ = rec.UnmarshalJSONField("admin_roles", &adminRoles)
	if adminRoles == nil {
		adminRoles = []string{}
	}

	encSecret := strings.TrimSpace(rec.GetString("client_secret_enc"))
	hasSecret := encSecret != ""
	preview := ""
	if hasSecret {
		if plain, err := s.decryptOIDCSecret(encSecret); err == nil {
			preview = secretbox.MaskSecret(plain)
		} else {
			preview = "••••"
		}
	}

	src := rec.GetString("source")
	if src == "" {
		src = "db"
	}
	return AdminOIDCProviderDTO{
		ID:                  rec.Id,
		Slug:                rec.GetString("slug"),
		Name:                rec.GetString("name"),
		ProviderType:        rec.GetString("provider_type"),
		Enabled:             rec.GetBool("enabled"),
		IssuerURL:           rec.GetString("issuer_url"),
		ClientID:            rec.GetString("client_id"),
		HasClientSecret:     hasSecret,
		ClientSecretPreview: preview,
		Scopes:              rec.GetString("scopes"),
		AuthURL:             rec.GetString("auth_url"),
		TokenURL:            rec.GetString("token_url"),
		UserInfoURL:         rec.GetString("userinfo_url"),
		JWKSURL:             rec.GetString("jwks_url"),
		AutoRegister:        rec.GetBool("auto_register"),
		AutoLinkEmail:       rec.GetBool("auto_link_email"),
		AdminEmails:         adminEmails,
		AdminRoles:          adminRoles,
		Icon:                rec.GetString("icon"),
		DisplayOrder:        rec.GetInt("display_order"),
		Source:              src,
		CallbackURL:         BuildOIDCCallbackURL(studioURL, rec.GetString("slug")),
		Created:             rec.GetDateTime("created").String(),
		Updated:             rec.GetDateTime("updated").String(),
	}
}

func generateExternalUserID() (string, error) {
	var b strings.Builder
	b.WriteString("usr_")
	maxIdx := big.NewInt(int64(len(userIDAlphabet)))
	for i := 0; i < 15; i++ {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", err
		}
		b.WriteByte(userIDAlphabet[n.Int64()])
	}
	return b.String(), nil
}

func sanitizeExternalHandle(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	if low == "" {
		return ""
	}
	clean := oidcHandleCleanRe.ReplaceAllString(low, "_")
	clean = strings.Trim(clean, "_-")
	if len(clean) > 64 {
		clean = clean[:64]
	}
	return clean
}

func truncateRawProfile(raw map[string]any) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	encoded, err := json.Marshal(raw)
	if err == nil && len(encoded) <= 15*1024 {
		return raw
	}
	slim := make(map[string]any)
	for _, k := range []string{"sub", "union_id", "open_id", "name", "username", "preferred_username", "email", "email_verified", "picture", "avatar_url", "roles"} {
		if v, ok := raw[k]; ok {
			slim[k] = v
		}
	}
	return slim
}

func normalizeLowerStringList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, item := range in {
		v := strings.ToLower(strings.TrimSpace(item))
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func normalizeStringList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, item := range in {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func derefTrim(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}
