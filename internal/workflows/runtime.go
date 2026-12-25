package workflows

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/sandboxjs"
	"github.com/Sivan757/toolbay/internal/schema"
)

// Start launches the durable workflow wake-up & timeout scheduler loop (survives restarts cleanly).
func (s *Service) Start(ctx context.Context) {
	if s == nil || !s.enabled {
		return
	}
	s.workerMu.Lock()
	if s.cancel != nil {
		s.workerMu.Unlock()
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		// Immediate recovery pass on startup for runs due while process was down.
		s.ProcessDueRuns(runCtx, s.now())
		ticker := time.NewTicker(s.tickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				s.ProcessDueRuns(runCtx, s.now())
			}
		}
	}()
	s.workerMu.Unlock()
}

// Stop cancels the scheduler ticker and waits for in-flight workflow replay passes to finish cleanly.
func (s *Service) Stop() {
	if s == nil {
		return
	}
	s.workerMu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.workerMu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

// TriggerRun creates a durable workflow run and executes its initial replay pass synchronously
// until completion, failure, or suspension (sleep / waitForEvent with zero idle RAM).
func (s *Service) TriggerRun(ctx context.Context, slug, idOrName string, input any, actor *auth.Actor) (*WorkflowRunDTO, error) {
	if !s.enabled {
		return nil, fmt.Errorf("%w: 持久化工作流运行时已禁用", ErrForbidden)
	}
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	wfRec, err := s.findWorkflowRecord(toolRec.Id, idOrName)
	if err != nil {
		return nil, err
	}
	if !wfRec.GetBool("enabled") {
		return nil, fmt.Errorf("%w: 工作流 %q 当前已禁用", ErrConflict, wfRec.GetString("name"))
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColWorkflowRuns)
	if err != nil {
		return nil, err
	}
	nowStr := s.now().Format(time.RFC3339)
	runRec := core.NewRecord(col)
	runRec.Set("workflow_id", wfRec.Id)
	runRec.Set("workflow_name", wfRec.GetString("name"))
	runRec.Set("tool_id", toolRec.Id)
	runRec.Set("tool_slug", toolRec.GetString("slug"))
	runRec.Set("status", RunStatusRunning)
	if input != nil {
		runRec.Set("input_json", input)
	}
	runRec.Set("triggered_by", actorLabel(actor))
	runRec.Set("steps_completed", 0)
	runRec.Set("started_at", nowStr)
	if err := s.app.Save(runRec); err != nil {
		return nil, err
	}

	wfRec.Set("last_run_at", nowStr)
	wfRec.Set("last_status", RunStatusRunning)
	_ = s.app.Save(wfRec)

	s.executeReplayPass(ctx, runRec.Id)

	fresh, err := s.app.FindRecordById(schema.ColWorkflowRuns, runRec.Id)
	if err != nil {
		dto := workflowRunRecordToDTO(runRec)
		return &dto, nil
	}
	dto := workflowRunRecordToDTO(fresh)
	return &dto, nil
}

// SignalEvent delivers an event payload to all waiting workflow runs matching (tool, event_key[, run_id])
// and advances each matched run synchronously through its next replay pass.
func (s *Service) SignalEvent(ctx context.Context, slug string, in SignalEventInput, actor *auth.Actor) (*SignalEventResult, error) {
	if !s.enabled {
		return nil, fmt.Errorf("%w: 持久化工作流运行时已禁用", ErrForbidden)
	}
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	eventKey := strings.TrimSpace(in.EventKey)
	if eventKey == "" || len(eventKey) > 160 {
		return nil, fmt.Errorf("%w: event_key must be 1-160 characters", ErrValidation)
	}

	filter := "tool_id = {:tid} && status = {:st} && waiting_event_key = {:ek}"
	params := dbx.Params{
		"tid": toolRec.Id,
		"st":  RunStatusWaitingEvent,
		"ek":  eventKey,
	}
	if rid := strings.TrimSpace(in.RunID); rid != "" {
		filter += " && id = {:rid}"
		params["rid"] = rid
	}

	runs, err := s.app.FindRecordsByFilter(schema.ColWorkflowRuns, filter, "+created", 50, 0, params)
	if err != nil {
		return nil, err
	}

	resumed := make([]WorkflowRunDTO, 0, len(runs))
	for _, runRec := range runs {
		// Commit payload to the waiting step record in tb_workflow_steps.
		stepRecs, sErr := s.app.FindRecordsByFilter(
			schema.ColWorkflowSteps,
			"run_id = {:rid} && kind = {:kind} && status = {:st} && event_key = {:ek}",
			"-created",
			5,
			0,
			dbx.Params{
				"rid":  runRec.Id,
				"kind": StepKindWaitEvent,
				"st":   StepStatusWaitingEvent,
				"ek":   eventKey,
			},
		)
		if sErr == nil {
			for _, sr := range stepRecs {
				sr.Set("status", StepStatusSucceeded)
				if in.Payload != nil {
					sr.Set("output_json", in.Payload)
				}
				_ = s.app.Save(sr)
			}
		}

		runRec.Set("status", RunStatusRunning)
		runRec.Set("waiting_event_key", "")
		runRec.Set("event_timeout_at", "")
		if err := s.app.Save(runRec); err != nil {
			continue
		}

		s.executeReplayPass(ctx, runRec.Id)
		if fresh, fErr := s.app.FindRecordById(schema.ColWorkflowRuns, runRec.Id); fErr == nil && fresh != nil {
			resumed = append(resumed, workflowRunRecordToDTO(fresh))
		} else {
			resumed = append(resumed, workflowRunRecordToDTO(runRec))
		}
	}

	return &SignalEventResult{
		Matched:     len(resumed),
		ResumedRuns: resumed,
	}, nil
}

// ProcessDueRuns wakes sleeping runs whose wake_at <= now and times out waiting_event runs whose event_timeout_at <= now.
// Safe to invoke directly in unit tests or across simulated restarts.
func (s *Service) ProcessDueRuns(ctx context.Context, now time.Time) int {
	if s == nil || s.app == nil || !s.enabled {
		return 0
	}
	nowUTC := now.UTC()
	nowRFC := nowUTC.Format(time.RFC3339)
	dispatched := 0

	// 1. Sleeping runs whose wake_at <= now
	sleepingRuns, err := s.app.FindRecordsByFilter(
		schema.ColWorkflowRuns,
		"status = {:st} && wake_at != '' && wake_at <= {:now}",
		"+wake_at",
		50,
		0,
		dbx.Params{"st": RunStatusSleeping, "now": nowRFC},
	)
	if err == nil {
		for _, runRec := range sleepingRuns {
			if !s.tryMarkRunActive(runRec.Id) {
				continue
			}
			// Mark sleeping steps due as succeeded.
			if steps, sErr := s.app.FindRecordsByFilter(
				schema.ColWorkflowSteps,
				"run_id = {:rid} && kind = {:kind} && status = {:st}",
				"+created",
				10,
				0,
				dbx.Params{"rid": runRec.Id, "kind": StepKindSleep, "st": StepStatusSleeping},
			); sErr == nil {
				for _, sr := range steps {
					sr.Set("status", StepStatusSucceeded)
					_ = s.app.Save(sr)
				}
			}
			runRec.Set("status", RunStatusRunning)
			runRec.Set("wake_at", "")
			_ = s.app.Save(runRec)
			s.unmarkRunActive(runRec.Id)

			s.executeReplayPass(ctx, runRec.Id)
			dispatched++
		}
	}

	// 2. Waiting-event runs whose event_timeout_at <= now
	timedOutRuns, err := s.app.FindRecordsByFilter(
		schema.ColWorkflowRuns,
		"status = {:st} && event_timeout_at != '' && event_timeout_at <= {:now}",
		"+event_timeout_at",
		50,
		0,
		dbx.Params{"st": RunStatusWaitingEvent, "now": nowRFC},
	)
	if err == nil {
		for _, runRec := range timedOutRuns {
			if !s.tryMarkRunActive(runRec.Id) {
				continue
			}
			if steps, sErr := s.app.FindRecordsByFilter(
				schema.ColWorkflowSteps,
				"run_id = {:rid} && kind = {:kind} && status = {:st}",
				"+created",
				10,
				0,
				dbx.Params{"rid": runRec.Id, "kind": StepKindWaitEvent, "st": StepStatusWaitingEvent},
			); sErr == nil {
				for _, sr := range steps {
					sr.Set("status", StepStatusTimedOut)
					_ = s.app.Save(sr)
				}
			}
			runRec.Set("status", RunStatusRunning)
			runRec.Set("waiting_event_key", "")
			runRec.Set("event_timeout_at", "")
			_ = s.app.Save(runRec)
			s.unmarkRunActive(runRec.Id)

			s.executeReplayPass(ctx, runRec.Id)
			dispatched++
		}
	}

	return dispatched
}

func (s *Service) tryMarkRunActive(runID string) bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if _, busy := s.activeRuns[runID]; busy {
		return false
	}
	s.activeRuns[runID] = struct{}{}
	return true
}

