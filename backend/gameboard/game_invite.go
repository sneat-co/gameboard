package gameboard

// game_invite.go is the "basketball game-invites" backend the roadmap doc's
// §8.2 Phase 1 calls for: a coach organizes a game/practice for THEIR OWN
// team's season roster (distinct from game.go's GameRecord — two competing
// teams, live-scored), invites the roster by link, parents RSVP on behalf of
// their kid (the parent-proxy model), and the coach watches the roster fill.
//
// Root/global entity (not space-scoped), consolidated single-document storage
// — same rationale as store_dalgo.go's event log: the production DB is
// wrapped by dalgo2memcachegae, which supports Get/Set/Exists but not
// queries, so roster + RSVPs live inline on one doc rather than a
// subcollection. A team's roster is a handful to a few dozen kids, well under
// Firestore's 1 MiB document limit.
//
// Reuse decision (backstage/docs/roadmaps/gameboard-game-invites.md §8.2):
// this is a self-contained, gameboard-native persistence layer — NOT yet
// composed from calendarius/eventius/invitus/sneat.team, which are either
// unmounted, Go-in-process-only, or 501 stubs today. Each field group below
// carries a `Fable:` marker at the point a later phase would swap it for the
// real facade, mirroring the frontend's game-invite-contract.ts markers.
import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
)

// ErrGameInviteNotFound is returned when a game-invite record does not exist.
var ErrGameInviteNotFound = errors.New("gameboard: game invite not found")

// ErrPlayerNotFound is returned when an RSVP targets a playerId not on the
// game invite's roster.
var ErrPlayerNotFound = errors.New("gameboard: player not on roster")

// ErrInvalidGameInvite is returned for structurally invalid input (missing
// team name, missing player name, unrecognised RSVP status).
var ErrInvalidGameInvite = errors.New("gameboard: invalid game invite")

// ErrInvalidToken is returned when an invite-link token is not a stored opaque
// capability or a valid legacy token for an existing roster player.
var ErrInvalidToken = errors.New("gameboard: invalid invite token")

// ErrInviteTokenCollision is returned when a newly generated opaque token is
// already mapped to a different invite target. The service retries with a new
// candidate; an existing roster token that conflicts fails closed.
var ErrInviteTokenCollision = errors.New("gameboard: invite token collision")

// Sport is the game's sport tag. Only basketball has real game-day semantics
// today (see gameboard-live's "Not Doing" list); others are placeholders that
// generalise the frontend's SPORTS picker.
type Sport string

// RecurringSchedule models (does not yet execute) a weekly recurring
// practice/game — roadmap doc §2.2.1's gap.
//
// Fable: swap to a Calendarius happening
// (`HappeningSlotTiming{Repeats:"weekly", Weekdays:[...]}`,
// calendarius/backend/dbo4calendarius/slot_time.go) once gameboard imports
// facade4calendarius.CreateHappening in-process (roadmap doc §8.2 Phase 2).
type RecurringSchedule struct {
	Enabled bool   `json:"enabled" firestore:"enabled"`
	Weekday string `json:"weekday,omitempty" firestore:"weekday,omitempty"`
	Time    string `json:"time,omitempty" firestore:"time,omitempty"`
}

// RosterPlayer is one kid on the team roster.
//
// Fable: swap to a `sneat-team` season-roster `contactus` person (jersey #,
// position, DOB) linked to a parent via a `linkage` parent↔child /
// guardian-role edge (backstage/spec/features/sports/sneat-team + roles).
// sneat.team's backend is a 501 stub today (roadmap doc §8.1), so
// GuardianName stays the free-text label the organizer/parent typed — no
// real contact or account behind it yet.
type RosterPlayer struct {
	PlayerID     string `json:"playerId" firestore:"playerId"`
	InviteToken  string `json:"inviteToken,omitempty" firestore:"inviteToken,omitempty"`
	Name         string `json:"name" firestore:"name"`
	Jersey       string `json:"jersey,omitempty" firestore:"jersey,omitempty"`
	GuardianName string `json:"guardianName,omitempty" firestore:"guardianName,omitempty"`
}

// RsvpStatus is the attendance answer for one roster player.
type RsvpStatus string

const (
	RsvpGoing RsvpStatus = "going"
	RsvpMaybe RsvpStatus = "maybe"
	RsvpOut   RsvpStatus = "out"
)

