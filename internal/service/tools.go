package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	_ "golang.org/x/image/webp"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/events"
	"github.com/Sivan757/toolbay/internal/scanner"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/token"
	"github.com/Sivan757/toolbay/internal/urlresolver"
)

const (
	TableACLReadWrite      = "read_write"
	TableACLAppendOnly     = "append_only"
	TableACLReadOnly       = "read_only"
	MaxOGImageBytes        = 2 * 1024 * 1024
	MaxThumbnailBytes      = 2 * 1024 * 1024
	ProxyAllowGitHubRepos  = "api.github.com/repos/*"
)

var (
	slugRegex    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,79}$`)
)

// ToolDTO represents tool metadata returned by ToolBay APIs.
type ToolDTO struct {
	ID                   string                    `json:"id"`
	Slug                 string                    `json:"slug"`
	CanonicalURL         string                    `json:"canonical_url,omitempty"`
	Name                 string                    `json:"name"`
	Description          string                    `json:"description"`
	Category             string                    `json:"category"`
	OwnerID              string                    `json:"owner_id,omitempty"`
	OwnerName            string                    `json:"owner_name,omitempty"`
	OwnerEmail           string                    `json:"owner_email,omitempty"`
	WorkspaceID          string                    `json:"workspace_id,omitempty"`
	WorkspaceSlug        string                    `json:"workspace_slug,omitempty"`
	WorkspaceName        string                    `json:"workspace_name,omitempty"`
	CanManage            bool                      `json:"can_manage"`
	ActiveVersion        int                       `json:"active_version"`
	LatestVersion        int                       `json:"latest_version"`
	Visibility           string                    `json:"visibility"`
	HasPasscode          bool                      `json:"has_passcode"`
	Pinned               bool                      `json:"pinned"`
	StrictCSP            bool                      `json:"strict_csp"`
	AllowExternalCDN     bool                      `json:"allow_external_cdn"`
	DataReadOnly         bool                      `json:"data_readonly"`
	KVReadOnly           bool                      `json:"kv_readonly"`
	TableACL             map[string]string         `json:"table_acl,omitempty"`
	HasCustomOGImage     bool                      `json:"has_custom_og_image"`
	OGImageTag           string                    `json:"og_image_tag,omitempty"`
	HasCustomThumbnail   bool                      `json:"has_custom_thumbnail"`
	ThumbnailTag         string                    `json:"thumbnail_tag,omitempty"`
	LifecycleStatus      string                    `json:"lifecycle_status"`
	SunsetAt             string                    `json:"sunset_at,omitempty"`
	SunsetNotice         string                    `json:"sunset_notice,omitempty"`
	RedirectURL          string                    `json:"redirect_url,omitempty"`
	AllowRemix           bool                      `json:"allow_remix"`
	AllowIndex           bool                      `json:"allow_index"`
	ProxyAllow           []string                  `json:"proxy_allow,omitempty"`
	ExternalURLs         []string                  `json:"external_urls,omitempty"`
	ExternalURLCount     int                       `json:"external_url_count"`
	SecurityWarnings     []scanner.SecurityWarning `json:"security_warnings,omitempty"`
	SecurityWarningCount int                       `json:"security_warning_count"`
	VersionCount         int                       `json:"version_count,omitempty"`
	TableCount           int                       `json:"table_count,omitempty"`
	RowCount             int                       `json:"row_count,omitempty"`
	KVCount              int                       `json:"kv_count,omitempty"`
	Views7d              int                       `json:"views_7d,omitempty"`
	UV7d                 int                       `json:"uv_7d,omitempty"`
	Interactions7d       int                       `json:"interactions_7d,omitempty"`
	OpenFeedbackCount    int                       `json:"open_feedback_count,omitempty"`
	HasAPISpec           bool                      `json:"has_api_spec"`
	APIActionCount       int                       `json:"api_action_count"`
	Created              string                    `json:"created"`
	Updated              string                    `json:"updated"`
}

// VersionDTO represents an immutable published bundle version.
type VersionDTO struct {
	ID                string                    `json:"id"`
	ToolSlug          string                    `json:"tool_slug"`
	Version           int                       `json:"version"`
	CanonicalURL      string                    `json:"canonical_url,omitempty"`
	EntryFile         string                    `json:"entry_file"`
	Changelog         string                    `json:"changelog"`
	SourceType        string                    `json:"source_type"`
	BundleHash        string                    `json:"bundle_hash"`
	FileCount         int                       `json:"file_count"`
	TotalBytes        int64                     `json:"total_bytes"`
	Manifest          map[string]cas.FileEntry  `json:"manifest,omitempty"`
	ExternalURLs      []string                  `json:"external_urls"`
	SecurityWarnings  []scanner.SecurityWarning `json:"security_warnings"`
	HasThumbnail      bool                      `json:"has_thumbnail"`
	ThumbnailTag      string                    `json:"thumbnail_tag,omitempty"`
	ViewsTotal        int                       `json:"views_total,omitempty"`
	OpenFeedbackCount int                       `json:"open_feedback_count,omitempty"`
	IsActive          bool                      `json:"is_active"`
	Created           string                    `json:"created"`
}

// PublishInput captures HTML or ZIP publish parameters.
type PublishInput struct {
	Slug               string
	Name               string
	Description        string
	Category           string
	Changelog          string
	Visibility         string
	WorkspaceID        string
	WorkspaceSlug      string
	Passcode           *string
	Pinned           *bool
	StrictCSP        *bool
	AllowExternalCDN *bool
	AllowIndex       *bool
	KVReadOnly       *bool
	TableACL         map[string]string
	ProxyAllow       []string
	OGImageBytes       []byte
	ThumbnailBytes     []byte
	APISpecRaw         string
	HasExplicitAPISpec bool
	SourceType         string
	HTMLBytes          []byte
	ZIPBytes           []byte
	Activate           bool
}

// UpdateToolInput captures partial settings updates for a tool.
type UpdateToolInput struct {
	Name             *string           `json:"name"`
	Description      *string           `json:"description"`
	Category         *string           `json:"category"`
	Visibility       *string           `json:"visibility"`
	Passcode         *string           `json:"passcode"`
	Pinned           *bool             `json:"pinned"`
	StrictCSP        *bool             `json:"strict_csp"`
	AllowExternalCDN *bool             `json:"allow_external_cdn"`
	DataReadOnly     *bool             `json:"data_readonly"`
	KVReadOnly       *bool             `json:"kv_readonly"`
	TableACL         map[string]string `json:"table_acl"`
	AllowRemix       *bool             `json:"allow_remix"`
	AllowIndex       *bool             `json:"allow_index"`
	ProxyAllow       []string          `json:"proxy_allow"`
	WorkspaceID      *string           `json:"workspace_id"`
}

// Service coordinates ToolBay tools, immutable versions, data tables, and tokens.
type Service struct {
	app                  core.App
	cas                  *cas.Store
	analyticsMu          sync.Mutex
	analyticsBufMu       sync.Mutex
	analyticsBuf         *analyticsBuffer
	workerMu             sync.Mutex
	workerCancel         context.CancelFunc
	workerWG             sync.WaitGroup
	gcMu                 sync.RWMutex
	lastGC               *CASGCReport
	defaultMaxTools      int
	defaultMaxVersions   int
	defaultRequireInvite bool
	inviteMu             sync.Mutex
	maxBlobBytes         int64
	maxBlobTotalBytes    int64
	blobMu               sync.Mutex
	rowOpMu              sync.Mutex
	allowPrivateWebhooks bool
	webhookQueue         chan webhookJob
	webhookWorkerMu      sync.Mutex
	webhookWorkerCancel  context.CancelFunc
	webhookWorkerWG      sync.WaitGroup
	catalogVersion       atomic.Uint64
	versionCacheMu       sync.Mutex
	versionCache         map[string]*cachedVersionEntry
	wsMu                 sync.Mutex
	oidcMu               sync.Mutex
	oidcSecret           string
	oidcStudioURL        string
	oidcSessionTTL       time.Duration
	oidcClient           *auth.OIDCClient
	oidcTxs              map[string]oidcAuthTx
	oidcExchanges        map[string]oidcExchangeEntry
	eventBus             *events.Bus
	hookMu               sync.RWMutex
	eventHookUnsub       func()
	toolDeleteHook       func(toolID string)
	urlResolver          urlresolver.Resolver
}

// New creates a ToolBay Service.
func New(app core.App, casStore *cas.Store) *Service {
	s := &Service{
		app:                  app,
		cas:                  casStore,
		analyticsBuf:         newAnalyticsBuffer(),
		defaultMaxTools:      5,
		defaultMaxVersions:   3,
		defaultRequireInvite: false,
		maxBlobBytes:         DefaultMaxBlobBytes,
		maxBlobTotalBytes:    DefaultMaxBlobTotalBytes,
		webhookQueue:         make(chan webhookJob, webhookQueueCapacity),
		versionCache:         make(map[string]*cachedVersionEntry),
		eventBus:             events.NewBus(),
	}
	s.catalogVersion.Store(1)
	s.eventBus.Subscribe(s.handleWebhookDomainEvent)
	return s
}

// ConfigureURLResolver attaches an immutable canonical URL resolver used to populate ToolDTO and VersionDTO URLs.
func (s *Service) ConfigureURLResolver(r urlresolver.Resolver) {
	if s == nil {
		return
	}
	s.hookMu.Lock()
	s.urlResolver = r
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

// ResolveVersionURL computes the canonical version-pinned URL for slug and version when a URL resolver is configured.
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

// ConfigureWebhooks configures outbound webhook delivery policy.
func (s *Service) ConfigureWebhooks(allowPrivate bool) {
	if s == nil {
		return
	}
	s.allowPrivateWebhooks = allowPrivate
}

// EventBus returns the service's explicit domain event bus for outbound consumers (Webhooks, Notify, audit hooks).
func (s *Service) EventBus() *events.Bus {
	if s == nil {
		return nil
	}
	return s.eventBus
}

// PublishDomainEvent publishes a normalized domain event onto EventBus without coupling callers to specific consumers.
func (s *Service) PublishDomainEvent(toolID, slug, eventName string, data map[string]any) {
	if s == nil || s.app == nil || s.eventBus == nil {
		return
	}
	if strings.TrimSpace(toolID) == "" && strings.TrimSpace(slug) != "" {
		if toolRec, err := s.FindToolRecord(slug); err == nil && toolRec != nil {
			toolID = toolRec.Id
			slug = toolRec.GetString("slug")
		}
	}
	if strings.TrimSpace(toolID) == "" {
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
	toolRec, err := s.FindToolRecord(slug)
	if err != nil || toolRec == nil {
		return
	}
	s.PublishDomainEvent(toolRec.Id, toolRec.GetString("slug"), eventName, data)
}

// SetEventHook registers (or replaces) a callback subscriber on EventBus for backward compatibility.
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

// SetToolDeleteHook registers an optional callback invoked when a tool is deleted (for cascade cleanup).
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

// ConfigureBlobLimits sets per-file and per-tool total size limits for versioned blobs.
func (s *Service) ConfigureBlobLimits(maxBytes, maxTotalBytes int64) {
	if maxBytes > 0 {
		s.maxBlobBytes = maxBytes
	}
	if maxTotalBytes > 0 {
		s.maxBlobTotalBytes = maxTotalBytes
	}
}

// MaxBlobBytes returns the configured maximum byte size for a single blob release archive.
func (s *Service) MaxBlobBytes() int64 {
	if s != nil && s.maxBlobBytes > 0 {
		return s.maxBlobBytes
	}
	return DefaultMaxBlobBytes
}

// MaxBlobTotalBytes returns the configured maximum cumulative blob bytes per tool.
func (s *Service) MaxBlobTotalBytes() int64 {
	if s != nil && s.maxBlobTotalBytes > 0 {
		return s.maxBlobTotalBytes
	}
	return DefaultMaxBlobTotalBytes
}

// ConfigureQuotas sets default tool/version quotas and invite requirement fallback values.
func (s *Service) ConfigureQuotas(maxTools, maxVersions int, requireInvite bool) {
	if maxTools < 0 {
		maxTools = 0
	}
	if maxVersions < 0 {
		maxVersions = 0
	}
	s.defaultMaxTools = maxTools
	s.defaultMaxVersions = maxVersions
	s.defaultRequireInvite = requireInvite
}

// App exposes the underlying PocketBase app instance.
func (s *Service) App() core.App {
	return s.app
}

// CAS exposes the content-addressed store.
func (s *Service) CAS() *cas.Store {
	return s.cas
}

// NormalizeSlug validates and normalizes a tool slug.
func NormalizeSlug(raw string) (string, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if !slugRegex.MatchString(slug) {
		return "", fmt.Errorf("%w: slug must be 2-80 chars of lowercase letters, digits, or hyphens (starting with letter/digit)", ErrValidation)
	}
	return slug, nil
}

// NormalizeTableACL validates and normalizes per-table access control modes.
// Entries set to read_write are omitted to keep the persisted ACL map minimal.
func NormalizeTableACL(in map[string]string) (map[string]string, error) {
	out := make(map[string]string)
	for rawKey, rawMode := range in {
		key := strings.TrimSpace(rawKey)
		if key != "*" {
			validated, err := validateName(key, "table")
			if err != nil {
				return nil, err
			}
			key = validated
		}
		mode := strings.ToLower(strings.TrimSpace(rawMode))
		switch mode {
		case TableACLReadWrite:
			continue
		case TableACLAppendOnly, TableACLReadOnly:
			out[key] = mode
		default:
			return nil, fmt.Errorf("%w: invalid table_acl mode %q for table %q (supported: read_write, append_only, read_only)", ErrValidation, rawMode, key)
		}
	}
	return out, nil
}

// ParseTableACLString parses a JSON object or comma-separated `table:mode` / `table=mode` specification.
func ParseTableACLString(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]string{}, nil
	}
	parsed := make(map[string]string)
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
			return nil, fmt.Errorf("%w: invalid table_acl JSON: %v", ErrValidation, err)
		}
		return NormalizeTableACL(parsed)
	}
	for _, part := range strings.Split(trimmed, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		sepIdx := strings.IndexAny(item, ":=")
		if sepIdx <= 0 || sepIdx >= len(item)-1 {
			return nil, fmt.Errorf("%w: invalid table_acl entry %q (expected table:mode)", ErrValidation, item)
		}
		tbl := strings.TrimSpace(item[:sepIdx])
		mode := strings.TrimSpace(item[sepIdx+1:])
		parsed[tbl] = mode
	}
	return NormalizeTableACL(parsed)
}

// ResolveTableACL returns the effective ACL mode for tableName from acl (defaulting to read_write).
func ResolveTableACL(acl map[string]string, tableName string) string {
	if len(acl) == 0 {
		return TableACLReadWrite
	}
	tbl := strings.TrimSpace(tableName)
	if mode, ok := acl[tbl]; ok && mode != "" {
		return mode
	}
	if mode, ok := acl["*"]; ok && mode != "" {
		return mode
	}
	return TableACLReadWrite
}

// ParseRecordTableACL reads and normalizes the table_acl JSON field from a tool record.
func ParseRecordTableACL(rec *core.Record) map[string]string {
	if rec == nil {
		return map[string]string{}
	}
	var raw map[string]string
	_ = rec.UnmarshalJSONField("table_acl", &raw)
	if len(raw) == 0 {
		return map[string]string{}
	}
	norm, err := NormalizeTableACL(raw)
	if err != nil {
		return map[string]string{}
	}
	return norm
}

// NormalizeProxyAllow validates and normalizes proxy_allow entries to supported built-in safe patterns.
func NormalizeProxyAllow(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, raw := range in {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" || v == "none" {
			continue
		}
		var mapped string
		switch v {
		case "github", "github:repos", ProxyAllowGitHubRepos:
			mapped = ProxyAllowGitHubRepos
		default:
			return nil, fmt.Errorf("%w: unsupported proxy_allow pattern %q: only built-in safe patterns (such as %q / \"github\") are supported", ErrValidation, raw, ProxyAllowGitHubRepos)
		}
		if _, ok := seen[mapped]; !ok {
			seen[mapped] = struct{}{}
			out = append(out, mapped)
		}
	}
	return out, nil
}

// ParseProxyAllowString parses a JSON array or comma-separated proxy_allow string.
func ParseProxyAllowString(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []string
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, fmt.Errorf("%w: invalid proxy_allow JSON: %v", ErrValidation, err)
		}
		return NormalizeProxyAllow(items)
	}
	parts := strings.Split(trimmed, ",")
	return NormalizeProxyAllow(parts)
}

// ParseRecordProxyAllow reads and normalizes the proxy_allow JSON field from a tool record.
func ParseRecordProxyAllow(rec *core.Record) []string {
	if rec == nil {
		return nil
	}
	var raw []string
	_ = rec.UnmarshalJSONField("proxy_allow", &raw)
	if len(raw) == 0 {
		return nil
	}
	norm, err := NormalizeProxyAllow(raw)
	if err != nil || len(norm) == 0 {
		return nil
	}
	return norm
}

// HasProxyAllow reports whether a tool record allows the given built-in proxy pattern.
func HasProxyAllow(rec *core.Record, pattern string) bool {
	target := strings.ToLower(strings.TrimSpace(pattern))
	for _, entry := range ParseRecordProxyAllow(rec) {
		if entry == target {
			return true
		}
	}
	return false
}

// Publish creates a new immutable version for an existing or brand-new tool.
func (s *Service) Publish(in PublishInput, actor *auth.Actor) (*ToolDTO, *VersionDTO, error) {
	slug, err := NormalizeSlug(in.Slug)
	if err != nil {
		return nil, nil, err
	}
	if actor != nil && !actor.AllowsSlug(slug) {
		return nil, nil, fmt.Errorf("%w: 当前 API Token 仅限访问指定应用，无权发布 %s", ErrForbidden, slug)
	}

	var normTableACL map[string]string
	if in.TableACL != nil {
		normTableACL, err = NormalizeTableACL(in.TableACL)
		if err != nil {
			return nil, nil, err
		}
	}

	var normProxyAllow []string
	if in.ProxyAllow != nil {
		normProxyAllow, err = NormalizeProxyAllow(in.ProxyAllow)
		if err != nil {
			return nil, nil, err
		}
	}

	var ogHash, ogMime string
	if len(in.OGImageBytes) > 0 {
		ogMime, err = validateAndDetectOGImage(in.OGImageBytes)
		if err != nil {
			return nil, nil, err
		}
		ogHash, err = s.cas.PutBytes(in.OGImageBytes)
		if err != nil {
			return nil, nil, err
		}
	}

	var thumbHash, thumbMime string
	if len(in.ThumbnailBytes) > 0 {
		thumbMime, err = validateAndDetectThumbnailImage(in.ThumbnailBytes)
		if err != nil {
			return nil, nil, err
		}
		thumbHash, err = s.cas.PutBytes(in.ThumbnailBytes)
		if err != nil {
			return nil, nil, err
		}
	}

	var ingest *cas.IngestResult
	sourceType := in.SourceType
	switch {
	case len(in.ZIPBytes) > 0:
		ingest, err = s.cas.IngestZIP(in.ZIPBytes)
		if sourceType == "" {
			sourceType = "zip"
		}
	case len(in.HTMLBytes) > 0:
		ingest, err = s.cas.IngestHTML(in.HTMLBytes)
		if sourceType == "" {
			sourceType = "html"
		}
	default:
		return nil, nil, fmt.Errorf("%w: either HTML content or ZIP archive must be provided", ErrValidation)
	}
	if err != nil {
		return nil, nil, err
	}

	resolvedAPISpecJSON, hasResolvedAPISpec, err := s.resolvePublishAPISpec(in, ingest)
	if err != nil {
		return nil, nil, err
	}

	externalURLs := scanner.ScanExternalURLs(ingest.TextBlobs)
	securityWarnings := scanner.ScanSecurityWarnings(ingest.TextBlobs)
	toolsCol, err := s.app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		return nil, nil, err
	}
	versionsCol, err := s.app.FindCollectionByNameOrId(schema.ColVersions)
	if err != nil {
		return nil, nil, err
	}

	if actor != nil {
		_, _ = s.EnsureUserProfile(actor, "")
	}

	toolRec, err := s.FindToolRecord(slug)
	isNew := false
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}
		if actor != nil && !actor.IsAdmin {
			quota, qErr := s.ResolveUserQuota(actor)
			if qErr != nil {
				return nil, nil, qErr
			}
			if !quota.IsUnlimited && quota.MaxTools > 0 && quota.UsedTools >= quota.MaxTools {
				return nil, nil, fmt.Errorf("%w: 当前最多允许创建 %d 个应用，请删除旧应用或联系管理员扩容", ErrQuotaExceeded, quota.MaxTools)
			}
		}

		targetWorkspaceID, wsErr := s.resolvePublishTargetWorkspace(in, actor)
		if wsErr != nil {
			return nil, nil, wsErr
		}

		isNew = true
		toolRec = core.NewRecord(toolsCol)
		toolRec.Set("slug", slug)
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = slug
		}
		toolRec.Set("name", name)
		toolRec.Set("description", strings.TrimSpace(in.Description))
		cat := strings.TrimSpace(in.Category)
		if cat == "" {
			cat = "效率工具"
		}
		toolRec.Set("category", cat)
		if actor != nil {
			toolRec.Set("owner_id", actor.ID)
			ownerName := strings.TrimSpace(actor.Name)
			if ownerName == "" {
				ownerName = actor.Email
			}
			toolRec.Set("owner_name", ownerName)
			toolRec.Set("owner_email", actor.Email)
		}
		if targetWorkspaceID != "" {
			toolRec.Set("workspace_id", targetWorkspaceID)
		}
		vis := in.Visibility
		if vis != "private" {
			vis = "public"
		}
		toolRec.Set("visibility", vis)
		strict := true
		if in.StrictCSP != nil {
			strict = *in.StrictCSP
		}
		if actor != nil && !actor.IsAdmin {
			strict = true
		}
		toolRec.Set("strict_csp", strict)
		allowCDN := false
		if in.AllowExternalCDN != nil {
			allowCDN = *in.AllowExternalCDN
		}
		toolRec.Set("allow_external_cdn", allowCDN)
		toolRec.Set("data_readonly", false)
		kvRO := false
		if in.KVReadOnly != nil {
			kvRO = *in.KVReadOnly
		}
		toolRec.Set("kv_readonly", kvRO)
		if normTableACL != nil {
			toolRec.Set("table_acl", normTableACL)
		}
		if normProxyAllow != nil {
			toolRec.Set("proxy_allow", normProxyAllow)
		}
		if ogHash != "" {
			toolRec.Set("og_image_hash", ogHash)
			toolRec.Set("og_image_mime", ogMime)
		}
		if hasResolvedAPISpec {
			toolRec.Set("api_spec", resolvedAPISpecJSON)
		}
		toolRec.Set("lifecycle_status", LifecycleActive)
		toolRec.Set("allow_remix", false)
		seoNoIndex := false
		if in.AllowIndex != nil {
			seoNoIndex = !*in.AllowIndex
		}
		toolRec.Set("seo_noindex", seoNoIndex)
		pinned := false
		if in.Pinned != nil && (actor == nil || actor.IsAdmin) {
			pinned = *in.Pinned
		}
		toolRec.Set("pinned", pinned)
		toolRec.Set("active_version", 0)
		toolRec.Set("latest_version", 0)
		if err := applyPasscode(toolRec, slug, in.Passcode); err != nil {
			return nil, nil, err
		}
		if err := s.app.Save(toolRec); err != nil {
			return nil, nil, err
		}
	} else {
		if actor != nil && !s.CanManageTool(actor, toolRec) {
			return nil, nil, fmt.Errorf("%w: 访问路径 %s 已被其他成员使用，请更换一个新的 slug", ErrForbidden, slug)
		}
	}

	nextVersion := toolRec.GetInt("latest_version") + 1
	if !isNew {
		if n := strings.TrimSpace(in.Name); n != "" {
			toolRec.Set("name", n)
		}
		if d := strings.TrimSpace(in.Description); d != "" {
			toolRec.Set("description", d)
		}
		if c := strings.TrimSpace(in.Category); c != "" {
			toolRec.Set("category", c)
		}
		if in.Visibility == "public" || in.Visibility == "private" {
			toolRec.Set("visibility", in.Visibility)
		}
		if in.StrictCSP != nil {
			if actor != nil && !actor.IsAdmin {
				toolRec.Set("strict_csp", true)
			} else {
				toolRec.Set("strict_csp", *in.StrictCSP)
			}
		}
		if in.AllowExternalCDN != nil {
			toolRec.Set("allow_external_cdn", *in.AllowExternalCDN)
		}
		if in.AllowIndex != nil {
			toolRec.Set("seo_noindex", !*in.AllowIndex)
		}
		if in.KVReadOnly != nil {
			toolRec.Set("kv_readonly", *in.KVReadOnly)
		}
		if normTableACL != nil {
			toolRec.Set("table_acl", normTableACL)
		}
		if normProxyAllow != nil {
			toolRec.Set("proxy_allow", normProxyAllow)
		}
		if ogHash != "" {
			toolRec.Set("og_image_hash", ogHash)
			toolRec.Set("og_image_mime", ogMime)
		}
		if hasResolvedAPISpec {
			toolRec.Set("api_spec", resolvedAPISpecJSON)
		}
		if in.Pinned != nil && (actor == nil || actor.IsAdmin) {
			toolRec.Set("pinned", *in.Pinned)
		}
		if err := applyPasscode(toolRec, slug, in.Passcode); err != nil {
			return nil, nil, err
		}
	}

	verRec := core.NewRecord(versionsCol)
	verRec.Set("tool", toolRec.Id)
	verRec.Set("tool_slug", slug)
	verRec.Set("version", nextVersion)
	verRec.Set("entry_file", ingest.EntryFile)
	changelog := strings.TrimSpace(in.Changelog)
	if changelog == "" {
		changelog = fmt.Sprintf("发布版本 v%d", nextVersion)
	}
	verRec.Set("changelog", changelog)
	verRec.Set("source_type", sourceType)
	verRec.Set("bundle_hash", ingest.BundleHash)
	verRec.Set("file_count", ingest.FileCount)
	verRec.Set("total_bytes", ingest.TotalBytes)
	verRec.Set("manifest", ingest.Manifest)
	verRec.Set("external_urls", externalURLs)
	verRec.Set("security_warnings", securityWarnings)
	if thumbHash != "" {
		verRec.Set("thumbnail_hash", thumbHash)
		verRec.Set("thumbnail_mime", thumbMime)
	}
	if err := s.app.Save(verRec); err != nil {
		return nil, nil, err
	}

	toolRec.Set("latest_version", nextVersion)
	if in.Activate || toolRec.GetInt("active_version") == 0 {
		toolRec.Set("active_version", nextVersion)
		if thumbHash != "" {
			toolRec.Set("thumbnail_hash", thumbHash)
			toolRec.Set("thumbnail_mime", thumbMime)
		}
	}
	if err := s.app.Save(toolRec); err != nil {
		return nil, nil, err
	}

	if actor != nil && !actor.IsAdmin {
		if quota, qErr := s.ResolveUserQuota(actor); qErr == nil && quota.MaxVersions > 0 {
			_ = s.PruneOldVersions(slug, toolRec.GetInt("active_version"), quota.MaxVersions)
		}
	}
	s.BumpCatalogVersion()
	s.PublishDomainEvent(toolRec.Id, slug, "tool.published", map[string]any{
		"slug":    slug,
		"version": nextVersion,
		"name":    toolRec.GetString("name"),
	})

	canManage := actor == nil || s.CanManageTool(actor, toolRec)
	toolDTO := s.recordToToolDTO(toolRec, canManage, actor != nil && actor.IsAdmin)
	verDTO := s.versionRecordToDTO(verRec, toolRec.GetInt("active_version"), true)
	return &toolDTO, &verDTO, nil
}

func (s *Service) resolvePublishTargetWorkspace(in PublishInput, actor *auth.Actor) (string, error) {
	explicitRef := strings.TrimSpace(in.WorkspaceID)
	if explicitRef == "" {
		explicitRef = strings.TrimSpace(in.WorkspaceSlug)
	}
	if explicitRef != "" {
		ws, err := s.FindWorkspaceRecord(explicitRef)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return "", fmt.Errorf("%w: 目标工作空间 %q 不存在", ErrValidation, explicitRef)
			}
			return "", err
		}
		if actor != nil && !s.CanPublishInWorkspace(actor, ws.Id) {
			return "", fmt.Errorf("%w: 您在目标工作空间没有发布微应用的权限", ErrForbidden)
		}
		return ws.Id, nil
	}

	if actor == nil {
		if ws, err := s.EnsureOfficialWorkspace(); err == nil && ws != nil {
			return ws.Id, nil
		}
		return "", nil
	}
	if strings.TrimSpace(actor.WorkspaceID) != "" {
		if !s.CanPublishInWorkspace(actor, actor.WorkspaceID) {
			return "", fmt.Errorf("%w: 当前 API Token 无权在该工作空间发布微应用", ErrForbidden)
		}
		return strings.TrimSpace(actor.WorkspaceID), nil
	}
	return s.ResolveActorDefaultWorkspaceID(actor), nil
}

// ActivateVersion switches the active version pointer (for promotion or rollback).
func (s *Service) ActivateVersion(slug string, version int, actor *auth.Actor) (*ToolDTO, error) {
	if _, err := s.RequireManage(slug, actor); err != nil {
		return nil, err
	}
	toolRec, verRec, err := s.GetVersion(slug, version)
	if err != nil {
		return nil, err
	}
	toolRec.Set("active_version", verRec.GetInt("version"))
	if verThumb := strings.TrimSpace(verRec.GetString("thumbnail_hash")); verThumb != "" {
		toolRec.Set("thumbnail_hash", verThumb)
		toolRec.Set("thumbnail_mime", strings.TrimSpace(verRec.GetString("thumbnail_mime")))
	}
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

// UpdateTool updates metadata and security toggles for a tool.
func (s *Service) UpdateTool(slug string, in UpdateToolInput, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		toolRec.Set("name", strings.TrimSpace(*in.Name))
	}
	if in.Description != nil {
		toolRec.Set("description", strings.TrimSpace(*in.Description))
	}
	if in.Category != nil && strings.TrimSpace(*in.Category) != "" {
		toolRec.Set("category", strings.TrimSpace(*in.Category))
	}
	if in.Visibility != nil && (*in.Visibility == "public" || *in.Visibility == "private") {
		toolRec.Set("visibility", *in.Visibility)
	}
	if in.StrictCSP != nil {
		if !*in.StrictCSP && (actor == nil || !actor.IsAdmin) {
			return nil, fmt.Errorf("%w: 只有管理员可以关闭严格 CSP 防护", ErrForbidden)
		}
		toolRec.Set("strict_csp", *in.StrictCSP)
	}
	if in.AllowExternalCDN != nil {
		toolRec.Set("allow_external_cdn", *in.AllowExternalCDN)
	}
	if in.DataReadOnly != nil {
		toolRec.Set("data_readonly", *in.DataReadOnly)
	}
	if in.KVReadOnly != nil {
		toolRec.Set("kv_readonly", *in.KVReadOnly)
	}
	if in.TableACL != nil {
		normACL, aclErr := NormalizeTableACL(in.TableACL)
		if aclErr != nil {
			return nil, aclErr
		}
		toolRec.Set("table_acl", normACL)
	}
	if in.AllowRemix != nil {
		toolRec.Set("allow_remix", *in.AllowRemix)
	}
	if in.AllowIndex != nil {
		toolRec.Set("seo_noindex", !*in.AllowIndex)
	}
	if in.ProxyAllow != nil {
		normProxyAllow, pErr := NormalizeProxyAllow(in.ProxyAllow)
		if pErr != nil {
			return nil, pErr
		}
		toolRec.Set("proxy_allow", normProxyAllow)
	}
	if in.Pinned != nil {
		if actor == nil || !actor.IsAdmin {
			return nil, fmt.Errorf("%w: 只有管理员可以置顶应用", ErrForbidden)
		}
		toolRec.Set("pinned", *in.Pinned)
	}
	if in.WorkspaceID != nil {
		targetRef := strings.TrimSpace(*in.WorkspaceID)
		if targetRef == "" {
			return nil, fmt.Errorf("%w: workspace_id 不能为空", ErrValidation)
		}
		targetWS, wsErr := s.FindWorkspaceRecord(targetRef)
		if wsErr != nil {
			if errors.Is(wsErr, sql.ErrNoRows) {
				return nil, fmt.Errorf("%w: 目标工作空间不存在", ErrValidation)
			}
			return nil, wsErr
		}
		curWSID := strings.TrimSpace(toolRec.GetString("workspace_id"))
		if targetWS.Id != curWSID {
			if err := s.requireToolWorkspaceTransfer(actor, toolRec, targetWS.Id); err != nil {
				return nil, err
			}
			toolRec.Set("workspace_id", targetWS.Id)
		}
	}
	if err := applyPasscode(toolRec, toolRec.GetString("slug"), in.Passcode); err != nil {
		return nil, err
	}
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

func (s *Service) requireToolWorkspaceTransfer(actor *auth.Actor, toolRec *core.Record, targetWSID string) error {
	if actor == nil {
		return ErrForbidden
	}
	if !actor.AllowsWorkspace(targetWSID) {
		return fmt.Errorf("%w: 当前令牌无权访问目标工作空间", ErrForbidden)
	}
	if actor.IsAdmin {
		return nil
	}
	curWSID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	isCreator := toolRec.GetString("owner_id") != "" && toolRec.GetString("owner_id") == actor.ID

	curRole := ""
	if curWSID != "" {
		curRole, _ = s.WorkspaceRole(actor, curWSID)
	}
	switch curRole {
	case WorkspaceRoleOwner, WorkspaceRoleAdmin:
		if s.CanManageWorkspace(actor, targetWSID) || (isCreator && s.CanPublishInWorkspace(actor, targetWSID)) {
			return nil
		}
		return fmt.Errorf("%w: 跨空间迁移应用需要具备目标工作空间的管理权", ErrForbidden)
	case WorkspaceRoleDeveloper:
		if isCreator && s.CanPublishInWorkspace(actor, targetWSID) {
			return nil
		}
		return fmt.Errorf("%w: 开发者仅可将本人创建的应用迁移至具备发布权的目标空间", ErrForbidden)
	default:
		if curWSID == "" && isCreator && s.CanPublishInWorkspace(actor, targetWSID) {
			return nil
		}
		return fmt.Errorf("%w: 无权跨空间迁移此应用", ErrForbidden)
	}
}

// SetTableACL updates a single table's (or `*` wildcard's) access control mode on a tool.
func (s *Service) SetTableACL(slug, table, mode string, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	tbl := strings.TrimSpace(table)
	if tbl != "*" {
		validated, vErr := validateName(tbl, "table")
		if vErr != nil {
			return nil, vErr
		}
		tbl = validated
	}
	acl := ParseRecordTableACL(toolRec)
	acl[tbl] = mode
	normACL, err := NormalizeTableACL(acl)
	if err != nil {
		return nil, err
	}
	toolRec.Set("table_acl", normACL)
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

func validateAndDetectOGImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: 封面图片不能为空", ErrValidation)
	}
	if len(data) > MaxOGImageBytes {
		return "", fmt.Errorf("%w: 封面图片大小不能超过 %d 字节（2MB）", ErrValidation, MaxOGImageBytes)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: 无法解析封面图片，仅支持有效的 PNG 或 JPEG 图片", ErrValidation)
	}
	var mimeType string
	switch format {
	case "png":
		mimeType = "image/png"
	case "jpeg":
		mimeType = "image/jpeg"
	default:
		return "", fmt.Errorf("%w: 不支持的图片格式 %q，仅支持 PNG 或 JPEG", ErrValidation, format)
	}
	if cfg.Width < 1 || cfg.Width > 4096 || cfg.Height < 1 || cfg.Height > 4096 {
		return "", fmt.Errorf("%w: 封面图片宽高需在 1 到 4096 像素之间", ErrValidation)
	}
	return mimeType, nil
}

// SetToolOGImage validates, stores in CAS, and attaches a custom OG cover image to a tool.
func (s *Service) SetToolOGImage(slug string, data []byte, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	mimeType, err := validateAndDetectOGImage(data)
	if err != nil {
		return nil, err
	}
	h, err := s.cas.PutBytes(data)
	if err != nil {
		return nil, err
	}
	toolRec.Set("og_image_hash", h)
	toolRec.Set("og_image_mime", mimeType)
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

// ClearToolOGImage removes the custom OG cover image from a tool so it falls back to the generated card.
func (s *Service) ClearToolOGImage(slug string, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	toolRec.Set("og_image_hash", "")
	toolRec.Set("og_image_mime", "")
	if err := s.app.Save(toolRec); err != nil {
		return nil, err
	}
	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

func validateAndDetectThumbnailImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: 卡片缩略图不能为空", ErrValidation)
	}
	if len(data) > MaxThumbnailBytes {
		return "", fmt.Errorf("%w: 卡片缩略图大小不能超过 %d 字节（2MB）", ErrValidation, MaxThumbnailBytes)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: 无法解析卡片缩略图，仅支持有效的 PNG、JPEG 或 WebP 图片", ErrValidation)
	}
	var mimeType string
	switch format {
	case "png":
		mimeType = "image/png"
	case "jpeg":
		mimeType = "image/jpeg"
	case "webp":
		mimeType = "image/webp"
	default:
		return "", fmt.Errorf("%w: 不支持的缩略图格式 %q，仅支持 PNG、JPEG 或 WebP", ErrValidation, format)
	}
	if cfg.Width < 1 || cfg.Width > 4096 || cfg.Height < 1 || cfg.Height > 4096 {
		return "", fmt.Errorf("%w: 卡片缩略图宽高需在 1 到 4096 像素之间", ErrValidation)
	}
	return mimeType, nil
}

// SetToolThumbnail validates, stores in CAS, and attaches a card thumbnail to a tool (and target/active version).
func (s *Service) SetToolThumbnail(slug string, version int, data []byte, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	mimeType, err := validateAndDetectThumbnailImage(data)
	if err != nil {
		return nil, err
	}
	h, err := s.cas.PutBytes(data)
	if err != nil {
		return nil, err
	}
	return s.applyToolThumbnail(toolRec, version, h, mimeType, actor)
}

// ClearToolThumbnail clears the cached card thumbnail for a tool (and target/active version).
func (s *Service) ClearToolThumbnail(slug string, version int, actor *auth.Actor) (*ToolDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	return s.applyToolThumbnail(toolRec, version, "", "", actor)
}

func (s *Service) applyToolThumbnail(toolRec *core.Record, version int, hash, mimeType string, actor *auth.Actor) (*ToolDTO, error) {
	slug := toolRec.GetString("slug")
	activeVer := toolRec.GetInt("active_version")

	if version > 0 {
		_, verRec, err := s.GetVersion(slug, version)
		if err != nil {
			return nil, err
		}
		verRec.Set("thumbnail_hash", hash)
		verRec.Set("thumbnail_mime", mimeType)
		if err := s.app.Save(verRec); err != nil {
			return nil, err
		}
		if version == activeVer {
			toolRec.Set("thumbnail_hash", hash)
			toolRec.Set("thumbnail_mime", mimeType)
			if err := s.app.Save(toolRec); err != nil {
				return nil, err
			}
		}
	} else {
		toolRec.Set("thumbnail_hash", hash)
		toolRec.Set("thumbnail_mime", mimeType)
		if err := s.app.Save(toolRec); err != nil {
			return nil, err
		}
		if activeVer > 0 {
			if _, verRec, err := s.GetVersion(slug, activeVer); err == nil && verRec != nil {
				verRec.Set("thumbnail_hash", hash)
				verRec.Set("thumbnail_mime", mimeType)
				_ = s.app.Save(verRec)
			}
		}
	}

	s.BumpCatalogVersion()
	dto := s.recordToToolDTO(toolRec, true, actor != nil && actor.IsAdmin)
	return &dto, nil
}

// ResolveToolThumbnail resolves the preferred CAS blob hash and MIME type for a tool card thumbnail.
// Priority: custom/version thumbnail first, then custom OG image fallback.
func (s *Service) ResolveToolThumbnail(toolRec *core.Record) (string, string, bool) {
	if toolRec == nil {
		return "", "", false
	}
	if thumbHash := strings.TrimSpace(toolRec.GetString("thumbnail_hash")); thumbHash != "" {
		mimeType := strings.TrimSpace(toolRec.GetString("thumbnail_mime"))
		if mimeType == "" {
			mimeType = "image/png"
		}
		return thumbHash, mimeType, true
	}
	if ogHash := strings.TrimSpace(toolRec.GetString("og_image_hash")); ogHash != "" {
		mimeType := strings.TrimSpace(toolRec.GetString("og_image_mime"))
		if mimeType == "" {
			mimeType = "image/png"
		}
		return ogHash, mimeType, true
	}
	return "", "", false
}

func applyPasscode(toolRec *core.Record, slug string, passcodePtr *string) error {
	if passcodePtr == nil {
		return nil
	}
	p := strings.TrimSpace(*passcodePtr)
	if p == "" {
		toolRec.Set("access_code_hash", "")
		return nil
	}
	n := utf8.RuneCountInString(p)
	if n < 4 || n > 32 {
		return fmt.Errorf("%w: 访问密码长度需在 4 到 32 个字符之间", ErrValidation)
	}
	toolRec.Set("access_code_hash", token.HashPasscode(slug, p))
	return nil
}

// DeleteTool deletes a tool, its versions (via cascade), KV/table data, analytics, and feedback.
func (s *Service) DeleteTool(slug string, actor *auth.Actor) error {
	return s.DeleteToolWithOptions(slug, actor, false)
}

func (s *Service) deleteRecordsByToolSlug(collectionName, normSlug string) {
	if rows, err := s.app.FindRecordsByFilter(collectionName, "tool_slug = {:slug}", "", 10000, 0, dbx.Params{"slug": normSlug}); err == nil {
		for _, r := range rows {
			_ = s.app.Delete(r)
		}
	}
	if collectionName == schema.ColAnalyticsDaily {
		if rows, err := s.app.FindRecordsByFilter(schema.ColAnalyticsProps, "tool_slug = {:slug}", "", 10000, 0, dbx.Params{"slug": normSlug}); err == nil {
			for _, r := range rows {
				_ = s.app.Delete(r)
			}
		}
	}
	if collectionName == schema.ColFeedback {
		for _, blobCol := range []string{schema.ColBlobReleases, schema.ColBlobPackages} {
			if rows, err := s.app.FindRecordsByFilter(blobCol, "tool_slug = {:slug}", "", 10000, 0, dbx.Params{"slug": normSlug}); err == nil {
				for _, r := range rows {
					_ = s.app.Delete(r)
				}
			}
		}
	}
}

// TouchTokenLastUsed updates last_used_at timestamp on an API token record.
func (s *Service) TouchTokenLastUsed(rec *core.Record) {
	rec.Set("last_used_at", time.Now().UTC().Format(time.RFC3339))
	_ = s.app.Save(rec)
}
