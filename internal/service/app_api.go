package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/schema"
)

// MaxAppAPISpecBytes limits the serialized size of a tool's declarative API manifest (128 KiB).
const MaxAppAPISpecBytes = 128 * 1024

var (
	actionNameRegex   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	htmlAPISpecTagRe  = regexp.MustCompile(`(?is)<script\b[^>]*\btype\s*=\s*["']application/toolbay-api\+json["'][^>]*>([\s\S]*?)</script>`)
	validActionKinds  = map[string]struct{}{
		"list_rows":  {},
		"get_row":    {},
		"create_row": {},
		"update_row": {},
		"delete_row": {},
		"get_kv":     {},
		"set_kv":     {},
		"script":     {},
	}
	validParamTypes = map[string]struct{}{
		"string":  {},
		"number":  {},
		"integer": {},
		"boolean": {},
		"object":  {},
		"array":   {},
	}
)

// AppActionParam describes a single typed parameter for a declarative micro-app action.
type AppActionParam struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Enum        []any  `json:"enum,omitempty"`
	Default     any    `json:"default,omitempty"`
}

// AppActionSpec defines one declarative semantic action backed by ToolBay tables, KV, or sandbox scripts.
type AppActionSpec struct {
	Name                 string           `json:"name"`
	Title                string           `json:"title,omitempty"`
	Description          string           `json:"description,omitempty"`
	Kind                 string           `json:"kind"`
	Table                string           `json:"table,omitempty"`
	Key                  string           `json:"key,omitempty"`
	IDParam              string           `json:"id_param,omitempty"`
	Defaults             map[string]any   `json:"defaults,omitempty"`
	Fixed                map[string]any   `json:"fixed,omitempty"`
	Expect               map[string]any   `json:"expect,omitempty"`
	AllowExpectedUpdated bool             `json:"allow_expected_updated,omitempty"`
	Params               []AppActionParam `json:"params,omitempty"`
	InputSchema          map[string]any   `json:"input_schema,omitempty"`
	// Phase 1/3 script action fields (when Kind == "script"):
	Function       string   `json:"function,omitempty"`
	Script         string   `json:"script,omitempty"`
	ReadOnly       bool     `json:"read_only,omitempty"`
	AllowedHosts   []string `json:"allowed_hosts,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	MemoryLimitMB  int      `json:"memory_limit_mb,omitempty"`
}

// MCPGatewayUpstream declares one remote Streamable HTTP MCP upstream bound via a ToolBay connection.
type MCPGatewayUpstream struct {
	Name       string   `json:"name"`
	Connection string   `json:"connection"`
	Prefix     string   `json:"prefix,omitempty"`
	AllowTools []string `json:"allow_tools,omitempty"`
	DenyTools  []string `json:"deny_tools,omitempty"`
	Enabled    *bool    `json:"enabled,omitempty"`
}

// MCPGatewaySpec configures optional dynamic Streamable HTTP MCP aggregation for /mcp/{slug}.
type MCPGatewaySpec struct {
	Enabled      bool                 `json:"enabled"`
	ListFunction string               `json:"list_function,omitempty"`
	CallFunction string               `json:"call_function,omitempty"`
	Upstreams    []MCPGatewayUpstream `json:"upstreams,omitempty"`
}

// AppAPISpec holds a micro-app's declarative API manifest.
type AppAPISpec struct {
	Version     string          `json:"version,omitempty"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	Actions     []AppActionSpec `json:"actions"`
	MCPGateway  *MCPGatewaySpec `json:"mcp_gateway,omitempty"`
}

// ScriptActionRequest describes a `kind: "script"` action invocation handed to the sandbox functions runtime.
type ScriptActionRequest struct {
	ToolRec    *core.Record
	Action     AppActionSpec
	Input      map[string]any
	Actor      *auth.Actor
	ActorLabel string
}

// ScriptActionExecutor executes a `kind: "script"` action and returns a JSON-serializable map.
type ScriptActionExecutor func(ctx context.Context, req ScriptActionRequest) (map[string]any, error)

// IsReadOnlyActionKind reports whether an action kind only performs reads.
func IsReadOnlyActionKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "list_rows", "get_row", "get_kv":
		return true
	default:
		return false
	}
}

// IsReadOnlyAction reports whether a specific AppActionSpec only performs reads (including read_only script actions).
func IsReadOnlyAction(action AppActionSpec) bool {
	if IsReadOnlyActionKind(action.Kind) {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(action.Kind), "script") && action.ReadOnly
}

// ExtractAPISpecFromHTML extracts an embedded <script type="application/toolbay-api+json"> manifest.
func ExtractAPISpecFromHTML(html []byte) (string, bool) {
	if len(html) == 0 {
		return "", false
	}
	matches := htmlAPISpecTagRe.FindSubmatch(html)
	if len(matches) < 2 {
		return "", false
	}
	content := strings.TrimSpace(string(matches[1]))
	if content == "" {
		return "", false
	}
	return content, true
}

