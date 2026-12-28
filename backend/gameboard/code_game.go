//go:build hostingtest

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// CodeGame binds one private TEST game to a purchase reference. The verified
// host supplies all fields, including a digest of the room and attempt. This
// is not a request DTO. Neither a code nor this receipt grants access.
type CodeGame struct {
	Space, UID, Scope, GameID, Binding, Code, SKU string
	Humans                                        int
	Before                                        time.Time
}

func (CodeGame) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }
func (*CodeGame) UnmarshalJSON([]byte) error  { return ErrHostingDenied }
func (CodeGame) Format(s fmt.State, _ rune)   { _, _ = fmt.Fprint(s, "{private}") }

var (
	codeGameID      = regexp.MustCompile("^HX-[0-9a-f]{32}$")
	codeGameProject = regexp.MustCompile(`^projects/demo-hx-[a-z0-9]{12}/databases/\(default\)/documents/`)
)

func (g CodeGame) valid() bool {
	// Compare whole structs: unlike time.Time.Equal, == also rejects a non-UTC
	// location or a monotonic reading, so only a canonical Before is accepted.
	canonical := g
	canonical.Before = g.Before.UTC().Truncate(time.Microsecond)
	n := strconv.Itoa(g.Humans)
	return hexDigest.MatchString(g.Binding) && codeGameID.MatchString(g.Code) &&
		g.Humans >= 2 && g.Humans <= 4 && (g.SKU == "hextlers-game-"+n || g.SKU == "hextlers-stars-game-"+n) &&
		g.Before.Year() <= 9999 && g.Before.After(time.Unix(0, 0)) &&
		g == canonical
}

func (g CodeGame) fields(state string) map[string]any {
	return map[string]any{
		"kind": "hextlers-code-test", "state": state,
		"spaceID": g.Space, "appUserID": g.UID, "scope": g.Scope, "gameID": g.GameID,
		"binding": g.Binding, "code": g.Code, "sku": g.SKU, "humans": int64(g.Humans), "before": g.Before,
	}
}

func knownGameState(s string) bool {
	switch s {
	case "held", "staged", "granted", "delivered", "not-delivered":
		return true
	}
	return false
}

func gameStep(from, to string) bool {
	if from == to {
		return knownGameState(from)
	}
	switch from {
	case "":
		return to == "held"
	case "held":
		return to == "staged" || to == "not-delivered"
	case "staged":
		return to == "granted" || to == "not-delivered"
	case "granted":
		return to == "delivered" || to == "not-delivered"
	}
	return false
}

func (g CodeGame) ref(ctx context.Context, db *firestore.Client) (*firestore.DocumentRef, error) {
	endpoint := os.Getenv("FIRESTORE_EMULATOR_HOST")
	addr, err := netip.ParseAddrPort(endpoint)
	space := coretypes.SpaceID(g.Space)
	if err != nil || addr.String() != endpoint || addr.Port() == 0 || addr.Addr() != netip.MustParseAddr("127.0.0.1") ||
		db == nil || !db.UsesEmulator || !hostingName.MatchString(g.Space) || coretypes.ValidateSpaceID(space) != nil ||
		!hostingName.MatchString(g.UID) || !hostingName.MatchString(g.Scope) || !hexDigest.MatchString(g.GameID) {
		return nil, ErrHostingDenied
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, key := hostingKeys(space, g.GameID)
	ref := db.Doc(key.String())
	if !codeGameProject.MatchString(ref.Path) {
		return nil, ErrHostingDenied
	}
	return ref, nil
}

func (g CodeGame) read(ctx context.Context, db *firestore.Client, tx *firestore.Transaction) (*firestore.DocumentSnapshot, error) {
	if tx == nil {
		return nil, ErrHostingDenied
	}
	ref, err := g.ref(ctx, db)
	if err != nil {
		return nil, err
	}
	docs, err := tx.GetAll([]*firestore.DocumentRef{ref})
	if err != nil {
		return nil, err
	}
	return docs[0], nil
}

// LookupCodeGame reads the verified owner's receipt. The trusted TEST caller
// must use db.RunTransaction and supply that client's transaction here. Use
// the result only after commit. A missing receipt is not evidence of closure.
//
// specscore:implements feature/hextlers-test-reservations#req:code-game
func LookupCodeGame(ctx context.Context, db *firestore.Client, tx *firestore.Transaction, space, uid, scope, gameID string) (CodeGame, string, error) {
	g := CodeGame{Space: space, UID: uid, Scope: scope, GameID: gameID}
	snap, err := g.read(ctx, db, tx)
	if err != nil {
		return CodeGame{}, "", err
	}
	if !snap.Exists() {
		return CodeGame{}, "", ErrHostingMissing
	}
	raw := snap.Data()
	state, _ := raw["state"].(string)
	g.Binding, _ = raw["binding"].(string)
	g.Code, _ = raw["code"].(string)
	g.SKU, _ = raw["sku"].(string)
	n, _ := raw["humans"].(int64)
	g.Humans = int(n)
	g.Before, _ = raw["before"].(time.Time)
	if !knownGameState(state) || !g.valid() || !maps.Equal(g.fields(state), raw) {
		return CodeGame{}, "", ErrHostingConflict
	}
	return g, state, nil
}

// ReadCodeGame opens a fresh emulator transaction for recovery. The caller
// has already verified the current actor, Personal Space and deployment.
// Never use this observation as a substitute for a transactional recheck.
//
// specscore:implements feature/hextlers-test-reservations#req:code-game
func ReadCodeGame(ctx context.Context, db *firestore.Client, space, uid, scope, gameID string) (CodeGame, string, error) {
	lookup := CodeGame{Space: space, UID: uid, Scope: scope, GameID: gameID}
	if _, err := lookup.ref(ctx, db); err != nil {
		return CodeGame{}, "", err
	}
	var got CodeGame
	var state string
	err := db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		var err error
		got, state, err = LookupCodeGame(ctx, db, tx, space, uid, scope, gameID)
		return err
	}, firestore.ReadOnly)
	if err != nil {
		return CodeGame{}, "", err
	}
	return got, state, nil
}

// Transition records one exact step in the same emulator transaction as
// the purchase. The caller verifies ownership, terms and the authoritative
// room decision before recording either terminal state. An error must abort
// the transaction. To replay a committed step, pass its state as both ends.
//
// The trusted TEST harness must validate the canonical 127.0.0.1 emulator
// endpoint immediately before constructing db, keep the environment unchanged
// during construction, and pass only a tx from db.RunTransaction. The checks
// here cover the current environment, emulator mode and project path. The SDK
// exposes neither db's dialed endpoint nor tx's client, so a client dialed
// elsewhere or a tx from another client is not detected.
//
// specscore:implements feature/hextlers-test-reservations#req:code-game
func (g CodeGame) Transition(ctx context.Context, db *firestore.Client, tx *firestore.Transaction, from, to string) error {
	if !gameStep(from, to) || !g.valid() {
		return ErrHostingDenied
	}
	snap, err := g.read(ctx, db, tx)
	if err != nil {
		return err
	}
	if !snap.Exists() {
		if from != "" {
			return ErrHostingMissing
		}
		return tx.Create(snap.Ref, g.fields(to))
	}
	if from == "" || !maps.Equal(g.fields(from), snap.Data()) {
		return ErrHostingConflict
	}
	if from == to {
		return nil
	}
	return tx.Update(snap.Ref, []firestore.Update{{Path: "state", Value: to}})
}
