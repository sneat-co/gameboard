package gameboard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/strongo/strongoapp/with"
)

func newMockDalgoStore(db dal.DB) *dalgoStore {
	return NewDalgoStore(db).(*dalgoStore)
}

func TestService_RemainingBranches(t *testing.T) {
	ctx := context.Background()

	// 1. UpdateGameSettings when s.games == nil
	sNoGames := NewService(errStore{})
	if _, err := sNoGames.UpdateGameSettings(ctx, "g1", "u1", nil, nil); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("expected ErrGameNotFound, got %v", err)
	}

	// 2. UpdateGameSettings when updateGame fails
	sUpdateErr := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			return GameRecord{CreatedFields: GameRecord{}.CreatedFields}, nil
		},
		updateGameFunc: func(_ context.Context, _ GameRecord) error {
			return errors.New("update err")
		},
	})
	now := int64(1234)
	if _, err := sUpdateErr.UpdateGameSettings(ctx, "g1", "", &now, nil); err == nil {
		t.Fatal("expected error from UpdateGameSettings")
	}

	// 3. AppendAs actorID == ""
	s := NewService(mockStore{})
	if _, err := s.AppendAs(ctx, "g1", "", et.Event{}); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("expected ErrNotAuthorized, got %v", err)
	}

	// 4. AppendAs when s.games == nil
	if _, err := sNoGames.AppendAs(ctx, "g1", "actor", et.Event{}); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("expected ErrGameNotFound, got %v", err)
	}

	// 5. emitTransition: no-op when status doesn't change
	// Setup service with real dalgoStore
	realSvc := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	g, err := realSvc.CreateGame(ctx, "u1", et.Side{Name: "H"}, et.Side{Name: "A"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Append a clock event to transition to live
	_, _ = realSvc.AppendAs(ctx, g.GameID, "u1", et.Event{
		EventID:     "e1",
		Type:        et.EventClock,
		Source:      et.SourceTimekeeper,
		ClockAction: et.ClockStart,
		WallClockMs: 10,
	})
	// Append a score event while already live -> emitTransition hits default (no transition)
	_, err = realSvc.AppendAs(ctx, g.GameID, "u1", et.Event{
		EventID:     "e2",
		Type:        et.EventScore,
		Source:      et.SourceScorekeeper,
		Side:        et.SideHome,
		Points:      2,
		WallClockMs: 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Direct call to emitTransition with no status change -> triggers default return (line 274)
	realSvc.emitTransition(ctx, GameRecord{}, et.StatusScheduled, et.State{Status: et.StatusScheduled})
}

func TestFollow_RemainingBranches(t *testing.T) {
	ctx := context.Background()

	// 1. Unfollow: anonymous
	s := NewService(mockStore{})
	if err := s.Unfollow(ctx, "", FollowTeam, "t"); !errors.Is(err, ErrAnonymousFollow) {
		t.Fatalf("expected ErrAnonymousFollow, got %v", err)
	}

	// 2. Unfollow: followsByTarget == nil
	sNoFollow := NewService(errStore{})
	if err := sNoFollow.Unfollow(ctx, "acc", FollowTeam, "t"); err == nil {
		t.Fatal("expected error when follow store not configured")
	}

	// 3. SetFollowNotificationHandle: follows == nil
	if err := sNoFollow.SetFollowNotificationHandle(ctx, "acc", FollowTeam, "t", nil); err == nil {
		t.Fatal("expected error when follow store not configured")
	}

	// 4. DalgoStore errors using mockDB
	mdb := &mockDB{DB: sneatcoretesting.NewMemoryDB()}
	dstore := newMockDalgoStore(mdb)

	// PutFollow set error
	mdb.mockTx = &mockTx{setErr: errors.New("put follow error")}
	if err := dstore.PutFollow(ctx, FollowEdge{AccountID: "a", TargetType: FollowTeam, TargetID: "t"}); err == nil {
		t.Fatal("expected PutFollow error")
	}

	// ListFollows query error
	mdb.mockTx = nil
	mdb.queryErr = errors.New("query follows error")
	if _, err := dstore.ListFollows(ctx, "a"); err == nil {
		t.Fatal("expected ListFollows query error")
	}

	// ListFollowsByTarget query error
	if _, err := dstore.ListFollowsByTarget(ctx, FollowTeam, "t"); err == nil {
		t.Fatal("expected ListFollowsByTarget query error")
	}

	// DeleteFollow delete error
	mdb.queryErr = nil
	mdb.mockTx = &mockTx{deleteErr: errors.New("delete follow error")}
	if err := dstore.DeleteFollow(ctx, FollowEdge{AccountID: "a", TargetType: FollowTeam, TargetID: "t"}); err == nil {
		t.Fatal("expected DeleteFollow error")
	}
}

func TestGame_RemainingBranches(t *testing.T) {
	ctx := context.Background()
	mdb := &mockDB{DB: sneatcoretesting.NewMemoryDB()}
	dstore := newMockDalgoStore(mdb)

	// CreateGame Set error
	mdb.mockTx = &mockTx{setErr: errors.New("create game set error")}
	if err := dstore.CreateGame(ctx, GameRecord{GameID: "g1"}); err == nil {
		t.Fatal("expected CreateGame error")
	}

	// UpdateGame Set error
	if err := dstore.UpdateGame(ctx, GameRecord{GameID: "g1"}); err == nil {
		t.Fatal("expected UpdateGame error")
	}

	// GetGame Get generic error
	mdb.mockTx = nil
	mdb.mockReadTx = &mockReadTx{getErr: errors.New("get game read error")}
	if _, err := dstore.GetGame(ctx, "g1"); err == nil {
		t.Fatal("expected GetGame error")
	}
}

func TestGroupBinding_RemainingBranches(t *testing.T) {
	ctx := context.Background()

	// 1. PutGroupBinding with empty BindingID
	realStore := newMockDalgoStore(sneatcoretesting.NewMemoryDB())
	b := GroupBinding{
		Platform:    ChatPlatformTelegram,
		GroupChatID: "gchat1",
		TargetType:  FollowTeam,
		TargetID:    "t1",
	}
	if err := realStore.PutGroupBinding(ctx, b); err != nil {
		t.Fatalf("PutGroupBinding with empty BindingID: %v", err)
	}

	// 2. Service PutGroupBinding with zero CreatedAt
	svc := NewService(realStore)
	if err := svc.PutGroupBinding(ctx, b); err != nil {
		t.Fatalf("Service.PutGroupBinding: %v", err)
	}

	// 3. Service RemoveGroupBinding with unconfigured store
	sNoStore := NewService(errStore{})
	if err := sNoStore.RemoveGroupBinding(ctx, "b1"); err == nil {
		t.Fatal("expected RemoveGroupBinding unconfigured store error")
	}

	// 4. Dalgo errors with mockDB
	mdb := &mockDB{DB: sneatcoretesting.NewMemoryDB()}
	dstore := newMockDalgoStore(mdb)

	// PutGroupBinding set error
	mdb.mockTx = &mockTx{setErr: errors.New("put gb set error")}
	if err := dstore.PutGroupBinding(ctx, b); err == nil {
		t.Fatal("expected PutGroupBinding error")
	}

	// ListGroupBindings query error
	mdb.mockTx = nil
	mdb.queryErr = errors.New("query gb error")
	if _, err := dstore.ListGroupBindings(ctx, FollowTeam, "t1"); err == nil {
		t.Fatal("expected ListGroupBindings query error")
	}

	// DeleteGroupBinding delete error
	mdb.queryErr = nil
	mdb.mockTx = &mockTx{deleteErr: errors.New("delete gb error")}
	if err := dstore.DeleteGroupBinding(ctx, "b1"); err == nil {
		t.Fatal("expected DeleteGroupBinding delete error")
	}
}

func TestGameInviteService_RemainingBranches(t *testing.T) {
	ctx := context.Background()

	// 1. resolveInviteToken with unconfigured token store
	type storeNoTokens struct {
		EventStore
		GameInviteStore
	}
	sNoTokenStore := NewService(storeNoTokens{EventStore: errStore{}, GameInviteStore: mockStore{}})
	if _, err := sNoTokenStore.GameInviteByToken(ctx, "some-token"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}

	// 2. decodeLegacyInviteToken: invalid base64 or invalid json/missing fields
	if _, ok := decodeLegacyInviteToken("bad_base64!!!"); ok {
		t.Fatal("expected false for bad base64")
	}

	// 3. rsvpSummary with RsvpOut
	summary := rsvpSummary([]RosterPlayer{{PlayerID: "p1"}}, map[string]RsvpRecord{
		"p1": {Status: RsvpOut},
	})
	if summary.Out != 1 {
		t.Fatalf("expected Out=1, got %d", summary.Out)
	}

	// 4. CreateGameInvite: empty organizerName defaults to "Coach", empty player name skipped
	svc := NewService(NewDalgoStore(sneatcoretesting.NewMemoryDB()))
	gi, err := svc.CreateGameInvite(ctx, "u1", CreateGameInviteInput{
		TeamName:      "Tigers",
		OrganizerName: "", // -> "Coach"
		Roster: []CreateRosterPlayerInput{
			{Name: "   "}, // empty -> skipped
			{Name: "Valid Kid"},
		},
	})
	if err != nil {
		t.Fatalf("CreateGameInvite: %v", err)
	}
	if gi.OrganizerName != "Coach" {
		t.Fatalf("expected Coach, got %q", gi.OrganizerName)
	}
	if len(gi.Roster) != 1 {
		t.Fatalf("expected 1 roster player, got %d", len(gi.Roster))
	}

	// 5. CreateGameInvite: unconfigured linked store
	sNoStore := NewService(errStore{})
	_, createErr := sNoStore.CreateGameInvite(ctx, "u1", CreateGameInviteInput{TeamName: "Tigers"})
	if !errors.Is(createErr, ErrGameInviteStoreUnconfigured) {
		t.Fatalf("expected ErrGameInviteStoreUnconfigured, got %v", createErr)
	}
	type storeInviteNoLinked struct {
		EventStore
		GameInviteStore
	}
	sInviteNoLinked := NewService(storeInviteNoLinked{EventStore: errStore{}, GameInviteStore: mockStore{}})
	if _, err := sInviteNoLinked.CreateGameInvite(ctx, "u1", CreateGameInviteInput{TeamName: "Tigers"}); !errors.Is(err, ErrGameInviteStoreUnconfigured) {
		t.Fatalf("expected ErrGameInviteStoreUnconfigured from line 208, got %v", err)
	}

	// GameInviteByToken with unconfigured gameInvites store
	if _, err := sNoStore.GameInviteByToken(ctx, "any-tok"); !errors.Is(err, ErrGameInviteNotFound) {
		t.Fatalf("expected ErrGameInviteNotFound when gameInvites is nil, got %v", err)
	}

	// 6. AddRosterPlayer: unconfigured store
	if _, err := sNoStore.AddRosterPlayer(ctx, "gi1", "u1", CreateRosterPlayerInput{Name: "Kid"}); !errors.Is(err, ErrGameInviteStoreUnconfigured) {
		t.Fatalf("expected ErrGameInviteStoreUnconfigured, got %v", err)
	}

	// 7. EnsureRosterPlayerInviteToken: 3 collisions -> ErrInviteTokenCollision
	collisionStore := mockStore{
		ensureRosterPlayerInviteTokenFunc: func(_ context.Context, _, _, _, _ string) (string, error) {
			return "", ErrInviteTokenCollision
		},
	}
	sCollision := NewService(collisionStore)
	if _, err := sCollision.EnsureRosterPlayerInviteToken(ctx, "gi1", "p1", "u1"); !errors.Is(err, ErrInviteTokenCollision) {
		t.Fatalf("expected ErrInviteTokenCollision after 3 collisions, got %v", err)
	}

	// 8. SubmitRsvpByToken: unconfigured store
	if _, err := sNoStore.SubmitRsvpByToken(ctx, "tok", "parent1", SubmitRsvpInput{Status: RsvpGoing}); !errors.Is(err, ErrGameInviteStoreUnconfigured) {
		t.Fatalf("expected ErrGameInviteStoreUnconfigured, got %v", err)
	}

	// 9. SubmitRsvpByToken: empty PlayerID
	storeWithToken := mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
	}
	sEmptyPlayer := NewService(storeWithToken)
	if _, err := sEmptyPlayer.SubmitRsvpByToken(ctx, "tok", "parent1", SubmitRsvpInput{Status: RsvpGoing, PlayerID: ""}); !errors.Is(err, ErrInvalidGameInvite) {
		t.Fatalf("expected ErrInvalidGameInvite for empty playerID, got %v", err)
	}

	// 10. SubmitRsvpByToken: updated invite without player -> ErrPlayerNotFound
	storeDroppedPlayer := mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{GameInviteID: "gi1", Roster: []RosterPlayer{{PlayerID: "p1"}}}, nil
		},
		submitRsvpFunc: func(_ context.Context, _ string, _ RsvpRecord) (GameInviteRecord, error) {
			// Returns record without player
			return GameInviteRecord{GameInviteID: "gi1", Roster: []RosterPlayer{}}, nil
		},
	}
	sDropped := NewService(storeDroppedPlayer)
	if _, err := sDropped.SubmitRsvpByToken(ctx, "tok", "parent1", SubmitRsvpInput{Status: RsvpGoing, PlayerID: "p1"}); !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected ErrPlayerNotFound, got %v", err)
	}

	// 11. MyGameInvites: participant list error
	storePartErr := mockStore{
		listGameInvitesByOrganizerFunc: func(_ context.Context, _ string) ([]GameInviteRecord, error) {
			return []GameInviteRecord{}, nil
		},
		listGameInvitesByParticipantFunc: func(_ context.Context, _ string) ([]GameInviteRecord, error) {
			return nil, errors.New("participant list failure")
		},
	}
	sPartErr := NewService(storePartErr)
	if _, err := sPartErr.MyGameInvites(ctx, "u1"); err == nil {
		t.Fatal("expected error from MyGameInvites")
	}
}

