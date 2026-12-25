package jobs

import (
	"net/http"
	"time"

	"github.com/Sivan757/toolbay/internal/sandboxjs"
)

const (
	MaxAllowedHosts       = sandboxjs.MaxAllowedHosts
	MaxSecretsPerJob      = 10
	MaxScriptBytes        = sandboxjs.MaxScriptBytes
	MaxRunsPerJob         = 50
	MaxHostPayloadBytes   = 256 * 1024
	MaxRespBytesPerCall   = sandboxjs.MaxRespBytesPerCall
	MaxTotalRespBytes     = sandboxjs.MaxTotalRespBytes
	MaxRequestTimeout     = sandboxjs.MaxRequestTimeout
	DefaultRequestTimeout = sandboxjs.DefaultRequestTimeout
	MaxRedirects          = sandboxjs.MaxRedirects
	MaxSleepPerCall       = sandboxjs.MaxSleepPerCall
	MaxSleepTotal         = sandboxjs.MaxSleepTotal
	MaxTableQueryLimit    = sandboxjs.MaxTableQueryLimit
	MaxLogBytes           = sandboxjs.MaxLogBytes
	MaxResultBytes        = 8 * 1024
	DefaultMaxHTTPReqs    = sandboxjs.DefaultMaxHTTPReqs
	HardMaxHTTPReqs       = sandboxjs.HardMaxHTTPReqs
	ManualRunCooldown     = 30 * time.Second
)

// DataAccessor defines the tool-scoped KV and Table operations exposed to sandboxed jobs.
type DataAccessor = sandboxjs.DataAccessor

// HostBridge executes whitelisted ctx.* host calls on behalf of a single sandboxed QuickJS instance.
type HostBridge = sandboxjs.HostBridge

// JobExecMeta carries immutable metadata for a single sandbox execution.
type JobExecMeta struct {
	JobID                string
	JobName              string
	ToolSlug             string
	TriggerSource        string // "cron" | "manual"
	ScheduledAt          time.Time
	Timezone             *time.Location
	DryRun               bool
	AllowedHosts         []string
	PrivateHostAllowlist map[string]struct{}
	Secrets              map[string]string
	MaxHTTPRequests      int
	HTTPTransport        http.RoundTripper // optional test override; nil uses SSRF-guarded transport
}

// NewHostBridge initializes a fresh isolated bridge with its own ephemeral in-memory CookieJar.
func NewHostBridge(meta JobExecMeta, data DataAccessor) *HostBridge {
	return sandboxjs.NewHostBridge(sandboxjs.ExecMeta{
		RunID:                meta.JobID,
		RunName:              meta.JobName,
		ScriptName:           "job.js",
		ToolSlug:             meta.ToolSlug,
		ActorLabel:           "job:" + meta.ToolSlug,
		TriggerSource:        meta.TriggerSource,
		ScheduledAt:          meta.ScheduledAt,
		Timezone:             meta.Timezone,
		DryRun:               meta.DryRun,
		AllowedHosts:         meta.AllowedHosts,
		PrivateHostAllowlist: meta.PrivateHostAllowlist,
		Secrets:              meta.Secrets,
		MaxHTTPRequests:      meta.MaxHTTPRequests,
		MaxResultBytes:       MaxResultBytes,
		MaxSleepPerCall:      MaxSleepPerCall,
		MaxSleepTotal:        MaxSleepTotal,
		HTTPTransport:        meta.HTTPTransport,
	}, data)
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	return sandboxjs.TruncateUTF8Bytes(s, maxBytes)
}
