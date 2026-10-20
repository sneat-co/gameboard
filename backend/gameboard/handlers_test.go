package gameboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
)

func newTestMux(svc *Service, id UserIdentity) *http.ServeMux {
	return NewHTTPHandler(svc, id)
}

func TestHandler_Follow(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Bad json -> 400
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader([]byte("bad json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrAnonymousFollow from svc -> 401
	svcAnon := NewService(mockStore{
		putFollowFunc: func(_ context.Context, _ FollowEdge) error {
			return ErrAnonymousFollow
		},
	})
	mux = newTestMux(svcAnon, testID{})
	body, _ := json.Marshal(followRequest{TargetType: FollowTeam, TargetID: "t1"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Other error -> 500
	svcErr := NewService(mockStore{
		putFollowFunc: func(_ context.Context, _ FollowEdge) error {
			return errors.New("boom")
		},
	})
	mux = newTestMux(svcErr, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Success -> 201
	svcOK := NewService(mockStore{
		putFollowFunc: func(_ context.Context, _ FollowEdge) error {
			return nil
		},
	})
	mux = newTestMux(svcOK, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/follows", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
}

func TestHandler_CreateGame(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Invalid body -> 400
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games", bytes.NewReader([]byte("not-json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrInvalidEvent -> 400
	body, _ := json.Marshal(createGameRequest{Home: et.Side{Name: ""}, Away: et.Side{Name: "Away"}})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// Other error -> 500
	svcErr := NewService(mockStore{
		createGameFunc: func(_ context.Context, _ GameRecord) error {
			return errors.New("db error")
		},
	})
	mux = newTestMux(svcErr, testID{})
	body, _ = json.Marshal(createGameRequest{Home: et.Side{Name: "Home"}, Away: et.Side{Name: "Away"}})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestHandler_UpdateGame(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPut, "/v0/api4gameboard/games/g1", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Bad json -> 400
	req = httptest.NewRequest(http.MethodPut, "/v0/api4gameboard/games/g1", bytes.NewReader([]byte("not json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrGameNotFound -> 404
	svc404 := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			return GameRecord{}, ErrGameNotFound
		},
	})
	mux = newTestMux(svc404, testID{})
	req = httptest.NewRequest(http.MethodPut, "/v0/api4gameboard/games/g1", bytes.NewReader([]byte("{}")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// ErrNotAuthorized -> 403
	svc403 := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			return GameRecord{CreatedFields: GameRecord{}.CreatedFields}, nil
		},
	})
	mux = newTestMux(svc403, testID{})
	req = httptest.NewRequest(http.MethodPut, "/v0/api4gameboard/games/g1", bytes.NewReader([]byte("{}")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// Other error -> 500
	svc500 := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			return GameRecord{}, errors.New("db error")
		},
	})
	mux = newTestMux(svc500, testID{})
	req = httptest.NewRequest(http.MethodPut, "/v0/api4gameboard/games/g1", bytes.NewReader([]byte("{}")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestHandler_GetGame(t *testing.T) {
	// Error -> 500
	svcErr := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			return GameRecord{}, errors.New("db failure")
		},
	})
	mux := newTestMux(svcErr, testID{})
	req := httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/games/g1", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestHandler_Append(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Bad json -> 400
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader([]byte("not json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrGameNotFound -> 404
	svc404 := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			return GameRecord{}, ErrGameNotFound
		},
	})
	mux = newTestMux(svc404, testID{})
	body, _ := json.Marshal(et.Event{EventID: "e1", Type: et.EventScore, Source: et.SourceScorekeeper})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// ErrNotAuthorized -> 403
	svc403 := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			g := GameRecord{}
			g.CreatedBy = "other-user"
			return g, nil
		},
	})
	mux = newTestMux(svc403, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// ErrUnauthorizedSource -> 403
	svcAuthSource := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			g := GameRecord{}
			g.CreatedBy = "test-user"
			return g, nil
		},
	})
	mux = newTestMux(svcAuthSource, testID{})
	badSourceBody, _ := json.Marshal(et.Event{EventID: "e1", Type: et.EventScore, Source: et.SourceTimekeeper})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader(badSourceBody))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// ErrInvalidEvent -> 400
	invalidEventBody, _ := json.Marshal(et.Event{Type: et.EventScore, Source: et.SourceScorekeeper}) // missing EventID
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader(invalidEventBody))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// Other error -> 500
	svcAppendErr := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			g := GameRecord{}
			g.CreatedBy = "test-user"
			return g, nil
		},
		appendFunc: func(_ context.Context, _ string, _ et.Event) (bool, error) {
			return false, errors.New("append disk full")
		},
	})
	mux = newTestMux(svcAppendErr, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Idempotent replay -> 200
	svcReplay := NewService(mockStore{
		getGameFunc: func(_ context.Context, _ string) (GameRecord, error) {
			g := GameRecord{}
			g.CreatedBy = "test-user"
			return g, nil
		},
		appendFunc: func(_ context.Context, _ string, _ et.Event) (bool, error) {
			return false, nil // already processed
		},
	})
	mux = newTestMux(svcReplay, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/games/g1/events", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for idempotent replay, got %d", rec.Code)
	}
}

