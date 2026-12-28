// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync/atomic"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ErrMembershipGap means a gift cannot currently be scheduled using the one
// approved interval without erasing unexpired coverage or granting the gap.
var ErrMembershipGap = errors.New("complimentary TEST hosting interval cannot be stacked yet")

// TestMembership is a server-side storage boundary for the Hextlers TEST
// product. VerifyOwner must prove registration and current Personal Space
// ownership for this UID on the supplied transaction. Wire it only from
// trusted TEST configuration.
type TestMembership struct {
	Environment string
	VerifyOwner func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID) error
}

type storedMembership struct {
	uid, lastInviteRef, issuer, pending string
	from, until, revoked                time.Time
}

// MembershipSnapshot contains private evidence for a verified owner. A
// pending claim never confers coverage. Keep the snapshot within the server.
type MembershipSnapshot struct{ member storedMembership }

func (MembershipSnapshot) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }
func (*MembershipSnapshot) UnmarshalJSON([]byte) error  { return ErrHostingDenied }
func (MembershipSnapshot) Format(s fmt.State, _ rune)   { _, _ = fmt.Fprint(s, "{private}") }

// Period returns the effective earliest start and exclusive end of the grant.
// A revoked interval is clipped to the revocation time. A zero pair is verified
// absence when the Read that produced this snapshot succeeded.
func (s MembershipSnapshot) Period() (from, until time.Time) {
	m := s.member
	if !m.revoked.IsZero() && m.revoked.Before(m.until) {
		m.until = m.revoked
	}
	if !m.from.Before(m.until) {
		return time.Time{}, time.Time{}
	}
	return m.from, m.until
}

func (s MembershipSnapshot) ActiveAt(at time.Time) bool {
	from, until := s.Period()
	return !at.IsZero() && !at.Before(from) && at.Before(until)
}

func (s MembershipSnapshot) Pending() bool { return s.member.pending != "" }

// blocksCheckout is conservative for existing paid paths that cannot bind a
// future scheduled complimentary start to the receiver's commit deadline.
func (s MembershipSnapshot) blocksCheckout(at time.Time) bool {
	_, until := s.Period()
	return s.Pending() || until.After(at)
}

func membershipInstant(t time.Time) bool {
	return t.Year() <= 9999 && t.After(time.Unix(0, 0)) && t.Location() == time.UTC && t.Nanosecond()%int(time.Microsecond) == 0
}

func (m storedMembership) fields() map[string]any {
	fields := make(map[string]any)
	if m.uid != "" {
		fields["entitlementUID"] = m.uid
	}
	if m.pending != "" {
		fields["pendingClaimHash"] = m.pending
	}
	if !m.from.IsZero() {
		fields["complimentaryFrom"] = m.from
		fields["complimentaryUntil"] = m.until
		fields["lastInviteRef"] = m.lastInviteRef
		fields["issuer"] = m.issuer
		if !m.revoked.IsZero() {
			fields["revokedAt"] = m.revoked
		}
	}
	return fields
}

func (m storedMembership) valid(uid string) bool {
	if m.pending != "" && !hexDigest.MatchString(m.pending) {
		return false
	}
	if m.from.IsZero() {
		return m.until.IsZero() && m.revoked.IsZero() && m.lastInviteRef == "" && m.issuer == "" &&
			((m.pending == "" && m.uid == "") || (m.pending != "" && m.uid == uid))
	}
	return m.uid == uid && membershipInstant(m.from) && membershipInstant(m.until) && m.from.Before(m.until) &&
		hexDigest.MatchString(m.lastInviteRef) && hostingName.MatchString(m.issuer) &&
		(m.revoked.IsZero() || membershipInstant(m.revoked))
}

type hostingProduct struct {
	paid  map[string]any
	pilot pilotRecord
	MembershipSnapshot
}

func decodeHostingProduct(data map[string]any, uid, space string) (hostingProduct, error) {
	paid := make(map[string]any, len(data))
	gift := make(map[string]any)
	for key, value := range data {
		switch key {
		case "entitlementUID", "complimentaryFrom", "complimentaryUntil", "lastInviteRef", "issuer", "revokedAt", "pendingClaimHash":
			gift[key] = value
		default:
			paid[key] = value
		}
	}
	var m storedMembership
	m.uid, _ = gift["entitlementUID"].(string)
	m.from, _ = gift["complimentaryFrom"].(time.Time)
	m.until, _ = gift["complimentaryUntil"].(time.Time)
	m.lastInviteRef, _ = gift["lastInviteRef"].(string)
	m.issuer, _ = gift["issuer"].(string)
	m.revoked, _ = gift["revokedAt"].(time.Time)
	m.pending, _ = gift["pendingClaimHash"].(string)
	if !m.valid(uid) || !maps.Equal(m.fields(), gift) {
		return hostingProduct{}, ErrHostingConflict
	}
	product := hostingProduct{paid: paid, MembershipSnapshot: MembershipSnapshot{member: m}}
	if len(paid) == 0 {
		return product, nil
	}
	if gameID, ok := paid["gameID"].(string); len(paid) == 1 && ok && hexDigest.MatchString(gameID) {
		return product, nil
	}
	var err error
	product.pilot, err = readPilotRecord(paid, uid, space)
	if err != nil {
		return hostingProduct{}, err
	}
	return product, nil
}

