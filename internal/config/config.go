package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const AppVersion = "0.1.0"

// Config holds runtime settings for ToolBay.
type Config struct {
	Port           int
	SandboxPort    int
	SandboxBaseURL string
	AuthPBURL      string
	DataDir        string
	AdminEmail     string
	AdminPassword  string
	Secret         string
	SeedDemos      bool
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

	return &Config{
		Port:           envInt("TOOLBAY_PORT", 6080),
		SandboxPort:    envInt("TOOLBAY_SANDBOX_PORT", 6081),
		SandboxBaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("TOOLBAY_SANDBOX_BASE_URL")), "/"),
		AuthPBURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("TOOLBAY_AUTH_PB_URL")), "/"),
		DataDir:        dataDir,
		AdminEmail:     envOrDefault("TOOLBAY_ADMIN_EMAIL", "admin@toolbay.local"),
		AdminPassword:  envOrDefault("TOOLBAY_ADMIN_PASSWORD", "toolbay-admin-2026"),
		Secret:         secret,
		SeedDemos:      envBool("TOOLBAY_SEED_DEMOS", true),
	}, nil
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

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