// ValidateAndNormalizeAppAPISpec validates a declarative app API JSON manifest and returns the normalized spec and JSON.
func ValidateAndNormalizeAppAPISpec(rawJSON string) (*AppAPISpec, string, error) {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return nil, "", fmt.Errorf("%w: api_spec cannot be empty", ErrValidation)
	}
	if len(trimmed) > MaxAppAPISpecBytes {
		return nil, "", fmt.Errorf("%w: api_spec exceeds maximum size of %d bytes", ErrValidation, MaxAppAPISpecBytes)
	}

	var spec AppAPISpec
	if err := json.Unmarshal([]byte(trimmed), &spec); err != nil {
		return nil, "", fmt.Errorf("%w: invalid api_spec JSON: %v", ErrValidation, err)
	}
	if spec.Actions == nil {
		return nil, "", fmt.Errorf("%w: api_spec must include an actions array", ErrValidation)
	}

	spec.Version = strings.TrimSpace(spec.Version)
	if spec.Version == "" {
		spec.Version = "1"
	}
	spec.Title = strings.TrimSpace(spec.Title)
	spec.Description = strings.TrimSpace(spec.Description)

	seenActions := make(map[string]struct{}, len(spec.Actions))
	for i := range spec.Actions {
		a := &spec.Actions[i]
		a.Name = strings.TrimSpace(a.Name)
		if !actionNameRegex.MatchString(a.Name) {
			return nil, "", fmt.Errorf("%w: invalid action name %q (must match ^[a-z][a-z0-9_]{0,63}$)", ErrValidation, a.Name)
		}
		if _, dup := seenActions[a.Name]; dup {
			return nil, "", fmt.Errorf("%w: duplicate action name %q", ErrValidation, a.Name)
		}
		seenActions[a.Name] = struct{}{}

		a.Title = strings.TrimSpace(a.Title)
		a.Description = strings.TrimSpace(a.Description)
		a.Kind = strings.ToLower(strings.TrimSpace(a.Kind))
		if _, ok := validActionKinds[a.Kind]; !ok {
			return nil, "", fmt.Errorf("%w: action %q has unsupported kind %q", ErrValidation, a.Name, a.Kind)
		}

		switch a.Kind {
		case "list_rows", "get_row", "create_row", "update_row", "delete_row":
			tbl, err := validateName(a.Table, "table")
			if err != nil {
				return nil, "", fmt.Errorf("%w: action %q %v", ErrValidation, a.Name, err)
			}
			a.Table = tbl
		case "get_kv", "set_kv":
			a.Table = ""
			if strings.TrimSpace(a.Key) != "" {
				k, err := validateName(a.Key, "key")
				if err != nil {
					return nil, "", fmt.Errorf("%w: action %q %v", ErrValidation, a.Name, err)
				}
				a.Key = k
			}
		case "script":
			a.Table = ""
			a.Key = ""
			a.Function = strings.TrimSpace(a.Function)
			a.Script = strings.TrimSpace(a.Script)
			if a.Function == "" && a.Script == "" {
				return nil, "", fmt.Errorf("%w: script action %q must specify either function or script", ErrValidation, a.Name)
			}
			if a.Function != "" && a.Script != "" {
				return nil, "", fmt.Errorf("%w: script action %q cannot specify both function and script", ErrValidation, a.Name)
			}
			if len(a.Script) > 32768 {
				return nil, "", fmt.Errorf("%w: script action %q inline script exceeds 32 KiB", ErrValidation, a.Name)
			}
			if a.TimeoutSeconds < 0 || a.TimeoutSeconds > 60 {
				return nil, "", fmt.Errorf("%w: script action %q timeout_seconds must be between 0 and 60", ErrValidation, a.Name)
			}
			if a.MemoryLimitMB < 0 || a.MemoryLimitMB > 64 {
				return nil, "", fmt.Errorf("%w: script action %q memory_limit_mb must be between 0 and 64", ErrValidation, a.Name)
			}
			if len(a.AllowedHosts) > 10 {
				return nil, "", fmt.Errorf("%w: script action %q allowed_hosts cannot exceed 10 entries", ErrValidation, a.Name)
			}
			for hi, rawH := range a.AllowedHosts {
				h := strings.ToLower(strings.TrimRight(strings.TrimSpace(rawH), "."))
				if h == "" || strings.ContainsAny(h, "/*?#\\ \t") {
					return nil, "", fmt.Errorf("%w: script action %q has invalid allowed_hosts entry %q", ErrValidation, a.Name, rawH)
				}
				a.AllowedHosts[hi] = h
			}
		}

		if a.Kind == "get_row" || a.Kind == "update_row" || a.Kind == "delete_row" {
			idParam := strings.TrimSpace(a.IDParam)
			if idParam == "" {
				idParam = "id"
			} else {
				validated, err := validateName(idParam, "id_param")
				if err != nil {
					return nil, "", fmt.Errorf("%w: action %q %v", ErrValidation, a.Name, err)
				}
				idParam = validated
			}
			a.IDParam = idParam
		}

		seenParams := make(map[string]struct{}, len(a.Params))
		for j := range a.Params {
			p := &a.Params[j]
			pName, err := validateName(p.Name, "param")
			if err != nil {
				return nil, "", fmt.Errorf("%w: action %q %v", ErrValidation, a.Name, err)
			}
			if _, dup := seenParams[pName]; dup {
				return nil, "", fmt.Errorf("%w: action %q has duplicate param %q", ErrValidation, a.Name, pName)
			}
			seenParams[pName] = struct{}{}
			p.Name = pName
			p.Type = strings.ToLower(strings.TrimSpace(p.Type))
			if _, ok := validParamTypes[p.Type]; !ok {
				return nil, "", fmt.Errorf("%w: action %q param %q has unsupported type %q", ErrValidation, a.Name, pName, p.Type)
			}
			p.Description = strings.TrimSpace(p.Description)
		}

		if len(a.InputSchema) > 0 {
			if err := validateInputSchemaObject(a.Name, a.InputSchema); err != nil {
				return nil, "", err
			}
		}
	}

	if spec.MCPGateway != nil {
		spec.MCPGateway.ListFunction = strings.TrimSpace(spec.MCPGateway.ListFunction)
		spec.MCPGateway.CallFunction = strings.TrimSpace(spec.MCPGateway.CallFunction)
		if len(spec.MCPGateway.Upstreams) > 20 {
			return nil, "", fmt.Errorf("%w: mcp_gateway.upstreams cannot exceed 20 entries", ErrValidation)
		}
		seenUpstream := make(map[string]struct{}, len(spec.MCPGateway.Upstreams))
		for i := range spec.MCPGateway.Upstreams {
			up := &spec.MCPGateway.Upstreams[i]
			up.Name = strings.TrimSpace(up.Name)
			up.Connection = strings.TrimSpace(up.Connection)
			up.Prefix = strings.TrimSpace(up.Prefix)
			if up.Name == "" || len(up.Name) > 64 {
				return nil, "", fmt.Errorf("%w: mcp_gateway upstream name must be 1-64 characters", ErrValidation)
			}
			if _, dup := seenUpstream[up.Name]; dup {
				return nil, "", fmt.Errorf("%w: duplicate mcp_gateway upstream name %q", ErrValidation, up.Name)
			}
			seenUpstream[up.Name] = struct{}{}
			if up.Connection == "" {
				return nil, "", fmt.Errorf("%w: mcp_gateway upstream %q must specify connection", ErrValidation, up.Name)
			}
		}
	}

	normBytes, err := json.Marshal(spec)
	if err != nil {
		return nil, "", fmt.Errorf("%w: failed to serialize api_spec: %v", ErrValidation, err)
	}
	if len(normBytes) > MaxAppAPISpecBytes {
		return nil, "", fmt.Errorf("%w: normalized api_spec exceeds maximum size of %d bytes", ErrValidation, MaxAppAPISpecBytes)
	}
	return &spec, string(normBytes), nil
}

