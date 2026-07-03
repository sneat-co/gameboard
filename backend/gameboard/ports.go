package gameboard

import (
	"context"
	"errors"
)

// ports.go defines the GameBoard Phase 2 (#29) composition seam: the small,
// dependency-free "ports" through which a GameBoard game invite composes onto
// the shared Sneat ecosystem facades — invitus (invitations), calendarius (the
// happening/schedule) and sneat-team/spaceus (membership + notification
// fan-out) — WHEN GameBoard is mounted inside the Sneat space app.
//
// Why a port+adopter seam rather than a direct import (mirrors eventius):
// GameBoard can run STANDALONE (peer to the gameboard.live web UI and the
// @GameBoardLiveBot) OR MOUNTED inside sneat-go. The shared facades
// (facade4invitus.CreateOrReuseInviteToContact, facade4calendarius.CreateHappening,
// facade4spaceus.GetSpace, facade4notificator.Notify) pull in the whole
// sneat-core-modules / contactus-ext / sneat-go-core dependency tree, and this
// gameboard backend module is built in a public-only CI. Importing them
// directly would be both a dependency-weight and an import-cycle hazard. So the
// gameboard module stays dependency-free (its go.mod requires only dalgo +
// gameboard-ext + strongoapp) and the MOUNTED build injects the real behaviour
// through these ports — exactly the pattern eventius uses
// (eventius/backend/eventius/ports.go + sneat-go/pkg/modules/eventius/adapters.go).
//
// Standalone builds wire the no-op adapter (adapters.go, NewInviteComposerTODO):
// CreateGameInvite keeps its lightweight, self-contained invite-link token path
// (game_invite.go's encode/decodeInviteToken) and never reaches across a module
// boundary. This is the "do not lose functionality" guarantee: the shareable
// link works identically standalone and mounted; composition is ADDITIVE.

// ErrNotSpaceMember is returned by an InviteComposer when the organizer is not
// a member of the space a game invite is being linked to. The service maps it
// to a fatal authorization failure (a caller asked to organize a game inside a
// space they do not belong to). Every OTHER composition error is treated as
// best-effort (the core game invite is still persisted — see CreateGameInvite).
var ErrNotSpaceMember = errors.New("gameboard: organizer is not a member of the space")

// ComposeInviteTarget is one roster player the composer should mint a shared
// invite for, carrying the SAME opaque invite-link token the standalone path
// mints (encodeInviteToken) so the composed invitus record and the shareable
// link stay in sync. Name/GuardianName are passed so the adopter can label the
// invitus/contactus record without a second read back into gameboard.
type ComposeInviteTarget struct {
	PlayerID     string
	Name         string
	GuardianName string
	Token        string
}

// ComposeInviteRequest is everything the host adapter needs to compose a
// freshly-created, space-linked game invite onto the shared facades, WITHOUT
// the adapter having to read anything back out of gameboard. It is a
// gameboard-own type (like eventius's HappeningSpec / RecordAttendanceRequest)
// so the gameboard module needs no calendarius / invitus / spaceus import.
type ComposeInviteRequest struct {
	// SpaceID is the sneat-team/spaceus space the game is organized within
	// (never empty when the composer is invoked).
	SpaceID string
	// GameInviteID is the id of the already-generated game-invite aggregate the
	// composed records should reference back to.
	GameInviteID string
	// OrganizerUID is the authenticated organizer (membership is checked against
	// this; the composed happening/invites are created as this user).
	OrganizerUID  string
	OrganizerName string
	Sport         Sport
	TeamName      string
	OpponentName  string
	// ScheduledMs is the game start (epoch millis) the calendarius happening is
	// scheduled onto.
	ScheduledMs int64
	Venue       string
	// Targets is one entry per roster player to invite (may be empty for a game
	// organized before its roster is filled).
	Targets []ComposeInviteTarget
}

// ComposeInviteResult reports the shared-facade records the adopter created, so
// the service can link them back onto the persisted game invite. All fields are
// optional: an adopter that only creates a happening (no per-player invites)
// returns just HappeningID, and the no-op adapter returns the zero value.
type ComposeInviteResult struct {
	// HappeningID is the calendarius happening the game was scheduled onto.
	HappeningID string
	// InviteRefs are the ids of the shared invitus invite records created (one
	// per target, typically).
	InviteRefs []string
}

// InviteComposer is the DI port through which a MOUNTED GameBoard composes a
// space-linked game invite onto the shared ecosystem facades. The real adopter
// (in sneat-go/pkg/modules/gameboard) calls facade4spaceus.GetSpace to gate on
// membership, facade4calendarius.CreateHappening to schedule the game,
// facade4invitus.CreateOrReuseInviteToContact to mint the shared invite
// records, and facade4notificator.Notify to fan out to the space — the same
// facades the eventius adopter reuses. Tests inject a fake; the standalone
// build injects the no-op (NewInviteComposerTODO).
type InviteComposer interface {
	// ComposeGameInvite is invoked by CreateGameInvite ONLY when the game invite
	// carries a SpaceID (mounted-in-a-space context). It must return
	// ErrNotSpaceMember when req.OrganizerUID is not a member of req.SpaceID (the
	// service maps this to a fatal authorization error). Any OTHER error is
	// treated as best-effort by the service: the game invite is still persisted
	// and the shareable token link still works — composition never loses the
	// core functionality (mirrors eventius's best-effort RSVP enrichment).
	ComposeGameInvite(ctx context.Context, req ComposeInviteRequest) (ComposeInviteResult, error)
}