func TestHandler_ListAndStateErrors(t *testing.T) {
	svcErr := NewService(mockStore{
		listFunc: func(_ context.Context, _ string) ([]et.Event, error) {
			return nil, errors.New("cannot list events")
		},
	})
	mux := newTestMux(svcErr, testID{})

	// list -> 500
	req := httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/games/g1/events", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for list error, got %d", rec.Code)
	}

	// state -> 500
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/games/g1/state", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for state error, got %d", rec.Code)
	}
}

func TestHandler_CreateGameInvite(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Bad json -> 400
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader([]byte("not json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrInvalidGameInvite -> 400
	body, _ := json.Marshal(createGameInviteRequest{TeamName: ""})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrNotSpaceMember -> 403
	svcSpace := NewService(mockStore{}, WithInviteComposer(&fakeComposer{err: ErrNotSpaceMember}))
	mux = newTestMux(svcSpace, testID{})
	bodySpace, _ := json.Marshal(createGameInviteRequest{TeamName: "Tigers", SpaceID: "s1"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader(bodySpace))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// Other error -> 500
	svcErr := NewService(mockStore{
		createLinkedGameInviteFunc: func(_ context.Context, _ GameInviteRecord, _ GameRecord) error {
			return errors.New("db error")
		},
	})
	mux = newTestMux(svcErr, testID{})
	bodyValid, _ := json.Marshal(createGameInviteRequest{TeamName: "Tigers"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites", bytes.NewReader(bodyValid))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestHandler_GetGameInvite(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/gi1", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// ErrGameInviteNotFound -> 404
	svc404 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{}, ErrGameInviteNotFound
		},
	})
	mux = newTestMux(svc404, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/gi1", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// ErrNotAuthorized -> 403
	svc403 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{OrganizerUID: "other-user"}, nil
		},
	})
	mux = newTestMux(svc403, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/gi1", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// Other error -> 500
	svc500 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{}, errors.New("db failure")
		},
	})
	mux = newTestMux(svc500, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/gi1", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Success -> 200
	svc200 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{OrganizerUID: "test-user", TeamName: "Tigers"}, nil
		},
	})
	mux = newTestMux(svc200, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/gi1", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandler_AddRosterPlayer(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Bad json -> 400
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster", bytes.NewReader([]byte("not json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrInvalidGameInvite (empty name) -> 400
	bodyEmpty, _ := json.Marshal(gameInviteRosterPlayerRequest{Name: ""})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster", bytes.NewReader(bodyEmpty))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrGameInviteNotFound -> 404
	svc404 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{}, ErrGameInviteNotFound
		},
	})
	mux = newTestMux(svc404, testID{})
	body, _ := json.Marshal(gameInviteRosterPlayerRequest{Name: "Kid"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// ErrNotAuthorized -> 403
	svc403 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{OrganizerUID: "other-user"}, nil
		},
	})
	mux = newTestMux(svc403, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// Other error -> 500
	svc500 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{OrganizerUID: "test-user"}, nil
		},
		addRosterPlayerFunc: func(_ context.Context, _ string, _ RosterPlayer) (GameInviteRecord, error) {
			return GameInviteRecord{}, errors.New("db failure")
		},
	})
	mux = newTestMux(svc500, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Success -> 201
	svc201 := NewService(mockStore{
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{OrganizerUID: "test-user"}, nil
		},
		addRosterPlayerFunc: func(_ context.Context, _ string, _ RosterPlayer) (GameInviteRecord, error) {
			return GameInviteRecord{GameInviteID: "gi1"}, nil
		},
	})
	mux = newTestMux(svc201, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
}

