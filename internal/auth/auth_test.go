package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/token"
)

type mockRoundTripper func(*http.Request) (*http.Response, error)

func (f mockRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func TestRemotePocketBaseRegisterLoginAndVerify(t *testing.T) {
	p := NewProvider(nil, "https://pb.example.local:6443")
	p.httpClient.Transport = mockRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/collections/users/records":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, exists := body["role"]; exists {
				t.Fatalf("registration must not send role field")
			}
			if _, exists := body["status"]; exists {
				t.Fatalf("registration must not send status field")
			}
			if _, exists := body["verified"]; exists {
				t.Fatalf("registration must not send verified field")
			}
			return jsonResponse(http.StatusOK, `{"id":"u_123","email":"alice@example.com","name":"Alice"}`), nil
		case "/api/collections/users/auth-with-password":
			return jsonResponse(http.StatusOK, `{"token":"jwt_alice_1","record":{"id":"u_123","email":"alice@example.com","name":"Alice","role":"user","status":"active"}}`), nil
		case "/api/collections/users/auth-refresh":
			authHeader := r.Header.Get("Authorization")
			if authHeader == "Bearer jwt_admin_1" {
				return jsonResponse(http.StatusOK, `{"token":"jwt_admin_1","record":{"id":"u_adm","email":"boss@example.com","name":"Boss","role":"admin","status":"active"}}`), nil
			}
			if authHeader == "Bearer jwt_suspended" {
				return jsonResponse(http.StatusOK, `{"token":"jwt_suspended","record":{"id":"u_sus","email":"sus@example.com","role":"user","status":"suspended"}}`), nil
			}
			return jsonResponse(http.StatusUnauthorized, `{"message":"unauthorized"}`), nil
		default:
			return jsonResponse(http.StatusNotFound, `{}`), nil
		}
	})

	if p.Mode() != "remote_pb" {
		t.Fatalf("expected remote_pb mode, got %s", p.Mode())
	}
	if p.RemoteHost() != "pb.example.local" {
		t.Fatalf("expected pb.example.local, got %s", p.RemoteHost())
	}

	res, err := p.Register(context.Background(), RegisterInput{
		Email:           "Alice@Example.com",
		Password:        "secret1234",
		PasswordConfirm: "secret1234",
		Name:            "Alice",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if res.Token != "jwt_alice_1" || res.User.ID != "u_123" || res.User.IsAdmin {
		t.Fatalf("unexpected register result: %+v", res)
	}

	adminActor, err := p.VerifyJWT(context.Background(), "jwt_admin_1")
	if err != nil || !adminActor.IsAdmin || adminActor.Role != "admin" {
		t.Fatalf("expected admin actor, got %+v err=%v", adminActor, err)
	}

	if _, err := p.VerifyJWT(context.Background(), "jwt_suspended"); err == nil {
		t.Fatal("expected suspended user token to be rejected")
	}
}

func TestStudioSessionJWTVerificationAndProfileEnrichment(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}

	profCol, err := app.FindCollectionByNameOrId(schema.ColUserProfiles)
	if err != nil {
		t.Fatalf("find profiles col: %v", err)
	}
	prof := core.NewRecord(profCol)
	prof.Set("user_id", "usr_oidc_001")
	prof.Set("email", "")
	prof.Set("name", "Social User")
	prof.Set("handle", "social_u")
	prof.Set("avatar_url", "https://cdn.example.com/avatar.png")
	prof.Set("platform_role", "admin")
	prof.Set("status", "active")
	if err := app.Save(prof); err != nil {
		t.Fatalf("save profile: %v", err)
	}

	signer := token.NewSigner(cfg.Secret)
	p := NewProvider(app, "")
	p.SetSessionSigner(signer)

	sessJWT, err := signer.IssueStudioSession(token.StudioSessionClaims{
		UserID: "usr_oidc_001",
		Name:   "Old Name",
		Role:   "user",
	}, time.Hour)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}

	actor, err := p.VerifyJWT(context.Background(), sessJWT)
	if err != nil {
		t.Fatalf("VerifyJWT studio session: %v", err)
	}
	if actor.ID != "usr_oidc_001" || actor.Name != "Social User" || actor.Handle != "social_u" || actor.Avatar != "https://cdn.example.com/avatar.png" || !actor.IsAdmin || actor.Role != "admin" {
		t.Fatalf("expected live profile enrichment on studio session, got %+v", actor)
	}

	// Suspend user and verify a fresh JWT is rejected.
	prof.Set("status", "suspended")
	if err := app.Save(prof); err != nil {
		t.Fatalf("suspend profile: %v", err)
	}
	sessJWT2, _ := signer.IssueStudioSession(token.StudioSessionClaims{
		UserID: "usr_oidc_001",
		Name:   "Social User",
		Role:   "admin",
	}, 2*time.Hour)
	if _, err := p.VerifyJWT(context.Background(), sessJWT2); err == nil {
		t.Fatal("expected suspended user studio session to be rejected")
	}

	// Workspace token boundary helper test.
	scoped := &Actor{ID: "u1", ViaToken: true, WorkspaceID: "ws_team_1"}
	if !scoped.AllowsWorkspace("ws_team_1") || scoped.AllowsWorkspace("ws_other") || scoped.AllowsWorkspace("") {
		t.Fatalf("unexpected AllowsWorkspace behavior for scoped token: %+v", scoped)
	}
	unscoped := &Actor{ID: "u1", ViaToken: true}
	if !unscoped.AllowsWorkspace("ws_any") {
		t.Fatal("unscoped token must allow any workspace")
	}
}

