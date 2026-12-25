package notify

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"

	"github.com/Sivan757/toolbay/internal/secretbox"
)

const (
	ProviderTypeUpstreamMCP  = "upstream_mcp"
	ProviderTypeLLMProvider  = "llm_provider"
	ProviderTypeExternalHTTP = "external_http"
)

// IsNotificationProvider reports whether providerType is a notification channel suitable for notify rules.
func IsNotificationProvider(providerType string) bool {
	switch strings.ToLower(strings.TrimSpace(providerType)) {
	case ProviderTypeFeishuWebhook, ProviderTypeGenericWebhook, ProviderTypeFeishuAppBot:
		return true
	default:
		return false
	}
}

// ResolvedConnection holds decrypted host-only connection parameters for sandbox/MCP runtime bridges.
// Raw secrets MUST NEVER be serialized into QuickJS or returned to frontend clients.
type ResolvedConnection struct {
	ID           string
	Name         string
	Scope        string
	WorkspaceID  string
	ProviderType string
	BaseURL      string
	EndpointURL  string
	DefaultModel string
	Protocol     string
	Headers      map[string]string
	AuthHeaders  map[string]string
	SecretValues []string
}

func isHardBlockedConnHost(rawHost string) bool {
	h := strings.ToLower(strings.TrimRight(strings.TrimSpace(rawHost), "."))
	h = strings.Trim(h, "[]")
	if h == "" {
		return true
	}
	switch h {
	case "localhost", "localhost.localdomain",
		"metadata.google.internal", "metadata.goog", "metadata.aws.internal",
		"instance-data", "instance-data.ec2.internal":
		return true
	}
	if strings.HasSuffix(h, ".localhost") {
		return true
	}
	addr, err := netip.ParseAddr(h)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
		return true
	}
	if addr == netip.MustParseAddr("100.100.100.200") || addr == netip.MustParseAddr("fd00:ec2::254") {
		return true
	}
	if netip.MustParsePrefix("169.254.0.0/16").Contains(addr) || netip.MustParsePrefix("fe80::/10").Contains(addr) {
		return true
	}
	return false
}

func validateExternalEndpointURL(rawURL string, allowPrivate bool, allowedPrivateHosts []string) (string, string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", "", fmt.Errorf("%w: endpoint url is required", ErrValidation)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", "", fmt.Errorf("%w: invalid url: %v", ErrValidation, err)
	}
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return "", "", fmt.Errorf("%w: url must include a valid host", ErrValidation)
	}
	// Always block cloud metadata/link-local/loopback unless allowPrivate is explicitly enabled for local test mocks
	// (and even when allowPrivate is true, cloud metadata IPs/hosts are STILL hard-blocked).
	if isCloudMetadataHost(host) {
		return "", "", fmt.Errorf("%w: host %q is permanently blocked (cloud metadata)", ErrValidation, host)
	}
	hostAllowPrivate := allowPrivate
	if !hostAllowPrivate && !isHardBlockedConnHost(host) {
		for _, allowed := range allowedPrivateHosts {
			if strings.EqualFold(strings.TrimRight(strings.TrimSpace(allowed), "."), host) {
				hostAllowPrivate = true
				break
			}
		}
	}
	clean, err := ValidateOutboundURL(trimmed, hostAllowPrivate)
	if err != nil {
		return "", "", err
	}
	return strings.TrimRight(clean, "/"), host, nil
}

func isCloudMetadataHost(host string) bool {
	h := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	h = strings.Trim(h, "[]")
	switch h {
	case "metadata.google.internal", "metadata.goog", "metadata.aws.internal",
		"instance-data", "instance-data.ec2.internal":
		return true
	}
	addr, err := netip.ParseAddr(h)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if addr == netip.MustParseAddr("100.100.100.200") || addr == netip.MustParseAddr("fd00:ec2::254") {
		return true
	}
	if netip.MustParsePrefix("169.254.0.0/16").Contains(addr) || netip.MustParsePrefix("fe80::/10").Contains(addr) {
		return true
	}
	return false
}