func validateInputSchemaObject(actionName string, schemaMap map[string]any) error {
	if rawType, ok := schemaMap["type"]; ok {
		s, okStr := rawType.(string)
		if !okStr || strings.ToLower(strings.TrimSpace(s)) != "object" {
			return fmt.Errorf("%w: action %q input_schema.type must be \"object\"", ErrValidation, actionName)
		}
	} else {
		schemaMap["type"] = "object"
	}
	if rawProps, ok := schemaMap["properties"]; ok && rawProps != nil {
		props, okMap := rawProps.(map[string]any)
		if !okMap {
			return fmt.Errorf("%w: action %q input_schema.properties must be an object", ErrValidation, actionName)
		}
		for k, v := range props {
			if _, err := validateName(k, "input_schema property"); err != nil {
				return fmt.Errorf("%w: action %q %v", ErrValidation, actionName, err)
			}
			propMap, okProp := v.(map[string]any)
			if !okProp {
				return fmt.Errorf("%w: action %q property %q schema must be an object", ErrValidation, actionName, k)
			}
			if rawT, hasT := propMap["type"]; hasT {
				ts, okStr := rawT.(string)
				if !okStr {
					return fmt.Errorf("%w: action %q property %q type must be a string", ErrValidation, actionName, k)
				}
				if _, valid := validParamTypes[strings.ToLower(strings.TrimSpace(ts))]; !valid {
					return fmt.Errorf("%w: action %q property %q has unsupported type %q", ErrValidation, actionName, k, ts)
				}
			}
		}
	}
	if rawReq, ok := schemaMap["required"]; ok && rawReq != nil {
		switch req := rawReq.(type) {
		case []any:
			for _, item := range req {
				if _, okStr := item.(string); !okStr {
					return fmt.Errorf("%w: action %q input_schema.required must contain strings", ErrValidation, actionName)
				}
			}
		case []string:
		default:
			return fmt.Errorf("%w: action %q input_schema.required must be an array of strings", ErrValidation, actionName)
		}
	}
	return nil
}

