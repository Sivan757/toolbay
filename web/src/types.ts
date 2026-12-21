export type StudioWorkspaceTab =
  | 'preview'
  | 'analytics'
  | 'feedback'
  | 'data'
  | 'api'
  | 'notifications'
  | 'jobs'
  | 'versions'
  | 'settings';

export type WorkspaceKind = 'personal' | 'team';
export type WorkspaceRole = 'owner' | 'admin' | 'developer' | 'viewer';

export interface WorkspaceDTO {
  id: string;
  slug: string;
  name: string;
  description: string;
  kind: WorkspaceKind;
  owner_user_id: string;
  is_system: boolean;
  max_tools?: number;
  max_versions?: number;
  max_blob_bytes?: number;
  my_role?: WorkspaceRole;
  member_count?: number;
  tool_count?: number;
  created: string;
  updated: string;
}

export interface WorkspaceMemberDTO {
  id: string;
  workspace_id: string;
  user_id: string;
  email: string;
  name: string;
  handle?: string;
  avatar?: string;
  role: WorkspaceRole;
  created: string;
  updated: string;
}

export type OIDCProviderType = 'oidc' | 'feishu';

export interface PublicOIDCProviderDTO {
  slug: string;
  name: string;
  provider_type: OIDCProviderType;
  icon?: string;
}

export interface AdminOIDCProviderDTO {
  id: string;
  slug: string;
  name: string;
  provider_type: OIDCProviderType;
  enabled: boolean;
  issuer_url: string;
  client_id: string;
  has_client_secret: boolean;
  client_secret_preview: string;
  scopes: string;
  auth_url?: string;
  token_url?: string;
  userinfo_url?: string;
  jwks_url?: string;
  auto_register: boolean;
  auto_link_email: boolean;
  admin_emails: string[];
  admin_roles: string[];
  icon?: string;
  display_order: number;
  source: 'db' | 'env';
  callback_url?: string;
  created: string;
  updated: string;
}

export interface AdminOIDCProviderInput {
  slug?: string;
  name?: string;
  provider_type?: OIDCProviderType;
  enabled?: boolean;
  issuer_url?: string;
  client_id?: string;
  client_secret?: string;
  scopes?: string;
  auth_url?: string;
  token_url?: string;
  userinfo_url?: string;
  jwks_url?: string;
  auto_register?: boolean;
  auto_link_email?: boolean;
  admin_emails?: string[];
  admin_roles?: string[];
  icon?: string;
  display_order?: number;
}

export interface AdminOIDCTestResult {
  ok: boolean;
  issuer?: string;
  endpoints?: Record<string, string>;
  error?: string;
}

export interface ExternalIdentityDTO {
  id: string;
  provider_slug: string;
  subject: string;
  email: string;
  name: string;
  avatar_url?: string;
  last_login_at: string;
  created: string;
}

export type ConnectionScope = 'user' | 'workspace' | 'platform';
export type ConnectionProviderType = 'feishu_webhook' | 'generic_webhook' | 'feishu_app_bot';

export interface ConnectionDTO {
  id: string;
  name: string;
  description: string;
  scope: ConnectionScope;
  workspace_id?: string;
  owner_id: string;
  owner_name: string;
  provider_type: ConnectionProviderType;
  config_preview: Record<string, unknown>;
  enabled: boolean;
  can_manage: boolean;
  last_test_status?: 'ok' | 'error' | '';
  last_test_error?: string;
  last_tested_at?: string;
  created: string;
  updated: string;
}

export interface ConnectionCreateInput {
  name: string;
  description?: string;
  scope: ConnectionScope;
  workspace_id?: string;
  provider_type: ConnectionProviderType;
  config: Record<string, unknown>;
  enabled?: boolean;
}

export interface ConnectionUpdateInput {
  name?: string;
  description?: string;
  config?: Record<string, unknown>;
  enabled?: boolean;
}

export type NotifyTriggerType = 'cron' | 'event';
export type NotifyTemplateFormat = 'text' | 'markdown' | 'card';
export type NotifyConditionKind =
  | 'always'
  | 'kv_equals'
  | 'kv_contains_today_weekday'
  | 'kv_contains_tomorrow_weekday'
  | 'row_count_gt';

export interface NotifyTableSummarySpec {
  table: string;
  where?: Record<string, string>;
  limit?: number;
}

