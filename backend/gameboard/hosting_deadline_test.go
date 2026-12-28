// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// specscore:verifies feature/hextlers-test-reservations#ac:observation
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
	onRead := func() {}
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
		onRead()
		return updated, read, fault
	}
	uid, space, telegram := o.AppUserID, o.SpaceID, o.MessengerUserID
	check := func(want error) {
		t.Helper()
		at, e := h.CheckCheckout(ctx, db, uid, space, telegram, true, g, witness)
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
	updated, read = time.Time{}, testSnapshot
	check(ErrHostingLate)
	updated, read = testSnapshot, time.Time{}
	check(ErrHostingLate)

	// Each later case starts from evidence that passes on its own.
	updated, read = testSnapshot, cutoff.Add(-time.Microsecond)
	check(nil)
	mutate = true
	check(ErrHostingConflict)
	mutate = false
	fault = errors.New("lost read")
	check(fault)
	fault = nil
	g.AcceptedAt++
	check(ErrHostingConflict)
	g.AcceptedAt--
	h.ValidateSelection = func(HostingOrder) error { return ErrHostingConflict }
	check(ErrHostingConflict)
	h = testHosting()
	ownerChecked := false
	h.VerifyOwner = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID) error {
		ownerChecked = true
		return ErrHostingDenied
	}
	check(ErrHostingDenied)
	if !ownerChecked {
		t.Fatal("ownership was not checked in the transaction")
	}
	h = testHosting()
	check(nil)

	// The embedded interface is nil, so any storage call panics.
	type untouchedDB struct{ dal.DB }
	type call struct {
		host                 TestHosting
		db                   dal.DB
		uid, space, telegram string
		registered           bool
		want                 HostedGame
		witness              HostingWitness
	}
	unread := func(context.Context, string, any) (time.Time, time.Time, error) {
		t.Error("denied call reached the witness")
		return time.Time{}, time.Time{}, nil
	}
	for _, tc := range []struct {
		name   string
		change func(*call)
	}{
		{"no database", func(c *call) { c.db = nil }},
		{"no witness", func(c *call) { c.witness = nil }},
		{"no selection check", func(c *call) { c.host.ValidateSelection = nil }},
		{"no owner check", func(c *call) { c.host.VerifyOwner = nil }},
		{"no environment", func(c *call) { c.host.Environment = "" }},
		{"prod environment", func(c *call) { c.host.Environment = "prod" }},
		{"no scope", func(c *call) { c.host.Scope, c.want.Order.Scope = "", "" }},
		{"no bot code", func(c *call) { c.host.BotCode, c.want.Order.BotCode = "", "" }},
		{"no bot ID", func(c *call) { c.host.BotID, c.want.Order.BotID = "", "" }},
		{"other scope", func(c *call) { c.host.Scope += "x" }},
		{"other bot code", func(c *call) { c.host.BotCode += "x" }},
		{"other bot ID", func(c *call) { c.host.BotID += "1" }},
		{"other account", func(c *call) { c.uid += "x" }},
		{"no account", func(c *call) { c.uid, c.want.Order.AppUserID = "", "" }},
		{"malformed account", func(c *call) { c.uid, c.want.Order.AppUserID = "a/b", "a/b" }},
		{"other Space", func(c *call) { c.space += "x" }},
		{"no Space", func(c *call) { c.space, c.want.Order.SpaceID = "", "" }},
		{"malformed Space", func(c *call) { c.space, c.want.Order.SpaceID = "a/b", "a/b" }},
		{"relinked Telegram", func(c *call) { c.telegram += "1" }},
		{"unlinked Telegram", func(c *call) { c.telegram = "" }},
		{"malformed Telegram", func(c *call) { c.telegram, c.want.Order.MessengerUserID = "0", "0" }},
		{"registration lost", func(c *call) { c.registered = false }},
		{"never registered", func(c *call) { c.want.Order.Registered = false }},
		{"no game", func(c *call) { c.want.Order.GameID = "" }},
		{"malformed game", func(c *call) { c.want.Order.GameID = "a/b" }},
		{"invalid terms", func(c *call) { c.want.Order.AmountMinor = 0 }},
	} {
		c := call{testHosting(), untouchedDB{}, uid, space, telegram, true, g, unread}
		tc.change(&c)
		at, e := c.host.CheckCheckout(ctx, c.db, c.uid, c.space, c.telegram, c.registered, c.want, c.witness)
		if !errors.Is(e, ErrHostingDenied) || !at.IsZero() {
			t.Error(tc.name, at, e)
		}
	}

	// Cancel during the receipt read, with otherwise valid evidence.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	onRead = cancel
	check(context.Canceled)
}