// ActionInputSchema returns a JSON Schema object describing the input parameters for action.
func ActionInputSchema(action AppActionSpec) map[string]any {
	if len(action.InputSchema) > 0 {
		out := cloneMap(action.InputSchema)
		if _, ok := out["type"]; !ok {
			out["type"] = "object"
		}
		if _, ok := out["properties"]; !ok {
			out["properties"] = map[string]any{}
		}
		return out
	}

	props := make(map[string]any)
	required := make([]string, 0)
	seen := make(map[string]struct{})

	for _, p := range action.Params {
		prop := map[string]any{"type": p.Type}
		if p.Description != "" {
			prop["description"] = p.Description
		}
		if len(p.Enum) > 0 {
			prop["enum"] = p.Enum
		}
		if p.Default != nil {
			prop["default"] = p.Default
		}
		props[p.Name] = prop
		seen[p.Name] = struct{}{}
		if p.Required {
			required = append(required, p.Name)
		}
	}

	// Ensure essential structural params are represented when not explicitly listed.
	switch action.Kind {
	case "get_row", "delete_row", "update_row":
		idParam := action.IDParam
		if idParam == "" {
			idParam = "id"
		}
		if _, ok := seen[idParam]; !ok {
			props[idParam] = map[string]any{"type": "string", "description": "Target row ID"}
			required = append(required, idParam)
		}
		if action.Kind == "update_row" && action.AllowExpectedUpdated {
			if _, ok := seen["expected_updated"]; !ok {
				props["expected_updated"] = map[string]any{"type": "string", "description": "Optional optimistic concurrency updated timestamp"}
			}
		}
	case "list_rows":
		if _, ok := seen["q"]; !ok {
			props["q"] = map[string]any{"type": "string", "description": "Case-insensitive search substring"}
		}
		if _, ok := seen["sort"]; !ok {
			props["sort"] = map[string]any{"type": "string", "enum": []any{"-created", "created", "-updated", "updated"}}
		}
		if _, ok := seen["limit"]; !ok {
			props["limit"] = map[string]any{"type": "integer"}
		}
		if _, ok := seen["offset"]; !ok {
			props["offset"] = map[string]any{"type": "integer"}
		}
	case "get_kv":
		if action.Key == "" {
			if _, ok := seen["key"]; !ok {
				props["key"] = map[string]any{"type": "string", "description": "KV key name"}
				required = append(required, "key")
			}
		}
	case "set_kv":
		if action.Key == "" {
			if _, ok := seen["key"]; !ok {
				props["key"] = map[string]any{"type": "string", "description": "KV key name"}
				required = append(required, "key")
			}
		}
		if len(action.Params) == 0 {
			if _, ok := seen["value"]; !ok {
				props["value"] = map[string]any{"description": "JSON value to store"}
				required = append(required, "value")
			}
		}
	}

	schemaObj := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		schemaObj["required"] = required
	}
	return schemaObj
}

func (s *RuntimeDataService) resolvePublishAPISpec(in PublishInput, ingest *cas.IngestResult) (string, bool, error) {
	if raw := strings.TrimSpace(in.APISpecRaw); raw != "" {
		if raw == "null" {
			return "", true, nil
		}
		_, norm, err := ValidateAndNormalizeAppAPISpec(raw)
		if err != nil {
			return "", false, err
		}
		return norm, true, nil
	}

	if ingest == nil {
		return "", false, nil
	}

	if len(in.ZIPBytes) > 0 {
		if entry, ok := ingest.Manifest["toolbay.api.json"]; ok {
			rawBytes, err := s.cas.GetBytes(entry.Hash)
			if err != nil {
				return "", false, fmt.Errorf("failed to read toolbay.api.json from bundle: %w", err)
			}
			_, norm, err := ValidateAndNormalizeAppAPISpec(string(rawBytes))
			if err != nil {
				return "", false, fmt.Errorf("invalid toolbay.api.json: %w", err)
			}
			return norm, true, nil
		}
		if entryHTML, ok := ingest.TextBlobs[ingest.EntryFile]; ok {
			if extracted, found := ExtractAPISpecFromHTML(entryHTML); found {
				_, norm, err := ValidateAndNormalizeAppAPISpec(extracted)
				if err != nil {
					return "", false, fmt.Errorf("invalid <script type=\"application/toolbay-api+json\"> in %s: %w", ingest.EntryFile, err)
				}
				return norm, true, nil
			}
		}
		return "", false, nil
	}

	if len(in.HTMLBytes) > 0 {
		if extracted, found := ExtractAPISpecFromHTML(in.HTMLBytes); found {
			_, norm, err := ValidateAndNormalizeAppAPISpec(extracted)
			if err != nil {
				return "", false, fmt.Errorf("invalid <script type=\"application/toolbay-api+json\">: %w", err)
			}
			return norm, true, nil
		}
	}
	return "", false, nil
}

