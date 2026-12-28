//go:build hostingtest && hostedpilot

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

func pilotCheckGame(t *testing.T, p *HostedPilot, g CodeGame, state string) {
	t.Helper()
	got, phase, e := p.ReadGame(t.Context(), g.UID, g.Space, g.GameID)
	if e != nil || got != g || phase != state {
		t.Fatalf("expected %q, got %q with error %v", state, phase, e)
	}
}

func pilotTransition(ctx context.Context, p *HostedPilot, g CodeGame, from, to string) error {
	return p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		return p.Transition(g)(ctx, p.db, tx, from, to)
	})
}

// specscore:verifies feature/hextlers-test-reservations#ac:hosted-pilot
func TestPilotCodeAtomicRecovery(t *testing.T) {
	ctx := t.Context()
	g, project := pilotFixture(false), codeProject()
	p, q := pilotClient(t, project, g), pilotClient(t, project, g)
	if err := pilotTransition(ctx, p, g, "", "held"); !errors.Is(err, ErrHostingConflict) {
		t.Fatal("no lobby", err)
	}
	s := pilotOpen(t, p, g)
	if err := pilotTransition(ctx, p, g, "", "granted"); err == nil {
		t.Fatal("skipped reservation")
	}
	if err := p.Transition(g)(ctx, q.db, nil, "", "held"); err == nil {
		t.Fatal("foreign client")
	}
	abort := errors.New("companion purchase declined")
	err := p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if e := p.Transition(g)(ctx, p.db, tx, "", "held"); e != nil {
			return e
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if _, _, e := q.ReadGame(ctx, g.UID, g.Space, g.GameID); !errors.Is(e, ErrHostingMissing) {
		t.Fatal("receipt survived rollback", e)
	}
	other := g
	other.Code = "HX-" + strings.Repeat("3", 32)
	if e := pilotTransition(ctx, q, other, "", "held"); e == nil {
		t.Fatal("substituted code")
	}
	from := ""
	for _, to := range []string{"held", "staged", "granted", "delivered"} {
		if e := pilotTransition(ctx, p, g, from, to); e != nil {
			t.Fatal(from, to, e)
		}
		pilotCheckGame(t, q, g, to)
		before := codeUpdate(t, p.db, g)
		if e := pilotTransition(ctx, q, g, to, to); e != nil {
			t.Fatal(e)
		}
		if !before.Equal(codeUpdate(t, p.db, g)) {
			t.Fatal("retry rewrote receipt")
		}
		if to != "delivered" {
			if _, e := q.Update(ctx, g.UID, g.Space, s.Revision, func(s *PilotState) error { return s.CloseLobby(s.CreateKey) }); e == nil {
				t.Fatal("closed unsettled game")
			}
		}
		from = to
	}
	if e := pilotTransition(ctx, q, g, "delivered", "not-delivered"); e == nil {
		t.Fatal("changed terminal outcome")
	}
	if _, e := q.Update(ctx, g.UID, g.Space, s.Revision, func(s *PilotState) error { return s.CloseLobby(s.CreateKey) }); e != nil {
		t.Fatal(e)
	}
	if e := pilotTransition(ctx, q, g, "delivered", "delivered"); e != nil {
		t.Fatal("recovery after pointer advanced", e)
	}
	if _, _, e := p.ReadGame(ctx, "other", g.Space, g.GameID); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("owner substitution")
	}
	if _, _, e := ReadCodeGame(ctx, p.db, g.Space, g.UID, g.Scope, g.GameID); !errors.Is(e, ErrHostingConflict) {
		t.Fatal("emulator receipt collision")
	}
}

func pilotPeriod() (time.Time, time.Time) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return now.Add(-time.Hour), now.Add(time.Hour)
}

