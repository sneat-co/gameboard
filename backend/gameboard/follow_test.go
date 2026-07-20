package gameboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

func TestFollow_RequiresAccount(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	// anonymous (empty accountID) → rejected
	if err := s.Follow(context.Background(), "", FollowTeam, "team-1"); !errors.Is(err, ErrAnonymousFollow) {
		t.Fatalf("anonymous follow should be rejected, got %v", err)
	}
}

func TestFollow_RecordsEdge(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	ctx := context.Background()
	if err := s.Follow(ctx, "acc-1", FollowTeam, "team-1"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	if err := s.Follow(ctx, "acc-1", FollowPlayer, "p9"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	// idempotent re-follow of the same edge
	if err := s.Follow(ctx, "acc-1", FollowTeam, "team-1"); err != nil {
		t.Fatalf("re-follow: %v", err)
	}
	edges, err := s.Follows(ctx, "acc-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(edges) != 2 {
		t.Fatalf("expected 2 distinct edges, got %d: %+v", len(edges), edges)
	}
}

func TestFollow_UnconfiguredStore(t *testing.T) {
	s := NewService(errStore{}) // no FollowStore
	if err := s.Follow(context.Background(), "acc", FollowGame, "g"); err == nil {
		t.Fatal("expected error when follow store not configured")
	}
	if edges, _ := s.Follows(context.Background(), "acc"); edges != nil {
		t.Fatalf("expected nil follows, got %+v", edges)
	}
}

func TestFollow_HTTP_AccountGate(t *testing.T) {
	srv := newServer()
	body, _ := json.Marshal(followRequest{TargetType: FollowTeam, TargetID: "team-1"})

	// anonymous → 401
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous follow: expected 401, got %d", rec.Code)
	}

	// signed-in (Bearer token) → 201
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signed-in follow: expected 201, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestFollow_HTTP_BadBody(t *testing.T) {
	srv := newServer()
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader([]byte("x")))
	req.Header.Set("Authorization", testBearer)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

// TestSetFollowNotificationHandle verifies the additive chat-handle field on
// follow edges (Stage 1 bot contract, Task 4, 2026-07-16).
func TestSetFollowNotificationHandle(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	ctx := context.Background()

	// Follow without a handle (web-only).
	if err := s.Follow(ctx, "acc-1", FollowTeam, "team-1"); err != nil {
		t.Fatalf("follow: %v", err)
	}

	// Set a Telegram handle (Stage 2 bot wiring would call this).
	handle := &FollowNotificationHandle{Platform: "telegram", ChatID: "987654321"}
	if err := s.SetFollowNotificationHandle(ctx, "acc-1", FollowTeam, "team-1", handle); err != nil {
		t.Fatalf("SetFollowNotificationHandle: %v", err)
	}

	edges, err := s.Follows(ctx, "acc-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(edges))
	}
	e := edges[0]
	if e.NotificationHandle == nil {
		t.Fatal("expected non-nil NotificationHandle after set")
	}
	if e.NotificationHandle.Platform != "telegram" || e.NotificationHandle.ChatID != "987654321" {
		t.Errorf("handle = %+v, want telegram/987654321", e.NotificationHandle)
	}

	// Clear the handle (unlink chat without unfollowing).
	if err := s.SetFollowNotificationHandle(ctx, "acc-1", FollowTeam, "team-1", nil); err != nil {
		t.Fatalf("clear handle: %v", err)
	}
	edges2, _ := s.Follows(ctx, "acc-1")
	if len(edges2) != 1 || edges2[0].NotificationHandle != nil {
		t.Errorf("handle should be nil after clear, got %+v", edges2)
	}
}

// TestSetFollowNotificationHandle_AnonymousRejected verifies account gate.
func TestSetFollowNotificationHandle_AnonymousRejected(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	err := s.SetFollowNotificationHandle(context.Background(), "", FollowTeam, "t", nil)
	if !errors.Is(err, ErrAnonymousFollow) {
		t.Fatalf("expected ErrAnonymousFollow, got %v", err)
	}
}

// TestListFollowsByTarget_AppearsAfterFollow verifies that a follow edge is
// visible in the by-target query immediately after Follow is called.
func TestListFollowsByTarget_AppearsAfterFollow(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	ctx := context.Background()

	// Follow team-1 from two accounts.
	if err := s.Follow(ctx, "acc-1", FollowTeam, "team-1"); err != nil {
		t.Fatalf("follow acc-1: %v", err)
	}
	if err := s.Follow(ctx, "acc-2", FollowTeam, "team-1"); err != nil {
		t.Fatalf("follow acc-2: %v", err)
	}
	// Also follow a different target — must NOT appear.
	if err := s.Follow(ctx, "acc-1", FollowPlayer, "player-99"); err != nil {
		t.Fatalf("follow player: %v", err)
	}

	edges, err := s.ListFollowsByTarget(ctx, FollowTeam, "team-1")
	if err != nil {
		t.Fatalf("ListFollowsByTarget: %v", err)
	}
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges for team-1, got %d: %+v", len(edges), edges)
	}
	accounts := map[string]bool{}
	for _, e := range edges {
		accounts[e.AccountID] = true
	}
	if !accounts["acc-1"] || !accounts["acc-2"] {
		t.Errorf("missing expected accounts; got %+v", accounts)
	}
}

// TestListFollowsByTarget_GoneAfterUnfollow verifies that after an account
// unfollows, it no longer appears in by-target results.
func TestListFollowsByTarget_GoneAfterUnfollow(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	store := NewDalgoStore(db)
	s := NewService(store)
	ctx := context.Background()

	if err := s.Follow(ctx, "acc-del", FollowTeam, "team-del"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	edges, _ := s.ListFollowsByTarget(ctx, FollowTeam, "team-del")
	if len(edges) != 1 {
		t.Fatalf("expected 1 before unfollow, got %d", len(edges))
	}

	// Unfollow by calling the Unfollow service method.
	if err := s.Unfollow(ctx, "acc-del", FollowTeam, "team-del"); err != nil {
		t.Fatalf("Unfollow: %v", err)
	}
	edges2, err := s.ListFollowsByTarget(ctx, FollowTeam, "team-del")
	if err != nil {
		t.Fatalf("ListFollowsByTarget after unfollow: %v", err)
	}
	if len(edges2) != 0 {
		t.Errorf("expected 0 after unfollow, got %d: %+v", len(edges2), edges2)
	}
}

// TestListFollowsByTarget_HandlelessEdgesIncluded verifies that edges WITHOUT
// a NotificationHandle are still returned (caller decides to skip them).
func TestListFollowsByTarget_HandlelessEdgesIncluded(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	ctx := context.Background()

	// Web-only follow (no handle).
	if err := s.Follow(ctx, "acc-web", FollowTeam, "team-2"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	// Follow with handle.
	handle := &FollowNotificationHandle{Platform: "telegram", ChatID: "111"}
	if err := s.SetFollowNotificationHandle(ctx, "acc-web", FollowTeam, "team-2", handle); err != nil {
		t.Fatalf("set handle: %v", err)
	}
	if err := s.Follow(ctx, "acc-chat", FollowTeam, "team-2"); err != nil {
		t.Fatalf("follow acc-chat: %v", err)
	}
	if err := s.SetFollowNotificationHandle(ctx, "acc-chat", FollowTeam, "team-2",
		&FollowNotificationHandle{Platform: "telegram", ChatID: "222"}); err != nil {
		t.Fatalf("set handle acc-chat: %v", err)
	}

	edges, err := s.ListFollowsByTarget(ctx, FollowTeam, "team-2")
	if err != nil {
		t.Fatalf("ListFollowsByTarget: %v", err)
	}
	// Both edges (with and without handle) are returned; caller filters.
	if len(edges) != 2 {
		t.Fatalf("expected 2, got %d: %+v", len(edges), edges)
	}
}

// TestListFollowsByTarget_UnconfiguredStore verifies graceful nil return.
func TestListFollowsByTarget_UnconfiguredStore(t *testing.T) {
	s := NewService(errStore{})
	edges, err := s.ListFollowsByTarget(context.Background(), FollowTeam, "t")
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
	if edges != nil {
		t.Errorf("expected nil edges, got %+v", edges)
	}
}
