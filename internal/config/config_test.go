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

func clearRuntimeEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"TOOLBAY_RUNTIME_PROFILE",
		"TOOLBAY_JOBS_ENABLED",
		"TOOLBAY_JOBS_MIN_INTERVAL_MINUTES",
		"TOOLBAY_JOBS_MAX_CONCURRENT",
		"TOOLBAY_JOBS_MAX_MEMORY_MB",
		"TOOLBAY_JOBS_MAX_TIMEOUT_SECONDS",
		"TOOLBAY_JOBS_MAX_PER_TOOL",
		"TOOLBAY_FN_ENABLED",
		"TOOLBAY_FN_MAX_CONCURRENT",
		"TOOLBAY_FN_MAX_MEMORY_MB",
		"TOOLBAY_FN_MAX_TIMEOUT_SECONDS",
		"TOOLBAY_FN_MAX_PER_TOOL",
		"TOOLBAY_WORKFLOW_ENABLED",
		"TOOLBAY_WORKFLOW_MAX_PER_TOOL",
		"TOOLBAY_WORKFLOW_MAX_CONCURRENT",
		"TOOLBAY_STREAM_IDLE_TIMEOUT_SECONDS",
		"TOOLBAY_STREAM_MAX_DURATION_SECONDS",
	}
	for _, k := range keys {
		t.Setenv(k, "")
	}
}

