package service

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/Sivan757/toolbay/internal/schema"
)

// TopFailingJobDTO summarizes recent failures/timeouts/OOMs for a single scheduled job.
type TopFailingJobDTO struct {
	JobID         string `json:"job_id"`
	Name          string `json:"name"`
	ToolSlug      string `json:"tool_slug"`
	TotalRuns     int    `json:"total_runs"`
	ErrorRuns     int    `json:"error_runs"`
	TimeoutRuns   int    `json:"timeout_runs"`
	OOMRuns       int    `json:"oom_runs"`
	AvgDurationMs int64  `json:"avg_duration_ms"`
	LastError     string `json:"last_error,omitempty"`
}

// JobRuntimeTelemetryDTO aggregates scheduled job execution metrics over a window.
type JobRuntimeTelemetryDTO struct {
	TotalRuns   int                `json:"total_runs"`
	SuccessRuns int                `json:"success_runs"`
	FailedRuns  int                `json:"failed_runs"`
	TimeoutRuns int                `json:"timeout_runs"`
	OOMRuns     int                `json:"oom_runs"`
	ErrorRate   float64            `json:"error_rate"`
	TopFailing  []TopFailingJobDTO `json:"top_failing"`
}

// TopFailingFunctionDTO summarizes recent errors/timeouts/OOMs for a single sandbox function.
type TopFailingFunctionDTO struct {
	FunctionID    string `json:"function_id"`
	Name          string `json:"name"`
	Route         string `json:"route"`
	ToolSlug      string `json:"tool_slug"`
	TotalLogs     int    `json:"total_logs"`
	ErrorCount    int    `json:"error_count"`
	TimeoutCount  int    `json:"timeout_count"`
	OOMCount      int    `json:"oom_count"`
	AvgDurationMs int64  `json:"avg_duration_ms"`
	LastError     string `json:"last_error,omitempty"`
}

// FunctionRuntimeTelemetryDTO aggregates function log metrics over a window.
type FunctionRuntimeTelemetryDTO struct {
	TotalLogs     int                     `json:"total_logs"`
	OKCount       int                     `json:"ok_count"`
	StreamedCount int                     `json:"streamed_count"`
	ErrorCount    int                     `json:"error_count"`
	TimeoutCount  int                     `json:"timeout_count"`
	OOMCount      int                     `json:"oom_count"`
	ErrorRate     float64                 `json:"error_rate"`
	TopFailing    []TopFailingFunctionDTO `json:"top_failing"`
}

// WorkflowRuntimeTelemetryDTO aggregates durable workflow run counts over a window.
type WorkflowRuntimeTelemetryDTO struct {
	TotalRuns        int `json:"total_runs"`
	RunningRuns      int `json:"running_runs"`
	SleepingRuns     int `json:"sleeping_runs"`
	WaitingEventRuns int `json:"waiting_event_runs"`
	SucceededRuns    int `json:"succeeded_runs"`
	FailedRuns       int `json:"failed_runs"`
}

// AdminRuntimeStatsDTO is returned by GET /api/toolbay/admin/runtime-stats.
type AdminRuntimeStatsDTO struct {
	RuntimeProfile string                      `json:"runtime_profile"`
	WindowHours    int                         `json:"window_hours"`
	GeneratedAt    string                      `json:"generated_at"`
	Jobs           JobRuntimeTelemetryDTO      `json:"jobs"`
	Functions      FunctionRuntimeTelemetryDTO `json:"functions"`
	Workflows      WorkflowRuntimeTelemetryDTO `json:"workflows"`
}

// GetAdminRuntimeStats aggregates job, function, and workflow runtime telemetry for the past windowHours.
func (s *OpsWebhookService) GetAdminRuntimeStats(windowHours int, runtimeProfile string) (*AdminRuntimeStatsDTO, error) {
	if windowHours <= 0 {
		windowHours = 24
	}
	if windowHours > 720 {
		windowHours = 720
	}
	profile := strings.ToLower(strings.TrimSpace(runtimeProfile))
	if profile != "intranet" {
		profile = "strict"
	}

	now := time.Now().UTC()
	cutoff := now.Add(-time.Duration(windowHours) * time.Hour).Format("2006-01-02 15:04:05.000Z")

	out := &AdminRuntimeStatsDTO{
		RuntimeProfile: profile,
		WindowHours:    windowHours,
		GeneratedAt:    now.Format(time.RFC3339),
		Jobs: JobRuntimeTelemetryDTO{
			TopFailing: []TopFailingJobDTO{},
		},
		Functions: FunctionRuntimeTelemetryDTO{
			TopFailing: []TopFailingFunctionDTO{},
		},
	}

	if s == nil || s.app == nil || s.app.DB() == nil {
		return out, nil
	}

	s.collectJobTelemetry(cutoff, &out.Jobs)
	s.collectFunctionTelemetry(cutoff, &out.Functions)
	s.collectWorkflowTelemetry(cutoff, &out.Workflows)
	return out, nil
}

