//go:build firestoretest

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"crypto/rand"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// This is an observation of a passive TEST hold. Never use it to release
// an invoice, infer a purchase or decide whether a room can start.
func inObservationWindow(want, got HostedGame, updated, read time.Time) bool {
	return got == want && got.Decision == "reserved" && got.AcceptedAt > 0 &&
		// The ordered times and cutoff below imply a sufficient hosting window.
		!updated.Before(time.UnixMilli(got.AcceptedAt)) && !read.Before(updated) &&
		read.Before(time.UnixMilli(got.Order.Expires).Add(-3*time.Minute))
}

func TestHostingObservationBoundary(t *testing.T) {
	g := HostedGame{Order: testOrder(), AcceptedAt: testSnapshot.UnixMilli(), Decision: "reserved", InvoiceID: testInvoiceID}
	end := time.UnixMilli(g.Order.Expires).Add(-3 * time.Minute)
	last := end.Add(-time.Nanosecond)
	if !inObservationWindow(g, g, testSnapshot, last) {
		t.Fatal("timely observation denied")
	}
	updated := testSnapshot.Add(time.Millisecond)
	if !inObservationWindow(g, g, updated, updated) {
		t.Fatal("read at update time denied")
	}
	if inObservationWindow(g, g, updated, updated.Add(-time.Nanosecond)) {
		t.Fatal("read before update accepted")
	}
	for _, read := range []time.Time{end, end.Add(time.Nanosecond), {}, testSnapshot.Add(-time.Millisecond)} {
		if inObservationWindow(g, g, testSnapshot, read) {
			t.Fatal("invalid observation accepted", read)
		}
	}
	if inObservationWindow(g, g, time.Time{}, last) || inObservationWindow(g, g, testSnapshot.Add(-time.Microsecond), last) {
		t.Fatal("missing or contradictory update accepted")
	}
	for _, change := range []func(*HostedGame){
		func(v *HostedGame) { v.InvoiceID = "Z" + v.InvoiceID[1:] },
		func(v *HostedGame) { v.Order.AmountMinor++ },
		func(v *HostedGame) { v.Order.RosterRevision++ },
		func(v *HostedGame) { v.AcceptedAt-- },
		func(v *HostedGame) { v.Decision = "other" },
	} {
		got := g
		change(&got)
		if inObservationWindow(g, got, testSnapshot, last) {
			t.Fatal("different receipt accepted")
		}
	}
	// Matching but invalid receipts must fail without help from equality.
	for _, change := range []func(*HostedGame){
		func(v *HostedGame) { v.Decision = "other" },
		func(v *HostedGame) { v.AcceptedAt = 0 },
		func(v *HostedGame) { v.Order.Expires = v.AcceptedAt + (3 * time.Minute).Milliseconds() },
	} {
		bad := g
		change(&bad)
		if inObservationWindow(bad, bad, testSnapshot, testSnapshot) {
			t.Fatal("invalid matching receipt accepted")
		}
	}
}

type reservationLab struct {
	client *firestore.Client
	db     dal.DB
	host   TestHosting
}

func localEmulator(raw string) bool {
	address, err := netip.ParseAddrPort(raw)
	return err == nil && address.String() == raw && address.Port() != 0 && address.Addr() == netip.MustParseAddr("127.0.0.1")
}

func TestHostingFirestoreIsolation(t *testing.T) {
	if !localEmulator("127.0.0.1:8080") {
		t.Fatal("canonical loopback endpoint denied")
	}
	for _, endpoint := range []string{"", "localhost:8080", "127.0.0.1:0", "127.0.0.1:8080/", "127.0.0.1:08080", "0.0.0.0:8080", "[::1]:8080", "192.0.2.1:8080", "firestore.googleapis.com:443"} {
		if localEmulator(endpoint) {
			t.Fatal("non-canonical emulator endpoint accepted", endpoint)
		}
	}
}