func TestV2SuperuserRejectedAndStandardAdminUserWorks(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	p := NewProvider(app, "")

	// 1. Standard bootstrapped admin user signs in cleanly as a regular `users` principal with IsAdmin=true.
	loginRes, err := p.Login(context.Background(), cfg.AdminEmail, cfg.AdminPassword)
	if err != nil {
		t.Fatalf("standard admin login: %v", err)
	}
	if !loginRes.User.IsAdmin || loginRes.User.Role != "admin" || loginRes.User.ID == "" {
		t.Fatalf("expected standard admin actor, got %+v", loginRes.User)
	}
	verified, err := p.VerifyJWT(context.Background(), loginRes.Token)
	if err != nil || !verified.IsAdmin || verified.ID != loginRes.User.ID {
		t.Fatalf("VerifyJWT standard admin: actor=%+v err=%v", verified, err)
	}

	// 2. PocketBase _superusers token MUST be rejected by Studio auth.Provider.
	suRec, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, cfg.AdminEmail)
	if err != nil || suRec == nil {
		t.Fatalf("find _superusers record: %v", err)
	}
	suTok, err := suRec.NewAuthToken()
	if err != nil {
		t.Fatalf("new superuser token: %v", err)
	}
	if _, err := p.VerifyJWT(context.Background(), suTok); err == nil {
		t.Fatal("expected PocketBase _superusers JWT to be rejected on Studio auth.Provider")
	}
}

func TestInvalidateUserClearsCachedActorsAndProfileClearsFields(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}

	profCol, err := app.FindCollectionByNameOrId(schema.ColUserProfiles)
	if err != nil {
		t.Fatalf("find profiles col: %v", err)
	}
	profA := core.NewRecord(profCol)
	profA.Set("user_id", "usr_cache_a")
	profA.Set("name", "Alpha")
	profA.Set("handle", "alpha_u")
	profA.Set("avatar_url", "https://cdn.example.com/alpha.png")
	profA.Set("platform_role", "user")
	profA.Set("status", "active")
	if err := app.Save(profA); err != nil {
		t.Fatalf("save profA: %v", err)
	}

	signer := token.NewSigner(cfg.Secret)
	p := NewProvider(app, "")
	p.SetSessionSigner(signer)

	jwtA, err := signer.IssueStudioSession(token.StudioSessionClaims{
		UserID: "usr_cache_a",
		Name:   "Alpha",
		Handle: "alpha_u",
		Avatar: "https://cdn.example.com/alpha.png",
		Role:   "user",
	}, time.Hour)
	if err != nil {
		t.Fatalf("issue jwtA: %v", err)
	}
	jwtB, err := signer.IssueStudioSession(token.StudioSessionClaims{
		UserID: "usr_cache_b",
		Name:   "Beta",
		Role:   "user",
	}, time.Hour)
	if err != nil {
		t.Fatalf("issue jwtB: %v", err)
	}

	// Prime cache for both users.
	if _, err := p.VerifyJWT(context.Background(), jwtA); err != nil {
		t.Fatalf("verify jwtA: %v", err)
	}
	if _, err := p.VerifyJWT(context.Background(), jwtB); err != nil {
		t.Fatalf("verify jwtB: %v", err)
	}

	// Update profA (change name, clear handle & avatar_url).
	profA.Set("name", "Alpha Renamed")
	profA.Set("handle", "")
	profA.Set("avatar_url", "")
	if err := app.Save(profA); err != nil {
		t.Fatalf("update profA: %v", err)
	}

	// Before invalidation, cached entry still holds old values.
	cachedA, err := p.VerifyJWT(context.Background(), jwtA)
	if err != nil || cachedA.Name != "Alpha" {
		t.Fatalf("expected stale cached actor before invalidation, got %+v err=%v", cachedA, err)
	}

	// Invalidate user A only.
	p.InvalidateUser("usr_cache_a")

	freshA, err := p.VerifyJWT(context.Background(), jwtA)
	if err != nil {
		t.Fatalf("verify fresh jwtA: %v", err)
	}
	if freshA.Name != "Alpha Renamed" || freshA.Handle != "" || freshA.Avatar != "" {
		t.Fatalf("expected updated name and cleared handle/avatar after InvalidateUser, got %+v", freshA)
	}

	// User B cache entry should remain intact.
	if _, ok := p.getCached(jwtB); !ok {
		t.Fatal("expected user B cache entry to stay intact after invalidating user A")
	}
}
