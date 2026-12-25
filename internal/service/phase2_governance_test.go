package service

import (
	"errors"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
)

func TestWorkspacePrivateHostGrantsAndHardBlocks(t *testing.T) {
	svc := newTestService(t)
	admin := &auth.Actor{ID: "admin-1", Email: "admin@toolbay.local", Name: "Admin", IsAdmin: true}
	dev := &auth.Actor{ID: "dev-1", Email: "dev@toolbay.local", Name: "Dev"}

	wsA, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "eng-team", Name: "Engineering"}, admin)
	if err != nil {
		t.Fatalf("create wsA: %v", err)
	}
	wsB, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "hr-team", Name: "HR"}, admin)
	if err != nil {
		t.Fatalf("create wsB: %v", err)
	}

	// Hard-blocked metadata / loopback hosts MUST be rejected in platform pool
	for _, bad := range []string{
		"169.254.169.254",
		"169.254.170.2",
		"fd00:ec2::254",
		"100.100.100.200",
		"metadata.google.internal",
		"localhost",
		"127.0.0.1",
		"::1",
		"0.0.0.0",
	} {
		list := []string{bad}
		if _, err := svc.UpdateRuntimeSettings(UpdateRuntimeSettingsInput{
			PlatformPrivateHostAllowlist: &list,
		}); !errors.Is(err, ErrValidation) {
			t.Fatalf("expected hard-block rejection for %q, got %v", bad, err)
		}
	}

	// Configure valid platform private pool via platform_private_host_allowlist alias
	pool := []string{"gitlab.corp.local", "jira.corp.local", "hr.corp.local"}
	settings, err := svc.UpdateRuntimeSettings(UpdateRuntimeSettingsInput{
		PlatformPrivateHostAllowlist: &pool,
	})
	if err != nil {
		t.Fatalf("update platform pool: %v", err)
	}
	if len(settings.JobsPrivateHostAllowlist) != 3 {
		t.Fatalf("expected 3 hosts in pool, got %+v", settings.JobsPrivateHostAllowlist)
	}

	// Non-admin cannot set workspace private hosts
	if _, err := svc.SetWorkspacePrivateHosts(wsA.ID, []string{"gitlab.corp.local"}, dev); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden for non-admin, got %v", err)
	}

	// Cannot grant a host that is NOT in the platform pool
	if _, err := svc.SetWorkspacePrivateHosts(wsA.ID, []string{"secret-db.corp.local"}, admin); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected validation error for non-pool host, got %v", err)
	}

	// Grant disjoint subsets to wsA and wsB
	dtoA, err := svc.SetWorkspacePrivateHosts(wsA.ID, []string{"gitlab.corp.local", "jira.corp.local"}, admin)
	if err != nil {
		t.Fatalf("grant wsA: %v", err)
	}
	if len(dtoA.EffectiveHosts) != 2 {
		t.Fatalf("expected 2 effective hosts for wsA, got %+v", dtoA.EffectiveHosts)
	}

	dtoB, err := svc.SetWorkspacePrivateHosts(wsB.ID, []string{"hr.corp.local"}, admin)
	if err != nil {
		t.Fatalf("grant wsB: %v", err)
	}
	if len(dtoB.EffectiveHosts) != 1 || dtoB.EffectiveHosts[0] != "hr.corp.local" {
		t.Fatalf("unexpected effective hosts for wsB: %+v", dtoB.EffectiveHosts)
	}

	// Cross-workspace isolation check
	effA := svc.ResolveEffectivePrivateHosts(wsA.ID)
	for _, h := range effA {
		if h == "hr.corp.local" {
			t.Fatalf("wsA should NEVER have access to wsB host hr.corp.local")
		}
	}

	// Shrinking platform pool immediately revokes effective access via intersection
	shrunk := []string{"gitlab.corp.local"}
	if _, err := svc.UpdateRuntimeSettings(UpdateRuntimeSettingsInput{
		JobsPrivateHostAllowlist: &shrunk,
	}); err != nil {
		t.Fatalf("shrink pool: %v", err)
	}
	effAAfter := svc.ResolveEffectivePrivateHosts(wsA.ID)
	if len(effAAfter) != 1 || effAAfter[0] != "gitlab.corp.local" {
		t.Fatalf("expected intersection to leave only gitlab.corp.local, got %+v", effAAfter)
	}
	effBAfter := svc.ResolveEffectivePrivateHosts(wsB.ID)
	if len(effBAfter) != 0 {
		t.Fatalf("expected wsB effective hosts to be empty after pool shrink, got %+v", effBAfter)
	}

	// Runtime stats returns clean structure on empty tables
	stats, err := svc.GetAdminRuntimeStats(24, "intranet")
	if err != nil {
		t.Fatalf("GetAdminRuntimeStats: %v", err)
	}
	if stats.RuntimeProfile != "intranet" || stats.WindowHours != 24 {
		t.Fatalf("unexpected stats metadata: %+v", stats)
	}
}