export interface NotifyDataContext {
  kv_keys?: string[];
  table_summary?: NotifyTableSummarySpec;
}

export interface NotifyCondition {
  kind: NotifyConditionKind;
  key?: string;
  path?: string;
  expected?: unknown;
  threshold?: number;
}

export interface NotifyTemplate {
  format: NotifyTemplateFormat;
  title: string;
  body: string;
  link_url?: string;
  link_text?: string;
  mention_all?: boolean;
}

export interface NotifyRuleDTO {
  id: string;
  tool_id: string;
  tool_slug: string;
  workspace_id?: string;
  connection_id: string;
  connection_name?: string;
  provider_type?: ConnectionProviderType;
  name: string;
  description: string;
  enabled: boolean;
  trigger_type: NotifyTriggerType;
  cron_expr?: string;
  timezone?: string;
  events?: string[];
  event_filter?: Record<string, string>;
  data_context?: NotifyDataContext;
  condition?: NotifyCondition;
  template: NotifyTemplate;
  created_by: string;
  last_run_at?: string;
  next_run_at?: string;
  last_status?: 'ok' | 'error' | 'skipped' | '';
  last_error?: string;
  created: string;
  updated: string;
}

export interface NotifyRuleInput {
  name: string;
  description?: string;
  connection_id: string;
  enabled?: boolean;
  trigger_type: NotifyTriggerType;
  cron_expr?: string;
  timezone?: string;
  events?: string[];
  event_filter?: Record<string, string>;
  data_context?: NotifyDataContext | null;
  condition?: NotifyCondition | null;
  template: NotifyTemplate;
}

export interface NotifyDeliveryDTO {
  id: string;
  rule_id?: string;
  connection_id: string;
  tool_id?: string;
  tool_slug?: string;
  delivery_id: string;
  trigger_source: 'cron' | 'event' | 'manual_test' | 'connection_test';
  event_name?: string;
  status: 'success' | 'failed' | 'skipped';
  status_code: number;
  attempts: number;
  duration_ms: number;
  error?: string;
  rendered_title?: string;
  rendered_excerpt?: string;
  response_excerpt?: string;
  created: string;
}

export interface NotifyRulesListResponse {
  rules: NotifyRuleDTO[];
  deliveries: NotifyDeliveryDTO[];
}

export interface UserActor {
  id: string;
  email: string;
  name: string;
  handle?: string;
  avatar?: string;
  role: string;
  is_admin: boolean;
  workspace_id?: string;
}

export type VisitorAuthScope = 'id' | 'profile';

export interface VisitorIdentity {
  id: string;
  name: string;
  handle?: string;
  avatar?: string;
}

export interface UpdateSelfProfileInput {
  name?: string;
  handle?: string;
  avatar_url?: string;
}

export interface VisitorGrantDTO {
  slug: string;
  tool_id: string;
  tool_name: string;
  has_custom_thumbnail: boolean;
  thumbnail_tag?: string;
  scopes: VisitorAuthScope[];
  origin: string;
  last_used_at: string;
  created: string;
}

export interface SandboxOAuthInfo {
  slug: string;
  tool_id: string;
  tool_name: string;
  description: string;
  category: string;
  owner_name: string;
  has_custom_thumbnail: boolean;
  thumbnail_tag?: string;
  granted: boolean;
  granted_scopes: VisitorAuthScope[];
  user: VisitorIdentity;
}

export interface SandboxAuthorizeInput {
  slug: string;
  origin: string;
  scopes?: VisitorAuthScope[];
  remember?: boolean;
  silent?: boolean;
}

export interface SandboxAuthorizeResponse {
  code: string;
  slug: string;
  tool_name: string;
  scopes: VisitorAuthScope[];
  user: VisitorIdentity;
}

export interface PublicConfig {
  sandbox_port: number;
  sandbox_base_url: string;
  sandbox_wildcard_domain?: string;
  sandbox_wildcard_scheme?: string;
  custom_domains?: Record<string, string>;
  version: string;
  auth_mode: 'remote_pb' | 'local_pb';
  registration_enabled: boolean;
  turnstile_site_key: string;
  require_invite: boolean;
  default_max_tools: number;
  default_max_versions: number;
  oidc_providers?: PublicOIDCProviderDTO[];
  password_login_enabled?: boolean;
}

