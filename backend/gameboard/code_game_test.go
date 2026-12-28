//go:build hostingtest

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

func codeFixture() CodeGame {
	return CodeGame{
		Space: "private_trial", UID: "verified_trial", Scope: "isolated",
		GameID: strings.Repeat("a", 64), Binding: strings.Repeat("c", 64), Code: "HX-" + strings.Repeat("d", 32),
		SKU: "hextlers-stars-game-3", Humans: 3, Before: time.UnixMicro(1735368989123456).UTC(),
	}
}

// codeClient validates the endpoint that the SDK dials during construction and
// requires it to be unchanged afterwards. It never changes the environment.
func codeClient(t *testing.T, project string) *firestore.Client {
	t.Helper()
	address := os.Getenv("FIRESTORE_EMULATOR_HOST")
	a, err := netip.ParseAddrPort(address)
	if err != nil || a.String() != address || a.Port() == 0 || a.Addr() != netip.MustParseAddr("127.0.0.1") {
		t.Fatal("hostingtest requires FIRESTORE_EMULATOR_HOST on canonical IPv4 loopback")
	}
	db, err := firestore.NewClient(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if !db.UsesEmulator || os.Getenv("FIRESTORE_EMULATOR_HOST") != address {
		t.Fatal("unchanged emulator endpoint required")
	}
	return db
}

// localUTC holds times that report UTC but differ from their stored form, one
// with a monotonic reading. They arise only while time.Local is time.UTC. Build
// them during package initialization, before any test or client goroutine.
var localUTC = func() []time.Time {
	local := time.Local
	defer func() { time.Local = local }()
	time.Local = time.UTC
	now := time.Now()
	return []time.Time{
		time.UnixMicro(1735368989123456),
		now.Add(-time.Duration(now.Nanosecond() % 1000)),
	}
}()

func codeProject() string { return "demo-hx-" + strings.ToLower(rand.Text()[:12]) }

func stepCode(ctx context.Context, db *firestore.Client, g CodeGame, from, to string) error {
	return db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		return g.Transition(ctx, db, tx, from, to)
	})
}

func checkCode(t *testing.T, db *firestore.Client, g CodeGame, state string, want error) {
	t.Helper()
	got, current, err := ReadCodeGame(t.Context(), db, g.Space, g.UID, g.Scope, g.GameID)
	if !errors.Is(err, want) || current != state || (want == nil && got != g) || (want != nil && got != (CodeGame{})) {
		t.Fatalf("lookup got %q %v, want %q %v", current, err, state, want)
	}
}

func codeUpdate(t *testing.T, db *firestore.Client, g CodeGame) time.Time {
	t.Helper()
	_, key := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
	doc, err := db.Doc(key.String()).Get(t.Context())
	if err != nil || doc.UpdateTime.IsZero() {
		t.Fatal("missing update", err)
	}
	return doc.UpdateTime
}

// specscore:verifies feature/hextlers-test-reservations#ac:code-game
func TestCodeGameRecovery(t *testing.T) {
	project := codeProject()
	db, peer := codeClient(t, project), codeClient(t, project)
	g := codeFixture()
	ctx := t.Context()
	checkCode(t, db, g, "", ErrHostingMissing)
	if err := stepCode(ctx, db, g, "held", "held"); !errors.Is(err, ErrHostingMissing) {
		t.Fatal("replay created a hold", err)
	}
	abort := errors.New("abort after staging")
	err := db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := g.Transition(ctx, db, tx, "", "held"); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	checkCode(t, peer, g, "", ErrHostingMissing)
	for n, path := range [][]string{
		{"held", "not-delivered"},
		{"held", "staged", "not-delivered"},
		{"held", "staged", "granted", "not-delivered"},
		{"held", "staged", "granted", "delivered"},
	} {
		g.GameID = fmt.Sprintf("%064x", n)
		if n == 3 {
			g.SKU = "hextlers-game-3"
		}
		from := ""
		for _, to := range path {
			if err := stepCode(ctx, db, g, from, to); err != nil {
				t.Fatalf("%s to %s: %v", from, to, err)
			}
			checkCode(t, peer, g, to, nil)
			stamp := codeUpdate(t, db, g)
			if err := stepCode(ctx, peer, g, to, to); err != nil {
				t.Fatal(err)
			}
			if !stamp.Equal(codeUpdate(t, db, g)) {
				t.Fatal("replay rewrote receipt")
			}
			if err := stepCode(ctx, peer, g, from, to); !errors.Is(err, ErrHostingConflict) {
				t.Fatal("stale step accepted", err)
			}
			from = to
		}
		for _, target := range []string{"", "held", "staged", "granted", "delivered", "not-delivered", "unknown"} {
			if from != target && stepCode(ctx, db, g, from, target) == nil {
				t.Fatal("rewrote terminal receipt", target)
			}
		}
		checkCode(t, peer, g, from, nil)
	}
}

