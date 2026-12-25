package workflows

import (
	"context"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestDurableWorkflowSleepEventResumeAcrossRestartAndCascadeDelete(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	defer func() { _ = app.ResetBootstrapState() }()

	cfg := &config.Config{
		DataDir:        dir,
		Secret:         "0123456789abcdef0123456789abcdef",
		AdminEmail:     "admin@toolbay.local",
		AdminPassword:  "AdminPassword123!",
		RuntimeProfile: "strict",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(dir + "/cas")
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, service.DefaultOptions().URLResolver))
	if err := svc.BootstrapWorkspaces(); err != nil {
		t.Fatal(err)
	}
	admin := &auth.Actor{ID: "admin-1", Email: "admin@toolbay.local", Name: "Admin", IsAdmin: true}

	_, _, err = svc.Publish(service.PublishInput{
		Slug:      "approval-app",
		Name:      "Approval App",
		HTMLBytes: []byte("<html><body>approval</body></html>"),
		Activate:  true,
	}, admin)
	if err != nil {
		t.Fatal(err)
	}

	fakeNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	newWFSvc := func() *Service {
		wf := NewService(app, ServiceOptions{
			Secret:         cfg.Secret,
			Enabled:        true,
			RuntimeProfile: "strict",
			Access:         svc,
			Data:           svc,
		})
		wf.clockFunc = func() time.Time { return fakeNow }
		return wf
	}

	wfSvc1 := newWFSvc()
	svc.SetToolDeleteHook(func(toolID string) {
		wfSvc1.DeleteToolWorkflows(toolID)
	})

	// Workflow script:
	// 1) step.run("prepare") increments KV counter (MUST run exactly once across replays!)
	// 2) step.sleep("cooldown", 60000) suspends for 60s with 0 Wasm RAM
	// 3) step.waitForEvent("manager-approval", "approval:req-1", 3600000) suspends for external signal
	// 4) returns combined result
	wf, err := wfSvc1.CreateWorkflow("approval-app", CreateWorkflowInput{
		Name: "expense-approval",
		Script: `
			const prep = step.run("prepare", function () {
				const prev = Number(ctx.kv.get("prepare_exec_count") || 0);
				ctx.kv.set("prepare_exec_count", prev + 1);
				return { ticket: ctx.input.ticket, preparedAt: prev + 1 };
			});
			step.sleep("cooldown", 60000);
			const approval = step.waitForEvent("manager-approval", "approval:" + prep.ticket, 3600000);
			return {
				ticket: prep.ticket,
				approved: Boolean(approval && approval.approved),
				reviewer: approval ? approval.reviewer : "timeout"
			};
		`,
	}, admin)
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	// Pass 1: triggers run -> executes prepare -> suspends on sleep!
	run1, err := wfSvc1.TriggerRun(context.Background(), "approval-app", wf.ID, map[string]any{"ticket": "REQ-42"}, admin)
	if err != nil {
		t.Fatalf("TriggerRun: %v", err)
	}
	if run1.Status != RunStatusSleeping || run1.WakeAt == "" {
		t.Fatalf("expected sleeping status with wake_at, got %+v", run1)
	}
	if wfSvc1.pool.Active() != 0 {
		t.Fatalf("expected 0 active Wasm slots while sleeping, got %d", wfSvc1.pool.Active())
	}

	// Simulate process restart by instantiating a brand-new workflows.Service reading only SQLite!
	fakeNow = fakeNow.Add(2 * time.Minute)
	wfSvc2 := newWFSvc()
	woken := wfSvc2.ProcessDueRuns(context.Background(), fakeNow)
	if woken != 1 {
		t.Fatalf("expected 1 sleeping run woken after restart, got %d", woken)
	}

	runAfterSleep, stepsAfterSleep, err := wfSvc2.GetRunWithSteps("approval-app", wf.ID, run1.ID, admin)
	if err != nil {
		t.Fatal(err)
	}
	if runAfterSleep.Status != RunStatusWaitingEvent || runAfterSleep.WaitingEventKey != "approval:REQ-42" {
		t.Fatalf("expected waiting_event for approval:REQ-42, got %+v", runAfterSleep)
	}
	if len(stepsAfterSleep) != 3 {
		t.Fatalf("expected 3 journal steps (prepare, cooldown, manager-approval), got %d", len(stepsAfterSleep))
	}

	// Verify prepare step did NOT re-execute on replay!
	kvEntry, err := svc.GetKV("approval-app", "prepare_exec_count")
	if err != nil || kvEntry == nil || kvEntry.Value != float64(1) {
		t.Fatalf("expected prepare_exec_count == 1 (idempotent replay), got %+v err=%v", kvEntry, err)
	}

	// Pass 3: deliver event signal across another simulated restart!
	wfSvc3 := newWFSvc()
	sigRes, err := wfSvc3.SignalEvent(context.Background(), "approval-app", SignalEventInput{
		EventKey: "approval:REQ-42",
		Payload:  map[string]any{"approved": true, "reviewer": "alice"},
	}, admin)
	if err != nil {
		t.Fatalf("SignalEvent: %v", err)
	}
	if sigRes.Matched != 1 || len(sigRes.ResumedRuns) != 1 {
		t.Fatalf("expected 1 matched run, got %+v", sigRes)
	}
	finalRun := sigRes.ResumedRuns[0]
	if finalRun.Status != RunStatusSucceeded {
		t.Fatalf("expected succeeded run, got %+v", finalRun)
	}
	outMap, ok := finalRun.OutputJSON.(map[string]any)
	if !ok || outMap["approved"] != true || outMap["reviewer"] != "alice" || outMap["ticket"] != "REQ-42" {
		t.Fatalf("unexpected final workflow output: %+v", finalRun.OutputJSON)
	}

	// Verify prepare still ran exactly once across all 3 passes!
	kvEntry2, _ := svc.GetKV("approval-app", "prepare_exec_count")
	if kvEntry2 == nil || kvEntry2.Value != float64(1) {
		t.Fatalf("expected prepare_exec_count to remain 1 after full workflow completion, got %+v", kvEntry2)
	}

	// Also verify event timeout resumes with null payload cleanly!
	runTimeout, err := wfSvc3.TriggerRun(context.Background(), "approval-app", wf.ID, map[string]any{"ticket": "REQ-TIMEOUT"}, admin)
	if err != nil {
		t.Fatal(err)
	}
	fakeNow = fakeNow.Add(2 * time.Minute)
	wfSvc3.ProcessDueRuns(context.Background(), fakeNow)
	fakeNow = fakeNow.Add(2 * time.Hour)
	wfSvc3.ProcessDueRuns(context.Background(), fakeNow)
	timedOutFinal, _, err := wfSvc3.GetRunWithSteps("approval-app", wf.ID, runTimeout.ID, admin)
	if err != nil {
		t.Fatal(err)
	}
	if timedOutFinal.Status != RunStatusSucceeded {
		t.Fatalf("expected timed-out waitForEvent to resume and finish gracefully, got %+v", timedOutFinal)
	}
	if out2, ok := timedOutFinal.OutputJSON.(map[string]any); !ok || out2["reviewer"] != "timeout" {
		t.Fatalf("expected reviewer=='timeout' when waitForEvent timed out, got %+v", timedOutFinal.OutputJSON)
	}

	// Cascade deletion removes workflows, runs, and steps
	if err := svc.DeleteTool("approval-app", admin); err != nil {
		t.Fatalf("DeleteTool: %v", err)
	}
	wfCnt, _ := app.CountRecords(schema.ColWorkflows, nil)
	runCnt, _ := app.CountRecords(schema.ColWorkflowRuns, nil)
	stepCnt, _ := app.CountRecords(schema.ColWorkflowSteps, nil)
	if wfCnt != 0 || runCnt != 0 || stepCnt != 0 {
		t.Fatalf("expected 0 workflows/runs/steps after tool cascade delete, got wf=%d runs=%d steps=%d", wfCnt, runCnt, stepCnt)
	}
}
