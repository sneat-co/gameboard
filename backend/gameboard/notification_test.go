package gameboard

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	et "github.com/sneat-co/ext-gameboard/backend/eventtimeline"
)

// captureEmitter records all emitted notifications for test assertions.
type captureEmitter struct {
	emitted []GameNotification
}

func (c *captureEmitter) Emit(_ context.Context, n GameNotification) error {
	c.emitted = append(c.emitted, n)
	return nil
}

// errorEmitter always returns an error; used to verify best-effort semantics.
type errorEmitter struct{}

func (errorEmitter) Emit(_ context.Context, _ GameNotification) error {
	return errBoom
}

var errBoom = errTestBoom("emit failed")

type errTestBoom string

func (e errTestBoom) Error() string { return string(e) }

func newSvcWithEmitter(emitter NotificationEmitter) *Service {
	return NewService(NewDalgoStore(dalgo2memory.NewDB()), WithNotificationEmitter(emitter))
}

// TestTransitionDetector_LiveEmit verifies that a status→live transition emits
// a NotificationKindLive notification with the post-fold public state.
func TestTransitionDetector_LiveEmit(t *testing.T) {
	cap := &captureEmitter{}
	s := newSvcWithEmitter(cap)
	ctx := context.Background()

	// Score some points so the fold has a non-zero state.
	_, _ = s.Append(ctx, "g1", scoreEvent("e-score", 5, et.SideHome, 3))

	// Transition to live.
	_, err := s.Append(ctx, "g1", et.Event{
		EventID: "e-live", Type: et.EventStatus, Source: et.SourceTimekeeper,
		WallClockMs: 10, Status: et.StatusLive,
	})
	if err != nil {
		t.Fatalf("append live: %v", err)
	}

	if len(cap.emitted) != 1 {
		t.Fatalf("expected 1 notification, got %d: %+v", len(cap.emitted), cap.emitted)
	}
	n := cap.emitted[0]
	if n.Kind != NotificationKindLive {
		t.Errorf("kind = %v, want live", n.Kind)
	}
	if n.GameID != "g1" {
		t.Errorf("gameID = %v, want g1", n.GameID)
	}
	if n.PublicState.Scores[et.SideHome] != 3 {
		t.Errorf("public state home score = %v, want 3", n.PublicState.Scores[et.SideHome])
	}
	if n.Key == "" {
		t.Error("notification key must not be empty")
	}
}

// TestTransitionDetector_FinalEmit verifies that a transition to final emits
// a NotificationKindFinal notification.
func TestTransitionDetector_FinalEmit(t *testing.T) {
	cap := &captureEmitter{}
	s := newSvcWithEmitter(cap)
	ctx := context.Background()

	_, _ = s.Append(ctx, "g2", et.Event{
		EventID: "e1", Type: et.EventStatus, Source: et.SourceTimekeeper,
		WallClockMs: 1, Status: et.StatusLive,
	})
	_, _ = s.Append(ctx, "g2", et.Event{
		EventID: "e2", Type: et.EventStatus, Source: et.SourceTimekeeper,
		WallClockMs: 2, Status: et.StatusFinal,
	})

	kinds := make([]NotificationKind, 0, len(cap.emitted))
	for _, n := range cap.emitted {
		kinds = append(kinds, n.Kind)
	}
	found := false
	for _, k := range kinds {
		if k == NotificationKindFinal {
			found = true
		}
	}
	if !found {
		t.Errorf("expected NotificationKindFinal in %v", kinds)
	}
}

// TestTransitionDetector_NoEmitOnNonStatus verifies that non-status appends
// (score, clock, etc.) do not trigger notifications.
func TestTransitionDetector_NoEmitOnNonStatus(t *testing.T) {
	cap := &captureEmitter{}
	s := newSvcWithEmitter(cap)
	ctx := context.Background()

	_, _ = s.Append(ctx, "g3", scoreEvent("s1", 1, et.SideHome, 2))
	_, _ = s.Append(ctx, "g3", et.Event{
		EventID: "c1", Type: et.EventClock, Source: et.SourceTimekeeper,
		WallClockMs: 2, ClockAction: et.ClockStart,
	})

	if len(cap.emitted) != 0 {
		t.Errorf("expected no notifications on non-status events, got %d", len(cap.emitted))
	}
}

// TestTransitionDetector_NoEmitOnReplay verifies that an idempotent replay
// does not re-emit.
func TestTransitionDetector_NoEmitOnReplay(t *testing.T) {
	cap := &captureEmitter{}
	s := newSvcWithEmitter(cap)
	ctx := context.Background()

	e := et.Event{
		EventID: "e-live", Type: et.EventStatus, Source: et.SourceTimekeeper,
		WallClockMs: 1, Status: et.StatusLive,
	}
	_, _ = s.Append(ctx, "g4", e)
	firstCount := len(cap.emitted)
	_, _ = s.Append(ctx, "g4", e) // replay
	if len(cap.emitted) != firstCount {
		t.Errorf("replay should not re-emit; first=%d total=%d", firstCount, len(cap.emitted))
	}
}