// RsvpRecord is one parent's RSVP for one roster kid — the parent-proxy
// write-back the roadmap doc's §2.2.2 gap calls for.
//
// PlayerID is the CONTACT the response is about (the kid); RespondedBy is the
// ACTOR (the parent's display name) who submitted it — these are always kept
// distinct, never collapsed into one "who responded" field, because a minor
// player has no account of its own. RespondedByUID is set only when the
// submission carried a valid bearer token (mirrors eventius's `ViaAccount`,
// rsvp.go) — best-effort account-graph enrichment, never required.
//
// Fable: swap to rsvp-express's `sport-events` vertical's guardian-mediated
// response REQ, writing {contact, role, attendance} onto the calendarius
// happening (backstage/spec/.../rsvp-express/sport-events).
type RsvpRecord struct {
	PlayerID       string     `json:"playerId" firestore:"playerId"`
	Status         RsvpStatus `json:"status" firestore:"status"`
	RespondedBy    string     `json:"respondedBy" firestore:"respondedBy"`
	RespondedByUID string     `json:"respondedByUID,omitempty" firestore:"respondedByUID,omitempty"`
	RespondedAtMs  int64      `json:"respondedAt" firestore:"respondedAt"`
	Note           string     `json:"note,omitempty" firestore:"note,omitempty"`
}

// RsvpSummary is an identity-free attendance aggregate. It is attached only
// to token-projected responses so a parent can see the team's progress without
// receiving another child's roster or RSVP details.
type RsvpSummary struct {
	Total int `json:"total"`
	Going int `json:"going"`
	Maybe int `json:"maybe"`
	Out   int `json:"out"`
}

// GameInviteRecord is the persisted aggregate for one organized game/practice
// + its roster + RSVPs, at /ext/gameboard/gameInvites/{gameInviteID}.
//
// JSON tags match the frontend's GameInviteDoc (game-invite-contract.ts)
// field-for-field so the HTTP response can be typed directly as a
// GameInviteDoc client-side, plus two organizer-authorization fields
// (OrganizerUID, SpaceID) the client doesn't need to see structurally but
// which travel over the wire anyway (extra JSON properties are harmless to a
// TypeScript consumer typing the response as GameInviteDoc).
type GameInviteRecord struct {
	GameInviteID string `json:"gameId"`
	// LiveGameID is the separate scoring aggregate created atomically with this
	// invite. RSVP stays on GameInviteID; live/final notifications use this id.
	LiveGameID   string `json:"liveGameId,omitempty"`
	Sport        Sport  `json:"sport"`
	TeamName     string `json:"teamName"`
	OpponentName string `json:"opponentName,omitempty"`
	ScheduledMs  int64  `json:"scheduledMs"`
	Venue        string `json:"venue,omitempty"`
	// PlayersNeeded is the team/coach-set target ("need 10"); the fill count
	// ("have 6") is a fold over Responses, computed client-side by
	// roster-fill.ts (or server-side — the roadmap doc leaves this either/or).
	PlayersNeeded int               `json:"playersNeeded"`
	Recurring     RecurringSchedule `json:"recurring"`
	OrganizerName string            `json:"organizerName"`
	// OrganizerUID is the authenticated creator (stamped server-side from the
	// bearer token, never client-supplied) — the space/roster owner once
	// sneat.team ships; SpaceID is the forward-compatible seam for that (empty
	// for an ad-hoc, non-team-linked game, mirroring et.Side.SpaceID in
	// game.go).
	OrganizerUID string                `json:"organizerUID"`
	SpaceID      string                `json:"spaceID,omitempty"`
	Roster       []RosterPlayer        `json:"roster"`
	Responses    map[string]RsvpRecord `json:"responses"`
	RsvpSummary  *RsvpSummary          `json:"rsvpSummary,omitempty"`
	CreatedAtMs  int64                 `json:"createdAt"`
	UpdatedAtMs  int64                 `json:"updatedAt"`
	// HappeningID and InviteRefs are the Phase 2 (#29) composition back-links:
	// when this game invite was created inside a space (SpaceID set) and a real
	// InviteComposer was wired (mounted build), they hold the calendarius
	// happening id the game was scheduled onto and the shared invitus invite-
	// record ids minted for the roster. Both are empty for a standalone game
	// invite — the shareable link never depends on them (see CreateGameInvite).
	// Additive JSON fields: harmless extra properties to a GameInviteDoc consumer.
	HappeningID string   `json:"happeningID,omitempty"`
	InviteRefs  []string `json:"inviteRefs,omitempty"`
}