// GetAppAPISpec loads and parses the declarative API manifest for a tool.
func (s *RuntimeDataService) GetAppAPISpec(slug string) (*AppAPISpec, string, error) {
	rec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, "", err
	}
	raw := strings.TrimSpace(rec.GetString("api_spec"))
	if raw == "" {
		return nil, "", nil
	}
	spec, norm, err := ValidateAndNormalizeAppAPISpec(raw)
	if err != nil {
		return nil, "", err
	}
	return spec, norm, nil
}

// SetAppAPISpec validates and persists (or clears when rawJSON is empty) a tool's declarative API manifest.
func (s *RuntimeDataService) SetAppAPISpec(slug, rawJSON string) (*AppAPISpec, string, error) {
	rec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, "", err
	}
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" || trimmed == "null" {
		rec.Set("api_spec", "")
		if err := s.app.Save(rec); err != nil {
			return nil, "", err
		}
		s.svc.BumpCatalogVersion()
		return nil, "", nil
	}

	spec, norm, err := ValidateAndNormalizeAppAPISpec(trimmed)
	if err != nil {
		return nil, "", err
	}
	rec.Set("api_spec", norm)
	if err := s.app.Save(rec); err != nil {
		return nil, "", err
	}
	s.svc.BumpCatalogVersion()
	return spec, norm, nil
}

// ListAppActions returns the tool's normalized API spec with resolved input schemas per action.
func (s *RuntimeDataService) ListAppActions(slug string) (*AppAPISpec, error) {
	spec, _, err := s.GetAppAPISpec(slug)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return &AppAPISpec{Version: "1", Actions: []AppActionSpec{}}, nil
	}
	out := *spec
	out.Actions = make([]AppActionSpec, len(spec.Actions))
	for i, a := range spec.Actions {
		a.InputSchema = ActionInputSchema(a)
		out.Actions[i] = a
	}
	return &out, nil
}

// GetAppAction looks up one declarative action on a tool.
func (s *RuntimeDataService) GetAppAction(slug, actionName string) (*AppActionSpec, error) {
	spec, _, err := s.GetAppAPISpec(slug)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return nil, fmt.Errorf("%w: app %q has no api_spec configured", sql.ErrNoRows, slug)
	}
	target := strings.TrimSpace(actionName)
	for i := range spec.Actions {
		if spec.Actions[i].Name == target {
			a := spec.Actions[i]
			return &a, nil
		}
	}
	return nil, fmt.Errorf("%w: action %q not found", sql.ErrNoRows, actionName)
}

// ExecuteAppAction validates caller input against the declarative action and executes it atomically.
func (s *RuntimeDataService) ExecuteAppAction(slug, actionName string, rawInput map[string]any, actor string) (map[string]any, error) {
	return s.ExecuteAppActionWithContext(context.Background(), slug, actionName, rawInput, nil, actor)
}

