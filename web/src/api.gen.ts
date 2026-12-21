// Code generated from openapi.v2.json by scripts/gen-api-clients.mjs. DO NOT EDIT.
export const OPENAPI_V2_VERSION = "2.0.0" as const;

export type GeneratedRequester = <T = unknown>(path: string, init?: RequestInit) => Promise<T>;

export const API_V2_OPERATIONS = {
  activateToolVersion: { method: "POST" as const, path: "/api/toolbay/tools/{slug}/versions/{version}/activate" as const },
  addAppRow: { method: "POST" as const, path: "/api/v2/apps/{slug}/tables/{table}" as const },
  authorizeSandboxVisitor: { method: "POST" as const, path: "/api/toolbay/oauth/sandbox-authorize" as const },
  createConnection: { method: "POST" as const, path: "/api/toolbay/connections" as const },
  createToken: { method: "POST" as const, path: "/api/toolbay/tokens" as const },
  createWorkspace: { method: "POST" as const, path: "/api/toolbay/workspaces" as const },
  deleteAppKV: { method: "DELETE" as const, path: "/api/v2/apps/{slug}/kv/{key}" as const },
  deleteAppRow: { method: "DELETE" as const, path: "/api/v2/apps/{slug}/tables/{table}/{id}" as const },
  deleteTool: { method: "DELETE" as const, path: "/api/toolbay/tools/{slug}" as const },
  deleteWorkspace: { method: "DELETE" as const, path: "/api/toolbay/workspaces/{id}" as const },
  exportAppTable: { method: "GET" as const, path: "/api/v2/apps/{slug}/export/{table}" as const },
  getAppDataSummary: { method: "GET" as const, path: "/api/v2/apps/{slug}/summary" as const },
  getAppKV: { method: "GET" as const, path: "/api/v2/apps/{slug}/kv/{key}" as const },
  getAppOpenAPI: { method: "GET" as const, path: "/api/v2/apps/{slug}/openapi.json" as const },
  getAuthMe: { method: "GET" as const, path: "/api/toolbay/auth/me" as const },
  getConsoleOverview: { method: "GET" as const, path: "/api/toolbay/console/overview" as const },
  getHealth: { method: "GET" as const, path: "/api/toolbay/health" as const },
  getMe: { method: "GET" as const, path: "/api/toolbay/me" as const },
  getPlatformOpenAPI: { method: "GET" as const, path: "/api/v2/openapi.json" as const },
  getPublicConfig: { method: "GET" as const, path: "/api/toolbay/public/config" as const },
  getSandboxOAuthInfo: { method: "GET" as const, path: "/api/toolbay/oauth/sandbox-info" as const },
  getTool: { method: "GET" as const, path: "/api/toolbay/tools/{slug}" as const },
  getWorkspace: { method: "GET" as const, path: "/api/toolbay/workspaces/{id}" as const },
  getWorkspaceStorage: { method: "GET" as const, path: "/api/v2/workspaces/{id}/storage" as const },
  hotEditVersion: { method: "POST" as const, path: "/api/v2/tools/{slug}/versions/{version}/files" as const },
  invokeAppAction: { method: "POST" as const, path: "/api/v2/apps/{slug}/actions/{action}" as const },
  listAppActions: { method: "GET" as const, path: "/api/v2/apps/{slug}/actions" as const },
  listAppKV: { method: "GET" as const, path: "/api/v2/apps/{slug}/kv" as const },
  listConnections: { method: "GET" as const, path: "/api/toolbay/connections" as const },
  listPublicTools: { method: "GET" as const, path: "/api/toolbay/public/tools" as const },
  listTokens: { method: "GET" as const, path: "/api/toolbay/tokens" as const },
  listTools: { method: "GET" as const, path: "/api/toolbay/tools" as const },
  listToolVersions: { method: "GET" as const, path: "/api/toolbay/tools/{slug}/versions" as const },
  listVersionFiles: { method: "GET" as const, path: "/api/v2/tools/{slug}/versions/{version}/files" as const },
  listVisitorGrants: { method: "GET" as const, path: "/api/toolbay/auth/grants" as const },
  listWorkspaces: { method: "GET" as const, path: "/api/toolbay/workspaces" as const },
  publishTool: { method: "POST" as const, path: "/api/toolbay/tools/publish" as const },
  queryAppTable: { method: "GET" as const, path: "/api/v2/apps/{slug}/tables/{table}" as const },
  readVersionFile: { method: "GET" as const, path: "/api/v2/tools/{slug}/versions/{version}/file" as const },
  renameTool: { method: "POST" as const, path: "/api/toolbay/tools/{slug}/rename" as const },
  revokeVisitorGrant: { method: "DELETE" as const, path: "/api/toolbay/auth/grants/{slugOrToolId}" as const },
  setAppKV: { method: "PUT" as const, path: "/api/v2/apps/{slug}/kv/{key}" as const },
  updateAppRow: { method: "PATCH" as const, path: "/api/v2/apps/{slug}/tables/{table}/{id}" as const },
  updateMe: { method: "PATCH" as const, path: "/api/toolbay/me" as const },
  updateTool: { method: "PATCH" as const, path: "/api/toolbay/tools/{slug}" as const },
  updateWorkspace: { method: "PATCH" as const, path: "/api/toolbay/workspaces/{id}" as const },
  updateWorkspaceQuota: { method: "PATCH" as const, path: "/api/toolbay/admin/workspaces/{id}/quota" as const },
} as const;

