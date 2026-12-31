import type {
  AdminOIDCProviderDTO,
  AdminOIDCProviderInput,
  AdminOIDCTestResult,
  AdminRuntimeStatsResponse,
  AdminSettings,
  AdminUserProfile,
  APITokenItem,
  AppAPISpec,
  AppAPISpecResponse,
  AuthChallenge,
  BlobListResponse,
  CASGCResult,
  ConnectionCreateInput,
  ConnectionDTO,
  ConnectionScope,
  ConnectionUpdateInput,
  ConsoleOverview,
  CreateFunctionInput,
  CreateWorkflowInput,
  DataSummary,
  ExternalIdentityDTO,
  FeedbackItem,
  FeedbackListResponse,
  FunctionCapabilitiesDTO,
  FunctionDTO,
  FunctionLogDTO,
  FunctionTestInput,
  FunctionTestResultDTO,
  InviteCodeItem,
  NotifyDeliveryDTO,
  NotifyRuleDTO,
  NotifyRuleInput,
  NotifyRulesListResponse,
  PublicConfig,
  PublicOIDCProviderDTO,
  QuotaSummary,
  RowItem,
  SandboxAuthorizeInput,
  SandboxAuthorizeResponse,
  SandboxOAuthInfo,
  SystemHealthStats,
  TableACLMode,
  ToolAnalyticsResponse,
  ToolItem,
  ToolLifecycleStatus,
  UpdateFunctionInput,
  UpdateSelfProfileInput,
  UpdateWorkflowInput,
  UpdateWorkspacePrivateHostsResponse,
  UserActor,
  VisitorGrantDTO,
  VersionItem,
  VersionFileContentResponse,
  VersionFilesResponse,
  WorkflowCapabilitiesDTO,
  WorkflowDTO,
  WorkflowRunDTO,
  WorkflowSignalInput,
  WorkflowSignalResult,
  WorkflowStepDTO,
  WorkspaceDTO,
  WorkspaceMemberDTO,
  WorkspacePrivateHostsResponse,
  WorkspaceRole,
  WorkspaceStorageResponse,
  JobCapabilities,
  JobDTO,
  JobRunDTO,
  CreateJobInput,
  UpdateJobInput,
} from './types';

export class ApiError extends Error {
  status: number;
  code?: string;
  requiresSunset?: boolean;
  body?: unknown;

  constructor(
    message: string,
    status: number,
    code?: string,
    requiresSunset?: boolean,
    body?: unknown
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.requiresSunset = requiresSunset;
    this.body = body;
  }
}

const TOKEN_STORAGE_KEY = 'toolbay_auth_jwt';
const LEGACY_TOKEN_KEY = 'toolbay_superuser_jwt';

export function getStoredJWT(): string {
  return (
    localStorage.getItem(TOKEN_STORAGE_KEY) ||
    localStorage.getItem(LEGACY_TOKEN_KEY) ||
    ''
  );
}

export function setStoredJWT(token: string) {
  if (token) {
    localStorage.setItem(TOKEN_STORAGE_KEY, token);
    localStorage.removeItem(LEGACY_TOKEN_KEY);
  } else {
    localStorage.removeItem(TOKEN_STORAGE_KEY);
    localStorage.removeItem(LEGACY_TOKEN_KEY);
  }
}

