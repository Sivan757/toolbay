package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Sivan757/toolbay/internal/service"
)

func TestRenderSkillAndReferences(t *testing.T) {
	entry := RenderSkill("https://apps.example.internal")
	if len(entry) == 0 {
		t.Fatal("RenderSkill returned empty bytes")
	}
	entryStr := string(entry)
	if !strings.Contains(entryStr, "https://apps.example.internal/skills/toolbay/references/install-and-auth.md") {
		t.Fatalf("expected rewritten origin inside SKILL.md, got:\n%s", entryStr)
	}
	if strings.Contains(entryStr, DefaultServerPlaceholder) {
		t.Fatalf("expected default placeholder to be rewritten in SKILL.md")
	}

	if got, ok := RenderReference("../SKILL.md", ""); ok || len(got) != 0 {
		t.Fatalf("expected path traversal rejection")
	}
	if got, ok := RenderReference("unknown-topic.md", ""); ok || len(got) != 0 {
		t.Fatalf("expected unknown topic rejection")
	}

	for _, topic := range Topics() {
		withExt, ok := RenderReference(topic.ID+".md", "https://apps.example.internal")
		if !ok || len(withExt) == 0 {
			t.Fatalf("RenderReference(%q) failed", topic.ID+".md")
		}
		noExt, ok := RenderReference(topic.ID, "https://apps.example.internal")
		if !ok || string(noExt) != string(withExt) {
			t.Fatalf("expected .md suffix optional for %q", topic.ID)
		}
		if strings.Contains(string(withExt), DefaultServerPlaceholder) {
			t.Fatalf("expected placeholder rewritten in %q", topic.ID)
		}
	}
}

func TestBuildManifest(t *testing.T) {
	m := BuildManifest("https://toolbay.example.com/", "v0.7.0")
	if m.Name != "toolbay" || m.Version != "v0.7.0" || !m.Bootstrap {
		t.Fatalf("unexpected manifest header: %+v", m)
	}
	if m.EntryURL != "https://toolbay.example.com/skills/toolbay/SKILL.md" || len(m.EntrySHA256) != 64 {
		t.Fatalf("unexpected entry metadata: %+v", m)
	}
	if len(m.Topics) != 4 {
		t.Fatalf("expected 4 topics, got %d", len(m.Topics))
	}
	for _, topic := range m.Topics {
		if !strings.HasPrefix(topic.URL, "https://toolbay.example.com/skills/toolbay/references/") {
			t.Fatalf("unexpected topic URL: %+v", topic)
		}
		if len(topic.SHA256) != 64 {
			t.Fatalf("unexpected SHA256 for %s: %q", topic.ID, topic.SHA256)
		}
	}
}

func TestCanonicalSkillParityAndAPISpecExample(t *testing.T) {
	// Ensure canonical skills/toolbay matches embedded internal/skills/.
	canonEntry, err := os.ReadFile(filepath.Join("..", "..", "skills", "toolbay", "SKILL.md"))
	if err != nil {
		t.Fatalf("read canonical SKILL.md: %v", err)
	}
	if string(RenderSkill("")) != string(canonEntry) {
		t.Fatalf("embedded SKILL.md is out of sync with skills/toolbay/SKILL.md (run ./scripts/sync-cli.sh)")
	}
	if len(canonEntry) > 3500 {
		t.Fatalf("expected lean bootstrap SKILL.md <= 3500 bytes, got %d", len(canonEntry))
	}

	for _, topic := range Topics() {
		canonRef, err := os.ReadFile(filepath.Join("..", "..", "skills", "toolbay", topic.File))
		if err != nil {
			t.Fatalf("read canonical %s: %v", topic.File, err)
		}
		embeddedRef, ok := RenderReference(topic.ID, "")
		if !ok || string(embeddedRef) != string(canonRef) {
			t.Fatalf("embedded %s is out of sync with skills/toolbay/%s (run ./scripts/sync-cli.sh)", topic.File, topic.File)
		}
	}

	// Extract JSON code block from api-mcp-webhooks.md and validate via AppAPISpec parser.
	apiRef, ok := RenderReference("api-mcp-webhooks", "")
	if !ok {
		t.Fatal("missing api-mcp-webhooks reference")
	}
	jsonBlockRe := regexp.MustCompile("(?s)```json\\s*(\\{.*?\\})\\s*```")
	match := jsonBlockRe.FindSubmatch(apiRef)
	if len(match) < 2 {
		t.Fatal("could not find toolbay.api.json example block in api-mcp-webhooks.md")
	}
	var rawMap map[string]any
	if err := json.Unmarshal(match[1], &rawMap); err != nil {
		t.Fatalf("example JSON invalid: %v", err)
	}
	spec, normalized, err := service.ValidateAndNormalizeAppAPISpec(string(match[1]))
	if err != nil {
		t.Fatalf("example toolbay.api.json failed backend ValidateAndNormalizeAppAPISpec: %v", err)
	}
	if strings.TrimSpace(normalized) == "" {
		t.Fatalf("expected non-empty normalized spec")
	}
	if len(spec.Actions) < 2 {
		t.Fatalf("expected at least 2 actions in example, got %d", len(spec.Actions))
	}
}
