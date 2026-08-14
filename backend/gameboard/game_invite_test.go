package gameboard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

func newGameInviteSvc() *Service {
	return NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
}

// staleInviteTokenStore models a legacy/corrupt token mapping whose target was
// removed from the roster. The service must reject it rather than serializing
// a synthetic zero-value player into the public token response.
type staleInviteTokenStore struct {
	*dalgoStore
	token GameInviteToken
}

func (s *staleInviteTokenStore) GetGameInviteToken(context.Context, string) (GameInviteToken, error) {
	return s.token, nil
}

func makeInput() CreateGameInviteInput {
	return CreateGameInviteInput{
		Sport:         "basketball",
		TeamName:      "U14 Girls",
		ScheduledMs:   1_000_000,
		PlayersNeeded: 10,
		Recurring:     RecurringSchedule{Enabled: false},
		OrganizerName: "Coach Alex",
		Roster: []CreateRosterPlayerInput{
			{Name: "Ann"}, {Name: "Bo", Jersey: "7", GuardianName: "Dana (mom)"},
		},
	}
}

func TestCreateAndGetGameInvite(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, err := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if g.GameInviteID == "" {
		t.Fatal("no gameId assigned")
	}
	if len(g.Roster) != 2 || g.Roster[0].PlayerID == "" || g.Roster[1].PlayerID == "" || g.Roster[0].InviteToken == "" {
		t.Fatalf("roster not assigned ids: %+v", g.Roster)
	}
	if g.Roster[0].PlayerID == g.Roster[1].PlayerID {
		t.Fatal("roster player ids collide")
	}
	if g.LiveGameID == "" || g.LiveGameID == g.GameInviteID {
		t.Fatalf("invite must link a distinct live game: %+v", g)
	}
	if g.Roster[0].InviteToken == g.Roster[0].PlayerID || g.Roster[0].InviteToken == g.GameInviteID {
		t.Fatalf("invite token leaks an aggregate/player id: %+v", g.Roster[0])
	}
	if g.OrganizerUID != "organizer-1" {
		t.Fatalf("organizerUID not stamped: %q", g.OrganizerUID)
	}
	if g.Responses == nil || len(g.Responses) != 0 {
		t.Fatalf("expected empty responses map, got %+v", g.Responses)
	}

	got, err := s.GameInvite(ctx, g.GameInviteID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.TeamName != "U14 Girls" || len(got.Roster) != 2 {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
}

func TestCreateGameInviteValidation(t *testing.T) {
	s := newGameInviteSvc()
	input := makeInput()
	input.TeamName = "   "
	if _, err := s.CreateGameInvite(context.Background(), "u", input); !errors.Is(err, ErrInvalidGameInvite) {
		t.Fatalf("expected ErrInvalidGameInvite, got %v", err)
	}
}

func TestGetGameInviteNotFound(t *testing.T) {
	s := newGameInviteSvc()
	if _, err := s.GameInvite(context.Background(), "missing"); !errors.Is(err, ErrGameInviteNotFound) {
		t.Fatalf("expected ErrGameInviteNotFound, got %v", err)
	}
}

func TestAddRosterPlayer(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, err := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	updated, err := s.AddRosterPlayer(ctx, g.GameInviteID, "organizer-1", CreateRosterPlayerInput{Name: "Cy", GuardianName: "Dana (mom)"})
	if err != nil {
		t.Fatalf("add player: %v", err)
	}
	if len(updated.Roster) != 3 {
		t.Fatalf("expected 3 roster players, got %d", len(updated.Roster))
	}
	added := updated.Roster[2]
	if added.Name != "Cy" || added.PlayerID == "" {
		t.Fatalf("bad added player: %+v", added)
	}
	if updated.UpdatedAtMs < g.UpdatedAtMs {
		t.Fatalf("updatedAt not bumped: before=%d after=%d", g.UpdatedAtMs, updated.UpdatedAtMs)
	}

	// Unknown game.
	if _, err := s.AddRosterPlayer(ctx, "missing", "organizer-1", CreateRosterPlayerInput{Name: "X"}); !errors.Is(err, ErrGameInviteNotFound) {
		t.Fatalf("expected ErrGameInviteNotFound, got %v", err)
	}

	// Blank name rejected.
	if _, err := s.AddRosterPlayer(ctx, g.GameInviteID, "organizer-1", CreateRosterPlayerInput{Name: "  "}); !errors.Is(err, ErrInvalidGameInvite) {
		t.Fatalf("expected ErrInvalidGameInvite, got %v", err)
	}
	if _, err := s.AddRosterPlayer(ctx, g.GameInviteID, "intruder", CreateRosterPlayerInput{Name: "X"}); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("expected ErrNotAuthorized for other organizer, got %v", err)
	}
}

func TestEnsureRosterPlayerInviteToken_BackfillsLegacyRowAtomicallyAndIdempotently(t *testing.T) {
	ctx := context.Background()
	store := NewDalgoStore(sneatcoretesting.NewMemoryDB()).(*dalgoStore)
	legacy := GameInviteRecord{
		GameInviteID: "legacy-game",
		Sport:        "basketball",
		TeamName:     "Legacy U14",
		OrganizerUID: "coach-1",
		Roster: []RosterPlayer{
			{PlayerID: "legacy-player", Name: "Ann", GuardianName: "Dana (mom)"},
			{PlayerID: "other-player", Name: "Bo", GuardianName: "Private guardian"},
		},
		Responses: map[string]RsvpRecord{
			"other-player": {PlayerID: "other-player", Status: RsvpMaybe, RespondedBy: "Private guardian", Note: "private note"},
		},
	}
	if err := store.CreateGameInvite(ctx, legacy); err != nil {
		t.Fatalf("seed legacy invite: %v", err)
	}
	s := NewService(store)

	// Authorization is checked in the provisioning transaction. A rejected
	// caller cannot partially mutate either the roster or token mapping.
	if _, err := s.EnsureRosterPlayerInviteToken(ctx, legacy.GameInviteID, "legacy-player", "parent-1"); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("non-organizer: expected ErrNotAuthorized, got %v", err)
	}
	unchanged, err := store.GetGameInvite(ctx, legacy.GameInviteID)
	if err != nil || unchanged.Roster[0].InviteToken != "" {
		t.Fatalf("rejected provision changed legacy row: %+v err=%v", unchanged.Roster, err)
	}

	token, err := s.EnsureRosterPlayerInviteToken(ctx, legacy.GameInviteID, "legacy-player", "coach-1")
	if err != nil {
		t.Fatalf("owner provision: %v", err)
	}
	if token == "" || token == legacy.GameInviteID || token == "legacy-player" || strings.Contains(token, legacy.GameInviteID) || strings.Contains(token, "legacy-player") {
		t.Fatalf("expected independent opaque token, got %q", token)
	}
	persisted, err := store.GetGameInvite(ctx, legacy.GameInviteID)
	if err != nil || persisted.Roster[0].InviteToken != token {
		t.Fatalf("token not persisted on legacy row: %+v err=%v", persisted.Roster, err)
	}
	mapped, err := store.GetGameInviteToken(ctx, token)
	if err != nil || mapped != (GameInviteToken{GameInviteID: legacy.GameInviteID, PlayerID: "legacy-player"}) {
		t.Fatalf("opaque mapping not persisted atomically: %+v err=%v", mapped, err)
	}

	again, err := s.EnsureRosterPlayerInviteToken(ctx, legacy.GameInviteID, "legacy-player", "coach-1")
	if err != nil || again != token {
		t.Fatalf("ensure must be idempotent: first=%q again=%q err=%v", token, again, err)
	}
	if _, err := s.EnsureRosterPlayerInviteToken(ctx, legacy.GameInviteID, "missing-player", "coach-1"); !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("missing roster target: expected ErrPlayerNotFound, got %v", err)
	}

	// The newly copied opaque link resolves through the existing privacy
	// projection; backfilling never turns the organizer endpoint into a public
	// roster read or leaks the other minor's details.
	view, err := s.GameInviteByToken(ctx, token)
	if err != nil {
		t.Fatalf("resolve provisioned token: %v", err)
	}
	payload, _ := json.Marshal(view)
	if len(view.Game.Roster) != 1 || view.TargetPlayerID != "legacy-player" || view.Game.Roster[0].GuardianName != "" || strings.Contains(string(payload), "Bo") || strings.Contains(string(payload), "Private guardian") || strings.Contains(string(payload), "private note") {
		t.Fatalf("provisioned token leaked private roster data: %s", payload)
	}
}

