package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
)

const (
	defaultDevVersion = "dev"

	// RuntimeProfileStrict applies conservative public-internet defaults for jobs, functions, and workflows.
	RuntimeProfileStrict = "strict"
	// RuntimeProfileIntranet applies relaxed enterprise-intranet defaults for self-hosted internal deployments.
	RuntimeProfileIntranet = "intranet"
)

// AppVersion identifies the ToolBay server version (overridable via -ldflags "-X ...").
var AppVersion = defaultDevVersion

func init() {
	info, ok := debug.ReadBuildInfo()
	AppVersion = resolveDefaultAppVersion(AppVersion, info, ok)
}

func resolveDefaultAppVersion(current string, info *debug.BuildInfo, ok bool) string {
	trimmed := strings.TrimSpace(current)
	if trimmed != "" && trimmed != defaultDevVersion {
		return trimmed
	}
	if !ok || info == nil {
		return defaultDevVersion
	}
	if modVer := strings.TrimSpace(info.Main.Version); modVer != "" && modVer != "(devel)" {
		return modVer
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = strings.TrimSpace(s.Value)
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev != "" {
		if len(rev) > 7 {
			rev = rev[:7]
		}
		if dirty {
			return defaultDevVersion + "+" + rev + "-dirty"
		}
		return defaultDevVersion + "+" + rev
	}
	return defaultDevVersion
}

// ParseRuntimeProfile normalizes TOOLBAY_RUNTIME_PROFILE into "strict" or "intranet" (defaulting to "strict").
func ParseRuntimeProfile(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case RuntimeProfileIntranet:
		return RuntimeProfileIntranet
	default:
		return RuntimeProfileStrict
	}
}

type runtimeProfileDefaults struct {
	jobsMinIntervalMinutes int
	jobsMaxConcurrent      int
	jobsMaxPerTool         int
	fnMaxConcurrent        int
	fnMaxPerTool           int
	fnMaxTimeoutSeconds    int
	fnMaxMemoryMB          int
	workflowMaxPerTool     int
	workflowMaxConcurrent  int
}

func defaultsForProfile(profile string) runtimeProfileDefaults {
	if profile == RuntimeProfileIntranet {
		return runtimeProfileDefaults{
			jobsMinIntervalMinutes: 1,
			jobsMaxConcurrent:      4,
			jobsMaxPerTool:         10,
			fnMaxConcurrent:        16,
			fnMaxPerTool:           30,
			fnMaxTimeoutSeconds:    60,
			fnMaxMemoryMB:          64,
			workflowMaxPerTool:     20,
			workflowMaxConcurrent:  4,
		}
	}
	return runtimeProfileDefaults{
		jobsMinIntervalMinutes: 15,
		jobsMaxConcurrent:      2,
		jobsMaxPerTool:         3,
		fnMaxConcurrent:        8,
		fnMaxPerTool:           10,
		fnMaxTimeoutSeconds:    30,
		fnMaxMemoryMB:          32,
		workflowMaxPerTool:     5,
		workflowMaxConcurrent:  2,
	}
}

// Config holds runtime settings for ToolBay.
type Config struct {
	Port                     int
	SandboxPort              int
	SandboxBaseURL           string
	SandboxWildcardDomain    string
	SandboxWildcardScheme    string
	StudioURL                string
	AuthPBURL                string
	DataDir                  string
	AdminEmail               string
	AdminPassword            string
	Secret                   string
	SeedDemos                bool
	MaxToolsPerUser          int
	MaxVersionsPerTool       int
	RequireInviteCode        bool
	TurnstileSiteKey         string
	TurnstileSecretKey       string
	CustomDomains            map[string]string
	GitHubToken              string
	MaxBlobBytes             int64
	MaxBlobTotalBytes        int64
	AllowPrivateWebhooks     bool
	OIDCSlug                 string
	OIDCName                 string
	OIDCType                 string
	OIDCIssuer               string
	OIDCClientID             string
	OIDCClientSecret         string
	OIDCScopes               string
	OIDCAutoRegister         bool
	OIDCAutoLinkEmail        bool
	OIDCAdminEmails          []string
	OIDCAdminRoles           []string
	OIDCProvidersJSON        string
	DisablePasswordLogin     bool
	SessionTTLHours          int
	NotifyTickSeconds        int
	RuntimeProfile           string
	JobsEnabled              bool
	JobsMinIntervalMinutes   int
	JobsMaxConcurrent        int
	JobsMaxMemoryMB          int
	JobsMaxTimeoutSeconds    int
	JobsMaxPerTool           int
	JobsTickSeconds          int
	FnEnabled                bool
	FnMaxConcurrent          int
	FnMaxMemoryMB            int
	FnMaxTimeoutSeconds      int
	FnMaxPerTool             int
	WorkflowEnabled          bool
	WorkflowMaxPerTool       int
	WorkflowMaxConcurrent    int
	StreamIdleTimeoutSeconds int
	StreamMaxDurationSeconds int
	RegisterIPPerHour        int
	RegisterIPBurst          int
	RegisterGlobalPerHour    int
	RegisterGlobalBurst      int
}