export interface QuotaSummary {
  workspace_id?: string;
  used_tools: number;
  max_tools: number;
  max_versions: number;
  max_blob_bytes?: number;
  is_unlimited: boolean;
}

export interface AuthChallenge {
  mode: 'turnstile' | 'pow';
  turnstile_site_key?: string;
  challenge?: string;
  difficulty?: number;
}

export interface AdminSettings {
  require_invite: boolean;
  default_max_tools: number;
  default_max_versions: number;
  jobs_private_host_allowlist?: string[];
  turnstile_enabled: boolean;
  turnstile_site_key: string;
}

export interface InviteRegisteredUser {
  user_id: string;
  email: string;
  name: string;
  created: string;
}

export interface InviteCodeItem {
  id: string;
  code: string;
  note: string;
  max_uses: number;
  used_count: number;
  enabled: boolean;
  expires_at: string;
  created: string;
  users: InviteRegisteredUser[];
}

export interface AdminUserProfile {
  user_id: string;
  email: string;
  name: string;
  handle?: string;
  avatar_url?: string;
  platform_role?: 'user' | 'admin';
  status?: 'active' | 'suspended';
  default_workspace_id?: string;
  invited_by_code: string;
  tool_count: number;
  max_tools: number;
  max_versions: number;
  effective_max_tools: number;
  effective_max_versions: number;
  can_invite: boolean;
  created: string;
}

export type ToolLifecycleStatus = 'active' | 'archived' | 'sunsetting' | 'offline';

export type TableACLMode = 'read_write' | 'append_only' | 'read_only';

export interface SecurityWarning {
  code: string;
  severity: 'high' | 'medium';
  message: string;
  file?: string;
}

export interface ToolItem {
  id: string;
  slug: string;
  canonical_url?: string;
  name: string;
  description: string;
  category: string;
  owner_id?: string;
  owner_name?: string;
  owner_email?: string;
  workspace_id?: string;
  workspace_slug?: string;
  workspace_name?: string;
  can_manage: boolean;
  active_version: number;
  latest_version: number;
  visibility: 'public' | 'private';
  strict_csp: boolean;
  allow_external_cdn: boolean;
  cross_origin_isolated?: boolean;
  data_readonly: boolean;
  kv_readonly?: boolean;
  table_acl?: Record<string, TableACLMode>;
  has_passcode: boolean;
  has_custom_og_image?: boolean;
  og_image_tag?: string;
  has_custom_thumbnail?: boolean;
  has_current_thumbnail?: boolean;
  thumbnail_version?: number;
  thumbnail_tag?: string;
  pinned?: boolean;
  lifecycle_status?: ToolLifecycleStatus;
  sunset_at?: string;
  sunset_notice?: string;
  redirect_url?: string;
  allow_remix?: boolean;
  allow_index?: boolean;
  proxy_allow?: string[];
  external_urls?: string[];
  external_url_count: number;
  security_warnings?: SecurityWarning[];
  security_warning_count: number;
  version_count?: number;
  table_count?: number;
  row_count?: number;
  kv_count?: number;
  views_7d?: number;
  uv_7d?: number;
  interactions_7d?: number;
  open_feedback_count?: number;
  has_api_spec?: boolean;
  api_action_count?: number;
  created: string;
  updated: string;
}

export interface VersionItem {
  id: string;
  tool_slug: string;
  version: number;
  canonical_url?: string;
  entry_file: string;
  changelog: string;
  source_type: string;
  bundle_hash: string;
  file_count: number;
  total_bytes: number;
  external_urls: string[];
  security_warnings: SecurityWarning[];
  has_thumbnail?: boolean;
  thumbnail_tag?: string;
  published_by_id?: string;
  published_by_name?: string;
  published_via?: string;
  views_total?: number;
  open_feedback_count?: number;
  is_active: boolean;
  created: string;
}

export interface VersionFileItem {
  path: string;
  size: number;
  hash: string;
  mime: string;
  editable: boolean;
}

export interface VersionFilesResponse {
  slug: string;
  version: number;
  entry_file: string;
  total_bytes: number;
  files: VersionFileItem[];
}

export interface VersionFileContentResponse {
  slug: string;
  version: number;
  path: string;
  size: number;
  hash: string;
  mime: string;
  content: string;
}

