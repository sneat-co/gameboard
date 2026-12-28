// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

type hostingPointer struct {
	GameID string `firestore:"gameID" json:"gameID"`
}

const testInvoiceID = "ABCDEFGH234567XYABCDEFGH234567XY"

var testSnapshot = time.UnixMilli(1800000000000)

func testOrder() HostingOrder {
	return HostingOrder{
		SpaceID: "personal", AppUserID: "verified", Registered: true, MessengerUserID: "25001",
		Scope: "staging", BotCode: "trial", BotID: "70001", GameID: strings.Repeat("a", 64),
		HostBinding: strings.Repeat("b", 64), RosterHash: strings.Repeat("c", 64), RosterRevision: 7,
		Expires: testSnapshot.Add(10 * time.Minute).UnixMilli(), Humans: 3, SKU: "hextlers-stars-game-3",
		Consent: "hextlers-stars-prepaid-1", Currency: "XTR", AmountMinor: 300,
	}
}

// A simulated admission, with separate invoice keys so concurrent games
// contend only on the approved Gameboard pointer.
func testAdmission(gameID string) (*record.Key, string) {
	id := strings.ToUpper(gameID[:1]) + testInvoiceID[1:]
	return record.NewKeyWithParentAndID(coretypes.NewSpaceModuleKey("personal", "paymentus"), "invoiceAdmissions", id), id
}

func testHosting() TestHosting {
	return TestHosting{
		Environment: "test", Scope: "staging", BotCode: "trial", BotID: "70001",
		VerifyOwner: func(_ context.Context, tx dal.ReadTransaction, uid string, space coretypes.SpaceID) error {
			if tx == nil || uid != "verified" || space != "personal" {
				return ErrNotAuthorized
			}
			return nil
		},
		ValidateSelection: func(o HostingOrder) error {
			if o.SKU != "hextlers-stars-game-"+strconv.Itoa(o.Humans) ||
				o.AmountMinor != 100*int64(o.Humans) || o.Consent != "hextlers-stars-prepaid-1" {
				return ErrHostingDenied
			}
			return nil
		},
		AdmitInvoice: func(ctx context.Context, tx dal.ReadwriteTransaction, order HostingOrder) (string, error) {
			// A stand-in read and write demonstrate atomicity and read-before-write.
			key, id := testAdmission(order.GameID)
			claim := record.NewRecordWithData(key, &hostingPointer{})
			if err := tx.Get(ctx, claim); err == nil {
				return "", errors.New("duplicate admission")
			} else if !record.IsNotFound(err) {
				return "", err
			}
			row := &hostingPointer{GameID: order.GameID}
			return id, tx.Set(ctx, record.NewRecordWithData(claim.Key(), row))
		},
	}
}

func reserveTest(ctx context.Context, db dal.DB, h TestHosting, order HostingOrder, now time.Time) (game HostedGame, err error) {
	err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var e error
		game, e = h.Reserve(ctx, tx, order, now)
		return e
	})
	return game, err
}

func lookupTest(ctx context.Context, db dal.DB, h TestHosting, o HostingOrder) (game HostedGame, err error) {
	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var e error
		game, e = h.Lookup(ctx, tx, o.AppUserID, o.SpaceID, o.GameID)
		return e
	})
	return game, err
}