func (s *OpsWebhookService) collectJobTelemetry(cutoff string, dst *JobRuntimeTelemetryDTO) {
	if _, err := s.app.FindCollectionByNameOrId(schema.ColJobRuns); err != nil {
		return
	}
	type jobRunRow struct {
		JobID      string `db:"job_id"`
		ToolSlug   string `db:"tool_slug"`
		Status     string `db:"status"`
		DurationMs int64  `db:"duration_ms"`
		ErrText    string `db:"error"`
		Created    string `db:"created"`
	}
	var rows []jobRunRow
	if err := s.app.DB().NewQuery(
		fmt.Sprintf("SELECT job_id, tool_slug, status, duration_ms, error, created FROM %s WHERE created >= {:cutoff} ORDER BY created DESC LIMIT 10000", schema.ColJobRuns),
	).Bind(dbx.Params{"cutoff": cutoff}).All(&rows); err != nil {
		return
	}

	// Map job names best-effort.
	jobNames := map[string]string{}
	if _, err := s.app.FindCollectionByNameOrId(schema.ColJobs); err == nil {
		type nameRow struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}
		var nRows []nameRow
		if err := s.app.DB().NewQuery(fmt.Sprintf("SELECT id, name FROM %s", schema.ColJobs)).All(&nRows); err == nil {
			for _, nr := range nRows {
				jobNames[nr.ID] = nr.Name
			}
		}
	}

	type agg struct {
		dto        TopFailingJobDTO
		totalDurMs int64
	}
	byJob := map[string]*agg{}
	for _, r := range rows {
		dst.TotalRuns++
		a, ok := byJob[r.JobID]
		if !ok {
			a = &agg{
				dto: TopFailingJobDTO{
					JobID:    r.JobID,
					Name:     jobNames[r.JobID],
					ToolSlug: r.ToolSlug,
				},
			}
			byJob[r.JobID] = a
		}
		a.dto.TotalRuns++
		a.totalDurMs += r.DurationMs
		switch r.Status {
		case "success":
			dst.SuccessRuns++
		case "failed":
			dst.FailedRuns++
			a.dto.ErrorRuns++
		case "timeout":
			dst.TimeoutRuns++
			a.dto.TimeoutRuns++
		case "oom":
			dst.OOMRuns++
			a.dto.OOMRuns++
		}
		if a.dto.LastError == "" && strings.TrimSpace(r.ErrText) != "" {
			a.dto.LastError = r.ErrText
		}
	}
	failures := dst.FailedRuns + dst.TimeoutRuns + dst.OOMRuns
	if dst.TotalRuns > 0 {
		dst.ErrorRate = roundRate(float64(failures) / float64(dst.TotalRuns))
	}

	failing := make([]TopFailingJobDTO, 0, len(byJob))
	for _, a := range byJob {
		bad := a.dto.ErrorRuns + a.dto.TimeoutRuns + a.dto.OOMRuns
		if bad == 0 {
			continue
		}
		if a.dto.TotalRuns > 0 {
			a.dto.AvgDurationMs = a.totalDurMs / int64(a.dto.TotalRuns)
		}
		if a.dto.Name == "" {
			a.dto.Name = a.dto.JobID
		}
		failing = append(failing, a.dto)
	}
	sort.Slice(failing, func(i, j int) bool {
		bi := failing[i].ErrorRuns + failing[i].TimeoutRuns + failing[i].OOMRuns
		bj := failing[j].ErrorRuns + failing[j].TimeoutRuns + failing[j].OOMRuns
		if bi != bj {
			return bi > bj
		}
		return failing[i].TotalRuns > failing[j].TotalRuns
	})
	if len(failing) > 10 {
		failing = failing[:10]
	}
	dst.TopFailing = failing
}