export interface FeedbackItem {
  id: string;
  tool_slug: string;
  tool_name?: string;
  version: number;
  kind: 'bug' | 'idea' | 'praise' | 'other';
  rating: number;
  content: string;
  contact: string;
  status: 'open' | 'resolved';
  created: string;
}

export interface FeedbackCounts {
  total: number;
  open: number;
  resolved: number;
}

export interface FeedbackListResponse {
  items: FeedbackItem[];
  counts: FeedbackCounts;
}

export interface AnalyticsBreakdownItem {
  event_name: string;
  dimensions: Record<string, string>;
  count: number;
}

export interface ToolAnalyticsResponse {
  slug: string;
  days: number;
  event?: string;
  group_by?: string[];
  available_prop_keys?: string[];
  totals: {
    views: number;
    uv: number;
    interactions: number;
    data_writes: number;
    custom_events: number;
  };
  daily: {
    day: string;
    views: number;
    uv: number;
    interactions: number;
  }[];
  versions: {
    version: number;
    views: number;
    uv: number;
    interactions: number;
    feedback_count: number;
    open_feedback_count: number;
  }[];
  events: {
    event_name: string;
    count: number;
  }[];
  breakdown?: AnalyticsBreakdownItem[];
}

export type ToolAnalytics = ToolAnalyticsResponse;

export interface ConsoleOverview {
  days: number;
  totals: {
    tool_count: number;
    public_count: number;
    private_count: number;
    passcode_count: number;
    views: number;
    uv: number;
    interactions: number;
    open_feedback: number;
  };
  quota?: QuotaSummary;
  tools: ToolItem[];
  recent_feedback: FeedbackItem[];
}

export interface TableSummary {
  name: string;
  row_count: number;
}

export interface KVEntry {
  id: string;
  key: string;
  value: unknown;
  updated_by: string;
  updated: string;
}

export interface DataSummary {
  tables: TableSummary[];
  kv: KVEntry[];
}

export interface RowItem {
  id: string;
  table_name: string;
  data: Record<string, unknown>;
  created_by: string;
  created: string;
  updated: string;
}

export interface APITokenItem {
  id: string;
  name: string;
  token_prefix: string;
  owner_id?: string;
  owner_name?: string;
  owner_email?: string;
  scopes: string[];
  allowed_slugs?: string[];
  workspace_id?: string;
  last_used_at: string;
  created: string;
}

export interface CASGCResult {
  scanned: number;
  deleted: number;
  reclaimed_bytes: number;
  retained_bytes: number;
}

export interface CASGCReport extends CASGCResult {
  ran_at: string;
}

export interface SystemHealthStats {
  version: string;
  database_bytes: number;
  cas_blob_count: number;
  cas_total_bytes: number;
  pending_analytics_count: number;
  tool_count: number;
  version_count: number;
  user_count: number;
  last_gc?: CASGCReport;
}

export interface BlobReleaseItem {
  package_id: string;
  version: string;
  filename: string;
  sha256: string;
  size: number;
  mime: string;
  changelog: string;
  owner_id: string;
  owner_name: string;
  released_at: string;
  url?: string;
  latest_url?: string;
}

export interface BlobPackageSummary {
  package_id: string;
  owner_id: string;
  owner_name: string;
  description: string;
  latest: string;
  latest_url?: string;
  release_count: number;
  total_bytes: number;
  updated: string;
  versions: BlobReleaseItem[];
}

export interface BlobListResponse {
  items: BlobPackageSummary[];
  total_bytes: number;
}

export interface AppActionParam {
  name: string;
  type: string;
  description?: string;
  required?: boolean;
  enum?: unknown[];
  default?: unknown;
}

export interface AppActionSpec {
  name: string;
  title?: string;
  description?: string;
  kind: string;
  table?: string;
  key?: string;
  id_param?: string;
  defaults?: Record<string, unknown>;
  fixed?: Record<string, unknown>;
  expect?: Record<string, unknown>;
  params?: AppActionParam[];
  input_schema?: Record<string, unknown>;
}

export interface AppAPISpec {
  version?: string;
  title?: string;
  description?: string;
  actions: AppActionSpec[];
}

export interface AppAPISpecResponse {
  tool: string;
  api_spec: AppAPISpec | null;
  raw: string;
}

export interface WorkspaceStorageTotals {
  cas_bytes: number;
  kv_bytes: number;
  rows_bytes: number;
  blob_bytes: number;
  thumbnail_bytes: number;
  total_bytes: number;
  tool_count: number;
  version_count: number;
  row_count: number;
  kv_count: number;
  blob_count: number;
}