func (s *Service) unmarkRunActive(runID string) {
	s.runMu.Lock()
	delete(s.activeRuns, runID)
	s.runMu.Unlock()
}

func (s *Service) executeReplayPass(ctx context.Context, runID string) {
	if !s.tryMarkRunActive(runID) {
		return
	}
	defer s.unmarkRunActive(runID)

	if ctx == nil {
		ctx = context.Background()
	}
	release, err := s.pool.AcquireTimeout(ctx, 10*time.Second)
	if err != nil {
		return
	}
	defer release()

	runRec, err := s.app.FindRecordById(schema.ColWorkflowRuns, runID)
	if err != nil || runRec == nil {
		return
	}
	if runRec.GetString("status") == RunStatusCancelled {
		return
	}
	wfRec, err := s.app.FindRecordById(schema.ColWorkflows, runRec.GetString("workflow_id"))
	if err != nil || wfRec == nil {
		s.failRun(runRec, nil, "workflow definition was deleted")
		return
	}
	var toolRec *core.Record
	if s.access != nil {
		toolRec, _ = s.access.FindToolRecord(wfRec.GetString("tool_slug"))
	}

	secrets, decErr := s.decryptSecrets(wfRec)
	if decErr != nil {
		s.failRun(runRec, wfRec, "密钥解密失败: "+decErr.Error())
		return
	}
	var allowedHosts []string
	_ = wfRec.UnmarshalJSONField("allowed_hosts", &allowedHosts)

	var inputVal any
	hasInput := false
	if rawIn := runRec.GetString("input_json"); rawIn != "" && rawIn != "null" {
		_ = json.Unmarshal([]byte(rawIn), &inputVal)
		hasInput = true
	}

	var privSet map[string]struct{}
	if s.access != nil && toolRec != nil {
		eff := netguard.FilterPrivateHostAllowlist(s.access.ResolveEffectivePrivateHosts(toolRec.GetString("workspace_id")))
		if len(eff) > 0 {
			privSet = make(map[string]struct{}, len(eff))
			for _, h := range eff {
				privSet[h] = struct{}{}
			}
		}
	}

	stepHandler := &sqliteStepHandler{
		svc:    s,
		runRec: runRec,
	}

	timeout := time.Duration(s.clampTimeoutSeconds(wfRec.GetInt("timeout_seconds"))) * time.Second
	memMB := s.clampMemoryMB(wfRec.GetInt("memory_limit_mb"))
	maxHTTP := clampMaxHTTP(wfRec.GetInt("max_http_requests"))

	meta := sandboxjs.ExecMeta{
		RunID:                runRec.Id,
		RunName:              wfRec.GetString("name"),
		ScriptName:           "wf_" + wfRec.GetString("name") + ".js",
		ToolSlug:             wfRec.GetString("tool_slug"),
		ActorLabel:           "workflow:" + wfRec.GetString("name"),
		TriggerSource:        "workflow",
		AllowedHosts:         allowedHosts,
		PrivateHostAllowlist: privSet,
		Secrets:              secrets,
		MaxHTTPRequests:      maxHTTP,
		Input:                inputVal,
		HasInput:             hasInput,
		ConnResolver:         s.makeConnResolver(toolRec),
		WorkflowSteps:        stepHandler,
		HTTPTransport:        s.httpTransport,
	}
	bridge := sandboxjs.NewHostBridge(meta, s.data)
	// Run deterministic replay pass; Wasm instance is unconditionally destroyed before Run returns.
	res := s.engine.Run(ctx, wfRec.GetString("script"), memMB, timeout, bridge)

	// Refresh run record in case cancelled concurrently.
	freshRun, fErr := s.app.FindRecordById(schema.ColWorkflowRuns, runRec.Id)
	if fErr == nil && freshRun != nil {
		runRec = freshRun
	}
	if runRec.GetString("status") == RunStatusCancelled {
		return
	}

	// Count completed steps accurately.
	completedCount, _ := s.app.CountRecords(schema.ColWorkflowSteps, dbx.HashExp{
		"run_id": runRec.Id,
		"status": StepStatusSucceeded,
	})
	runRec.Set("steps_completed", int(completedCount))

	switch res.Status {
	case sandboxjs.StatusSuspended:
		dec := res.Suspend
		if dec != nil && dec.Kind == StepKindSleep {
			runRec.Set("status", RunStatusSleeping)
			runRec.Set("wake_at", dec.WakeAt)
			runRec.Set("waiting_event_key", "")
			runRec.Set("event_timeout_at", "")
		} else if dec != nil && dec.Kind == StepKindWaitEvent {
			runRec.Set("status", RunStatusWaitingEvent)
			runRec.Set("wake_at", "")
			runRec.Set("waiting_event_key", dec.EventKey)
			runRec.Set("event_timeout_at", dec.TimeoutAt)
		}
		_ = s.app.Save(runRec)
		wfRec.Set("last_status", runRec.GetString("status"))
		wfRec.Set("last_error", "")
		_ = s.app.Save(wfRec)

	case sandboxjs.StatusSuccess:
		nowStr := s.now().Format(time.RFC3339)
		runRec.Set("status", RunStatusSucceeded)
		if res.ResultJSON != nil {
			runRec.Set("output_json", res.ResultJSON)
		}
		runRec.Set("error", "")
		runRec.Set("wake_at", "")
		runRec.Set("waiting_event_key", "")
		runRec.Set("event_timeout_at", "")
		runRec.Set("completed_at", nowStr)
		_ = s.app.Save(runRec)

		wfRec.Set("last_status", RunStatusSucceeded)
		wfRec.Set("last_error", "")
		_ = s.app.Save(wfRec)

	default:
		errText := res.Error
		if errText == "" {
			errText = "workflow execution failed (" + string(res.Status) + ")"
		}
		s.failRun(runRec, wfRec, errText)
	}
}

