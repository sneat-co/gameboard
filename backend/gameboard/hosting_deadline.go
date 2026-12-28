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
// specscore:implements feature/hextlers-test-reservations#req:observation
func (h TestHosting) CheckCheckout(ctx context.Context, db dal.DB, uid, space string, want HostedGame, witness HostingWitness) (time.Time, error) {
	if db == nil || witness == nil || h.ValidateSelection == nil || uid == "" || uid != want.Order.AppUserID || space != want.Order.SpaceID {
		return time.Time{}, ErrHostingDenied
	}
	var got HostedGame
	err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var e error
		got, e = h.Lookup(ctx, tx, uid, space, want.Order.GameID)
		return e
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