export interface WorkspaceStorageQuotas {
  max_tools: number;
  max_versions: number;
  max_blob_bytes: number;
  is_unlimited: boolean;
  tools_limit_reached: boolean;
  write_pause_hint: boolean;
  readonly_app_count: number;
}

export interface WorkspaceStorageAppItem {
  slug: string;
  tool_id: string;
  name: string;
  active_version: number;
  version_count: number;
  cas_bytes: number;
  kv_bytes: number;
  rows_bytes: number;
  blob_bytes: number;
  thumbnail_bytes: number;
  total_bytes: number;
  has_current_thumbnail: boolean;
  data_readonly: boolean;
  kv_readonly: boolean;
}

export interface WorkspaceStorageTokenBinding {
  id: string;
  name: string;
  token_prefix: string;
  owner_id?: string;
  owner_name?: string;
  scopes: string[];
  allowed_slugs: string[];
  last_used_at: string;
}

export interface WorkspaceStorageNotifyBinding {
  id: string;
  name: string;
  tool_slug: string;
  trigger_type: NotifyTriggerType;
  enabled: boolean;
  last_status: 'ok' | 'error' | 'skipped' | '';
  connection_name: string;
}

export interface WorkspaceStorageBindings {
  api_tokens: WorkspaceStorageTokenBinding[];
  notify_rules: WorkspaceStorageNotifyBinding[];
}

export interface WorkspaceStorageResponse {
  workspace_id: string;
  workspace_slug: string;
  workspace_name: string;
  totals: WorkspaceStorageTotals;
  quotas: WorkspaceStorageQuotas;
  apps: WorkspaceStorageAppItem[];
  bindings: WorkspaceStorageBindings;
}

export type JobLastStatus = 'ok' | 'error' | 'timeout' | 'oom' | 'skipped' | '';
export type JobRunStatus = 'running' | 'success' | 'failed' | 'timeout' | 'oom' | 'skipped';

export interface JobCapabilities {
  enabled: boolean;
  min_interval_minutes: number;
  max_concurrent: number;
  max_memory_mb: number;
  default_timeout_seconds: number;
  max_timeout_seconds: number;
  max_per_tool: number;
  max_allowed_hosts: number;
  max_secrets_per_job: number;
  max_script_bytes: number;
  max_http_requests: number;
  manual_run_cooldown_seconds: number;
  has_private_allowlist: boolean;
  private_host_allowlist?: string[];
}

export interface JobDTO {
  id: string;
  tool_id: string;
  tool_slug: string;
  workspace_id?: string;
  name: string;
  description: string;
  enabled: boolean;
  cron_expr: string;
  timezone: string;
  script: string;
  script_sha256?: string;
  allowed_hosts: string[];
  secrets_preview: string[];
  timeout_seconds: number;
  memory_limit_mb: number;
  max_http_requests: number;
  created_by: string;
  updated_by: string;
  last_run_at?: string;
  next_run_at?: string;
  last_status?: JobLastStatus;
  last_error?: string;
  last_duration_ms: number;
  created: string;
  updated: string;
}

export interface JobRunDTO {
  id: string;
  job_id: string;
  tool_id: string;
  tool_slug: string;
  trigger_source: 'cron' | 'manual';
  dry_run: boolean;
  status: JobRunStatus;
  duration_ms: number;
  memory_peak_kb: number;
  http_requests: number;
  logs: string;
  result_json?: unknown;
  error?: string;
  triggered_by?: string;
  created: string;
}

export interface CreateJobInput {
  name: string;
  description?: string;
  enabled?: boolean;
  cron_expr: string;
  timezone?: string;
  script: string;
  allowed_hosts?: string[];
  secrets?: Record<string, string>;
  timeout_seconds?: number;
  memory_limit_mb?: number;
  max_http_requests?: number;
}

export interface UpdateJobInput {
  name?: string;
  description?: string;
  enabled?: boolean;
  cron_expr?: string;
  timezone?: string;
  script?: string;
  allowed_hosts?: string[];
  secrets?: Record<string, string>;
  delete_secrets?: string[];
  timeout_seconds?: number;
  memory_limit_mb?: number;
  max_http_requests?: number;
}