func (s *Service) failRun(runRec, wfRec *core.Record, errMsg string) {
	nowStr := s.now().Format(time.RFC3339)
	runRec.Set("status", RunStatusFailed)
	runRec.Set("error", sandboxjs.TruncateUTF8Bytes(errMsg, 2000))
	runRec.Set("wake_at", "")
	runRec.Set("waiting_event_key", "")
	runRec.Set("event_timeout_at", "")
	runRec.Set("completed_at", nowStr)
	_ = s.app.Save(runRec)
	if wfRec != nil {
		wfRec.Set("last_status", RunStatusFailed)
		wfRec.Set("last_error", sandboxjs.TruncateUTF8Bytes(errMsg, 1000))
		_ = s.app.Save(wfRec)
	}
}

func (s *Service) makeConnResolver(toolRec *core.Record) sandboxjs.ConnResolver {
	if s.connections == nil || toolRec == nil {
		return nil
	}
	return func(name string) (*sandboxjs.ConnSpec, error) {
		resolved, err := s.connections.ResolveConnectionForTool(toolRec, name)
		if err != nil {
			return nil, err
		}
		allowPrivate := false
		targetURL := resolved.BaseURL
		if targetURL == "" {
			targetURL = resolved.EndpointURL
		}
		if parsed, pErr := url.Parse(targetURL); pErr == nil {
			host := strings.ToLower(strings.TrimRight(strings.TrimSpace(parsed.Hostname()), "."))
			if host != "" && !netguard.IsHardBlockedAllowlistHost(host) && s.access != nil {
				var pool []string
				if resolved.Scope == "platform" {
					pool = netguard.FilterPrivateHostAllowlist(s.access.GetJobsPrivateHostAllowlist())
				} else {
					pool = netguard.FilterPrivateHostAllowlist(s.access.ResolveEffectivePrivateHosts(toolRec.GetString("workspace_id")))
				}
				for _, allowed := range pool {
					if allowed == host {
						allowPrivate = true
						break
					}
				}
			}
		}
		return &sandboxjs.ConnSpec{
			Name:         resolved.Name,
			ProviderType: resolved.ProviderType,
			BaseURL:      resolved.BaseURL,
			EndpointURL:  resolved.EndpointURL,
			DefaultModel: resolved.DefaultModel,
			Protocol:     resolved.Protocol,
			Headers:      resolved.Headers,
			AuthHeaders:  resolved.AuthHeaders,
			SecretValues: resolved.SecretValues,
			AllowPrivate: allowPrivate,
		}, nil
	}
}

