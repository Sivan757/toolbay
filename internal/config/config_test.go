package config

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestResolveDefaultAppVersion(t *testing.T) {
	// 1. Explicit -ldflags "-X ..." version always takes precedence.
	info := &debug.BuildInfo{
		Main: debug.Module{Version: "v0.9.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "14fb345abcdef0123456789"},
		},
	}
	if got := resolveDefaultAppVersion("v0.11.1", info, true); got != "v0.11.1" {
		t.Fatalf("expected ldflags version v0.11.1, got %q", got)
	}

	// 2. Module version from `go install ...@vX.Y.Z`.
	if got := resolveDefaultAppVersion("dev", info, true); got != "v0.9.0" {
		t.Fatalf("expected module version v0.9.0, got %q", got)
	}

	// 3. Local VCS build (`(devel)`) derives short SHA and dirty suffix.
	vcsClean := &debug.BuildInfo{
		Main: debug.Module{Version: "(devel)"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "14fb34599887766"},
			{Key: "vcs.modified", Value: "false"},
		},
	}
	if got := resolveDefaultAppVersion("dev", vcsClean, true); got != "dev+14fb345" {
		t.Fatalf("expected dev+14fb345, got %q", got)
	}

	vcsDirty := &debug.BuildInfo{
		Main: debug.Module{Version: "(devel)"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "14fb34599887766"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	if got := resolveDefaultAppVersion("", vcsDirty, true); got != "dev+14fb345-dirty" {
		t.Fatalf("expected dev+14fb345-dirty, got %q", got)
	}

	// 4. Fallback without build info never regresses to stale hardcoded semver.
	if got := resolveDefaultAppVersion("dev", nil, false); got != "dev" {
		t.Fatalf("expected dev, got %q", got)
	}
	if strings.Contains(AppVersion, "0.4.0") {
		t.Fatalf("AppVersion must not fallback to stale 0.4.0-dev: got %q", AppVersion)
	}
}