async function req<T>(path: string, init: RequestInit = {}): Promise<T> {
  const jwt = getStoredJWT();
  const headers = new Headers(init.headers || {});
  if (jwt && !headers.has('Authorization')) {
    headers.set('Authorization', `Bearer ${jwt}`);
  }
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  const res = await fetch(path, { ...init, headers });
  if (!res.ok) {
    let msg = res.statusText;
    let err: Record<string, unknown> | undefined;
    try {
      err = (await res.json()) as Record<string, unknown>;
      msg =
        (typeof err?.message === 'string' && err.message) ||
        (typeof err?.error === 'string' && err.error) ||
        msg;
    } catch {
      // ignore parse failure
    }
    throw new ApiError(
      msg,
      res.status,
      typeof err?.code === 'string' ? err.code : undefined,
      Boolean(err?.requires_sunset),
      err
    );
  }
  const text = await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

function extractFilenameFromDisposition(header: string | null, fallback: string): string {
  if (!header) return fallback;
  const utf8Match = header.match(/filename\*\s*=\s*UTF-8''([^;\r\n]+)/i);
  if (utf8Match?.[1]) {
    try {
      const decoded = decodeURIComponent(utf8Match[1].trim().replace(/^["']|["']$/g, ''));
      const clean = decoded.split(/[\\/]/).pop();
      if (clean) return clean;
    } catch {
      // ignore decode failure
    }
  }
  const plainMatch = header.match(/filename\s*=\s*"([^"]+)"|filename\s*=\s*([^;\r\n]+)/i);
  const raw = (plainMatch?.[1] || plainMatch?.[2] || '').trim().replace(/^["']|["']$/g, '');
  const clean = raw.split(/[\\/]/).pop();
  return clean || fallback;
}

export function buildToolThumbnailURL(slug: string, tag = ''): string {
  const base = `/api/toolbay/public/tools/${encodeURIComponent(slug)}/thumbnail`;
  return tag ? `${base}?h=${encodeURIComponent(tag)}` : base;
}

const MAX_PRIVATE_THUMB_CACHE = 64;
const privateThumbCache = new Map<string, string>();

export async function getPrivateThumbnailObjectURL(slug: string, tag = ''): Promise<string> {
  const jwt = getStoredJWT();
  const key = `${slug}:${tag}:${jwt.slice(-12)}`;
  const cached = privateThumbCache.get(key);
  if (cached) {
    // Refresh insertion order for LRU eviction.
    privateThumbCache.delete(key);
    privateThumbCache.set(key, cached);
    return cached;
  }
  const blob = await api.fetchPrivateToolThumbnail(slug, tag);
  const url = URL.createObjectURL(blob);
  if (privateThumbCache.size >= MAX_PRIVATE_THUMB_CACHE) {
    const oldestKey = privateThumbCache.keys().next().value;
    if (oldestKey !== undefined) {
      const oldURL = privateThumbCache.get(oldestKey);
      privateThumbCache.delete(oldestKey);
      if (oldURL) URL.revokeObjectURL(oldURL);
    }
  }
  privateThumbCache.set(key, url);
  return url;
}

export const api = {
  getPublicConfig: () => req<PublicConfig>('/api/toolbay/public/config'),
  listPublicTools: () => req<{ items: ToolItem[] }>('/api/toolbay/public/tools'),

  login: async (identity: string, password: string) => {
    const data = await req<{ token: string; user: UserActor }>('/api/toolbay/auth/login', {
      method: 'POST',
      body: JSON.stringify({ identity, password }),
    });
    setStoredJWT(data.token);
    return data;
  },

  getAuthChallenge: (mode?: 'pow') =>
    req<AuthChallenge>(
      mode === 'pow' ? '/api/toolbay/auth/challenge?mode=pow' : '/api/toolbay/auth/challenge'
    ),

  register: async (payload: {
    email: string;
    password: string;
    password_confirm: string;
    name?: string;
    handle?: string;
    invite_code?: string;
    turnstile_token?: string;
    pow_challenge?: string;
    pow_nonce?: string;
    website?: string;
    accepted_terms: boolean;
  }) => {
    const data = await req<{ token: string; user: UserActor }>('/api/toolbay/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
    setStoredJWT(data.token);
    return data;
  },

  checkMe: () =>
    req<{
      authenticated: boolean;
      user: UserActor;
      auth_mode: string;
      auth_pb_host?: string;
      quota?: QuotaSummary;
      workspaces?: WorkspaceDTO[];
      default_workspace_id?: string;
    }>('/api/toolbay/me'),

  updateMe: (patch: UpdateSelfProfileInput) =>
    req<{ user: UserActor }>('/api/toolbay/me', {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  listVisitorGrants: () => req<{ items: VisitorGrantDTO[] }>('/api/toolbay/auth/grants'),

  revokeVisitorGrant: (slugOrToolId: string) =>
    req<{ revoked: boolean }>(`/api/toolbay/auth/grants/${encodeURIComponent(slugOrToolId)}`, {
      method: 'DELETE',
    }),

  listPublicOIDCProviders: () =>
    req<{ items: PublicOIDCProviderDTO[] }>('/api/toolbay/auth/oidc/providers'),

  buildOIDCStartURL: (slug: string, returnTo?: string) => {
    const base = `/api/toolbay/auth/oidc/${encodeURIComponent(slug)}/start`;
    if (returnTo && returnTo.startsWith('/') && !returnTo.startsWith('//')) {
      return `${base}?return_to=${encodeURIComponent(returnTo)}`;
    }
    return base;
  },

  exchangeOIDCCode: async (code: string) => {
    const data = await req<{ token: string; user: UserActor; return_to?: string }>(
      '/api/toolbay/auth/oidc/exchange',
      {
        method: 'POST',
        body: JSON.stringify({ code }),
      }
    );
    setStoredJWT(data.token);
    return data;
  },

  listMyIdentities: () =>
    req<{ items: ExternalIdentityDTO[] }>('/api/toolbay/auth/identities'),

  listAdminOIDCProviders: () =>
    req<{ items: AdminOIDCProviderDTO[] }>('/api/toolbay/admin/oidc/providers'),

  createAdminOIDCProvider: (payload: AdminOIDCProviderInput) =>
    req<{ item: AdminOIDCProviderDTO }>('/api/toolbay/admin/oidc/providers', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateAdminOIDCProvider: (id: string, patch: AdminOIDCProviderInput) =>
    req<{ item: AdminOIDCProviderDTO }>(
      `/api/toolbay/admin/oidc/providers/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }
    ),

  deleteAdminOIDCProvider: (id: string) =>
    req<{ deleted: boolean }>(`/api/toolbay/admin/oidc/providers/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  testAdminOIDCProvider: (id: string) =>
    req<AdminOIDCTestResult>(
      `/api/toolbay/admin/oidc/providers/${encodeURIComponent(id)}/test`,
      { method: 'POST' }
    ),

  listWorkspaces: (all = false) =>
    req<{ items: WorkspaceDTO[] }>(`/api/toolbay/workspaces${all ? '?all=true' : ''}`),

  createWorkspace: (payload: { slug: string; name: string; description?: string }) =>
    req<{ workspace: WorkspaceDTO }>('/api/toolbay/workspaces', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  getWorkspace: (idOrSlug: string) =>
    req<{ workspace: WorkspaceDTO }>(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}`),

  updateWorkspace: (idOrSlug: string, patch: { name?: string; description?: string }) =>
    req<{ workspace: WorkspaceDTO }>(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  deleteWorkspace: (idOrSlug: string) =>
    req<{ deleted: boolean }>(`/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}`, {
      method: 'DELETE',
    }),

  listWorkspaceMembers: (idOrSlug: string) =>
    req<{ items: WorkspaceMemberDTO[] }>(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members`
    ),

  addWorkspaceMember: (
    idOrSlug: string,
    payload: { user_id?: string; email?: string; role: WorkspaceRole }
  ) =>
    req<{ member: WorkspaceMemberDTO }>(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),

  updateWorkspaceMember: (idOrSlug: string, userId: string, role: WorkspaceRole) =>
    req<{ member: WorkspaceMemberDTO }>(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members/${encodeURIComponent(userId)}`,
      {
        method: 'PATCH',
        body: JSON.stringify({ role }),
      }
    ),

  removeWorkspaceMember: (idOrSlug: string, userId: string) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/workspaces/${encodeURIComponent(idOrSlug)}/members/${encodeURIComponent(userId)}`,
      {
        method: 'DELETE',
      }
    ),

  listConnections: (opts?: { scope?: ConnectionScope; workspace_id?: string }) => {
    const params = new URLSearchParams();
    if (opts?.scope) params.set('scope', opts.scope);
    if (opts?.workspace_id) params.set('workspace_id', opts.workspace_id);
    const qs = params.toString();
    return req<{ items: ConnectionDTO[] }>(`/api/toolbay/connections${qs ? `?${qs}` : ''}`);
  },

  createConnection: (payload: ConnectionCreateInput) =>
    req<{ connection: ConnectionDTO }>('/api/toolbay/connections', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateConnection: (id: string, patch: ConnectionUpdateInput) =>
    req<{ connection: ConnectionDTO }>(`/api/toolbay/connections/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  deleteConnection: (id: string) =>
    req<{ deleted: boolean }>(`/api/toolbay/connections/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  testConnection: (id: string) =>
    req<{ delivery: NotifyDeliveryDTO }>(
      `/api/toolbay/connections/${encodeURIComponent(id)}/test`,
      { method: 'POST' }
    ),

  listToolNotificationRules: (slug: string) =>
    req<NotifyRulesListResponse>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules`
    ),

  createToolNotificationRule: (slug: string, payload: NotifyRuleInput) =>
    req<{ rule: NotifyRuleDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),

  updateToolNotificationRule: (slug: string, id: string, patch: Partial<NotifyRuleInput>) =>
    req<{ rule: NotifyRuleDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules/${encodeURIComponent(id)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }
    ),

  deleteToolNotificationRule: (slug: string, id: string) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    ),

  testToolNotificationRule: (slug: string, id: string) =>
    req<{ delivery: NotifyDeliveryDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/rules/${encodeURIComponent(id)}/test`,
      { method: 'POST' }
    ),

  listToolNotificationDeliveries: (
    slug: string,
    opts?: { rule_id?: string; limit?: number }
  ) => {
    const params = new URLSearchParams();
    if (opts?.rule_id) params.set('rule_id', opts.rule_id);
    if (typeof opts?.limit === 'number' && opts.limit > 0) {
      params.set('limit', String(opts.limit));
    }
    const qs = params.toString();
    return req<{ items: NotifyDeliveryDTO[] }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/notifications/deliveries${qs ? `?${qs}` : ''}`
    );
  },

  listTools: (scope: 'all' | 'mine' = 'all', workspace?: string) => {
    const params = new URLSearchParams();
    params.set('scope', scope);
    if (workspace) params.set('workspace_id', workspace);
    return req<{ items: ToolItem[] }>(`/api/toolbay/tools?${params.toString()}`);
  },

  getTool: (slug: string) =>
    req<{ tool: ToolItem; versions: VersionItem[]; preview_token?: string }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}`
    ),

  publishForm: (form: FormData) =>
    req<{ tool: ToolItem; version: VersionItem }>('/api/toolbay/tools/publish', {
      method: 'POST',
      body: form,
    }),

  publishJSON: (payload: {
    slug: string;
    name?: string;
    description?: string;
    category?: string;
    changelog?: string;
    visibility?: 'public' | 'private';
    strict_csp?: boolean;
    allow_external_cdn?: boolean;
    cross_origin_isolated?: boolean;
    allow_microphone?: boolean;
    allow_remix?: boolean;
    allow_index?: boolean;
    passcode?: string;
    workspace_id?: string;
    workspace_slug?: string;
    html: string;
    api_spec?: AppAPISpec | string;
  }) =>
    req<{ tool: ToolItem; version: VersionItem }>('/api/toolbay/tools/publish', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateTool: (
    slug: string,
    patch: Partial<
      Pick<
        ToolItem,
        | 'name'
        | 'description'
        | 'category'
        | 'visibility'
        | 'strict_csp'
        | 'allow_external_cdn'
        | 'cross_origin_isolated'
        | 'allow_microphone'
        | 'data_readonly'
        | 'kv_readonly'
        | 'table_acl'
        | 'pinned'
        | 'allow_remix'
        | 'allow_index'
        | 'proxy_allow'
        | 'workspace_id'
      >
    > & { passcode?: string }
  ) =>
    req<{ tool: ToolItem }>(`/api/toolbay/tools/${encodeURIComponent(slug)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  renameTool: (oldSlug: string, newSlug: string) =>
    req<{ tool: ToolItem; old_slug: string; new_slug: string }>(
      `/api/toolbay/tools/${encodeURIComponent(oldSlug)}/rename`,
      {
        method: 'POST',
        body: JSON.stringify({ new_slug: newSlug }),
      }
    ),

  listVersionFiles: (slug: string, version: number | 'active' = 'active') =>
    req<VersionFilesResponse>(
      `/api/v2/tools/${encodeURIComponent(slug)}/versions/${encodeURIComponent(String(version))}/files`
    ),

  readVersionFile: (slug: string, version: number | 'active', path: string) =>
    req<VersionFileContentResponse>(
      `/api/v2/tools/${encodeURIComponent(slug)}/versions/${encodeURIComponent(String(version))}/file?path=${encodeURIComponent(path)}`
    ),

  hotEditVersion: (
    slug: string,
    baseVersion: number | 'active',
    input: { files: Record<string, string>; delete_files?: string[]; changelog?: string; activate?: boolean }
  ) =>
    req<{ tool: ToolItem; version: VersionItem }>(
      `/api/v2/tools/${encodeURIComponent(slug)}/versions/${encodeURIComponent(String(baseVersion))}/files`,
      {
        method: 'POST',
        body: JSON.stringify(input),
      }
    ),

  getConsoleOverview: (days = 7, workspace?: string) => {
    const params = new URLSearchParams();
    params.set('days', String(days));
    if (workspace) params.set('workspace_id', workspace);
    return req<ConsoleOverview>(`/api/toolbay/console/overview?${params.toString()}`);
  },

  getWorkspaceStorage: (workspaceIdOrSlug: string) =>
    req<WorkspaceStorageResponse>(
      `/api/v2/workspaces/${encodeURIComponent(workspaceIdOrSlug)}/storage`
    ),

  getToolAnalytics: (
    slug: string,
    days = 7,
    opts?: { event?: string; groupBy?: string[]; limit?: number }
  ) => {
    const params = new URLSearchParams();
    params.set('days', String(days));
    if (opts?.event) {
      params.set('event', opts.event);
    }
    if (opts?.groupBy?.length) {
      params.set('group_by', opts.groupBy.join(','));
    }
    if (typeof opts?.limit === 'number' && opts.limit > 0) {
      params.set('limit', String(opts.limit));
    }
    return req<ToolAnalyticsResponse>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/analytics?${params.toString()}`
    );
  },

  setTableACL: (slug: string, table: string, mode: TableACLMode) =>
    req<{ tool: ToolItem }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/table-acl`, {
      method: 'PUT',
      body: JSON.stringify({ table, mode }),
    }),

  uploadToolOGImage: async (slug: string, file: File): Promise<{ tool: ToolItem }> => {
    const form = new FormData();
    form.append('file', file);
    return req<{ tool: ToolItem }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/og-image`, {
      method: 'PUT',
      body: form,
    });
  },

  deleteToolOGImage: (slug: string) =>
    req<{ tool: ToolItem }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/og-image`, {
      method: 'DELETE',
    }),

  uploadToolThumbnail: async (slug: string, file: File, version?: number): Promise<{ tool: ToolItem }> => {
    const form = new FormData();
    form.append('file', file);
    const qs = version && version > 0 ? `?version=${version}` : '';
    return req<{ tool: ToolItem }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/thumbnail${qs}`, {
      method: 'PUT',
      body: form,
    });
  },

  deleteToolThumbnail: (slug: string, version?: number) => {
    const qs = version && version > 0 ? `?version=${version}` : '';
    return req<{ tool: ToolItem }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/thumbnail${qs}`, {
      method: 'DELETE',
    });
  },

  fetchPrivateToolThumbnail: async (slug: string, tag = ''): Promise<Blob> => {
    const jwt = getStoredJWT();
    const headers = new Headers();
    if (jwt) {
      headers.set('Authorization', `Bearer ${jwt}`);
    }
    const qs = tag ? `?h=${encodeURIComponent(tag)}` : '';
    const res = await fetch(`/api/toolbay/tools/${encodeURIComponent(slug)}/thumbnail${qs}`, { headers });
    if (!res.ok) {
      throw new ApiError('获取卡片缩略图失败', res.status);
    }
    return res.blob();
  },

  listFeedback: (
    slug: string,
    opts: { version?: number; status?: 'all' | 'open' | 'resolved' } = {}
  ) => {
    const params = new URLSearchParams();
    params.set('version', String(opts.version ?? 0));
    params.set('status', opts.status ?? 'all');
    return req<FeedbackListResponse>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/feedback?${params.toString()}`
    );
  },

  updateFeedbackStatus: (slug: string, id: string, status: 'open' | 'resolved') =>
    req<{ item: FeedbackItem }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/feedback/${encodeURIComponent(id)}`,
      { method: 'PATCH', body: JSON.stringify({ status }) }
    ),

  deleteFeedback: (slug: string, id: string) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/feedback/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    ),

  deleteTool: (slug: string, force = false) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}${force ? '?force=true' : ''}`,
      {
        method: 'DELETE',
      }
    ),

  setLifecycle: (
    slug: string,
    payload: {
      status: ToolLifecycleStatus;
      grace_days?: number;
      sunset_notice?: string;
      redirect_url?: string;
      allow_remix?: boolean;
    }
  ) =>
    req<{ tool: ToolItem }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/lifecycle`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  remixTool: (
    sourceSlug: string,
    payload: { new_slug: string; name?: string; visibility?: 'public' | 'private' }
  ) =>
    req<{ tool: ToolItem; version: VersionItem }>(
      `/api/toolbay/tools/${encodeURIComponent(sourceSlug)}/remix`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),

  activateVersion: (slug: string, version: number) =>
    req<{ tool: ToolItem }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/versions/${version}/activate`,
      { method: 'POST' }
    ),

  downloadToolBundle: async (
    slug: string,
    version?: number,
    format?: 'auto' | 'zip'
  ): Promise<{ blob: Blob; filename: string }> => {
    const jwt = getStoredJWT();
    const qs = format && format !== 'auto' ? `?format=${encodeURIComponent(format)}` : '';
    const path =
      version && version > 0
        ? `/api/toolbay/tools/${encodeURIComponent(slug)}/versions/${version}/bundle${qs}`
        : `/api/toolbay/tools/${encodeURIComponent(slug)}/bundle${qs}`;
    const res = await fetch(path, {
      headers: jwt ? { Authorization: `Bearer ${jwt}` } : {},
    });
    if (!res.ok) {
      let msg = res.statusText || '下载源码失败';
      let err: Record<string, unknown> | undefined;
      try {
        err = (await res.json()) as Record<string, unknown>;
        msg =
          (typeof err?.message === 'string' && err.message) ||
          (typeof err?.error === 'string' && err.error) ||
          msg;
      } catch {
        // ignore parse failure
      }
      throw new ApiError(
        msg,
        res.status,
        typeof err?.code === 'string' ? err.code : undefined,
        Boolean(err?.requires_sunset)
      );
    }
    const fallbackExt = format === 'zip' ? 'zip' : 'html';
    const fallbackName =
      version && version > 0 ? `${slug}-v${version}.${fallbackExt}` : `${slug}.${fallbackExt}`;
    const filename = extractFilenameFromDisposition(
      res.headers.get('Content-Disposition'),
      fallbackName
    );
    const blob = await res.blob();
    return { blob, filename };
  },

  getDataSummary: (slug: string) =>
    req<DataSummary>(`/api/v2/apps/${encodeURIComponent(slug)}/summary`),

  listRows: (slug: string, table: string) =>
    req<{ items: RowItem[] }>(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}`
    ),

  addRow: (slug: string, table: string, data: Record<string, unknown>) =>
    req<RowItem>(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}`,
      { method: 'POST', body: JSON.stringify({ data }) }
    ),

  updateRow: (
    slug: string,
    table: string,
    id: string,
    data: Record<string, unknown>,
    replace = true
  ) =>
    req<RowItem>(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}/${encodeURIComponent(id)}`,
      { method: 'PATCH', body: JSON.stringify({ data, replace }) }
    ),

  deleteRow: (slug: string, table: string, id: string) =>
    req<{ deleted: boolean }>(
      `/api/v2/apps/${encodeURIComponent(slug)}/tables/${encodeURIComponent(table)}/${encodeURIComponent(id)}`,
      { method: 'DELETE' }
    ),

  downloadExport: async (slug: string, table: string, format: 'csv' | 'json') => {
    const jwt = getStoredJWT();
    const res = await fetch(
      `/api/v2/apps/${encodeURIComponent(slug)}/export/${encodeURIComponent(table)}?format=${format}`,
      { headers: jwt ? { Authorization: `Bearer ${jwt}` } : {} }
    );
    if (!res.ok) throw new Error('导出失败');
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${slug}-${table}.${format}`;
    a.click();
    URL.revokeObjectURL(url);
  },

  setKV: (slug: string, key: string, value: unknown) =>
    req(`/api/v2/apps/${encodeURIComponent(slug)}/kv/${encodeURIComponent(key)}`, {
      method: 'PUT',
      body: JSON.stringify({ value }),
    }),

  deleteKV: (slug: string, key: string) =>
    req(`/api/v2/apps/${encodeURIComponent(slug)}/kv/${encodeURIComponent(key)}`, {
      method: 'DELETE',
    }),

  listToolBlobs: (slug: string) =>
    req<BlobListResponse>(`/api/toolbay/tools/${encodeURIComponent(slug)}/blobs`),

  deleteToolBlob: (slug: string, packageId: string, version: string) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/blobs/${encodeURIComponent(packageId)}/${encodeURIComponent(version)}`,
      { method: 'DELETE' }
    ),

  getAppAPISpec: (slug: string) =>
    req<AppAPISpecResponse>(`/api/toolbay/tools/${encodeURIComponent(slug)}/api-spec`),

  saveAppAPISpec: (slug: string, raw: string) =>
    req<AppAPISpecResponse>(`/api/toolbay/tools/${encodeURIComponent(slug)}/api-spec`, {
      method: 'PUT',
      body: JSON.stringify({ raw }),
    }),

  deleteAppAPISpec: async (slug: string): Promise<void> => {
    await req<unknown>(`/api/toolbay/tools/${encodeURIComponent(slug)}/api-spec`, {
      method: 'DELETE',
    });
  },

  invokeAppAction: (slug: string, action: string, params: Record<string, unknown>) =>
    req<unknown>(
      `/api/v2/apps/${encodeURIComponent(slug)}/actions/${encodeURIComponent(action)}`,
      {
        method: 'POST',
        body: JSON.stringify(params),
      }
    ),

  listTokens: (all = false) =>
    req<{ items: APITokenItem[] }>(`/api/toolbay/tokens${all ? '?all=true' : ''}`),
  createToken: (
    name: string,
    opts?: { scopes?: string[]; slug?: string; allowedSlugs?: string[]; workspaceId?: string }
  ) =>
    req<{ token: APITokenItem; raw_token: string }>('/api/toolbay/tokens', {
      method: 'POST',
      body: JSON.stringify({
        name,
        ...(opts?.scopes?.length ? { scopes: opts.scopes } : {}),
        ...(opts?.slug ? { slug: opts.slug } : {}),
        ...(opts?.allowedSlugs?.length ? { allowed_slugs: opts.allowedSlugs } : {}),
        ...(opts?.workspaceId ? { workspace_id: opts.workspaceId } : {}),
      }),
    }),
  deleteToken: (id: string) =>
    req<{ deleted: boolean }>(`/api/toolbay/tokens/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  getSkillMarkdown: async () => {
    const res = await fetch('/skills/toolbay/SKILL.md');
    if (!res.ok) throw new Error('无法读取 SKILL.md');
    return res.text();
  },

  oauthAuthorize: (payload: {
    client_id: string;
    redirect_uri: string;
    code_challenge: string;
    code_challenge_method: string;
    state: string;
    device_name: string;
  }) =>
    req<{ code: string; redirect_to: string }>('/api/toolbay/oauth/authorize', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  oauthDeviceLookup: (userCode: string) =>
    req<{ user_code: string; device_name: string; client_id: string; status: string }>(
      `/api/toolbay/oauth/device/lookup?user_code=${encodeURIComponent(userCode)}`
    ),

  oauthDeviceApprove: (user_code: string, action: 'approve' | 'deny') =>
    req<{ status: string; user_code: string }>('/api/toolbay/oauth/device/approve', {
      method: 'POST',
      body: JSON.stringify({ user_code, action }),
    }),

  getSandboxOAuthInfo: (slug: string) =>
    req<SandboxOAuthInfo>(
      `/api/toolbay/oauth/sandbox-info?slug=${encodeURIComponent(slug)}`
    ),

  oauthSandboxAuthorize: (payload: SandboxAuthorizeInput) =>
    req<SandboxAuthorizeResponse>('/api/toolbay/oauth/sandbox-authorize', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  oauthSandboxDeny: (payload: { tx_id: string; slug: string; origin: string }) =>
    req<{ denied: boolean }>('/api/toolbay/oauth/sandbox-deny', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  getAdminSettings: () => req<AdminSettings>('/api/toolbay/admin/settings'),

  updateAdminSettings: (patch: {
    require_invite?: boolean;
    default_max_tools?: number;
    default_max_versions?: number;
    jobs_private_host_allowlist?: string[];
    platform_private_host_allowlist?: string[];
  }) =>
    req<AdminSettings>('/api/toolbay/admin/settings', {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  getWorkspacePrivateHosts: (workspaceIdOrSlug: string) =>
    req<WorkspacePrivateHostsResponse>(
      `/api/toolbay/workspaces/${encodeURIComponent(workspaceIdOrSlug)}/private-hosts`
    ),

  updateWorkspacePrivateHosts: (workspaceIdOrSlug: string, private_hosts: string[]) =>
    req<UpdateWorkspacePrivateHostsResponse>(
      `/api/toolbay/workspaces/${encodeURIComponent(workspaceIdOrSlug)}/private-hosts`,
      {
        method: 'PUT',
        body: JSON.stringify({ private_hosts }),
      }
    ),

  getAdminRuntimeStats: (hours = 24) =>
    req<AdminRuntimeStatsResponse>(
      `/api/toolbay/admin/runtime-stats?hours=${encodeURIComponent(hours)}`
    ),

  listAdminInvites: () => req<{ items: InviteCodeItem[] }>('/api/toolbay/admin/invites'),

  createAdminInvite: (payload: {
    code?: string;
    note?: string;
    max_uses?: number;
    expires_at?: string;
  }) =>
    req<{ item: InviteCodeItem }>('/api/toolbay/admin/invites', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateAdminInvite: (
    id: string,
    patch: { enabled?: boolean; max_uses?: number; note?: string }
  ) =>
    req<{ item: InviteCodeItem }>(`/api/toolbay/admin/invites/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  deleteAdminInvite: (id: string) =>
    req<{ deleted: boolean }>(`/api/toolbay/admin/invites/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  listAdminUsers: () => req<{ items: AdminUserProfile[] }>('/api/toolbay/admin/users'),

  updateAdminUser: (
    userId: string,
    patch: { max_tools?: number; max_versions?: number; can_invite?: boolean }
  ) =>
    req<{ item: AdminUserProfile }>(`/api/toolbay/admin/users/${encodeURIComponent(userId)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  updateWorkspaceQuota: (
    workspaceIdOrSlug: string,
    patch: { max_tools?: number; max_versions?: number; max_blob_bytes?: number }
  ) =>
    req<{ workspace: WorkspaceDTO }>(
      `/api/toolbay/admin/workspaces/${encodeURIComponent(workspaceIdOrSlug)}/quota`,
      {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }
    ),

  getAdminSystem: () => req<SystemHealthStats>('/api/toolbay/admin/system'),

  runAdminGC: (minAgeMinutes?: number) => {
    const hasAge = typeof minAgeMinutes === 'number' && Number.isFinite(minAgeMinutes);
    return req<CASGCResult>(
      `/api/toolbay/admin/gc${hasAge ? `?min_age_minutes=${encodeURIComponent(minAgeMinutes)}` : ''}`,
      {
        method: 'POST',
        ...(hasAge ? { body: JSON.stringify({ min_age_minutes: minAgeMinutes }) } : {}),
      }
    );
  },

  getJobsCapabilities: (slug: string) =>
    req<{ capabilities: JobCapabilities }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/capabilities`
    ),

  listJobs: (slug: string) =>
    req<{ items: JobDTO[]; can_manage: boolean; capabilities: JobCapabilities }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs`
    ),

  createJob: (slug: string, payload: CreateJobInput) =>
    req<{ job: JobDTO }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/jobs`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateJob: (slug: string, jobId: string, payload: UpdateJobInput) =>
    req<{ job: JobDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(jobId)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(payload),
      }
    ),

  deleteJob: (slug: string, jobId: string) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(jobId)}`,
      { method: 'DELETE' }
    ),

  runJob: (slug: string, jobId: string, dryRun = false) =>
    req<{ run: JobRunDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(jobId)}/run`,
      {
        method: 'POST',
        body: JSON.stringify({ dry_run: dryRun }),
      }
    ),

  listJobRuns: (slug: string, jobId: string, limit = 20) =>
    req<{ items: JobRunDTO[] }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/jobs/${encodeURIComponent(jobId)}/runs?limit=${encodeURIComponent(limit)}`
    ),

  // Phase 1: Request Functions (/_fn)
  getFunctionsCapabilities: (slug: string) =>
    req<{ capabilities: FunctionCapabilitiesDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/capabilities`
    ),

  listFunctions: (slug: string) =>
    req<{ items: FunctionDTO[]; can_manage: boolean; capabilities: FunctionCapabilitiesDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions`
    ),

  getFunction: (slug: string, fnId: string) =>
    req<{ function: FunctionDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(fnId)}`
    ),

  createFunction: (slug: string, payload: CreateFunctionInput) =>
    req<{ function: FunctionDTO }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/functions`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateFunction: (slug: string, fnId: string, payload: UpdateFunctionInput) =>
    req<{ function: FunctionDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(fnId)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(payload),
      }
    ),

  deleteFunction: (slug: string, fnId: string) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(fnId)}`,
      { method: 'DELETE' }
    ),

  testFunction: (slug: string, fnId: string, payload: FunctionTestInput = {}) =>
    req<{ result: FunctionTestResultDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(fnId)}/test`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),

  listFunctionLogs: (slug: string, fnId: string, limit = 50) =>
    req<{ items: FunctionLogDTO[] }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/${encodeURIComponent(fnId)}/logs?limit=${encodeURIComponent(limit)}`
    ),

  listToolFunctionLogs: (
    slug: string,
    opts?: { limit?: number; function_id?: string; status?: string }
  ) => {
    const params = new URLSearchParams();
    params.set('limit', String(opts?.limit ?? 50));
    if (opts?.function_id) params.set('function_id', opts.function_id);
    if (opts?.status) params.set('status', opts.status);
    return req<{ items: FunctionLogDTO[] }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/functions/logs?${params.toString()}`
    );
  },

  // Phase 4: Durable Workflows
  getWorkflowsCapabilities: (slug: string) =>
    req<{ capabilities: WorkflowCapabilitiesDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/capabilities`
    ),

  listWorkflows: (slug: string) =>
    req<{ items: WorkflowDTO[]; can_manage: boolean; capabilities: WorkflowCapabilitiesDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows`
    ),

  getWorkflow: (slug: string, wfId: string) =>
    req<{ workflow: WorkflowDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(wfId)}`
    ),

  createWorkflow: (slug: string, payload: CreateWorkflowInput) =>
    req<{ workflow: WorkflowDTO }>(`/api/toolbay/tools/${encodeURIComponent(slug)}/workflows`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateWorkflow: (slug: string, wfId: string, payload: UpdateWorkflowInput) =>
    req<{ workflow: WorkflowDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(wfId)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(payload),
      }
    ),

  deleteWorkflow: (slug: string, wfId: string) =>
    req<{ deleted: boolean }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(wfId)}`,
      { method: 'DELETE' }
    ),

  runWorkflow: (slug: string, wfId: string, input?: unknown) =>
    req<{ run: WorkflowRunDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(wfId)}/run`,
      {
        method: 'POST',
        body: JSON.stringify(input === undefined ? {} : { input }),
      }
    ),

  listWorkflowRuns: (slug: string, wfId: string, limit = 30) =>
    req<{ items: WorkflowRunDTO[] }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(wfId)}/runs?limit=${encodeURIComponent(limit)}`
    ),

  getWorkflowRun: (slug: string, wfId: string, runId: string) =>
    req<{ run: WorkflowRunDTO; steps: WorkflowStepDTO[] }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(wfId)}/runs/${encodeURIComponent(runId)}`
    ),

  cancelWorkflowRun: (slug: string, wfId: string, runId: string) =>
    req<{ run: WorkflowRunDTO }>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/${encodeURIComponent(wfId)}/runs/${encodeURIComponent(runId)}/cancel`,
      { method: 'POST' }
    ),

  signalWorkflowEvent: (slug: string, payload: WorkflowSignalInput) =>
    req<WorkflowSignalResult>(
      `/api/toolbay/tools/${encodeURIComponent(slug)}/workflows/signal`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),

  downloadAdminBackup: async (): Promise<{ blob: Blob; filename: string }> => {
    const jwt = getStoredJWT();
    const res = await fetch('/api/toolbay/admin/backup', {
      headers: jwt ? { Authorization: `Bearer ${jwt}` } : {},
    });
    if (!res.ok) {
      let msg = res.statusText || '下载数据库备份失败';
      let err: Record<string, unknown> | undefined;
      try {
        err = (await res.json()) as Record<string, unknown>;
        msg =
          (typeof err?.message === 'string' && err.message) ||
          (typeof err?.error === 'string' && err.error) ||
          msg;
      } catch {
        // ignore parse failure
      }
      throw new ApiError(
        msg,
        res.status,
        typeof err?.code === 'string' ? err.code : undefined,
        Boolean(err?.requires_sunset)
      );
    }
    const filename = extractFilenameFromDisposition(
      res.headers.get('Content-Disposition'),
      'toolbay-backup.db'
    );
    const blob = await res.blob();
    return { blob, filename };
  },
};

export function resolveSandboxBase(cfg: PublicConfig | null): string {
  if (cfg?.sandbox_base_url) return cfg.sandbox_base_url;
  const port = cfg?.sandbox_port || 6081;
  return `${window.location.protocol}//${window.location.hostname}:${port}`;
}

