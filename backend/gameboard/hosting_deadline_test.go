// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// specscore:verifies feature/hextlers-test-reservations#ac:retry
func TestCheckoutCommitFence(t *testing.T) {
	ctx, db := t.Context(), sneatcoretesting.NewMemoryDB()
	h, o := testHosting(), testOrder()
	g, err := reserveTest(ctx, db, h, o, testSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	cutoff := time.UnixMilli(o.Expires).Add(-3 * time.Minute)
	updated, read := testSnapshot, cutoff.Add(-time.Microsecond)
	var fault error
	mutate := false
	_, key := hostingKeys("personal", o.GameID)
	witness := func(_ context.Context, path string, into any) (time.Time, time.Time, error) {
		if path != key.String() {
			t.Fatal("wrong receipt path")
		}
		v := into.(*storedGame)
		*v = storedGame{Order: storedOrder(o), AcceptedAt: g.AcceptedAt, InvoiceID: g.InvoiceID, Decision: g.Decision}
		if mutate {
			v.Order.AmountMinor++
		}
		return updated, read, fault
	}
	check := func(want error) {
		t.Helper()
		at, e := h.CheckCheckout(ctx, db, o.AppUserID, o.SpaceID, g, witness)
		if !errors.Is(e, want) || (want == nil && !at.Equal(cutoff)) || (want != nil && !at.IsZero()) {
			t.Fatal("unexpected gate", at, e)
		}
	}
	check(nil)
	read = cutoff
	check(ErrHostingLate)
	updated, read = cutoff, cutoff.Add(time.Second)
	check(ErrHostingLate)
	updated, read = testSnapshot.Add(-time.Microsecond), testSnapshot
	check(ErrHostingLate)
	updated, read = testSnapshot, testSnapshot.Add(-time.Microsecond)
	check(ErrHostingLate)
	mutate = true
	check(ErrHostingConflict)
	fault = errors.New("lost read")
	check(fault)
	g.AcceptedAt++
	check(ErrHostingConflict)
	g.AcceptedAt--
	h.ValidateSelection = func(HostingOrder) error { return ErrHostingConflict }
	check(ErrHostingConflict)
	h = testHosting()
	o.AppUserID = "peer"
	check(ErrHostingDenied)
	o = testOrder()
	h.VerifyOwner = nil
	check(ErrHostingDenied)
	h = testHosting()
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	fault = nil
	check(context.Canceled)
}
