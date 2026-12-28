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

// The native paid pilot and the DALgo membership adapter intentionally share
// one TEST product key. Exercise both real encodings on the loopback emulator.
//
// specscore:verifies feature/hextlers-test-reservations#ac:complimentary
func TestMembershipFirestorePilot(t *testing.T) {
	ctx := t.Context()
	project, paid := codeProject(), pilotFixture(true)
	p := pilotClient(t, project, paid)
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
