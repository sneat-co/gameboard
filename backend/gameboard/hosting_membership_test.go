// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// The memory database serializes generic records through JSON. Reconstitute
// their known Firestore timestamp and integer types only in this test adapter.
// Production rejects timestamps of the wrong type on the unmodified read.
type membershipTestDB struct{ dal.DB }

type membershipTestReader struct{ dal.ReadTransaction }

func (tx membershipTestReader) Get(ctx context.Context, rec record.Record) error {
	return membershipTestGet(ctx, tx.ReadTransaction, rec)
}

type membershipTestWriter struct{ dal.ReadwriteTransaction }

func (tx membershipTestWriter) Get(ctx context.Context, rec record.Record) error {
	return membershipTestGet(ctx, tx.ReadwriteTransaction, rec)
}

func membershipTestGet(ctx context.Context, tx dal.ReadTransaction, rec record.Record) error {
	if err := tx.Get(ctx, rec); err != nil {
		return err
	}
	if rec.Key().Collection() != "gameboardHostingProducts" {
		return nil
	}
	fields, ok := rec.Data().(*map[string]any)
	if !ok {
		return nil
	}
	for key, value := range *fields {
		switch key {
		case "complimentaryFrom", "complimentaryUntil", "revokedAt":
			if date, ok := value.(string); ok {
				if stamp, err := time.Parse(time.RFC3339Nano, date); err == nil {
					(*fields)[key] = stamp
				}
			}
		case "revision", "accepted":
			if n, ok := value.(float64); ok {
				(*fields)[key] = int64(n)
			}
		}
	}
	return nil
}

func (db membershipTestDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return db.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, membershipTestReader{tx})
	}, opts...)
}

func (db membershipTestDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, membershipTestWriter{tx})
	}, opts...)
}

type membershipFixture struct {
	uid, space string
	db         membershipTestDB
	membership TestMembership
}

func newMembershipFixture() membershipFixture {
	return membershipFixture{
		uid: "verified", space: "personal", db: membershipTestDB{sneatcoretesting.NewMemoryDB()},
		membership: TestMembership{Environment: "test", VerifyOwner: testHosting().VerifyOwner},
	}
}

func (f membershipFixture) read(t *testing.T) (s MembershipSnapshot) {
	t.Helper()
	if err := f.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		s, err = f.membership.Read(ctx, tx, f.uid, f.space)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func (f membershipFixture) raw(t *testing.T) map[string]any {
	t.Helper()
	return f.readProduct(t, "personal")
}

func (f membershipFixture) readProduct(t *testing.T, space coretypes.SpaceID) map[string]any {
	t.Helper()
	key, _ := hostingKeys(space, "unused")
	var fields map[string]any
	if err := f.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(key, &fields))
	}); err != nil {
		t.Fatal(err)
	}
	return fields
}

func (f membershipFixture) reserve(ctx context.Context, claim MembershipClaim, snapshot, paidUntil time.Time) error {
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		write, err := f.membership.PrepareReservation(ctx, tx, f.uid, f.space, claim,
			func(context.Context, dal.ReadTransaction, MembershipSnapshot, bool) (MembershipReservationWindow, error) {
				return MembershipReservationWindow{SnapshotAt: snapshot, PaidUntil: paidUntil}, nil
			})
		if err != nil {
			return err
		}
		return write.Write(ctx)
	})
}

func (f membershipFixture) grant(ctx context.Context, claim MembershipClaim, evidence MembershipGrant) error {
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		write, err := f.membership.PrepareGrant(ctx, tx, f.uid, f.space, claim,
			func(context.Context, dal.ReadTransaction, MembershipSnapshot) (MembershipGrant, error) {
				return evidence, nil
			})
		if err != nil {
			return err
		}
		return write.Write(ctx)
	})
}

func giftClaim(a, b string) MembershipClaim {
	return MembershipClaim{Hash: strings.Repeat(a, 64), InviteRef: strings.Repeat(b, 64)}
}

