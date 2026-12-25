package notify

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/schema"
)

func (s *Service) allowedPrivateHostsForScope(scope, workspaceID string) []string {
	if s == nil || s.privateHostProvider == nil {
		return nil
	}
	raw := s.privateHostProvider(strings.ToLower(strings.TrimSpace(scope)), strings.TrimSpace(workspaceID))
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, h := range raw {
		clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(h), "."))
		if clean == "" || isHardBlockedConnHost(clean) {
			continue
		}
		out = append(out, clean)
	}
	return out
}

func (s *Service) outboundHTTPClientForConnection(rec *core.Record) *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	if rec == nil || s.allowPrivate {
		return s.outboundHTTPClient()
	}
	allowed := s.allowedPrivateHostsForScope(rec.GetString("scope"), rec.GetString("workspace_id"))
	if len(allowed) == 0 {
		return s.outboundHTTPClient()
	}
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, h := range allowed {
		allowedSet[h] = struct{}{}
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
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
			if isHardBlockedConnHost(norm) {
				return nil, fmt.Errorf("%w: host %s is permanently blocked", netguard.ErrBlockedTarget, norm)
			}
			if _, ok := allowedSet[norm]; ok {
				return dialer.DialContext(ctx, network, addr)
			}
			return safeDial(ctx, network, addr)
		},
	}
	return &http.Client{
		Timeout:   deliveryRequestTimeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ResolveConnectionForTool resolves an enabled connection by name for toolRec strictly within
// the tool's security boundary: workspace -> platform -> personal-workspace owner (never cross-workspace).
func (s *Service) ResolveConnectionForTool(toolRec *core.Record, connName string) (*ResolvedConnection, error) {
	if s == nil || s.app == nil || toolRec == nil {
		return nil, ErrNotFound
	}
	wsID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	ownerID := strings.TrimSpace(toolRec.GetString("owner_id"))
	return s.ResolveConnectionForWorkspace(wsID, ownerID, connName)
}

// ResolveConnectionForWorkspace resolves an enabled connection by name in precedence order:
// 1) workspace-scoped connection for workspaceID
// 2) platform-scoped connection
// 3) user-scoped connection owned by ownerID (ONLY when workspaceID is a personal workspace owned by ownerID)
func (s *Service) ResolveConnectionForWorkspace(workspaceID, ownerID, connName string) (*ResolvedConnection, error) {
	if s == nil || s.app == nil {
		return nil, ErrNotFound
	}
	target := strings.TrimSpace(connName)
	if target == "" {
		return nil, fmt.Errorf("%w: connection name is required", ErrValidation)
	}
	wsID := strings.TrimSpace(workspaceID)
	oid := strings.TrimSpace(ownerID)

	var matched *core.Record

	// 1. Workspace scope
	if wsID != "" {
		recs, err := s.app.FindRecordsByFilter(
			schema.ColConnections,
			"scope = 'workspace' && workspace_id = {:ws} && enabled = true",
			"-created",
			200,
			0,
			dbx.Params{"ws": wsID},
		)
		if err == nil {
			for _, rec := range recs {
				if strings.EqualFold(strings.TrimSpace(rec.GetString("name")), target) {
					matched = rec
					break
				}
			}
		}
	}

	// 2. Platform scope
	if matched == nil {
		recs, err := s.app.FindRecordsByFilter(
			schema.ColConnections,
			"scope = 'platform' && enabled = true",
			"-created",
			200,
			0,
		)
		if err == nil {
			for _, rec := range recs {
				if strings.EqualFold(strings.TrimSpace(rec.GetString("name")), target) {
					matched = rec
					break
				}
			}
		}
	}

	// 3. Personal-workspace user scope ONLY
	if matched == nil && wsID != "" && oid != "" {
		if wsRec, err := s.app.FindRecordById(schema.ColWorkspaces, wsID); err == nil && wsRec != nil {
			if wsRec.GetString("kind") == "personal" && strings.TrimSpace(wsRec.GetString("owner_user_id")) == oid {
				recs, uErr := s.app.FindRecordsByFilter(
					schema.ColConnections,
					"scope = 'user' && owner_id = {:oid} && enabled = true",
					"-created",
					200,
					0,
					dbx.Params{"oid": oid},
				)
				if uErr == nil {
					for _, rec := range recs {
						if strings.EqualFold(strings.TrimSpace(rec.GetString("name")), target) {
							matched = rec
							break
						}
					}
				}
			}
		}
	}

	if matched == nil {
		return nil, fmt.Errorf("%w: connection %q not found or not accessible in this workspace", ErrNotFound, target)
	}

	var cfg map[string]any
	if err := s.box.DecryptJSON(matched.GetString("config_enc"), &cfg); err != nil {
		return nil, fmt.Errorf("decrypt connection %q: %w", target, err)
	}

	provType := matched.GetString("provider_type")
	headers, authHeaders, secrets := extractResolvedHeaders(provType, cfg)

	baseURL := stringFromMap(cfg, "base_url")
	endpointURL := stringFromMap(cfg, "endpoint_url")
	if baseURL == "" && endpointURL != "" {
		baseURL = endpointURL
	}
	if endpointURL == "" && baseURL != "" {
		endpointURL = baseURL
	}
	if baseURL == "" {
		if u := stringFromMap(cfg, "url"); u != "" {
			baseURL = u
			endpointURL = u
		} else if wu := stringFromMap(cfg, "webhook_url"); wu != "" {
			baseURL = wu
			endpointURL = wu
		}
	}

	// Verify target host isn't hard-blocked (e.g., cloud metadata).
	if baseURL != "" {
		if parsed, pErr := url.Parse(baseURL); pErr == nil {
			host := strings.ToLower(strings.TrimRight(strings.TrimSpace(parsed.Hostname()), "."))
			if isCloudMetadataHost(host) {
				return nil, fmt.Errorf("%w: connection target %q is permanently blocked", ErrForbidden, host)
			}
		}
	}

	return &ResolvedConnection{
		ID:           matched.Id,
		Name:         matched.GetString("name"),
		Scope:        matched.GetString("scope"),
		WorkspaceID:  matched.GetString("workspace_id"),
		ProviderType: provType,
		BaseURL:      baseURL,
		EndpointURL:  endpointURL,
		DefaultModel: stringFromMap(cfg, "default_model"),
		Protocol:     stringFromMap(cfg, "protocol"),
		Headers:      headers,
		AuthHeaders:  authHeaders,
		SecretValues: secrets,
	}, nil
}