func TestLoadRuntimeProfileDefaultsAndOverrides(t *testing.T) {
	// 1. Default strict profile.
	clearRuntimeEnv(t)
	t.Setenv("TOOLBAY_DATA_DIR", t.TempDir())
	t.Setenv("TOOLBAY_SECRET", "0123456789abcdef0123456789abcdef")

	strictCfg, err := Load()
	if err != nil {
		t.Fatalf("Load strict: %v", err)
	}
	if strictCfg.RuntimeProfile != RuntimeProfileStrict || strictCfg.IsIntranetProfile() {
		t.Fatalf("expected strict profile, got %q", strictCfg.RuntimeProfile)
	}
	if strictCfg.JobsMinIntervalMinutes != 15 || strictCfg.JobsMaxConcurrent != 2 || strictCfg.JobsMaxPerTool != 3 {
		t.Fatalf("unexpected strict jobs defaults: %+v", strictCfg)
	}
	if !strictCfg.FnEnabled || strictCfg.FnMaxConcurrent != 8 || strictCfg.FnMaxPerTool != 10 || strictCfg.FnMaxTimeoutSeconds != 30 || strictCfg.FnMaxMemoryMB != 32 {
		t.Fatalf("unexpected strict fn defaults: %+v", strictCfg)
	}
	if !strictCfg.WorkflowEnabled || strictCfg.WorkflowMaxPerTool != 5 || strictCfg.WorkflowMaxConcurrent != 2 {
		t.Fatalf("unexpected strict workflow defaults: %+v", strictCfg)
	}
	if strictCfg.StreamIdleTimeoutSeconds != 60 || strictCfg.StreamMaxDurationSeconds != 300 {
		t.Fatalf("unexpected stream defaults: idle=%d max=%d", strictCfg.StreamIdleTimeoutSeconds, strictCfg.StreamMaxDurationSeconds)
	}

	// 2. Unknown profile falls back safely to strict.
	t.Setenv("TOOLBAY_RUNTIME_PROFILE", "bogus-mode")
	fallbackCfg, err := Load()
	if err != nil {
		t.Fatalf("Load fallback: %v", err)
	}
	if fallbackCfg.RuntimeProfile != RuntimeProfileStrict || fallbackCfg.FnMaxConcurrent != 8 {
		t.Fatalf("expected fallback to strict, got profile=%q fnConc=%d", fallbackCfg.RuntimeProfile, fallbackCfg.FnMaxConcurrent)
	}

	// 3. Intranet profile defaults.
	clearRuntimeEnv(t)
	t.Setenv("TOOLBAY_DATA_DIR", t.TempDir())
	t.Setenv("TOOLBAY_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("TOOLBAY_RUNTIME_PROFILE", "INTRANET")

	intraCfg, err := Load()
	if err != nil {
		t.Fatalf("Load intranet: %v", err)
	}
	if intraCfg.RuntimeProfile != RuntimeProfileIntranet || !intraCfg.IsIntranetProfile() {
		t.Fatalf("expected intranet profile, got %q", intraCfg.RuntimeProfile)
	}
	if intraCfg.JobsMinIntervalMinutes != 1 || intraCfg.JobsMaxConcurrent != 4 || intraCfg.JobsMaxPerTool != 10 {
		t.Fatalf("unexpected intranet jobs defaults: min=%d conc=%d perTool=%d", intraCfg.JobsMinIntervalMinutes, intraCfg.JobsMaxConcurrent, intraCfg.JobsMaxPerTool)
	}
	if !intraCfg.FnEnabled || intraCfg.FnMaxConcurrent != 16 || intraCfg.FnMaxPerTool != 30 || intraCfg.FnMaxTimeoutSeconds != 60 || intraCfg.FnMaxMemoryMB != 64 {
		t.Fatalf("unexpected intranet fn defaults: conc=%d perTool=%d timeout=%d mem=%d", intraCfg.FnMaxConcurrent, intraCfg.FnMaxPerTool, intraCfg.FnMaxTimeoutSeconds, intraCfg.FnMaxMemoryMB)
	}
	if !intraCfg.WorkflowEnabled || intraCfg.WorkflowMaxPerTool != 20 || intraCfg.WorkflowMaxConcurrent != 4 {
		t.Fatalf("unexpected intranet workflow defaults: perTool=%d conc=%d", intraCfg.WorkflowMaxPerTool, intraCfg.WorkflowMaxConcurrent)
	}

	// 4. Explicit env overrides win over profile defaults.
	t.Setenv("TOOLBAY_FN_ENABLED", "false")
	t.Setenv("TOOLBAY_FN_MAX_CONCURRENT", "24")
	t.Setenv("TOOLBAY_FN_MAX_MEMORY_MB", "128")
	t.Setenv("TOOLBAY_FN_MAX_TIMEOUT_SECONDS", "45")
	t.Setenv("TOOLBAY_FN_MAX_PER_TOOL", "50")
	t.Setenv("TOOLBAY_WORKFLOW_ENABLED", "0")
	t.Setenv("TOOLBAY_WORKFLOW_MAX_PER_TOOL", "40")
	t.Setenv("TOOLBAY_WORKFLOW_MAX_CONCURRENT", "8")
	t.Setenv("TOOLBAY_JOBS_MIN_INTERVAL_MINUTES", "5")
	t.Setenv("TOOLBAY_STREAM_IDLE_TIMEOUT_SECONDS", "90")
	t.Setenv("TOOLBAY_STREAM_MAX_DURATION_SECONDS", "600")

	overrideCfg, err := Load()
	if err != nil {
		t.Fatalf("Load override: %v", err)
	}
	if overrideCfg.FnEnabled || overrideCfg.FnMaxConcurrent != 24 || overrideCfg.FnMaxMemoryMB != 128 || overrideCfg.FnMaxTimeoutSeconds != 45 || overrideCfg.FnMaxPerTool != 50 {
		t.Fatalf("unexpected overridden fn config: %+v", overrideCfg)
	}
	if overrideCfg.WorkflowEnabled || overrideCfg.WorkflowMaxPerTool != 40 || overrideCfg.WorkflowMaxConcurrent != 8 {
		t.Fatalf("unexpected overridden workflow config: %+v", overrideCfg)
	}
	if overrideCfg.JobsMinIntervalMinutes != 5 {
		t.Fatalf("expected overridden jobs min interval 5, got %d", overrideCfg.JobsMinIntervalMinutes)
	}
	if overrideCfg.StreamIdleTimeoutSeconds != 90 || overrideCfg.StreamMaxDurationSeconds != 600 {
		t.Fatalf("unexpected overridden stream timeouts: idle=%d max=%d", overrideCfg.StreamIdleTimeoutSeconds, overrideCfg.StreamMaxDurationSeconds)
	}
}