// specscore:verifies feature/hextlers-test-reservations#ac:complimentary
func TestMembershipStackAndExpiry(t *testing.T) {
	f := newMembershipFixture()
	ctx := t.Context()
	at := testSnapshot.UTC()
	day := 24 * time.Hour
	paidEnd := at.Add(day)
	a, b := giftClaim("1", "2"), giftClaim("3", "4")
	firstEnd := paidEnd.Add(7 * day)
	secondEnd := firstEnd.Add(11 * day)
	absent := f.read(t)
	if absent.Pending() || absent.ActiveAt(at) {
		t.Fatal("absent membership grants access")
	}
	if err := f.reserve(ctx, a, at, paidEnd); err != nil {
		t.Fatal(err)
	}
	pending := f.read(t)
	if !pending.Pending() || pending.ActiveAt(at) {
		t.Fatal("reservation did not passively fence the product")
	}
	stated, err := json.Marshal(pending)
	if err != nil || string(stated) != "{}" || fmt.Sprintf("%#v", pending) != "{private}" ||
		fmt.Sprintf("%+v", a) != "{private}" {
		t.Fatal("private claim evidence escaped")
	}
	if err = f.grant(ctx, a, MembershipGrant{CommittedAt: at, From: paidEnd, Until: firstEnd, Issuer: "owner"}); err != nil {
		t.Fatal(err)
	}
	if err = f.reserve(ctx, a, at, paidEnd); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("completed claim reserved twice: %v", err)
	}
	if err = f.grant(ctx, a, MembershipGrant{CommittedAt: at, From: paidEnd, Until: firstEnd, Issuer: "owner"}); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("completed claim granted twice: %v", err)
	}

	// A later renewal can leave a gap between gift intervals. An unexpired
	// interval cannot be overwritten and the gap cannot be granted for free.
	if err = f.reserve(ctx, b, at, firstEnd.Add(day)); !errors.Is(err, ErrMembershipGap) || f.read(t).Pending() {
		t.Fatalf("unrepresentable interval was reserved: %v", err)
	}
	if err = f.reserve(ctx, b, at, paidEnd); err != nil {
		t.Fatal(err)
	}
	if err = f.grant(ctx, b, MembershipGrant{CommittedAt: at, From: firstEnd.Add(day), Until: secondEnd, Issuer: "owner"}); !errors.Is(err, ErrMembershipGap) {
		t.Fatalf("unrepresentable interval was granted: %v", err)
	}
	if err = f.grant(ctx, b, MembershipGrant{CommittedAt: at, From: firstEnd.Add(-day), Until: secondEnd, Issuer: "owner"}); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("earlier grant was overwritten: %v", err)
	}
	if err = f.grant(ctx, b, MembershipGrant{CommittedAt: at, From: firstEnd, Until: secondEnd, Issuer: "owner"}); err != nil {
		t.Fatal(err)
	}
	stacked := f.read(t)
	from, until := stacked.Period()
	if !from.Equal(paidEnd) || !until.Equal(secondEnd) || stacked.Pending() || stacked.ActiveAt(at) ||
		!stacked.ActiveAt(paidEnd) || !stacked.ActiveAt(firstEnd) || stacked.ActiveAt(secondEnd) {
		t.Fatal("stacking lost a date or violated an interval boundary")
	}
	if got := f.raw(t); got["lastInviteRef"] != b.InviteRef || got["entitlementUID"] != f.uid {
		t.Fatal("wrong accepted account or invite digest")
	}
}

