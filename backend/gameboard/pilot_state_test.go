//go:build hostingtest && hostedpilot

// Copyright 2026 Sneat.app

package gameboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const pilotCreateKey = "1798000000000:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func pilotFixture(member bool) CodeGame {
	g := codeFixture()
	g.Scope = "prod"
	g.SKU = "hextlers-game-3"
	if member {
		g.SKU = "hextlers-monthly"
	}
	g.Before = time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	return g
}

func pilotClient(t *testing.T, project string, g CodeGame) *HostedPilot {
	t.Helper()
	db := codeClient(t, project)
	ref := db.Doc("users/" + g.UID)
	if _, err := ref.Set(t.Context(), map[string]any{"owner": g.Space, "active": true}); err != nil {
		t.Fatal(err)
	}
	verify := func(_ context.Context, tx *firestore.Transaction, uid, space string) error {
		if uid != g.UID || space != g.Space {
			return ErrHostingDenied
		}
		doc, e := tx.Get(ref)
		if e != nil {
			return e
		}
		if doc.Data()["owner"] != space {
			return ErrHostingDenied
		}
		return nil
	}
	if _, err := NewHostedPilot(db, "prod", verify); !errors.Is(err, ErrHostingDenied) {
		t.Fatal("emulator accepted")
	}
	p, err := bindPilot(db, "prod", verify, func(c *firestore.Client) bool {
		return c == db && c.UsesEmulator && codeGameProject.MatchString(c.Doc("spaces/probe").Path)
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.WithMemberProof(func(_ context.Context, tx *firestore.Transaction, v CodeGame, from, until time.Time) error {
		doc, e := tx.Get(ref)
		if e != nil {
			return e
		}
		if v != g || doc.Data()["active"] != true || !from.Before(until) {
			return ErrHostingDenied
		}
		return nil
	})
}

func pilotBegin(g CodeGame) func(*PilotState) error {
	return func(s *PilotState) error {
		s.Pending = "hx_checkout"
		s.Accepted = time.Now().Unix()
		s.Consent = "hextlers-hosting-1"
		s.SKU = g.SKU
		s.Code = g.Code
		return nil
	}
}

func pilotOpen(t *testing.T, p *HostedPilot, g CodeGame) PilotState {
	t.Helper()
	s, e := p.Update(t.Context(), g.UID, g.Space, 0, pilotBegin(g))
	if e != nil {
		t.Fatal(e)
	}
	s, e = p.Update(t.Context(), g.UID, g.Space, s.Revision, func(s *PilotState) error {
		if err := s.FinishCheckout("hx_checkout"); err != nil {
			return err
		}
		if memberSKU(g.SKU) {
			s.Member, s.MemberSKU = g.Code, g.SKU
		}
		s.CreateKey, s.LobbyCode, s.GameID, s.Lobby = pilotCreateKey, g.Code, g.GameID, "opaque"
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	return s
}

func TestPilotGuards(t *testing.T) {
	ctx := t.Context()
	g := pilotFixture(false)
	var nilPilot *HostedPilot
	if nilPilot.WithMemberProof(nil) != nil {
		t.Fatal("nil pilot")
	}
	if _, e := NewHostedPilot(nil, "prod", nil); e == nil {
		t.Fatal("nil client")
	}
	if _, e := nilPilot.Read(ctx, g.UID, g.Space); e == nil {
		t.Fatal("nil read")
	}
	if _, e := nilPilot.Update(ctx, g.UID, g.Space, 0, nil); e == nil {
		t.Fatal("nil update")
	}
	p := pilotClient(t, codeProject(), g)
	if got, e := bindPilot(p.db, "live", p.verify, p.bound); !errors.Is(e, ErrHostingDenied) || got != nil {
		t.Fatal("foreign scope", e)
	}
	if got, e := bindPilot(p.db, "prod", p.verify, p.bound); e != nil || got == nil {
		t.Fatal("valid scope refused", e)
	}
	for _, pair := range [][2]string{{"", g.Space}, {"wrong", g.Space}, {g.UID, "s/p"}, {g.UID, "other"}} {
		if s, e := p.Read(ctx, pair[0], pair[1]); e == nil || s != (PilotState{}) {
			t.Fatal("unverified account")
		}
	}
	var s PilotState
	if s.FinishCheckout("") == nil || s.CloseLobby("") == nil || s.EndMember("") == nil {
		t.Fatal("no current attempt")
	}
	if err := pilotBegin(g)(&s); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(s)
	if err != nil || string(data) != "{}" || fmt.Sprintf("%#v", s) != "{private}" || json.Unmarshal(data, &s) == nil {
		t.Fatal("private state escaped")
	}
	for _, mut := range []func(*PilotState){
		func(s *PilotState) { s.Revision++ }, func(s *PilotState) { s.Pending = "changed" },
		func(s *PilotState) { s.SKU = "hextlers-game-2" }, func(s *PilotState) { s.Code = "HX-" + strings.Repeat("a", 32) },
		func(s *PilotState) { s.Consent = "other" }, func(s *PilotState) { s.Accepted++ },
		func(s *PilotState) { s.Pending = ""; s.SKU = ""; s.Accepted = 0; s.Consent = ""; s.Code = "" },
		func(s *PilotState) { s.Member = g.Code; s.MemberSKU = "hextlers-yearly" },
		func(s *PilotState) { s.CreateKey = pilotCreateKey; s.Lobby = strings.Repeat("x", 16*1024+1) },
		func(s *PilotState) { s.CreateKey = "key"; s.Lobby = "opaque" },
		func(s *PilotState) { s.Lobby = "opaque" },
	} {
		next := s
		mut(&next)
		if next.advance(s) == nil {
			t.Fatal("changed attempt")
		}
	}
}

// specscore:verifies feature/hextlers-test-reservations#ac:hosted-pilot
func TestPilotCheckoutRace(t *testing.T) {
	ctx := t.Context()
	g, project := pilotFixture(false), codeProject()
	p, q := pilotClient(t, project, g), pilotClient(t, project, g)
	out := make(chan error, 2)
	for i, client := range []*HostedPilot{p, q} {
		go func() {
			_, e := client.Update(ctx, g.UID, g.Space, 0, func(s *PilotState) error {
				if e := pilotBegin(g)(s); e != nil {
					return e
				}
				s.Pending = fmt.Sprintf("order_%d", i)
				return nil
			})
			out <- e
		}()
	}
	a, b := <-out, <-out
	if (a == nil) == (b == nil) || !errors.Is(errors.Join(a, b), ErrHostingConflict) {
		t.Fatal(a, b)
	}
	s, e := q.Read(ctx, g.UID, g.Space)
	if e != nil || s.Revision != 1 || s.Pending == "" {
		t.Fatal(e)
	}
	if _, e = q.Update(ctx, g.UID, g.Space, s.Revision, func(s *PilotState) error { return s.FinishCheckout("wrong") }); e == nil {
		t.Fatal("wrong checkout")
	}
	if got, err := q.Update(ctx, g.UID, g.Space, s.Revision, func(*PilotState) error { return nil }); err != nil || got != s {
		t.Fatal("no-op changed revision", err)
	}
	if _, e = p.db.Doc("users/"+g.UID).Update(ctx, []firestore.Update{{Path: "owner", Value: "another"}}); e != nil {
		t.Fatal(e)
	}
	if _, e = q.Update(ctx, g.UID, g.Space, s.Revision, func(s *PilotState) error { return s.FinishCheckout(s.Pending) }); !errors.Is(e, ErrHostingDenied) {
		t.Fatal("revocation", e)
	}
}

func TestPilotRejectsForeignPointer(t *testing.T) {
	ctx := t.Context()
	g := pilotFixture(false)
	p := pilotClient(t, codeProject(), g)
	key, _ := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
	ref := p.db.Doc(key.String())
	if _, e := ref.Set(ctx, map[string]any{"gameID": g.GameID}); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Update(ctx, g.UID, g.Space, 0, pilotBegin(g)); !errors.Is(e, ErrHostingConflict) {
		t.Fatal("overwrote legacy pointer", e)
	}
	s := PilotState{Revision: 1}
	for _, data := range []map[string]any{s.fields("other", g.Space), s.fields(g.UID, "other"), s.fields(g.UID, g.Space)} {
		if data["appUserID"] == g.UID && data["spaceID"] == g.Space {
			data["extra"] = true
		}
		if _, e := ref.Set(ctx, data); e != nil {
			t.Fatal(e)
		}
		if _, e := p.Read(ctx, g.UID, g.Space); !errors.Is(e, ErrHostingConflict) {
			t.Fatal("foreign pointer", e)
		}
	}
}

func TestPilotInvalidChanges(t *testing.T) {
	g := pilotFixture(true)
	old := PilotState{Revision: 1, Member: g.Code, MemberSKU: g.SKU, CreateKey: pilotCreateKey, Lobby: "opaque", GameID: g.GameID}
	if !old.valid() {
		t.Fatal("bad fixture")
	}
	for _, mutate := range []func(*PilotState){
		func(s *PilotState) { s.Member, s.MemberSKU = "", "" },
		func(s *PilotState) { s.MemberSKU = "hextlers-yearly" },
		func(s *PilotState) { s.CreateKey, s.Lobby, s.GameID = "", "", "" },
		func(s *PilotState) { s.GameID = strings.Repeat("b", 64) },
		func(s *PilotState) { s.LobbyCode = g.Code },
	} {
		next := old
		mutate(&next)
		if next.advance(old) == nil {
			t.Fatal("unconfirmed change")
		}
	}
	for _, s := range []PilotState{
		{Revision: -1}, {SKU: g.SKU}, {Pending: "invalid"}, {MemberSKU: g.SKU}, {Code: g.Code},
		{Member: g.Code, MemberSKU: g.SKU, Pending: "new", Code: "HX-" + strings.Repeat("a", 32), SKU: g.SKU, Accepted: 1, Consent: "terms"},
	} {
		if s.valid() {
			t.Fatal("invalid pointer")
		}
	}
	empty := PilotState{}
	injected := PilotState{Member: g.Code, MemberSKU: g.SKU}
	if injected.advance(empty) == nil {
		t.Fatal("membership without original checkout")
	}
	p := pilotClient(t, codeProject(), g)
	ctx := t.Context()
	if _, e := p.Update(ctx, g.UID, g.Space, 0, func(s *PilotState) error {
		s.Member, s.MemberSKU = g.Code, g.SKU
		return nil
	}); !errors.Is(e, ErrHostingConflict) {
		t.Fatal("plan injection", e)
	}
	pointer, _ := hostingKeys(coretypes.SpaceID(g.Space), g.GameID)
	s := PilotState{Revision: math.MaxInt64}
	if _, e := p.db.Doc(pointer.String()).Set(ctx, s.fields(g.UID, g.Space)); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Update(ctx, g.UID, g.Space, s.Revision, pilotBegin(g)); !errors.Is(e, ErrHostingConflict) {
		t.Fatal("revision overflow", e)
	}
	if e := p.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		return p.owner(cancelled, tx, g.UID, g.Space)
	}); !errors.Is(e, context.Canceled) {
		t.Fatal("cancelled owner verification", e)
	}
}
