package skills

import (
	_ "embed"
	"strings"
)

// DefaultServerPlaceholder is the canonical server URL inside embedded SKILL.md,
// rewritten dynamically to match the serving instance's origin.
const DefaultServerPlaceholder = "https://toolbay.kapukapu.cn"

//go:embed SKILL.md
var rawSkillMD []byte

//go:embed toolbay-cli.tgz
var cliTarball []byte

// RenderSkill returns SKILL.md bytes with URLs rewritten to serverOrigin when non-empty.
func RenderSkill(serverOrigin string) []byte {
	origin := strings.TrimRight(strings.TrimSpace(serverOrigin), "/")
	if origin == "" || origin == DefaultServerPlaceholder {
		out := make([]byte, len(rawSkillMD))
		copy(out, rawSkillMD)
		return out
	}
	return []byte(strings.ReplaceAll(string(rawSkillMD), DefaultServerPlaceholder, origin))
}

// CLITarball returns the embedded npm-compatible toolbay-cli tarball.
func CLITarball() []byte {
	return cliTarball
}