func TestGameInviteByToken(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, err := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	playerID := g.Roster[0].PlayerID

	// Targeted token — resolves the game AND the targeted player.
	res, err := s.GameInviteByToken(ctx, g.Roster[0].InviteToken)
	if err != nil {
		t.Fatalf("by-token: %v", err)
	}
	if res.Game.GameInviteID != g.GameInviteID || res.TargetPlayerID != playerID {
		t.Fatalf("bad resolution: %+v", res)
	}
	if got := res.Game.Roster[0]; got.GuardianName != "" || got.InviteToken != "" {
		t.Fatalf("token view leaked target private fields: %+v", got)
	}

	// Malformed token.
	if _, err := s.GameInviteByToken(ctx, "not-a-real-token!!"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}

}

func TestGameInviteByToken_LegacyBase64LinkCompatibility(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, err := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	legacy := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"gameId":%q,"playerId":%q}`, g.GameInviteID, g.Roster[0].PlayerID)))
	res, err := s.GameInviteByToken(ctx, legacy)
	if err != nil {
		t.Fatalf("legacy link must remain resolvable: %v", err)
	}
	if res.TargetPlayerID != g.Roster[0].PlayerID || len(res.Game.Roster) != 1 || res.Game.Roster[0].InviteToken != "" {
		t.Fatalf("legacy token must receive the same private projection: %+v", res)
	}
}

func TestGameInviteByToken_RejectsStalePlayerMapping(t *testing.T) {
	ctx := context.Background()
	store := &staleInviteTokenStore{dalgoStore: NewDalgoStore(sneatcoretesting.NewMemoryDB()).(*dalgoStore)}
	s := NewService(store)
	g, err := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	store.token = GameInviteToken{GameInviteID: g.GameInviteID, PlayerID: "removed-player"}
	if _, err := s.GameInviteByToken(ctx, "stale-token"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected stale resolver mapping to be invalid, got %v", err)
	}
	if _, err := s.SubmitRsvpByToken(ctx, "stale-token", "parent-1", SubmitRsvpInput{PlayerID: "removed-player", Status: RsvpGoing}); !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected stale submit mapping to report missing player, got %v", err)
	}
}

func TestSubmitRsvpByToken_ParentProxy(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, err := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	playerID := g.Roster[0].PlayerID
	token := g.Roster[0].InviteToken

	// The account actor (parent) stays distinct from the subject (playerID,
	// the kid), while the cold-link response remains privacy-projected.
	updated, err := s.SubmitRsvpByToken(ctx, token, "parent-account-1", SubmitRsvpInput{
		PlayerID: playerID, Status: RsvpGoing, RespondedBy: "Ann's mom",
	})
	if err != nil {
		t.Fatalf("submit rsvp: %v", err)
	}
	rsvp, ok := updated.Responses[playerID]
	if !ok {
		t.Fatalf("no response recorded for %q: %+v", playerID, updated.Responses)
	}
	if rsvp.PlayerID != playerID || rsvp.Status != RsvpGoing || rsvp.RespondedBy != "" || rsvp.RespondedByUID != "" || rsvp.Note != "" {
		t.Fatalf("bad rsvp: %+v", rsvp)
	}
	stored, err := s.GameInvite(ctx, g.GameInviteID)
	if err != nil {
		t.Fatalf("read stored RSVP: %v", err)
	}
	storedRsvp := stored.Responses[playerID]
	if storedRsvp.RespondedByUID != "parent-account-1" || storedRsvp.RespondedBy != "Ann's mom" {
		t.Fatalf("stored RSVP must retain authenticated attribution: %+v", storedRsvp)
	}
	if storedRsvp.PlayerID == storedRsvp.RespondedBy {
		t.Fatal("playerId (subject) and respondedBy (actor) must never collapse into the same value")
	}
	if _, err := s.SubmitRsvpByToken(ctx, token, "", SubmitRsvpInput{PlayerID: playerID, Status: RsvpGoing}); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("expected unauthenticated RSVP mutation rejection, got %v", err)
	}
}

func TestSubmitRsvpByToken_Idempotent(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, _ := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	playerID := g.Roster[0].PlayerID
	token := g.Roster[0].InviteToken

	if _, err := s.SubmitRsvpByToken(ctx, token, "parent-account-1", SubmitRsvpInput{PlayerID: playerID, Status: RsvpMaybe, RespondedBy: "Ann's mom"}); err != nil {
		t.Fatalf("first rsvp: %v", err)
	}
	updated, err := s.SubmitRsvpByToken(ctx, token, "parent-account-1", SubmitRsvpInput{PlayerID: playerID, Status: RsvpGoing, RespondedBy: "Ann's mom"})
	if err != nil {
		t.Fatalf("second rsvp: %v", err)
	}
	if len(updated.Responses) != 1 {
		t.Fatalf("expected a single (overwritten) response, got %d: %+v", len(updated.Responses), updated.Responses)
	}
	if updated.Responses[playerID].Status != RsvpGoing {
		t.Fatalf("expected the second submission to win, got %s", updated.Responses[playerID].Status)
	}

	// Idempotent resubmission with the SAME status changes nothing observable.
	updated2, err := s.SubmitRsvpByToken(ctx, token, "parent-account-1", SubmitRsvpInput{PlayerID: playerID, Status: RsvpGoing, RespondedBy: "Ann's mom"})
	if err != nil {
		t.Fatalf("third rsvp: %v", err)
	}
	if len(updated2.Responses) != 1 || updated2.Responses[playerID].Status != RsvpGoing {
		t.Fatalf("idempotent resubmit changed shape: %+v", updated2.Responses)
	}
}

func TestSubmitRsvpByToken_PlayerNotOnRoster(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, _ := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	token := g.Roster[0].InviteToken
	if _, err := s.SubmitRsvpByToken(ctx, token, "parent-account-1", SubmitRsvpInput{PlayerID: "nonexistent", Status: RsvpGoing, RespondedBy: "P"}); !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected ErrPlayerNotFound, got %v", err)
	}
}

func TestSubmitRsvpByToken_InvalidStatusAndToken(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, _ := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	playerID := g.Roster[0].PlayerID
	token := g.Roster[0].InviteToken

	if _, err := s.SubmitRsvpByToken(ctx, token, "parent-account-1", SubmitRsvpInput{PlayerID: playerID, Status: "not-a-status", RespondedBy: "P"}); !errors.Is(err, ErrInvalidGameInvite) {
		t.Fatalf("expected ErrInvalidGameInvite for bad status, got %v", err)
	}
	if _, err := s.SubmitRsvpByToken(ctx, "garbage-token", "parent-account-1", SubmitRsvpInput{PlayerID: playerID, Status: RsvpGoing, RespondedBy: "P"}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestSubmitRsvpByToken_AuthenticatedEnrichesParticipantIndex(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, _ := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	playerID := g.Roster[0].PlayerID
	token := g.Roster[0].InviteToken

	updated, err := s.SubmitRsvpByToken(ctx, token, "parent-account-1", SubmitRsvpInput{
		PlayerID: playerID, Status: RsvpGoing, RespondedBy: "Ann's mom",
	})
	if err != nil {
		t.Fatalf("submit rsvp: %v", err)
	}
	if updated.Responses[playerID].RespondedByUID != "" {
		t.Fatalf("token projection must strip response attribution, got %+v", updated.Responses[playerID])
	}
	stored, err := s.GameInvite(ctx, g.GameInviteID)
	if err != nil || stored.Responses[playerID].RespondedByUID != "parent-account-1" {
		t.Fatalf("expected stored respondedByUID to be recorded, got %+v err=%v", stored.Responses[playerID], err)
	}

	// The parent's account now sees this game under "my games" (invited half).
	mine, err := s.MyGameInvites(ctx, "parent-account-1")
	if err != nil {
		t.Fatalf("my games: %v", err)
	}
	if len(mine) != 1 || mine[0].GameInviteID != g.GameInviteID {
		t.Fatalf("expected the parent to see the game as invited, got %+v", mine)
	}
	if got := mine[0]; got.LiveGameID != "" || got.OrganizerUID != "" || len(got.Roster) != 0 || len(got.Responses) != 0 || len(got.InviteRefs) != 0 {
		t.Fatalf("participant my-games entry leaked organizer roster data: %+v", got)
	}
}

func TestMyGameInvites_OrganizerAndInvitedDeduped(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	g, _ := s.CreateGameInvite(ctx, "organizer-1", makeInput())
	playerID := g.Roster[0].PlayerID
	token := g.Roster[0].InviteToken

	// The organizer ALSO RSVPs (e.g. a playing coach) — should still appear once.
	if _, err := s.SubmitRsvpByToken(ctx, token, "organizer-1", SubmitRsvpInput{PlayerID: playerID, Status: RsvpGoing, RespondedBy: "Coach"}); err != nil {
		t.Fatalf("rsvp: %v", err)
	}

	mine, err := s.MyGameInvites(ctx, "organizer-1")
	if err != nil {
		t.Fatalf("my games: %v", err)
	}
	if len(mine) != 1 {
		t.Fatalf("expected exactly 1 de-duplicated game, got %d: %+v", len(mine), mine)
	}
	if got := mine[0]; got.LiveGameID == "" || len(got.Roster) == 0 || got.Roster[0].InviteToken == "" {
		t.Fatalf("organizer's deduplicated entry must retain its full roster: %+v", got)
	}
}

func TestMyGameInvites_EmptyForStranger(t *testing.T) {
	s := newGameInviteSvc()
	ctx := context.Background()
	if _, err := s.CreateGameInvite(ctx, "organizer-1", makeInput()); err != nil {
		t.Fatalf("create: %v", err)
	}
	mine, err := s.MyGameInvites(ctx, "someone-else")
	if err != nil {
		t.Fatalf("my games: %v", err)
	}
	if len(mine) != 0 {
		t.Fatalf("expected no games for a stranger, got %+v", mine)
	}
}

func TestGameInviteStoreUnconfigured(t *testing.T) {
	s := NewService(errStore{}) // errStore does not implement GameInviteStore
	if _, err := s.CreateGameInvite(context.Background(), "u", makeInput()); !errors.Is(err, ErrGameInviteStoreUnconfigured) {
		t.Fatalf("expected ErrGameInviteStoreUnconfigured, got %v", err)
	}
	if _, err := s.GameInvite(context.Background(), "x"); !errors.Is(err, ErrGameInviteNotFound) {
		t.Fatalf("expected ErrGameInviteNotFound, got %v", err)
	}
	if games, err := s.MyGameInvites(context.Background(), "u"); err != nil || games != nil {
		t.Fatalf("expected (nil, nil), got (%+v, %v)", games, err)
	}
	if _, err := s.EnsureRosterPlayerInviteToken(context.Background(), "g", "p", "u"); !errors.Is(err, ErrGameInviteStoreUnconfigured) {
		t.Fatalf("token provisioning must fail closed for a non-capable store, got %v", err)
	}
}
