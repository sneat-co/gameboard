package gameboard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
	"github.com/strongo/strongoapp/with"
)

// ErrGameInviteStoreUnconfigured is returned when the wired store does not
// implement GameInviteStore (mirrors "game store not configured" in service.go).
var ErrGameInviteStoreUnconfigured = errors.New("gameboard: game-invite store not configured")

// GameInviteByTokenResult is the resolved read for a public invite-link visit:
// a privacy-projected game plus the one roster player the opaque capability
// targets. The token never grants access to the organizer roster.
type GameInviteByTokenResult struct {
	Game           GameInviteRecord
	TargetPlayerID string
	// FollowGameID is the one intentionally shareable scoring identifier. It
	// can only be used to construct the Telegram follow handoff, never to
	// mutate scoring (AppendAs requires the organizer account).
	FollowGameID string
}

// resolveInviteToken accepts current server-minted opaque mappings and the
// explicit pre-launch compatibility shape used by already-issued links. The
// legacy form is never minted now; it is limited to its exact base64url JSON
// {gameId,playerId} shape and still passes the same roster membership/privacy/
// account gates below. This preserves old links without silently widening a
// generic token decoder into a new authorization mechanism.
func (s *Service) resolveInviteToken(ctx context.Context, token string) (GameInviteToken, error) {
	tokens, ok := s.store.(GameInviteTokenStore)
	if !ok {
		return GameInviteToken{}, ErrInvalidToken
	}
	resolved, err := tokens.GetGameInviteToken(ctx, token)
	if err == nil {
		return resolved, nil
	}
	legacy, ok := decodeLegacyInviteToken(token)
	if !ok {
		return GameInviteToken{}, ErrInvalidToken
	}
	return legacy, nil
}

func decodeLegacyInviteToken(token string) (GameInviteToken, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return GameInviteToken{}, false
	}
	var payload struct {
		GameID   string `json:"gameId"`
		PlayerID string `json:"playerId"`
	}
	if json.Unmarshal(raw, &payload) != nil || strings.TrimSpace(payload.GameID) == "" || strings.TrimSpace(payload.PlayerID) == "" {
		return GameInviteToken{}, false
	}
	return GameInviteToken{GameInviteID: payload.GameID, PlayerID: payload.PlayerID}, true
}

// tokenInviteView is the minimum parent-facing projection for one RSVP
// capability. It deliberately excludes every other minor/guardian, all RSVP
// attribution and notes, and every capability token; organizer roster reads
// retain the full record. found is false for a stale token mapping.
func tokenInviteView(g GameInviteRecord, playerID string) (view GameInviteRecord, found bool) {
	var target RosterPlayer
	for _, player := range g.Roster {
		if player.PlayerID == playerID {
			target = player
			target.InviteToken = ""
			target.GuardianName = ""
			found = true
			break
		}
	}
	if !found {
		return GameInviteRecord{}, false
	}
	responses := map[string]RsvpRecord{}
	if response, ok := g.Responses[playerID]; ok {
		// The cold-link page needs only a status for aggregate fill and its
		// target response. The response actor, note, and timestamp stay private.
		responses[playerID] = RsvpRecord{PlayerID: playerID, Status: response.Status}
	}
	summary := rsvpSummary(g.Roster, g.Responses)
	g.Roster = []RosterPlayer{target}
	g.Responses = responses
	g.RsvpSummary = summary
	g.OrganizerUID = ""
	g.SpaceID = ""
	// A token recipient can RSVP, not discover/control the linked scoring game.
	g.LiveGameID = ""
	g.InviteRefs = nil
	return g, true
}

func rsvpSummary(roster []RosterPlayer, responses map[string]RsvpRecord) *RsvpSummary {
	summary := &RsvpSummary{Total: len(roster)}
	for _, response := range responses {
		switch response.Status {
		case RsvpGoing:
			summary.Going++
		case RsvpMaybe:
			summary.Maybe++
		case RsvpOut:
			summary.Out++
		}
	}
	return summary
}

// participantInviteView is the identity-free "my games" teaser for a parent
// who RSVP'd. Only the organizer can receive roster data or the linked scoring
// id; the participant needs enough schedule/team metadata to recognize it.
func participantInviteView(g GameInviteRecord) GameInviteRecord {
	g.OrganizerUID = ""
	g.SpaceID = ""
	g.LiveGameID = ""
	g.Roster = nil
	g.Responses = nil
	g.HappeningID = ""
	g.InviteRefs = nil
	return g
}

