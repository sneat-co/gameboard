// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// HostingWitness reads the immutable receipt at the server-selected document
// path on the same strong store as db. Return UpdateTime and ReadTime from
// that snapshot, not application clocks or times supplied by the payer.
type HostingWitness func(ctx context.Context, path string, into any) (updated, read time.Time, err error)

// CheckCheckout rechecks ownership, the active pointer, the agreed terms and
// the database timestamp of the exact committed reservation. A successful
// check is necessary but never sufficient to dispatch. The receiver MUST
// enforce the returned exclusive cutoff at acceptance. Check again before
// releasing its response. This cannot authorize spending or a game start.
//
// The server must resolve uid, space, telegramID and registered from the
// current authenticated session, account and Telegram link for every call.
// Never copy them from want or accept them from a client.
//
// Ownership and the active pointer come from an earlier snapshot than the
// receipt, so either may change before or after this returns. The receiver
// MUST atomically recheck registration, the Telegram link, ownership, the
// pointer, the receipt and the cutoff in its accepting transaction.
//
// specscore:implements feature/hextlers-test-reservations#req:observation
func (h TestHosting) CheckCheckout(ctx context.Context, db dal.DB, uid, space, telegramID string, registered bool, want HostedGame, witness HostingWitness) (time.Time, error) {
	// Refuse wrong wiring, deployment, identity or shape before touching db.
	if h.Environment != "test" || !hostingName.MatchString(h.Scope) || !hostingName.MatchString(h.BotCode) || !validTelegramID(h.BotID) ||
		db == nil || witness == nil || h.VerifyOwner == nil || h.ValidateSelection == nil ||
		!registered || telegramID != want.Order.MessengerUserID ||
		uid != want.Order.AppUserID || space != want.Order.SpaceID ||
		!hostingName.MatchString(uid) || !hostingName.MatchString(space) ||
		coretypes.ValidateSpaceID(coretypes.SpaceID(space)) != nil || !hexDigest.MatchString(want.Order.GameID) || !h.accepts(want.Order) {
		return time.Time{}, ErrHostingDenied
	}
	var got HostedGame
	err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var e error
		var product hostingProduct
		got, product, e = h.read(ctx, tx, uid, space, want.Order.GameID)
		if e != nil {
			return e
		}
		if got == (HostedGame{}) {
			return ErrHostingMissing
		}
		// The legacy receiver does not bind membership evidence at commit.
		// Use the original acceptance snapshot as a conservative lower bound.
		if product.blocksCheckout(time.UnixMilli(got.AcceptedAt)) {
			return ErrHostingConflict
		}
		return nil
	})
	if err != nil {
		return time.Time{}, err
	}
	if got != want {
		return time.Time{}, ErrHostingConflict
	}
	if err = h.ValidateSelection(got.Order); err != nil {
		return time.Time{}, err
	}
	_, key := hostingKeys(coretypes.SpaceID(space), got.Order.GameID)
	var raw storedGame
	updated, read, err := witness(ctx, key.String(), &raw)
	if err != nil {
		return time.Time{}, err
	}
	if err = ctx.Err(); err != nil {
		return time.Time{}, err
	}
	if raw.result() != got {
		return time.Time{}, ErrHostingConflict
	}
	cutoff := time.UnixMilli(got.Order.Expires).UTC().Add(-3 * time.Minute)
	if updated.Before(time.UnixMilli(got.AcceptedAt)) || read.Before(updated) || !read.Before(cutoff) {
		return time.Time{}, ErrHostingLate
	}
	return cutoff, nil
}
