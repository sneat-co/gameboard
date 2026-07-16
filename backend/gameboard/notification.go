package gameboard

import (
	"context"
	"fmt"
	"time"

	et "github.com/sneat-co/ext-gameboard/backend/eventtimeline"
)

// notification.go defines the transition-detector and NotificationEmitter port
// for game-state notifications (Stage 1 of GameBoard.live bot, 2026-07-16).
//
// OWNER DECISIONS (2026-07-16):
//  1. Notifications are emitted from the append path (not polled).
//  2. The detector compares pre/post fold state in Append() and in
//     UpdateGameSettings() (schedule changes → NotificationKindScheduled).
//  3. starting_soon is time-based; StartingSoonAt() is a pure helper the HOST
//     scheduler calls — no scheduler is built here, mirroring ToGethered's
//     IntentScheduler port pattern.
//  4. A failed emit NEVER fails the append (best-effort, mirrors
//     composeIfMounted pattern).
//  5. Notification render models are built FROM the public folded state ONLY
//     (decision 5: bot output ⊆ public scoreboard content).

// NotificationKind is the lifecycle transition that triggered a notification.
type NotificationKind string

const (
	// NotificationKindScheduled fires when a game is first created or when its
	// schedule changes (a new scheduledMs is set on UpdateGameSettings).
	NotificationKindScheduled NotificationKind = "scheduled"

	// NotificationKindStartingSoon is a time-based trigger; it is NOT emitted
	// by Append. Provide StartingSoonAt to the host scheduler instead.
	// It is defined here so downstream systems share one vocabulary.
	NotificationKindStartingSoon NotificationKind = "starting_soon"

	// NotificationKindLive fires when the game status transitions to "live".
	NotificationKindLive NotificationKind = "live"

	// NotificationKindFinal fires when the game status transitions to "final".
	NotificationKindFinal NotificationKind = "final"
)

// GameNotification carries all information a delivery adapter needs to fan out
// a game-lifecycle notification to followers (direct) and group bindings.
//
// Key is a deterministic, dedup-safe string: gameID + ":" + kind (+ ":" + epoch
// for time-based kinds). Downstream systems should deduplicate on Key.
//
// PublicState is a snapshot of the public folded state AT THE TIME of the
// transition. It is the ONLY rendering source — decision 5 (bot output ⊆ public
// scoreboard content). The emitter populates it from Fold() before emitting.
type GameNotification struct {
	GameID      string           `json:"gameID"`
	Kind        NotificationKind `json:"kind"`
	At          time.Time        `json:"at"`
	Key         string           `json:"key"` // deterministic dedup key
	PublicState et.State         `json:"publicState"`
}

// notificationKey builds the deterministic dedup key for append-path
// notifications (scheduled/live/final). starting_soon uses its own keying
// (gameID:starting_soon:<occurrenceEpochSec>) supplied by the host scheduler.
func notificationKey(gameID string, kind NotificationKind) string {
	return fmt.Sprintf("%s:%s", gameID, kind)
}

// NotificationEmitter is the port through which the gameboard service emits
// game-lifecycle notifications. Implementations deliver to followers and group
// bindings (e.g. via Telegram). The contract is best-effort: a failed Emit
// MUST NOT fail the triggering append or settings update — the caller swallows
// the error and logs/records it.
//
// The standalone build wires NoopNotificationEmitter; the host (sneat-go bot
// wiring) injects the real adapter via WithNotificationEmitter.
type NotificationEmitter interface {
	Emit(ctx context.Context, n GameNotification) error
}

// StartingSoonAt returns the wall-clock time at which a "starting_soon"
// notification should fire for a game, and whether one is applicable.
//
// Rule: fire 15 minutes before the scheduled start. Returns (zero, false) when:
//   - ScheduledMs is 0 (not yet scheduled)
//   - the game status is already live, final, or cancelled
//
// The HOST OWNS the scheduler — this is a pure helper, not a goroutine or timer.
// Call it from your intent-scheduler after CreateGame / UpdateGameSettings
// (mirrors ToGethered's IntentScheduler port pattern).
func StartingSoonAt(g GameRecord) (time.Time, bool) {
	if g.ScheduledMs == 0 {
		return time.Time{}, false
	}
	switch g.Status {
	case et.StatusLive, et.StatusFinal, et.StatusCancelled:
		return time.Time{}, false
	}
	t := time.UnixMilli(g.ScheduledMs).Add(-15 * time.Minute)
	return t, true
}
