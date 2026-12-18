package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func setupManagementTestMux(t *testing.T, allowPrivateWebhooks bool) (http.Handler, *service.Service, *auth.Provider) {
	t.Helper()
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:              dir,
		AdminEmail:           "admin@toolbay.local",
		AdminPassword:        "test-password-123",
		Secret:               "0123456789abcdef0123456789abcdef",
		AllowPrivateWebhooks: allowPrivateWebhooks,
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, URLResolver{}))
	svc.ConfigureWebhooks(cfg.AllowPrivateWebhooks)
	authProvider := auth.NewProvider(app, "")
	signer := token.NewSigner(cfg.Secret)
	authProvider.SetSessionSigner(signer)

	r, _ := apis.NewRouter(app)
	RegisterManagementRoutes(r, svc, authProvider, signer, cfg)
	mux, _ := r.BuildMux()
	return mux, svc, authProvider
}

func doJSONReq(t *testing.T, mux http.Handler, method, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestManagementDataQueryOptimisticConcurrencyAndAppAPIs(t *testing.T) {
	mux, svc, authProvider := setupManagementTestMux(t, true)

	owner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "Owner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	other, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "other@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "Other",
	})
	if err != nil {
		t.Fatalf("register other: %v", err)
	}

	// Publish with explicit api_spec
	specObj := map[string]any{
		"version":     "1.0",
		"title":       "Desk Tickets",
		"description": "IT support queue",
		"actions": []map[string]any{
			{
				"name":   "create_ticket",
				"title":  "Create Ticket",
				"kind":   "create_row",
				"table":  "tickets",
				"fixed":  map[string]any{"status": "open"},
				"params": []map[string]any{{"name": "subject", "type": "string", "required": true}, {"name": "priority", "type": "integer", "default": 2}},
			},
			{
				"name":   "list_tickets",
				"title":  "List Tickets",
				"kind":   "list_rows",
				"table":  "tickets",
				"params": []map[string]any{{"name": "status", "type": "string"}},
			},
			{
				"name":   "claim_ticket",
				"title":  "Claim Ticket",
				"kind":   "update_row",
				"table":  "tickets",
				"fixed":  map[string]any{"status": "in_progress"},
				"expect": map[string]any{"status": "open"},
				"params": []map[string]any{{"name": "id", "type": "string", "required": true}, {"name": "owner", "type": "string", "required": true}},
			},
		},
	}

	pubRec := doJSONReq(t, mux, http.MethodPost, "/api/toolbay/tools/publish", owner.Token, map[string]any{
		"slug":       "desk-tickets",
		"name":       "Desk Tickets",
		"visibility": "public",
		"html":       "<html><body>tickets</body></html>",
		"api_spec":   specObj,
	})
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("publish failed: %d %s", pubRec.Code, pubRec.Body.String())
	}

	// GET /api/toolbay/tools/{slug}/api-spec
	getSpecRec := doJSONReq(t, mux, http.MethodGet, "/api/toolbay/tools/desk-tickets/api-spec", owner.Token, nil)
	if getSpecRec.Code != http.StatusOK || !strings.Contains(getSpecRec.Body.String(), "claim_ticket") {
		t.Fatalf("get api-spec failed: %d %s", getSpecRec.Code, getSpecRec.Body.String())
	}

	// GET /api/apps/{slug}/openapi.json requires auth & manage access
	unauthOpenAPI := doJSONReq(t, mux, http.MethodGet, "/api/apps/desk-tickets/openapi.json", "", nil)
	if unauthOpenAPI.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated openapi.json, got %d", unauthOpenAPI.Code)
	}
	otherOpenAPI := doJSONReq(t, mux, http.MethodGet, "/api/apps/desk-tickets/openapi.json", other.Token, nil)
	if otherOpenAPI.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner openapi.json, got %d", otherOpenAPI.Code)
	}

	openAPIRec := doJSONReq(t, mux, http.MethodGet, "/api/apps/desk-tickets/openapi.json", owner.Token, nil)
	if openAPIRec.Code != http.StatusOK || !strings.Contains(openAPIRec.Body.String(), `"openapi":"3.1.0"`) {
		t.Fatalf("unexpected openapi.json response: %d %s", openAPIRec.Code, openAPIRec.Body.String())
	}

	// GET /api/apps/{slug}/actions
	actionsRec := doJSONReq(t, mux, http.MethodGet, "/api/apps/desk-tickets/actions", owner.Token, nil)
	if actionsRec.Code != http.StatusOK || !strings.Contains(actionsRec.Body.String(), "create_ticket") {
		t.Fatalf("unexpected actions list response: %d %s", actionsRec.Code, actionsRec.Body.String())
	}

	// POST /api/apps/{slug}/actions/create_ticket (invalid -> 400, valid -> 200)
	badCreate := doJSONReq(t, mux, http.MethodPost, "/api/apps/desk-tickets/actions/create_ticket", owner.Token, map[string]any{})
	if badCreate.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing subject, got %d %s", badCreate.Code, badCreate.Body.String())
	}

	okCreate := doJSONReq(t, mux, http.MethodPost, "/api/apps/desk-tickets/actions/create_ticket", owner.Token, map[string]any{
		"subject":  "VPN down",
		"priority": 1,
	})
	if okCreate.Code != http.StatusOK {
		t.Fatalf("expected 200 for create_ticket, got %d %s", okCreate.Code, okCreate.Body.String())
	}
	var createPayload struct {
		Row service.RowDTO `json:"row"`
	}
	_ = json.Unmarshal(okCreate.Body.Bytes(), &createPayload)
	ticketID := createPayload.Row.ID
	if ticketID == "" {
		t.Fatalf("expected row id in create_ticket response: %s", okCreate.Body.String())
	}

	// Add second ticket directly for filtering tests
	_, _ = svc.AddRow("desk-tickets", "tickets", map[string]any{"subject": "Printer jam", "status": "closed", "priority": 3}, owner.User.Email)

	// GET /api/toolbay/tools/{slug}/data/tables/{table}?where=...&q=...
	queryRec := doJSONReq(t, mux, http.MethodGet, "/api/toolbay/tools/desk-tickets/data/tables/tickets?where=status:open,priority:1&q=vpn&sort=-created&limit=10&offset=0", owner.Token, nil)
	if queryRec.Code != http.StatusOK {
		t.Fatalf("query table failed: %d %s", queryRec.Code, queryRec.Body.String())
	}
	var queryPayload struct {
		Rows  []service.RowDTO `json:"rows"`
		Total int              `json:"total"`
	}
	_ = json.Unmarshal(queryRec.Body.Bytes(), &queryPayload)
	if queryPayload.Total != 1 || len(queryPayload.Rows) != 1 || queryPayload.Rows[0].ID != ticketID {
		t.Fatalf("unexpected query payload: %+v", queryPayload)
	}

	// Scoped read-only token can call list_tickets, but gets 403 on claim_ticket!
	readOnlyTok, err := svc.CreateAPITokenWithOptions("ReadOnly", []string{"data:read"}, []string{"desk-tickets"}, &owner.User)
	if err != nil {
		t.Fatalf("create read-only token: %v", err)
	}
	roList := doJSONReq(t, mux, http.MethodPost, "/api/apps/desk-tickets/actions/list_tickets", readOnlyTok.RawToken, map[string]any{"status": "open"})
	if roList.Code != http.StatusOK {
		t.Fatalf("expected read-only token to execute list_tickets, got %d %s", roList.Code, roList.Body.String())
	}
	roClaim := doJSONReq(t, mux, http.MethodPost, "/api/apps/desk-tickets/actions/claim_ticket", readOnlyTok.RawToken, map[string]any{"id": ticketID, "owner": "bot"})
	if roClaim.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for read-only token calling mutating action, got %d", roClaim.Code)
	}

	// PATCH /api/toolbay/tools/{slug}/data/tables/{table}/{id} with stale expected_updated -> 409
	stalePatch := doJSONReq(t, mux, http.MethodPatch, "/api/toolbay/tools/desk-tickets/data/tables/tickets/"+ticketID, owner.Token, map[string]any{
		"data":             map[string]any{"note": "stale"},
		"expected_updated": "2000-01-01 00:00:00.000Z",
	})
	if stalePatch.Code != http.StatusConflict || !strings.Contains(stalePatch.Body.String(), `"conflict"`) {
		t.Fatalf("expected 409 conflict for stale expected_updated, got %d %s", stalePatch.Code, stalePatch.Body.String())
	}

	// Claim via action succeeds once, then 409 Conflict on second attempt
	claim1 := doJSONReq(t, mux, http.MethodPost, "/api/apps/desk-tickets/actions/claim_ticket", owner.Token, map[string]any{"id": ticketID, "owner": "agent-a"})
	if claim1.Code != http.StatusOK {
		t.Fatalf("first claim failed: %d %s", claim1.Code, claim1.Body.String())
	}
	claim2 := doJSONReq(t, mux, http.MethodPost, "/api/apps/desk-tickets/actions/claim_ticket", owner.Token, map[string]any{"id": ticketID, "owner": "agent-b"})
	if claim2.Code != http.StatusConflict {
		t.Fatalf("expected 409 on second claim, got %d %s", claim2.Code, claim2.Body.String())
	}

	// Unknown action -> 404
	missingAction := doJSONReq(t, mux, http.MethodPost, "/api/apps/desk-tickets/actions/nonexistent", owner.Token, map[string]any{})
	if missingAction.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown action, got %d", missingAction.Code)
	}

	// PUT & DELETE /api/toolbay/tools/{slug}/api-spec
	putBad := doJSONReq(t, mux, http.MethodPut, "/api/toolbay/tools/desk-tickets/api-spec", owner.Token, map[string]any{"raw": "{not-valid-json"})
	if putBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid PUT api-spec, got %d", putBad.Code)
	}
	delSpec := doJSONReq(t, mux, http.MethodDelete, "/api/toolbay/tools/desk-tickets/api-spec", owner.Token, nil)
	if delSpec.Code != http.StatusOK {
		t.Fatalf("expected 200 on DELETE api-spec, got %d", delSpec.Code)
	}
}

