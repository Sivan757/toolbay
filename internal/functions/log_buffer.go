package functions

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/schema"
)

type bufferedLogEntry struct {
	FunctionID   string
	FunctionName string
	ToolID       string
	ToolSlug     string
	Route        string
	Method       string
	Status       string
	HTTPStatus   int
	DurationMs   int64
	MemoryPeakKB int64
	HTTPRequests int
	Streamed     bool
	Logs         string
	Error        string
	TriggeredBy  string
	InvokedAt    string
	PersistLog   bool // true for errors, slow calls, or debug_logs=true
}

// asyncLogBuffer batches function invocation logs and last-status updates into a single
// SQLite transaction every 5s so high-QPS functions never contend on SQLite write locks.
type asyncLogBuffer struct {
	app           core.App
	flushInterval time.Duration

	mu      sync.Mutex
	pending []bufferedLogEntry

	workerMu sync.Mutex
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func newAsyncLogBuffer(app core.App, interval time.Duration) *asyncLogBuffer {
	if interval <= 0 {
		interval = LogFlushInterval
	}
	return &asyncLogBuffer{
		app:           app,
		flushInterval: interval,
	}
}

func (b *asyncLogBuffer) Enqueue(entry bufferedLogEntry) {
	if b == nil {
		return
	}
	b.mu.Lock()
	if len(b.pending) >= LogBufferMaxPending {
		// Drop oldest non-error entry to protect memory under extreme bursts.
		b.pending = b.pending[1:]
	}
	b.pending = append(b.pending, entry)
	b.mu.Unlock()
}

func (b *asyncLogBuffer) Start(ctx context.Context) {
	if b == nil {
		return
	}
	b.workerMu.Lock()
	if b.cancel != nil {
		b.workerMu.Unlock()
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	b.cancel = cancel
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		ticker := time.NewTicker(b.flushInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				b.Flush()
				return
			case <-ticker.C:
				b.Flush()
			}
		}
	}()
	b.workerMu.Unlock()
}

func (b *asyncLogBuffer) Stop() {
	if b == nil {
		return
	}
	b.workerMu.Lock()
	cancel := b.cancel
	b.cancel = nil
	b.workerMu.Unlock()
	if cancel != nil {
		cancel()
	}
	b.wg.Wait()
	b.Flush()
}

// Flush drains all buffered log entries into SQLite inside a single transaction and enforces
// per-tool bounded retention (MaxLogsRetainedTool).
func (b *asyncLogBuffer) Flush() {
	if b == nil || b.app == nil {
		return
	}
	b.mu.Lock()
	if len(b.pending) == 0 {
		b.mu.Unlock()
		return
	}
	batch := b.pending
	b.pending = nil
	b.mu.Unlock()

	logCol, err := b.app.FindCollectionByNameOrId(schema.ColFunctionLogs)
	if err != nil {
		return
	}

	latestByFn := make(map[string]bufferedLogEntry, len(batch))
	touchedTools := make(map[string]struct{})

	_ = b.app.RunInTransaction(func(txApp core.App) error {
		for _, item := range batch {
			latestByFn[item.FunctionID] = item
			if !item.PersistLog {
				continue
			}
			rec := core.NewRecord(logCol)
			rec.Set("function_id", item.FunctionID)
			rec.Set("function_name", item.FunctionName)
			rec.Set("tool_id", item.ToolID)
			rec.Set("tool_slug", item.ToolSlug)
			rec.Set("route", truncateString(item.Route, 256))
			rec.Set("method", truncateString(item.Method, 16))
			rec.Set("status", item.Status)
			rec.Set("http_status", item.HTTPStatus)
			rec.Set("duration_ms", item.DurationMs)
			rec.Set("memory_peak_kb", item.MemoryPeakKB)
			rec.Set("http_requests", item.HTTPRequests)
			rec.Set("streamed", item.Streamed)
			rec.Set("logs", truncateString(item.Logs, 16384))
			rec.Set("error", truncateString(item.Error, 2000))
			rec.Set("triggered_by", truncateString(item.TriggeredBy, 120))
			if saveErr := txApp.Save(rec); saveErr == nil {
				touchedTools[item.ToolID] = struct{}{}
			}
		}

		for fnID, item := range latestByFn {
			if fnID == "" {
				continue
			}
			_, _ = txApp.DB().NewQuery(
				fmt.Sprintf("UPDATE %s SET last_invoked_at = {:at}, last_status = {:st}, last_error = {:err}, last_duration_ms = {:dur} WHERE id = {:id}", schema.ColFunctions),
			).Bind(dbx.Params{
				"at":  item.InvokedAt,
				"st":  item.Status,
				"err": truncateString(item.Error, 1000),
				"dur": item.DurationMs,
				"id":  fnID,
			}).Execute()
		}
		return nil
	})

	// Prune per-tool logs to MaxLogsRetainedTool outside the hot write path.
	for toolID := range touchedTools {
		if toolID == "" {
			continue
		}
		_, _ = b.app.DB().NewQuery(
			fmt.Sprintf(
				"DELETE FROM %s WHERE tool_id = {:tid} AND id NOT IN (SELECT id FROM %s WHERE tool_id = {:tid} ORDER BY created DESC LIMIT %d)",
				schema.ColFunctionLogs,
				schema.ColFunctionLogs,
				MaxLogsRetainedTool,
			),
		).Bind(dbx.Params{"tid": toolID}).Execute()
	}
}

func truncateString(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes]
}
