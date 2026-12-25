package service

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/events"
	"github.com/Sivan757/toolbay/internal/urlresolver"
)

// Options configures a ToolBay Service and its five domain sub-services atomically at construction time.
type Options struct {
	DefaultMaxTools      int
	DefaultMaxVersions   int
	DefaultRequireInvite bool
	MaxBlobBytes         int64
	MaxBlobTotalBytes    int64
	AllowPrivateWebhooks bool
	OIDCSecret           string
	OIDCStudioURL        string
	OIDCSessionTTL       time.Duration
	OIDCClient           *auth.OIDCClient
	URLResolver          urlresolver.Resolver
}

// DefaultOptions returns baseline Options used when no explicit overrides are provided.
func DefaultOptions() Options {
	return Options{
		DefaultMaxTools:      5,
		DefaultMaxVersions:   3,
		DefaultRequireInvite: false,
		MaxBlobBytes:         DefaultMaxBlobBytes,
		MaxBlobTotalBytes:    DefaultMaxBlobTotalBytes,
		OIDCSessionTTL:       168 * time.Hour,
	}
}

// OptionsFromConfig builds immutable service Options from runtime Config and an optional URLResolver.
func OptionsFromConfig(cfg *config.Config, resolver urlresolver.Resolver) Options {
	opts := DefaultOptions()
	if cfg != nil {
		if cfg.MaxToolsPerUser >= 0 {
			opts.DefaultMaxTools = cfg.MaxToolsPerUser
		}
		if cfg.MaxVersionsPerTool >= 0 {
			opts.DefaultMaxVersions = cfg.MaxVersionsPerTool
		}
		opts.DefaultRequireInvite = cfg.RequireInviteCode
		if cfg.MaxBlobBytes > 0 {
			opts.MaxBlobBytes = cfg.MaxBlobBytes
		}
		if cfg.MaxBlobTotalBytes > 0 {
			opts.MaxBlobTotalBytes = cfg.MaxBlobTotalBytes
		}
		opts.AllowPrivateWebhooks = cfg.AllowPrivateWebhooks
		opts.OIDCSecret = cfg.Secret
		opts.OIDCStudioURL = cfg.StudioURL
		if cfg.SessionTTLHours > 0 {
			opts.OIDCSessionTTL = time.Duration(cfg.SessionTTLHours) * time.Hour
		}
		if !resolver.IsConfigured() {
			resolver = urlresolver.NewFromConfig(cfg, "")
		}
	}
	opts.URLResolver = resolver
	return opts
}

// CatalogService manages tool metadata, immutable versions, lifecycle transitions, and version manifest cache.
type CatalogService struct {
	app              core.App
	cas              *cas.Store
	svc              *Service
	catalogVersion   atomic.Uint64
	versionCacheMu   sync.Mutex
	versionCache     map[string]*cachedVersionEntry
	toolCacheMu      sync.Mutex
	toolCache        map[string]*cachedToolEntry
	publicToolsMu    sync.Mutex
	publicToolsCache *cachedPublicToolsEntry
}

const rowLockStripes = 64

// RuntimeDataService manages sandbox KV/table storage, declarative App API execution, versioned blobs, and visitor feedback.
type RuntimeDataService struct {
	app               core.App
	cas               *cas.Store
	svc               *Service
	rowOpLocks        [rowLockStripes]sync.Mutex
	rowCountsMu       sync.Mutex
	rowCounts         map[string]int
	blobMu            sync.Mutex
	maxBlobBytes      int64
	maxBlobTotalBytes int64
}

// WorkspaceService manages personal/team workspaces, member RBAC, and programmatic API tokens.
type WorkspaceService struct {
	app  core.App
	cas  *cas.Store
	svc  *Service
	wsMu sync.Mutex
}

// IdentityQuotaService manages OIDC/Feishu authentication flows, user profiles, invite codes, and platform quotas.
type IdentityQuotaService struct {
	app                  core.App
	cas                  *cas.Store
	svc                  *Service
	oidcMu               sync.Mutex
	oidcSecret           string
	oidcStudioURL        string
	oidcSessionTTL       time.Duration
	oidcClient           *auth.OIDCClient
	oidcTxs              map[string]oidcAuthTx
	oidcExchanges        map[string]oidcExchangeEntry
	inviteMu             sync.Mutex
	defaultMaxTools      int
	defaultMaxVersions   int
	defaultRequireInvite bool
}

// OpsWebhookService manages buffered analytics and background CAS/retention maintenance.
type OpsWebhookService struct {
	app                  core.App
	cas                  *cas.Store
	svc                  *Service
	analyticsMu          sync.Mutex
	analyticsBufMu       sync.Mutex
	analyticsBuf         *analyticsBuffer
	workerMu             sync.Mutex
	workerCancel         context.CancelFunc
	workerWG             sync.WaitGroup
	gcMu                 sync.RWMutex
	lastGC               *CASGCReport
}