// specscore:verifies feature/hextlers-test-reservations#ac:hosted-pilot
func TestPilotMemberReplay(t *testing.T) {
	ctx := t.Context()
	g, project := pilotFixture(true), codeProject()
	p, q := pilotClient(t, project, g), pilotClient(t, project, g)
	s := pilotOpen(t, p, g)
	from, until := pilotPeriod()
	if _, e := p.WithMemberProof(nil).AuthorizeMember(ctx, g, from, until); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("no proof", e)
	}
	if e := pilotTransition(ctx, p, g, "", "held"); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("member used code path", e)
	}
	code := g
	code.SKU = "hextlers-game-3"
	if e := pilotTransition(ctx, p, code, "", "held"); !errors.Is(e, ErrHostingConflict) {
		t.Fatal("membership invoice used as code", e)
	}
	if _, e := p.AuthorizeMember(ctx, g, from.Add(-time.Hour), from); !errors.Is(e, ErrHostingLate) {
		t.Fatal("expired", e)
	}
	wrong := g
	wrong.Code = "HX-" + strings.Repeat("b", 32)
	if _, e := p.AuthorizeMember(ctx, wrong, from, until); !errors.Is(e, ErrHostingConflict) {
		t.Fatal("wrong member", e)
	}
	stamp, err := p.AuthorizeMember(ctx, g, from, until)
	if err != nil || stamp.Before(from) || !stamp.Before(until) || !stamp.Before(g.Before) {
		t.Fatal("missing authorization", err)
	}
	pilotCheckGame(t, q, g, "granted")
	if _, err := p.db.Doc("users/"+g.UID).Update(ctx, []firestore.Update{{Path: "active", Value: false}}); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"granted", "delivered"} {
		if phase == "delivered" {
			if e := q.ResolveMember(ctx, g, "staged", false); !errors.Is(e, ErrHostingConflict) {
				t.Fatal("stale cancellation replaced grant", e)
			}
			pilotCheckGame(t, p, g, "granted")
			if e := q.ResolveMember(ctx, g, "granted", true); e != nil {
				t.Fatal(e)
			}
			if _, e := q.Update(ctx, g.UID, g.Space, s.Revision, func(s *PilotState) error {
				if err := s.CloseLobby(s.CreateKey); err != nil {
					return err
				}
				return s.EndMember(g.Code)
			}); e != nil {
				t.Fatal(e)
			}
		}
		before := codeUpdate(t, q.db, g)
		again, e := q.AuthorizeMember(ctx, g, from, until)
		if e != nil || again != stamp || !before.Equal(codeUpdate(t, p.db, g)) {
			t.Fatal("lost original stamp", e)
		}
		pilotCheckGame(t, q, g, phase)
	}
	settled := codeUpdate(t, q.db, g)
	for _, phase := range []string{"granted", "delivered"} {
		if e := q.ResolveMember(ctx, g, phase, true); e != nil {
			t.Fatal(e)
		}
		if e := q.ResolveMember(ctx, g, phase, false); e == nil {
			t.Fatal("terminal rewrite")
		}
	}
	if !settled.Equal(codeUpdate(t, q.db, g)) {
		t.Fatal("resolution replay rewrote receipt")
	}
	if _, e := q.AuthorizeMember(ctx, g, from, until.Add(time.Hour)); e == nil {
		t.Fatal("changed period")
	}
	wrong = g
	wrong.Binding = strings.Repeat("5", 64)
	if _, e := q.AuthorizeMember(ctx, wrong, from, until); e == nil {
		t.Fatal("changed roster")
	}
	wrong = g
	wrong.GameID = strings.Repeat("5", 64)
	if _, e := q.AuthorizeMember(ctx, wrong, from, until); e == nil {
		t.Fatal("stale member pointer")
	}
}