func TestManagementWebhookEndpointsAndSigning(t *testing.T) {
	mux, _, authProvider := setupManagementTestMux(t, true)

	owner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "wh-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "WHOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}

	pubRec := doJSONReq(t, mux, http.MethodPost, "/api/toolbay/tools/publish", owner.Token, map[string]any{
		"slug":       "wh-app",
		"name":       "WH App",
		"visibility": "public",
		"html":       "<html><body>wh</body></html>",
	})
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("publish: %d", pubRec.Code)
	}

	var gotSig, gotEvent string
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-ToolBay-Signature")
		gotEvent = r.Header.Get("X-ToolBay-Event")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer receiver.Close()

	// POST /webhooks
	createRec := doJSONReq(t, mux, http.MethodPost, "/api/toolbay/tools/wh-app/webhooks", owner.Token, map[string]any{
		"url":         receiver.URL,
		"events":      []string{"row.created"},
		"description": "HTTP test hook",
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create webhook: %d %s", createRec.Code, createRec.Body.String())
	}
	var created service.WebhookCreatedDTO
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	if !strings.HasPrefix(created.Secret, "whsec_") || created.Webhook.ID == "" {
		t.Fatalf("unexpected created webhook: %+v", created)
	}

	// POST /webhooks/{id}/test
	testRec := doJSONReq(t, mux, http.MethodPost, "/api/toolbay/tools/wh-app/webhooks/"+created.Webhook.ID+"/test", owner.Token, nil)
	if testRec.Code != http.StatusOK {
		t.Fatalf("test webhook: %d %s", testRec.Code, testRec.Body.String())
	}
	if gotEvent != "webhook.test" || !strings.HasPrefix(gotSig, "sha256=") {
		t.Fatalf("unexpected delivered headers event=%q sig=%q", gotEvent, gotSig)
	}

	// PATCH /webhooks/{id}
	patchRec := doJSONReq(t, mux, http.MethodPatch, "/api/toolbay/tools/wh-app/webhooks/"+created.Webhook.ID, owner.Token, map[string]any{
		"enabled": false,
		"events":  []string{"action.executed"},
	})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch webhook: %d %s", patchRec.Code, patchRec.Body.String())
	}

	// GET /webhooks returns masked secret_preview and deliveries
	listRec := doJSONReq(t, mux, http.MethodGet, "/api/toolbay/tools/wh-app/webhooks", owner.Token, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list webhooks: %d", listRec.Code)
	}
	if strings.Contains(listRec.Body.String(), created.Secret) {
		t.Fatalf("plaintext secret must NEVER appear in GET /webhooks response")
	}
	if !strings.Contains(listRec.Body.String(), "webhook.test") {
		t.Fatalf("expected delivery history in GET /webhooks: %s", listRec.Body.String())
	}

	// DELETE /webhooks/{id}
	delRec := doJSONReq(t, mux, http.MethodDelete, "/api/toolbay/tools/wh-app/webhooks/"+created.Webhook.ID, owner.Token, nil)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete webhook: %d", delRec.Code)
	}
}