func parseExtraHeaders(rawConfig, existingConfig map[string]any) (map[string]string, []string, error) {
	var headers map[string]string
	rawHeaders, exists := rawConfig["headers"]
	if !exists {
		rawHeaders, exists = rawConfig["custom_headers"]
	}
	if exists {
		parsed, err := parseCustomHeaders(rawHeaders)
		if err != nil {
			return nil, nil, err
		}
		headers = parsed
	} else if existingConfig != nil {
		if existingHeaders, ok := existingConfig["headers"]; ok {
			if parsed, err := parseCustomHeaders(existingHeaders); err == nil {
				headers = parsed
			}
		}
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	return headers, names, nil
}

func applyExternalAuthHeaders(req *http.Request, providerType string, cfg map[string]any) {
	headers, authHeaders, _ := extractResolvedHeaders(providerType, cfg)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for k, v := range authHeaders {
		req.Header.Set(k, v)
	}
}

func extractResolvedHeaders(providerType string, cfg map[string]any) (headers map[string]string, authHeaders map[string]string, secrets []string) {
	headers = map[string]string{}
	authHeaders = map[string]string{}
	addSecret := func(v string) {
		if len(v) >= 4 {
			secrets = append(secrets, v)
		}
	}

	if rawH, ok := cfg["headers"]; ok {
		if parsed, err := parseCustomHeaders(rawH); err == nil {
			for k, v := range parsed {
				headers[k] = v
			}
		}
	}

	switch providerType {
	case ProviderTypeLLMProvider:
		apiKey := stringFromMap(cfg, "api_key")
		protocol := strings.ToLower(stringFromMap(cfg, "protocol"))
		if protocol == "" {
			protocol = "openai_compatible"
		}
		if apiKey != "" {
			addSecret(apiKey)
			if protocol == "anthropic" {
				authHeaders["x-api-key"] = apiKey
			} else {
				authHeaders["Authorization"] = "Bearer " + apiKey
			}
		}
	case ProviderTypeUpstreamMCP, ProviderTypeExternalHTTP:
		authType := strings.ToLower(stringFromMap(cfg, "auth_type"))
		switch authType {
		case "bearer":
			tok := stringFromMap(cfg, "bearer_token")
			if tok != "" {
				addSecret(tok)
				authHeaders["Authorization"] = "Bearer " + tok
			}
		case "header":
			hName := stringFromMap(cfg, "auth_header_name")
			hVal := stringFromMap(cfg, "auth_header_value")
			if hName != "" && hVal != "" {
				addSecret(hVal)
				authHeaders[hName] = hVal
			}
		case "basic":
			user := stringFromMap(cfg, "username")
			pass := stringFromMap(cfg, "password")
			if user != "" || pass != "" {
				encoded := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
				addSecret(pass)
				addSecret(encoded)
				authHeaders["Authorization"] = "Basic " + encoded
			}
		}
	}
	return headers, authHeaders, secrets
}

// --- UpstreamMCPAdapter ---

type UpstreamMCPAdapter struct{}

func (a *UpstreamMCPAdapter) Type() string { return ProviderTypeUpstreamMCP }

func (a *UpstreamMCPAdapter) ValidateAndNormalize(rawConfig, existingConfig map[string]any, allowPrivate bool) (map[string]any, map[string]any, error) {
	return a.ValidateWithPrivateHosts(rawConfig, existingConfig, allowPrivate, nil)
}

func (a *UpstreamMCPAdapter) ValidateWithPrivateHosts(rawConfig, existingConfig map[string]any, allowPrivate bool, allowedPrivateHosts []string) (map[string]any, map[string]any, error) {
	endpoint := stringFromMap(rawConfig, "endpoint_url")
	if endpoint == "" {
		endpoint = stringFromMap(rawConfig, "url")
	}
	if endpoint == "" && existingConfig != nil {
		endpoint = stringFromMap(existingConfig, "endpoint_url")
	}
	cleanURL, host, err := validateExternalEndpointURL(endpoint, allowPrivate, allowedPrivateHosts)
	if err != nil {
		return nil, nil, err
	}

	authType := strings.ToLower(stringFromMap(rawConfig, "auth_type"))
	if authType == "" && existingConfig != nil {
		authType = strings.ToLower(stringFromMap(existingConfig, "auth_type"))
	}
	if authType == "" {
		authType = "none"
	}
	switch authType {
	case "none", "bearer", "header":
	default:
		return nil, nil, fmt.Errorf("%w: upstream_mcp auth_type must be none, bearer, or header", ErrValidation)
	}

	clearSecret := boolFromMap(rawConfig, "clear_secret")
	bearerTok := stringFromMap(rawConfig, "bearer_token")
	if bearerTok == "" && !clearSecret && existingConfig != nil {
		bearerTok = stringFromMap(existingConfig, "bearer_token")
	}
	authHeaderName := stringFromMap(rawConfig, "auth_header_name")
	if authHeaderName == "" && existingConfig != nil {
		authHeaderName = stringFromMap(existingConfig, "auth_header_name")
	}
	authHeaderVal := stringFromMap(rawConfig, "auth_header_value")
	if authHeaderVal == "" && !clearSecret && existingConfig != nil {
		authHeaderVal = stringFromMap(existingConfig, "auth_header_value")
	}

	if authType == "bearer" && bearerTok == "" {
		return nil, nil, fmt.Errorf("%w: bearer_token is required when auth_type is bearer", ErrValidation)
	}
	if authType == "header" {
		if authHeaderName == "" || strings.ContainsAny(authHeaderName, "\r\n: \t") {
			return nil, nil, fmt.Errorf("%w: valid auth_header_name is required when auth_type is header", ErrValidation)
		}
		if authHeaderVal == "" {
			return nil, nil, fmt.Errorf("%w: auth_header_value is required when auth_type is header", ErrValidation)
		}
	}

	headers, headerNames, err := parseExtraHeaders(rawConfig, existingConfig)
	if err != nil {
		return nil, nil, err
	}

	norm := map[string]any{
		"endpoint_url": cleanURL,
		"auth_type":    authType,
	}
	if authType == "bearer" && bearerTok != "" {
		norm["bearer_token"] = bearerTok
	}
	if authType == "header" {
		norm["auth_header_name"] = authHeaderName
		if authHeaderVal != "" {
			norm["auth_header_value"] = authHeaderVal
		}
	}
	if len(headers) > 0 {
		norm["headers"] = headers
	}

	hasSecret := (authType == "bearer" && bearerTok != "") || (authType == "header" && authHeaderVal != "")
	preview := map[string]any{
		"endpoint_url_masked": secretbox.MaskURL(cleanURL),
		"host":                host,
		"auth_type":           authType,
		"has_secret":          hasSecret,
		"header_names":        headerNames,
	}
	return norm, preview, nil
}

func (a *UpstreamMCPAdapter) Send(ctx context.Context, client *http.Client, config map[string]any, _ RenderedMessage) SendResult {
	endpoint := stringFromMap(config, "endpoint_url")
	if endpoint == "" {
		return SendResult{Success: false, Error: "missing upstream_mcp endpoint_url"}
	}
	probe := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "toolbay-probe", "version": "1.0"},
		},
	}
	body, _ := json.Marshal(probe)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return SendResult{Success: false, Error: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("User-Agent", "ToolBay-MCP/1.0")
	applyExternalAuthHeaders(req, ProviderTypeUpstreamMCP, config)

	resp, err := client.Do(req)
	if err != nil {
		return SendResult{Success: false, Error: err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxNotifyResponseReadBytes))
	excerpt := truncateUTF8(string(raw), maxNotifyResponseExcerpt)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return SendResult{Success: true, StatusCode: resp.StatusCode, ResponseExcerpt: excerpt}
	}
	return SendResult{
		Success:         false,
		StatusCode:      resp.StatusCode,
		Error:           fmt.Sprintf("upstream_mcp initialize returned HTTP %d", resp.StatusCode),
		ResponseExcerpt: excerpt,
	}
}