// TestTransitionDetector_BestEffort verifies that a failed emitter does NOT
// fail the append — the append result is still Applied=true.
func TestTransitionDetector_BestEffort(t *testing.T) {
	s := newSvcWithEmitter(errorEmitter{})
	ctx := context.Background()

	res, err := s.Append(ctx, "g5", et.Event{
		EventID: "e-live", Type: et.EventStatus, Source: et.SourceTimekeeper,
		WallClockMs: 1, Status: et.StatusLive,
	})
	if err != nil {
		t.Fatalf("append should succeed even when emitter fails: %v", err)
	}
	if !res.Applied {
		t.Fatalf("append should be applied: %+v", res)
	}
}

// TestStartingSoonAt verifies the pure helper.
func TestStartingSoonAt(t *testing.T) {
	now := time.Now()
	scheduledMs := now.Add(30 * time.Minute).UnixMilli()

	// Scheduled game with a future time → returns 15 minutes before.
	g := GameRecord{ScheduledMs: scheduledMs, Status: et.StatusScheduled}
	at, ok := StartingSoonAt(g)
	if !ok {
		t.Fatal("expected ok=true for scheduled game with future scheduledMs")
	}
	wantAt := time.UnixMilli(scheduledMs).Add(-15 * time.Minute)
	if at.UnixMilli() != wantAt.UnixMilli() {
		t.Errorf("StartingSoonAt = %v, want %v", at, wantAt)
	}

	// No scheduledMs → not applicable.
	g2 := GameRecord{Status: et.StatusScheduled}
	if _, ok := StartingSoonAt(g2); ok {
		t.Error("expected ok=false when scheduledMs=0")
	}

	// Live game → not applicable.
	g3 := GameRecord{ScheduledMs: scheduledMs, Status: et.StatusLive}
	if _, ok := StartingSoonAt(g3); ok {
		t.Error("expected ok=false for live game")
	}

	// Final game → not applicable.
	g4 := GameRecord{ScheduledMs: scheduledMs, Status: et.StatusFinal}
	if _, ok := StartingSoonAt(g4); ok {
		t.Error("expected ok=false for final game")
	}

	// Cancelled → not applicable.
	g5 := GameRecord{ScheduledMs: scheduledMs, Status: et.StatusCancelled}
	if _, ok := StartingSoonAt(g5); ok {
		t.Error("expected ok=false for cancelled game")
	}
}

// TestNotificationKey verifies deterministic dedup key format.
func TestNotificationKey(t *testing.T) {
	k := notificationKey("game-abc", NotificationKindLive)
	if k != "game-abc:live" {
		t.Errorf("unexpected key: %q", k)
	}
}

// TestUpdateGameSettings_ScheduledNotification verifies that updating a game's
// schedule emits a NotificationKindScheduled notification.
func TestUpdateGameSettings_ScheduledNotification(t *testing.T) {
	cap := &captureEmitter{}
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()), WithNotificationEmitter(cap))
	ctx := context.Background()

	// Create a game first.
	g, err := s.CreateGame(ctx, "organizer-1",
		et.Side{Name: "Home"},
		et.Side{Name: "Away"},
		0, // no initial schedule
	)
	if err != nil {
		t.Fatalf("create game: %v", err)
	}

	// Update schedule.
	newMs := time.Now().Add(2 * time.Hour).UnixMilli()
	_, err = s.UpdateGameSettings(ctx, g.GameID, "organizer-1", &newMs, nil)
	if err != nil {
		t.Fatalf("update game: %v", err)
	}

	if len(cap.emitted) != 1 {
		t.Fatalf("expected 1 scheduled notification, got %d", len(cap.emitted))
	}
	if cap.emitted[0].Kind != NotificationKindScheduled {
		t.Errorf("kind = %v, want scheduled", cap.emitted[0].Kind)
	}
}

// TestWithNotificationEmitter_NilIgnored verifies that passing nil to
// WithNotificationEmitter keeps the no-op (doesn't panic).
func TestWithNotificationEmitter_NilIgnored(t *testing.T) {
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()), WithNotificationEmitter(nil))
	ctx := context.Background()
	// Should not panic — no-op emitter is kept.
	_, err := s.Append(ctx, "g", et.Event{
		EventID: "e", Type: et.EventStatus, Source: et.SourceTimekeeper,
		WallClockMs: 1, Status: et.StatusLive,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
