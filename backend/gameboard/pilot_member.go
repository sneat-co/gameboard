//go:build hostingtest && hostedpilot

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"
)

// AuthorizeMember is only for a trusted host supplying verified paid-period
// evidence and a frozen room. Stage a passive decision, then prove its commit
// preceded both deadlines. In the grant transaction recheck the same pointer
// revision and read the membership fence again. A subsequent reversal cannot
// rewrite a committed grant. The stamp is returned only after successful commit.
//
// specscore:implements feature/hextlers-test-reservations#req:hosted-pilot
func (p *HostedPilot) AuthorizeMember(ctx context.Context, g CodeGame, paidFrom, paidUntil time.Time) (time.Time, error) {
	r := pilotReceipt{game: g, from: paidFrom, until: paidUntil}
	if !p.ready() || p.proof == nil || !pilotGame(g) || !memberSKU(g.SKU) || !r.canonicalPeriod() {
		return time.Time{}, ErrHostingDenied
	}
	if stamp, err := p.memberStep(ctx, r, false); err != nil || !stamp.IsZero() {
		return stamp, err
	}
	return p.memberStep(ctx, r, true)
}

func (p *HostedPilot) memberStep(ctx context.Context, want pilotReceipt, grant bool) (time.Time, error) {
	var stamp time.Time
	err := p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		stamp = time.Time{}
		g := want.game
		s, product, _, err := p.pointer(ctx, tx, g.UID, g.Space)
		if err != nil {
			return err
		}
		doc, r, err := p.receipt(tx, g.UID, g.Space, g.GameID)
		if err != nil {
			return err
		}
		if doc.Exists() {
			if r.game != g || r.from != want.from || r.until != want.until {
				return ErrHostingConflict
			}
			switch r.state {
			case "granted", "delivered":
				// This is an existing authorization, never a new grant.
				stamp = r.stamp
				return nil
			case "staged":
				if r.revision != s.Revision {
					return ErrHostingConflict
				}
			default:
				return ErrHostingConflict
			}
		} else if grant {
			return ErrHostingMissing
		}
		if product.Pending() || s.GameID != g.GameID || s.Member != g.Code || s.MemberSKU != g.SKU ||
			(s.LobbyCode != "" && s.LobbyCode != g.Code) {
			return ErrHostingConflict
		}
		if !want.fits(doc.ReadTime) {
			return ErrHostingLate
		}
		if err = p.proof(ctx, tx, g, want.from, want.until); err != nil {
			return err
		}
		if !grant {
			if doc.Exists() {
				return nil
			}
			stage := want
			stage.revision, stage.snapshot, stage.state = s.Revision, doc.ReadTime, "staged"
			if !stage.valid() {
				return ErrHostingDenied
			}
			return tx.Create(doc.Ref, stage.fields())
		}
		stamp, err = r.authorizationStamp(doc.UpdateTime, doc.ReadTime)
		if err == nil {
			err = tx.Update(doc.Ref, []firestore.Update{{Path: "state", Value: "granted"}, {Path: "stamp", Value: stamp}})
		}
		return err
	})
	if err != nil {
		return time.Time{}, err
	}
	return stamp, nil
}

func (r pilotReceipt) authorizationStamp(commit, read time.Time) (time.Time, error) {
	if commit.Before(r.snapshot) || commit.After(read) || !r.fits(commit) {
		return time.Time{}, ErrHostingLate
	}
	return commit, nil
}

// ResolveMember records only a definitive outcome established by the room
// authority. A failure to reach the room never qualifies. The original owner
// may recover a grant after the plan ends or the pointer advances.
// From is the phase observed before the room decision. A conflict means that
// decision is stale: never retry with a newer phase without a new decision.
func (p *HostedPilot) ResolveMember(ctx context.Context, g CodeGame, from string, started bool) error {
	to := "not-delivered"
	if started {
		to = "delivered"
	}
	if !p.ready() || !pilotGame(g) || !memberSKU(g.SKU) || !gameStep(from, to) {
		return ErrHostingDenied
	}
	return p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := p.owner(ctx, tx, g.UID, g.Space); err != nil {
			return err
		}
		doc, r, err := p.receipt(tx, g.UID, g.Space, g.GameID)
		if err != nil {
			return err
		}
		if !doc.Exists() {
			return ErrHostingMissing
		}
		if r.game != g || (r.state != from && r.state != to) {
			return ErrHostingConflict
		}
		if r.state == to {
			return nil
		}
		return tx.Update(doc.Ref, []firestore.Update{{Path: "state", Value: to}})
	})
}