// IsIntranetProfile reports whether the active runtime profile is "intranet".
func (c *Config) IsIntranetProfile() bool {
	return c != nil && ParseRuntimeProfile(c.RuntimeProfile) == RuntimeProfileIntranet
}

// Load reads configuration from environment variables and ensures persistent secret setup.
func Load() (*Config, error) {
	dataDir := envOrDefault("TOOLBAY_DATA_DIR", "./pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}

	secret := strings.TrimSpace(os.Getenv("TOOLBAY_SECRET"))
	if secret == "" {
		secretPath := filepath.Join(dataDir, ".toolbay_secret")
		if raw, err := os.ReadFile(secretPath); err == nil && len(strings.TrimSpace(string(raw))) >= 32 {
			secret = strings.TrimSpace(string(raw))
		} else {
			buf := make([]byte, 32)
			if _, err := rand.Read(buf); err != nil {
				return nil, err
			}
			secret = hex.EncodeToString(buf)
			if err := os.WriteFile(secretPath, []byte(secret+"\n"), 0o600); err != nil {
				return nil, err
			}
		}
	}

	wildcardScheme, wildcardDomain := ParseWildcardDomain(os.Getenv("TOOLBAY_SANDBOX_WILDCARD_DOMAIN"))
	studioURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TOOLBAY_STUDIO_URL")), "/")
	if studioURL == "" && strings.HasPrefix(wildcardDomain, "app.") {
		studioURL = fmt.Sprintf("%s://%s", wildcardScheme, strings.TrimPrefix(wildcardDomain, "app."))
	}

	runtimeProfile := ParseRuntimeProfile(os.Getenv("TOOLBAY_RUNTIME_PROFILE"))
	prof := defaultsForProfile(runtimeProfile)

	return &Config{
		Port:                     envInt("TOOLBAY_PORT", 6080),
		SandboxPort:              envInt("TOOLBAY_SANDBOX_PORT", 6081),
		SandboxBaseURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("TOOLBAY_SANDBOX_BASE_URL")), "/"),
		SandboxWildcardDomain:    wildcardDomain,
		SandboxWildcardScheme:    wildcardScheme,
		StudioURL:                studioURL,
		AuthPBURL:                strings.TrimRight(strings.TrimSpace(os.Getenv("TOOLBAY_AUTH_PB_URL")), "/"),
		DataDir:                  dataDir,
		AdminEmail:               envOrDefault("TOOLBAY_ADMIN_EMAIL", "admin@toolbay.local"),
		AdminPassword:            envOrDefault("TOOLBAY_ADMIN_PASSWORD", "toolbay-admin-2026"),
		Secret:                   secret,
		SeedDemos:                envBool("TOOLBAY_SEED_DEMOS", true),
		MaxToolsPerUser:          envIntAllowZero("TOOLBAY_MAX_TOOLS_PER_USER", 5),
		MaxVersionsPerTool:       envIntAllowZero("TOOLBAY_MAX_VERSIONS_PER_TOOL", 3),
		RequireInviteCode:        envBool("TOOLBAY_REQUIRE_INVITE", false),
		TurnstileSiteKey:         strings.TrimSpace(os.Getenv("TOOLBAY_TURNSTILE_SITE_KEY")),
		TurnstileSecretKey:       strings.TrimSpace(os.Getenv("TOOLBAY_TURNSTILE_SECRET_KEY")),
		CustomDomains:            ParseCustomDomains(os.Getenv("TOOLBAY_CUSTOM_DOMAINS")),
		GitHubToken:              strings.TrimSpace(os.Getenv("TOOLBAY_GITHUB_TOKEN")),
		MaxBlobBytes:             envInt64("TOOLBAY_MAX_BLOB_BYTES", 15*1024*1024),
		MaxBlobTotalBytes:        envInt64("TOOLBAY_MAX_BLOB_TOTAL_BYTES", 200*1024*1024),
		AllowPrivateWebhooks:     envBool("TOOLBAY_ALLOW_PRIVATE_WEBHOOKS", false),
		OIDCSlug:                 strings.ToLower(envOrDefault("TOOLBAY_OIDC_SLUG", "oidc")),
		OIDCName:                 envOrDefault("TOOLBAY_OIDC_NAME", "SSO 登录"),
		OIDCType:                 strings.ToLower(envOrDefault("TOOLBAY_OIDC_TYPE", "oidc")),
		OIDCIssuer:               strings.TrimRight(strings.TrimSpace(os.Getenv("TOOLBAY_OIDC_ISSUER")), "/"),
		OIDCClientID:             strings.TrimSpace(os.Getenv("TOOLBAY_OIDC_CLIENT_ID")),
		OIDCClientSecret:         strings.TrimSpace(os.Getenv("TOOLBAY_OIDC_CLIENT_SECRET")),
		OIDCScopes:               envOrDefault("TOOLBAY_OIDC_SCOPES", "openid profile email"),
		OIDCAutoRegister:         envBool("TOOLBAY_OIDC_AUTO_REGISTER", true),
		OIDCAutoLinkEmail:        envBool("TOOLBAY_OIDC_AUTO_LINK_EMAIL", true),
		OIDCAdminEmails:          ParseCSVList(os.Getenv("TOOLBAY_OIDC_ADMIN_EMAILS"), true),
		OIDCAdminRoles:           ParseCSVList(os.Getenv("TOOLBAY_OIDC_ADMIN_ROLES"), false),
		OIDCProvidersJSON:        strings.TrimSpace(os.Getenv("TOOLBAY_OIDC_PROVIDERS_JSON")),
		DisablePasswordLogin:     envBool("TOOLBAY_DISABLE_PASSWORD_LOGIN", false),
		SessionTTLHours:          envInt("TOOLBAY_SESSION_TTL_HOURS", 168),
		NotifyTickSeconds:        clampInt(envInt("TOOLBAY_NOTIFY_TICK_SECONDS", 15), 5, 60),
		RuntimeProfile:           runtimeProfile,
		JobsEnabled:              envBool("TOOLBAY_JOBS_ENABLED", true),
		JobsMinIntervalMinutes:   clampInt(envInt("TOOLBAY_JOBS_MIN_INTERVAL_MINUTES", prof.jobsMinIntervalMinutes), 1, 1440),
		JobsMaxConcurrent:        clampInt(envInt("TOOLBAY_JOBS_MAX_CONCURRENT", prof.jobsMaxConcurrent), 1, 16),
		JobsMaxMemoryMB:          clampInt(envInt("TOOLBAY_JOBS_MAX_MEMORY_MB", 32), 16, 256),
		JobsMaxTimeoutSeconds:    clampInt(envInt("TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS", 120), 10, 300),
		JobsMaxPerTool:           clampInt(envInt("TOOLBAY_JOBS_MAX_PER_TOOL", prof.jobsMaxPerTool), 1, 50),
		JobsTickSeconds:          clampInt(envInt("TOOLBAY_JOBS_TICK_SECONDS", 15), 5, 60),
		FnEnabled:                envBool("TOOLBAY_FN_ENABLED", true),
		FnMaxConcurrent:          clampInt(envInt("TOOLBAY_FN_MAX_CONCURRENT", prof.fnMaxConcurrent), 1, 64),
		FnMaxMemoryMB:            clampInt(envInt("TOOLBAY_FN_MAX_MEMORY_MB", prof.fnMaxMemoryMB), 16, 256),
		FnMaxTimeoutSeconds:      clampInt(envInt("TOOLBAY_FN_MAX_TIMEOUT_SECONDS", prof.fnMaxTimeoutSeconds), 1, 120),
		FnMaxPerTool:             clampInt(envInt("TOOLBAY_FN_MAX_PER_TOOL", prof.fnMaxPerTool), 1, 100),
		WorkflowEnabled:          envBool("TOOLBAY_WORKFLOW_ENABLED", true),
		WorkflowMaxPerTool:       clampInt(envInt("TOOLBAY_WORKFLOW_MAX_PER_TOOL", prof.workflowMaxPerTool), 1, 100),
		WorkflowMaxConcurrent:    clampInt(envInt("TOOLBAY_WORKFLOW_MAX_CONCURRENT", prof.workflowMaxConcurrent), 1, 32),
		StreamIdleTimeoutSeconds: clampInt(envInt("TOOLBAY_STREAM_IDLE_TIMEOUT_SECONDS", 60), 5, 300),
		StreamMaxDurationSeconds: clampInt(envInt("TOOLBAY_STREAM_MAX_DURATION_SECONDS", 300), 10, 1800),
		RegisterIPPerHour:        clampInt(envIntAllowZero("TOOLBAY_REGISTER_IP_PER_HOUR", 0), 0, 1000),
		RegisterIPBurst:          clampInt(envIntAllowZero("TOOLBAY_REGISTER_IP_BURST", 0), 0, 200),
		RegisterGlobalPerHour:    clampInt(envIntAllowZero("TOOLBAY_REGISTER_GLOBAL_PER_HOUR", 0), 0, 10000),
		RegisterGlobalBurst:      clampInt(envIntAllowZero("TOOLBAY_REGISTER_GLOBAL_BURST", 0), 0, 1000),
	}, nil
}