// ExecuteAppActionWithContext validates caller input and executes a declarative CRUD or script action with context.
func (s *RuntimeDataService) ExecuteAppActionWithContext(ctx context.Context, slug, actionName string, rawInput map[string]any, authActor *auth.Actor, actor string) (map[string]any, error) {
	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	rawSpec := strings.TrimSpace(toolRec.GetString("api_spec"))
	if rawSpec == "" {
		return nil, fmt.Errorf("%w: app %q has no api_spec configured", sql.ErrNoRows, normSlug)
	}
	spec, _, err := ValidateAndNormalizeAppAPISpec(rawSpec)
	if err != nil {
		return nil, err
	}

	var action *AppActionSpec
	targetName := strings.TrimSpace(actionName)
	for i := range spec.Actions {
		if spec.Actions[i].Name == targetName {
			a := spec.Actions[i]
			action = &a
			break
		}
	}
	if action == nil {
		return nil, fmt.Errorf("%w: action %q not found", sql.ErrNoRows, actionName)
	}

	input, err := validateAndApplyActionInput(*action, rawInput)
	if err != nil {
		return nil, err
	}

	var result map[string]any
	switch action.Kind {
	case "list_rows":
		opts := buildListRowsOptions(*action, input)
		rows, total, qErr := s.QueryRows(normSlug, action.Table, opts)
		if qErr != nil {
			return nil, qErr
		}
		result = map[string]any{
			"action": action.Name,
			"kind":   action.Kind,
			"table":  action.Table,
			"rows":   rows,
			"total":  total,
		}

	case "get_row":
		idParam := action.IDParam
		if idParam == "" {
			idParam = "id"
		}
		rowID, ok := input[idParam].(string)
		if !ok || strings.TrimSpace(rowID) == "" {
			return nil, fmt.Errorf("%w: parameter %q is required", ErrValidation, idParam)
		}
		rec, fErr := s.app.FindFirstRecordByFilter(
			schema.ColRows,
			"id = {:id} && tool_slug = {:slug} && table_name = {:tbl}",
			dbx.Params{"id": strings.TrimSpace(rowID), "slug": normSlug, "tbl": action.Table},
		)
		if fErr != nil {
			return nil, fErr
		}
		dto := recordToRowDTO(rec)
		if len(action.Fixed) > 0 {
			if err := verifyRowExpectations(dto.Data, action.Fixed); err != nil {
				return nil, sql.ErrNoRows
			}
		}
		result = map[string]any{
			"action": action.Name,
			"kind":   action.Kind,
			"table":  action.Table,
			"row":    dto,
		}

	case "create_row":
		data := make(map[string]any)
		for k, v := range action.Defaults {
			data[k] = v
		}
		for k, v := range input {
			data[k] = v
		}
		for k, v := range action.Fixed {
			data[k] = v
		}
		row, aErr := s.AddRow(normSlug, action.Table, data, actor)
		if aErr != nil {
			return nil, aErr
		}
		result = map[string]any{
			"action": action.Name,
			"kind":   action.Kind,
			"table":  action.Table,
			"row":    row,
		}

	case "update_row":
		idParam := action.IDParam
		if idParam == "" {
			idParam = "id"
		}
		rowID, ok := input[idParam].(string)
		if !ok || strings.TrimSpace(rowID) == "" {
			return nil, fmt.Errorf("%w: parameter %q is required", ErrValidation, idParam)
		}
		var expectedUpdated string
		if rawEU, hasEU := input["expected_updated"]; hasEU && rawEU != nil {
			sEU, okStr := rawEU.(string)
			if !okStr {
				return nil, fmt.Errorf("%w: expected_updated must be a string", ErrValidation)
			}
			expectedUpdated = sEU
		}

		patch := make(map[string]any)
		for k, v := range action.Defaults {
			patch[k] = v
		}
		for k, v := range input {
			if k == idParam || k == "expected_updated" || k == "expect" {
				continue
			}
			patch[k] = v
		}
		for k, v := range action.Fixed {
			patch[k] = v
		}

		expect := make(map[string]any)
		if rawExp, okExp := input["expect"].(map[string]any); okExp {
			for k, v := range rawExp {
				expect[k] = v
			}
		}
		for k, v := range action.Expect {
			expect[k] = v
		}

		row, uErr := s.UpdateRowWithOptions(normSlug, action.Table, strings.TrimSpace(rowID), UpdateRowOptions{
			Patch:           patch,
			ExpectedUpdated: expectedUpdated,
			Expect:          expect,
		})
		if uErr != nil {
			return nil, uErr
		}
		result = map[string]any{
			"action": action.Name,
			"kind":   action.Kind,
			"table":  action.Table,
			"row":    row,
		}

	case "delete_row":
		idParam := action.IDParam
		if idParam == "" {
			idParam = "id"
		}
		rowID, ok := input[idParam].(string)
		if !ok || strings.TrimSpace(rowID) == "" {
			return nil, fmt.Errorf("%w: parameter %q is required", ErrValidation, idParam)
		}
		var expectedUpdated string
		if rawEU, hasEU := input["expected_updated"]; hasEU && rawEU != nil {
			sEU, okStr := rawEU.(string)
			if !okStr {
				return nil, fmt.Errorf("%w: expected_updated must be a string", ErrValidation)
			}
			expectedUpdated = sEU
		}
		if dErr := s.DeleteRowWithOptions(normSlug, action.Table, strings.TrimSpace(rowID), expectedUpdated, action.Expect); dErr != nil {
			return nil, dErr
		}
		result = map[string]any{
			"action":  action.Name,
			"kind":    action.Kind,
			"table":   action.Table,
			"deleted": true,
			"id":      strings.TrimSpace(rowID),
		}

	case "get_kv":
		kvKey := action.Key
		if kvKey == "" {
			rawKey, _ := input["key"].(string)
			kvKey = strings.TrimSpace(rawKey)
		}
		if kvKey == "" {
			return nil, fmt.Errorf("%w: parameter \"key\" is required", ErrValidation)
		}
		entry, gErr := s.GetKV(normSlug, kvKey)
		if gErr != nil {
			return nil, gErr
		}
		result = map[string]any{
			"action": action.Name,
			"kind":   action.Kind,
			"key":    kvKey,
			"entry":  entry,
		}

	case "set_kv":
		kvKey := action.Key
		if kvKey == "" {
			rawKey, _ := input["key"].(string)
			kvKey = strings.TrimSpace(rawKey)
		}
		if kvKey == "" {
			return nil, fmt.Errorf("%w: parameter \"key\" is required", ErrValidation)
		}
		var val any
		if fixedVal, hasFixed := action.Fixed["value"]; hasFixed {
			val = fixedVal
		} else if v, hasVal := input["value"]; hasVal {
			val = v
		} else if len(action.Params) > 0 {
			obj := make(map[string]any)
			for k, v := range action.Defaults {
				obj[k] = v
			}
			for k, v := range input {
				if action.Key == "" && k == "key" {
					continue
				}
				obj[k] = v
			}
			for k, v := range action.Fixed {
				obj[k] = v
			}
			val = obj
		} else if defVal, hasDef := action.Defaults["value"]; hasDef {
			val = defVal
		} else {
			return nil, fmt.Errorf("%w: parameter \"value\" is required", ErrValidation)
		}
		entry, sErr := s.SetKV(normSlug, kvKey, val, actor)
		if sErr != nil {
			return nil, sErr
		}
		result = map[string]any{
			"action": action.Name,
			"kind":   action.Kind,
			"key":    kvKey,
			"entry":  entry,
		}

	case "script":
		execFn := s.svc.ScriptActionExecutor()
		if execFn == nil {
			return nil, fmt.Errorf("%w: script action runtime is unavailable", ErrNotImplemented)
		}
		if ctx == nil {
			ctx = context.Background()
		}
		out, sErr := execFn(ctx, ScriptActionRequest{
			ToolRec:    toolRec,
			Action:     *action,
			Input:      input,
			Actor:      authActor,
			ActorLabel: actor,
		})
		if sErr != nil {
			return nil, sErr
		}
		result = map[string]any{
			"action": action.Name,
			"kind":   action.Kind,
			"result": out,
		}

	default:
		return nil, fmt.Errorf("%w: unsupported action kind %q", ErrValidation, action.Kind)
	}

	s.svc.PublishDomainEvent(toolRec.Id, normSlug, "action.executed", map[string]any{
		"action": action.Name,
		"kind":   action.Kind,
		"actor":  actor,
		"result": result,
	})
	return result, nil
}