func TestHandler_EnsureRosterPlayerInviteToken(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster/p1/invite-token", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// ErrGameInviteNotFound -> 404
	svc404 := NewService(mockStore{
		ensureRosterPlayerInviteTokenFunc: func(_ context.Context, _, _, _, _ string) (string, error) {
			return "", ErrGameInviteNotFound
		},
	})
	mux = newTestMux(svc404, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster/p1/invite-token", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// ErrPlayerNotFound -> 404
	svcPlayer404 := NewService(mockStore{
		ensureRosterPlayerInviteTokenFunc: func(_ context.Context, _, _, _, _ string) (string, error) {
			return "", ErrPlayerNotFound
		},
	})
	mux = newTestMux(svcPlayer404, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster/p1/invite-token", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// ErrNotAuthorized -> 403
	svc403 := NewService(mockStore{
		ensureRosterPlayerInviteTokenFunc: func(_ context.Context, _, _, _, _ string) (string, error) {
			return "", ErrNotAuthorized
		},
	})
	mux = newTestMux(svc403, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster/p1/invite-token", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// Other error -> 500
	svc500 := NewService(mockStore{
		ensureRosterPlayerInviteTokenFunc: func(_ context.Context, _, _, _, _ string) (string, error) {
			return "", errors.New("token mint failed")
		},
	})
	mux = newTestMux(svc500, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster/p1/invite-token", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Success -> 200
	svc200 := NewService(mockStore{
		ensureRosterPlayerInviteTokenFunc: func(_ context.Context, _, _, _, _ string) (string, error) {
			return "minted-token", nil
		},
	})
	mux = newTestMux(svc200, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/gi1/roster/p1/invite-token", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandler_GetGameInviteByToken(t *testing.T) {
	// ErrInvalidToken -> 400
	svcInvalid := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{}, ErrInvalidToken
		},
	})
	mux := newTestMux(svcInvalid, testID{})
	req := httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/by-token/badtok", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrGameInviteNotFound -> 404
	svc404 := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{}, ErrGameInviteNotFound
		},
	})
	mux = newTestMux(svc404, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/by-token/tok1", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// Other error -> 500
	svc500 := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{}, errors.New("db error")
		},
	})
	mux = newTestMux(svc500, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/by-token/tok1", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Success -> 200
	svc200 := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{
				GameInviteID: "gi1",
				Roster:       []RosterPlayer{{PlayerID: "p1", Name: "Alex"}},
			}, nil
		},
	})
	mux = newTestMux(svc200, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites/by-token/tok1", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandler_SubmitRsvpByToken(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/tok1/rsvp", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Bad json -> 400
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/tok1/rsvp", bytes.NewReader([]byte("not json")))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrInvalidToken -> 400
	svcInvalidTok := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{}, ErrInvalidToken
		},
	})
	mux = newTestMux(svcInvalidTok, testID{})
	body, _ := json.Marshal(submitRsvpByTokenRequest{PlayerID: "p1", Status: RsvpGoing})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/badtok/rsvp", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrGameInviteNotFound -> 404
	svc404 := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{}, ErrGameInviteNotFound
		},
	})
	mux = newTestMux(svc404, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/tok1/rsvp", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// ErrPlayerNotFound -> 400
	svcPlayerErr := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{GameInviteID: "gi1", Roster: []RosterPlayer{{PlayerID: "different"}}}, nil
		},
	})
	mux = newTestMux(svcPlayerErr, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/tok1/rsvp", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// ErrInvalidGameInvite (bad status) -> 400
	svcBadStatus := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
	})
	mux = newTestMux(svcBadStatus, testID{})
	badStatusBody, _ := json.Marshal(submitRsvpByTokenRequest{PlayerID: "p1", Status: "invalid-status"})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/tok1/rsvp", bytes.NewReader(badStatusBody))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// Other error -> 500
	svc500 := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{GameInviteID: "gi1", Roster: []RosterPlayer{{PlayerID: "p1"}}}, nil
		},
		submitRsvpFunc: func(_ context.Context, _ string, _ RsvpRecord) (GameInviteRecord, error) {
			return GameInviteRecord{}, errors.New("db fail")
		},
	})
	mux = newTestMux(svc500, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/tok1/rsvp", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Success -> 201
	svc201 := NewService(mockStore{
		getGameInviteTokenFunc: func(_ context.Context, _ string) (GameInviteToken, error) {
			return GameInviteToken{GameInviteID: "gi1", PlayerID: "p1"}, nil
		},
		getGameInviteFunc: func(_ context.Context, _ string) (GameInviteRecord, error) {
			return GameInviteRecord{GameInviteID: "gi1", Roster: []RosterPlayer{{PlayerID: "p1"}}}, nil
		},
		submitRsvpFunc: func(_ context.Context, _ string, _ RsvpRecord) (GameInviteRecord, error) {
			return GameInviteRecord{GameInviteID: "gi1", Roster: []RosterPlayer{{PlayerID: "p1"}}}, nil
		},
	})
	mux = newTestMux(svc201, testID{})
	req = httptest.NewRequest(http.MethodPost, "/v0/api4gameboard/game-invites/by-token/tok1/rsvp", bytes.NewReader(body))
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
}

func TestHandler_ListMyGameInvites(t *testing.T) {
	// Anonymous -> 401
	mux := newTestMux(NewService(mockStore{}), testID{})
	req := httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Error -> 500
	svcErr := NewService(mockStore{
		listGameInvitesByOrganizerFunc: func(_ context.Context, _ string) ([]GameInviteRecord, error) {
			return nil, errors.New("list failure")
		},
	})
	mux = newTestMux(svcErr, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	// Success -> 200
	svcOK := NewService(mockStore{
		listGameInvitesByOrganizerFunc: func(_ context.Context, _ string) ([]GameInviteRecord, error) {
			return []GameInviteRecord{{GameInviteID: "gi1"}}, nil
		},
	})
	mux = newTestMux(svcOK, testID{})
	req = httptest.NewRequest(http.MethodGet, "/v0/api4gameboard/game-invites", nil)
	req.Header.Set("Authorization", testBearer)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}
