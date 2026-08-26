package gameboard

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// TestGameInviteFullJourneyOverHTTP drives the whole "organize → invite →
// sign-in-at-submit RSVP → roster fills → organizer lists my games" loop through the real
// HTTP stack (Handler → Service → dalgo store) — the umbrella journey test
// for the basketball game-invites MVP, mirroring journey_test.go's
// TestFullGameJourney for the live-scoring path.
func TestGameInviteFullJourneyOverHTTP(t *testing.T) {
	srv := newServer()

	// 1. Organize a game — AUTHENTICATED.
	createBody, _ := json.Marshal(createGameInviteRequest{
		Sport: "basketball", TeamName: "U14 Girls", ScheduledMs: 1_700_000_000_000,
		PlayersNeeded: 2, OrganizerName: "Coach Alex",
		Roster: []gameInviteRosterPlayerRequest{{Name: "Ann"}, {Name: "Bo", Jersey: "7"}},
	})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader(createBody))
	req.Header.Set("Authorization", testBearer)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var g GameInviteRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatalf("decode created game invite: %v", err)
	}
	if g.GameInviteID == "" || len(g.Roster) != 2 {
		t.Fatalf("bad created record: %+v", g)
	}

	// Anonymous create → 401.
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader(createBody))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous create: expected 401, got %d", rec.Code)
	}

	// 2. Organizer console reads the game back — AUTHENTICATED.
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/"+g.GameInviteID, nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}

	// Anonymous organizer roster read → 401.
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/"+g.GameInviteID, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous organizer read: expected 401, got %d", rec.Code)
	}

	// missing game invite → 404
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/nope", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// First record a private response for Bo, so the cold-link payload test has
	// a concrete unrelated identity, guardian, note, and response to reject.
	boRsvp, _ := json.Marshal(submitRsvpByTokenRequest{PlayerID: g.Roster[1].PlayerID, Status: RsvpMaybe, RespondedBy: "Dana (mom)", Note: "private Bo note"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/"+g.Roster[1].InviteToken+"/rsvp", bytes.NewReader(boRsvp))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed Bo RSVP: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Copy Ann's server-minted opaque player link, and resolve it — PUBLIC.
	annID := g.Roster[0].PlayerID
	token := g.Roster[0].InviteToken
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/by-token/"+token, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("by-token: %d %s", rec.Code, rec.Body.String())
	}
	var byToken gameInviteByTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &byToken); err != nil {
		t.Fatalf("decode by-token: %v", err)
	}
	if byToken.TargetPlayerID != annID {
		t.Fatalf("expected targeted player %q, got %q", annID, byToken.TargetPlayerID)
	}
	if byToken.FollowGameID != g.LiveGameID || byToken.Game.LiveGameID != "" {
		t.Fatalf("token view must expose only the deliberately named follow id, got %+v", byToken)
	}
	if byToken.Game.RsvpSummary == nil || byToken.Game.RsvpSummary.Total != 2 || byToken.Game.RsvpSummary.Maybe != 1 || byToken.Game.RsvpSummary.Going != 0 {
		t.Fatalf("token view must expose only aggregate attendance progress, got %+v", byToken.Game.RsvpSummary)
	}
	if len(byToken.Game.Roster) != 1 || byToken.Game.Roster[0].PlayerID != annID || byToken.Game.Roster[0].GuardianName != "" || byToken.Game.LiveGameID != "" || strings.Contains(rec.Body.String(), "Bo") || strings.Contains(rec.Body.String(), "Dana (mom)") || strings.Contains(rec.Body.String(), "private Bo note") || strings.Contains(rec.Body.String(), g.Roster[1].InviteToken) {
		t.Fatalf("token view leaked a guardian, unrelated roster identity, response, token, or scoring id: %s", rec.Body.String())
	}

	// A malformed token → 400, not 404/500.
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/by-token/not-valid-base64!!", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed token, got %d", rec.Code)
	}

	// 4. Ann's mom fills cold but must sign in to mutate: no bearer is 401.
	rsvpBody, _ := json.Marshal(submitRsvpByTokenRequest{PlayerID: annID, Status: RsvpGoing, RespondedBy: "Ann's mom"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/"+token+"/rsvp", bytes.NewReader(rsvpBody))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous RSVP mutation: expected 401, got %d %s", rec.Code, rec.Body.String())
	}
	// The resumed, authenticated request succeeds once and records test-user.
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/"+token+"/rsvp", bytes.NewReader(rsvpBody))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("rsvp: %d %s", rec.Code, rec.Body.String())
	}
	var afterRsvp GameInviteRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &afterRsvp)
	if afterRsvp.Responses[annID].Status != RsvpGoing || afterRsvp.Responses[annID].RespondedBy != "" || afterRsvp.Responses[annID].RespondedByUID != "" {
		t.Fatalf("rsvp not recorded: %+v", afterRsvp.Responses)
	}
	if afterRsvp.RsvpSummary == nil || afterRsvp.RsvpSummary.Going != 1 || afterRsvp.RsvpSummary.Maybe != 1 {
		t.Fatalf("resumed RSVP must return aggregate progress without identities: %+v", afterRsvp.RsvpSummary)
	}
	if len(afterRsvp.Roster) != 1 || len(afterRsvp.Responses) != 1 || afterRsvp.LiveGameID != "" || strings.Contains(rec.Body.String(), "Bo") || strings.Contains(rec.Body.String(), "Dana (mom)") || strings.Contains(rec.Body.String(), "private Bo note") || strings.Contains(rec.Body.String(), g.Roster[1].InviteToken) || strings.Contains(rec.Body.String(), g.LiveGameID) {
		t.Fatalf("rsvp response leaked unrelated roster data or scoring id: %s", rec.Body.String())
	}

	// RSVP targeting a player not on the roster → 400.
	badRsvp, _ := json.Marshal(submitRsvpByTokenRequest{PlayerID: "ghost", Status: RsvpGoing, RespondedBy: "Nobody"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/"+token+"/rsvp", bytes.NewReader(badRsvp))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown player, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Roster mutation stays account/organizer-gated: a bearer capability is
	// only good for RSVP and token resolution, never for adding players.
	addBody, _ := json.Marshal(gameInviteRosterPlayerRequest{Name: "Cy", GuardianName: "Dana (mom)"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/"+g.GameInviteID+"/roster", bytes.NewReader(addBody))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous add roster player: expected 401, got %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/"+g.GameInviteID+"/roster", bytes.NewReader(addBody))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("organizer add roster player: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Organizer lists "my games" — AUTHENTICATED (test-user, not the actual
	// organizer-uid stamped above since testID always authenticates as
	// "test-user" — so list against that same identity: re-create as test-user
	// is already how `g` was created above via testBearer, so list for it).
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list mine: %d %s", rec.Code, rec.Body.String())
	}
	var mine []GameInviteRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &mine); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	found := false
	for _, gi := range mine {
		if gi.GameInviteID == g.GameInviteID {
			found = true
		}
	}
	if !found {
		t.Fatalf("organizer's own game missing from 'my games': %+v", mine)
	}

	// Anonymous list → 401.
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list: expected 401, got %d", rec.Code)
	}
}

