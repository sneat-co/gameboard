package gameboard

import (
	"context"
	"errors"
	"time"

	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
	"github.com/strongo/strongoapp/with"
)

// ErrUnauthorizedSource is returned when a source appends an event type it is
// not authorized for (the append is rejected, never stored).
var ErrUnauthorizedSource = errors.New("gameboard: unauthorized source for event type")

// ErrInvalidEvent is returned for a structurally invalid append (e.g. no EventID).
var ErrInvalidEvent = errors.New("gameboard: invalid event")

// ErrNotAuthorized is returned when a caller is not permitted to mutate a game
// (settings edits are restricted to the game's creator/organizer).
var ErrNotAuthorized = errors.New("gameboard: not authorized")

// Service appends authorized events and serves the deterministic fold.
type Service struct {
	spaceAccess     SpaceAccess
	store           EventStore
	games           GameStore            // optional; set when the store also persists game records
	follows         FollowStore          // optional; set when the store also persists follow edges
	followsByTarget FollowsByTargetStore // optional; set when store implements FollowsByTargetStore
	gameInvites     GameInviteStore      // optional; set when the store also persists game-invite aggregates
	// inviteComposer composes a space-linked game invite onto the shared
	// ecosystem facades (invitus/calendarius/spaceus) when GameBoard is mounted
	// in a space. Defaults to the standalone no-op (NewInviteComposerTODO); the
	// host (sneat-go) injects the real adapter via WithInviteComposer. Never nil.
	inviteComposer InviteComposer
	// notificationEmitter emits game-lifecycle notifications (scheduled/live/final)
	// on each state transition detected in Append and UpdateGameSettings.
	// Always non-nil (noopNotificationEmitter by default). A failed Emit NEVER
	// fails the append — best-effort, mirrors composeIfMounted pattern.
	notificationEmitter NotificationEmitter
}

// ServiceOption customises a Service at construction. It is the seam the host
// uses to inject the real, facade-backed composition adapter (WithInviteComposer)
// while the standalone build keeps the default no-op — mirroring how eventius's
// mounted build injects its real HappeningCreator/Membership adapters.
type ServiceOption func(*Service)

// WithInviteComposer injects the InviteComposer used to compose space-linked
// game invites onto the shared facades. A nil composer is ignored (the default
// no-op is kept), so it is always safe to call.
func WithInviteComposer(c InviteComposer) ServiceOption {
	return func(s *Service) {
		if c != nil {
			s.inviteComposer = c
		}
	}
}

// WithNotificationEmitter injects the NotificationEmitter used to fan out
// game-lifecycle notifications on state transitions. A nil emitter is ignored
// (the default no-op is kept), so it is always safe to call.
func WithNotificationEmitter(e NotificationEmitter) ServiceOption {
	return func(s *Service) {
		if e != nil {
			s.notificationEmitter = e
		}
	}
}

