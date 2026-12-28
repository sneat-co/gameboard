//go:build hostingtest && hostedpilot

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"regexp"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/firestore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// PilotState is private recovery evidence for one TEST product and Personal
// Space. Accepted is Unix seconds. Lobby is bounded, host-owned recovery data.
// Neither this pointer nor a game receipt is a proof of payment.
type PilotState struct {
	Revision                int64  `firestore:"revision"`
	Pending                 string `firestore:"pending"`
	SKU                     string `firestore:"sku"`
	Accepted                int64  `firestore:"accepted"`
	Consent                 string `firestore:"consent"`
	Code                    string `firestore:"code"`
	Member                  string `firestore:"member"`
	MemberSKU               string `firestore:"memberSKU"`
	CreateKey               string `firestore:"createKey"`
	GameID                  string `firestore:"gameID"`
	LobbyCode               string `firestore:"lobbyCode"`
	Lobby                   string `firestore:"lobby"`
	finished, ended, closed string
}

func (PilotState) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }
func (*PilotState) UnmarshalJSON([]byte) error  { return ErrHostingDenied }
func (PilotState) Format(s fmt.State, _ rune)   { _, _ = fmt.Fprint(s, "{private}") }

// FinishCheckout is for a trusted host only, after confirmed settlement or
// provider expiry. A browser exit, request timeout or missing reply cannot
// establish either outcome. One Update cannot replace an outstanding order.
func (s *PilotState) FinishCheckout(order string) error {
	if s == nil || order == "" || s.Pending != order {
		return ErrHostingConflict
	}
	s.finished = order
	s.Pending, s.SKU, s.Accepted, s.Consent, s.Code = "", "", 0, "", ""
	return nil
}

// EndMember requires confirmed loss of coverage, not just renewal cancellation.
func (s *PilotState) EndMember(invoice string) error {
	if s == nil || invoice == "" || s.Member != invoice {
		return ErrHostingConflict
	}
	s.ended = invoice
	s.Member, s.MemberSKU = "", ""
	return nil
}

// CloseLobby requires a definitive room outcome. An unconfirmed receipt
// prevents release even when a caller attempts to close the lobby.
func (s *PilotState) CloseLobby(key string) error {
	if s == nil || key == "" || s.CreateKey != key {
		return ErrHostingConflict
	}
	s.closed = key
	s.CreateKey, s.GameID, s.LobbyCode, s.Lobby = "", "", "", ""
	return nil
}

var pilotKey = regexp.MustCompile(`^[1-9][0-9]{12}:[0-9a-f]{64}$`)

func memberSKU(s string) bool { return s == "hextlers-monthly" || s == "hextlers-yearly" }

func (s PilotState) valid() bool {
	if s.Revision < 0 {
		return false
	}
	if s.Pending == "" {
		if s.SKU != "" || s.Consent != "" || s.Accepted != 0 || s.Code != "" {
			return false
		}
	} else if !hostingName.MatchString(s.Pending) || !hostingName.MatchString(s.Consent) ||
		!codeGameID.MatchString(s.Code) || s.Accepted <= 0 || s.Accepted > 253402300799 ||
		(!memberSKU(s.SKU) && s.SKU != "hextlers-game-2" && s.SKU != "hextlers-game-3" && s.SKU != "hextlers-game-4") {
		return false
	}
	if s.Member == "" {
		if s.MemberSKU != "" {
			return false
		}
	} else if !memberSKU(s.MemberSKU) || !codeGameID.MatchString(s.Member) || memberSKU(s.SKU) || s.Code == s.Member {
		return false
	}
	if s.CreateKey == "" {
		return s.Lobby == "" && s.GameID == "" && s.LobbyCode == ""
	}
	return pilotKey.MatchString(s.CreateKey) && s.Lobby != "" && len(s.Lobby) <= 16*1024 && utf8.ValidString(s.Lobby) &&
		(s.LobbyCode == "" || codeGameID.MatchString(s.LobbyCode)) && (s.GameID == "" || hexDigest.MatchString(s.GameID))
}

func (s *PilotState) advance(old PilotState) error {
	if s.Revision != old.Revision || !s.valid() {
		return ErrHostingDenied
	}
	if s.Pending != old.Pending && old.Pending != "" {
		if s.finished != old.Pending || s.Pending != "" {
			return ErrHostingConflict
		}
	} else if old.Pending != "" && (s.SKU != old.SKU || s.Consent != old.Consent || s.Accepted != old.Accepted || s.Code != old.Code) {
		return ErrHostingConflict
	}
	if s.Member != old.Member || s.MemberSKU != old.MemberSKU {
		if old.Member != "" {
			if s.ended != old.Member || s.Member != "" {
				return ErrHostingConflict
			}
		} else if s.finished == "" || s.finished != old.Pending || s.Member != old.Code || s.MemberSKU != old.SKU {
			return ErrHostingConflict
		}
	}
	if old.CreateKey != "" {
		if s.CreateKey == "" {
			if s.closed != old.CreateKey {
				return ErrHostingConflict
			}
		} else if s.CreateKey != old.CreateKey || old.LobbyCode != s.LobbyCode || (old.GameID != "" && s.GameID != old.GameID) {
			return ErrHostingConflict
		}
	}
	s.finished, s.ended, s.closed = "", "", ""
	return nil
}

type pilotOwner = func(context.Context, *firestore.Transaction, string, string) error
type pilotProof = func(context.Context, *firestore.Transaction, CodeGame, time.Time, time.Time) error