function normalizeCustomDomainHost(rawHost: string): string {
  let h = rawHost.trim().toLowerCase();
  if (h.startsWith('http://')) h = h.slice(7);
  else if (h.startsWith('https://')) h = h.slice(8);
  h = h.replace(/\/+$/, '');
  const colonIdx = h.lastIndexOf(':');
  if (colonIdx > 0 && !h.slice(colonIdx + 1).includes(']')) {
    h = h.slice(0, colonIdx);
  }
  return h.replace(/^\[|\]$/g, '');
}

function resolveDomainScheme(host: string, cfg: PublicConfig | null): string {
  const h = host.toLowerCase();
  if (h.startsWith('localhost') || h.startsWith('127.0.0.1') || h.endsWith('.local')) {
    return 'http';
  }
  if (cfg?.sandbox_wildcard_scheme) {
    return cfg.sandbox_wildcard_scheme.toLowerCase() === 'http' ? 'http' : 'https';
  }
  return window.location.protocol.replace(':', '') || 'https';
}

export function buildToolURL(
  cfg: PublicConfig | null,
  slugOrTool: string | Pick<ToolItem, 'slug' | 'canonical_url'>,
  version?: number
): string {
  if (typeof slugOrTool === 'object' && slugOrTool !== null) {
    if ((!version || version <= 0) && slugOrTool.canonical_url) {
      return slugOrTool.canonical_url;
    }
  }
  const rawSlug = typeof slugOrTool === 'string' ? slugOrTool : slugOrTool.slug;
  const normSlug = rawSlug.trim().toLowerCase();

  if (cfg?.custom_domains) {
    const matchedHosts = Object.entries(cfg.custom_domains)
      .filter(([, mappedSlug]) => mappedSlug.trim().toLowerCase() === normSlug)
      .map(([rawHost]) => normalizeCustomDomainHost(rawHost))
      .filter(Boolean)
      .sort();
    if (matchedHosts.length > 0) {
      const host = matchedHosts[0];
      const scheme = resolveDomainScheme(host, cfg);
      return version && version > 0 ? `${scheme}://${host}/v/${version}/` : `${scheme}://${host}/`;
    }
  }
  if (cfg?.sandbox_wildcard_domain) {
    const domain = normalizeCustomDomainHost(cfg.sandbox_wildcard_domain);
    const scheme = resolveDomainScheme(domain, cfg);
    const origin = `${scheme}://${encodeURIComponent(normSlug)}.${domain}`;
    if (version && version > 0) {
      return `${origin}/v/${version}/`;
    }
    return `${origin}/`;
  }
  const base = resolveSandboxBase(cfg).replace(/\/+$/, '');
  if (version && version > 0) {
    return `${base}/t/${encodeURIComponent(normSlug)}/v/${version}/`;
  }
  return `${base}/t/${encodeURIComponent(normSlug)}/`;
}