func readHostingProduct(ctx context.Context, tx dal.ReadTransaction, key *record.Key, uid, space string) (hostingProduct, error) {
	fields := make(map[string]any)
	if err := tx.Get(ctx, record.NewRecordWithData(key, &fields)); err != nil && !record.IsNotFound(err) {
		return hostingProduct{}, err
	}
	return decodeHostingProduct(fields, uid, space)
}

func (h TestMembership) read(ctx context.Context, tx dal.ReadTransaction, uid, space string) (hostingProduct, *record.Key, error) {
	spaceID := coretypes.SpaceID(space)
	if tx == nil || h.Environment != "test" || h.VerifyOwner == nil ||
		!hostingName.MatchString(uid) || !hostingName.MatchString(space) || coretypes.ValidateSpaceID(spaceID) != nil {
		return hostingProduct{}, nil, ErrHostingDenied
	}
	if err := ctx.Err(); err != nil {
		return hostingProduct{}, nil, err
	}
	if err := h.VerifyOwner(ctx, tx, uid, spaceID); err != nil {
		return hostingProduct{}, nil, err
	}
	key, _ := hostingKeys(spaceID, "unused")
	product, err := readHostingProduct(ctx, tx, key, uid, space)
	return product, key, err
}

// Read checks fresh account authority on tx before reading the private product.
//
// specscore:implements feature/hextlers-test-reservations#req:complimentary
func (h TestMembership) Read(ctx context.Context, tx dal.ReadTransaction, uid, space string) (MembershipSnapshot, error) {
	product, _, err := h.read(ctx, tx, uid, space)
	return product.MembershipSnapshot, err
}

// MembershipClaim contains only lowercase hex digests. The hash identifies
// this exact immutable attempt and the invite reference identifies its invite.
// The caller must compute both on the server from the private claim evidence.
type MembershipClaim struct{ Hash, InviteRef string }

func (MembershipClaim) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }
func (*MembershipClaim) UnmarshalJSON([]byte) error  { return ErrHostingDenied }
func (MembershipClaim) Format(s fmt.State, _ rune)   { _, _ = fmt.Fprint(s, "{private}") }

// MembershipWrite is a single-use write bound to the transaction that performed
// the reads. Call Write once within that transaction after all companion reads.
// Abort the entire transaction on any error. Transaction retries must prepare
// a fresh write and discard results until commit succeeds.
type MembershipWrite struct{ apply func(context.Context) error }

func (w MembershipWrite) Write(ctx context.Context) error {
	if w.apply == nil {
		return ErrHostingDenied
	}
	return w.apply(ctx)
}

func stageMembershipWrite(tx dal.ReadwriteTransaction, key *record.Key, product hostingProduct, next storedMembership) MembershipWrite {
	var written atomic.Bool
	return MembershipWrite{apply: func(ctx context.Context) error {
		if !written.CompareAndSwap(false, true) {
			return ErrHostingConflict
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if next == product.member {
			return nil
		}
		fields := next.fields()
		maps.Copy(fields, product.paid)
		return tx.Set(ctx, record.NewRecordWithData(key, fields))
	}}
}

func (h TestMembership) claim(ctx context.Context, tx dal.ReadwriteTransaction, uid, space string, claim MembershipClaim) (hostingProduct, *record.Key, error) {
	if !hexDigest.MatchString(claim.Hash) || !hexDigest.MatchString(claim.InviteRef) || claim.Hash == claim.InviteRef {
		return hostingProduct{}, nil, ErrHostingDenied
	}
	product, key, err := h.read(ctx, tx, uid, space)
	if err != nil {
		return hostingProduct{}, nil, err
	}
	if (product.Pending() && product.member.pending != claim.Hash) || product.member.lastInviteRef == claim.InviteRef {
		return hostingProduct{}, nil, ErrHostingConflict
	}
	return product, key, nil
}

// MembershipReservationWindow is supplied by the internal caller's proof of
// an eligible invite attempt and its serialized paid horizon. PaidUntil is
// zero only for verified absence. Existing attempts use the original window.
type MembershipReservationWindow struct{ SnapshotAt, PaidUntil time.Time }

// PrepareReservation fences one claim in the product. Verify must read and
// prove the exact invite and registered recipient's identity, matching digest
// and reference, current paid horizon, and eligibility on tx. replay is true
// only when the exact attempt is already pending. The caller must write the
// companion reservation atomically. No access is granted by this write.
//
// specscore:implements feature/hextlers-test-reservations#req:complimentary
func (h TestMembership) PrepareReservation(ctx context.Context, tx dal.ReadwriteTransaction, uid, space string, claim MembershipClaim,
	verify func(context.Context, dal.ReadTransaction, MembershipSnapshot, bool) (MembershipReservationWindow, error),
) (MembershipWrite, error) {
	if verify == nil {
		return MembershipWrite{}, ErrHostingDenied
	}
	product, key, err := h.claim(ctx, tx, uid, space, claim)
	if err != nil {
		return MembershipWrite{}, err
	}
	window, err := verify(ctx, tx, product.MembershipSnapshot, product.Pending())
	if err != nil {
		return MembershipWrite{}, err
	}
	if !membershipInstant(window.SnapshotAt) || (!window.PaidUntil.IsZero() && !membershipInstant(window.PaidUntil)) {
		return MembershipWrite{}, ErrHostingDenied
	}
	_, earlierUntil := product.Period()
	if earlierUntil.After(window.SnapshotAt) && window.PaidUntil.After(earlierUntil) {
		return MembershipWrite{}, ErrMembershipGap
	}
	next := product.member
	next.uid, next.pending = uid, claim.Hash
	return stageMembershipWrite(tx, key, product, next), nil
}

// MembershipGrant carries the fixed service dates from the qualified claim.
// CommittedAt must be the authoritative mutation time of the reservation,
// verified against the exact durable proof and the original exclusive cutoff.
type MembershipGrant struct {
	CommittedAt, From, Until time.Time
	Issuer                   string
}

func (MembershipGrant) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }
func (*MembershipGrant) UnmarshalJSON([]byte) error  { return ErrHostingDenied }
func (MembershipGrant) Format(s fmt.State, _ rune)   { _, _ = fmt.Fprint(s, "{private}") }