// TestCreateGameInvite_LinksScoringAndLiveFinalNotifications closes the
// cross-surface launch seam: the game a coach creates for RSVP has a real
// scoring id, Telegram follows exactly that id, and live/final transitions
// reach the existing notification-emitter port with FollowGame as a target.
func TestCreateGameInvite_LinksScoringAndLiveFinalNotifications(t *testing.T) {
	cap := &captureEmitter{}
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()), WithNotificationEmitter(cap))
	ctx := context.Background()
	g, err := s.CreateGameInvite(ctx, "coach-1", makeInput())
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	if g.LiveGameID == "" {
		t.Fatal("created invite has no linked live game")
	}
	if _, err := s.Game(ctx, g.LiveGameID); err != nil {
		t.Fatalf("linked live game was not persisted: %v", err)
	}
	if err := s.Follow(ctx, "telegram-linked-account", FollowGame, g.LiveGameID); err != nil {
		t.Fatalf("follow linked live game: %v", err)
	}
	for _, event := range []et.Event{
		{EventID: "live", Type: et.EventStatus, Source: et.SourceTimekeeper, WallClockMs: 1, Status: et.StatusLive},
		{EventID: "final", Type: et.EventStatus, Source: et.SourceTimekeeper, WallClockMs: 2, Status: et.StatusFinal},
	} {
		if _, err := s.Append(ctx, g.LiveGameID, event); err != nil {
			t.Fatalf("append %s: %v", event.Status, err)
		}
	}
	if len(cap.emitted) != 2 {
		t.Fatalf("expected live and final notifications, got %+v", cap.emitted)
	}
	for _, n := range cap.emitted {
		if n.GameID != g.LiveGameID || len(n.Targets) == 0 || n.Targets[0] != (FollowTarget{TargetType: FollowGame, TargetID: g.LiveGameID}) {
			t.Fatalf("notification must target the linked followed game: %+v", n)
		}
	}
}

