//go:build hostingtest && hostedpilot

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"maps"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// The two uses share the per-game key. Even two different entitlements
// racing for one room can only commit one exact binding.
type pilotReceipt struct {
	game  CodeGame
	state string
	// Only membership stages need their own commit-time evidence.
	revision                     int64
	from, until, snapshot, stamp time.Time
}

func (r pilotReceipt) terminal() bool {
	return r.state == "delivered" || r.state == "not-delivered"
}

// Firestore round trips UTC timestamps to microsecond precision. Compare all
// fields, since Equal would silently accept monotonic or local-UTC inputs.
func (r pilotReceipt) canonicalPeriod() bool {
	canonical := r
	canonical.from = r.from.UTC().Truncate(time.Microsecond)
	canonical.until = r.until.UTC().Truncate(time.Microsecond)
	return r == canonical && r.from.After(time.Unix(0, 0)) && r.from.Before(r.until) && r.until.Year() <= 9999
}

func pilotGame(g CodeGame) bool {
	if !hexDigest.MatchString(g.GameID) || g.Scope != "prod" {
		return false
	}
	if memberSKU(g.SKU) {
		canonical := g
		canonical.Before = g.Before.UTC().Truncate(time.Microsecond)
		return codeGameID.MatchString(g.Code) && g.Humans >= 2 && g.Humans <= 4 &&
			hexDigest.MatchString(g.Binding) && g == canonical &&
			g.Before.Year() <= 9999 && g.Before.After(time.Unix(0, 0))
	}
	return g.valid() && g.SKU == "hextlers-game-"+strconv.Itoa(g.Humans)
}

func (r pilotReceipt) fits(t time.Time) bool {
	return !t.Before(r.from) && t.Before(r.until) && t.Before(r.game.Before)
}

func (r pilotReceipt) valid() bool {
	if !pilotGame(r.game) || !knownGameState(r.state) {
		return false
	}
	if !memberSKU(r.game.SKU) {
		return true
	}
	if r.state == "held" || r.revision <= 0 || !r.canonicalPeriod() || !r.fits(r.snapshot) {
		return false
	}
	if r.stamp.IsZero() {
		return r.state == "staged" || r.state == "not-delivered"
	}
	return r.state != "staged" && !r.stamp.Before(r.snapshot) && r.fits(r.stamp)
}

func (r pilotReceipt) fields() map[string]any {
	m := r.game.fields(r.state)
	m["kind"] = "hextlers-hosted-code-test"
	if memberSKU(r.game.SKU) {
		m["kind"] = "hextlers-hosted-member-test"
		m["revision"], m["paidFrom"], m["paidUntil"] = r.revision, r.from, r.until
		m["snapshot"], m["stamp"] = r.snapshot, r.stamp
	}
	return m
}

// The caller has proved UID and Space ownership in tx.
func (p *HostedPilot) receipt(tx *firestore.Transaction, uid, space, gameID string) (*firestore.DocumentSnapshot, pilotReceipt, error) {
	if !hexDigest.MatchString(gameID) {
		return nil, pilotReceipt{}, ErrHostingDenied
	}
	_, key := hostingKeys(coretypes.SpaceID(space), gameID)
	docs, err := tx.GetAll([]*firestore.DocumentRef{p.db.Doc(key.String())})
	if err != nil {
		return nil, pilotReceipt{}, err
	}
	doc := docs[0]
	if !doc.Exists() {
		return doc, pilotReceipt{}, nil
	}
	raw := doc.Data()
	g := CodeGame{UID: uid, Space: space, Scope: "prod", GameID: gameID}
	g.Binding, _ = raw["binding"].(string)
	g.Code, _ = raw["code"].(string)
	g.SKU, _ = raw["sku"].(string)
	g.Before, _ = raw["before"].(time.Time)
	n, _ := raw["humans"].(int64)
	g.Humans = int(n)
	r := pilotReceipt{game: g}
	r.state, _ = raw["state"].(string)
	r.revision, _ = raw["revision"].(int64)
	r.from, _ = raw["paidFrom"].(time.Time)
	r.until, _ = raw["paidUntil"].(time.Time)
	r.snapshot, _ = raw["snapshot"].(time.Time)
	r.stamp, _ = raw["stamp"].(time.Time)
	if !r.valid() || r.stamp.After(doc.UpdateTime) || r.snapshot.After(doc.UpdateTime) || !maps.Equal(r.fields(), raw) {
		return nil, pilotReceipt{}, ErrHostingConflict
	}
	return doc, r, nil
}

// ReadGame recovers a private receipt even after the pointer has advanced.
// The verified caller must not infer a room decision from a missing receipt.
func (p *HostedPilot) ReadGame(ctx context.Context, uid, space, gameID string) (CodeGame, string, error) {
	if !p.ready() {
		return CodeGame{}, "", ErrHostingDenied
	}
	var result pilotReceipt
	err := p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := p.owner(ctx, tx, uid, space); err != nil {
			return err
		}
		_, r, err := p.receipt(tx, uid, space, gameID)
		if err != nil {
			return err
		}
		if r.state == "" {
			return ErrHostingMissing
		}
		result = r
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return CodeGame{}, "", err
	}
	return result.game, result.state, nil
}

// Transition returns the service receipt hook for Paymentus. Only a trusted
// host may bind a verified frozen room. Invoke on db.RunTransaction before
// any writes and propagate errors to abort the caller's transaction. The
// native SDK doesn't expose tx's client, so the caller must use that db.
// The original emulator-only CodeGame.Transition remains a separate path.
//
// specscore:implements feature/hextlers-test-reservations#req:hosted-pilot
func (p *HostedPilot) Transition(g CodeGame) func(context.Context, *firestore.Client, *firestore.Transaction, string, string) error {
	return func(ctx context.Context, db *firestore.Client, tx *firestore.Transaction, from, to string) error {
		if !p.ready() || p.db != db || !gameStep(from, to) || !pilotGame(g) || memberSKU(g.SKU) {
			return ErrHostingDenied
		}
		s, product, _, err := p.pointer(ctx, tx, g.UID, g.Space)
		if err != nil {
			return err
		}
		doc, r, err := p.receipt(tx, g.UID, g.Space, g.GameID)
		if err != nil {
			return err
		}
		if !doc.Exists() && from != "" {
			return ErrHostingMissing
		}
		if from != r.state || (from != "" && g != r.game) {
			return ErrHostingConflict
		}
		if !r.terminal() && (s.GameID != g.GameID || s.LobbyCode != g.Code) {
			return ErrHostingConflict
		}
		if from == to {
			return nil
		}
		// Settlement may follow the cutoff. New authority may not.
		if !(pilotReceipt{state: to}).terminal() {
			if s.Member == g.Code || product.Pending() {
				return ErrHostingConflict
			}
			if !doc.ReadTime.Before(g.Before) {
				return ErrHostingLate
			}
		}
		if from == "" {
			return tx.Create(doc.Ref, pilotReceipt{game: g, state: to}.fields())
		}
		return tx.Update(doc.Ref, []firestore.Update{{Path: "state", Value: to}})
	}
}