type sqliteStepHandler struct {
	svc    *Service
	runRec *core.Record
}

func (h *sqliteStepHandler) findStep(key string) (*core.Record, error) {
	rec, err := h.svc.app.FindFirstRecordByFilter(
		schema.ColWorkflowSteps,
		"run_id = {:rid} && step_key = {:key}",
		dbx.Params{"rid": h.runRec.Id, "key": key},
	)
	if err != nil {
		return nil, err
	}
	return rec, nil
}

func (h *sqliteStepHandler) checkStepQuota() error {
	cnt, err := h.svc.app.CountRecords(schema.ColWorkflowSteps, dbx.HashExp{"run_id": h.runRec.Id})
	if err != nil {
		return err
	}
	if int(cnt) >= MaxStepsPerRun {
		return fmt.Errorf("workflow exceeded maximum %d steps per run", MaxStepsPerRun)
	}
	return nil
}

func (h *sqliteStepHandler) LookupRunStep(key string) (bool, any, error) {
	k := strings.TrimSpace(key)
	if k == "" || len(k) > 160 {
		return false, nil, fmt.Errorf("step key must be 1-160 characters")
	}
	rec, err := h.findStep(k)
	if err == nil && rec != nil {
		if rec.GetString("status") == StepStatusSucceeded {
			var out any
			if raw := rec.GetString("output_json"); raw != "" && raw != "null" {
				_ = json.Unmarshal([]byte(raw), &out)
			}
			return true, out, nil
		}
	}
	if err := h.checkStepQuota(); err != nil {
		return false, nil, err
	}
	return false, nil, nil
}

