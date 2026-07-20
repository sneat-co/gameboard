package gameboard

import (
	"context"
	"errors"
	"testing"

	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// fakeComposer is a test InviteComposer that records the request it received and
// returns a canned result/error — the DI-seam fake, mirroring eventius's
// fakeHappeningCreator.
type fakeComposer struct {
	calls   int
	lastReq ComposeInviteRequest
	result  ComposeInviteResult
	err     error
}

func (f *fakeComposer) ComposeGameInvite(_ context.Context, req ComposeInviteRequest) (ComposeInviteResult, error) {
	f.calls++
	f.lastReq = req
	return f.result, f.err
}

func newComposingSvc(c InviteComposer) *Service {
	return NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()), WithInviteComposer(c))
}

// TestCreateGameInvite_StandaloneNeverComposes proves the standalone path: with
// NO SpaceID the composer is never consulted and no back-links are attached,
// even when a composer happens to be wired. This is the "do not lose
// functionality" guarantee — standalone behaviour is unchanged.
func TestCreateGameInvite_StandaloneNeverComposes(t *testing.T) {
	fc := &fakeComposer{result: ComposeInviteResult{HappeningID: "should-not-be-used"}}
	s := newComposingSvc(fc)
	g, err := s.CreateGameInvite(context.Background(), "organizer-1", makeInput()) // makeInput sets no SpaceID
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if fc.calls != 0 {
		t.Fatalf("composer should not be called for a standalone (no-space) game, got %d calls", fc.calls)
	}
	if g.SpaceID != "" || g.HappeningID != "" || len(g.InviteRefs) != 0 {
		t.Fatalf("standalone game must have no space/composition back-links: %+v", g)
	}
}

// TestCreateGameInvite_DefaultNoopComposerWithSpace proves that a SpaceID with
// only the DEFAULT no-op composer wired (misconfig / standalone-with-space)
// degrades gracefully: the game invite is still created with its SpaceID
// stamped, just without composition back-links. No functionality lost.
func TestCreateGameInvite_DefaultNoopComposerWithSpace(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB())) // default no-op composer
	input := makeInput()
	input.SpaceID = "space-42"
	g, err := s.CreateGameInvite(context.Background(), "organizer-1", input)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if g.SpaceID != "space-42" {
		t.Fatalf("SpaceID should be stamped, got %q", g.SpaceID)
	}
	if g.HappeningID != "" || len(g.InviteRefs) != 0 {
		t.Fatalf("no-op composer must attach no back-links: %+v", g)
	}
}