func TestPilotMemberFences(t *testing.T) {
	ctx := t.Context()
	for _, mode := range []string{"reversal", "revision", "end", "owner", "stage deadline"} {
		t.Run(mode, func(t *testing.T) {
			g, project := pilotFixture(true), codeProject()
			p, q := pilotClient(t, project, g), pilotClient(t, project, g)
			s := pilotOpen(t, p, g)
			from, until := pilotPeriod()
			want := pilotReceipt{game: g, from: from, until: until}
			if _, e := p.memberStep(ctx, want, false); e != nil {
				t.Fatal(e)
			}
			pilotCheckGame(t, q, g, "staged")
			var err error
			switch mode {
			case "owner":
				_, err = p.db.Doc("users/"+g.UID).Update(ctx, []firestore.Update{{Path: "owner", Value: "new"}})
			case "reversal":
				_, err = p.db.Doc("users/"+g.UID).Update(ctx, []firestore.Update{{Path: "active", Value: false}})
			case "end", "revision":
				_, err = q.Update(ctx, g.UID, g.Space, s.Revision, func(s *PilotState) error {
					if mode == "end" {
						return s.EndMember(g.Code)
					}
					s.Lobby = "different"
					return nil
				})
			case "stage deadline":
				want.until = codeUpdate(t, q.db, g)
				if want.fits(want.until) {
					t.Fatal("cutoff inclusive")
				}
				want.until = until
				if want.fits(g.Before) || want.fits(from.Add(-time.Microsecond)) {
					t.Fatal("out of interval")
				}
				// Every later snapshot is at or after this real commit time.
				cutoff := codeUpdate(t, q.db, g).UTC().Truncate(time.Microsecond)
				_, key := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
				early, asked := g, false
				early.Before = cutoff
				strict := q.WithMemberProof(func(context.Context, *firestore.Transaction, CodeGame, time.Time, time.Time) error {
					asked = true
					return nil
				})
				for _, late := range []pilotReceipt{{game: g, from: from, until: cutoff}, {game: early, from: from, until: until}} {
					late.revision, late.snapshot, late.state = s.Revision, cutoff.Add(-time.Microsecond), "staged"
					if _, e := p.db.Doc(key.String()).Set(ctx, late.fields()); e != nil {
						t.Fatal(e)
					}
					// The snapshot check must refuse before consulting the proof.
					if stamp, e := strict.memberStep(ctx, late, true); !errors.Is(e, ErrHostingLate) || !stamp.IsZero() || asked {
						t.Fatal("expired stage reached authorization", e)
					}
					// A valid staged receipt cannot contain a stamp.
					pilotCheckGame(t, p, late.game, "staged")
					if e := q.ResolveMember(ctx, late.game, "staged", false); e != nil {
						t.Fatal("late settlement", e)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if stamp, e := q.memberStep(ctx, want, true); e == nil || !stamp.IsZero() {
				t.Fatal("unproved grant")
			}
			if mode == "owner" {
				return
			}
			pilotCheckGame(t, p, g, "staged")
			for _, phase := range []string{"staged", "granted"} {
				if e := q.ResolveMember(ctx, g, phase, true); e == nil {
					t.Fatal("started before authorization")
				}
			}
			if e := q.ResolveMember(ctx, g, "staged", false); e != nil {
				t.Fatal(e)
			}
			pilotCheckGame(t, p, g, "not-delivered")
			if _, e := p.AuthorizeMember(ctx, g, from, until); e == nil {
				t.Fatal("resurrected receipt")
			}
		})
	}
}

func TestPilotCodeCutoff(t *testing.T) {
	ctx := t.Context()
	g := pilotFixture(false)
	p := pilotClient(t, codeProject(), g)
	pilotOpen(t, p, g)
	if e := pilotTransition(ctx, p, g, "", "held"); e != nil {
		t.Fatal(e)
	}
	// Every later snapshot is at or after this real commit time.
	g.Before = codeUpdate(t, p.db, g).UTC().Truncate(time.Microsecond)
	_, key := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
	for _, c := range []struct{ from, next, settled string }{
		{"held", "staged", "not-delivered"},
		{"staged", "granted", "not-delivered"},
		{"granted", "", "not-delivered"},
		{"granted", "", "delivered"},
	} {
		if _, e := p.db.Doc(key.String()).Set(ctx, pilotReceipt{game: g, state: c.from}.fields()); e != nil {
			t.Fatal(e)
		}
		if c.next != "" {
			if e := pilotTransition(ctx, p, g, c.from, c.next); !errors.Is(e, ErrHostingLate) {
				t.Fatal("authorized after cutoff", c.from, e)
			}
		}
		if e := pilotTransition(ctx, p, g, c.from, c.from); e != nil {
			t.Fatal("late replay", c.from, e)
		}
		pilotCheckGame(t, p, g, c.from)
		if e := pilotTransition(ctx, p, g, c.from, c.settled); e != nil {
			t.Fatal("late settlement", c.from, e)
		}
		pilotCheckGame(t, p, g, c.settled)
	}
}

func TestPilotMemberLocator(t *testing.T) {
	ctx := t.Context()
	g := pilotFixture(true)
	p := pilotClient(t, codeProject(), g)
	s := pilotOpen(t, p, g)
	from, until := pilotPeriod()
	want := pilotReceipt{game: g, from: from, until: until}
	key, _ := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
	for _, grant := range []bool{false, true} {
		for _, gameID := range []string{strings.Repeat("5", 64), g.GameID} {
			// Keep the revision so that only the locator can cause refusal.
			if _, e := p.db.Doc(key.String()).Update(ctx, []firestore.Update{{Path: "gameID", Value: gameID}}); e != nil {
				t.Fatal(e)
			}
			s.GameID = gameID
			if got, e := p.Read(ctx, g.UID, g.Space); e != nil || got != s {
				t.Fatal("changed more than the locator", e)
			}
			stamp, e := p.memberStep(ctx, want, grant)
			if gameID == g.GameID {
				if e != nil || stamp.IsZero() == grant {
					t.Fatal("matching locator refused", e)
				}
			} else if !errors.Is(e, ErrHostingConflict) || !stamp.IsZero() {
				t.Fatal("stale locator accepted", e)
			}
		}
	}
	pilotCheckGame(t, p, g, "granted")
}

func TestPilotMemberRetryStage(t *testing.T) {
	ctx := t.Context()
	g, project := pilotFixture(true), codeProject()
	p, q := pilotClient(t, project, g), pilotClient(t, project, g)
	pilotOpen(t, p, g)
	from, until := pilotPeriod()
	for _, when := range append([]time.Time{from.Add(time.Nanosecond), from.In(time.FixedZone("local", 3600))}, localUTC...) {
		w := g
		w.Before = when
		if pilotGame(w) {
			t.Fatal("non-canonical deadline")
		}
		if _, e := q.AuthorizeMember(ctx, g, when, until); !errors.Is(e, ErrHostingDenied) {
			t.Fatal("non-canonical period", e)
		}
	}
	want := pilotReceipt{game: g, from: from, until: until}
	if _, e := p.memberStep(ctx, want, true); !errors.Is(e, ErrHostingMissing) {
		t.Fatal("missing stage", e)
	}
	if _, e := p.memberStep(ctx, want, false); e != nil {
		t.Fatal(e)
	}
	staged := codeUpdate(t, p.db, g)
	stamp, e := q.AuthorizeMember(ctx, g, from, until)
	if e != nil || !stamp.Equal(staged) {
		t.Fatal("stage reissued", e)
	}
}

func TestPilotInvalidReceipt(t *testing.T) {
	ctx := t.Context()
	g := pilotFixture(false)
	p := pilotClient(t, codeProject(), g)
	var nilPilot *HostedPilot
	if _, _, e := nilPilot.ReadGame(ctx, g.UID, g.Space, g.GameID); !errors.Is(e, ErrHostingDenied) {
		t.Fatal(e)
	}
	if _, _, e := p.ReadGame(ctx, g.UID, g.Space, "/"); !errors.Is(e, ErrHostingDenied) {
		t.Fatal(e)
	}
	if e := p.ResolveMember(ctx, g, "staged", false); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("wrong SKU", e)
	}
	if e := pilotTransition(ctx, p, g, "held", "held"); !errors.Is(e, ErrHostingMissing) {
		t.Fatal("missing game", e)
	}
	bad := g
	bad.Scope = "other"
	if pilotGame(bad) {
		t.Fatal("unsupported scope")
	}
	bad = g
	bad.UID = "other"
	if e := pilotTransition(ctx, p, bad, "", "held"); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("foreign owner", e)
	}
	s := pilotOpen(t, p, g)
	bad = g
	bad.Before = time.Unix(1, 0).UTC()
	if e := pilotTransition(ctx, p, bad, "", "held"); !errors.Is(e, ErrHostingLate) {
		t.Fatal("expired", e)
	}
	if e := pilotTransition(ctx, p, g, "", "held"); e != nil {
		t.Fatal(e)
	}
	bad = g
	bad.Binding = strings.Repeat("e", 64)
	if e := pilotTransition(ctx, p, bad, "held", "staged"); !errors.Is(e, ErrHostingConflict) {
		t.Fatal("binding substitution", e)
	}
	if e := pilotTransition(ctx, p, g, "held", "not-delivered"); e != nil {
		t.Fatal(e)
	}
	pilotCheckGame(t, p, g, "not-delivered")
	bad = g
	bad.SKU = "hextlers-yearly"
	bad.GameID = strings.Repeat("5", 64)
	if e := p.ResolveMember(ctx, bad, "staged", false); !errors.Is(e, ErrHostingMissing) {
		t.Fatal("absent membership", e)
	}
	bad.GameID = g.GameID
	_, key := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
	ref := p.db.Doc(key.String())
	for _, r := range []pilotReceipt{{game: g, state: "unknown"}, {game: bad, state: "held"}, {game: bad, state: "staged"}} {
		if _, e := ref.Set(ctx, r.fields()); e != nil {
			t.Fatal(e)
		}
		if e := pilotTransition(ctx, p, g, "held", "staged"); !errors.Is(e, ErrHostingConflict) {
			t.Fatal("changed code receipt", e)
		}
		if e := p.ResolveMember(ctx, bad, "staged", false); !errors.Is(e, ErrHostingConflict) {
			t.Fatal("invalid member receipt", e)
		}
		from, until := pilotPeriod()
		if _, e := p.AuthorizeMember(ctx, bad, from, until); !errors.Is(e, ErrHostingConflict) {
			t.Fatal("invalid member grant", e)
		}
		if _, e := p.Update(ctx, g.UID, g.Space, s.Revision, func(s *PilotState) error { return s.CloseLobby(s.CreateKey) }); !errors.Is(e, ErrHostingConflict) {
			t.Fatal("released lobby with invalid receipt", e)
		}
	}
	bad.UID = "other"
	if e := p.ResolveMember(ctx, bad, "staged", false); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("foreign resolution", e)
	}
}