// PrepareGrant resolves only the matching pending attempt and consumes the
// fence. Verify must re-read the exact persisted proof and validate its
// cutoff and issuer on tx, then supply the original fixed dates. Commit the
// invite acceptance and this write together. Recover accepted receipts from
// the invite authority and never reconstruct them from the product summary.
//
// specscore:implements feature/hextlers-test-reservations#req:complimentary
func (h TestMembership) PrepareGrant(ctx context.Context, tx dal.ReadwriteTransaction, uid, space string, claim MembershipClaim,
	verify func(context.Context, dal.ReadTransaction, MembershipSnapshot) (MembershipGrant, error),
) (MembershipWrite, error) {
	if verify == nil {
		return MembershipWrite{}, ErrHostingDenied
	}
	product, key, err := h.claim(ctx, tx, uid, space, claim)
	if err != nil {
		return MembershipWrite{}, err
	}
	if !product.Pending() {
		return MembershipWrite{}, ErrHostingMissing
	}
	g, err := verify(ctx, tx, product.MembershipSnapshot)
	if err != nil {
		return MembershipWrite{}, err
	}
	if !membershipInstant(g.CommittedAt) || !membershipInstant(g.From) || !membershipInstant(g.Until) ||
		g.From.Before(g.CommittedAt) || !g.From.Before(g.Until) || !hostingName.MatchString(g.Issuer) {
		return MembershipWrite{}, ErrHostingDenied
	}
	from, until := product.Period()
	if g.From.Before(until) {
		return MembershipWrite{}, ErrHostingConflict
	}
	if until.After(g.CommittedAt) {
		if !g.From.Equal(until) {
			return MembershipWrite{}, ErrMembershipGap
		}
		g.From = from
	}
	next := storedMembership{uid: uid, from: g.From.UTC(), until: g.Until.UTC(), lastInviteRef: claim.InviteRef, issuer: g.Issuer}
	return stageMembershipWrite(tx, key, product, next), nil
}

// PrepareRelease releases only the matching pending attempt. Verify must
// establish a durable fence or definitive nonqualification on tx before
// returning success. Absence, elapsed time and ambiguous writes prove neither
// outcome. Commit the companion fence or resolution in this same transaction.
//
// specscore:implements feature/hextlers-test-reservations#req:complimentary
func (h TestMembership) PrepareRelease(ctx context.Context, tx dal.ReadwriteTransaction, uid, space string, claim MembershipClaim,
	verify func(context.Context, dal.ReadTransaction, MembershipSnapshot) error,
) (MembershipWrite, error) {
	if verify == nil {
		return MembershipWrite{}, ErrHostingDenied
	}
	product, key, err := h.claim(ctx, tx, uid, space, claim)
	if err != nil {
		return MembershipWrite{}, err
	}
	if !product.Pending() {
		return MembershipWrite{}, ErrHostingMissing
	}
	if err := verify(ctx, tx, product.MembershipSnapshot); err != nil {
		return MembershipWrite{}, err
	}
	next := product.member
	next.pending = ""
	if next.from.IsZero() {
		next.uid = ""
	}
	return stageMembershipWrite(tx, key, product, next), nil
}
