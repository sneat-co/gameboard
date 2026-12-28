// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

var (
	ErrHostingDenied   = errors.New("invalid TEST hosting authority or terms")
	ErrHostingConflict = errors.New("conflicting TEST hosting reservation")
	ErrHostingLate     = errors.New("insufficient TEST hosting time")
	ErrHostingMissing  = errors.New("no TEST hosting reservation")

	hexDigest   = regexp.MustCompile("^[0-9a-f]{64}$")
	hostingName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")
	invoiceID   = regexp.MustCompile("^[A-Z2-7]{32}$")
)

// TestHosting is an unmounted, server-only integration. Bind it to one TEST
// deployment and bot. VerifyOwner must prove current ownership of exactly one
// Personal Space on tx. ValidateSelection checks a new selection against
// the trusted Hextlers catalogue, consent and verified frozen host and room
// inputs. It must be side-effect free. AdmitInvoice reads and stages the
// Paymentus admission on that same tx, without provider calls or other effects.
// For each transaction the caller must bind AdmitInvoice to the same trusted
// snapshot time it passes to Reserve. Paymentus may independently enforce a
// more conservative clock.
// Never let the client supply these capabilities or deployment settings.
type TestHosting struct {
	Environment, Scope, BotCode, BotID string
	VerifyOwner                        func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID) error
	ValidateSelection                  func(HostingOrder) error
	AdmitInvoice                       func(context.Context, dal.ReadwriteTransaction, HostingOrder) (string, error)
}

// HostingOrder comes from the authenticated host, never from a client DTO.
// The host verifies a registered Sneat account, its Telegram link and the
// current room's seat-one proof. GameID doubles as the immutable order ref.
// Only scoped digests cross the room boundary. Times are Unix milliseconds.
type HostingOrder struct {
	SpaceID         string `firestore:"spaceID"`
	AppUserID       string `firestore:"appUserID"`
	Registered      bool   `firestore:"registered"`
	MessengerUserID string `firestore:"messengerUserID"`
	BotCode         string `firestore:"botCode"`
	BotID           string `firestore:"botID"`
	Scope           string `firestore:"scope"`
	GameID          string `firestore:"gameID"`
	HostBinding     string `firestore:"hostBinding"`
	RosterHash      string `firestore:"rosterHash"`
	RosterRevision  int64  `firestore:"rosterRevision"`
	Expires         int64  `firestore:"expires"`
	Humans          int    `firestore:"humans"`
	SKU             string `firestore:"sku"`
	Consent         string `firestore:"consent"`
	Currency        string `firestore:"currency"`
	AmountMinor     int64  `firestore:"amountMinor"`
}

// Keep private server inputs out of API responses. The DALgo storage type
// below is deliberately separate from this boundary.
func (HostingOrder) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }

func (*HostingOrder) UnmarshalJSON([]byte) error { return ErrHostingDenied }

// Format keeps private server inputs out of logs for every fmt verb.
func (HostingOrder) Format(s fmt.State, _ rune) { _, _ = fmt.Fprint(s, "{private}") }

// HostedGame is private recovery evidence. A reservation confers no right to
// issue an invoice, charge a payer or start play. InvoiceID is an opaque key.
type HostedGame struct {
	Order      HostingOrder `json:"-"`
	AcceptedAt int64        `json:"-"`
	InvoiceID  string       `json:"-"`
	Decision   string       `json:"-"`
}

// Format keeps private recovery evidence out of logs for every fmt verb.
func (HostedGame) Format(s fmt.State, _ rune) { _, _ = fmt.Fprint(s, "{private}") }

type storedOrder HostingOrder

type storedGame struct {
	Order      storedOrder `firestore:"order"`
	AcceptedAt int64       `firestore:"acceptedAt"`
	InvoiceID  string      `firestore:"invoiceID"`
	Decision   string      `firestore:"decision"`
}

func (g storedGame) result() HostedGame {
	return HostedGame{Order: HostingOrder(g.Order), AcceptedAt: g.AcceptedAt, InvoiceID: g.InvoiceID, Decision: g.Decision}
}

func validTelegramID(s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == s
}

// Only shape and deployment identity are invariant across repricing.
func (h TestHosting) accepts(o HostingOrder) bool {
	return o.Registered && o.Scope == h.Scope && o.BotCode == h.BotCode && o.BotID == h.BotID &&
		validTelegramID(o.MessengerUserID) && hexDigest.MatchString(o.HostBinding) &&
		hexDigest.MatchString(o.RosterHash) && o.RosterRevision > 0 &&
		o.Humans >= 2 && o.Humans <= 4 && hostingName.MatchString(o.SKU) &&
		o.Currency == "XTR" && o.AmountMinor > 0 && hostingName.MatchString(o.Consent)
}

func hostingKeys(space coretypes.SpaceID, gameID string) (*record.Key, *record.Key) {
	parent := coretypes.NewSpaceModuleKey(space, moduleID)
	return record.NewKeyWithParentAndID(parent, "gameboardHostingProducts", "hextlers-test"),
		record.NewKeyWithParentAndID(parent, "gameboardHostedGames", gameID)
}