func (s *OpsWebhookService) collectFunctionTelemetry(cutoff string, dst *FunctionRuntimeTelemetryDTO) {
	if _, err := s.app.FindCollectionByNameOrId(schema.ColFunctionLogs); err != nil {
		return
	}
	type fnLogRow struct {
		FunctionID   string `db:"function_id"`
		FunctionName string `db:"function_name"`
		Route        string `db:"route"`
		ToolSlug     string `db:"tool_slug"`
		Status       string `db:"status"`
		DurationMs   int64  `db:"duration_ms"`
		ErrText      string `db:"error"`
		Created      string `db:"created"`
	}
	var rows []fnLogRow
	if err := s.app.DB().NewQuery(
		fmt.Sprintf("SELECT function_id, function_name, route, tool_slug, status, duration_ms, error, created FROM %s WHERE created >= {:cutoff} ORDER BY created DESC LIMIT 10000", schema.ColFunctionLogs),
	).Bind(dbx.Params{"cutoff": cutoff}).All(&rows); err != nil {
		return
	}

	type agg struct {
		dto        TopFailingFunctionDTO
		totalDurMs int64
	}
	byFn := map[string]*agg{}
	for _, r := range rows {
		dst.TotalLogs++
		a, ok := byFn[r.FunctionID]
		if !ok {
			a = &agg{
				dto: TopFailingFunctionDTO{
					FunctionID: r.FunctionID,
					Name:       r.FunctionName,
					Route:      r.Route,
					ToolSlug:   r.ToolSlug,
				},
			}
			byFn[r.FunctionID] = a
		}
		a.dto.TotalLogs++
		a.totalDurMs += r.DurationMs
		switch r.Status {
		case "ok":
			dst.OKCount++
		case "streamed":
			dst.StreamedCount++
		case "error":
			dst.ErrorCount++
			a.dto.ErrorCount++
		case "timeout":
			dst.TimeoutCount++
			a.dto.TimeoutCount++
		case "oom":
			dst.OOMCount++
			a.dto.OOMCount++
		}
		if a.dto.LastError == "" && strings.TrimSpace(r.ErrText) != "" {
			a.dto.LastError = r.ErrText
		}
	}
	failures := dst.ErrorCount + dst.TimeoutCount + dst.OOMCount
	if dst.TotalLogs > 0 {
		dst.ErrorRate = roundRate(float64(failures) / float64(dst.TotalLogs))
	}

	failing := make([]TopFailingFunctionDTO, 0, len(byFn))
	for _, a := range byFn {
		bad := a.dto.ErrorCount + a.dto.TimeoutCount + a.dto.OOMCount
		if bad == 0 {
			continue
		}
		if a.dto.TotalLogs > 0 {
			a.dto.AvgDurationMs = a.totalDurMs / int64(a.dto.TotalLogs)
		}
		if a.dto.Name == "" {
			a.dto.Name = a.dto.FunctionID
		}
		failing = append(failing, a.dto)
	}
	sort.Slice(failing, func(i, j int) bool {
		bi := failing[i].ErrorCount + failing[i].TimeoutCount + failing[i].OOMCount
		bj := failing[j].ErrorCount + failing[j].TimeoutCount + failing[j].OOMCount
		if bi != bj {
			return bi > bj
		}
		return failing[i].TotalLogs > failing[j].TotalLogs
	})
	if len(failing) > 10 {
		failing = failing[:10]
	}
	dst.TopFailing = failing
}

func (s *OpsWebhookService) collectWorkflowTelemetry(cutoff string, dst *WorkflowRuntimeTelemetryDTO) {
	if _, err := s.app.FindCollectionByNameOrId(schema.ColWorkflowRuns); err != nil {
		return
	}
	type statusCountRow struct {
		Status string `db:"status"`
		Cnt    int    `db:"cnt"`
	}
	var rows []statusCountRow
	if err := s.app.DB().NewQuery(
		fmt.Sprintf("SELECT status, COUNT(*) AS cnt FROM %s WHERE created >= {:cutoff} GROUP BY status", schema.ColWorkflowRuns),
	).Bind(dbx.Params{"cutoff": cutoff}).All(&rows); err != nil {
		return
	}
	for _, r := range rows {
		dst.TotalRuns += r.Cnt
		switch r.Status {
		case "running":
			dst.RunningRuns += r.Cnt
		case "sleeping":
			dst.SleepingRuns += r.Cnt
		case "waiting_event":
			dst.WaitingEventRuns += r.Cnt
		case "succeeded":
			dst.SucceededRuns += r.Cnt
		case "failed":
			dst.FailedRuns += r.Cnt
		}
	}
}

func roundRate(v float64) float64 {
	return math.Round(v*10000) / 10000
}