// BuildOpenAPI31Spec generates an OpenAPI 3.1.0 specification document for a micro-app's declarative actions.
func (s *RuntimeDataService) BuildOpenAPI31Spec(slug, baseURL string) (map[string]any, error) {
	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	spec, err := s.ListAppActions(normSlug)
	if err != nil {
		return nil, err
	}

	title := strings.TrimSpace(spec.Title)
	if title == "" {
		title = strings.TrimSpace(toolRec.GetString("name"))
	}
	if title == "" {
		title = normSlug
	}
	desc := strings.TrimSpace(spec.Description)
	if desc == "" {
		desc = strings.TrimSpace(toolRec.GetString("description"))
	}
	version := strings.TrimSpace(spec.Version)
	if version == "" {
		version = "1.0.0"
	}

	paths := make(map[string]any, len(spec.Actions))
	for _, action := range spec.Actions {
		summary := action.Title
		if summary == "" {
			summary = action.Name
		}
		actionPath := fmt.Sprintf("/api/v2/apps/%s/actions/%s", normSlug, action.Name)
		paths[actionPath] = map[string]any{
			"post": map[string]any{
				"operationId":        action.Name,
				"summary":            summary,
				"description":        action.Description,
				"x-toolbay-kind":     action.Kind,
				"x-toolbay-read-only": IsReadOnlyAction(action),
				"requestBody": map[string]any{
					"required": true,
					"content": map[string]any{
						"application/json": map[string]any{
							"schema": ActionInputSchema(action),
						},
					},
				},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "Action executed successfully",
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{"type": "object"},
							},
						},
					},
					"400": map[string]any{"description": "Invalid input or validation error"},
					"404": map[string]any{"description": "App, action, or target record not found"},
					"409": map[string]any{"description": "Optimistic concurrency or precondition conflict"},
				},
			},
		}
	}

	doc := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       title,
			"description": desc,
			"version":     version,
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "ToolBay API Token",
				},
			},
		},
		"security": []map[string]any{
			{"bearerAuth": []string{}},
		},
		"paths": paths,
	}
	if cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/"); cleanBase != "" {
		doc["servers"] = []map[string]any{
			{"url": cleanBase},
		}
	}
	return doc, nil
}