// --- LLMProviderAdapter ---

type LLMProviderAdapter struct{}

func (a *LLMProviderAdapter) Type() string { return ProviderTypeLLMProvider }

func (a *LLMProviderAdapter) ValidateAndNormalize(rawConfig, existingConfig map[string]any, allowPrivate bool) (map[string]any, map[string]any, error) {
	return a.ValidateWithPrivateHosts(rawConfig, existingConfig, allowPrivate, nil)
}

func (a *LLMProviderAdapter) ValidateWithPrivateHosts(rawConfig, existingConfig map[string]any, allowPrivate bool, allowedPrivateHosts []string) (map[string]any, map[string]any, error) {
	baseURL := stringFromMap(rawConfig, "base_url")
	if baseURL == "" {
		baseURL = stringFromMap(rawConfig, "url")
	}
	if baseURL == "" && existingConfig != nil {
		baseURL = stringFromMap(existingConfig, "base_url")
	}
	cleanURL, host, err := validateExternalEndpointURL(baseURL, allowPrivate, allowedPrivateHosts)
	if err != nil {
		return nil, nil, err
	}

	protocol := strings.ToLower(stringFromMap(rawConfig, "protocol"))
	if protocol == "" && existingConfig != nil {
		protocol = strings.ToLower(stringFromMap(existingConfig, "protocol"))
	}
	if protocol == "" {
		protocol = "openai_compatible"
	}
	switch protocol {
	case "openai_compatible", "anthropic":
	default:
		return nil, nil, fmt.Errorf("%w: llm_provider protocol must be openai_compatible or anthropic", ErrValidation)
	}

	clearSecret := boolFromMap(rawConfig, "clear_secret")
	apiKey := stringFromMap(rawConfig, "api_key")
	if apiKey == "" && !clearSecret && existingConfig != nil {
		apiKey = stringFromMap(existingConfig, "api_key")
	}
	if apiKey == "" {
		return nil, nil, fmt.Errorf("%w: api_key is required for llm_provider", ErrValidation)
	}
	if len(apiKey) > 1024 {
		return nil, nil, fmt.Errorf("%w: api_key exceeds 1024 characters", ErrValidation)
	}

	defaultModel := stringFromMap(rawConfig, "default_model")
	if defaultModel == "" && existingConfig != nil {
		if _, provided := rawConfig["default_model"]; !provided {
			defaultModel = stringFromMap(existingConfig, "default_model")
		}
	}
	if len(defaultModel) > 128 {
		return nil, nil, fmt.Errorf("%w: default_model exceeds 128 characters", ErrValidation)
	}

	headers, headerNames, err := parseExtraHeaders(rawConfig, existingConfig)
	if err != nil {
		return nil, nil, err
	}

	norm := map[string]any{
		"base_url": cleanURL,
		"api_key":  apiKey,
		"protocol": protocol,
	}
	if defaultModel != "" {
		norm["default_model"] = defaultModel
	}
	if len(headers) > 0 {
		norm["headers"] = headers
	}

	preview := map[string]any{
		"base_url_masked": secretbox.MaskURL(cleanURL),
		"host":            host,
		"protocol":        protocol,
		"default_model":   defaultModel,
		"has_api_key":     apiKey != "",
		"header_names":    headerNames,
	}
	return norm, preview, nil
}