// CreateRosterPlayerInput is a roster player before a playerId is assigned
// (mirrors the frontend's Omit<RosterPlayer, 'playerId'>).
type CreateRosterPlayerInput struct {
	Name         string `json:"name"`
	Jersey       string `json:"jersey,omitempty"`
	GuardianName string `json:"guardianName,omitempty"`
}

// CreateGameInviteInput is the body of "organize a game" (mirrors the
// frontend's CreateGameInviteInput in game-invite-store.ts).
type CreateGameInviteInput struct {
	Sport         Sport                     `json:"sport"`
	TeamName      string                    `json:"teamName"`
	OpponentName  string                    `json:"opponentName,omitempty"`
	ScheduledMs   int64                     `json:"scheduledMs"`
	Venue         string                    `json:"venue,omitempty"`
	PlayersNeeded int                       `json:"playersNeeded"`
	Recurring     RecurringSchedule         `json:"recurring"`
	OrganizerName string                    `json:"organizerName"`
	Roster        []CreateRosterPlayerInput `json:"roster"`
	// SpaceID, when non-empty, marks this as a game organized INSIDE a
	// sneat-team/spaceus space (the mounted-in-the-Sneat-app context). It is the
	// signal that flips CreateGameInvite from the standalone lightweight path to
	// the shared-facade composition path (Phase 2 #29). Empty for a standalone /
	// ad-hoc game (the gameboard.live web UI and @GameBoardLiveBot never set it).
	SpaceID string `json:"spaceID,omitempty"`
}

// SubmitRsvpInput is one parent-proxy RSVP submission (by token).
type SubmitRsvpInput struct {
	PlayerID    string
	Status      RsvpStatus
	RespondedBy string
	Note        string
}

// GameInviteStore persists the game-invite aggregate + the organizer/
// participant lookup indexes.
type GameInviteStore interface {
	CreateGameInvite(ctx context.Context, g GameInviteRecord) error
	GetGameInvite(ctx context.Context, gameInviteID string) (GameInviteRecord, error)
	// AddRosterPlayer appends player and returns the updated record. Returns
	// ErrGameInviteNotFound if gameInviteID doesn't exist.
	AddRosterPlayer(ctx context.Context, gameInviteID string, player RosterPlayer) (GameInviteRecord, error)
	// SubmitRsvp upserts rsvp keyed by rsvp.PlayerID (idempotent: resubmitting
	// for the same player overwrites rather than duplicates — the map key IS
	// the idempotency key). Returns ErrGameInviteNotFound /
	// ErrPlayerNotFound as appropriate.
	SubmitRsvp(ctx context.Context, gameInviteID string, rsvp RsvpRecord) (GameInviteRecord, error)
	// ListGameInvitesByOrganizer returns games organizerUID created.
	ListGameInvitesByOrganizer(ctx context.Context, organizerUID string) ([]GameInviteRecord, error)
	// ListGameInvitesByParticipant returns games accountID has RSVP'd to
	// (while authenticated) — the "invited" half of "my games".
	ListGameInvitesByParticipant(ctx context.Context, accountID string) ([]GameInviteRecord, error)
	// PutGameInviteParticipant idempotently records that accountID
	// participated in gameInviteID (best-effort index maintenance).
	PutGameInviteParticipant(ctx context.Context, accountID, gameInviteID string) error
}

// LinkedGameInviteStore atomically creates the invite and its scoring game.
// Hosts without this DAL capability fail closed rather than issuing a Telegram
// follow link that can never receive live/final notifications.
type LinkedGameInviteStore interface {
	CreateLinkedGameInvite(ctx context.Context, invite GameInviteRecord, live GameRecord) error
}

// GameInviteTokenStore resolves opaque RSVP capability tokens without exposing
// either aggregate or player ids in the URL.
type GameInviteTokenStore interface {
	GetGameInviteToken(ctx context.Context, token string) (GameInviteToken, error)
}

// GameInviteTokenProvisioner atomically ensures that a roster player has an
// opaque token and that the corresponding lookup mapping exists. Authorization
// is checked inside the same transaction as the writes so a stale organizer
// read can never authorize a backfill.
type GameInviteTokenProvisioner interface {
	EnsureRosterPlayerInviteToken(ctx context.Context, gameInviteID, playerID, organizerUID, candidateToken string) (string, error)
}