func TestMembershipReservationReplayAndRelease(t *testing.T) {
	f := newMembershipFixture()
	at := testSnapshot.UTC()
	claim := giftClaim("5", "6")
	ctx := t.Context()
	if err := f.reserve(ctx, claim, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	before := f.raw(t)
	if err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		noWrite := &hostingSetFault{ReadwriteTransaction: tx, failAt: 1}
		w, err := f.membership.PrepareReservation(ctx, noWrite, f.uid, f.space, claim,
			func(_ context.Context, _ dal.ReadTransaction, _ MembershipSnapshot, replay bool) (MembershipReservationWindow, error) {
				if !replay {
					t.Error("matching pending attempt was not recognized")
				}
				return MembershipReservationWindow{SnapshotAt: at}, nil
			})
		if err != nil {
			return err
		}
		if err = w.Write(ctx); err != nil {
			return err
		}
		if err = w.Write(ctx); !errors.Is(err, ErrHostingConflict) || noWrite.calls != 0 {
			t.Fatal("replay staged a write or the capability was reusable")
		}
		return nil
	}); err != nil || !maps.Equal(before, f.raw(t)) {
		t.Fatalf("replay changed product: %v", err)
	}
	other := giftClaim("7", "8")
	if err := f.reserve(ctx, other, at, time.Time{}); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("competing attempt: %v", err)
	}
	release := func(claim MembershipClaim, prove error) error {
		return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			w, err := f.membership.PrepareRelease(ctx, tx, f.uid, f.space, claim,
				func(context.Context, dal.ReadTransaction, MembershipSnapshot) error { return prove })
			if err != nil {
				return err
			}
			return w.Write(ctx)
		})
	}
	if err := release(other, nil); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("competitor released fence: %v", err)
	}
	if err := release(claim, context.DeadlineExceeded); !errors.Is(err, context.DeadlineExceeded) || !f.read(t).Pending() {
		t.Fatalf("ambiguous release cleared fence: %v", err)
	}

	// Aborting after staging does not release the original reservation.
	if err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		write, err := f.membership.PrepareRelease(ctx, tx, f.uid, f.space, claim,
			func(context.Context, dal.ReadTransaction, MembershipSnapshot) error { return nil })
		if err != nil {
			return err
		}
		if err = write.Write(ctx); err != nil {
			return err
		}
		return context.Canceled
	}); !errors.Is(err, context.Canceled) || !f.read(t).Pending() {
		t.Fatalf("aborted release changed product: %v", err)
	}
	if err := release(claim, nil); err != nil || f.read(t).Pending() || len(f.raw(t)) != 0 {
		t.Fatalf("qualified release did not clear pending-only fields: %v", err)
	}
	if err := release(claim, nil); !errors.Is(err, ErrHostingMissing) {
		t.Fatalf("unreserved release returned %v", err)
	}
}

func TestMembershipPreservesPaidProduct(t *testing.T) {
	for _, hosted := range []bool{false, true} {
		f := newMembershipFixture()
		at := testSnapshot.UTC()
		ctx := t.Context()
		order := testOrder()
		var want map[string]any
		var game HostedGame
		var err error
		if hosted {
			s := pilotRecord{Revision: 9, Member: "HX-" + strings.Repeat("3", 32), MemberSKU: "hextlers-yearly",
				CreateKey: "1800000000000:" + strings.Repeat("2", 64), GameID: order.GameID, Lobby: "recovery"}
			want = s.fields(f.uid, f.space)
			key, _ := hostingKeys("personal", "unused")
			if err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Set(ctx, record.NewRecordWithData(key, want))
			}); err != nil {
				t.Fatal(err)
			}
		} else {
			game, err = reserveTest(ctx, f.db, testHosting(), order, at)
			if err != nil {
				t.Fatal(err)
			}
			want = map[string]any{"gameID": order.GameID}
		}
		claim := giftClaim("a", "b")
		if err = f.reserve(ctx, claim, at, time.Time{}); err != nil {
			t.Fatal(err)
		}
		if !hosted {
			got, e := reserveTest(ctx, f.db, testHosting(), order, at)
			if e != nil || got != game {
				t.Fatalf("existing paid reservation did not recover: %v", e)
			}
			_, e = testHosting().CheckCheckout(ctx, f.db, f.uid, f.space, order.MessengerUserID, true, game,
				func(context.Context, string, any) (time.Time, time.Time, error) {
					t.Error("legacy checkout reached witness despite a pending claim")
					return time.Time{}, time.Time{}, nil
				})
			if !errors.Is(e, ErrHostingConflict) {
				t.Fatalf("legacy checkout did not fence: %v", e)
			}
		}
		if err = f.grant(ctx, claim, MembershipGrant{CommittedAt: at, From: at, Until: at.Add(time.Hour), Issuer: "owner"}); err != nil {
			t.Fatal(err)
		}
		doc, err := decodeHostingProduct(f.raw(t), f.uid, f.space)
		if err != nil || !maps.Equal(doc.paid, want) {
			t.Fatalf("complimentary writes changed the preexisting paid product: %v", err)
		}
	}
}

