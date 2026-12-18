package auth

import "testing"

func TestActorIdentitySemantics(t *testing.T) {
	suID := FormatSuperuserID("rec123")
	if suID != "superuser:rec123" || !IsSuperuserID(suID) || HasUserProfileID(suID) {
		t.Fatalf("unexpected superuser ID semantics for %q", suID)
	}
	su := &Actor{ID: suID, Role: "admin", IsAdmin: true}
	if !su.IsSuperuser() || su.HasUserProfile() {
		t.Fatalf("unexpected superuser actor flags: %+v", su)
	}

	reg := &Actor{ID: "usr_abc123", Role: "user", IsAdmin: false}
	if reg.IsSuperuser() || !reg.HasUserProfile() {
		t.Fatalf("unexpected regular actor flags: %+v", reg)
	}

	var nilActor *Actor
	if nilActor.IsSuperuser() || nilActor.HasUserProfile() || HasUserProfileID("   ") {
		t.Fatalf("nil or blank actor should not report superuser or profile")
	}
}