func TestLinkedInviteScoringRejectsParentAndAcceptsCoach(t *testing.T) {
	ctx := context.Background()
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	g, err := s.CreateGameInvite(ctx, "coach-1", makeInput())
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	srv := NewHTTPHandler(s, testIDByToken{"coach-token": "coach-1", "parent-token": "parent-1"})
	body, _ := json.Marshal(et.Event{EventID: "go-live", Type: et.EventStatus, Source: et.SourceTimekeeper, Status: et.StatusLive})

	parentReq := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/"+g.LiveGameID+"/events", bytes.NewReader(body))
	parentReq.Header.Set("Authorization", "Bearer parent-token")
	parentRec := httptest.NewRecorder()
	srv.ServeHTTP(parentRec, parentReq)
	if parentRec.Code != http.StatusForbidden {
		t.Fatalf("parent must not score linked game: %d %s", parentRec.Code, parentRec.Body.String())
	}

	coachReq := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/"+g.LiveGameID+"/events", bytes.NewReader(body))
	coachReq.Header.Set("Authorization", "Bearer coach-token")
	coachRec := httptest.NewRecorder()
	srv.ServeHTTP(coachRec, coachReq)
	if coachRec.Code != http.StatusCreated {
		t.Fatalf("coach must score linked game: %d %s", coachRec.Code, coachRec.Body.String())
	}
}

func TestLegacyRosterInviteTokenProvisioningOverHTTPIsOrganizerOnlyAndMinimal(t *testing.T) {
	ctx := context.Background()
	store := NewDalgoStore(sneatcoretesting.NewMemoryDB()).(*dalgoStore)
	legacy := GameInviteRecord{
		GameInviteID: "legacy-game",
		TeamName:     "Legacy U14",
		Sport:        "basketball",
		OrganizerUID: "coach-1",
		Roster: []RosterPlayer{{
			PlayerID: "legacy-player", Name: "Ann", GuardianName: "Dana (mom)",
		}},
		Responses: map[string]RsvpRecord{},
	}
	if err := store.CreateGameInvite(ctx, legacy); err != nil {
		t.Fatalf("seed legacy invite: %v", err)
	}
	mux := http.NewServeMux()
	NewHandler(NewService(store), testIDByToken{"coach-token": "coach-1", "parent-token": "parent-1"}).Register(mux)
	path := "/v0/api4gameboard/game-invites/legacy-game/roster/legacy-player/invite-token"

	req := httptest.NewRequest(http.MethodPost, path, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous provision: expected 401, got %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Authorization", "Bearer parent-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-organizer provision: expected 403, got %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Authorization", "Bearer coach-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("organizer provision: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	var first map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil || len(first) != 1 || first["inviteToken"] == "" {
		t.Fatalf("expected one-field token response, got %s err=%v", rec.Body.String(), err)
	}
	if strings.Contains(rec.Body.String(), "legacy-game") || strings.Contains(rec.Body.String(), "legacy-player") || strings.Contains(rec.Body.String(), "Ann") || strings.Contains(rec.Body.String(), "Dana") {
		t.Fatalf("provision response leaked roster or target metadata: %s", rec.Body.String())
	}

	// An HTTP retry returns the same token rather than producing multiple
	// capabilities for the same roster row.
	req = httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Authorization", "Bearer coach-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var second map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &second)
	if rec.Code != http.StatusOK || second["inviteToken"] != first["inviteToken"] {
		t.Fatalf("HTTP ensure not idempotent: first=%q second=%q status=%d", first["inviteToken"], second["inviteToken"], rec.Code)
	}

	resolveReq := httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/by-token/"+first["inviteToken"], nil)
	resolveRec := httptest.NewRecorder()
	mux.ServeHTTP(resolveRec, resolveReq)
	if resolveRec.Code != http.StatusOK {
		t.Fatalf("copied opaque link did not resolve: %d %s", resolveRec.Code, resolveRec.Body.String())
	}
}

// TestGameInviteBadBodiesOverHTTP covers the malformed-JSON edges for each
// game-invite write endpoint.
func TestGameInviteBadBodiesOverHTTP(t *testing.T) {
	srv := newServer()

	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader([]byte("not-json")))
	req.Header.Set("Authorization", testBearer)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create bad body: expected 400, got %d", rec.Code)
	}

	// Blank team name → 400.
	body, _ := json.Marshal(createGameInviteRequest{TeamName: "   "})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create blank team name: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/some-id/roster", bytes.NewReader([]byte("not-json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("add player bad body: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/sometoken/rsvp", bytes.NewReader([]byte("not-json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("rsvp bad body: expected 400, got %d", rec.Code)
	}
}