// TestCreateGameInvite_MountedComposesAndPersists proves the mounted path: with
// a SpaceID and a real (fake) composer, ComposeGameInvite is called with the
// correct request (space, organizer, per-player targets carrying the shareable
// token), and the returned back-links are attached AND persisted (survive a
// round-trip read).
func TestCreateGameInvite_MountedComposesAndPersists(t *testing.T) {
	fc := &fakeComposer{result: ComposeInviteResult{
		HappeningID: "happening-1",
		InviteRefs:  []string{"invite-a", "invite-b"},
	}}
	s := newComposingSvc(fc)
	ctx := context.Background()
	input := makeInput()
	input.SpaceID = "space-42"

	g, err := s.CreateGameInvite(ctx, "organizer-1", input)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if fc.calls != 1 {
		t.Fatalf("expected exactly 1 compose call, got %d", fc.calls)
	}

	// The composer received the right request.
	req := fc.lastReq
	if req.SpaceID != "space-42" || req.GameInviteID != g.GameInviteID || req.OrganizerUID != "organizer-1" {
		t.Fatalf("compose request mismatch: %+v", req)
	}
	if req.TeamName != "U14 Girls" || req.OrganizerName != "Coach Alex" {
		t.Fatalf("compose request missing game details: %+v", req)
	}
	if len(req.Targets) != len(g.Roster) {
		t.Fatalf("expected %d targets, got %d", len(g.Roster), len(req.Targets))
	}
	// Each target's token must round-trip back to (gameID, playerID) — proving
	// the composed invitus record and the shareable link stay in sync.
	for i, tgt := range req.Targets {
		if tgt.PlayerID != g.Roster[i].PlayerID || tgt.Name != g.Roster[i].Name {
			t.Fatalf("target %d mismatch: %+v vs roster %+v", i, tgt, g.Roster[i])
		}
		gid, pid, ok := decodeInviteToken(tgt.Token)
		if !ok || gid != g.GameInviteID || pid != tgt.PlayerID {
			t.Fatalf("target %d token does not round-trip: token=%q -> (%q,%q,%v)", i, tgt.Token, gid, pid, ok)
		}
	}

	// Back-links attached on the returned record.
	if g.HappeningID != "happening-1" || len(g.InviteRefs) != 2 {
		t.Fatalf("back-links not attached: %+v", g)
	}
	// ...and persisted (round-trip read).
	got, err := s.GameInvite(ctx, g.GameInviteID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.HappeningID != "happening-1" || len(got.InviteRefs) != 2 ||
		got.InviteRefs[0] != "invite-a" || got.InviteRefs[1] != "invite-b" {
		t.Fatalf("composition back-links did not persist: %+v", got)
	}
	if got.SpaceID != "space-42" {
		t.Fatalf("SpaceID did not persist: %+v", got)
	}
}

// TestCreateGameInvite_NotSpaceMemberIsFatal proves ErrNotSpaceMember from the
// composer aborts the create (organizing a game in a space you are not in is a
// real authorization failure) and nothing is persisted.
func TestCreateGameInvite_NotSpaceMemberIsFatal(t *testing.T) {
	fc := &fakeComposer{err: ErrNotSpaceMember}
	s := newComposingSvc(fc)
	ctx := context.Background()
	input := makeInput()
	input.SpaceID = "space-42"

	g, err := s.CreateGameInvite(ctx, "outsider", input)
	if !errors.Is(err, ErrNotSpaceMember) {
		t.Fatalf("expected ErrNotSpaceMember, got %v", err)
	}
	if g.GameInviteID != "" {
		t.Fatalf("no record should be returned on a fatal membership rejection: %+v", g)
	}
	// Nothing persisted: the organizer sees no games.
	mine, err := s.MyGameInvites(ctx, "outsider")
	if err != nil {
		t.Fatalf("my games: %v", err)
	}
	if len(mine) != 0 {
		t.Fatalf("a rejected create must persist nothing, got %+v", mine)
	}
}

// TestCreateGameInvite_ComposeBestEffortOnError proves that a NON-membership
// composition error is best-effort: the core game invite is still created (with
// its shareable link intact) and simply carries no back-links. This is the
// central "do not lose functionality" guarantee for the mounted path.
func TestCreateGameInvite_ComposeBestEffortOnError(t *testing.T) {
	fc := &fakeComposer{err: errors.New("calendarius temporarily unavailable")}
	s := newComposingSvc(fc)
	ctx := context.Background()
	input := makeInput()
	input.SpaceID = "space-42"

	g, err := s.CreateGameInvite(ctx, "organizer-1", input)
	if err != nil {
		t.Fatalf("create must succeed despite a non-fatal compose error: %v", err)
	}
	if g.GameInviteID == "" || g.SpaceID != "space-42" {
		t.Fatalf("core game invite should be intact: %+v", g)
	}
	if g.HappeningID != "" || len(g.InviteRefs) != 0 {
		t.Fatalf("no back-links on a failed compose: %+v", g)
	}
	// The game IS persisted and the token link still resolves.
	res, err := s.GameInviteByToken(ctx, encodeInviteToken(g.GameInviteID, g.Roster[0].PlayerID))
	if err != nil {
		t.Fatalf("shareable link must still resolve after a failed compose: %v", err)
	}
	if res.Game.GameInviteID != g.GameInviteID {
		t.Fatalf("token resolved to the wrong game: %+v", res)
	}
}

// TestEncodeDecodeInviteTokenRoundTrip proves the new server-side encoder is the
// exact inverse of the decoder (and matches the client shape) for both targeted
// and open links.
func TestEncodeDecodeInviteTokenRoundTrip(t *testing.T) {
	for _, tc := range []struct{ game, player string }{
		{"game-1", "player-1"},
		{"game-1", ""}, // open link
	} {
		tok := encodeInviteToken(tc.game, tc.player)
		gid, pid, ok := decodeInviteToken(tok)
		if !ok || gid != tc.game || pid != tc.player {
			t.Fatalf("round-trip failed for (%q,%q): token=%q -> (%q,%q,%v)", tc.game, tc.player, tok, gid, pid, ok)
		}
	}
}

// TestWithInviteComposer_NilIgnored proves a nil composer option is safely
// ignored (the default no-op stays), so callers can pass an optional adapter
// unconditionally.
func TestWithInviteComposer_NilIgnored(t *testing.T) {
	s := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()), WithInviteComposer(nil))
	if s.inviteComposer == nil {
		t.Fatal("nil composer option must leave the default no-op in place, not nil out the field")
	}
	// And a space-linked create still works (degrades to no-op).
	input := makeInput()
	input.SpaceID = "space-1"
	if _, err := s.CreateGameInvite(context.Background(), "u", input); err != nil {
		t.Fatalf("create with nil-ignored composer: %v", err)
	}
}