func TestMembershipPaidReserveAfterExpiry(t *testing.T) {
	f := newMembershipFixture()
	ctx := t.Context()
	at := testSnapshot.UTC()
	claim := giftClaim("a", "b")
	if err := f.reserve(ctx, claim, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	h, order := testHosting(), testOrder()
	admit := h.AdmitInvoice
	h.AdmitInvoice = func(context.Context, dal.ReadwriteTransaction, HostingOrder) (string, error) {
		t.Error("paid invoice admission was called while complimentary coverage was unresolved or active")
		return "", ErrHostingDenied
	}
	if _, err := reserveTest(ctx, f.db, h, order, at); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("pending claim did not block paid reserve: %v", err)
	}
	start, end := at.Add(time.Minute), at.Add(2*time.Minute)
	if err := f.grant(ctx, claim, MembershipGrant{CommittedAt: at, From: start, Until: end, Issuer: "owner"}); err != nil {
		t.Fatal(err)
	}
	for _, now := range []time.Time{at, start} {
		if _, err := reserveTest(ctx, f.db, h, order, now); !errors.Is(err, ErrHostingConflict) {
			t.Fatalf("scheduled/active grant did not block paid reserve: %v", err)
		}
	}
	h.AdmitInvoice = admit
	if _, err := reserveTest(ctx, f.db, h, order, end); err != nil {
		t.Fatal(err)
	}
	doc, err := decodeHostingProduct(f.raw(t), f.uid, f.space)
	if from, until := doc.Period(); err != nil || from != start || until != end || doc.paid["gameID"] != order.GameID {
		t.Fatalf("paid reserve replaced complimentary fields: %v", err)
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:complimentary
func TestMembershipPaidReserveUsesPersistedMillisecond(t *testing.T) {
	at := testSnapshot.UTC()
	giftEnd := at.Add(123*time.Millisecond + 400*time.Microsecond)
	for _, tc := range []struct {
		name      string
		snapshot  time.Time
		wantError error
	}{
		{"same millisecond after gift ends", giftEnd.Add(100 * time.Microsecond), ErrHostingConflict},
		{"next millisecond", at.Add(124 * time.Millisecond), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, f := t.Context(), newMembershipFixture()
			claim := giftClaim("a", "b")
			if err := f.reserve(ctx, claim, at, time.Time{}); err != nil {
				t.Fatal(err)
			}
			if err := f.grant(ctx, claim, MembershipGrant{CommittedAt: at, From: at, Until: giftEnd, Issuer: "owner"}); err != nil {
				t.Fatal(err)
			}
			h, order := testHosting(), testOrder()
			_, gameKey := hostingKeys(coretypes.SpaceID(order.SpaceID), order.GameID)
			game, err := reserveTest(ctx, f.db, h, order, tc.snapshot)
			checkCheckout := func() (time.Time, error) {
				return h.CheckCheckout(ctx, f.db, f.uid, f.space, order.MessengerUserID, true, game,
					func(ctx context.Context, path string, into any) (time.Time, time.Time, error) {
						if path != gameKey.String() {
							t.Fatal("checkout read a different receipt")
						}
						err := f.db.Get(ctx, record.NewRecordWithData(gameKey, into))
						return tc.snapshot, tc.snapshot.Add(time.Microsecond), err
					})
			}
			if err == nil && tc.wantError != nil {
				_, checkoutErr := checkCheckout()
				t.Fatalf("reservation admitted an invoice in the overlapping millisecond; checkout returned %v", checkoutErr)
			}
			if !errors.Is(err, tc.wantError) {
				t.Fatalf("reserve returned %v, want %v", err, tc.wantError)
			}
			if tc.wantError != nil {
				admissionKey, _ := testAdmission(order.GameID)
				for _, key := range []*record.Key{gameKey, admissionKey} {
					if err := f.db.Get(ctx, record.NewRecordWithData(key, &map[string]any{})); !record.IsNotFound(err) {
						t.Fatalf("blocked reserve wrote a receipt or invoice admission: %v", err)
					}
				}
				if game != (HostedGame{}) || f.raw(t)["gameID"] != nil {
					t.Fatal("blocked reserve left a paid pointer")
				}
				return
			}
			if game.AcceptedAt != tc.snapshot.UnixMilli() {
				t.Fatal("reservation did not persist the accepted millisecond")
			}
			cutoff, err := checkCheckout()
			if err != nil || !cutoff.Equal(time.UnixMilli(order.Expires).Add(-3*time.Minute)) {
				t.Fatalf("eligible invoice did not pass checkout observation: %v", err)
			}
		})
	}
}

func TestMembershipCompetingPaidReserve(t *testing.T) {
	f := newMembershipFixture()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	at := testSnapshot.UTC()
	h, order := testHosting(), testOrder()
	admit := h.AdmitInvoice
	reached, proceed := make(chan struct{}), make(chan struct{})
	h.AdmitInvoice = func(ctx context.Context, tx dal.ReadwriteTransaction, order HostingOrder) (string, error) {
		id, err := admit(ctx, tx, order)
		if err != nil {
			return "", err
		}
		close(reached)
		select {
		case <-proceed:
			return id, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	paid := make(chan error, 1)
	go func() {
		_, err := reserveTest(ctx, f.db, h, order, at)
		paid <- err
	}()
	select {
	case <-reached:
	case <-ctx.Done():
		t.Fatal("paid reservation did not reach its write barrier")
	}
	if err := f.reserve(ctx, giftClaim("c", "d"), at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	close(proceed)
	if err := <-paid; !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("contending paid reserve did not observe the pending fence: %v", err)
	}
	raw := f.raw(t)
	if _, exists := raw["gameID"]; exists || !f.read(t).Pending() {
		t.Fatal("losing paid reserve changed the product")
	}
	_, receipt := hostingKeys("personal", order.GameID)
	admission, _ := testAdmission(order.GameID)
	for _, key := range []*record.Key{receipt, admission} {
		if err := f.db.Get(ctx, record.NewRecordWithData(key, &map[string]any{})); !record.IsNotFound(err) {
			t.Fatalf("losing paid reserve left a companion record: %v", err)
		}
	}
}

func TestMembershipAuthorityAndMalformedEvidence(t *testing.T) {
	f := newMembershipFixture()
	ctx, at := t.Context(), testSnapshot.UTC()
	claim := giftClaim("e", "f")
	for _, tc := range []struct {
		environment, uid, space string
		want                    error
	}{
		{"live", f.uid, f.space, ErrHostingDenied},
		{"test", "", f.space, ErrHostingDenied},
		{"test", f.uid, "/other", ErrHostingDenied},
		{"test", "different", f.space, ErrNotAuthorized},
		{"test", f.uid, "other", ErrNotAuthorized},
	} {
		h := TestMembership{Environment: tc.environment, VerifyOwner: f.membership.VerifyOwner}
		if err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			s, err := h.Read(ctx, tx, tc.uid, tc.space)
			if s != (MembershipSnapshot{}) {
				t.Fatal("unauthorized read returned private evidence")
			}
			return err
		}); !errors.Is(err, tc.want) {
			t.Fatalf("authority accepted or returned another error: %v", err)
		}
	}
	for _, fields := range []map[string]any{
		{"entitlementUID": f.uid},
		{"entitlementUID": f.uid, "pendingClaimHash": "raw-token"},
		{"entitlementUID": "wrong", "pendingClaimHash": claim.Hash},
		{"pendingClaimHash": claim.Hash},
		{"lastInviteRef": claim.InviteRef},
		{"revokedAt": at},
		{"complimentaryFrom": at, "complimentaryUntil": at.Add(time.Hour), "lastInviteRef": claim.InviteRef},
		{"gameID": ""},
		{"gameID": strings.Repeat("a", 64), "extra": []any{"secret"}},
		{"kind": "hextlers-hosted-live", "revision": int64(1)},
		pilotRecord{Revision: 1}.fields("wrong", f.space),
	} {
		if _, err := decodeHostingProduct(fields, f.uid, f.space); !errors.Is(err, ErrHostingConflict) {
			t.Fatalf("malformed evidence was accepted: %v", err)
		}
	}
	grant := storedMembership{uid: f.uid, lastInviteRef: claim.InviteRef, issuer: "owner",
		from: at, until: at.Add(time.Hour), revoked: at.Add(time.Minute)}
	p, err := decodeHostingProduct(grant.fields(), f.uid, f.space)
	if err != nil || !p.ActiveAt(at) || p.ActiveAt(grant.revoked) || p.ActiveAt(time.Time{}) {
		t.Fatalf("revoked interval had wrong boundaries: %v", err)
	}
	for _, modify := range []func(map[string]any){
		func(m map[string]any) { m["revokedAt"] = []any{at} },
		func(m map[string]any) { m["issuer"] = " " },
		func(m map[string]any) { m["complimentaryFrom"] = at.Format(time.RFC3339) },
		func(m map[string]any) { m["complimentaryFrom"] = at.Add(time.Nanosecond) },
		func(m map[string]any) { m["complimentaryUntil"] = at },
	} {
		fields := grant.fields()
		modify(fields)
		if _, e := decodeHostingProduct(fields, f.uid, f.space); !errors.Is(e, ErrHostingConflict) {
			t.Fatalf("malformed entitlement accepted: %v", e)
		}
	}
	// Revocation before a scheduled start clears the effective interval.
	grant.revoked = at.Add(-time.Minute)
	p, err = decodeHostingProduct(grant.fields(), f.uid, f.space)
	if err != nil || p.ActiveAt(at) {
		t.Fatalf("early revocation failed: %v", err)
	}
}

func TestMembershipGrantAtomicWithCompanion(t *testing.T) {
	f := newMembershipFixture()
	ctx, at := t.Context(), testSnapshot.UTC()
	claim := giftClaim("9", "8")
	if err := f.reserve(ctx, claim, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	_, companion := hostingKeys("personal", strings.Repeat("4", 64))
	decide := func(abort bool) error {
		return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			w, err := f.membership.PrepareGrant(ctx, tx, f.uid, f.space, claim,
				func(ctx context.Context, tx dal.ReadTransaction, s MembershipSnapshot) (MembershipGrant, error) {
					if !s.Pending() {
						return MembershipGrant{}, ErrHostingConflict
					}
					if e := tx.Get(ctx, record.NewRecordWithData(companion, &map[string]any{})); !record.IsNotFound(e) {
						return MembershipGrant{}, ErrHostingConflict
					}
					return MembershipGrant{CommittedAt: at, From: at, Until: at.Add(time.Hour), Issuer: "owner"}, nil
				})
			if err != nil {
				return err
			}
			if err = tx.Get(ctx, record.NewRecordWithData(companion, &map[string]any{})); !record.IsNotFound(err) {
				t.Fatal("Grant preparation staged a write before the final companion read")
			}
			if err = w.Write(ctx); err != nil {
				return err
			}
			if err = tx.Set(ctx, record.NewRecordWithData(companion, map[string]any{"committed": true})); err != nil {
				return err
			}
			if abort {
				return context.Canceled
			}
			return nil
		})
	}
	if err := decide(true); !errors.Is(err, context.Canceled) || !f.read(t).Pending() || f.read(t).ActiveAt(at) {
		t.Fatalf("aborted claim exposed coverage: %v", err)
	}
	if err := decide(false); err != nil || f.read(t).Pending() || !f.read(t).ActiveAt(at) {
		t.Fatalf("qualified claim did not persist atomically: %v", err)
	}
}