func (h *sqliteStepHandler) CommitRunStep(key string, output any, durationMs int64) error {
	k := strings.TrimSpace(key)
	if k == "" || len(k) > 160 {
		return fmt.Errorf("step key must be 1-160 characters")
	}
	rec, err := h.findStep(k)
	if err != nil || rec == nil {
		if err := h.checkStepQuota(); err != nil {
			return err
		}
		col, cErr := h.svc.app.FindCollectionByNameOrId(schema.ColWorkflowSteps)
		if cErr != nil {
			return cErr
		}
		rec = core.NewRecord(col)
		rec.Set("run_id", h.runRec.Id)
		rec.Set("step_key", k)
		rec.Set("kind", StepKindRun)
		rec.Set("attempts", 1)
	} else {
		rec.Set("attempts", rec.GetInt("attempts")+1)
	}
	rec.Set("status", StepStatusSucceeded)
	if output != nil {
		rec.Set("output_json", output)
	}
	rec.Set("duration_ms", durationMs)
	rec.Set("error", "")
	return h.svc.app.Save(rec)
}

func (h *sqliteStepHandler) SleepStep(key string, durationMs int64) (sandboxjs.StepDecision, error) {
	k := strings.TrimSpace(key)
	if k == "" || len(k) > 160 {
		return sandboxjs.StepDecision{}, fmt.Errorf("sleep step key must be 1-160 characters")
	}
	maxMs := int64(MaxSleepDays) * 24 * int64(time.Hour/time.Millisecond)
	if durationMs < 0 || durationMs > maxMs {
		return sandboxjs.StepDecision{}, fmt.Errorf("step.sleep duration must be between 0 and %d days", MaxSleepDays)
	}

	now := h.svc.now()
	if rec, err := h.findStep(k); err == nil && rec != nil {
		st := rec.GetString("status")
		if st == StepStatusSucceeded {
			return sandboxjs.StepDecision{Completed: true}, nil
		}
		if wakeStr := rec.GetString("wake_at"); wakeStr != "" {
			if wakeTime, pErr := time.Parse(time.RFC3339, wakeStr); pErr == nil && !wakeTime.After(now) {
				rec.Set("status", StepStatusSucceeded)
				_ = h.svc.app.Save(rec)
				return sandboxjs.StepDecision{Completed: true}, nil
			}
			return sandboxjs.StepDecision{
				Suspend: true,
				Kind:    StepKindSleep,
				StepKey: k,
				WakeAt:  wakeStr,
			}, nil
		}
	}

	if err := h.checkStepQuota(); err != nil {
		return sandboxjs.StepDecision{}, err
	}
	col, err := h.svc.app.FindCollectionByNameOrId(schema.ColWorkflowSteps)
	if err != nil {
		return sandboxjs.StepDecision{}, err
	}
	wakeAt := now.Add(time.Duration(durationMs) * time.Millisecond).UTC().Format(time.RFC3339)
	rec := core.NewRecord(col)
	rec.Set("run_id", h.runRec.Id)
	rec.Set("step_key", k)
	rec.Set("kind", StepKindSleep)
	rec.Set("status", StepStatusSleeping)
	rec.Set("wake_at", wakeAt)
	rec.Set("attempts", 1)
	if err := h.svc.app.Save(rec); err != nil {
		return sandboxjs.StepDecision{}, err
	}
	return sandboxjs.StepDecision{
		Suspend: true,
		Kind:    StepKindSleep,
		StepKey: k,
		WakeAt:  wakeAt,
	}, nil
}

