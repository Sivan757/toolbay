// Code generated from openapi.v2.json by scripts/gen-api-clients.mjs. DO NOT EDIT.
export const OPENAPI_V2_VERSION = "2.0.0";

export const API_V2_OPERATIONS = Object.freeze({
  activateToolVersion: Object.freeze({ method: "POST", path: "/api/toolbay/tools/{slug}/versions/{version}/activate" }),
  addAppRow: Object.freeze({ method: "POST", path: "/api/v2/apps/{slug}/tables/{table}" }),
  createConnection: Object.freeze({ method: "POST", path: "/api/toolbay/connections" }),
  createToken: Object.freeze({ method: "POST", path: "/api/toolbay/tokens" }),
  createWorkspace: Object.freeze({ method: "POST", path: "/api/toolbay/workspaces" }),
  deleteAppKV: Object.freeze({ method: "DELETE", path: "/api/v2/apps/{slug}/kv/{key}" }),
  deleteAppRow: Object.freeze({ method: "DELETE", path: "/api/v2/apps/{slug}/tables/{table}/{id}" }),
  deleteTool: Object.freeze({ method: "DELETE", path: "/api/toolbay/tools/{slug}" }),
  deleteWorkspace: Object.freeze({ method: "DELETE", path: "/api/toolbay/workspaces/{id}" }),
  exportAppTable: Object.freeze({ method: "GET", path: "/api/v2/apps/{slug}/export/{table}" }),
  getAppDataSummary: Object.freeze({ method: "GET", path: "/api/v2/apps/{slug}/summary" }),
  getAppKV: Object.freeze({ method: "GET", path: "/api/v2/apps/{slug}/kv/{key}" }),
  getAppOpenAPI: Object.freeze({ method: "GET", path: "/api/v2/apps/{slug}/openapi.json" }),
  getAuthMe: Object.freeze({ method: "GET", path: "/api/toolbay/auth/me" }),
  getConsoleOverview: Object.freeze({ method: "GET", path: "/api/toolbay/console/overview" }),
  getHealth: Object.freeze({ method: "GET", path: "/api/toolbay/health" }),
  getPlatformOpenAPI: Object.freeze({ method: "GET", path: "/api/v2/openapi.json" }),
  getPublicConfig: Object.freeze({ method: "GET", path: "/api/toolbay/public/config" }),
  getTool: Object.freeze({ method: "GET", path: "/api/toolbay/tools/{slug}" }),
  getWorkspace: Object.freeze({ method: "GET", path: "/api/toolbay/workspaces/{id}" }),
  getWorkspaceStorage: Object.freeze({ method: "GET", path: "/api/v2/workspaces/{id}/storage" }),
  hotEditVersion: Object.freeze({ method: "POST", path: "/api/v2/tools/{slug}/versions/{version}/files" }),
  invokeAppAction: Object.freeze({ method: "POST", path: "/api/v2/apps/{slug}/actions/{action}" }),
  listAppActions: Object.freeze({ method: "GET", path: "/api/v2/apps/{slug}/actions" }),
  listAppKV: Object.freeze({ method: "GET", path: "/api/v2/apps/{slug}/kv" }),
  listConnections: Object.freeze({ method: "GET", path: "/api/toolbay/connections" }),
  listPublicTools: Object.freeze({ method: "GET", path: "/api/toolbay/public/tools" }),
  listTokens: Object.freeze({ method: "GET", path: "/api/toolbay/tokens" }),
  listTools: Object.freeze({ method: "GET", path: "/api/toolbay/tools" }),
  listToolVersions: Object.freeze({ method: "GET", path: "/api/toolbay/tools/{slug}/versions" }),
  listVersionFiles: Object.freeze({ method: "GET", path: "/api/v2/tools/{slug}/versions/{version}/files" }),
  listWorkspaces: Object.freeze({ method: "GET", path: "/api/toolbay/workspaces" }),
  publishTool: Object.freeze({ method: "POST", path: "/api/toolbay/tools/publish" }),
  queryAppTable: Object.freeze({ method: "GET", path: "/api/v2/apps/{slug}/tables/{table}" }),
  readVersionFile: Object.freeze({ method: "GET", path: "/api/v2/tools/{slug}/versions/{version}/file" }),
  renameTool: Object.freeze({ method: "POST", path: "/api/toolbay/tools/{slug}/rename" }),
  setAppKV: Object.freeze({ method: "PUT", path: "/api/v2/apps/{slug}/kv/{key}" }),
  updateAppRow: Object.freeze({ method: "PATCH", path: "/api/v2/apps/{slug}/tables/{table}/{id}" }),
  updateTool: Object.freeze({ method: "PATCH", path: "/api/toolbay/tools/{slug}" }),
  updateWorkspace: Object.freeze({ method: "PATCH", path: "/api/toolbay/workspaces/{id}" }),
  updateWorkspaceQuota: Object.freeze({ method: "PATCH", path: "/api/toolbay/admin/workspaces/{id}/quota" }),
});

function buildQuery(query) {
  if (!query || typeof query !== 'object') return '';
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && String(v) !== '') sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? `?${s}` : '';
}