func TestPilotReadFailures(t *testing.T) {
	ctx := t.Context()
	g := pilotFixture(false)
	p := pilotClient(t, codeProject(), g)
	previous := p.verify
	// Deliberately break Firestore's reads-before-writes rule. The attempted
	// write must abort whether the next read is a pointer or a receipt.
	p.verify = func(ctx context.Context, tx *firestore.Transaction, uid, space string) error {
		if e := previous(ctx, tx, uid, space); e != nil {
			return e
		}
		return tx.Update(p.db.Doc("users/"+uid), []firestore.Update{{Path: "active", Value: false}})
	}
	if _, e := p.Update(ctx, g.UID, g.Space, 0, pilotBegin(g)); e == nil {
		t.Fatal("pointer read failure ignored")
	}
	if e := p.ResolveMember(ctx, pilotFixture(true), "staged", false); e == nil {
		t.Fatal("receipt read failure ignored")
	}
	doc, e := p.db.Doc("users/" + g.UID).Get(ctx)
	if e != nil || doc.Data()["active"] != true {
		t.Fatal("companion write survived", e)
	}
}

func TestPilotMemberStamp(t *testing.T) {
	g := pilotFixture(true)
	p := pilotClient(t, codeProject(), g)
	pilotOpen(t, p, g)
	from, until := pilotPeriod()
	want := pilotReceipt{game: g, from: from, until: until.Add(time.Nanosecond)}
	if _, e := p.memberStep(t.Context(), want, false); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("unstorable paid period", e)
	}
	want.until = until
	want.snapshot = from.Add(time.Minute)
	for _, cutoff := range []time.Time{until.Add(-time.Minute), until.Add(time.Minute)} {
		want.game.Before = cutoff
		bound := want.until
		if cutoff.Before(bound) {
			bound = cutoff
		}
		for _, instant := range []time.Time{want.snapshot.Add(-time.Microsecond), bound, bound.Add(time.Microsecond)} {
			if stamp, e := want.authorizationStamp(instant, bound.Add(time.Minute)); !errors.Is(e, ErrHostingLate) || !stamp.IsZero() {
				t.Fatal("invalid grant time")
			}
		}
		timely := bound.Add(-time.Microsecond)
		if _, e := want.authorizationStamp(timely, timely.Add(-time.Microsecond)); !errors.Is(e, ErrHostingLate) {
			t.Fatal("commit after read")
		}
		if stamp, e := want.authorizationStamp(timely, timely); e != nil || !stamp.Equal(timely) {
			t.Fatal("valid grant refused", e)
		}
	}
}