// CreateGameInvite creates a new game-invite aggregate — the "organize a
// game" step (roadmap doc MVP item 1). organizerUID is the authenticated
// caller, stamped server-side (never client-supplied), mirroring
// Service.CreateGame's createdBy.
func (s *Service) CreateGameInvite(ctx context.Context, organizerUID string, input CreateGameInviteInput) (GameInviteRecord, error) {
	if s.gameInvites == nil {
		return GameInviteRecord{}, ErrGameInviteStoreUnconfigured
	}
	teamName := strings.TrimSpace(input.TeamName)
	if teamName == "" {
		return GameInviteRecord{}, ErrInvalidGameInvite
	}
	organizerName := strings.TrimSpace(input.OrganizerName)
	if organizerName == "" {
		organizerName = "Coach"
	}
	roster := make([]RosterPlayer, 0, len(input.Roster))
	for _, p := range input.Roster {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue // a blank draft row is silently dropped, mirroring the
			// frontend's addPlayer guard (draftName().trim() must be non-empty
			// before the button is even enabled).
		}
		roster = append(roster, RosterPlayer{
			PlayerID:     newGameID(), // generic dashless-hex id generator (game.go), reused for roster player ids too
			InviteToken:  newGameID(), // opaque random capability; mapping is persisted atomically with the invite
			Name:         name,
			Jersey:       strings.TrimSpace(p.Jersey),
			GuardianName: strings.TrimSpace(p.GuardianName),
		})
	}
	now := nowFunc().UnixMilli()
	g := GameInviteRecord{
		GameInviteID:  newGameID(),
		LiveGameID:    newGameID(),
		Sport:         input.Sport,
		TeamName:      teamName,
		OpponentName:  strings.TrimSpace(input.OpponentName),
		ScheduledMs:   input.ScheduledMs,
		Venue:         strings.TrimSpace(input.Venue),
		PlayersNeeded: input.PlayersNeeded,
		Recurring:     input.Recurring,
		OrganizerName: organizerName,
		OrganizerUID:  organizerUID,
		SpaceID:       strings.TrimSpace(input.SpaceID),
		Roster:        roster,
		Responses:     map[string]RsvpRecord{},
		CreatedAtMs:   now,
		UpdatedAtMs:   now,
	}
	live := GameRecord{
		GameID:      g.LiveGameID,
		Home:        et.Side{Name: g.TeamName},
		Away:        et.Side{Name: g.OpponentName},
		ScheduledMs: g.ScheduledMs,
		Location:    g.Venue,
		Status:      et.StatusScheduled,
		CreatedFields: with.CreatedFields{
			CreatedAtField: with.CreatedAtField{CreatedAt: nowFunc()},
			CreatedByField: with.CreatedByField{CreatedBy: organizerUID},
		},
	}
	if live.Away.Name == "" {
		live.Away.Name = "TBD"
	}
	// Phase 2 (#29): when the game is organized INSIDE a space (mounted-in-the-
	// Sneat-app context — SpaceID set), compose it onto the shared ecosystem
	// facades (invitus invite records + calendarius happening + membership/
	// notification fan-out) through the InviteComposer port. Standalone games
	// (no SpaceID) skip this entirely and keep the lightweight token path.
	if err := s.composeIfMounted(ctx, &g); err != nil {
		return GameInviteRecord{}, err // only a fatal membership rejection reaches here
	}
	linkedStore, ok := s.store.(LinkedGameInviteStore)
	if !ok {
		return GameInviteRecord{}, ErrGameInviteStoreUnconfigured
	}
	if err := linkedStore.CreateLinkedGameInvite(ctx, g, live); err != nil {
		return GameInviteRecord{}, err
	}
	return g, nil
}