func TestMembershipContendingClaims(t *testing.T) {
	f := newMembershipFixture()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	at := testSnapshot.UTC()
	ready, start := make(chan struct{}, 2), make(chan struct{})
	type outcome struct {
		claim MembershipClaim
		err   error
	}
	out := make(chan outcome, 2)
	for _, claim := range []MembershipClaim{giftClaim("a", "1"), giftClaim("b", "2")} {
		go func() {
			err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				w, e := f.membership.PrepareReservation(ctx, tx, f.uid, f.space, claim,
					func(ctx context.Context, _ dal.ReadTransaction, _ MembershipSnapshot, _ bool) (MembershipReservationWindow, error) {
						ready <- struct{}{}
						select {
						case <-start:
							return MembershipReservationWindow{SnapshotAt: at}, nil
						case <-ctx.Done():
							return MembershipReservationWindow{}, ctx.Err()
						}
					})
				if e != nil {
					return e
				}
				return w.Write(ctx)
			})
			out <- outcome{claim, err}
		}()
	}
	for range 2 {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("competing claims did not both reach the barrier")
		}
	}
	close(start)
	a, b := <-out, <-out
	if a.err != nil {
		a, b = b, a
	}
	if a.err != nil || !errors.Is(b.err, ErrHostingConflict) || f.raw(t)["pendingClaimHash"] != a.claim.Hash {
		t.Fatalf("competing claims did not serialize: %v / %v", a.err, b.err)
	}
}

