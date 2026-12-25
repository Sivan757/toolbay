package jobs

import (
	"github.com/Sivan757/toolbay/internal/sandboxjs"
)

// ExecStatus categorizes a single sandboxed script run outcome.
type ExecStatus = sandboxjs.ExecStatus

const (
	StatusRunning ExecStatus = sandboxjs.StatusRunning
	StatusSuccess ExecStatus = sandboxjs.StatusSuccess
	StatusFailed  ExecStatus = sandboxjs.StatusFailed
	StatusTimeout ExecStatus = sandboxjs.StatusTimeout
	StatusOOM     ExecStatus = sandboxjs.StatusOOM
	StatusSkipped ExecStatus = sandboxjs.StatusSkipped
)

// ExecResult captures the bounded outcome, metrics, logs, and return JSON of one script execution.
type ExecResult = sandboxjs.ExecResult

// Engine caches compiled qjs.wasm machine code and executes isolated JS runs inside memory- and time-capped Wazero instances.
type Engine = sandboxjs.Engine

// NewEngine creates a reusable Wazero + QuickJS engine sharing the process-wide compilation cache.
func NewEngine() *Engine {
	return sandboxjs.NewEngine()
}