// NewService wires a Service over an EventStore. If the store also implements
// GameStore / FollowStore / GameInviteStore (the dalgo store does), those
// capabilities are enabled. Optional ServiceOptions (e.g. WithInviteComposer,
// WithNotificationEmitter) inject the composition seam; without them the
// Service runs fully standalone.
func NewService(store EventStore, opts ...ServiceOption) *Service {
	s := &Service{
		store:               store,
		inviteComposer:      NewInviteComposerTODO(),
		notificationEmitter: NewNoopNotificationEmitter(),
	}
	if gs, ok := store.(GameStore); ok {
		s.games = gs
	}
	if fs, ok := store.(FollowStore); ok {
		s.follows = fs
	}
	if fbs, ok := store.(FollowsByTargetStore); ok {
		s.followsByTarget = fbs
	}
	if gis, ok := store.(GameInviteStore); ok {
		s.gameInvites = gis
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// CreateGame creates a new game record with two inline sides and an optional
// scheduled time, stamping the authenticated organizer (createdBy + createdAt
// via the platform `with` convention), and returns the generated record.
// (Verifies scorer-creates-game.)
func (s *Service) CreateGame(ctx context.Context, createdBy string, home, away et.Side, scheduledMs int64) (GameRecord, error) {
	if s.games == nil {
		return GameRecord{}, errors.New("gameboard: game store not configured")
	}
	if home.Name == "" || away.Name == "" {
		return GameRecord{}, ErrInvalidEvent
	}
	g := GameRecord{
		GameID:      newGameID(),
		Home:        home,
		Away:        away,
		ScheduledMs: scheduledMs,
		Status:      et.StatusScheduled,
		CreatedFields: with.CreatedFields{
			CreatedAtField: with.CreatedAtField{CreatedAt: nowFunc()},
			CreatedByField: with.CreatedByField{CreatedBy: createdBy},
		},
	}
	if err := s.games.CreateGame(ctx, g); err != nil {
		return GameRecord{}, err
	}
	return g, nil
}

// UpdateGameSettings edits a game's schedule and/or location. Only the game's
// creator (organizer) may edit; others get ErrNotAuthorized. scheduledMs and
// location are optional (nil leaves the existing value untouched). Returns the
// updated record. (Crew-based authorization replaces the creator check in a
// later slice; happening-backed storage layers on after that.)
//
// When scheduledMs is updated (and the game is not already live/final/cancelled),
// a NotificationKindScheduled notification is emitted best-effort so followers
// and group bindings receive the updated schedule. Emit failures are swallowed.
func (s *Service) UpdateGameSettings(ctx context.Context, gameID, userID string, scheduledMs *int64, location *string) (GameRecord, error) {
	if s.games == nil {
		return GameRecord{}, ErrGameNotFound
	}
	g, err := s.games.GetGame(ctx, gameID)
	if err != nil {
		return GameRecord{}, err
	}
	if g.CreatedBy != userID {
		return GameRecord{}, ErrNotAuthorized
	}
	scheduleChanged := scheduledMs != nil && *scheduledMs != g.ScheduledMs
	if scheduledMs != nil {
		g.ScheduledMs = *scheduledMs
	}
	if location != nil {
		g.Location = *location
	}
	if err := s.games.UpdateGame(ctx, g); err != nil {
		return GameRecord{}, err
	}
	// Emit scheduled notification when the schedule changes and the game has not
	// yet progressed past the scheduled phase.
	if scheduleChanged && g.Status == et.StatusScheduled {
		n := GameNotification{
			GameID: gameID,
			Kind:   NotificationKindScheduled,
			At:     time.Now(),
			Key:    notificationKey(gameID, NotificationKindScheduled),
			// PublicState is empty for a scheduled game (no events yet); the render
			// model uses GameRecord fields (schedule, teams) not the fold.
			Targets: gameTargets(gameID, g),
		}
		_ = s.notificationEmitter.Emit(ctx, n) // best-effort
	}
	return g, nil
}

// Game reads a game record.
func (s *Service) Game(ctx context.Context, gameID string) (GameRecord, error) {
	if s.games == nil {
		return GameRecord{}, ErrGameNotFound
	}
	return s.games.GetGame(ctx, gameID)
}

// AppendResult reports the outcome of an append.
type AppendResult struct {
	EventID string
	Applied bool   // false when the eventID was already processed (idempotent replay)
	Status  string // "appended" | "already-processed"
}

// Append validates authority, then idempotently appends e to game gameID.
// A replayed append (same EventID) is a no-op reported as already-processed.
// On a new append, it computes pre/post fold state and emits a GameNotification
// on status transitions (scheduled→live, *→final). Emit failures are swallowed
// (best-effort — a failed emit never fails the append).
func (s *Service) Append(ctx context.Context, gameID string, e et.Event) (AppendResult, error) {
	if e.EventID == "" || e.Type == "" {
		return AppendResult{}, ErrInvalidEvent
	}
	if !IsAuthorized(e.Source, e.Type) {
		return AppendResult{}, ErrUnauthorizedSource
	}

	// Capture pre-append state for transition detection (only for status events,
	// to avoid the cost of two List+Fold calls on every append).
	var preFold et.State
	if e.Type == et.EventStatus {
		raw, err := s.store.List(ctx, gameID)
		if err == nil {
			preFold = et.Fold(raw)
		}
	}

	added, err := s.store.Append(ctx, gameID, e)
	if err != nil {
		return AppendResult{}, err
	}
	if !added {
		return AppendResult{EventID: e.EventID, Applied: false, Status: "already-processed"}, nil
	}

	// Transition detection: only status events can change lifecycle kind.
	if e.Type == et.EventStatus {
		raw, err := s.store.List(ctx, gameID)
		if err == nil {
			postFold := et.Fold(raw)
			// Load the game record to populate team targets (best-effort; if not
			// available, use a minimal record with only GameID so FollowGame target
			// is still included).
			gr := GameRecord{GameID: gameID}
			if s.games != nil {
				if loaded, loadErr := s.games.GetGame(ctx, gameID); loadErr == nil {
					gr = loaded
				}
			}
			s.emitTransition(ctx, gr, preFold.Status, postFold)
		}
	}

	return AppendResult{EventID: e.EventID, Applied: true, Status: "appended"}, nil
}

// AppendAs applies a web scoring event on behalf of an authenticated actor.
// Every HTTP-scored game must have a persisted GameRecord; only its organizer
// may currently score. Raw Append remains available to internal domain flows.
// The event source still selects allowed event types; it never grants authority.
func (s *Service) AppendAs(ctx context.Context, gameID, actorID string, e et.Event) (AppendResult, error) {
	if actorID == "" {
		return AppendResult{}, ErrNotAuthorized
	}
	if s.games != nil {
		g, err := s.games.GetGame(ctx, gameID)
		if err != nil {
			return AppendResult{}, err
		}
		if g.CreatedBy != actorID {
			return AppendResult{}, ErrNotAuthorized
		}
	} else {
		return AppendResult{}, ErrGameNotFound
	}
	return s.Append(ctx, gameID, e)
}

// emitTransition detects a lifecycle kind change and emits a notification.
// g is the GameRecord used to derive follow targets (team SpaceIDs).
// Best-effort: errors are silently discarded (mirrors composeIfMounted).
func (s *Service) emitTransition(ctx context.Context, g GameRecord, priorStatus et.GameStatus, post et.State) {
	var kind NotificationKind
	switch {
	case priorStatus != et.StatusLive && post.Status == et.StatusLive:
		kind = NotificationKindLive
	case post.Status == et.StatusFinal && priorStatus != et.StatusFinal:
		kind = NotificationKindFinal
	default:
		return
	}
	n := GameNotification{
		GameID:      g.GameID,
		Kind:        kind,
		At:          time.Now(),
		Key:         notificationKey(g.GameID, kind),
		PublicState: post,
		Targets:     gameTargets(g.GameID, g),
	}
	_ = s.notificationEmitter.Emit(ctx, n) // best-effort
}

// Events returns the complete log in canonical total order (both clocks intact).
func (s *Service) Events(ctx context.Context, gameID string) ([]et.Event, error) {
	raw, err := s.store.List(ctx, gameID)
	if err != nil {
		return nil, err
	}
	return et.Order(raw), nil
}

// State returns the deterministic projection (the public scoreboard read).
func (s *Service) State(ctx context.Context, gameID string) (et.State, error) {
	raw, err := s.store.List(ctx, gameID)
	if err != nil {
		return et.State{}, err
	}
	return et.Fold(raw), nil
}