type GameInviteToken struct {
	GameInviteID string
	PlayerID     string
}

const (
	gameInvitesCollection            = "gameInvites"
	gameInviteParticipantsCollection = "gameInviteParticipants"
	gameInviteTokensCollection       = "gameInviteTokens"
)

func gameInviteKey(gameInviteID string) *record.Key {
	root := record.NewKeyWithID(extCollection, moduleID)
	return record.NewKeyWithParentAndID(root, gameInvitesCollection, gameInviteID)
}

func gameInviteParticipantKey(accountID, gameInviteID string) *record.Key {
	root := record.NewKeyWithID(extCollection, moduleID)
	id := accountID + ":" + gameInviteID
	return record.NewKeyWithParentAndID(root, gameInviteParticipantsCollection, id)
}

func gameInviteTokenKey(token string) *record.Key {
	root := record.NewKeyWithID(extCollection, moduleID)
	return record.NewKeyWithParentAndID(root, gameInviteTokensCollection, token)
}

type gameInviteTokenDBO struct {
	GameInviteID string `json:"gameInviteID" firestore:"gameInviteID"`
	PlayerID     string `json:"playerID" firestore:"playerID"`
}

// gameInviteDBO is the persisted form of GameInviteRecord. Both `json` and
// `firestore` tags are set to the same names: dalgo2memory's WhereField
// filter (the in-memory test adapter) matches on the `json` tag, while
// dalgo2firestore (production) matches on `firestore` — same dual-tag
// convention as followDBO/eventLogDBO, required for ListGameInvitesByOrganizer
// to actually find rows under both adapters.
type gameInviteDBO struct {
	LiveGameID    string                `json:"liveGameId,omitempty" firestore:"liveGameId,omitempty"`
	Sport         Sport                 `json:"sport" firestore:"sport"`
	TeamName      string                `json:"teamName" firestore:"teamName"`
	OpponentName  string                `json:"opponentName,omitempty" firestore:"opponentName,omitempty"`
	ScheduledMs   int64                 `json:"scheduledMs" firestore:"scheduledMs"`
	Venue         string                `json:"venue,omitempty" firestore:"venue,omitempty"`
	PlayersNeeded int                   `json:"playersNeeded" firestore:"playersNeeded"`
	Recurring     RecurringSchedule     `json:"recurring" firestore:"recurring"`
	OrganizerName string                `json:"organizerName" firestore:"organizerName"`
	OrganizerUID  string                `json:"organizerUID" firestore:"organizerUID"`
	SpaceID       string                `json:"spaceID,omitempty" firestore:"spaceID,omitempty"`
	Roster        []RosterPlayer        `json:"roster" firestore:"roster"`
	Responses     map[string]RsvpRecord `json:"responses" firestore:"responses"`
	CreatedAtMs   int64                 `json:"createdAt" firestore:"createdAt"`
	UpdatedAtMs   int64                 `json:"updatedAt" firestore:"updatedAt"`
	HappeningID   string                `json:"happeningID,omitempty" firestore:"happeningID,omitempty"`
	InviteRefs    []string              `json:"inviteRefs,omitempty" firestore:"inviteRefs,omitempty"`
}

func (g GameInviteRecord) toDBO() gameInviteDBO {
	return gameInviteDBO{
		LiveGameID: g.LiveGameID,
		Sport:      g.Sport, TeamName: g.TeamName, OpponentName: g.OpponentName,
		ScheduledMs: g.ScheduledMs, Venue: g.Venue, PlayersNeeded: g.PlayersNeeded,
		Recurring: g.Recurring, OrganizerName: g.OrganizerName, OrganizerUID: g.OrganizerUID,
		SpaceID: g.SpaceID, Roster: g.Roster, Responses: g.Responses,
		CreatedAtMs: g.CreatedAtMs, UpdatedAtMs: g.UpdatedAtMs,
		HappeningID: g.HappeningID, InviteRefs: g.InviteRefs,
	}
}

