package auth

import "testing"

func TestActorScopeAndWorkspacePredicates(t *testing.T) {
	admin := &Actor{ID: "u_42", Role: "admin", IsAdmin: true}
	if !admin.AllowsWorkspace("ws_1") || !admin.AllowsSlug("demo") || !admin.HasScope("deploy") {
		t.Fatalf("expected unrestricted actor permissions: %+v", admin)
	}
	scoped := &Actor{ID: "u_42", ViaToken: true, WorkspaceID: "ws_1", AllowedSlugs: []string{"demo"}, TokenScopes: []string{"data:read"}}
	if !scoped.AllowsWorkspace("ws_1") || scoped.AllowsWorkspace("ws_2") {
		t.Fatalf("unexpected workspace boundary enforcement: %+v", scoped)
	}
	if !scoped.AllowsSlug("demo") || scoped.AllowsSlug("other") || scoped.HasScope("deploy") || !scoped.HasScope("data:read") {
		t.Fatalf("unexpected slug/scope enforcement: %+v", scoped)
	}
}
