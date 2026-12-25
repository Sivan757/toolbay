package skills

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"strings"
)

// DefaultServerPlaceholder is the canonical server URL inside embedded SKILL.md
// and reference guides, rewritten dynamically to match the serving instance's origin.
const DefaultServerPlaceholder = "https://toolbay.kapukapu.cn"

//go:embed SKILL.md references/*.md
var skillFS embed.FS

//go:embed toolbay-cli.tgz
var cliTarball []byte

// TopicSpec defines canonical metadata for a modular reference guide.
type TopicSpec struct {
	ID    string
	File  string
	Title string
	When  string
}

// TopicMeta describes one reference module in the public skill manifest.
type TopicMeta struct {
	ID     string `json:"id"`
	File   string `json:"file"`
	Title  string `json:"title"`
	When   string `json:"when"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// ManifestDTO describes the progressive skill entry point and all loadable topics.
type ManifestDTO struct {
	Name        string      `json:"name"`
	Version     string      `json:"version"`
	Bootstrap   bool        `json:"bootstrap"`
	EntryURL    string      `json:"entry_url"`
	EntrySHA256 string      `json:"entry_sha256"`
	Topics      []TopicMeta `json:"topics"`
}

var topicSpecs = []TopicSpec{
	{
		ID:    "install-and-auth",
		File:  "references/install-and-auth.md",
		Title: "Install, Login, Upgrade & Scoped Tokens",
		When:  "CLI missing, unauthenticated, unknown command, outdated CLI, or scoped CI tokens needed",
	},
	{
		ID:    "sdk-and-app",
		File:  "references/sdk-and-app.md",
		Title: "Sandbox SDK, Quotas, SEO & Deployment",
		When:  "Writing window.ToolBay JS, checking quotas/limits, configuring SEO, or rolling back versions",
	},
	{
		ID:    "api-mcp-webhooks",
		File:  "references/api-mcp-webhooks.md",
		Title: "Declarative App APIs, Per-App MCP, OpenAPI 3.1 & Webhooks",
		When:  "Exposing toolbay.api.json actions, OpenAPI 3.1, /mcp/{slug}, filtered queries, 409 locks, or webhooks",
	},
	{
		ID:    "jobs",
		File:  "references/jobs.md",
		Title: "Sandboxed Scheduled Jobs (Wasm/QuickJS)",
		When:  "Registering, testing, or managing sandboxed scheduled JS sync scripts with hard memory limits, allowed_hosts, secrets, and toolbay job CLI",
	},
	{
		ID:    "functions",
		File:  "references/functions.md",
		Title: "Request Functions (/_fn), Streaming Proxy, Script MCP & Durable Workflows",
		When:  "Building backend request functions (/_fn), SSE/LLM streaming via ctx.proxyStream, ctx.conn(name) connectors, kind:\"script\" MCP actions, remote mcp_gateway, or durable workflows (toolbay fn / wf)",
	},
	{
		ID:    "ops-lifecycle-stack",
		File:  "references/ops-lifecycle-stack.md",
		Title: "Operations, Lifecycle, Feedback Loop & Self-Hosting",
		When:  "Managing table ACLs, kv_readonly, sunset/remix, feedback loop, --group-by stats, admin, or toolbay stack",
	},
}

func rewriteOrigin(raw []byte, serverOrigin string) []byte {
	origin := strings.TrimRight(strings.TrimSpace(serverOrigin), "/")
	if origin == "" || origin == DefaultServerPlaceholder {
		out := make([]byte, len(raw))
		copy(out, raw)
		return out
	}
	return []byte(strings.ReplaceAll(string(raw), DefaultServerPlaceholder, origin))
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Topics returns a copy of all canonical progressive skill topics in display order.
func Topics() []TopicSpec {
	out := make([]TopicSpec, len(topicSpecs))
	copy(out, topicSpecs)
	return out
}

// RenderSkill returns SKILL.md bytes with URLs rewritten to serverOrigin when non-empty.
func RenderSkill(serverOrigin string) []byte {
	raw, err := skillFS.ReadFile("SKILL.md")
	if err != nil {
		return nil
	}
	return rewriteOrigin(raw, serverOrigin)
}

// RenderReference renders a modular reference Markdown guide by topic ID or filename (with optional .md suffix).
func RenderReference(name, serverOrigin string) ([]byte, bool) {
	cleaned := strings.TrimSpace(name)
	if cleaned == "" || strings.ContainsAny(cleaned, `/\`) || strings.Contains(cleaned, "..") {
		return nil, false
	}
	id := strings.TrimSuffix(cleaned, ".md")
	for _, spec := range topicSpecs {
		if spec.ID == id {
			raw, err := skillFS.ReadFile(spec.File)
			if err != nil {
				return nil, false
			}
			return rewriteOrigin(raw, serverOrigin), true
		}
	}
	return nil, false
}

// BuildManifest returns the live progressive skill manifest for the serving origin and version.
func BuildManifest(serverOrigin, version string) ManifestDTO {
	origin := strings.TrimRight(strings.TrimSpace(serverOrigin), "/")
	buildURL := func(rel string) string {
		if origin == "" {
			return rel
		}
		return origin + rel
	}

	entryBytes := RenderSkill(origin)
	topics := make([]TopicMeta, 0, len(topicSpecs))
	for _, spec := range topicSpecs {
		rendered, _ := RenderReference(spec.ID, origin)
		topics = append(topics, TopicMeta{
			ID:     spec.ID,
			File:   spec.File,
			Title:  spec.Title,
			When:   spec.When,
			URL:    buildURL("/skills/toolbay/" + spec.File),
			SHA256: sha256Hex(rendered),
		})
	}

	return ManifestDTO{
		Name:        "toolbay",
		Version:     strings.TrimSpace(version),
		Bootstrap:   true,
		EntryURL:    buildURL("/skills/toolbay/SKILL.md"),
		EntrySHA256: sha256Hex(entryBytes),
		Topics:      topics,
	}
}

// CLITarball returns the embedded npm-compatible toolbay-cli tarball.
func CLITarball() []byte {
	return cliTarball
}