// Service composes ToolBay's five orthogonal domain sub-services behind a unified facade.
type Service struct {
	app                  core.App
	cas                  *cas.Store
	eventBus             *events.Bus
	hookMu               sync.RWMutex
	eventHookUnsub       func()
	toolDeleteHook       func(toolID string)
	scriptActionExecutor ScriptActionExecutor
	urlResolver          urlresolver.Resolver

	*CatalogService
	*RuntimeDataService
	*WorkspaceService
	*IdentityQuotaService
	*OpsWebhookService
}

// New creates a ToolBay Service with DefaultOptions. Prefer NewWithOptions when Config is available.
func New(app core.App, casStore *cas.Store) *Service {
	return NewWithOptions(app, casStore, DefaultOptions())
}

// NewWithOptions constructs a ToolBay Service and its five domain sub-services atomically from Options.
func NewWithOptions(app core.App, casStore *cas.Store, opts Options) *Service {
	maxBlob := opts.MaxBlobBytes
	if maxBlob <= 0 {
		maxBlob = DefaultMaxBlobBytes
	}
	maxBlobTotal := opts.MaxBlobTotalBytes
	if maxBlobTotal <= 0 {
		maxBlobTotal = DefaultMaxBlobTotalBytes
	}
	maxTools := opts.DefaultMaxTools
	if maxTools < 0 {
		maxTools = 0
	}
	maxVers := opts.DefaultMaxVersions
	if maxVers < 0 {
		maxVers = 0
	}
	sessTTL := opts.OIDCSessionTTL
	if sessTTL <= 0 {
		sessTTL = 168 * time.Hour
	}
	oidcCli := opts.OIDCClient
	if oidcCli == nil {
		oidcCli = auth.NewOIDCClient(nil)
	}

	s := &Service{
		app:         app,
		cas:         casStore,
		eventBus:    events.NewBus(),
		urlResolver: opts.URLResolver,
	}
	s.CatalogService = &CatalogService{
		app:          app,
		cas:          casStore,
		svc:          s,
		versionCache: make(map[string]*cachedVersionEntry),
		toolCache:    make(map[string]*cachedToolEntry),
	}
	s.CatalogService.catalogVersion.Store(1)

	s.RuntimeDataService = &RuntimeDataService{
		app:               app,
		cas:               casStore,
		svc:               s,
		rowCounts:         make(map[string]int),
		maxBlobBytes:      maxBlob,
		maxBlobTotalBytes: maxBlobTotal,
	}
	s.WorkspaceService = &WorkspaceService{
		app: app,
		cas: casStore,
		svc: s,
	}
	s.IdentityQuotaService = &IdentityQuotaService{
		app:                  app,
		cas:                  casStore,
		svc:                  s,
		oidcSecret:           opts.OIDCSecret,
		oidcStudioURL:        opts.OIDCStudioURL,
		oidcSessionTTL:       sessTTL,
		oidcClient:           oidcCli,
		defaultMaxTools:      maxTools,
		defaultMaxVersions:   maxVers,
		defaultRequireInvite: opts.DefaultRequireInvite,
	}
	s.OpsWebhookService = &OpsWebhookService{
		app:                  app,
		cas:                  casStore,
		svc:                  s,
		analyticsBuf:         newAnalyticsBuffer(),
	}
	return s
}

// App exposes the underlying PocketBase app instance.
func (s *Service) App() core.App {
	return s.app
}

// CAS exposes the content-addressed store.
func (s *Service) CAS() *cas.Store {
	return s.cas
}

// EventBus returns the service's explicit domain event bus.
func (s *Service) EventBus() *events.Bus {
	if s == nil {
		return nil
	}
	return s.eventBus
}

// PublishDomainEvent publishes a normalized domain event onto EventBus.
func (s *Service) PublishDomainEvent(toolID, slug, eventName string, data map[string]any) {
	if s == nil || s.app == nil || s.eventBus == nil {
		return
	}
	if toolID == "" && slug != "" {
		if toolRec, err := s.FindToolRecord(slug); err == nil && toolRec != nil {
			toolID = toolRec.Id
			slug = toolRec.GetString("slug")
		}
	}
	if toolID == "" {
		return
	}
	s.eventBus.Publish(events.Event{
		ToolID:     toolID,
		ToolSlug:   slug,
		Name:       eventName,
		Data:       data,
		OccurredAt: time.Now().UTC(),
	})
}

// PublishDomainEventBySlug resolves the tool record for slug and publishes onto EventBus.
func (s *Service) PublishDomainEventBySlug(slug, eventName string, data map[string]any) {
	if s == nil || s.app == nil {
		return
	}
	toolRec, err := s.FindToolRecordCached(slug)
	if err != nil || toolRec == nil {
		return
	}
	s.PublishDomainEvent(toolRec.Id, toolRec.GetString("slug"), eventName, data)
}