func (dbo gameInviteDBO) toRecord(gameInviteID string) GameInviteRecord {
	responses := dbo.Responses
	if responses == nil {
		responses = map[string]RsvpRecord{}
	}
	roster := dbo.Roster
	if roster == nil {
		roster = []RosterPlayer{}
	}
	return GameInviteRecord{
		GameInviteID: gameInviteID, LiveGameID: dbo.LiveGameID, Sport: dbo.Sport, TeamName: dbo.TeamName, OpponentName: dbo.OpponentName,
		ScheduledMs: dbo.ScheduledMs, Venue: dbo.Venue, PlayersNeeded: dbo.PlayersNeeded,
		Recurring: dbo.Recurring, OrganizerName: dbo.OrganizerName, OrganizerUID: dbo.OrganizerUID,
		SpaceID: dbo.SpaceID, Roster: roster, Responses: responses,
		CreatedAtMs: dbo.CreatedAtMs, UpdatedAtMs: dbo.UpdatedAtMs,
		HappeningID: dbo.HappeningID, InviteRefs: dbo.InviteRefs,
	}
}

// CreateLinkedGameInvite stores the invite and live-scoring game in one
// datastore transaction. Splitting these writes would leave a roster pointing
// at a non-existent live/follow target if either write failed.
func (s *dalgoStore) CreateLinkedGameInvite(ctx context.Context, invite GameInviteRecord, live GameRecord) error {
	inviteDBO := invite.toDBO()
	liveDBO := gameRecordDBO{Home: live.Home, Away: live.Away, ScheduledMs: live.ScheduledMs, Location: live.Location, Status: live.Status, CreatedFields: live.CreatedFields}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		liveRec := record.NewRecordWithData(gameKey(live.GameID), &liveDBO)
		liveRec.SetError(nil)
		if err := tx.Set(ctx, liveRec); err != nil {
			return fmt.Errorf("failed to create linked live game: %w", err)
		}
		inviteRec := record.NewRecordWithData(gameInviteKey(invite.GameInviteID), &inviteDBO)
		inviteRec.SetError(nil)
		if err := tx.Set(ctx, inviteRec); err != nil {
			return fmt.Errorf("failed to create linked game invite: %w", err)
		}
		for _, player := range invite.Roster {
			tokenRec := record.NewRecordWithData(gameInviteTokenKey(player.InviteToken), &gameInviteTokenDBO{GameInviteID: invite.GameInviteID, PlayerID: player.PlayerID})
			tokenRec.SetError(nil)
			if err := tx.Set(ctx, tokenRec); err != nil {
				return fmt.Errorf("failed to create invite token: %w", err)
			}
		}
		return nil
	})
}

// gameInviteParticipantDBO is a {accountID, gameInviteID} edge — same
// composite-key-doc idea as followDBO, so "has accountID ever RSVP'd to
// gameInviteID" is idempotent and queryable by accountID. See gameInviteDBO's
// doc comment for why both `json` and `firestore` tags are needed.
type gameInviteParticipantDBO struct {
	AccountID    string `json:"accountID" firestore:"accountID"`
	GameInviteID string `json:"gameInviteID" firestore:"gameInviteID"`
}

// CreateGameInvite writes the game-invite record at
// /ext/gameboard/gameInvites/{gameInviteID}.
func (s *dalgoStore) CreateGameInvite(ctx context.Context, g GameInviteRecord) error {
	dbo := g.toDBO()
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec := record.NewRecordWithData(gameInviteKey(g.GameInviteID), &dbo)
		rec.SetError(nil) // mark data valid for write (dalgo2firestore reads record.Data())
		if err := tx.Set(ctx, rec); err != nil {
			return fmt.Errorf("failed to create game invite: %w", err)
		}
		return nil
	})
}

// GetGameInvite reads the game-invite record.
func (s *dalgoStore) GetGameInvite(ctx context.Context, gameInviteID string) (GameInviteRecord, error) {
	var dbo gameInviteDBO
	err := s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		rec := record.NewRecordWithData(gameInviteKey(gameInviteID), &dbo)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return ErrGameInviteNotFound
			}
			return fmt.Errorf("failed to read game invite: %w", err)
		}
		return nil
	})
	if err != nil {
		return GameInviteRecord{}, err
	}
	return dbo.toRecord(gameInviteID), nil
}