// composeIfMounted routes a freshly-built (not-yet-persisted) space-linked game
// invite through the InviteComposer port, mutating g in place with the composed
// happening + invite back-links on success. It is a no-op when g.SpaceID is
// empty (standalone) or when only the no-op composer is wired.
//
// Error policy (the "do not lose functionality" contract):
//   - ErrNotSpaceMember is FATAL and returned to the caller: organizing a game
//     inside a space you do not belong to is a genuine authorization failure.
//   - Any OTHER composition error is BEST-EFFORT and swallowed: the game invite
//     is still persisted with its shareable token link intact (composition is
//     additive enrichment, exactly like eventius's best-effort RSVP graph
//     enrichment). g is left without back-links rather than the create failing.
func (s *Service) composeIfMounted(ctx context.Context, g *GameInviteRecord) error {
	if g.SpaceID == "" {
		return nil
	}
	targets := make([]ComposeInviteTarget, 0, len(g.Roster))
	for _, p := range g.Roster {
		targets = append(targets, ComposeInviteTarget{
			PlayerID:     p.PlayerID,
			Name:         p.Name,
			GuardianName: p.GuardianName,
			Token:        p.InviteToken,
		})
	}
	res, err := s.inviteComposer.ComposeGameInvite(ctx, ComposeInviteRequest{
		SpaceID:       g.SpaceID,
		GameInviteID:  g.GameInviteID,
		OrganizerUID:  g.OrganizerUID,
		OrganizerName: g.OrganizerName,
		Sport:         g.Sport,
		TeamName:      g.TeamName,
		OpponentName:  g.OpponentName,
		ScheduledMs:   g.ScheduledMs,
		Venue:         g.Venue,
		Targets:       targets,
	})
	if err != nil {
		if errors.Is(err, ErrNotSpaceMember) {
			return err // fatal
		}
		return nil // best-effort: keep the core game invite, drop the back-links
	}
	g.HappeningID = res.HappeningID
	g.InviteRefs = res.InviteRefs
	return nil
}

// GameInvite is the internal aggregate read. HTTP must use
// OrganizerGameInvite or GameInviteByToken; this method remains available to
// same-package composition and persistence tests.
func (s *Service) GameInvite(ctx context.Context, gameInviteID string) (GameInviteRecord, error) {
	if s.gameInvites == nil {
		return GameInviteRecord{}, ErrGameInviteNotFound
	}
	return s.gameInvites.GetGameInvite(ctx, gameInviteID)
}

// OrganizerGameInvite reads roster data only for its owning organizer.
func (s *Service) OrganizerGameInvite(ctx context.Context, gameInviteID, organizerUID string) (GameInviteRecord, error) {
	g, err := s.GameInvite(ctx, gameInviteID)
	if err != nil {
		return GameInviteRecord{}, err
	}
	if g.OrganizerUID != organizerUID {
		return GameInviteRecord{}, ErrNotAuthorized
	}
	return g, nil
}

// AddRosterPlayer is an organizer-only mutation.
func (s *Service) AddRosterPlayer(ctx context.Context, gameInviteID, organizerUID string, player CreateRosterPlayerInput) (GameInviteRecord, error) {
	if s.gameInvites == nil {
		return GameInviteRecord{}, ErrGameInviteStoreUnconfigured
	}
	name := strings.TrimSpace(player.Name)
	if name == "" {
		return GameInviteRecord{}, ErrInvalidGameInvite
	}
	g, err := s.gameInvites.GetGameInvite(ctx, gameInviteID)
	if err != nil {
		return GameInviteRecord{}, err
	}
	if g.OrganizerUID != organizerUID {
		return GameInviteRecord{}, ErrNotAuthorized
	}
	rp := RosterPlayer{
		PlayerID:     newGameID(),
		InviteToken:  newGameID(),
		Name:         name,
		Jersey:       strings.TrimSpace(player.Jersey),
		GuardianName: strings.TrimSpace(player.GuardianName),
	}
	return s.gameInvites.AddRosterPlayer(ctx, gameInviteID, rp)
}

// EnsureRosterPlayerInviteToken gives an organizer a shareable opaque token
// for a roster row, including rows persisted before token minting existed. The
// store performs organizer authorization and both writes atomically. Stores
// without that capability fail closed; gameboardd's in-memory DAL and the
// production DAL both use dalgoStore and support it.
func (s *Service) EnsureRosterPlayerInviteToken(ctx context.Context, gameInviteID, playerID, organizerUID string) (string, error) {
	provisioner, ok := s.store.(GameInviteTokenProvisioner)
	if !ok {
		return "", ErrGameInviteStoreUnconfigured
	}
	for range 3 {
		token, err := provisioner.EnsureRosterPlayerInviteToken(ctx, gameInviteID, playerID, organizerUID, newGameID())
		if !errors.Is(err, ErrInviteTokenCollision) {
			return token, err
		}
	}
	return "", ErrInviteTokenCollision
}