func hostingWindow(accepted, expires int64) bool {
	return accepted > 0 && expires > accepted && expires-accepted > (3*time.Minute).Milliseconds()
}

// Lookup verifies the actor and both halves of a reservation, even after
// expiry. Never use a missing or inconsistent half as permission to overwrite.
// The server supplies the original verified buyer and Space, not a room bearer.
//
// specscore:implements feature/hextlers-test-reservations#req:recovery
func (h TestHosting) Lookup(ctx context.Context, tx dal.ReadTransaction, uid, spaceID, gameID string) (HostedGame, error) {
	game, _, err := h.read(ctx, tx, uid, spaceID, gameID)
	if err == nil && game == (HostedGame{}) {
		return HostedGame{}, ErrHostingMissing
	}
	return game, err
}

// Only an empty successful read permits creation. An error from the authority
// or storage never does, even if it is itself a not-found error.
func (h TestHosting) read(ctx context.Context, tx dal.ReadTransaction, uid, spaceID, gameID string) (HostedGame, hostingProduct, error) {
	space := coretypes.SpaceID(spaceID)
	if tx == nil || h.Environment != "test" || h.VerifyOwner == nil ||
		!hostingName.MatchString(h.Scope) || !hostingName.MatchString(h.BotCode) || !validTelegramID(h.BotID) ||
		!hostingName.MatchString(uid) || !hostingName.MatchString(spaceID) ||
		coretypes.ValidateSpaceID(space) != nil || !hexDigest.MatchString(gameID) {
		return HostedGame{}, hostingProduct{}, ErrHostingDenied
	}
	if err := h.VerifyOwner(ctx, tx, uid, space); err != nil {
		return HostedGame{}, hostingProduct{}, err
	}
	productKey, gameKey := hostingKeys(space, gameID)
	product, err := readHostingProduct(ctx, tx, productKey, uid, spaceID)
	if err != nil {
		return HostedGame{}, hostingProduct{}, err
	}
	if len(product.paid) > 1 {
		return HostedGame{}, hostingProduct{}, ErrHostingConflict
	}
	var game storedGame
	gErr := tx.Get(ctx, record.NewRecordWithData(gameKey, &game))
	if gErr != nil && !record.IsNotFound(gErr) {
		return HostedGame{}, hostingProduct{}, gErr
	}
	if len(product.paid) == 0 && gErr != nil {
		return HostedGame{}, product, nil
	}
	o := HostingOrder(game.Order)
	if gErr != nil || product.paid["gameID"] != gameID || o.GameID != gameID ||
		o.AppUserID != uid || o.SpaceID != spaceID || !h.accepts(o) || game.Decision != "reserved" ||
		!invoiceID.MatchString(game.InvoiceID) || !hostingWindow(game.AcceptedAt, o.Expires) {
		return HostedGame{}, hostingProduct{}, ErrHostingConflict
	}
	return game.result(), product, nil
}

// Reserve runs inside the caller's transaction. Pass its trusted snapshot
// time. Abort on any error and discard all results until commit succeeds.
// A retry after an unknown outcome reads the exact decision before attempting
// anything new. The admission window here does not enforce commit time. Keep
// issuance and payment disabled until the host proves that separate fence.
//
// specscore:implements feature/hextlers-test-reservations#req:reserve
func (h TestHosting) Reserve(ctx context.Context, tx dal.ReadwriteTransaction, order HostingOrder, now time.Time) (HostedGame, error) {
	if h.ValidateSelection == nil || h.AdmitInvoice == nil || !h.accepts(order) {
		return HostedGame{}, ErrHostingDenied
	}
	game, product, err := h.read(ctx, tx, order.AppUserID, order.SpaceID, order.GameID)
	if err != nil {
		return HostedGame{}, err
	}
	if game != (HostedGame{}) {
		if game.Order != order {
			return HostedGame{}, ErrHostingConflict
		}
		return game, nil
	}
	// Checkout rechecks the persisted millisecond. Its start must already
	// be uncovered before staging an invoice admission.
	accepted := now.UnixMilli()
	if product.blocksCheckout(time.UnixMilli(accepted)) {
		return HostedGame{}, ErrHostingConflict
	}
	if !hostingWindow(accepted, order.Expires) {
		return HostedGame{}, ErrHostingLate
	}
	if err := h.ValidateSelection(order); err != nil {
		return HostedGame{}, err
	}
	id, err := h.AdmitInvoice(ctx, tx, order)
	if err != nil {
		return HostedGame{}, err
	}
	if !invoiceID.MatchString(id) {
		return HostedGame{}, ErrHostingDenied
	}
	productKey, gameKey := hostingKeys(coretypes.SpaceID(order.SpaceID), order.GameID)
	stored := storedGame{Order: storedOrder(order), AcceptedAt: accepted, InvoiceID: id, Decision: "reserved"}
	fields := product.member.fields()
	fields["gameID"] = order.GameID
	if err = tx.Set(ctx, record.NewRecordWithData(productKey, fields)); err != nil {
		return HostedGame{}, err
	}
	if err = tx.Set(ctx, record.NewRecordWithData(gameKey, &stored)); err != nil {
		return HostedGame{}, err
	}
	return stored.result(), nil
}
