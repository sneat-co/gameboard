//go:build hostingtest && hostedpilot

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

func membershipPilotStore(p *HostedPilot, project string, paid CodeGame) (dal.DB, TestMembership) {
	buyer := coretypes.SpaceID(paid.Space)
	store := dalgo2firestore.NewDatabase(project, p.db)
	membership := TestMembership{Environment: "test", VerifyOwner: func(ctx context.Context, tx dal.ReadTransaction, uid string, space coretypes.SpaceID) error {
		if uid != paid.UID || space != buyer {
			return ErrHostingDenied
		}
		binding := make(map[string]any)
		if err := tx.Get(ctx, record.NewRecordWithData(record.NewKeyWithID("users", uid), &binding)); err != nil {
			return err
		}
		if binding["owner"] != string(space) || binding["active"] != true {
			return ErrHostingDenied
		}
		return nil
	}}
	return store, membership
}

// The native paid pilot and the DALgo membership adapter intentionally share
// one TEST product key. Exercise both real encodings on the loopback emulator.
//
// specscore:verifies feature/hextlers-test-reservations#ac:complimentary
func TestMembershipFirestorePilot(t *testing.T) {
	ctx := t.Context()
	project, paid := codeProject(), pilotFixture(true)
	p := pilotClient(t, project, paid)
	buyer := coretypes.SpaceID(paid.Space)
	store, membership := membershipPilotStore(p, project, paid)
	state := pilotOpen(t, p, paid)
	claim := giftClaim("a", "c")
	product, proofKey := hostingKeys(buyer, strings.Repeat("2", 64))
	start, err := p.db.Doc(product.String()).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := start.ReadTime
	cutoff, paidEnd := snapshot.Add(time.Minute), snapshot.Add(time.Hour)
	proof := map[string]any{"claim": claim.Hash, "invite": claim.InviteRef}
	if err = store.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		write, e := membership.PrepareReservation(ctx, tx, paid.UID, paid.Space, claim,
			func(ctx context.Context, tx dal.ReadTransaction, _ MembershipSnapshot, replay bool) (MembershipReservationWindow, error) {
				if replay {
					return MembershipReservationWindow{}, ErrHostingConflict
				}
				if err := tx.Get(ctx, record.NewRecordWithData(proofKey, &map[string]any{})); !record.IsNotFound(err) {
					return MembershipReservationWindow{}, ErrHostingConflict
				}
				return MembershipReservationWindow{SnapshotAt: snapshot, PaidUntil: paidEnd}, nil
			})
		if e != nil {
			return e
		}
		if e = write.Write(ctx); e != nil {
			return e
		}
		return tx.Set(ctx, record.NewRecordWithData(proofKey, proof))
	}); err != nil {
		t.Fatal(err)
	}
	peer := codeClient(t, project)
	committed, err := peer.GetAll(ctx, []*firestore.DocumentRef{peer.Doc(product.String()), peer.Doc(proofKey.String())})
	if err != nil {
		t.Fatal(err)
	}
	if committed[0].Data()["pendingClaimHash"] != claim.Hash || committed[1].Data()["claim"] != claim.Hash ||
		!committed[0].UpdateTime.Equal(committed[1].UpdateTime) {
		t.Fatal("product fence and proof did not commit together")
	}
	update := committed[1].UpdateTime
	if update.Before(snapshot) || !update.Before(cutoff) || committed[1].ReadTime.Before(update) {
		t.Fatal("emulator did not provide a timely physical witness")
	}
	if got, err := p.Read(ctx, paid.UID, paid.Space); err != nil || got != state {
		t.Fatalf("pending gift broke paid pilot recovery: %v", err)
	}

	paidCode := pilotFixture(false)
	paidCode.Code = "HX-" + strings.Repeat("f", 32)
	if _, err = p.Update(ctx, paid.UID, paid.Space, state.Revision, pilotBegin(paidCode)); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("new paid selection bypassed pending fence: %v", err)
	}
	// Closing an existing lobby is permitted and cannot wipe the fence.
	state, err = p.Update(ctx, paid.UID, paid.Space, state.Revision, func(s *PilotState) error {
		return s.CloseLobby(pilotCreateKey)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		write, e := membership.PrepareGrant(ctx, tx, paid.UID, paid.Space, claim,
			func(ctx context.Context, tx dal.ReadTransaction, s MembershipSnapshot) (MembershipGrant, error) {
				exact := make(map[string]any)
				if err := tx.Get(ctx, record.NewRecordWithData(proofKey, &exact)); err != nil {
					return MembershipGrant{}, err
				}
				if exact["claim"] != claim.Hash || exact["invite"] != claim.InviteRef || !s.Pending() {
					return MembershipGrant{}, ErrHostingConflict
				}
				return MembershipGrant{CommittedAt: update, From: paidEnd, Until: paidEnd.Add(24 * time.Hour), Issuer: "owner"}, nil
			})
		if e != nil {
			return e
		}
		return write.Write(ctx)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Update(ctx, paid.UID, paid.Space, state.Revision, pilotBegin(paidCode)); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("new paid selection bypassed scheduled grant: %v", err)
	}
	state, err = p.Update(ctx, paid.UID, paid.Space, state.Revision, func(s *PilotState) error { return s.EndMember(paid.Code) })
	if err != nil || state.Member != "" {
		t.Fatalf("settled membership could not be ended: %v", err)
	}
	if err = store.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		s, e := membership.Read(ctx, tx, paid.UID, paid.Space)
		from, until := s.Period()
		if e != nil || s.Pending() || from != paidEnd || !until.Equal(paidEnd.Add(24*time.Hour)) {
			t.Error("native paid lifecycle changed the grant")
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
}

func fencePilotClaim(t *testing.T, p *HostedPilot, project string, game CodeGame) func() {
	t.Helper()
	ctx := t.Context()
	store, membership := membershipPilotStore(p, project, game)
	product, _ := hostingKeys(coretypes.SpaceID(game.Space), game.GameID)
	ref := p.db.Doc(product.String())
	doc, err := ref.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	claim := giftClaim("4", "5")
	if err = store.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		write, e := membership.PrepareReservation(ctx, tx, game.UID, game.Space, claim,
			func(context.Context, dal.ReadTransaction, MembershipSnapshot, bool) (MembershipReservationWindow, error) {
				return MembershipReservationWindow{SnapshotAt: doc.ReadTime}, nil
			})
		if e != nil {
			return e
		}
		return write.Write(ctx)
	}); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		doc, e := ref.Get(ctx)
		if e != nil || doc.Data()["pendingClaimHash"] != claim.Hash {
			t.Fatalf("paid action changed the pending claim: %v", e)
		}
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:complimentary
func TestMembershipFirestorePendingFencesPaidCode(t *testing.T) {
	phases := []string{"", "held", "staged", "granted", "delivered"}
	for phase := range len(phases) - 1 {
		from, to := phases[phase], phases[phase+1]
		t.Run("block-or-recover-"+to, func(t *testing.T) {
			ctx := t.Context()
			game, project := pilotFixture(false), codeProject()
			p := pilotClient(t, project, game)
			peer := pilotClient(t, project, game)
			pilotOpen(t, p, game)
			for i := range phase {
				if err := pilotTransition(ctx, p, game, phases[i], phases[i+1]); err != nil {
					t.Fatal(err)
				}
			}
			assertPending := fencePilotClaim(t, p, project, game)
			var before time.Time
			if from != "" {
				before = codeUpdate(t, peer.db, game)
				if err := pilotTransition(ctx, peer, game, from, from); err != nil {
					t.Fatalf("same paid receipt could not recover while claim was pending: %v", err)
				}
				pilotCheckGame(t, peer, game, from)
				if !before.Equal(codeUpdate(t, peer.db, game)) {
					t.Fatal("same paid receipt replay rewrote the receipt")
				}
			}
			err := pilotTransition(ctx, peer, game, from, to)
			if from == "granted" {
				if err != nil {
					t.Fatalf("pending claim prevented settled delivery: %v", err)
				}
				pilotCheckGame(t, peer, game, "delivered")
			} else {
				if !errors.Is(err, ErrHostingConflict) {
					t.Fatalf("pending claim allowed new paid code authority: %v", err)
				}
				if from == "" {
					if _, _, err = peer.ReadGame(ctx, game.UID, game.Space, game.GameID); !errors.Is(err, ErrHostingMissing) {
						t.Fatalf("blocked authority created a code receipt: %v", err)
					}
				} else if !before.Equal(codeUpdate(t, peer.db, game)) {
					t.Fatal("blocked authority updated an existing code receipt")
				}
			}
			assertPending()
		})
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:complimentary
func TestMembershipFirestorePendingFencesPaidMember(t *testing.T) {
	for _, initial := range []string{"absent", "staged", "granted"} {
		t.Run(initial, func(t *testing.T) {
			ctx := t.Context()
			game, project := pilotFixture(true), codeProject()
			p := pilotClient(t, project, game)
			peer := pilotClient(t, project, game)
			pilotOpen(t, p, game)
			from, until := pilotPeriod()
			want := pilotReceipt{game: game, from: from, until: until}
			var original time.Time
			switch initial {
			case "staged":
				if _, err := p.memberStep(ctx, want, false); err != nil {
					t.Fatal(err)
				}
			case "granted":
				stamp, err := p.AuthorizeMember(ctx, game, from, until)
				if err != nil || stamp.IsZero() {
					t.Fatalf("fixture did not grant paid start: %v", err)
				}
				original = stamp
			}
			assertPending := fencePilotClaim(t, p, project, game)
			var before time.Time
			if initial != "absent" {
				before = codeUpdate(t, peer.db, game)
			}
			stamp, err := peer.AuthorizeMember(ctx, game, from, until)
			if initial == "granted" {
				if err != nil || stamp != original || !before.Equal(codeUpdate(t, peer.db, game)) {
					t.Fatalf("already granted paid member start was lost or rewritten: %v", err)
				}
				if err = peer.ResolveMember(ctx, game, "granted", true); err != nil {
					t.Fatalf("already granted member start could not settle: %v", err)
				}
				pilotCheckGame(t, peer, game, "delivered")
				if stamp, err = peer.AuthorizeMember(ctx, game, from, until); err != nil || stamp != original {
					t.Fatalf("settled member start lost its original authorization: %v", err)
				}
			} else {
				if !errors.Is(err, ErrHostingConflict) || !stamp.IsZero() {
					t.Fatalf("pending claim allowed new paid member authority: %v", err)
				}
				if initial == "staged" {
					stamp, err = peer.memberStep(ctx, want, true)
					if !errors.Is(err, ErrHostingConflict) || !stamp.IsZero() || !before.Equal(codeUpdate(t, peer.db, game)) {
						t.Fatalf("pending claim did not fence the direct member grant step: %v", err)
					}
					pilotCheckGame(t, peer, game, "staged")
				} else if _, _, err = peer.ReadGame(ctx, game.UID, game.Space, game.GameID); !errors.Is(err, ErrHostingMissing) {
					t.Fatalf("blocked authority created a member receipt: %v", err)
				}
			}
			assertPending()
		})
	}
}
