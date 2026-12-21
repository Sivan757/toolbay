package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

func strPtr(v string) *string { return &v }

func TestUpdateSelfProfileValidationAndUniqueness(t *testing.T) {
	svc := newTestService(t)
	alice := &auth.Actor{ID: "usr_alice", Email: "alice@example.com", Name: "Alice", Role: "user"}
	bob := &auth.Actor{ID: "usr_bob", Email: "bob@example.com", Name: "Bob", Role: "user"}

	// Update Alice's profile (including profile auto-creation via EnsureUserProfile).
	updated, err := svc.UpdateSelfProfile(alice, SelfProfileUpdateInput{
		Name:      strPtr(" 小爱 "),
		Handle:    strPtr("Alice_01"),
		AvatarURL: strPtr("https://cdn.example.com/alice.png"),
	})
	if err != nil {
		t.Fatalf("UpdateSelfProfile alice: %v", err)
	}
	if updated.Name != "小爱" || updated.Handle != "alice_01" || updated.Avatar != "https://cdn.example.com/alice.png" {
		t.Fatalf("unexpected updated actor: %+v", updated)
	}

	// Re-saving Alice's own handle must succeed (ignoring self).
	if _, err := svc.UpdateSelfProfile(alice, SelfProfileUpdateInput{Handle: strPtr("ALICE_01")}); err != nil {
		t.Fatalf("expected saving own handle to succeed, got %v", err)
	}

	// Bob taking Alice's handle (case-insensitive) must return ErrConflict.
	if _, err := svc.UpdateSelfProfile(bob, SelfProfileUpdateInput{Handle: strPtr("alice_01")}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate handle, got %v", err)
	}

	// Invalid inputs must return ErrValidation.
	badCases := []SelfProfileUpdateInput{
		{Name: strPtr("   ")},
		{Name: strPtr(strings.Repeat("贝", 41))},
		{Handle: strPtr("a")},
		{Handle: strPtr("-bad")},
		{Handle: strPtr("bad!handle")},
		{Handle: strPtr(strings.Repeat("a", 33))},
		{AvatarURL: strPtr("javascript:alert(1)")},
		{AvatarURL: strPtr("data:image/png;base64,abc")},
		{AvatarURL: strPtr("https://user:pass@example.com/a.png")},
		{AvatarURL: strPtr("https://example.com/" + strings.Repeat("a", 490))},
		{AvatarURL: strPtr("https://example.com/a b.png")},
	}
	for i, tc := range badCases {
		if _, err := svc.UpdateSelfProfile(alice, tc); !errors.Is(err, ErrValidation) {
			t.Fatalf("case %d (%+v): expected ErrValidation, got %v", i, tc, err)
		}
	}

	// Clear optional fields (handle and avatar_url) while keeping nickname.
	cleared, err := svc.UpdateSelfProfile(alice, SelfProfileUpdateInput{
		Handle:    strPtr(""),
		AvatarURL: strPtr(""),
	})
	if err != nil {
		t.Fatalf("clear handle/avatar: %v", err)
	}
	if cleared.Name != "小爱" || cleared.Handle != "" || cleared.Avatar != "" {
		t.Fatalf("expected name kept and handle/avatar cleared, got %+v", cleared)
	}

	// Now Bob can claim the freed handle.
	if _, err := svc.UpdateSelfProfile(bob, SelfProfileUpdateInput{Handle: strPtr("alice_01")}); err != nil {
		t.Fatalf("expected Bob to claim freed handle, got %v", err)
	}
}

func TestVisitorGrantsLifecycleAndCascadeDelete(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "usr_owner", Email: "owner@example.com", Name: "Owner", Role: "user"}
	visitor := &auth.Actor{ID: "usr_visitor", Email: "visitor@example.com", Name: "Visitor", Role: "user"}

	toolA, _, err := svc.Publish(PublishInput{
		Slug: "grant-app-a", Name: "App A", Visibility: "public", HTMLBytes: []byte("<html><body>A</body></html>"), Activate: true,
	}, owner)
	if err != nil {
		t.Fatalf("publish app A: %v", err)
	}
	toolB, _, err := svc.Publish(PublishInput{
		Slug: "grant-app-b", Name: "App B", Visibility: "public", HTMLBytes: []byte("<html><body>B</body></html>"), Activate: true,
	}, owner)
	if err != nil {
		t.Fatalf("publish app B: %v", err)
	}

	// Initially absent.
	g, err := svc.GetVisitorGrant(visitor.ID, toolA.ID)
	if err != nil || g != nil {
		t.Fatalf("expected nil grant initially, got %+v err=%v", g, err)
	}

	// Upsert id-only grant on A, full profile grant on B.
	if _, err := svc.UpsertVisitorGrant(visitor.ID, toolA.ID, toolA.Slug, []string{"id"}, "https://grant-app-a.app.local"); err != nil {
		t.Fatalf("upsert grant A: %v", err)
	}
	if _, err := svc.UpsertVisitorGrant(visitor.ID, toolB.ID, toolB.Slug, []string{"profile"}, "https://grant-app-b.app.local"); err != nil {
		t.Fatalf("upsert grant B: %v", err)
	}

	// Scope normalization must always include "id".
	gb, err := svc.GetVisitorGrant(visitor.ID, toolB.ID)
	if err != nil || gb == nil || len(gb.Scopes) != 2 || gb.Scopes[0] != "id" || gb.Scopes[1] != "profile" {
		t.Fatalf("unexpected grant B scopes: %+v err=%v", gb, err)
	}
	if VisitorScopesCover([]string{"id"}, []string{"id", "profile"}) {
		t.Fatal("id-only grant must not cover profile scope")
	}
	if !VisitorScopesCover([]string{"id", "profile"}, []string{"id"}) {
		t.Fatal("profile grant must cover id-only request")
	}

	// TouchVisitorGrant must preserve stored scopes on B.
	if err := svc.TouchVisitorGrant(visitor.ID, toolB.ID, "grant-app-b-new", "https://grant-app-b-new.app.local"); err != nil {
		t.Fatalf("TouchVisitorGrant: %v", err)
	}
	gb, _ = svc.GetVisitorGrant(visitor.ID, toolB.ID)
	if len(gb.Scopes) != 2 || gb.ToolSlug != "grant-app-b-new" {
		t.Fatalf("expected scopes preserved and slug updated after touch, got %+v", gb)
	}

	// ListVisitorGrants returns both active grants.
	items, err := svc.ListVisitorGrants(visitor.ID)
	if err != nil || len(items) != 2 {
		t.Fatalf("expected 2 grants, got %d err=%v", len(items), err)
	}

	// Revoke grant A by slug.
	if err := svc.RevokeVisitorGrant(visitor.ID, "grant-app-a"); err != nil {
		t.Fatalf("RevokeVisitorGrant by slug: %v", err)
	}
	if err := svc.RevokeVisitorGrant(visitor.ID, "grant-app-a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second revoke, got %v", err)
	}

	// Deleting tool B must cascade-delete grant B.
	if err := svc.DeleteToolWithOptions(toolB.Slug, owner, true); err != nil {
		t.Fatalf("DeleteToolWithOptions B: %v", err)
	}
	cnt, err := svc.app.CountRecords(schema.ColVisitorGrants)
	if err != nil || cnt != 0 {
		t.Fatalf("expected 0 visitor grants after tool delete cascade, got %d err=%v", cnt, err)
	}
}
