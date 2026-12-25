package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/service"
)

// GatewayFunctionRunner executes a named function on toolRec on behalf of an MCP Gateway (list_function / call_function).
type GatewayFunctionRunner func(ctx context.Context, toolRec *core.Record, fnRef string, payload map[string]any, actor *auth.Actor) (any, error)

// SetNotifyService attaches notify.Service so MCP Gateway upstreams can resolve encrypted upstream_mcp connections.
func (h *Handler) SetNotifyService(ns *notify.Service) {
	if h != nil {
		h.notifySvc = ns
	}
}

// SetGatewayFunctionRunner attaches the function executor for MCP Gateway list_function / call_function hooks.
func (h *Handler) SetGatewayFunctionRunner(fn GatewayFunctionRunner) {
	if h != nil {
		h.gatewayFn = fn
	}
}

// SetHTTPTransportOverride overrides the outbound transport used for upstream Streamable HTTP MCP calls (tests only).
func (h *Handler) SetHTTPTransportOverride(rt http.RoundTripper) {
	if h != nil {
		h.httpTransport = rt
	}
}

func (h *Handler) gatewayToolDefinitions(ctx context.Context, toolRec *core.Record, gw *service.MCPGatewaySpec, actor *auth.Actor) []map[string]any {
	if gw == nil || !gw.Enabled || toolRec == nil {
		return nil
	}
	var tools []map[string]any

	// 1. Declarative Streamable HTTP MCP upstreams bound via encrypted tb_connections.
	for _, up := range gw.Upstreams {
		if up.Enabled != nil && !*up.Enabled {
			continue
		}
		upTools, err := h.fetchUpstreamTools(ctx, toolRec, up)
		if err != nil {
			continue
		}
		for _, t := range upTools {
			rawName, _ := t["name"].(string)
			rawName = strings.TrimSpace(rawName)
			if rawName == "" || !upstreamToolAllowed(rawName, up.AllowTools, up.DenyTools) {
				continue
			}
			cloned := make(map[string]any, len(t))
			for k, v := range t {
				cloned[k] = v
			}
			cloned["name"] = up.Prefix + rawName
			if desc, _ := cloned["description"].(string); desc != "" {
				cloned["description"] = fmt.Sprintf("[%s] %s", up.Name, desc)
			} else {
				cloned["description"] = fmt.Sprintf("[%s] %s", up.Name, rawName)
			}
			tools = append(tools, cloned)
		}
	}

	// 2. Programmable list_function hook (returns { tools: [...] } or [...]).
	if gw.ListFunction != "" && h.gatewayFn != nil {
		res, err := h.gatewayFn(ctx, toolRec, gw.ListFunction, map[string]any{
			"action": "tools/list",
			"slug":   toolRec.GetString("slug"),
		}, actor)
		if err == nil && res != nil {
			tools = append(tools, extractToolListFromDynamicResult(res)...)
		}
	}

	return tools
}

