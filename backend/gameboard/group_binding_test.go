package gameboard

import (
	"context"
	"testing"
	"time"
)

// TestGroupBinding_PutAndList verifies Put/List/Remove round-trips.
// GroupBindingStore is backed by dalgoStore (in-memory for tests).
func TestGroupBinding_PutAndList(t *testing.T) {
	s := newSvc()
	ctx := context.Background()

	b1 := GroupBinding{
		Platform:    ChatPlatformTelegram,
		GroupChatID: "-100111222333",
		TargetType:  FollowTeam,
		TargetID:    "team-limerick-celtics-u14",
		CreatedBy:   "acc-admin-1",
		CreatedAt:   time.Now(),
	}
	b2 := GroupBinding{
		Platform:    ChatPlatformTelegram,
		GroupChatID: "-100444555666",
		TargetType:  FollowTeam,
		TargetID:    "team-limerick-celtics-u14",
		CreatedBy:   "acc-admin-2",
		CreatedAt:   time.Now(),
	}

	if err := s.PutGroupBinding(ctx, b1); err != nil {
		t.Fatalf("PutGroupBinding b1: %v", err)
	}
	if err := s.PutGroupBinding(ctx, b2); err != nil {
		t.Fatalf("PutGroupBinding b2: %v", err)
	}

	// List by target returns both.
	bindings, err := s.ListGroupBindings(ctx, FollowTeam, "team-limerick-celtics-u14")
	if err != nil {
		t.Fatalf("ListGroupBindings: %v", err)
	}
	if len(bindings) != 2 {
		t.Fatalf("expected 2 bindings, got %d: %+v", len(bindings), bindings)
	}

	// List for a different target returns none.
	bindings2, err := s.ListGroupBindings(ctx, FollowTeam, "team-other")
	if err != nil {
		t.Fatalf("ListGroupBindings other: %v", err)
	}
	if len(bindings2) != 0 {
		t.Fatalf("expected 0 bindings for other team, got %d", len(bindings2))
	}
}

// TestGroupBinding_Idempotent verifies that re-binding the same group+target
// is a no-op (composite key deduplication).
func TestGroupBinding_Idempotent(t *testing.T) {
	s := newSvc()
	ctx := context.Background()

	b := GroupBinding{
		Platform:    ChatPlatformTelegram,
		GroupChatID: "-100111",
		TargetType:  FollowTeam,
		TargetID:    "team-1",
		CreatedBy:   "acc-admin",
		CreatedAt:   time.Now(),
	}
	_ = s.PutGroupBinding(ctx, b)
	_ = s.PutGroupBinding(ctx, b) // duplicate

	bindings, err := s.ListGroupBindings(ctx, FollowTeam, "team-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(bindings) != 1 {
		t.Errorf("idempotent put should give 1 binding, got %d", len(bindings))
	}
}

// TestGroupBinding_Remove verifies that a binding can be removed.
func TestGroupBinding_Remove(t *testing.T) {
	s := newSvc()
	ctx := context.Background()

	b := GroupBinding{
		Platform:    ChatPlatformTelegram,
		GroupChatID: "-100999",
		TargetType:  FollowTeam,
		TargetID:    "team-remove",
		CreatedBy:   "acc-admin",
		CreatedAt:   time.Now(),
	}
	if err := s.PutGroupBinding(ctx, b); err != nil {
		t.Fatalf("put: %v", err)
	}

	id := groupBindingID(b)
	if err := s.RemoveGroupBinding(ctx, id); err != nil {
		t.Fatalf("remove: %v", err)
	}

	bindings, _ := s.ListGroupBindings(ctx, FollowTeam, "team-remove")
	if len(bindings) != 0 {
		t.Errorf("expected 0 bindings after remove, got %d", len(bindings))
	}
}

// TestGroupBinding_IDGeneration verifies the deterministic composite key format.
func TestGroupBinding_IDGeneration(t *testing.T) {
	b := GroupBinding{
		Platform:    ChatPlatformTelegram,
		GroupChatID: "-100abc",
		TargetType:  FollowTeam,
		TargetID:    "team-1",
	}
	want := "telegram:-100abc:team:team-1"
	if got := groupBindingID(b); got != want {
		t.Errorf("groupBindingID = %q, want %q", got, want)
	}
}

// TestGroupBinding_UnconfiguredStore verifies graceful handling when the store
// does not implement GroupBindingStore.
func TestGroupBinding_UnconfiguredStore(t *testing.T) {
	s := NewService(errStore{}) // errStore does not implement GroupBindingStore
	ctx := context.Background()

	if err := s.PutGroupBinding(ctx, GroupBinding{Platform: ChatPlatformTelegram}); err == nil {
		t.Error("expected error when group binding store not configured")
	}
	// ListGroupBindings returns nil,nil (graceful) when store not configured.
	bindings, err := s.ListGroupBindings(ctx, FollowTeam, "t1")
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
	if bindings != nil {
		t.Errorf("expected nil bindings, got %+v", bindings)
	}
}