// GameInviteByToken resolves a public invite-link visit: the opaque token may
// read the teaser, aggregate fill, and its one target player. It cannot read
// the full roster or authorize a write.
func (s *Service) GameInviteByToken(ctx context.Context, token string) (GameInviteByTokenResult, error) {
	if s.gameInvites == nil {
		return GameInviteByTokenResult{}, ErrGameInviteNotFound
	}
	resolved, err := s.resolveInviteToken(ctx, token)
	if err != nil {
		return GameInviteByTokenResult{}, ErrInvalidToken
	}
	g, err := s.gameInvites.GetGameInvite(ctx, resolved.GameInviteID)
	if err != nil {
		return GameInviteByTokenResult{}, err
	}
	view, found := tokenInviteView(g, resolved.PlayerID)
	if !found {
		return GameInviteByTokenResult{}, ErrInvalidToken
	}
	return GameInviteByTokenResult{Game: view, TargetPlayerID: resolved.PlayerID, FollowGameID: g.LiveGameID}, nil
}

// SubmitRsvpByToken records a parent-proxy RSVP against a link token.
// The opaque token selects the player, while a verified account attributes the
// parent actor. The UI preserves a draft and requires sign-in at submit.
// Idempotent per (gameID, playerID): a resubmission for the same player
// overwrites rather than duplicates (SubmitRsvp's map-key semantics).
func (s *Service) SubmitRsvpByToken(ctx context.Context, token, respondedByUID string, input SubmitRsvpInput) (GameInviteRecord, error) {
	if s.gameInvites == nil {
		return GameInviteRecord{}, ErrGameInviteStoreUnconfigured
	}
	if strings.TrimSpace(respondedByUID) == "" {
		return GameInviteRecord{}, ErrNotAuthorized
	}
	resolved, err := s.resolveInviteToken(ctx, token)
	if err != nil {
		return GameInviteRecord{}, ErrInvalidToken
	}
	switch input.Status {
	case RsvpGoing, RsvpMaybe, RsvpOut:
	default:
		return GameInviteRecord{}, ErrInvalidGameInvite
	}
	playerID := strings.TrimSpace(input.PlayerID)
	if playerID == "" {
		return GameInviteRecord{}, ErrInvalidGameInvite
	}
	if playerID != resolved.PlayerID {
		return GameInviteRecord{}, ErrPlayerNotFound
	}
	g, err := s.gameInvites.GetGameInvite(ctx, resolved.GameInviteID)
	if err != nil {
		return GameInviteRecord{}, err
	}
	if _, found := tokenInviteView(g, resolved.PlayerID); !found {
		return GameInviteRecord{}, ErrPlayerNotFound
	}
	respondedBy := strings.TrimSpace(input.RespondedBy)
	if respondedBy == "" {
		respondedBy = "A parent" // never attribute a response to an empty string (mirrors parent-proxy.ts buildProxyResponse)
	}
	rsvp := RsvpRecord{
		PlayerID:       playerID,
		Status:         input.Status,
		RespondedBy:    respondedBy,
		RespondedByUID: respondedByUID,
		RespondedAtMs:  nowFunc().UnixMilli(),
		Note:           strings.TrimSpace(input.Note),
	}
	updated, err := s.gameInvites.SubmitRsvp(ctx, resolved.GameInviteID, rsvp)
	if err != nil {
		return GameInviteRecord{}, err
	}
	// Best-effort participant-index write for the "invited" half of "my
	// games" — never fails the RSVP itself (already durably persisted above),
	// mirrors eventius's attendance-edge enrichment being best-effort
	// (rsvp_handlers.go submitRsvp: "enrichment is best-effort").
	if respondedByUID != "" {
		_ = s.gameInvites.PutGameInviteParticipant(ctx, respondedByUID, resolved.GameInviteID)
	}
	view, found := tokenInviteView(updated, resolved.PlayerID)
	if !found {
		return GameInviteRecord{}, ErrPlayerNotFound
	}
	return view, nil
}

// MyGameInvites lists the games uid organizes plus the games uid has RSVP'd
// to while signed in (the participant index), de-duplicated. AUTHENTICATED
// only (Handler.listMyGameInvites requires a bearer token) — an anonymous
// visitor has no stable identity to list "my games" against.
func (s *Service) MyGameInvites(ctx context.Context, uid string) ([]GameInviteRecord, error) {
	if s.gameInvites == nil {
		return nil, nil
	}
	organized, err := s.gameInvites.ListGameInvitesByOrganizer(ctx, uid)
	if err != nil {
		return nil, err
	}
	invited, err := s.gameInvites.ListGameInvitesByParticipant(ctx, uid)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(organized))
	out := make([]GameInviteRecord, 0, len(organized)+len(invited))
	for _, g := range organized {
		seen[g.GameInviteID] = true
		out = append(out, g)
	}
	for _, g := range invited {
		if seen[g.GameInviteID] {
			continue
		}
		seen[g.GameInviteID] = true
		out = append(out, participantInviteView(g))
	}
	return out, nil
}