// ParseWildcardDomain normalizes TOOLBAY_SANDBOX_WILDCARD_DOMAIN into a scheme and bare domain.
func ParseWildcardDomain(raw string) (scheme, domain string) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", ""
	}
	scheme = "https"
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "http://") {
		scheme = "http"
		v = v[7:]
	} else if strings.HasPrefix(lower, "https://") {
		scheme = "https"
		v = v[8:]
	}
	v = strings.TrimRight(v, "/")
	for {
		trimmed := strings.TrimPrefix(v, "*.")
		trimmed = strings.TrimPrefix(trimmed, ".")
		if trimmed == v {
			break
		}
		v = trimmed
	}
	v = strings.ToLower(v)
	if v == "" {
		return "", ""
	}
	return scheme, v
}

// ParseCustomDomains parses TOOLBAY_CUSTOM_DOMAINS (comma-separated host=slug) into a normalized host->slug map.
func ParseCustomDomains(raw string) map[string]string {
	out := make(map[string]string)
	for _, entry := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) != 2 {
			continue
		}
		host := strings.TrimSpace(parts[0])
		slug := strings.ToLower(strings.TrimSpace(parts[1]))
		lowerHost := strings.ToLower(host)
		if strings.HasPrefix(lowerHost, "http://") {
			host = host[7:]
		} else if strings.HasPrefix(lowerHost, "https://") {
			host = host[8:]
		}
		host = strings.TrimRight(strings.ToLower(strings.TrimSpace(host)), "/")
		if parsed, _, err := net.SplitHostPort(host); err == nil {
			host = strings.Trim(parsed, "[]")
		} else if idx := strings.LastIndexByte(host, ':'); idx > 0 && !strings.Contains(host[idx+1:], "]") {
			host = strings.Trim(host[:idx], "[]")
		} else {
			host = strings.Trim(host, "[]")
		}
		if host == "" || slug == "" || strings.ContainsAny(host, " \t/\\") || strings.ContainsAny(slug, " \t/\\") {
			continue
		}
		out[host] = slug
	}
	return out
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func envInt64(key string, fallback int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func envIntAllowZero(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// ParseCSVList splits a comma-separated string into unique trimmed non-empty entries.
func ParseCSVList(raw string, lower bool) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		v := strings.TrimSpace(part)
		if lower {
			v = strings.ToLower(v)
		}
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

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