func newReservationLab(t *testing.T) reservationLab {
	t.Helper()
	if !localEmulator(os.Getenv("FIRESTORE_EMULATOR_HOST")) {
		t.Fatal("firestoretest requires FIRESTORE_EMULATOR_HOST=127.0.0.1:<port>")
	}
	project := "demo-hx-" + strings.ToLower(rand.Text()[:12])
	client, err := firestore.NewClient(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	if !client.UsesEmulator {
		t.Fatal("refusing non-emulator client")
	}
	return reservationLab{client, dalgo2firestore.NewDatabase(project, client), testHosting()}
}

// A never-written game key provides a server-side clock independent of
// the transaction. No local timestamp decides whether a stall crossed cutoff.
func (l reservationLab) serverTime(ctx context.Context) (time.Time, error) {
	_, key := hostingKeys("personal", strings.Repeat("f", 64))
	docs, err := l.client.GetAll(ctx, []*firestore.DocumentRef{l.client.Doc(key.String())})
	if err != nil {
		return time.Time{}, err
	}
	if len(docs) != 1 || docs[0].Exists() || docs[0].ReadTime.IsZero() {
		return time.Time{}, errors.New("missing emulator time control")
	}
	return docs[0].ReadTime, nil
}

func (l reservationLab) waitUntil(ctx context.Context, cutoff time.Time) error {
	for {
		now, err := l.serverTime(ctx)
		if err != nil || !now.Before(cutoff) {
			return err
		}
		select {
		case <-time.After(cutoff.Sub(now)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Exercise the actual release gate, not a local approximation of it.
func (l reservationLab) observe(ctx context.Context, want HostedGame) (bool, error) {
	// The synthetic actor stays registered and linked. Unit tests cover drift.
	cutoff, err := l.host.CheckCheckout(ctx, l.db, want.Order.AppUserID, want.Order.SpaceID, want.Order.MessengerUserID, true, want,
		func(ctx context.Context, path string, into any) (time.Time, time.Time, error) {
			snap, e := l.client.Doc(path).Get(ctx)
			if e != nil {
				return time.Time{}, time.Time{}, e
			}
			return snap.UpdateTime, snap.ReadTime, snap.DataTo(into)
		})
	if err != nil && !cutoff.IsZero() {
		return false, errors.New("rejected checkout returned a deadline")
	}
	if errors.Is(err, ErrHostingLate) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !cutoff.Equal(time.UnixMilli(want.Order.Expires).Add(-3 * time.Minute)) {
		return false, errors.New("accepted checkout returned a wrong deadline")
	}
	return true, nil
}

func (l reservationLab) checkRecords(t *testing.T, ctx context.Context, order HostingOrder, present bool) [3]time.Time {
	t.Helper()
	pointer, receipt := hostingKeys("personal", order.GameID)
	admission, id := testAdmission(order.GameID)
	docs, err := l.client.GetAll(ctx, []*firestore.DocumentRef{
		l.client.Doc(pointer.String()), l.client.Doc(receipt.String()), l.client.Doc(admission.String()),
	})
	if err != nil || len(docs) != 3 {
		t.Fatal("read proof", err)
	}
	for _, doc := range docs {
		if doc.Exists() != present {
			t.Fatal("partial transaction")
		}
	}
	if !present {
		return [3]time.Time{}
	}
	for _, i := range []int{0, 2} {
		var p hostingPointer
		if docs[i].DataTo(&p) != nil || p.GameID != order.GameID {
			t.Fatal("wrong pointer or admission")
		}
	}
	var g storedGame
	if docs[1].DataTo(&g) != nil || g.InvoiceID != id || HostingOrder(g.Order) != order ||
		g.Decision != "reserved" || g.AcceptedAt <= 0 {
		t.Fatal("wrong game")
	}
	var updates [3]time.Time
	for i, doc := range docs {
		if doc.UpdateTime.IsZero() || doc.ReadTime.Before(doc.UpdateTime) {
			t.Fatal("invalid evidence timestamps")
		}
		updates[i] = doc.UpdateTime
	}
	if updates[0] != updates[1] || updates[1] != updates[2] {
		t.Fatal("records were not written by one commit")
	}
	return updates
}

// specscore:verifies feature/hextlers-test-reservations#ac:observation
func TestHostingFirestoreWindow(t *testing.T) {
	for _, stall := range []bool{false, true} {
		name := "timely"
		if stall {
			name = "stalled"
		}
		t.Run(name, func(t *testing.T) {
			l := newReservationLab(t)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			order := testOrder()
			before, err := l.serverTime(ctx)
			if err != nil {
				t.Fatal(err)
			}
			order.Expires = before.Add(10 * time.Minute).UnixMilli()
			abort := errors.New("deliberate abort")
			err = l.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if _, e := l.host.Reserve(ctx, tx, order, before); e != nil {
					return e
				}
				return abort
			})
			if !errors.Is(err, abort) {
				t.Fatal("failed abort control", err)
			}
			l.checkRecords(t, ctx, order, false)
			if ok, e := l.observe(ctx, HostedGame{Order: order}); ok || !errors.Is(e, ErrHostingMissing) {
				t.Fatal("missing evidence observed", e)
			}

			snapshot, err := l.serverTime(ctx)
			if err != nil {
				t.Fatal(err)
			}
			cutoff := snapshot.Add(2 * time.Second).Truncate(time.Millisecond)
			order.Expires = cutoff.Add(3 * time.Minute).UnixMilli()
			// Do not retain the callback result. Simulate losing a successful reply.
			err = l.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if _, e := l.host.Reserve(ctx, tx, order, snapshot); e != nil {
					return e
				}
				staged, e := l.serverTime(ctx)
				if e != nil {
					return e
				}
				if !staged.Before(cutoff) {
					return errors.New("test control missed the staging window")
				}
				if stall {
					return l.waitUntil(ctx, cutoff)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			updates := l.checkRecords(t, ctx, order, true)
			_, id := testAdmission(order.GameID)
			want := HostedGame{Order: order, AcceptedAt: snapshot.UnixMilli(), InvoiceID: id, Decision: "reserved"}
			_, key := hostingKeys("personal", order.GameID)
			proof, err := l.client.Doc(key.String()).Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if proof.UpdateTime != updates[1] || proof.UpdateTime.Before(cutoff) == stall {
				t.Fatal("wrong side of cutoff", proof.UpdateTime, cutoff)
			}
			seen, err := l.observe(ctx, want)
			if err != nil || seen == stall {
				t.Fatal("unexpected initial observation", seen, err)
			}
			t.Logf("receipt update relative to cutoff %v, early observation %t", proof.UpdateTime.Sub(cutoff), seen)
			denied := l
			denied.host.VerifyOwner = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID) error { return ErrNotAuthorized }
			if ok, e := denied.observe(ctx, want); ok || !errors.Is(e, ErrNotAuthorized) {
				t.Fatal("owner check bypassed", e)
			}
			changed := want
			changed.AcceptedAt--
			if ok, e := l.observe(ctx, changed); ok || !errors.Is(e, ErrHostingConflict) {
				t.Fatal("wrong receipt", e)
			}
			if err = l.waitUntil(ctx, cutoff); err != nil {
				t.Fatal(err)
			}
			if ok, e := l.observe(ctx, want); ok || e != nil {
				t.Fatal("late observation", e)
			}
			again, e := reserveTest(ctx, l.db, l.host, order, cutoff)
			if e != nil || again != want {
				t.Fatal("late recovery", e)
			}
			if again := l.checkRecords(t, ctx, order, true); again != updates {
				t.Fatal("recovery rewrote the transaction")
			}
		})
	}
}

// awaitPeer bounds the wait so a contender that fails early cannot deadlock
// the other one.
func awaitPeer(ctx context.Context, peer <-chan struct{}) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case <-peer:
		return nil
	case <-ctx.Done():
		return errors.Join(errors.New("peer missed the empty-pair barrier"), ctx.Err())
	}
}

func TestHostingFirestoreBarrier(t *testing.T) {
	peer := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := awaitPeer(ctx, peer); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled barrier", err)
	}
	close(peer)
	if err := awaitPeer(t.Context(), peer); err != nil {
		t.Fatal("released barrier", err)
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:competing
func TestHostingFirestoreContention(t *testing.T) {
	for _, same := range []bool{false, true} {
		name := "different"
		if same {
			name = "identical"
		}
		t.Run(name, func(t *testing.T) { checkContention(t, same) })
	}
}

func checkContention(t *testing.T, same bool) {
	t.Helper()
	l := newReservationLab(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	now, err := l.serverTime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Distinct trusted times make two independent creations distinguishable
	// from one creation and a recovery.
	if err = l.waitUntil(ctx, now.Add(2*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	later, err := l.serverTime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if later.UnixMilli() <= now.UnixMilli() {
		t.Fatal("contender clocks did not advance", now, later)
	}
	clocks := [2]time.Time{now, later}
	first := testOrder()
	first.Expires = now.Add(10 * time.Minute).UnixMilli()
	second := first
	if !same {
		second.GameID = strings.Repeat("b", 64)
	}
	type outcome struct {
		order HostingOrder
		now   time.Time
		game  HostedGame
		err   error
	}
	ready := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	done := make(chan outcome, 2)
	for i, o := range []HostingOrder{first, second} {
		// Each goroutine owns its host copy and arrival state. Reserve calls
		// AdmitInvoice only after reading an empty pair, so neither contender
		// can stage or commit until both have done so. Retries do not wait.
		host := l.host
		admit := host.AdmitInvoice
		arrived := false
		host.AdmitInvoice = func(ctx context.Context, tx dal.ReadwriteTransaction, order HostingOrder) (string, error) {
			if !arrived {
				arrived = true
				close(ready[i])
				if e := awaitPeer(ctx, ready[1-i]); e != nil {
					return "", e
				}
			}
			return admit(ctx, tx, order)
		}
		supplied := clocks[i]
		go func() {
			g, e := reserveTest(ctx, l.db, host, o, supplied)
			done <- outcome{o, supplied, g, e}
		}()
	}
	win, lose := <-done, <-done
	if win.err != nil {
		win, lose = lose, win
	}
	_, id := testAdmission(win.order.GameID)
	want := HostedGame{Order: win.order, AcceptedAt: win.now.UnixMilli(), InvoiceID: id, Decision: "reserved"}
	if same {
		// Completion order does not reveal the creator. Accept either clock,
		// then require both returned receipts and the stored one to agree.
		want.AcceptedAt = win.game.AcceptedAt
		if want.AcceptedAt != win.now.UnixMilli() && want.AcceptedAt != lose.now.UnixMilli() {
			t.Fatal("receipt matches neither contender clock", want.AcceptedAt, win.err, lose.err)
		}
	}
	if win.err != nil || win.game != want {
		t.Fatal("wrong winner", win.err, lose.err)
	}
	updates := l.checkRecords(t, ctx, win.order, true)
	recovered, err := lookupTest(ctx, l.db, l.host, win.order)
	if err != nil || recovered != want {
		t.Fatal("wrong recovered winner", err)
	}
	if same {
		if lose.err != nil || lose.game != want {
			t.Fatal("identical orders diverged", lose.err)
		}
	} else {
		if !errors.Is(lose.err, ErrHostingConflict) || lose.game != (HostedGame{}) {
			t.Fatal("wrong loser", lose.err)
		}
		if _, err = lookupTest(ctx, l.db, l.host, lose.order); !errors.Is(err, ErrHostingConflict) {
			t.Fatal("losing pair recovered", err)
		}
	}
	if l.checkRecords(t, ctx, win.order, true) != updates {
		t.Fatal("recovery rewrote the winner")
	}
	if same {
		return
	}
	_, game := hostingKeys("personal", lose.order.GameID)
	admission, _ := testAdmission(lose.order.GameID)
	docs, err := l.client.GetAll(ctx, []*firestore.DocumentRef{l.client.Doc(game.String()), l.client.Doc(admission.String())})
	if err != nil || len(docs) != 2 || docs[0].Exists() || docs[1].Exists() {
		t.Fatal("losing order left evidence", err)
	}
}