export function buildPreviewURL(
  cfg: PublicConfig | null,
  slug: string,
  version?: number,
  previewToken?: string
): string {
  const base = buildToolURL(cfg, slug, version);
  const params = new URLSearchParams();
  params.set('_tb_preview', '1');
  if (previewToken) {
    params.set('tb_preview_token', previewToken);
  }
  const sep = base.includes('?') ? '&' : '?';
  return `${base}${sep}${params.toString()}`;
}

export function buildFunctionURL(
  cfg: PublicConfig | null,
  slugOrTool: string | Pick<ToolItem, 'slug' | 'canonical_url'>,
  route: string
): string {
  const normRoute = route.startsWith('/') ? route : `/${route}`;
  const rawSlug = typeof slugOrTool === 'string' ? slugOrTool : slugOrTool.slug;
  const normSlug = rawSlug.trim().toLowerCase();

  if (cfg?.custom_domains) {
    const matchedHosts = Object.entries(cfg.custom_domains)
      .filter(([, mappedSlug]) => mappedSlug.trim().toLowerCase() === normSlug)
      .map(([rawHost]) => normalizeCustomDomainHost(rawHost))
      .filter(Boolean)
      .sort();
    if (matchedHosts.length > 0) {
      const host = matchedHosts[0];
      const scheme = resolveDomainScheme(host, cfg);
      return `${scheme}://${host}/_fn${normRoute}`;
    }
  }
  if (cfg?.sandbox_wildcard_domain) {
    const domain = normalizeCustomDomainHost(cfg.sandbox_wildcard_domain);
    const scheme = resolveDomainScheme(domain, cfg);
    return `${scheme}://${encodeURIComponent(normSlug)}.${domain}/_fn${normRoute}`;
  }
  const base = resolveSandboxBase(cfg).replace(/\/+$/, '');
  return `${base}/_fn/${encodeURIComponent(normSlug)}${normRoute}`;
}

export { API_V2_OPERATIONS, OPENAPI_V2_VERSION, createGeneratedApiClient } from './api.gen';