func (h *sqliteStepHandler) WaitForEventStep(key string, eventKey string, timeoutMs int64) (sandboxjs.StepDecision, error) {
	k := strings.TrimSpace(key)
	ek := strings.TrimSpace(eventKey)
	if k == "" || len(k) > 160 {
		return sandboxjs.StepDecision{}, fmt.Errorf("waitForEvent step key must be 1-160 characters")
	}
	if ek == "" || len(ek) > 160 {
		return sandboxjs.StepDecision{}, fmt.Errorf("waitForEvent eventKey must be 1-160 characters")
	}
	maxMs := int64(MaxSleepDays) * 24 * int64(time.Hour/time.Millisecond)
	if timeoutMs < 0 || timeoutMs > maxMs {
		return sandboxjs.StepDecision{}, fmt.Errorf("step.waitForEvent timeout must be between 0 and %d days", MaxSleepDays)
	}

	now := h.svc.now()
	if rec, err := h.findStep(k); err == nil && rec != nil {
		switch rec.GetString("status") {
		case StepStatusSucceeded:
			var payload any
			if raw := rec.GetString("output_json"); raw != "" && raw != "null" {
				_ = json.Unmarshal([]byte(raw), &payload)
			}
			return sandboxjs.StepDecision{Completed: true, Payload: payload}, nil
		case StepStatusTimedOut:
			return sandboxjs.StepDecision{Completed: true, Payload: nil}, nil
		case StepStatusWaitingEvent:
			if toStr := rec.GetString("wake_at"); toStr != "" {
				if toTime, pErr := time.Parse(time.RFC3339, toStr); pErr == nil && !toTime.After(now) {
					rec.Set("status", StepStatusTimedOut)
					_ = h.svc.app.Save(rec)
					return sandboxjs.StepDecision{Completed: true, Payload: nil}, nil
				}
			}
			return sandboxjs.StepDecision{
				Suspend:   true,
				Kind:      StepKindWaitEvent,
				StepKey:   k,
				EventKey:  ek,
				TimeoutAt: rec.GetString("wake_at"),
			}, nil
		}
	}

	if err := h.checkStepQuota(); err != nil {
		return sandboxjs.StepDecision{}, err
	}
	col, err := h.svc.app.FindCollectionByNameOrId(schema.ColWorkflowSteps)
	if err != nil {
		return sandboxjs.StepDecision{}, err
	}
	timeoutAt := ""
	if timeoutMs > 0 {
		timeoutAt = now.Add(time.Duration(timeoutMs) * time.Millisecond).UTC().Format(time.RFC3339)
	}
	rec := core.NewRecord(col)
	rec.Set("run_id", h.runRec.Id)
	rec.Set("step_key", k)
	rec.Set("kind", StepKindWaitEvent)
	rec.Set("status", StepStatusWaitingEvent)
	rec.Set("event_key", ek)
	rec.Set("wake_at", timeoutAt)
	rec.Set("attempts", 1)
	if err := h.svc.app.Save(rec); err != nil {
		return sandboxjs.StepDecision{}, err
	}
	return sandboxjs.StepDecision{
		Suspend:   true,
		Kind:      StepKindWaitEvent,
		StepKey:   k,
		EventKey:  ek,
		TimeoutAt: timeoutAt,
	}, nil
}