// AddRosterPlayer appends player within a single read-write transaction
// (read-modify-write over the consolidated doc — same shape as
// store_dalgo.go's Append over the event-log doc).
func (s *dalgoStore) AddRosterPlayer(ctx context.Context, gameInviteID string, player RosterPlayer) (GameInviteRecord, error) {
	var out GameInviteRecord
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var dbo gameInviteDBO
		rec := record.NewRecordWithData(gameInviteKey(gameInviteID), &dbo)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return ErrGameInviteNotFound
			}
			return fmt.Errorf("failed to read game invite: %w", err)
		}
		dbo.Roster = append(dbo.Roster, player)
		dbo.UpdatedAtMs = nowFunc().UnixMilli()
		wrec := record.NewRecordWithData(gameInviteKey(gameInviteID), &dbo)
		wrec.SetError(nil)
		if err := tx.Set(ctx, wrec); err != nil {
			return fmt.Errorf("failed to add roster player: %w", err)
		}
		tokenRec := record.NewRecordWithData(gameInviteTokenKey(player.InviteToken), &gameInviteTokenDBO{GameInviteID: gameInviteID, PlayerID: player.PlayerID})
		tokenRec.SetError(nil)
		if err := tx.Set(ctx, tokenRec); err != nil {
			return fmt.Errorf("failed to create invite token: %w", err)
		}
		out = dbo.toRecord(gameInviteID)
		return nil
	})
	if err != nil {
		return GameInviteRecord{}, err
	}
	return out, nil
}

func (s *dalgoStore) GetGameInviteToken(ctx context.Context, token string) (GameInviteToken, error) {
	if token == "" {
		return GameInviteToken{}, ErrInvalidToken
	}
	var dbo gameInviteTokenDBO
	err := s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		rec := record.NewRecordWithData(gameInviteTokenKey(token), &dbo)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return ErrInvalidToken
			}
			return fmt.Errorf("failed to read invite token: %w", err)
		}
		return nil
	})
	if err != nil {
		return GameInviteToken{}, err
	}
	return GameInviteToken(dbo), nil
}

// EnsureRosterPlayerInviteToken repairs legacy roster rows that predate
// server-minted invite tokens. The aggregate update and opaque-token mapping
// are one transaction. Repeating or concurrently retrying the operation
// returns the already-persisted token, and never mints a client-derived id.
func (s *dalgoStore) EnsureRosterPlayerInviteToken(ctx context.Context, gameInviteID, playerID, organizerUID, candidateToken string) (string, error) {
	if candidateToken == "" {
		return "", ErrInvalidToken
	}
	var out string
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var dbo gameInviteDBO
		inviteRec := record.NewRecordWithData(gameInviteKey(gameInviteID), &dbo)
		if err := tx.Get(ctx, inviteRec); err != nil {
			if record.IsNotFound(err) {
				return ErrGameInviteNotFound
			}
			return fmt.Errorf("failed to read game invite: %w", err)
		}
		if organizerUID == "" || dbo.OrganizerUID != organizerUID {
			return ErrNotAuthorized
		}

		playerIndex := -1
		for i := range dbo.Roster {
			if dbo.Roster[i].PlayerID == playerID {
				playerIndex = i
				break
			}
		}
		if playerIndex < 0 {
			return ErrPlayerNotFound
		}

		token := dbo.Roster[playerIndex].InviteToken
		assignToken := token == ""
		if assignToken {
			token = candidateToken
		}

		// Firestore requires all transaction reads before writes. Check for a
		// collision (or an already-correct mapping) before changing either doc.
		var mapped gameInviteTokenDBO
		tokenRec := record.NewRecordWithData(gameInviteTokenKey(token), &mapped)
		mappingMissing := false
		if err := tx.Get(ctx, tokenRec); err != nil {
			if record.IsNotFound(err) {
				mappingMissing = true
			} else {
				return fmt.Errorf("failed to read invite token mapping: %w", err)
			}
		} else if mapped.GameInviteID != gameInviteID || mapped.PlayerID != playerID {
			return ErrInviteTokenCollision
		}

		if assignToken {
			dbo.Roster[playerIndex].InviteToken = token
			dbo.UpdatedAtMs = nowFunc().UnixMilli()
			writeInvite := record.NewRecordWithData(gameInviteKey(gameInviteID), &dbo)
			writeInvite.SetError(nil)
			if err := tx.Set(ctx, writeInvite); err != nil {
				return fmt.Errorf("failed to persist roster invite token: %w", err)
			}
		}
		if mappingMissing {
			writeMapping := record.NewRecordWithData(gameInviteTokenKey(token), &gameInviteTokenDBO{GameInviteID: gameInviteID, PlayerID: playerID})
			writeMapping.SetError(nil)
			if err := tx.Set(ctx, writeMapping); err != nil {
				return fmt.Errorf("failed to persist invite token mapping: %w", err)
			}
		}
		out = token
		return nil
	})
	if err != nil {
		return "", err
	}
	return out, nil
}