func (a *LLMProviderAdapter) Send(ctx context.Context, client *http.Client, config map[string]any, _ RenderedMessage) SendResult {
	baseURL := strings.TrimRight(stringFromMap(config, "base_url"), "/")
	if baseURL == "" {
		return SendResult{Success: false, Error: "missing llm_provider base_url"}
	}
	protocol := strings.ToLower(stringFromMap(config, "protocol"))
	probeURL := baseURL + "/models"
	if protocol == "anthropic" && !strings.HasSuffix(baseURL, "/v1") {
		probeURL = baseURL + "/v1/models"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probeURL, nil)
	if err != nil {
		return SendResult{Success: false, Error: err.Error()}
	}
	req.Header.Set("User-Agent", "ToolBay-LLM/1.0")
	if protocol == "anthropic" {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	applyExternalAuthHeaders(req, ProviderTypeLLMProvider, config)

	resp, err := client.Do(req)
	if err != nil {
		return SendResult{Success: false, Error: err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxNotifyResponseReadBytes))
	excerpt := truncateUTF8(string(raw), maxNotifyResponseExcerpt)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return SendResult{Success: true, StatusCode: resp.StatusCode, ResponseExcerpt: excerpt}
	}
	return SendResult{
		Success:         false,
		StatusCode:      resp.StatusCode,
		Error:           fmt.Sprintf("llm_provider probe returned HTTP %d", resp.StatusCode),
		ResponseExcerpt: excerpt,
	}
}

// --- ExternalHTTPAdapter ---

type ExternalHTTPAdapter struct{}

func (a *ExternalHTTPAdapter) Type() string { return ProviderTypeExternalHTTP }

func (a *ExternalHTTPAdapter) ValidateAndNormalize(rawConfig, existingConfig map[string]any, allowPrivate bool) (map[string]any, map[string]any, error) {
	return a.ValidateWithPrivateHosts(rawConfig, existingConfig, allowPrivate, nil)
}