func (h *Handler) callGatewayTool(ctx context.Context, toolRec *core.Record, gw *service.MCPGatewaySpec, toolName string, args map[string]any, actor *auth.Actor) (any, bool, bool) {
	if gw == nil || !gw.Enabled || toolRec == nil {
		return nil, false, false
	}

	// 1. Check declarative Streamable HTTP MCP upstreams.
	for _, up := range gw.Upstreams {
		if up.Enabled != nil && !*up.Enabled {
			continue
		}
		if up.Prefix != "" && !strings.HasPrefix(toolName, up.Prefix) {
			continue
		}
		remoteName := strings.TrimPrefix(toolName, up.Prefix)
		if remoteName == "" || !upstreamToolAllowed(remoteName, up.AllowTools, up.DenyTools) {
			continue
		}
		// When prefix is empty and there are multiple upstreams, check if the upstream actually advertises this tool.
		if up.Prefix == "" && len(gw.Upstreams) > 1 {
			upTools, err := h.fetchUpstreamTools(ctx, toolRec, up)
			if err != nil {
				continue
			}
			found := false
			for _, t := range upTools {
				if n, _ := t["name"].(string); n == remoteName {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if actor == nil || (!actor.HasScope("data:write") && !actor.HasScope("data:read") && !actor.HasScope("deploy")) {
			return map[string]string{"error": "forbidden: missing tool invocation scope"}, true, true
		}
		res, isErr, err := h.invokeUpstreamTool(ctx, toolRec, up, remoteName, args)
		if err != nil {
			return map[string]string{"error": err.Error()}, true, true
		}
		return res, isErr, true
	}

	// 2. Programmable call_function fallback.
	if gw.CallFunction != "" && h.gatewayFn != nil {
		if actor == nil || (!actor.HasScope("data:write") && !actor.HasScope("deploy")) {
			return map[string]string{"error": "forbidden: missing data:write scope"}, true, true
		}
		res, err := h.gatewayFn(ctx, toolRec, gw.CallFunction, map[string]any{
			"action":    "tools/call",
			"name":      toolName,
			"arguments": args,
		}, actor)
		if err != nil {
			return map[string]string{"error": err.Error()}, true, true
		}
		return res, false, true
	}

	return nil, false, false
}

func (h *Handler) resolveUpstreamConn(toolRec *core.Record, connName string) (*notify.ResolvedConnection, error) {
	if h.notifySvc == nil {
		return nil, errors.New("connection service unavailable")
	}
	conn, err := h.notifySvc.ResolveConnectionForTool(toolRec, connName)
	if err != nil {
		return nil, err
	}
	if conn.ProviderType != notify.ProviderTypeUpstreamMCP {
		return nil, fmt.Errorf("connection %q has type %q, expected upstream_mcp", connName, conn.ProviderType)
	}
	if strings.TrimSpace(conn.EndpointURL) == "" {
		return nil, fmt.Errorf("connection %q missing endpoint_url", connName)
	}
	return conn, nil
}

func (h *Handler) upstreamHTTPClient(toolRec *core.Record, conn *notify.ResolvedConnection) (*http.Client, error) {
	if h.httpTransport != nil {
		return &http.Client{
			Timeout:   20 * time.Second,
			Transport: h.httpTransport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}, nil
	}

	var allowedPrivate []string
	if h.svc != nil && conn != nil {
		if conn.Scope == "platform" {
			allowedPrivate = h.svc.GetJobsPrivateHostAllowlist()
		} else if toolRec != nil {
			allowedPrivate = h.svc.ResolveEffectivePrivateHosts(toolRec.GetString("workspace_id"))
		}
	}
	allowedSet := make(map[string]struct{}, len(allowedPrivate))
	for _, host := range allowedPrivate {
		norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
		if norm != "" && !service.IsHardBlockedPrivateHost(norm) {
			allowedSet[norm] = struct{}{}
		}
	}

	u, err := url.Parse(conn.EndpointURL)
	if err != nil {
		return nil, fmt.Errorf("invalid upstream_mcp endpoint_url: %w", err)
	}
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(u.Hostname()), "."))
	if service.IsHardBlockedPrivateHost(host) {
		return nil, fmt.Errorf("upstream_mcp host %q is permanently blocked", host)
	}

	dialer := &net.Dialer{Timeout: 5 * time.Second}
	safeDial := netguard.SafeDialContext(dialer, net.DefaultResolver)
	transport := &http.Transport{
		Proxy:                 nil,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          1,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			targetHost, _, splitErr := net.SplitHostPort(addr)
			if splitErr != nil {
				return nil, splitErr
			}
			norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(targetHost), "."))
			if service.IsHardBlockedPrivateHost(norm) {
				return nil, fmt.Errorf("%w: host %s is permanently blocked", netguard.ErrBlockedTarget, norm)
			}
			if _, ok := allowedSet[norm]; ok {
				return dialer.DialContext(ctx, network, addr)
			}
			return safeDial(ctx, network, addr)
		},
	}
	return &http.Client{
		Timeout:   20 * time.Second,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func (h *Handler) sendUpstreamJSONRPC(ctx context.Context, toolRec *core.Record, conn *notify.ResolvedConnection, method string, params any) (*rpcResponse, error) {
	client, err := h.upstreamHTTPClient(toolRec, conn)
	if err != nil {
		return nil, err
	}
	if tr, ok := client.Transport.(*http.Transport); ok && h.httpTransport == nil {
		defer tr.CloseIdleConnections()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
	}
	if params != nil {
		payload["params"] = params
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, conn.EndpointURL, bytes.NewReader(rawBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("User-Agent", "ToolBay-MCP-Gateway/1.0")
	for k, v := range conn.Headers {
		req.Header.Set(k, v)
	}
	for k, v := range conn.AuthHeaders {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, fmt.Errorf("upstream MCP redirect blocked (HTTP %d)", resp.StatusCode)
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream MCP returned HTTP %d", resp.StatusCode)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/event-stream") {
		return parseSSEJSONRPCResponse(bodyBytes)
	}
	var out rpcResponse
	if err := json.Unmarshal(bytes.TrimSpace(bodyBytes), &out); err != nil {
		return nil, fmt.Errorf("invalid upstream MCP JSON-RPC response: %w", err)
	}
	return &out, nil
}

func parseSSEJSONRPCResponse(raw []byte) (*rpcResponse, error) {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var dataBuf []string
	var lastResp *rpcResponse
	flush := func() {
		if len(dataBuf) == 0 {
			return
		}
		joined := strings.TrimSpace(strings.Join(dataBuf, "\n"))
		dataBuf = dataBuf[:0]
		if joined == "" || joined == "[DONE]" {
			return
		}
		var cand rpcResponse
		if err := json.Unmarshal([]byte(joined), &cand); err == nil && (cand.Result != nil || cand.Error != nil) {
			c := cand
			lastResp = &c
		}
	}
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataBuf = append(dataBuf, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	flush()
	if lastResp == nil {
		return nil, errors.New("upstream MCP SSE stream returned no JSON-RPC result")
	}
	return lastResp, nil
}

func (h *Handler) fetchUpstreamTools(ctx context.Context, toolRec *core.Record, up service.MCPGatewayUpstream) ([]map[string]any, error) {
	conn, err := h.resolveUpstreamConn(toolRec, up.Connection)
	if err != nil {
		return nil, err
	}
	rpcResp, err := h.sendUpstreamJSONRPC(ctx, toolRec, conn, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("upstream tools/list error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	return extractToolListFromDynamicResult(rpcResp.Result), nil
}

func (h *Handler) invokeUpstreamTool(ctx context.Context, toolRec *core.Record, up service.MCPGatewayUpstream, toolName string, args map[string]any) (any, bool, error) {
	conn, err := h.resolveUpstreamConn(toolRec, up.Connection)
	if err != nil {
		return nil, true, err
	}
	if args == nil {
		args = map[string]any{}
	}
	rpcResp, err := h.sendUpstreamJSONRPC(ctx, toolRec, conn, "tools/call", map[string]any{
		"name":      toolName,
		"arguments": args,
	})
	if err != nil {
		return nil, true, err
	}
	if rpcResp.Error != nil {
		return map[string]any{"error": rpcResp.Error.Message, "code": rpcResp.Error.Code}, true, nil
	}
	isErr := false
	if m, ok := rpcResp.Result.(map[string]any); ok {
		if b, okB := m["isError"].(bool); okB {
			isErr = b
		}
	}
	return rpcResp.Result, isErr, nil
}

func upstreamToolAllowed(name string, allow, deny []string) bool {
	for _, d := range deny {
		if strings.TrimSpace(d) == name {
			return false
		}
	}
	if len(allow) == 0 {
		return true
	}
	for _, a := range allow {
		if strings.TrimSpace(a) == name {
			return true
		}
	}
	return false
}

func extractToolListFromDynamicResult(res any) []map[string]any {
	rawList := any(nil)
	switch t := res.(type) {
	case map[string]any:
		rawList = t["tools"]
	case []any:
		rawList = t
	case []map[string]any:
		return t
	}
	items, ok := rawList.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if m, okMap := item.(map[string]any); okMap {
			if n, _ := m["name"].(string); strings.TrimSpace(n) != "" {
				out = append(out, m)
			}
		}
	}
	return out
}