func TestMembershipRefusesUnqualifiedWrites(t *testing.T) {
	f := newMembershipFixture()
	ctx, at := t.Context(), testSnapshot.UTC()
	claim := giftClaim("1", "3")
	reject := func(err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("operation returned %v, want %v", err, want)
		}
	}
	reject((MembershipWrite{}).Write(ctx), ErrHostingDenied)
	reject(f.grant(ctx, claim, MembershipGrant{}), ErrHostingMissing)
	reject(f.reserve(ctx, MembershipClaim{Hash: "raw-code"}, at, time.Time{}), ErrHostingDenied)
	reject(f.reserve(ctx, claim, time.Time{}, time.Time{}), ErrHostingDenied)
	bad := f
	bad.membership.Environment = "live"
	reject(bad.reserve(ctx, claim, at, time.Time{}), ErrHostingDenied)

	check := func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := f.membership.PrepareReservation(ctx, tx, f.uid, f.space, claim, nil)
		reject(err, ErrHostingDenied)
		_, err = f.membership.PrepareGrant(ctx, tx, f.uid, f.space, claim, nil)
		reject(err, ErrHostingDenied)
		_, err = f.membership.PrepareRelease(ctx, tx, f.uid, f.space, claim, nil)
		reject(err, ErrHostingDenied)
		_, err = f.membership.PrepareReservation(ctx, tx, f.uid, f.space, claim,
			func(context.Context, dal.ReadTransaction, MembershipSnapshot, bool) (MembershipReservationWindow, error) {
				return MembershipReservationWindow{}, context.DeadlineExceeded
			})
		reject(err, context.DeadlineExceeded)
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		_, err = f.membership.Read(canceled, tx, f.uid, f.space)
		reject(err, context.Canceled)
		w, err := f.membership.PrepareReservation(ctx, tx, f.uid, f.space, claim,
			func(context.Context, dal.ReadTransaction, MembershipSnapshot, bool) (MembershipReservationWindow, error) {
				return MembershipReservationWindow{SnapshotAt: at}, nil
			})
		if err != nil {
			return err
		}
		return w.Write(canceled)
	}
	reject(f.db.RunReadwriteTransaction(ctx, check), context.Canceled)
	if f.read(t).Pending() {
		t.Fatal("canceled membership write created a fence")
	}
	reject(f.reserve(ctx, claim, at, time.Time{}), nil)
	reject(f.grant(ctx, claim, MembershipGrant{CommittedAt: at, From: at.Add(-time.Hour), Until: at, Issuer: "owner"}), ErrHostingDenied)
	reject(f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := f.membership.PrepareGrant(ctx, tx, f.uid, f.space, claim,
			func(context.Context, dal.ReadTransaction, MembershipSnapshot) (MembershipGrant, error) {
				return MembershipGrant{}, context.DeadlineExceeded
			})
		return err
	}), context.DeadlineExceeded)
	_, err := testHosting().CheckCheckout(ctx, newMembershipFixture().db, f.uid, f.space, testOrder().MessengerUserID, true,
		HostedGame{Order: testOrder()},
		func(context.Context, string, any) (time.Time, time.Time, error) {
			t.Fatal("missing paid reservation reached the strong witness")
			return time.Time{}, time.Time{}, nil
		})
	reject(err, ErrHostingMissing)
	for _, target := range []any{&MembershipSnapshot{}, &claim, &MembershipGrant{}} {
		data, err := json.Marshal(target)
		if err != nil || string(data) != "{}" || fmt.Sprintf("%#v", target) != "{private}" ||
			!errors.Is(json.Unmarshal(data, target), ErrHostingDenied) {
			t.Fatal("private storage evidence is a public DTO")
		}
	}
}

func TestMembershipHostedProductValidation(t *testing.T) {
	for _, paid := range []pilotRecord{
		{Revision: -1},
		{Revision: 1, Accepted: 1800000000},
		{Revision: 1, Pending: "order", SKU: "hextlers-yearly"},
		{Revision: 1, MemberSKU: "hextlers-yearly"},
		{Revision: 1, Member: "not-an-invoice", MemberSKU: "hextlers-yearly"},
	} {
		if paid.valid() {
			t.Fatal("invalid hosted state accepted by shared product decoder")
		}
	}
	valid := pilotRecord{Revision: 1, Pending: "order", Code: "HX-" + strings.Repeat("a", 32),
		SKU: "hextlers-yearly", Accepted: 1800000000, Consent: "terms"}
	f := newMembershipFixture()
	key, _ := hostingKeys("personal", "unused")
	if err := f.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(key, valid.fields(f.uid, f.space)))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := reserveTest(t.Context(), f.db, testHosting(), testOrder(), testSnapshot); !errors.Is(err, ErrHostingConflict) {
		t.Fatalf("legacy paid reserve could overwrite a native hosted product: %v", err)
	}
}
