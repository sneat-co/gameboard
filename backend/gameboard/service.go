package gameboard

import (
	"context"
	"errors"

	et "github.com/sneat-co/ext-gameboard/backend/eventtimeline"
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
	store       EventStore
	games       GameStore       // optional; set when the store also persists game records
	follows     FollowStore     // optional; set when the store also persists follow edges
	gameInvites GameInviteStore // optional; set when the store also persists game-invite aggregates
	// inviteComposer composes a space-linked game invite onto the shared
	// ecosystem facades (invitus/calendarius/spaceus) when GameBoard is mounted
	// in a space. Defaults to the standalone no-op (NewInviteComposerTODO); the
	// host (sneat-go) injects the real adapter via WithInviteComposer. Never nil.
	inviteComposer InviteComposer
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

// NewService wires a Service over an EventStore. If the store also implements
// GameStore / FollowStore / GameInviteStore (the dalgo store does), those
// capabilities are enabled. Optional ServiceOptions (e.g. WithInviteComposer)
// inject the composition seam; without them the Service runs fully standalone.
func NewService(store EventStore, opts ...ServiceOption) *Service {
	s := &Service{store: store, inviteComposer: NewInviteComposerTODO()}
	if gs, ok := store.(GameStore); ok {
		s.games = gs
	}
	if fs, ok := store.(FollowStore); ok {
		s.follows = fs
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
	if scheduledMs != nil {
		g.ScheduledMs = *scheduledMs
	}
	if location != nil {
		g.Location = *location
	}
	if err := s.games.UpdateGame(ctx, g); err != nil {
		return GameRecord{}, err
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
func (s *Service) Append(ctx context.Context, gameID string, e et.Event) (AppendResult, error) {
	if e.EventID == "" || e.Type == "" {
		return AppendResult{}, ErrInvalidEvent
	}
	if !IsAuthorized(e.Source, e.Type) {
		return AppendResult{}, ErrUnauthorizedSource
	}
	added, err := s.store.Append(ctx, gameID, e)
	if err != nil {
		return AppendResult{}, err
	}
	if !added {
		return AppendResult{EventID: e.EventID, Applied: false, Status: "already-processed"}, nil
	}
	return AppendResult{EventID: e.EventID, Applied: true, Status: "appended"}, nil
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
