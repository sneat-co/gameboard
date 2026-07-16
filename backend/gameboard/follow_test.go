package gameboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
)

func TestFollow_RequiresAccount(t *testing.T) {
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()))
	// anonymous (empty accountID) → rejected
	if err := s.Follow(context.Background(), "", FollowTeam, "team-1"); !errors.Is(err, ErrAnonymousFollow) {
		t.Fatalf("anonymous follow should be rejected, got %v", err)
	}
}

func TestFollow_RecordsEdge(t *testing.T) {
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()))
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
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()))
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
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()))
	err := s.SetFollowNotificationHandle(context.Background(), "", FollowTeam, "t", nil)
	if !errors.Is(err, ErrAnonymousFollow) {
		t.Fatalf("expected ErrAnonymousFollow, got %v", err)
	}
}