// specscore:verifies feature/hextlers-test-reservations#ac:retry
func TestHostingRecovery(t *testing.T) {
	ctx, db := t.Context(), sneatcoretesting.NewMemoryDB()
	o, h := testOrder(), testHosting()
	if _, err := lookupTest(ctx, db, h, o); !errors.Is(err, ErrHostingMissing) {
		t.Fatalf("missing reservation: %v", err)
	}
	first, err := reserveTest(ctx, db, h, o, testSnapshot)
	want := HostedGame{Order: o, InvoiceID: testInvoiceID, Decision: "reserved", AcceptedAt: testSnapshot.UnixMilli()}
	if err != nil || first != want {
		t.Fatalf("reservation: %+v %v", first, err)
	}
	for _, v := range []any{first, first.Order} {
		if b, err := json.Marshal(v); err != nil || string(b) != "{}" {
			t.Fatal("private evidence became serializable")
		}
		for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
			if s := fmt.Sprintf(verb, v); s != "{private}" {
				t.Fatalf("private evidence became printable with %q", verb)
			}
		}
	}
	restart := testHosting()
	restart.AdmitInvoice = nil
	if got, err := lookupTest(ctx, db, restart, o); err != nil || got != want {
		t.Fatalf("recovered %+v %v", got, err)
	}
	for _, unwire := range []func(*TestHosting){
		func(h *TestHosting) { h.AdmitInvoice = nil },
		func(h *TestHosting) { h.ValidateSelection = nil },
	} {
		unwired := testHosting()
		unwired.VerifyOwner = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID) error {
			t.Error("unwired reservation reached the owner check")
			return nil
		}
		unwire(&unwired)
		if got, err := reserveTest(ctx, db, unwired, o, testSnapshot); !errors.Is(err, ErrHostingDenied) || got != (HostedGame{}) {
			t.Fatalf("unwired reservation: %v", err)
		}
	}
	restart.AdmitInvoice = func(context.Context, dal.ReadwriteTransaction, HostingOrder) (string, error) {
		t.Fatal("attempt to reissue")
		return "", ErrHostingConflict
	}
	for _, delay := range []time.Duration{time.Minute, time.Hour} {
		got, err := reserveTest(ctx, db, restart, o, testSnapshot.Add(delay))
		if err != nil || got != want {
			t.Fatalf("retry: %+v %v", got, err)
		}
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:authority
func TestHostingAuthority(t *testing.T) {
	ctx, db := t.Context(), sneatcoretesting.NewMemoryDB()
	var decoded HostingOrder
	if err := json.Unmarshal([]byte(`{"Registered":true}`), &decoded); !errors.Is(err, ErrHostingDenied) {
		t.Fatalf("decoded caller assertion: %v", err)
	}
	for name, change := range map[string]func(*TestHosting, *HostingOrder){
		"default":               func(h *TestHosting, _ *HostingOrder) { *h = TestHosting{} },
		"live":                  func(h *TestHosting, _ *HostingOrder) { h.Environment = "live" },
		"no owner":              func(h *TestHosting, _ *HostingOrder) { h.VerifyOwner = nil },
		"no admission":          func(h *TestHosting, _ *HostingOrder) { h.AdmitInvoice = nil },
		"no selection":          func(h *TestHosting, _ *HostingOrder) { h.ValidateSelection = nil },
		"anonymous":             func(_ *TestHosting, o *HostingOrder) { o.Registered = false },
		"identity":              func(_ *TestHosting, o *HostingOrder) { o.AppUserID = "stranger" },
		"empty UID":             func(_ *TestHosting, o *HostingOrder) { o.AppUserID = "" },
		"another space":         func(_ *TestHosting, o *HostingOrder) { o.SpaceID = "shared" },
		"unsafe space":          func(_ *TestHosting, o *HostingOrder) { o.SpaceID = "a/b" },
		"missing scope":         func(h *TestHosting, o *HostingOrder) { h.Scope, o.Scope = "", "" },
		"different deployment":  func(_ *TestHosting, o *HostingOrder) { o.Scope = "other" },
		"bot code":              func(_ *TestHosting, o *HostingOrder) { o.BotCode = "other" },
		"bot ID":                func(_ *TestHosting, o *HostingOrder) { o.BotID = "70002" },
		"Telegram user":         func(_ *TestHosting, o *HostingOrder) { o.MessengerUserID = "0" },
		"Telegram leading zero": func(_ *TestHosting, o *HostingOrder) { o.MessengerUserID = "0123" },
		"Telegram overflow":     func(_ *TestHosting, o *HostingOrder) { o.MessengerUserID = "9223372036854775808" },
		"raw bearer":            func(_ *TestHosting, o *HostingOrder) { o.HostBinding = "Bearer fake" },
		"roster":                func(_ *TestHosting, o *HostingOrder) { o.RosterHash = "not-a-hash" },
		"revision":              func(_ *TestHosting, o *HostingOrder) { o.RosterRevision = 0 },
		"game":                  func(_ *TestHosting, o *HostingOrder) { o.GameID = strings.ToUpper(o.GameID) },
		"solo":                  func(_ *TestHosting, o *HostingOrder) { o.Humans = 1 },
		"too many":              func(_ *TestHosting, o *HostingOrder) { o.Humans = 5 },
		"wrong SKU":             func(_ *TestHosting, o *HostingOrder) { o.SKU = "hextlers-stars-game-2" },
		"amount":                func(_ *TestHosting, o *HostingOrder) { o.AmountMinor++ },
		"currency":              func(_ *TestHosting, o *HostingOrder) { o.Currency = "EUR" },
		"terms":                 func(_ *TestHosting, o *HostingOrder) { o.Consent = "other" },
	} {
		t.Run(name, func(t *testing.T) {
			h, o := testHosting(), testOrder()
			change(&h, &o)
			if _, err := reserveTest(ctx, db, h, o, testSnapshot); !errors.Is(err, ErrHostingDenied) && !errors.Is(err, ErrNotAuthorized) {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
	if _, err := testHosting().Lookup(ctx, nil, "verified", "personal", testOrder().GameID); !errors.Is(err, ErrHostingDenied) {
		t.Fatal(err)
	}
	if _, err := lookupTest(ctx, db, testHosting(), testOrder()); !errors.Is(err, ErrHostingMissing) {
		t.Fatal("denied requests wrote evidence")
	}
}

func TestHostingWindow(t *testing.T) {
	ctx, db := t.Context(), sneatcoretesting.NewMemoryDB()
	o, h := testOrder(), testHosting()
	end := time.UnixMilli(o.Expires)
	cutoff := end.Add(-3 * time.Minute)
	for _, now := range []time.Time{time.Time{}, cutoff, cutoff.Add(time.Millisecond), end, end.Add(time.Hour)} {
		if _, err := reserveTest(ctx, db, h, o, now); !errors.Is(err, ErrHostingLate) {
			t.Fatalf("accepted at %v: %v", now, err)
		}
	}
	if _, err := reserveTest(ctx, db, h, o, cutoff.Add(-time.Millisecond)); err != nil {
		t.Fatal(err)
	}
}

func TestHostingUnchangedTerms(t *testing.T) {
	ctx, db := t.Context(), sneatcoretesting.NewMemoryDB()
	o, h := testOrder(), testHosting()
	first, err := reserveTest(ctx, db, h, o, testSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*HostingOrder){
		func(o *HostingOrder) { o.GameID = strings.Repeat("d", 64) },
		func(o *HostingOrder) { o.RosterHash = strings.Repeat("d", 64) },
		func(o *HostingOrder) { o.HostBinding = strings.Repeat("d", 64) },
		func(o *HostingOrder) { o.RosterRevision++ },
		func(o *HostingOrder) { o.Expires++ },
		func(o *HostingOrder) { o.MessengerUserID = "25002" },
		func(o *HostingOrder) { o.AmountMinor++ },
		func(o *HostingOrder) { o.Consent = "other" },
		func(o *HostingOrder) { o.SKU, o.Humans, o.AmountMinor = "hextlers-stars-game-4", 4, 400 },
	} {
		other := o
		change(&other)
		if _, err := reserveTest(ctx, db, h, other, testSnapshot); !errors.Is(err, ErrHostingConflict) {
			t.Fatalf("changed order: %v", err)
		}
	}
	otherBot, other := testHosting(), o
	otherBot.BotID, other.BotID = "80001", "80001"
	if _, err := reserveTest(ctx, db, otherBot, other, testSnapshot); !errors.Is(err, ErrHostingConflict) {
		t.Fatal("different bot resumed the order")
	}
	if got, err := lookupTest(ctx, db, h, o); err != nil || got != first {
		t.Fatal("conflict overwrote original")
	}
}

type hostingGetFault struct {
	dal.ReadwriteTransaction
	collection string
}

func (f hostingGetFault) Get(ctx context.Context, rec record.Record) error {
	if rec.Key().Collection() == f.collection {
		return context.Canceled
	}
	return f.ReadwriteTransaction.Get(ctx, rec)
}

// hostingSetFault stages every write on the real transaction, then reports
// failure for the selected call, so only a real rollback leaves no rows.
type hostingSetFault struct {
	dal.ReadwriteTransaction
	failAt, calls int
}

func (f *hostingSetFault) Set(ctx context.Context, rec record.Record) error {
	f.calls++
	if err := f.ReadwriteTransaction.Set(ctx, rec); err != nil {
		return err
	}
	if f.calls == f.failAt {
		return context.Canceled
	}
	return nil
}

func assertNoHostingRows(t *testing.T, db dal.DB, o HostingOrder) {
	t.Helper()
	p, g := hostingKeys(coretypes.SpaceID(o.SpaceID), o.GameID)
	admission, _ := testAdmission(o.GameID)
	for _, key := range []*record.Key{p, g, admission} {
		doc := map[string]any{}
		if err := db.Get(t.Context(), record.NewRecordWithData(key, &doc)); !record.IsNotFound(err) {
			t.Fatalf("uncommitted write at %s: %v", key, err)
		}
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:atomicity
func TestHostingTransactionFailures(t *testing.T) {
	ctx, db := t.Context(), sneatcoretesting.NewMemoryDB()
	o, h := testOrder(), testHosting()
	for _, name := range []string{"gameboardHostingProducts", "gameboardHostedGames"} {
		err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := h.Reserve(ctx, hostingGetFault{tx, name}, o, testSnapshot)
			return err
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatal("read failure lost", err)
		}
		assertNoHostingRows(t, db, o)
	}
	// The admission write comes first, then the pointer and the game.
	for i := 1; i <= 3; i++ {
		var fault *hostingSetFault
		err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			fault = &hostingSetFault{ReadwriteTransaction: tx, failAt: i}
			_, err := h.Reserve(ctx, fault, o, testSnapshot)
			return err
		})
		if !errors.Is(err, context.Canceled) || fault == nil || fault.calls != i {
			t.Fatalf("missed write fault %d: %v", i, err)
		}
		assertNoHostingRows(t, db, o)
	}
	revoked := h
	revoked.VerifyOwner = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID) error { return ErrHostingMissing }
	if _, err := reserveTest(ctx, db, revoked, o, testSnapshot); !errors.Is(err, ErrHostingMissing) {
		t.Fatal("authority failure became permission")
	}
	broken := h
	broken.AdmitInvoice = func(context.Context, dal.ReadwriteTransaction, HostingOrder) (string, error) {
		return "https://example.invalid/invoice", nil
	}
	if _, err := reserveTest(ctx, db, broken, o, testSnapshot); !errors.Is(err, ErrHostingDenied) {
		t.Fatal("saved provider link")
	}
	assertNoHostingRows(t, db, o)
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if _, err := h.Reserve(ctx, tx, o, testSnapshot); err != nil {
			return err
		}
		return context.Canceled
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	assertNoHostingRows(t, db, o)
}

func TestHostingRepricing(t *testing.T) {
	ctx, db := t.Context(), sneatcoretesting.NewMemoryDB()
	o, h := testOrder(), testHosting()
	initial, err := reserveTest(ctx, db, h, o, testSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	h.ValidateSelection = func(order HostingOrder) error {
		if order.AmountMinor != 450 || order.Consent != "new-terms" {
			return ErrHostingDenied
		}
		return nil
	}
	if got, err := lookupTest(ctx, db, h, o); err != nil || got != initial {
		t.Fatal("repricing broke lookup")
	}
	if got, err := reserveTest(ctx, db, h, o, testSnapshot.Add(time.Hour)); err != nil || got != initial {
		t.Fatal("repricing broke recovery")
	}
	fresh := sneatcoretesting.NewMemoryDB()
	o.GameID = strings.Repeat("d", 64)
	if _, err := reserveTest(ctx, fresh, h, o, testSnapshot); !errors.Is(err, ErrHostingDenied) {
		t.Fatal("accepted outdated terms for a new game")
	}
	assertNoHostingRows(t, fresh, o)
	o.AmountMinor, o.Consent = 450, "new-terms"
	if got, err := reserveTest(ctx, fresh, h, o, testSnapshot); err != nil || got.Order != o {
		t.Fatal("rejected current terms")
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:competing
func TestHostingContendingReservations(t *testing.T) {
	for _, same := range []bool{false, true} {
		db := sneatcoretesting.NewMemoryDB()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		ready := make(chan struct{}, 2)
		release := make(chan struct{})
		type outcome struct {
			order HostingOrder
			game  HostedGame
			err   error
		}
		out := make(chan outcome, 2)
		a, b := testOrder(), testOrder()
		if !same {
			b.GameID = strings.Repeat("d", 64)
		}
		h := testHosting()
		admit := h.AdmitInvoice
		h.AdmitInvoice = func(ctx context.Context, tx dal.ReadwriteTransaction, o HostingOrder) (string, error) {
			// Finish the stand-in invoice read in each transaction before
			// releasing either. The final writes must contend at commit.
			id, err := admit(ctx, tx, o)
			if err != nil {
				return "", err
			}
			ready <- struct{}{}
			select {
			case <-release:
				return id, nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		for _, o := range []HostingOrder{a, b} {
			go func() {
				game, err := reserveTest(ctx, db, h, o, testSnapshot)
				out <- outcome{order: o, game: game, err: err}
			}()
		}
		for range 2 {
			select {
			case <-ready:
			case <-ctx.Done():
				cancel()
				t.Fatal("transactions did not overlap")
			}
		}
		close(release)
		r1, r2 := <-out, <-out
		cancel()
		if r1.err != nil {
			r1, r2 = r2, r1
		}
		if r1.err != nil || (same && r2.err != nil) || (!same && !errors.Is(r2.err, ErrHostingConflict)) {
			t.Fatalf("same order %t: %v / %v", same, r1.err, r2.err)
		}
		for _, r := range []outcome{r1, r2} {
			got, err := lookupTest(t.Context(), db, h, r.order)
			admission, id := testAdmission(r.order.GameID)
			row := &hostingPointer{}
			e := db.Get(t.Context(), record.NewRecordWithData(admission, row))
			if r.err != nil {
				_, gameKey := hostingKeys(coretypes.SpaceID(r.order.SpaceID), r.order.GameID)
				gameErr := db.Get(t.Context(), record.NewRecordWithData(gameKey, &storedGame{}))
				if !errors.Is(err, ErrHostingConflict) || !record.IsNotFound(e) || !record.IsNotFound(gameErr) {
					t.Fatalf("losing order left evidence: %v / %v / %v", err, e, gameErr)
				}
				continue
			}
			want := HostedGame{Order: r.order, AcceptedAt: testSnapshot.UnixMilli(), InvoiceID: id, Decision: "reserved"}
			if err != nil || e != nil || row.GameID != r.order.GameID || got != want || r.game != want {
				t.Fatalf("inconsistent game and admission: %v / %v", err, e)
			}
		}
	}
}

func TestHostingPartialRecords(t *testing.T) {
	ctx, h, o := t.Context(), testHosting(), testOrder()
	p, g := hostingKeys(coretypes.SpaceID(o.SpaceID), o.GameID)
	for _, rec := range []record.Record{
		record.NewRecordWithData(p, &hostingPointer{GameID: o.GameID}),
		record.NewRecordWithData(g, &storedGame{Order: storedOrder(o), InvoiceID: testInvoiceID, Decision: "reserved", AcceptedAt: testSnapshot.UnixMilli()}),
	} {
		db := sneatcoretesting.NewMemoryDB()
		if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, rec)
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := reserveTest(ctx, db, h, o, testSnapshot); !errors.Is(err, ErrHostingConflict) {
			t.Fatal("inconsistent reservation was replaced")
		}
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:privacy
func TestHostingPrivatePaths(t *testing.T) {
	p, g := hostingKeys("personal", testOrder().GameID)
	prefix := "spaces/personal/ext/gameboard/"
	if p.String() != prefix+"gameboardHostingProducts/hextlers-test" || g.String() != prefix+"gameboardHostedGames/"+testOrder().GameID {
		t.Fatalf("unexpected paths: %s %s", p, g)
	}
	data, err := os.ReadFile("../../firebase/policy.json")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	want := map[string]any{
		"extension":             "gameboard",
		"serverOnlyCollections": map[string]any{"space": []any{g.Collection(), p.Collection()}},
		"indexes":               []any{},
	}
	if err = json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("private collections: %v %v", got, err)
	}
}