func validateAndApplyActionInput(action AppActionSpec, rawInput map[string]any) (map[string]any, error) {
	input := make(map[string]any, len(rawInput))
	for k, v := range rawInput {
		input[k] = v
	}

	if len(action.Params) > 0 {
		for _, p := range action.Params {
			val, exists := input[p.Name]
			if !exists || val == nil {
				if p.Default != nil {
					input[p.Name] = p.Default
					continue
				}
				if p.Required {
					return nil, fmt.Errorf("%w: missing required parameter %q", ErrValidation, p.Name)
				}
				continue
			}
			if err := validateParamType(p.Name, p.Type, val); err != nil {
				return nil, err
			}
			if len(p.Enum) > 0 && !matchesEnum(val, p.Enum) {
				return nil, fmt.Errorf("%w: parameter %q must be one of %v", ErrValidation, p.Name, p.Enum)
			}
		}
		return input, nil
	}

	if len(action.InputSchema) > 0 {
		if reqRaw, ok := action.InputSchema["required"]; ok {
			var reqNames []string
			switch t := reqRaw.(type) {
			case []any:
				for _, item := range t {
					if s, okStr := item.(string); okStr {
						reqNames = append(reqNames, s)
					}
				}
			case []string:
				reqNames = t
			}
			for _, reqName := range reqNames {
				val, exists := input[reqName]
				if !exists || val == nil {
					return nil, fmt.Errorf("%w: missing required parameter %q", ErrValidation, reqName)
				}
			}
		}
		if props, ok := action.InputSchema["properties"].(map[string]any); ok {
			for propName, rawProp := range props {
				propMap, okMap := rawProp.(map[string]any)
				if !okMap {
					continue
				}
				val, exists := input[propName]
				if !exists || val == nil {
					if def, hasDef := propMap["default"]; hasDef {
						input[propName] = def
					}
					continue
				}
				if tStr, okT := propMap["type"].(string); okT && tStr != "" {
					if err := validateParamType(propName, strings.ToLower(strings.TrimSpace(tStr)), val); err != nil {
						return nil, err
					}
				}
				if enumRaw, okEnum := propMap["enum"].([]any); okEnum && len(enumRaw) > 0 {
					if !matchesEnum(val, enumRaw) {
						return nil, fmt.Errorf("%w: parameter %q must be one of %v", ErrValidation, propName, enumRaw)
					}
				}
			}
		}
	}
	return input, nil
}

func validateParamType(name, paramType string, val any) error {
	switch paramType {
	case "string":
		if _, ok := val.(string); !ok {
			return fmt.Errorf("%w: parameter %q must be a string", ErrValidation, name)
		}
	case "boolean":
		if _, ok := val.(bool); !ok {
			return fmt.Errorf("%w: parameter %q must be a boolean", ErrValidation, name)
		}
	case "number":
		if _, ok := toFloat64(val); !ok {
			return fmt.Errorf("%w: parameter %q must be a number", ErrValidation, name)
		}
	case "integer":
		f, ok := toFloat64(val)
		if !ok || math.Trunc(f) != f {
			return fmt.Errorf("%w: parameter %q must be an integer", ErrValidation, name)
		}
	case "object":
		if _, ok := val.(map[string]any); !ok {
			return fmt.Errorf("%w: parameter %q must be an object", ErrValidation, name)
		}
	case "array":
		if _, ok := val.([]any); !ok {
			return fmt.Errorf("%w: parameter %q must be an array", ErrValidation, name)
		}
	}
	return nil
}

func matchesEnum(val any, enum []any) bool {
	for _, candidate := range enum {
		if valuesEqual(val, true, candidate) {
			return true
		}
	}
	return false
}

func buildListRowsOptions(action AppActionSpec, input map[string]any) RowQueryOptions {
	opts := RowQueryOptions{
		Where: make(map[string]string),
	}

	if q, ok := input["q"].(string); ok {
		opts.Query = q
	} else if q, ok := action.Defaults["q"].(string); ok {
		opts.Query = q
	}
	if s, ok := input["sort"].(string); ok {
		opts.Sort = s
	} else if s, ok := action.Defaults["sort"].(string); ok {
		opts.Sort = s
	}
	if f, ok := toFloat64(input["limit"]); ok {
		opts.Limit = int(f)
	} else if f, ok := toFloat64(action.Defaults["limit"]); ok {
		opts.Limit = int(f)
	}
	if f, ok := toFloat64(input["offset"]); ok {
		opts.Offset = int(f)
	} else if f, ok := toFloat64(action.Defaults["offset"]); ok {
		opts.Offset = int(f)
	}

	if rawWhere, ok := input["where"].(map[string]any); ok {
		for k, v := range rawWhere {
			if v != nil {
				opts.Where[k] = scalarToString(v)
			}
		}
	}
	for k, v := range input {
		if k == "q" || k == "sort" || k == "limit" || k == "offset" || k == "where" || v == nil {
			continue
		}
		switch v.(type) {
		case string, bool, float64, float32, int, int64, int32, json.Number:
			opts.Where[k] = scalarToString(v)
		}
	}
	for k, v := range action.Fixed {
		if v != nil {
			opts.Where[k] = scalarToString(v)
		}
	}
	return opts
}

func scalarToString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func cloneMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if sub, ok := v.(map[string]any); ok {
			out[k] = cloneMap(sub)
		} else {
			out[k] = v
		}
	}
	return out
}
