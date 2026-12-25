package jobs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

type stubAccess struct {
	tool  *core.Record
	roles map[string]string
}

func (a *stubAccess) WorkspaceRole(actor *auth.Actor, workspaceID string) (string, error) {
	if actor == nil {
		return "", nil
	}
	return a.roles[actor.ID+":"+workspaceID], nil
}

func (a *stubAccess) CanViewTool(actor *auth.Actor, toolRec *core.Record) bool {
	return actor != nil && toolRec != nil
}

func (a *stubAccess) CanManageTool(actor *auth.Actor, toolRec *core.Record) bool {
	return actor != nil && toolRec != nil
}

func (a *stubAccess) FindToolRecord(slug string) (*core.Record, error) {
	if a.tool != nil && a.tool.GetString("slug") == slug {
		return a.tool, nil
	}
	return nil, ErrNotFound
}

func TestRedirectHostEscapeBlocked(t *testing.T) {
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("secret-internal"))
	}))
	defer targetSrv.Close()

	origSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL, http.StatusFound)
	}))
	defer origSrv.Close()

	origURL, _ := url.Parse(origSrv.URL)
	eng := NewEngine()
	bridge := NewHostBridge(JobExecMeta{
		JobID:                "j_redir",
		ToolSlug:             "demo",
		TriggerSource:        "manual",
		AllowedHosts:         []string{origURL.Hostname()},
		PrivateHostAllowlist: map[string]struct{}{origURL.Hostname(): {}},
	}, nil)

	res := eng.Run(context.Background(), `ctx.http.get("`+origSrv.URL+`");`, 32, 5*time.Second, bridge)
	// When targetSrv shares localhost with origSrv, test distinct host via header rewrite:
	_ = res

	otherBridge := NewHostBridge(JobExecMeta{
		JobID:                "j_redir2",
		ToolSlug:             "demo",
		TriggerSource:        "manual",
		AllowedHosts:         []string{"allowed.example"},
		PrivateHostAllowlist: map[string]struct{}{},
		HTTPTransport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.Header().Set("Location", "https://evil.example/steal")
			rec.WriteHeader(http.StatusFound)
			return rec.Result(), nil
		}),
	}, nil)
	res2 := eng.Run(context.Background(), `ctx.http.get("https://allowed.example/start");`, 32, 5*time.Second, otherBridge)
	if res2.Status != StatusFailed || !strings.Contains(res2.Error, "allowed_hosts") {
		t.Fatalf("expected redirect host escape to be blocked, got %q: %s", res2.Status, res2.Error)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestJobsServiceRBACSecretsLifecycleAndEvents(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() {
		_ = app.ResetBootstrapState()
	})

	if err := schema.EnsureSchema(app, &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	// Verify idempotent second call.
	if err := schema.EnsureJobsSchema(app); err != nil {
		t.Fatalf("ensure jobs schema (2nd): %v", err)
	}

	toolsCol, err := app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		t.Fatal(err)
	}
	toolRec := core.NewRecord(toolsCol)
	toolRec.Set("slug", "meal")
	toolRec.Set("name", "拼好饭")
	toolRec.Set("owner_id", "u_owner")
	toolRec.Set("workspace_id", "ws_team")
	toolRec.Set("visibility", "private")
	toolRec.Set("lifecycle_status", "active")
	if err := app.Save(toolRec); err != nil {
		t.Fatal(err)
	}

	access := &stubAccess{
		tool: toolRec,
		roles: map[string]string{
			"u_owner:ws_team": "owner",
			"u_admin:ws_team": "admin",
			"u_dev:ws_team":   "developer",
		},
	}

	var emitted []string
	dynamicAllowlist := []string{}
	svc := NewService(app, ServiceOptions{
		Secret:                       "0123456789abcdef0123456789abcdef",
		Enabled:                      true,
		MinIntervalMinutes:           15,
		MaxConcurrent:                2,
		MaxMemoryMB:                  32,
		MaxTimeoutSeconds:            60,
		MaxPerTool:                   3,
		PrivateHostAllowlistProvider: func() []string { return dynamicAllowlist },
		Access:                       access,
		Data:                         newMemDataStore(),
		EventEmitter: func(_, _, ev string, _ map[string]any) {
			emitted = append(emitted, ev)
		},
	})

	now := time.Date(2026, 12, 21, 7, 0, 0, 0, time.UTC)
	svc.clockFunc = func() time.Time { return now }

	ownerActor := &auth.Actor{ID: "u_owner", Name: "Owner"}
	wsAdmin := &auth.Actor{ID: "u_admin", Name: "WSAdmin"}
	devActor := &auth.Actor{ID: "u_dev", Name: "Dev"}
	platAdmin := &auth.Actor{ID: "u_root", Name: "Root", IsAdmin: true}

	// Developer cannot create jobs.
	if _, err := svc.CreateJob("meal", CreateJobInput{
		Name:     "Dev Job",
		CronExpr: "0 15 * * *",
		Script:   "return 1;",
	}, devActor); err == nil {
		t.Fatal("expected developer to be forbidden from creating jobs")
	}

	// High-frequency cron rejected.
	if _, err := svc.CreateJob("meal", CreateJobInput{
		Name:     "Too Fast",
		CronExpr: "*/5 * * * *",
		Script:   "return 1;",
	}, ownerActor); err == nil {
		t.Fatal("expected */5 cron to be rejected")
	}

	// Workspace owner can create with encrypted secret (masked in DTO).
	job, err := svc.CreateJob("meal", CreateJobInput{
		Name:         "Sync",
		CronExpr:     "0 15 * * 0,1,3",
		Timezone:     "Asia/Shanghai",
		AllowedHosts: []string{"https://zealwon.example.com/login"},
		Secrets:      map[string]string{"zealwon_code": "secret-8899"},
		Script:       `ctx.log.info("code:", ctx.secret("zealwon_code")); return { ok: true };`,
	}, ownerActor)
	if err != nil {
		t.Fatalf("owner CreateJob failed: %v", err)
	}
	if len(job.AllowedHosts) != 1 || job.AllowedHosts[0] != "zealwon.example.com" {
		t.Fatalf("expected normalized host, got %v", job.AllowedHosts)
	}
	if len(job.SecretsPreview) != 1 || job.SecretsPreview[0] != "zealwon_code" {
		t.Fatalf("unexpected secrets_preview: %v", job.SecretsPreview)
	}

	// Workspace admin can trigger manual dry-run; secret must be redacted in logs.
	run, err := svc.RunManual(context.Background(), "meal", job.ID, true, wsAdmin)
	if err != nil {
		t.Fatalf("wsAdmin RunManual failed: %v", err)
	}
	if run.Status != "success" || !run.DryRun {
		t.Fatalf("unexpected dry run: %+v", run)
	}
	if strings.Contains(run.Logs, "secret-8899") {
		t.Fatalf("secret leaked in persisted run logs: %s", run.Logs)
	}

	// Second manual run immediately hits cooldown.
	if _, err := svc.RunManual(context.Background(), "meal", job.ID, false, platAdmin); err == nil {
		t.Fatal("expected cooldown error on immediate rerun")
	}

	// After cooldown, real run emits job.succeeded.
	now = now.Add(31 * time.Second)
	run2, err := svc.RunManual(context.Background(), "meal", job.ID, false, platAdmin)
	if err != nil || run2.Status != "success" {
		t.Fatalf("expected real run success, got %+v err=%v", run2, err)
	}
	if len(emitted) != 1 || emitted[0] != "job.succeeded" {
		t.Fatalf("expected job.succeeded event, got %v", emitted)
	}

	// Cron tick skips archived app.
	toolRec.Set("lifecycle_status", "archived")
	_ = app.Save(toolRec)
	dueAt, _ := time.Parse(time.RFC3339, job.NextRunAt)
	svc.ProcessDueJobs(context.Background(), dueAt)
	runs, err := svc.ListRuns("meal", job.ID, 10, ownerActor)
	if err != nil || len(runs) == 0 || runs[0].Status != "skipped" {
		t.Fatalf("expected archived cron skip, got %+v err=%v", runs, err)
	}

	// Dynamic private host allowlist reflects live updates without recreating Service,
	// and automatically strips hard-blocked cloud metadata/loopback hosts.
	if caps := svc.Capabilities(platAdmin); caps.HasPrivateAllowlist || len(caps.PrivateHostAllowlist) != 0 {
		t.Fatalf("expected empty private allowlist initially, got %+v", caps)
	}
	dynamicAllowlist = []string{"zealwon.internal", "169.254.169.254", "metadata.google.internal", "127.0.0.1"}
	if caps := svc.Capabilities(platAdmin); !caps.HasPrivateAllowlist || len(caps.PrivateHostAllowlist) != 1 || caps.PrivateHostAllowlist[0] != "zealwon.internal" {
		t.Fatalf("expected dynamic allowlist filtered to zealwon.internal for admin, got %+v", caps)
	}
	if caps := svc.Capabilities(ownerActor); !caps.HasPrivateAllowlist || len(caps.PrivateHostAllowlist) != 0 {
		t.Fatalf("expected private hostnames hidden from non-admin, got %+v", caps)
	}

	// Intranet runtime profile allows workspace developers to manage jobs and enforces workspace_grants ∩ platform_pool.
	intraSvc := NewService(app, ServiceOptions{
		Secret:                       "0123456789abcdef0123456789abcdef",
		Enabled:                      true,
		RuntimeProfile:               config.RuntimeProfileIntranet,
		MinIntervalMinutes:           1,
		MaxConcurrent:                4,
		MaxPerTool:                   10,
		PrivateHostAllowlistProvider: func() []string { return []string{"gitlab.corp.internal", "erp.corp.internal"} },
		WorkspacePrivateHostAllowlistProvider: func(wsID string) []string {
			if wsID == "ws_team" {
				return []string{"gitlab.corp.internal", "unauthorized.corp.internal"}
			}
			return nil
		},
		Access: access,
		Data:   newMemDataStore(),
	})
	if !intraSvc.CanManageJobs(devActor, toolRec) {
		t.Fatal("expected developer to be allowed to manage jobs under intranet profile")
	}
	eff := intraSvc.resolvePrivateHostsForWorkspace("ws_team")
	if _, ok := eff["gitlab.corp.internal"]; !ok {
		t.Fatalf("expected gitlab.corp.internal in intersection, got %v", eff)
	}
	if _, ok := eff["erp.corp.internal"]; ok {
		t.Fatalf("expected erp.corp.internal excluded when not granted to workspace, got %v", eff)
	}
	if _, ok := eff["unauthorized.corp.internal"]; ok {
		t.Fatalf("expected unauthorized.corp.internal excluded when not in platform pool, got %v", eff)
	}
	// Empty workspace ID must fail closed when WorkspacePrivateHostAllowlistProvider is configured.
	if emptyEff := intraSvc.resolvePrivateHostsForWorkspace(""); len(emptyEff) != 0 {
		t.Fatalf("expected empty workspaceID to fail closed with 0 hosts, got %v", emptyEff)
	}

	// Cascade delete removes both job and runs.
	svc.DeleteToolJobs(toolRec.Id)
	left, _, err := svc.ListJobs("meal", platAdmin)
	if err != nil || len(left) != 0 {
		t.Fatalf("expected 0 jobs after cascade delete, got %d err=%v", len(left), err)
	}
}
