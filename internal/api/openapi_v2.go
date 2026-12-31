package api

import (
	"net/http"
	"strings"

	"github.com/Sivan757/toolbay/internal/config"
)

// BuildPlatformOpenAPIv2 produces the canonical OpenAPI 3.1.0 specification for ToolBay v2.0's
// control plane and unified /api/v2/* data/source/action endpoints.
func BuildPlatformOpenAPIv2(origin, version string) map[string]any {
	cleanOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
	if cleanOrigin == "" {
		cleanOrigin = "http://127.0.0.1:6080"
	}
	ver := strings.TrimSpace(version)
	if ver == "" {
		ver = config.AppVersion
	}
	if ver == "" {
		ver = "2.0.0"
	}

	op := func(id, summary, tag string, params []map[string]any, hasBody bool) map[string]any {
		m := map[string]any{
			"operationId": id,
			"summary":     summary,
			"tags":        []string{tag},
			"responses": map[string]any{
				"200": map[string]any{"description": "OK"},
			},
		}
		if len(params) > 0 {
			m["parameters"] = params
		}
		if hasBody {
			m["requestBody"] = map[string]any{
				"required": true,
				"content": map[string]any{
					"application/json": map[string]any{
						"schema": map[string]any{"type": "object"},
					},
				},
			}
		}
		return m
	}
	pathParam := func(name string) map[string]any {
		return map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string"}}
	}
	queryParam := func(name, typ string) map[string]any {
		return map[string]any{"name": name, "in": "query", "required": false, "schema": map[string]any{"type": typ}}
	}

	toolToggleProps := map[string]any{
		"strict_csp": map[string]any{
			"type":        "boolean",
			"description": "Enable strict Content-Security-Policy enforcement.",
		},
		"allow_external_cdn": map[string]any{
			"type":        "boolean",
			"default":     false,
			"description": "Allow loading external CDN assets in CSP.",
		},
		"cross_origin_isolated": map[string]any{
			"type":        "boolean",
			"default":     false,
			"description": "Emit Cross-Origin-Opener-Policy: same-origin and Cross-Origin-Embedder-Policy: require-corp for multithreaded WebAssembly (SharedArrayBuffer).",
		},
		"allow_microphone": map[string]any{
			"type":        "boolean",
			"default":     false,
			"description": "Allow sandbox pages to request browser microphone access (Permissions-Policy: microphone=(self)) on unlocked live responses.",
		},
	}
	opWithProps := func(id, summary, tag string, params []map[string]any, props map[string]any) map[string]any {
		m := op(id, summary, tag, params, true)
		m["requestBody"] = map[string]any{
			"required": true,
			"content": map[string]any{
				"application/json": map[string]any{
					"schema": map[string]any{
						"type":       "object",
						"properties": props,
					},
				},
			},
		}
		return m
	}

	paths := map[string]any{
		"/api/toolbay/health": map[string]any{
			"get": op("getHealth", "Health check", "public", nil, false),
		},
		"/api/toolbay/public/config": map[string]any{
			"get": op("getPublicConfig", "Public platform configuration", "public", nil, false),
		},
		"/api/toolbay/public/tools": map[string]any{
			"get": op("listPublicTools", "List public tools", "public", nil, false),
		},
		"/api/v2/openapi.json": map[string]any{
			"get": op("getPlatformOpenAPI", "Platform v2 OpenAPI 3.1 contract", "public", nil, false),
		},
		"/api/toolbay/auth/me": map[string]any{
			"get": op("getAuthMe", "Current authenticated actor", "auth", nil, false),
		},
		"/api/toolbay/me": map[string]any{
			"get":   op("getMe", "Current authenticated actor profile, quota, and workspaces", "auth", nil, false),
			"patch": opWithProps("updateMe", "Update current user's name, handle, and avatar_url", "auth", nil, map[string]any{
				"name":       map[string]any{"type": "string", "minLength": 1, "maxLength": 40},
				"handle":     map[string]any{"type": "string", "maxLength": 32},
				"avatar_url": map[string]any{"type": "string", "maxLength": 500},
			}),
		},
		"/api/toolbay/auth/grants": map[string]any{
			"get": op("listVisitorGrants", "List micro-apps authorized by the current user", "auth", nil, false),
		},
		"/api/toolbay/auth/grants/{slugOrToolId}": map[string]any{
			"delete": op("revokeVisitorGrant", "Revoke a remembered micro-app visitor grant", "auth", []map[string]any{pathParam("slugOrToolId")}, false),
		},
		"/api/toolbay/oauth/sandbox-info": map[string]any{
			"get": op("getSandboxOAuthInfo", "Get micro-app metadata, existing visitor grant status, and public visitor profile preview", "auth", []map[string]any{queryParam("slug", "string")}, false),
		},
		"/api/toolbay/oauth/sandbox-authorize": map[string]any{
			"post": opWithProps("authorizeSandboxVisitor", "Issue short-lived sandbox visitor auth code with optional scopes, remember, and silent flags", "auth", nil, map[string]any{
				"slug":     map[string]any{"type": "string"},
				"origin":   map[string]any{"type": "string"},
				"scopes":   map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": []string{"id", "profile"}}},
				"remember": map[string]any{"type": "boolean", "default": true},
				"silent":   map[string]any{"type": "boolean", "default": false},
			}),
		},
		"/api/toolbay/console/overview": map[string]any{
			"get": op("getConsoleOverview", "Creator console overview scoped by workspace_id", "console", []map[string]any{queryParam("days", "integer"), queryParam("workspace_id", "string")}, false),
		},
		"/api/toolbay/tools": map[string]any{
			"get": op("listTools", "List accessible tools", "tools", []map[string]any{queryParam("scope", "string"), queryParam("workspace_id", "string")}, false),
		},
		"/api/toolbay/tools/publish": map[string]any{
			"post": opWithProps("publishTool", "Publish a new micro-app or version", "tools", nil, toolToggleProps),
		},
		"/api/toolbay/tools/{slug}": map[string]any{
			"get":    op("getTool", "Get micro-app detail", "tools", []map[string]any{pathParam("slug")}, false),
			"patch":  opWithProps("updateTool", "Update micro-app settings", "tools", []map[string]any{pathParam("slug")}, toolToggleProps),
			"delete": op("deleteTool", "Delete micro-app", "tools", []map[string]any{pathParam("slug"), queryParam("force", "boolean")}, false),
		},
		"/api/toolbay/tools/{slug}/rename": map[string]any{
			"post": op("renameTool", "Rename micro-app slug with 301 redirect", "tools", []map[string]any{pathParam("slug")}, true),
		},
		"/api/toolbay/tools/{slug}/versions": map[string]any{
			"get": op("listToolVersions", "List micro-app versions", "tools", []map[string]any{pathParam("slug")}, false),
		},
		"/api/toolbay/tools/{slug}/versions/{version}/activate": map[string]any{
			"post": op("activateToolVersion", "Activate or rollback micro-app version", "tools", []map[string]any{pathParam("slug"), pathParam("version")}, false),
		},
		"/api/v2/tools/{slug}/versions/{version}/files": map[string]any{
			"get":  op("listVersionFiles", "List CAS source files for a version", "source", []map[string]any{pathParam("slug"), pathParam("version")}, false),
			"post": op("hotEditVersion", "Hot-edit CAS source files and publish v{N+1}", "source", []map[string]any{pathParam("slug"), pathParam("version")}, true),
		},
		"/api/v2/tools/{slug}/versions/{version}/file": map[string]any{
			"get": op("readVersionFile", "Read a single UTF-8 source file from CAS", "source", []map[string]any{pathParam("slug"), pathParam("version"), queryParam("path", "string")}, false),
		},
		"/api/v2/apps/{slug}/summary": map[string]any{
			"get": op("getAppDataSummary", "Get tables and KV summary", "data", []map[string]any{pathParam("slug")}, false),
		},
		"/api/v2/apps/{slug}/tables/{table}": map[string]any{
			"get":  op("queryAppTable", "Query table rows with SQLite json_extract pushdown", "data", []map[string]any{pathParam("slug"), pathParam("table"), queryParam("where", "string"), queryParam("q", "string"), queryParam("sort", "string"), queryParam("limit", "integer"), queryParam("offset", "integer")}, false),
			"post": op("addAppRow", "Insert a row into a virtual table", "data", []map[string]any{pathParam("slug"), pathParam("table")}, true),
		},
		"/api/v2/apps/{slug}/tables/{table}/{id}": map[string]any{
			"patch":  op("updateAppRow", "Update row with optimistic locking", "data", []map[string]any{pathParam("slug"), pathParam("table"), pathParam("id")}, true),
			"delete": op("deleteAppRow", "Delete row from virtual table", "data", []map[string]any{pathParam("slug"), pathParam("table"), pathParam("id")}, false),
		},
		"/api/v2/apps/{slug}/export/{table}": map[string]any{
			"get": op("exportAppTable", "Export virtual table as CSV or JSON", "data", []map[string]any{pathParam("slug"), pathParam("table"), queryParam("format", "string")}, false),
		},
		"/api/v2/apps/{slug}/kv": map[string]any{
			"get": op("listAppKV", "List all KV entries", "data", []map[string]any{pathParam("slug")}, false),
		},
		"/api/v2/apps/{slug}/kv/{key}": map[string]any{
			"get":    op("getAppKV", "Get single KV entry", "data", []map[string]any{pathParam("slug"), pathParam("key")}, false),
			"put":    op("setAppKV", "Upsert KV entry", "data", []map[string]any{pathParam("slug"), pathParam("key")}, true),
			"delete": op("deleteAppKV", "Delete KV entry", "data", []map[string]any{pathParam("slug"), pathParam("key")}, false),
		},
		"/api/v2/apps/{slug}/openapi.json": map[string]any{
			"get": op("getAppOpenAPI", "Per-app declarative OpenAPI 3.1 spec", "actions", []map[string]any{pathParam("slug")}, false),
		},
		"/api/v2/apps/{slug}/actions": map[string]any{
			"get": op("listAppActions", "List declared semantic actions", "actions", []map[string]any{pathParam("slug")}, false),
		},
		"/api/v2/apps/{slug}/actions/{action}": map[string]any{
			"post": op("invokeAppAction", "Invoke declared semantic action", "actions", []map[string]any{pathParam("slug"), pathParam("action")}, true),
		},
		"/api/toolbay/workspaces": map[string]any{
			"get":  op("listWorkspaces", "List workspaces", "workspaces", []map[string]any{queryParam("all", "boolean")}, false),
			"post": op("createWorkspace", "Create team workspace", "workspaces", nil, true),
		},
		"/api/toolbay/workspaces/{id}": map[string]any{
			"get":    op("getWorkspace", "Get workspace detail", "workspaces", []map[string]any{pathParam("id")}, false),
			"patch":  op("updateWorkspace", "Update workspace metadata", "workspaces", []map[string]any{pathParam("id")}, true),
			"delete": op("deleteWorkspace", "Delete team workspace", "workspaces", []map[string]any{pathParam("id")}, false),
		},
		"/api/v2/workspaces/{id}/storage": map[string]any{
			"get": op("getWorkspaceStorage", "Get workspace storage usage, quotas, app breakdown, and resource bindings", "workspaces", []map[string]any{pathParam("id")}, false),
		},
		"/api/toolbay/admin/workspaces/{id}/quota": map[string]any{
			"patch": op("updateWorkspaceQuota", "Update workspace quota overrides (Platform Admin)", "admin", []map[string]any{pathParam("id")}, true),
		},
		"/api/toolbay/connections": map[string]any{
			"get":  op("listConnections", "List reusable notification connections", "notifications", []map[string]any{queryParam("scope", "string"), queryParam("workspace_id", "string")}, false),
			"post": op("createConnection", "Create reusable notification connection (feishu_webhook / generic_webhook with raw_event)", "notifications", nil, true),
		},
		"/api/toolbay/tokens": map[string]any{
			"get":  op("listTokens", "List API tokens", "tokens", []map[string]any{queryParam("all", "boolean")}, false),
			"post": op("createToken", "Create scoped API token", "tokens", nil, true),
		},
	}

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "ToolBay Control Plane & App Data API v2",
			"version":     ver,
			"description": "Single-source OpenAPI 3.1 contract driving ToolBay v2.0 Web Studio and CLI clients.",
		},
		"servers": []map[string]any{
			{"url": cleanOrigin},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT or tb_... API Token",
				},
			},
		},
		"paths": paths,
	}
}

var _ = http.StatusOK