export function createGeneratedCLIMethods(requestFn) {
  return {
    activateToolVersion(params) { return requestFn(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/activate`, { method: "POST" }); },
    addAppRow(params, body) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}`, { method: "POST", body: JSON.stringify(body) }); },
    createConnection(body) { return requestFn("/api/toolbay/connections", { method: "POST", body: JSON.stringify(body) }); },
    createToken(body) { return requestFn("/api/toolbay/tokens", { method: "POST", body: JSON.stringify(body) }); },
    createWorkspace(body) { return requestFn("/api/toolbay/workspaces", { method: "POST", body: JSON.stringify(body) }); },
    deleteAppKV(params) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv/${encodeURIComponent(String(params.key))}`, { method: "DELETE" }); },
    deleteAppRow(params) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}/${encodeURIComponent(String(params.id))}`, { method: "DELETE" }); },
    deleteTool(params, query) { return requestFn(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}` + buildQuery(query), { method: "DELETE" }); },
    deleteWorkspace(params) { return requestFn(`/api/toolbay/workspaces/${encodeURIComponent(String(params.id))}`, { method: "DELETE" }); },
    exportAppTable(params, query) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/export/${encodeURIComponent(String(params.table))}` + buildQuery(query), { method: "GET" }); },
    getAppDataSummary(params) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/summary`, { method: "GET" }); },
    getAppKV(params) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv/${encodeURIComponent(String(params.key))}`, { method: "GET" }); },
    getAppOpenAPI(params) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/openapi.json`, { method: "GET" }); },
    getAuthMe() { return requestFn("/api/toolbay/auth/me", { method: "GET" }); },
    getConsoleOverview(query) { return requestFn("/api/toolbay/console/overview" + buildQuery(query), { method: "GET" }); },
    getHealth() { return requestFn("/api/toolbay/health", { method: "GET" }); },
    getPlatformOpenAPI() { return requestFn("/api/v2/openapi.json", { method: "GET" }); },
    getPublicConfig() { return requestFn("/api/toolbay/public/config", { method: "GET" }); },
    getTool(params) { return requestFn(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}`, { method: "GET" }); },
    getWorkspace(params) { return requestFn(`/api/toolbay/workspaces/${encodeURIComponent(String(params.id))}`, { method: "GET" }); },
    getWorkspaceStorage(params) { return requestFn(`/api/v2/workspaces/${encodeURIComponent(String(params.id))}/storage`, { method: "GET" }); },
    hotEditVersion(params, body) { return requestFn(`/api/v2/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/files`, { method: "POST", body: JSON.stringify(body) }); },
    invokeAppAction(params, body) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/actions/${encodeURIComponent(String(params.action))}`, { method: "POST", body: JSON.stringify(body) }); },
    listAppActions(params) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/actions`, { method: "GET" }); },
    listAppKV(params) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv`, { method: "GET" }); },
    listConnections(query) { return requestFn("/api/toolbay/connections" + buildQuery(query), { method: "GET" }); },
    listPublicTools() { return requestFn("/api/toolbay/public/tools", { method: "GET" }); },
    listTokens() { return requestFn("/api/toolbay/tokens", { method: "GET" }); },
    listTools(query) { return requestFn("/api/toolbay/tools" + buildQuery(query), { method: "GET" }); },
    listToolVersions(params) { return requestFn(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}/versions`, { method: "GET" }); },
    listVersionFiles(params) { return requestFn(`/api/v2/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/files`, { method: "GET" }); },
    listWorkspaces(query) { return requestFn("/api/toolbay/workspaces" + buildQuery(query), { method: "GET" }); },
    publishTool(body) { return requestFn("/api/toolbay/tools/publish", { method: "POST", body: JSON.stringify(body) }); },
    queryAppTable(params, query) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}` + buildQuery(query), { method: "GET" }); },
    readVersionFile(params, query) { return requestFn(`/api/v2/tools/${encodeURIComponent(String(params.slug))}/versions/${encodeURIComponent(String(params.version))}/file` + buildQuery(query), { method: "GET" }); },
    renameTool(params, body) { return requestFn(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}/rename`, { method: "POST", body: JSON.stringify(body) }); },
    setAppKV(params, body) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/kv/${encodeURIComponent(String(params.key))}`, { method: "PUT", body: JSON.stringify(body) }); },
    updateAppRow(params, body) { return requestFn(`/api/v2/apps/${encodeURIComponent(String(params.slug))}/tables/${encodeURIComponent(String(params.table))}/${encodeURIComponent(String(params.id))}`, { method: "PATCH", body: JSON.stringify(body) }); },
    updateTool(params, body) { return requestFn(`/api/toolbay/tools/${encodeURIComponent(String(params.slug))}`, { method: "PATCH", body: JSON.stringify(body) }); },
    updateWorkspace(params, body) { return requestFn(`/api/toolbay/workspaces/${encodeURIComponent(String(params.id))}`, { method: "PATCH", body: JSON.stringify(body) }); },
    updateWorkspaceQuota(params, body) { return requestFn(`/api/toolbay/admin/workspaces/${encodeURIComponent(String(params.id))}/quota`, { method: "PATCH", body: JSON.stringify(body) }); },
  };
}
