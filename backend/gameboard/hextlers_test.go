package gameboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

const defaultsPath = "/v0/api4gameboard/spaces/cluba/hextlers"
const savedDefaults = `{"mode":"cities-and-knights","standardGoal":11,"citiesAndKnightsGoal":14}`

type spaceTestAccess struct {
	testID
	disabled, revoked bool
}

func (a *spaceTestAccess) PermanentUserID(_ context.Context, b string) (string, bool) {
	return b, b == "admin" || b == "member" || b == "unknown"
}
func (a *spaceTestAccess) VerifyCurrentMemberInSession(_ context.Context, tx dal.ReadSession, space coretypes.SpaceID, module, uid string) error {
	if tx == nil || module != "gameboard" || a.disabled || space != "cluba" || (uid != "member" && uid != "admin") {
		return ErrNotAuthorized
	}
	return nil
}
func (a *spaceTestAccess) AuthorizeCurrentRolesInSession(ctx context.Context, tx dal.ReadSession, space coretypes.SpaceID, module, uid string, roles []string) error {
	if _, ok := tx.(dal.ReadwriteTransaction); !ok || len(roles) != 1 || roles[0] != "admin" || a.revoked || uid != "admin" {
		return ErrNotAuthorized
	}
	return a.VerifyCurrentMemberInSession(ctx, tx, space, module, uid)
}
func callDefaults(t *testing.T, m http.Handler, token, path, body string, want int) HextlersDefaults {
	t.Helper()
	verb := "GET"
	if body != "" {
		verb = "PUT"
	}
	r := httptest.NewRequest(verb, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	if w.Code != want || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("status %d want %d, body %s", w.Code, want, w.Body)
	}
	var got HextlersDefaults
	if want == 200 && json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("invalid response: %s", w.Body)
	}
	return got
}

// specscore:verifies feature/hextlers-space-defaults#ac:journey
func TestHextlersSpaceJourney(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	a := &spaceTestAccess{}
	svc := NewService(NewDalgoStore(db), WithSpaceAccess(a))
	m := NewHTTPHandler(svc, a)
	callDefaults(t, NewHTTPHandler(svc, testID{}), "admin", defaultsPath, "", 503)
	callDefaults(t, NewHTTPHandler(newSvc(), a), "admin", defaultsPath, "", 503)
	for _, token := range []string{"", "guest"} {
		callDefaults(t, m, token, defaultsPath, "", 401)
	}
	callDefaults(t, m, "member", strings.Replace(defaultsPath, "cluba", "bad-name", 1), "", 400)
	callDefaults(t, m, "member", strings.Replace(defaultsPath, "cluba", "clubb", 1), "", 403)
	callDefaults(t, m, "unknown", defaultsPath, "", 403)
	a.disabled = true
	callDefaults(t, m, "member", defaultsPath, "", 403)
	a.disabled = false
	for _, media := range []string{"", "text/plain"} {
		req := httptest.NewRequest(http.MethodPut, defaultsPath, strings.NewReader(savedDefaults))
		req.Header.Set("Authorization", "Bearer admin")
		if media != "" {
			req.Header.Set("Content-Type", media)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("accepted media %q: %d", media, w.Code)
		}
	}
	initial := HextlersDefaults{"standard", 10, 13}
	if got := callDefaults(t, m, "member", defaultsPath, "", 200); got != initial {
		t.Fatal(got)
	}
	callDefaults(t, m, "member", defaultsPath, savedDefaults, 403)
	key := coretypes.NewSpaceModuleKey("cluba", "gameboard")
	doc := map[string]any{}
	if err := db.Get(t.Context(), record.NewRecordWithData(key, &doc)); !record.IsNotFound(err) {
		t.Fatal("read or denied edit created a record", err)
	}
	want := HextlersDefaults{"cities-and-knights", 11, 14}
	if got := callDefaults(t, m, "admin", defaultsPath, savedDefaults, 200); got != want {
		t.Fatal(got)
	}
	if got := callDefaults(t, m, "member", defaultsPath, "", 200); got != want {
		t.Fatal(got)
	}
	a.revoked = true
	callDefaults(t, m, "admin", defaultsPath, savedDefaults, 403)
	a.revoked = false
	seed := func() {
		r := record.NewRecordWithData(key, &doc)
		r.SetError(nil)
		if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Set(ctx, r) }); err != nil {
			t.Fatal(err)
		}
	}
	doc["other"] = "preserve"
	seed()
	if got := callDefaults(t, m, "member", defaultsPath, "", 200); got != initial {
		t.Fatal(got)
	}
	for _, bad := range []any{nil, map[string]any{"mode": "standard", "standardGoal": 0, "citiesAndKnightsGoal": 13}} {
		doc["hextlers"] = bad
		seed()
		callDefaults(t, m, "member", defaultsPath, "", 500)
	}
	callDefaults(t, m, "admin", defaultsPath, savedDefaults, 200)
	if got := callDefaults(t, m, "member", defaultsPath, "", 200); got != want {
		t.Fatal(got)
	}
	after := map[string]any{}
	if err := db.Get(t.Context(), record.NewRecordWithData(key, &after)); err != nil || after["other"] != "preserve" {
		t.Fatal(err, after)
	}
}

// specscore:verifies feature/hextlers-space-defaults#ac:validation
func TestHextlersDefaultsValidation(t *testing.T) {
	if _, err := decodeSettings(make(chan int)); !errors.Is(err, errBadDefaults) {
		t.Fatal("unreadable value accepted")
	}

	a := &spaceTestAccess{}
	db := &mockDB{DB: sneatcoretesting.NewMemoryDB()}
	m := NewHTTPHandler(NewService(NewDalgoStore(db), WithSpaceAccess(a)), a)
	for _, bad := range []string{
		"[]", "{}", savedDefaults + "{}", "{" + strings.Repeat(" ", 1024) + savedDefaults[1:],
		strings.Replace(savedDefaults, "11", "11.0", 1), strings.Replace(savedDefaults, "11", "3", 1), strings.Replace(savedDefaults, "14", "31", 1),
		strings.Replace(savedDefaults, "mode", "Mode", 1), strings.Replace(savedDefaults, "cities-and-knights", "custom", 1),
		`{"mode":"standard",` + savedDefaults[1:], `{"uid":"admin",` + savedDefaults[1:],
	} {
		callDefaults(t, m, "admin", defaultsPath, bad, 400)
	}
	valid := `{"mode":"standard","standardGoal":4,"citiesAndKnightsGoal":30}`
	callDefaults(t, m, "admin", defaultsPath, valid, 200)
	denied := errors.New("data unavailable")
	db.mockTx = &mockTx{getErr: denied}
	db.mockReadTx = &mockReadTx{getErr: denied}
	callDefaults(t, m, "admin", defaultsPath, valid, 500)
	callDefaults(t, m, "member", defaultsPath, "", 500)
}