func TestCodeGameIdentity(t *testing.T) {
	db := codeClient(t, codeProject())
	ctx := t.Context()
	g := codeFixture()
	if err := stepCode(ctx, db, g, "", "held"); err != nil {
		t.Fatal(err)
	}
	for i, change := range []func(*CodeGame){
		func(x *CodeGame) { x.UID = "other" },
		func(x *CodeGame) { x.Scope = "other" },
		func(x *CodeGame) { x.Space = "private_other" },
		func(x *CodeGame) { x.GameID = strings.Repeat("1", 64) },
		func(x *CodeGame) { x.Code = "HX-" + strings.Repeat("b", 32) },
		func(x *CodeGame) { x.Binding = strings.Repeat("b", 64) },
		func(x *CodeGame) { x.SKU = "hextlers-game-3" },
		func(x *CodeGame) { x.SKU = "hextlers-stars-game-2"; x.Humans = 2 },
		func(x *CodeGame) { x.Before = x.Before.Add(time.Microsecond) },
		func(x *CodeGame) { x.Before = x.Before.Add(time.Nanosecond) },
		func(x *CodeGame) { x.Before = time.Time{} },
		func(x *CodeGame) { x.Before = x.Before.In(time.FixedZone("other", 3600)) },
		func(x *CodeGame) { x.GameID = "bad/path" },
		func(x *CodeGame) { x.UID = "" },
		func(x *CodeGame) { x.Scope = "" },
		func(x *CodeGame) { x.Space = "a/b" },
		func(x *CodeGame) { x.Code = "bad" },
		func(x *CodeGame) { x.Binding = "bad" },
		func(x *CodeGame) { x.Humans = 4 },
		func(x *CodeGame) { x.Humans = 5; x.SKU = "hextlers-game-5" },
	} {
		x := g
		change(&x)
		if err := stepCode(ctx, db, x, "held", "staged"); err == nil {
			t.Fatal("changed input accepted", i)
		}
		switch i {
		case 0, 1:
			checkCode(t, db, x, "", ErrHostingConflict)
		case 2, 3:
			checkCode(t, db, x, "", ErrHostingMissing)
		}
	}
	checkCode(t, db, g, "held", nil)
	for _, to := range []string{"granted", "delivered"} {
		if err := stepCode(ctx, db, g, "held", to); !errors.Is(err, ErrHostingDenied) {
			t.Fatal("skipped a required state from held", to, err)
		}
	}
	if err := stepCode(ctx, db, g, "held", "staged"); err != nil {
		t.Fatal(err)
	}
	stamp := codeUpdate(t, db, g)
	if err := stepCode(ctx, db, g, "staged", "delivered"); !errors.Is(err, ErrHostingDenied) {
		t.Fatal("skipped granted", err)
	}
	checkCode(t, db, g, "staged", nil)
	if !stamp.Equal(codeUpdate(t, db, g)) {
		t.Fatal("rejected step rewrote receipt")
	}
}

func TestCodeGameIsolation(t *testing.T) {
	g := codeFixture()
	data, err := json.Marshal(g)
	if err != nil || string(data) != "{}" || fmt.Sprintf("%+v", g) != "{private}" || json.Unmarshal(data, &g) == nil {
		t.Fatal("receipt must not be a public input or output")
	}
	db := codeClient(t, codeProject())
	ctx := t.Context()
	checkCode(t, codeClient(t, "demo-other-project"), g, "", ErrHostingDenied)
	if got, state, err := LookupCodeGame(ctx, db, nil, g.Space, g.UID, g.Scope, g.GameID); !errors.Is(err, ErrHostingDenied) || got != (CodeGame{}) || state != "" {
		t.Fatal("missing transaction", err)
	}
	bad := g
	bad.Before = g.Before.In(time.FixedZone("offset", 3600))
	if !errors.Is(stepCode(ctx, db, bad, "", "held"), ErrHostingDenied) {
		t.Fatal("non-canonical deadline stored")
	}
	for i, before := range localUTC {
		if before.Location() != time.UTC || before.Nanosecond()%1000 != 0 {
			t.Fatal("fixture must differ only in representation", i)
		}
		bad.Before = before
		if err := stepCode(ctx, db, bad, "", "held"); !errors.Is(err, ErrHostingDenied) {
			t.Fatal("non-canonical UTC deadline accepted", i, err)
		}
	}
	if err := g.Transition(ctx, nil, nil, "", "held"); !errors.Is(err, ErrHostingDenied) {
		t.Fatal("missing wiring", err)
	}
	if err := db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		done, cancel := context.WithCancel(ctx)
		cancel()
		return g.Transition(done, db, tx, "", "held")
	}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled call", err)
	}
	if err := db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := g.Transition(ctx, db, tx, "", "held"); err != nil {
			return err
		}
		return g.Transition(ctx, db, tx, "held", "staged")
	}); err == nil {
		t.Fatal("read after write must abort")
	}
	checkCode(t, db, g, "", ErrHostingMissing)
	t.Setenv("FIRESTORE_EMULATOR_HOST", "localhost:8080")
	checkCode(t, db, g, "", ErrHostingDenied)
}

