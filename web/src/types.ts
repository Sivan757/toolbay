export interface UserActor {
  id: string;
  email: string;
  name: string;
  handle?: string;
  role: string;
  is_admin: boolean;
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
}

export interface QuotaSummary {
  used_tools: number;
  max_tools: number;
  max_versions: number;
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
  name: string;
  description: string;
  category: string;
  owner_id?: string;
  owner_name?: string;
  owner_email?: string;
  can_manage: boolean;
  active_version: number;
  latest_version: number;
  visibility: 'public' | 'private';
  strict_csp: boolean;
  allow_external_cdn: boolean;
  data_readonly: boolean;
  kv_readonly?: boolean;
  table_acl?: Record<string, TableACLMode>;
  has_passcode: boolean;
  has_custom_og_image?: boolean;
  og_image_tag?: string;
  has_custom_thumbnail?: boolean;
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
  views_total?: number;
  open_feedback_count?: number;
  is_active: boolean;
  created: string;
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
  scopes: string[];
  allowed_slugs?: string[];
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

export interface WebhookItem {
  id: string;
  tool_id: string;
  url: string;
  events: string[];
  enabled: boolean;
  description?: string;
  secret_preview?: string;
  last_status?: number;
  last_error?: string;
  last_delivered_at?: string;
  created: string;
  updated: string;
}

export interface WebhookCreateResponse {
  webhook: WebhookItem;
  secret: string;
}

export interface WebhookDeliveryItem {
  id: string;
  webhook_id: string;
  event: string;
  delivery_id: string;
  url: string;
  status_code: number;
  duration_ms: number;
  success: boolean;
  error?: string;
  request_excerpt?: string;
  response_excerpt?: string;
  created: string;
}

export interface WebhooksListResponse {
  webhooks: WebhookItem[];
  deliveries: WebhookDeliveryItem[];
}