export type ApiV2OperationId = keyof typeof API_V2_OPERATIONS;

function buildQuery(query?: Record<string, string | number | boolean | undefined>): string {
  if (!query) return '';
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && String(v) !== '') sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? `?${s}` : '';
}

export function createGeneratedApiClient(request: GeneratedRequester) {
  return {
    activateToolVersion: <T = unknown>(params: { slug: string | number; version: string | number }) => request<T>(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/activate`, { method: "POST" }),
    addAppRow: <T = unknown>(params: { slug: string | number; table: string | number }, body: Record<string, unknown>) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}`, { method: "POST", body: JSON.stringify(body) }),
    authorizeSandboxVisitor: <T = unknown>(body: Record<string, unknown>) => request<T>("/api/toolbay/oauth/sandbox-authorize", { method: "POST", body: JSON.stringify(body) }),
    createConnection: <T = unknown>(body: Record<string, unknown>) => request<T>("/api/toolbay/connections", { method: "POST", body: JSON.stringify(body) }),
    createToken: <T = unknown>(body: Record<string, unknown>) => request<T>("/api/toolbay/tokens", { method: "POST", body: JSON.stringify(body) }),
    createWorkspace: <T = unknown>(body: Record<string, unknown>) => request<T>("/api/toolbay/workspaces", { method: "POST", body: JSON.stringify(body) }),
    deleteAppKV: <T = unknown>(params: { slug: string | number; key: string | number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv/${encodeURIComponent(String(params.key))}`, { method: "DELETE" }),
    deleteAppRow: <T = unknown>(params: { slug: string | number; table: string | number; id: string | number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}/${encodeURIComponent(String(params.id))}`, { method: "DELETE" }),
    deleteTool: <T = unknown>(params: { slug: string | number }, query?: { force?: boolean }) => request<T>(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}` + buildQuery(query), { method: "DELETE" }),
    deleteWorkspace: <T = unknown>(params: { id: string | number }) => request<T>(`/api/toolbay/workspaces/${encodeURIComponent(String(params.id))}`, { method: "DELETE" }),
    exportAppTable: <T = unknown>(params: { slug: string | number; table: string | number }, query?: { format?: string }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/export/${encodeURIComponent(String(params.table))}` + buildQuery(query), { method: "GET" }),
    getAppDataSummary: <T = unknown>(params: { slug: string | number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/summary`, { method: "GET" }),
    getAppKV: <T = unknown>(params: { slug: string | number; key: string | number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv/${encodeURIComponent(String(params.key))}`, { method: "GET" }),
    getAppOpenAPI: <T = unknown>(params: { slug: string | number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/openapi.json`, { method: "GET" }),
    getAuthMe: <T = unknown>() => request<T>("/api/toolbay/auth/me", { method: "GET" }),
    getConsoleOverview: <T = unknown>(query?: { days?: number; workspace_id?: string }) => request<T>("/api/toolbay/console/overview" + buildQuery(query), { method: "GET" }),
    getHealth: <T = unknown>() => request<T>("/api/toolbay/health", { method: "GET" }),
    getMe: <T = unknown>() => request<T>("/api/toolbay/me", { method: "GET" }),
    getPlatformOpenAPI: <T = unknown>() => request<T>("/api/v2/openapi.json", { method: "GET" }),
    getPublicConfig: <T = unknown>() => request<T>("/api/toolbay/public/config", { method: "GET" }),
    getSandboxOAuthInfo: <T = unknown>(query?: { slug?: string }) => request<T>("/api/toolbay/oauth/sandbox-info" + buildQuery(query), { method: "GET" }),
    getTool: <T = unknown>(params: { slug: string | number }) => request<T>(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}`, { method: "GET" }),
    getWorkspace: <T = unknown>(params: { id: string | number }) => request<T>(`/api/toolbay/workspaces/${encodeURIComponent(String(params.id))}`, { method: "GET" }),
    getWorkspaceStorage: <T = unknown>(params: { id: string | number }) => request<T>(`/api/v2/workspaces/${encodeURIComponent(String(params.id))}/storage`, { method: "GET" }),
    hotEditVersion: <T = unknown>(params: { slug: string | number; version: string | number }, body: Record<string, unknown>) => request<T>(`/api/v2/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/files`, { method: "POST", body: JSON.stringify(body) }),
    invokeAppAction: <T = unknown>(params: { slug: string | number; action: string | number }, body: Record<string, unknown>) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/actions/${encodeURIComponent(String(params.action))}`, { method: "POST", body: JSON.stringify(body) }),
    listAppActions: <T = unknown>(params: { slug: string | number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/actions`, { method: "GET" }),
    listAppKV: <T = unknown>(params: { slug: string | number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv`, { method: "GET" }),
    listConnections: <T = unknown>(query?: { scope?: string; workspace_id?: string }) => request<T>("/api/toolbay/connections" + buildQuery(query), { method: "GET" }),
    listPublicTools: <T = unknown>() => request<T>("/api/toolbay/public/tools", { method: "GET" }),
    listTokens: <T = unknown>(query?: { all?: boolean }) => request<T>("/api/toolbay/tokens" + buildQuery(query), { method: "GET" }),
    listTools: <T = unknown>(query?: { scope?: string; workspace_id?: string }) => request<T>("/api/toolbay/tools" + buildQuery(query), { method: "GET" }),
    listToolVersions: <T = unknown>(params: { slug: string | number }) => request<T>(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}/versions`, { method: "GET" }),
    listVersionFiles: <T = unknown>(params: { slug: string | number; version: string | number }) => request<T>(`/api/v2/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/files`, { method: "GET" }),
    listVisitorGrants: <T = unknown>() => request<T>("/api/toolbay/auth/grants", { method: "GET" }),
    listWorkspaces: <T = unknown>(query?: { all?: boolean }) => request<T>("/api/toolbay/workspaces" + buildQuery(query), { method: "GET" }),
    publishTool: <T = unknown>(body: Record<string, unknown>) => request<T>("/api/toolbay/tools/publish", { method: "POST", body: JSON.stringify(body) }),
    queryAppTable: <T = unknown>(params: { slug: string | number; table: string | number }, query?: { where?: string; q?: string; sort?: string; limit?: number; offset?: number }) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}` + buildQuery(query), { method: "GET" }),
    readVersionFile: <T = unknown>(params: { slug: string | number; version: string | number }, query?: { path?: string }) => request<T>(`/api/v2/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/file` + buildQuery(query), { method: "GET" }),
    renameTool: <T = unknown>(params: { slug: string | number }, body: Record<string, unknown>) => request<T>(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}/rename`, { method: "POST", body: JSON.stringify(body) }),
    revokeVisitorGrant: <T = unknown>(params: { slugOrToolId: string | number }) => request<T>(`/api/toolbay/auth/grants/${encodeURIComponent(String(params.slugOrToolId))}`, { method: "DELETE" }),
    setAppKV: <T = unknown>(params: { slug: string | number; key: string | number }, body: Record<string, unknown>) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv/${encodeURIComponent(String(params.key))}`, { method: "PUT", body: JSON.stringify(body) }),
    updateAppRow: <T = unknown>(params: { slug: string | number; table: string | number; id: string | number }, body: Record<string, unknown>) => request<T>(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}/${encodeURIComponent(String(params.id))}`, { method: "PATCH", body: JSON.stringify(body) }),
    updateMe: <T = unknown>(body: Record<string, unknown>) => request<T>("/api/toolbay/me", { method: "PATCH", body: JSON.stringify(body) }),
    updateTool: <T = unknown>(params: { slug: string | number }, body: Record<string, unknown>) => request<T>(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}`, { method: "PATCH", body: JSON.stringify(body) }),
    updateWorkspace: <T = unknown>(params: { id: string | number }, body: Record<string, unknown>) => request<T>(`/api/toolbay/workspaces/${encodeURIComponent(String(params.id))}`, { method: "PATCH", body: JSON.stringify(body) }),
    updateWorkspaceQuota: <T = unknown>(params: { id: string | number }, body: Record<string, unknown>) => request<T>(`/api/toolbay/admin/workspaces/${encodeURIComponent(String(params.id))}/quota`, { method: "PATCH", body: JSON.stringify(body) }),
  };
}