func TestCodeGameMalformed(t *testing.T) {
	db := codeClient(t, codeProject())
	ctx := t.Context()
	g := codeFixture()
	for i, field := range []string{"legacy", "kind", "state", "extra", "binding", "humans", "before", "code"} {
		g.GameID = fmt.Sprintf("%064x", i)
		_, key := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
		raw := g.fields("held")
		raw[field] = "corrupt"
		if field == "legacy" {
			raw = map[string]any{"decision": "reserved", "order": map[string]any{"gameID": g.GameID}}
		}
		if field == "humans" {
			raw[field] = float64(3)
		}
		if field == "code" {
			raw[field] = []string{"malformed"}
		}
		if _, err := db.Doc(key.String()).Create(ctx, raw); err != nil {
			t.Fatal(err)
		}
		checkCode(t, db, g, "", ErrHostingConflict)
		if err := stepCode(ctx, db, g, "", "held"); !errors.Is(err, ErrHostingConflict) {
			t.Fatal("overwriting corrupt game", field, err)
		}
		if err := stepCode(ctx, db, g, "held", "staged"); !errors.Is(err, ErrHostingConflict) {
			t.Fatal("using corrupt game", field, err)
		}
	}
}

func TestCodeGameRace(t *testing.T) {
	project := codeProject()
	db, peer := codeClient(t, project), codeClient(t, project)
	a := codeFixture()
	b := a
	b.Code = "HX-" + strings.Repeat("f", 32)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	start := make(chan struct{})
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { <-start; first <- stepCode(ctx, db, a, "", "held") }()
	go func() { <-start; second <- stepCode(ctx, peer, b, "", "held") }()
	close(start)
	one, two := <-first, <-second
	if (one == nil) == (two == nil) {
		t.Fatalf("expected one winner, got %v and %v", one, two)
	}
	win, lose, lost := a, b, two
	if two == nil {
		win, lose, lost = b, a, one
	}
	if !errors.Is(lost, ErrHostingConflict) {
		t.Fatal("loser failed without a receipt conflict", lost)
	}
	checkCode(t, peer, win, "held", nil)
	if err := stepCode(ctx, peer, lose, "", "held"); !errors.Is(err, ErrHostingConflict) {
		t.Fatal("losing retry won", err)
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:code-game
func TestCodeGameOutcomeRace(t *testing.T) {
	project := codeProject()
	db, peer := codeClient(t, project), codeClient(t, project)
	g := codeFixture()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	first := g
	first.GameID = strings.Repeat("3", 64)
	first.Binding = strings.Repeat("9", 64)
	// Paymentus controls when the purchase is available again. Its next
	// accepted attempt gets a separate game record and leaves the first intact.
	for _, step := range []struct {
		attempt  CodeGame
		from, to string
	}{{first, "", "held"}, {first, "held", "not-delivered"}, {g, "", "held"}, {g, "held", "staged"}, {g, "staged", "granted"}} {
		if err := stepCode(ctx, db, step.attempt, step.from, step.to); err != nil {
			t.Fatal(err)
		}
	}
	if !errors.Is(stepCode(ctx, peer, first, "held", "staged"), ErrHostingConflict) {
		t.Fatal("stale attempt reopened")
	}
	start := make(chan struct{})
	yes, no := make(chan error, 1), make(chan error, 1)
	go func() { <-start; yes <- stepCode(ctx, db, g, "granted", "delivered") }()
	go func() { <-start; no <- stepCode(ctx, peer, g, "granted", "not-delivered") }()
	close(start)
	delivered, closed := <-yes, <-no
	if (delivered == nil) == (closed == nil) {
		t.Fatalf("expected one terminal outcome, got %v and %v", delivered, closed)
	}
	want, other, lost := "delivered", "not-delivered", closed
	if closed == nil {
		want, other, lost = "not-delivered", "delivered", delivered
	}
	if !errors.Is(lost, ErrHostingConflict) {
		t.Fatal("loser failed without a receipt conflict", lost)
	}
	if err := stepCode(ctx, peer, g, "granted", other); !errors.Is(err, ErrHostingConflict) {
		t.Fatal("losing outcome retry won", err)
	}
	checkCode(t, db, g, want, nil)
	checkCode(t, peer, first, "not-delivered", nil)
}