func TestGameInvite_RemainingBranches(t *testing.T) {
	ctx := context.Background()

	// 1. toRecord with nil Responses and nil Roster
	dbo := gameInviteDBO{Responses: nil, Roster: nil}
	rec := dbo.toRecord("gi1")
	if rec.Responses == nil || rec.Roster == nil {
		t.Fatalf("toRecord must initialize non-nil slices/maps: %+v", rec)
	}

	// 2. DalgoStore operations with mockDB
	mdb := &mockDB{DB: sneatcoretesting.NewMemoryDB()}
	dstore := newMockDalgoStore(mdb)

	invite := GameInviteRecord{
		GameInviteID: "gi1",
		LiveGameID:   "lg1",
		Roster:       []RosterPlayer{{PlayerID: "p1", InviteToken: "tok1"}},
	}
	live := GameRecord{
		GameID: "lg1",
		CreatedFields: with.CreatedFields{
			CreatedAtField: with.CreatedAtField{CreatedAt: time.Now()},
			CreatedByField: with.CreatedByField{CreatedBy: "u1"},
		},
	}

	// CreateLinkedGameInvite: live Set error (call 1)
	mdb.mockTx = &mockTx{failOnSetCall: 1}
	if err := dstore.CreateLinkedGameInvite(ctx, invite, live); err == nil {
		t.Fatal("expected CreateLinkedGameInvite error on live Set")
	}

	// CreateLinkedGameInvite: invite Set error (call 2)
	mdb.mockTx = &mockTx{failOnSetCall: 2}
	if err := dstore.CreateLinkedGameInvite(ctx, invite, live); err == nil {
		t.Fatal("expected CreateLinkedGameInvite error on invite Set")
	}

	// CreateLinkedGameInvite: token Set error (call 3)
	mdb.mockTx = &mockTx{failOnSetCall: 3}
	if err := dstore.CreateLinkedGameInvite(ctx, invite, live); err == nil {
		t.Fatal("expected CreateLinkedGameInvite error on token Set")
	}

	// Test CreateGameInvite tx Set error
	mdb.mockTx = &mockTx{setErr: errors.New("create game invite set err")}
	if err := dstore.CreateGameInvite(ctx, invite); err == nil {
		t.Fatal("expected CreateGameInvite error")
	}

	// Test GetGameInvite Get generic error
	mdb.mockTx = nil
	mdb.mockReadTx = &mockReadTx{getErr: errors.New("get game invite err")}
	if _, err := dstore.GetGameInvite(ctx, "gi1"); err == nil {
		t.Fatal("expected GetGameInvite error")
	}

	// Test AddRosterPlayer: Get generic error
	mdb.mockTx = &mockTx{getErr: errors.New("add roster player get err")}
	if _, err := dstore.AddRosterPlayer(ctx, "gi1", RosterPlayer{PlayerID: "p2"}); err == nil {
		t.Fatal("expected AddRosterPlayer get error")
	}

	// AddRosterPlayer: game invite not found (line 424)
	mdb.mockTx = nil
	if _, err := dstore.AddRosterPlayer(ctx, "non_existent_invite", RosterPlayer{PlayerID: "p2"}); !errors.Is(err, ErrGameInviteNotFound) {
		t.Fatalf("expected ErrGameInviteNotFound on missing invite, got %v", err)
	}

	// Test GetGameInviteToken: token == "" -> ErrInvalidToken, Get generic error
	if _, err := dstore.GetGameInviteToken(ctx, ""); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
	mdb.mockReadTx = &mockReadTx{getErr: errors.New("get token err")}
	if _, err := dstore.GetGameInviteToken(ctx, "tok1"); err == nil {
		t.Fatal("expected GetGameInviteToken generic error")
	}

	// Test EnsureRosterPlayerInviteToken: candidateToken == "" -> ErrInvalidToken
	if _, err := dstore.EnsureRosterPlayerInviteToken(ctx, "gi1", "p1", "u1", ""); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
	// Get generic error
	mdb.mockTx = &mockTx{getErr: errors.New("ensure token get err")}
	if _, err := dstore.EnsureRosterPlayerInviteToken(ctx, "gi1", "p1", "u1", "cand1"); err == nil {
		t.Fatal("expected EnsureRosterPlayerInviteToken generic error")
	}

	// Missing invite -> ErrGameInviteNotFound (line 484)
	realDB := sneatcoretesting.NewMemoryDB()
	realStore := newMockDalgoStore(realDB)
	if _, err := realStore.EnsureRosterPlayerInviteToken(ctx, "missing_invite", "p1", "org1", "tok"); !errors.Is(err, ErrGameInviteNotFound) {
		t.Fatalf("expected ErrGameInviteNotFound, got %v", err)
	}

	// Now create a real game invite in a clean memory DB to test collision & token mapping
	if err := realStore.CreateGameInvite(ctx, GameInviteRecord{
		GameInviteID: "gi_real",
		OrganizerUID: "org1",
		Roster:       []RosterPlayer{{PlayerID: "p_real"}},
	}); err != nil {
		t.Fatal(err)
	}

	// AddRosterPlayer: invite Set error (call 1, line 433)
	mdbAdd1 := &mockDB{DB: realDB, mockTx: &mockTx{failOnSetCall: 1}}
	dstoreAdd1 := newMockDalgoStore(mdbAdd1)
	if _, err := dstoreAdd1.AddRosterPlayer(ctx, "gi_real", RosterPlayer{PlayerID: "p_add1", InviteToken: "tok_add1"}); err == nil {
		t.Fatal("expected AddRosterPlayer error on invite Set")
	}

	// AddRosterPlayer: token Set error (call 2, line 438)
	mdbAdd2 := &mockDB{DB: realDB, mockTx: &mockTx{failOnSetCall: 2}}
	dstoreAdd2 := newMockDalgoStore(mdbAdd2)
	if _, err := dstoreAdd2.AddRosterPlayer(ctx, "gi_real", RosterPlayer{PlayerID: "p_add2", InviteToken: "tok_add2"}); err == nil {
		t.Fatal("expected AddRosterPlayer error on token Set")
	}

	// Token map read failure -> line 518
	mdbTokenMapErr := &mockDB{DB: realDB, mockTx: &mockTx{getTokenMapErr: errors.New("token map get err")}}
	dstoreTokenMapErr := newMockDalgoStore(mdbTokenMapErr)
	if _, err := dstoreTokenMapErr.EnsureRosterPlayerInviteToken(ctx, "gi_real", "p_real", "org1", "cand_err"); err == nil {
		t.Fatal("expected error on token map read")
	}

	// Invite Set error -> line 530
	mdbSet1 := &mockDB{DB: realDB, mockTx: &mockTx{failOnSetCall: 1}}
	dstoreSet1 := newMockDalgoStore(mdbSet1)
	if _, err := dstoreSet1.EnsureRosterPlayerInviteToken(ctx, "gi_real", "p_real", "org1", "cand_set1"); err == nil {
		t.Fatal("expected error on invite Set")
	}

	// Mapping Set error -> line 537
	mdbSet2 := &mockDB{DB: realDB, mockTx: &mockTx{failOnSetCall: 2}}
	dstoreSet2 := newMockDalgoStore(mdbSet2)
	if _, err := dstoreSet2.EnsureRosterPlayerInviteToken(ctx, "gi_real", "p_real", "org1", "cand_set2"); err == nil {
		t.Fatal("expected error on mapping Set")
	}

	// Pre-populate token mapping pointing to another game -> collision!
	mdbTokenCollision := &mockDB{DB: realDB}
	dstoreCollision := newMockDalgoStore(mdbTokenCollision)
	// Write conflicting token mapping
	_ = realDB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec := record.NewRecordWithData(gameInviteTokenKey("cand_conflict"), &gameInviteTokenDBO{
			GameInviteID: "other_game",
			PlayerID:     "other_player",
		})
		rec.SetError(nil)
		return tx.Set(ctx, rec)
	})
	if _, err := dstoreCollision.EnsureRosterPlayerInviteToken(ctx, "gi_real", "p_real", "org1", "cand_conflict"); !errors.Is(err, ErrInviteTokenCollision) {
		t.Fatalf("expected ErrInviteTokenCollision, got %v", err)
	}

	// SubmitRsvp: player not on roster -> ErrPlayerNotFound
	if _, err := realStore.SubmitRsvp(ctx, "gi_real", RsvpRecord{PlayerID: "unknown_player"}); !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("expected ErrPlayerNotFound, got %v", err)
	}

	// SubmitRsvp: nil Responses map -> line 575
	if err := realStore.CreateGameInvite(ctx, GameInviteRecord{
		GameInviteID: "gi_no_resp",
		OrganizerUID: "org1",
		Roster:       []RosterPlayer{{PlayerID: "p_resp"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := realStore.SubmitRsvp(ctx, "gi_no_resp", RsvpRecord{PlayerID: "p_resp", Status: RsvpGoing}); err != nil {
		t.Fatalf("SubmitRsvp with nil responses: %v", err)
	}

	// SubmitRsvp: Set error -> line 582
	mdbRsvpSet := &mockDB{DB: realDB, mockTx: &mockTx{failOnSetCall: 1}}
	dstoreRsvpSet := newMockDalgoStore(mdbRsvpSet)
	if _, err := dstoreRsvpSet.SubmitRsvp(ctx, "gi_no_resp", RsvpRecord{PlayerID: "p_resp", Status: RsvpGoing}); err == nil {
		t.Fatal("expected error on SubmitRsvp Set")
	}

	// SubmitRsvp: Get generic error, Set error
	mdb.mockTx = &mockTx{getErr: errors.New("submit rsvp get err")}
	if _, err := dstore.SubmitRsvp(ctx, "gi_real", RsvpRecord{PlayerID: "p_real"}); err == nil {
		t.Fatal("expected SubmitRsvp get error")
	}
	mdb.mockTx = &mockTx{setErr: errors.New("submit rsvp set err")}
	if _, err := dstore.SubmitRsvp(ctx, "gi_real", RsvpRecord{PlayerID: "p_real"}); err == nil {
		t.Fatal("expected SubmitRsvp set error")
	}

	// ListGameInvitesByOrganizer: query error
	mdb.mockTx = nil
	mdb.queryErr = errors.New("query organizer error")
	if _, err := dstore.ListGameInvitesByOrganizer(ctx, "org1"); err == nil {
		t.Fatal("expected query error")
	}

	// PutGameInviteParticipant: Set error
	mdb.queryErr = nil
	mdb.mockTx = &mockTx{setErr: errors.New("put participant set err")}
	if err := dstore.PutGameInviteParticipant(ctx, "acc1", "gi1"); err == nil {
		t.Fatal("expected PutGameInviteParticipant set error")
	}

	// ListGameInvitesByParticipant: query error
	mdb.mockTx = nil
	mdb.queryErr = errors.New("participant query err")
	if _, err := dstore.ListGameInvitesByParticipant(ctx, "acc1"); err == nil {
		t.Fatal("expected participant query error")
	}

	// ListGameInvitesByParticipant: stale index skipped!
	partDB := sneatcoretesting.NewMemoryDB()
	partStore := newMockDalgoStore(partDB)
	_ = partStore.PutGameInviteParticipant(ctx, "user_part", "stale_game_id")
	// stale_game_id does not exist in partStore
	invs, err := partStore.ListGameInvitesByParticipant(ctx, "user_part")
	if err != nil {
		t.Fatalf("unexpected error with stale index: %v", err)
	}
	if len(invs) != 0 {
		t.Fatalf("expected 0 invites, got %d", len(invs))
	}

	// ListGameInvitesByParticipant: generic GetGameInvite error returned
	partErrDB := &mockDB{DB: partDB}
	partErrStore := newMockDalgoStore(partErrDB)
	partErrDB.mockReadTx = &mockReadTx{getErr: errors.New("game read fail")}
	if _, err := partErrStore.ListGameInvitesByParticipant(ctx, "user_part"); err == nil {
		t.Fatal("expected generic GetGameInvite error")
	}
}

func TestStoreDalgo_RemainingBranches(t *testing.T) {
	ctx := context.Background()
	mdb := &mockDB{DB: sneatcoretesting.NewMemoryDB()}
	dstore := newMockDalgoStore(mdb)

	// Append: getEventLog generic error
	mdb.mockTx = &mockTx{getErr: errors.New("read event log failure")}
	if _, err := dstore.Append(ctx, "g1", et.Event{EventID: "e1"}); err == nil {
		t.Fatal("expected Append getEventLog error")
	}

	// Append: Set error
	mdb.mockTx = &mockTx{setErr: errors.New("append set failure")}
	if _, err := dstore.Append(ctx, "g1", et.Event{EventID: "e1"}); err == nil {
		t.Fatal("expected Append Set error")
	}

	// List: getEventLog generic error
	mdb.mockTx = nil
	mdb.mockReadTx = &mockReadTx{getErr: errors.New("list read error")}
	if _, err := dstore.List(ctx, "g1"); err == nil {
		t.Fatal("expected List error")
	}
}