func (a *ExternalHTTPAdapter) ValidateWithPrivateHosts(rawConfig, existingConfig map[string]any, allowPrivate bool, allowedPrivateHosts []string) (map[string]any, map[string]any, error) {
	baseURL := stringFromMap(rawConfig, "base_url")
	if baseURL == "" {
		baseURL = stringFromMap(rawConfig, "url")
	}
	if baseURL == "" && existingConfig != nil {
		baseURL = stringFromMap(existingConfig, "base_url")
	}
	cleanURL, host, err := validateExternalEndpointURL(baseURL, allowPrivate, allowedPrivateHosts)
	if err != nil {
		return nil, nil, err
	}

	authType := strings.ToLower(stringFromMap(rawConfig, "auth_type"))
	if authType == "" && existingConfig != nil {
		authType = strings.ToLower(stringFromMap(existingConfig, "auth_type"))
	}
	if authType == "" {
		authType = "none"
	}
	switch authType {
	case "none", "bearer", "header", "basic":
	default:
		return nil, nil, fmt.Errorf("%w: external_http auth_type must be none, bearer, header, or basic", ErrValidation)
	}

	clearSecret := boolFromMap(rawConfig, "clear_secret")
	bearerTok := stringFromMap(rawConfig, "bearer_token")
	if bearerTok == "" && !clearSecret && existingConfig != nil {
		bearerTok = stringFromMap(existingConfig, "bearer_token")
	}
	authHeaderName := stringFromMap(rawConfig, "auth_header_name")
	if authHeaderName == "" && existingConfig != nil {
		authHeaderName = stringFromMap(existingConfig, "auth_header_name")
	}
	authHeaderVal := stringFromMap(rawConfig, "auth_header_value")
	if authHeaderVal == "" && !clearSecret && existingConfig != nil {
		authHeaderVal = stringFromMap(existingConfig, "auth_header_value")
	}
	username := stringFromMap(rawConfig, "username")
	if username == "" && existingConfig != nil {
		username = stringFromMap(existingConfig, "username")
	}
	password := stringFromMap(rawConfig, "password")
	if password == "" && !clearSecret && existingConfig != nil {
		password = stringFromMap(existingConfig, "password")
	}

	switch authType {
	case "bearer":
		if bearerTok == "" {
			return nil, nil, fmt.Errorf("%w: bearer_token is required when auth_type is bearer", ErrValidation)
		}
	case "header":
		if authHeaderName == "" || strings.ContainsAny(authHeaderName, "\r\n: \t") {
			return nil, nil, fmt.Errorf("%w: valid auth_header_name is required when auth_type is header", ErrValidation)
		}
		if authHeaderVal == "" {
			return nil, nil, fmt.Errorf("%w: auth_header_value is required when auth_type is header", ErrValidation)
		}
	case "basic":
		if username == "" && password == "" {
			return nil, nil, fmt.Errorf("%w: username or password is required when auth_type is basic", ErrValidation)
		}
	}

	headers, headerNames, err := parseExtraHeaders(rawConfig, existingConfig)
	if err != nil {
		return nil, nil, err
	}

	norm := map[string]any{
		"base_url":  cleanURL,
		"auth_type": authType,
	}
	switch authType {
	case "bearer":
		norm["bearer_token"] = bearerTok
	case "header":
		norm["auth_header_name"] = authHeaderName
		norm["auth_header_value"] = authHeaderVal
	case "basic":
		norm["username"] = username
		norm["password"] = password
	}
	if len(headers) > 0 {
		norm["headers"] = headers
	}

	hasSecret := (authType == "bearer" && bearerTok != "") ||
		(authType == "header" && authHeaderVal != "") ||
		(authType == "basic" && password != "")

	preview := map[string]any{
		"base_url_masked": secretbox.MaskURL(cleanURL),
		"host":            host,
		"auth_type":       authType,
		"has_secret":      hasSecret,
		"header_names":    headerNames,
	}
	return norm, preview, nil
}

func (a *ExternalHTTPAdapter) Send(ctx context.Context, client *http.Client, config map[string]any, _ RenderedMessage) SendResult {
	baseURL := stringFromMap(config, "base_url")
	if baseURL == "" {
		return SendResult{Success: false, Error: "missing external_http base_url"}
	}
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req, err := http.NewRequestWithContext(ctx, method, baseURL, nil)
		if err != nil {
			return SendResult{Success: false, Error: err.Error()}
		}
		req.Header.Set("User-Agent", "ToolBay-Conn/1.0")
		applyExternalAuthHeaders(req, ProviderTypeExternalHTTP, config)
		resp, err := client.Do(req)
		if err != nil {
			return SendResult{Success: false, Error: err.Error()}
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxNotifyResponseReadBytes))
		_ = resp.Body.Close()
		excerpt := truncateUTF8(string(raw), maxNotifyResponseExcerpt)
		if method == http.MethodHead && resp.StatusCode == http.StatusMethodNotAllowed {
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return SendResult{Success: true, StatusCode: resp.StatusCode, ResponseExcerpt: excerpt}
		}
		return SendResult{
			Success:         false,
			StatusCode:      resp.StatusCode,
			Error:           fmt.Sprintf("external_http probe returned HTTP %d", resp.StatusCode),
			ResponseExcerpt: excerpt,
		}
	}
	return SendResult{Success: false, Error: "external_http probe failed"}
}

type privateHostAwareAdapter interface {
	ValidateWithPrivateHosts(rawConfig, existingConfig map[string]any, allowPrivate bool, allowedPrivateHosts []string) (map[string]any, map[string]any, error)
}