// SetEventHook registers (or replaces) a callback subscriber on EventBus.
func (s *Service) SetEventHook(fn func(toolID, slug, event string, data map[string]any)) {
	if s == nil || s.eventBus == nil {
		return
	}
	s.hookMu.Lock()
	if s.eventHookUnsub != nil {
		s.eventHookUnsub()
		s.eventHookUnsub = nil
	}
	if fn != nil {
		s.eventHookUnsub = s.eventBus.Subscribe(func(ev events.Event) {
			fn(ev.ToolID, ev.ToolSlug, ev.Name, ev.Data)
		})
	}
	s.hookMu.Unlock()
}

// SetScriptActionExecutor registers the runtime handler for `kind: "script"` declarative App API actions.
func (s *Service) SetScriptActionExecutor(fn ScriptActionExecutor) {
	if s == nil {
		return
	}
	s.hookMu.Lock()
	s.scriptActionExecutor = fn
	s.hookMu.Unlock()
}

// ScriptActionExecutor returns the registered script action executor, if any.
func (s *Service) ScriptActionExecutor() ScriptActionExecutor {
	if s == nil {
		return nil
	}
	s.hookMu.RLock()
	fn := s.scriptActionExecutor
	s.hookMu.RUnlock()
	return fn
}

// SetToolDeleteHook registers an optional callback invoked when a tool is deleted.
func (s *Service) SetToolDeleteHook(fn func(toolID string)) {
	if s == nil {
		return
	}
	s.hookMu.Lock()
	s.toolDeleteHook = fn
	s.hookMu.Unlock()
}

func (s *Service) invokeToolDeleteHook(toolID string) {
	if s == nil {
		return
	}
	s.hookMu.RLock()
	fn := s.toolDeleteHook
	s.hookMu.RUnlock()
	if fn != nil {
		fn(toolID)
	}
}

// ConfigureURLResolver attaches an immutable canonical URL resolver.
func (s *Service) ConfigureURLResolver(r urlresolver.Resolver) {
	if s == nil {
		return
	}
	s.hookMu.Lock()
	s.urlResolver = r
	s.hookMu.Unlock()
}

func (s *Service) ensureDefaultURLResolver(cfg *config.Config) {
	if s == nil || cfg == nil {
		return
	}
	s.hookMu.Lock()
	if !s.urlResolver.IsConfigured() {
		s.urlResolver = urlresolver.NewFromConfig(cfg, "")
	}
	s.hookMu.Unlock()
}

// ResolveToolURL computes the canonical root URL for slug when a URL resolver is configured.
func (s *Service) ResolveToolURL(slug string) string {
	if s == nil {
		return ""
	}
	s.hookMu.RLock()
	r := s.urlResolver
	s.hookMu.RUnlock()
	if !r.IsConfigured() {
		return ""
	}
	return r.ToolURL(slug)
}

// ResolveVersionURL computes the canonical version-pinned URL for slug and version.
func (s *Service) ResolveVersionURL(slug string, version int) string {
	if s == nil {
		return ""
	}
	s.hookMu.RLock()
	r := s.urlResolver
	s.hookMu.RUnlock()
	if !r.IsConfigured() {
		return ""
	}
	return r.VersionURL(slug, version)
}

// ConfigureBlobLimits updates per-file and per-tool blob limits (kept for test overrides; prefer Options).
func (s *Service) ConfigureBlobLimits(maxBytes, maxTotalBytes int64) {
	if s == nil || s.RuntimeDataService == nil {
		return
	}
	if maxBytes > 0 {
		s.RuntimeDataService.maxBlobBytes = maxBytes
	}
	if maxTotalBytes > 0 {
		s.RuntimeDataService.maxBlobTotalBytes = maxTotalBytes
	}
}

// MaxBlobBytes returns the configured maximum byte size for a single blob release archive.
func (s *Service) MaxBlobBytes() int64 {
	if s != nil && s.RuntimeDataService != nil && s.RuntimeDataService.maxBlobBytes > 0 {
		return s.RuntimeDataService.maxBlobBytes
	}
	return DefaultMaxBlobBytes
}

// MaxBlobTotalBytes returns the configured maximum cumulative blob bytes per tool.
func (s *Service) MaxBlobTotalBytes() int64 {
	if s != nil && s.RuntimeDataService != nil && s.RuntimeDataService.maxBlobTotalBytes > 0 {
		return s.RuntimeDataService.maxBlobTotalBytes
	}
	return DefaultMaxBlobTotalBytes
}

// ConfigureQuotas updates fallback tool/version quotas (kept for test overrides; prefer Options).
func (s *Service) ConfigureQuotas(maxTools, maxVersions int, requireInvite bool) {
	if s == nil || s.IdentityQuotaService == nil {
		return
	}
	if maxTools < 0 {
		maxTools = 0
	}
	if maxVersions < 0 {
		maxVersions = 0
	}
	s.IdentityQuotaService.defaultMaxTools = maxTools
	s.IdentityQuotaService.defaultMaxVersions = maxVersions
	s.IdentityQuotaService.defaultRequireInvite = requireInvite
}