// SubmitRsvp upserts rsvp keyed by rsvp.PlayerID within a single read-write
// transaction. Idempotent: resubmitting for the same player (e.g. a parent
// changing their mind, or a retried request) overwrites the same map entry
// rather than accumulating duplicates.
func (s *dalgoStore) SubmitRsvp(ctx context.Context, gameInviteID string, rsvp RsvpRecord) (GameInviteRecord, error) {
	var out GameInviteRecord
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var dbo gameInviteDBO
		rec := record.NewRecordWithData(gameInviteKey(gameInviteID), &dbo)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return ErrGameInviteNotFound
			}
			return fmt.Errorf("failed to read game invite: %w", err)
		}
		found := false
		for _, p := range dbo.Roster {
			if p.PlayerID == rsvp.PlayerID {
				found = true
				break
			}
		}
		if !found {
			return ErrPlayerNotFound
		}
		if dbo.Responses == nil {
			dbo.Responses = map[string]RsvpRecord{}
		}
		dbo.Responses[rsvp.PlayerID] = rsvp
		dbo.UpdatedAtMs = nowFunc().UnixMilli()
		wrec := record.NewRecordWithData(gameInviteKey(gameInviteID), &dbo)
		wrec.SetError(nil)
		if err := tx.Set(ctx, wrec); err != nil {
			return fmt.Errorf("failed to submit rsvp: %w", err)
		}
		out = dbo.toRecord(gameInviteID)
		return nil
	})
	if err != nil {
		return GameInviteRecord{}, err
	}
	return out, nil
}

// ListGameInvitesByOrganizer queries gameInvites where organizerUID == uid
// (same WhereField query pattern as follow.go's ListFollows).
func (s *dalgoStore) ListGameInvitesByOrganizer(ctx context.Context, organizerUID string) ([]GameInviteRecord, error) {
	root := record.NewKeyWithID(extCollection, moduleID)
	q := dal.From(dal.NewCollectionRef(gameInvitesCollection, "", root)).NewQuery().
		WhereField("organizerUID", dal.Equal, organizerUID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(gameInvitesCollection, reflect.String, new(gameInviteDBO))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, s.db)
	if err != nil {
		return nil, fmt.Errorf("failed to list organized game invites: %w", err)
	}
	out := make([]GameInviteRecord, 0, len(records))
	for _, rec := range records {
		dbo := rec.Data().(*gameInviteDBO)
		id, _ := rec.Key().ID.(string)
		out = append(out, dbo.toRecord(id))
	}
	return out, nil
}

// PutGameInviteParticipant idempotently records that accountID participated
// in gameInviteID (composite-key doc, same idea as follow.go's followKey).
func (s *dalgoStore) PutGameInviteParticipant(ctx context.Context, accountID, gameInviteID string) error {
	dbo := gameInviteParticipantDBO{AccountID: accountID, GameInviteID: gameInviteID}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec := record.NewRecordWithData(gameInviteParticipantKey(accountID, gameInviteID), &dbo)
		rec.SetError(nil)
		if err := tx.Set(ctx, rec); err != nil {
			return fmt.Errorf("failed to write game-invite participant index: %w", err)
		}
		return nil
	})
}

// ListGameInvitesByParticipant queries the participant index for accountID,
// then reads each referenced game invite. A stale index entry (the game was
// somehow removed) is skipped rather than failing the whole list.
func (s *dalgoStore) ListGameInvitesByParticipant(ctx context.Context, accountID string) ([]GameInviteRecord, error) {
	root := record.NewKeyWithID(extCollection, moduleID)
	q := dal.From(dal.NewCollectionRef(gameInviteParticipantsCollection, "", root)).NewQuery().
		WhereField("accountID", dal.Equal, accountID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(gameInviteParticipantsCollection, reflect.String, new(gameInviteParticipantDBO))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, s.db)
	if err != nil {
		return nil, fmt.Errorf("failed to list game-invite participant index: %w", err)
	}
	out := make([]GameInviteRecord, 0, len(records))
	for _, rec := range records {
		dbo := rec.Data().(*gameInviteParticipantDBO)
		g, err := s.GetGameInvite(ctx, dbo.GameInviteID)
		if err != nil {
			if errors.Is(err, ErrGameInviteNotFound) {
				continue
			}
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}