// HostedPilot is exclusively for the server-side, opt-in Hextlers TEST pilot.
// The host supplies the same trusted default-database client to Paymentus.
// Verify must read and prove the current registered owner on the supplied
// transaction. Neither the callbacks nor any transaction worker may perform
// external side effects. Keep the emulator harness separate.
type HostedPilot struct {
	db     *firestore.Client
	verify pilotOwner
	proof  pilotProof
	bound  func(*firestore.Client) bool
}

func hostedDB(db *firestore.Client) bool {
	return db != nil && !db.UsesEmulator && os.Getenv("FIRESTORE_EMULATOR_HOST") == "" &&
		os.Getenv("FIREBASE_AUTH_EMULATOR_HOST") == "" &&
		db.Doc("spaces/probe").Path == "projects/sneat-eur3-1/databases/(default)/documents/spaces/probe"
}

// NewHostedPilot requires the shared event routing scope and a trusted
// real Firestore client. The product and receipt namespace are always TEST.
func NewHostedPilot(db *firestore.Client, scope string, verify pilotOwner) (*HostedPilot, error) {
	return bindPilot(db, scope, verify, hostedDB)
}

func bindPilot(db *firestore.Client, scope string, verify pilotOwner, bound func(*firestore.Client) bool) (*HostedPilot, error) {
	p := &HostedPilot{db: db, verify: verify, bound: bound}
	if scope != "prod" || !p.ready() {
		return nil, ErrHostingDenied
	}
	return p, nil
}

// WithMemberProof returns an independent binding. Proof must re-read the
// exact membership, owner, paid interval and reversal fence on tx.
func (p *HostedPilot) WithMemberProof(proof pilotProof) *HostedPilot {
	if p == nil {
		return nil
	}
	copy := *p
	copy.proof = proof
	return &copy
}

func (p *HostedPilot) ready() bool {
	return p != nil && p.db != nil && p.verify != nil && p.bound != nil && p.bound(p.db)
}

func (p *HostedPilot) owner(ctx context.Context, tx *firestore.Transaction, uid, space string) error {
	if !p.ready() || tx == nil || !hostingName.MatchString(uid) || !hostingName.MatchString(space) ||
		coretypes.ValidateSpaceID(coretypes.SpaceID(space)) != nil {
		return ErrHostingDenied
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.verify(ctx, tx, uid, space)
}

func (s PilotState) fields(uid, space string) map[string]any {
	return map[string]any{
		"kind": "hextlers-hosted-test", "scope": "prod", "appUserID": uid, "spaceID": space,
		"revision": s.Revision, "pending": s.Pending, "sku": s.SKU, "accepted": s.Accepted, "consent": s.Consent,
		"code": s.Code, "member": s.Member, "memberSKU": s.MemberSKU, "gameID": s.GameID,
		"createKey": s.CreateKey, "lobbyCode": s.LobbyCode, "lobby": s.Lobby,
	}
}

func (p *HostedPilot) pointer(ctx context.Context, tx *firestore.Transaction, uid, space string) (PilotState, *firestore.DocumentRef, error) {
	if err := p.owner(ctx, tx, uid, space); err != nil {
		return PilotState{}, nil, err
	}
	pointer, _ := hostingKeys(coretypes.SpaceID(space), "unused")
	ref := p.db.Doc(pointer.String())
	docs, err := tx.GetAll([]*firestore.DocumentRef{ref})
	if err != nil {
		return PilotState{}, nil, err
	}
	var s PilotState
	if doc := docs[0]; doc.Exists() {
		if doc.DataTo(&s) != nil || s.Revision <= 0 || !s.valid() || !maps.Equal(s.fields(uid, space), doc.Data()) {
			return PilotState{}, nil, ErrHostingConflict
		}
	}
	return s, ref, nil
}

// Read reads only a verified owner's pointer. Missing means revision zero.
func (p *HostedPilot) Read(ctx context.Context, uid, space string) (PilotState, error) {
	if !p.ready() {
		return PilotState{}, ErrHostingDenied
	}
	var out PilotState
	err := p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		var err error
		out, _, err = p.pointer(ctx, tx, uid, space)
		return err
	}, firestore.ReadOnly)
	if err != nil {
		return PilotState{}, err
	}
	return out, nil
}

// Update fences each attempt by its last observed revision. Change may run
// repeatedly. Use the result only on success. On uncertainty Read the same
// pointer instead of assuming the previous attempt failed.
//
// specscore:implements feature/hextlers-test-reservations#req:hosted-pilot
func (p *HostedPilot) Update(ctx context.Context, uid, space string, expected int64, change func(*PilotState) error) (PilotState, error) {
	if !p.ready() || change == nil || expected < 0 {
		return PilotState{}, ErrHostingDenied
	}
	var out PilotState
	err := p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		old, ref, err := p.pointer(ctx, tx, uid, space)
		if err != nil {
			return err
		}
		if old.Revision != expected {
			return ErrHostingConflict
		}
		next := old
		if err = change(&next); err != nil {
			return err
		}
		if err = next.advance(old); err != nil {
			return err
		}
		if next == old {
			out = old
			return nil
		}
		if old.Revision == math.MaxInt64 {
			return ErrHostingConflict
		}
		if old.GameID != "" && next.CreateKey == "" {
			_, receipt, e := p.receipt(tx, uid, space, old.GameID)
			if e != nil {
				return e
			}
			if receipt.state != "" && !receipt.terminal() {
				return ErrHostingConflict
			}
		}
		next.Revision++
		out = next
		return tx.Set(ref, next.fields(uid, space))
	})
	if err != nil {
		return PilotState{}, err
	}
	return out, nil
}
