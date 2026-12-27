package gameboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
)

// UserIdentity verifies a request's Firebase bearer token and returns the
// authenticated user id, or ("", false) for an absent/invalid token (anonymous).
// The sneat-go gameboard module supplies the real Firebase-token adapter; tests
// pass a stub. (Same shape as the eventus module's UserIdentity.)
type UserIdentity interface {
	UserID(ctx context.Context, bearerToken string) (userID string, ok bool)
}

// Handler exposes the api4gameboard HTTP surface over a Service.
type Handler struct {
	svc      *Service
	identity UserIdentity
}

// NewHTTPHandler builds the complete Gameboard HTTP surface. Hosts provide
// only the identity adapter; route registration remains owned by Gameboard so
// the mounted and standalone binaries expose the same API.
func NewHTTPHandler(svc *Service, identity UserIdentity) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(svc, identity).Register(mux)
	return mux
}

// NewHandler wraps a Service in an HTTP Handler. identity authenticates writes
// (append / create-game / follow); reads (state / events / game) stay public.
func NewHandler(svc *Service, identity UserIdentity) *Handler {
	return &Handler{svc: svc, identity: identity}
}

// bearerToken extracts the token from an "Authorization: Bearer <token>" header.
func bearerToken(r *http.Request) string {
	if t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(t)
	}
	return ""
}

// requireUser authenticates the request. On an anonymous/invalid token it writes
// 401 and returns ("", false); the caller must return.
func (h *Handler) requireUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := h.identity.UserID(r.Context(), bearerToken(r))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "sign in to perform this action")
		return "", false
	}
	return userID, true
}

// Register wires the api4gameboard routes onto mux (Go 1.22 method+pattern mux).
//
//	POST /v0/api4gameboard/games/{gameID}/events  — append (authorized; idempotent)
//	GET  /v0/api4gameboard/games/{gameID}/events  — read the ordered log
//	GET  /v0/api4gameboard/games/{gameID}/state   — public deterministic fold
//
// The game-invites routes (basketball organize/invite/RSVP MVP — see
// game_invite.go/game_invite_service.go) are distinct from the games/* routes
// above: a GameInviteRecord is a coach's own team's game/practice + roster +
// RSVPs, not a live-scored two-team match.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v0/api4gameboard/spaces/{spaceID}/hextlers", h.hextlers)
	mux.HandleFunc("PUT /v0/api4gameboard/spaces/{spaceID}/hextlers", h.hextlers)
	mux.HandleFunc("POST /v0/api4gameboard/games", h.createGame)
	mux.HandleFunc("GET /v0/api4gameboard/games/{gameID}", h.getGame)
	mux.HandleFunc("PUT /v0/api4gameboard/games/{gameID}", h.updateGame)
	mux.HandleFunc("POST /v0/api4gameboard/games/{gameID}/events", h.append)
	mux.HandleFunc("GET /v0/api4gameboard/games/{gameID}/events", h.list)
	mux.HandleFunc("GET /v0/api4gameboard/games/{gameID}/state", h.state)
	mux.HandleFunc("POST /v0/api4gameboard/follows", h.follow)

	mux.HandleFunc("POST /v0/api4gameboard/game-invites", h.createGameInvite)
	mux.HandleFunc("GET /v0/api4gameboard/game-invites", h.listMyGameInvites)
	mux.HandleFunc("GET /v0/api4gameboard/game-invites/by-token/{token}", h.getGameInviteByToken)
	mux.HandleFunc("POST /v0/api4gameboard/game-invites/by-token/{token}/rsvp", h.submitRsvpByToken)
	mux.HandleFunc("GET /v0/api4gameboard/game-invites/{gameInviteID}", h.getGameInvite)
	mux.HandleFunc("POST /v0/api4gameboard/game-invites/{gameInviteID}/roster", h.addRosterPlayer)
	mux.HandleFunc("POST /v0/api4gameboard/game-invites/{gameInviteID}/roster/{playerID}/invite-token", h.ensureRosterPlayerInviteToken)
}

// followRequest is the body of POST /v0/api4gameboard/follows.
type followRequest struct {
	TargetType FollowTargetType `json:"targetType"`
	TargetID   string           `json:"targetID"`
}

func (h *Handler) follow(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r) // anonymous viewers may read/share but not follow
	if !ok {
		return
	}
	var body followRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid follow body")
		return
	}
	if err := h.svc.Follow(r.Context(), userID, body.TargetType, body.TargetID); err != nil {
		if errors.Is(err, ErrAnonymousFollow) {
			writeError(w, http.StatusUnauthorized, "account_required", "follow requires an account")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "failed to follow")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "following"})
}

// createGameRequest is the body of POST /v0/api4gameboard/games.
type createGameRequest struct {
	Home        et.Side `json:"home"`
	Away        et.Side `json:"away"`
	ScheduledMs int64   `json:"scheduledMs"`
}

func (h *Handler) createGame(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	var body createGameRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid game body")
		return
	}
	g, err := h.svc.CreateGame(r.Context(), userID, body.Home, body.Away, body.ScheduledMs)
	if err != nil {
		if errors.Is(err, ErrInvalidEvent) {
			writeError(w, http.StatusBadRequest, "invalid_game", "both sides need a name")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "failed to create game")
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

// updateGameRequest is the body of PUT /v0/api4gameboard/games/{gameID}.
// Fields are pointers so an omitted field leaves the stored value untouched.
type updateGameRequest struct {
	ScheduledMs *int64  `json:"scheduledMs,omitempty"`
	Location    *string `json:"location,omitempty"`
}

// updateGame edits a game's schedule/location. The caller MUST be authenticated
// and be the game's creator (organizer); others get 403. Reads stay public.
func (h *Handler) updateGame(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	var body updateGameRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid settings body")
		return
	}
	g, err := h.svc.UpdateGameSettings(r.Context(), r.PathValue("gameID"), userID, body.ScheduledMs, body.Location)
	if err != nil {
		switch {
		case errors.Is(err, ErrGameNotFound):
			writeError(w, http.StatusNotFound, "not_found", "game not found")
		case errors.Is(err, ErrNotAuthorized):
			writeError(w, http.StatusForbidden, "forbidden", "only the organizer can edit this game")
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to update game")
		}
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (h *Handler) getGame(w http.ResponseWriter, r *http.Request) {
	g, err := h.svc.Game(r.Context(), r.PathValue("gameID"))
	if err != nil {
		if errors.Is(err, ErrGameNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "game not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "failed to read game")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// appendResponse mirrors the contract AppendEventResponse.
type appendResponse struct {
	EventID string `json:"eventID"`
	Applied bool   `json:"applied"`
	Status  string `json:"status"`
}

// append records an event. The caller MUST be authenticated and is checked
// server-side against the persisted game's organizer. Event source controls
// which event type is valid, never who may claim that source.
func (h *Handler) append(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	gameID := r.PathValue("gameID")
	var e et.Event
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid event body")
		return
	}
	res, err := h.svc.AppendAs(r.Context(), gameID, userID, e)
	if err != nil {
		switch {
		case errors.Is(err, ErrGameNotFound):
			writeError(w, http.StatusNotFound, "not_found", "game not found")
		case errors.Is(err, ErrNotAuthorized):
			writeError(w, http.StatusForbidden, "forbidden", "only the organizer or assigned scorekeeper can record this game")
		case errors.Is(err, ErrUnauthorizedSource):
			writeError(w, http.StatusForbidden, "unauthorized_source", err.Error())
		case errors.Is(err, ErrInvalidEvent):
			writeError(w, http.StatusBadRequest, "invalid_event", err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to append event")
		}
		return
	}
	code := http.StatusCreated
	if !res.Applied {
		code = http.StatusOK // idempotent replay — already processed
	}
	writeJSON(w, code, appendResponse(res))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	events, err := h.svc.Events(r.Context(), r.PathValue("gameID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "failed to read log")
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.State(r.Context(), r.PathValue("gameID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "failed to read state")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// --- game-invites (basketball organize/invite/RSVP MVP) ---

// gameInviteRosterPlayerRequest is the wire shape of one roster player before
// a playerId is assigned (mirrors CreateRosterPlayerInput).
type gameInviteRosterPlayerRequest struct {
	Name         string `json:"name"`
	Jersey       string `json:"jersey,omitempty"`
	GuardianName string `json:"guardianName,omitempty"`
}

// createGameInviteRequest is the body of POST /v0/api4gameboard/game-invites.
type createGameInviteRequest struct {
	Sport         Sport                           `json:"sport"`
	TeamName      string                          `json:"teamName"`
	OpponentName  string                          `json:"opponentName,omitempty"`
	ScheduledMs   int64                           `json:"scheduledMs"`
	Venue         string                          `json:"venue,omitempty"`
	PlayersNeeded int                             `json:"playersNeeded"`
	Recurring     RecurringSchedule               `json:"recurring"`
	OrganizerName string                          `json:"organizerName"`
	Roster        []gameInviteRosterPlayerRequest `json:"roster"`
	// SpaceID, when set, organizes the game inside a sneat-team/spaceus space so
	// the backend composes it onto the shared invitus/calendarius facades (Phase
	// 2 #29). The standalone gameboard.live web UI omits it.
	SpaceID string `json:"spaceID,omitempty"`
}

// createGameInvite organizes a new game/practice for the caller's own team —
// the "organize a game" step (roadmap doc MVP item 1). AUTHENTICATED: the
// organizer must be signed in (organizerUID is stamped from the bearer token).
func (h *Handler) createGameInvite(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	var body createGameInviteRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid game-invite body")
		return
	}
	roster := make([]CreateRosterPlayerInput, 0, len(body.Roster))
	for _, p := range body.Roster {
		roster = append(roster, CreateRosterPlayerInput(p))
	}
	g, err := h.svc.CreateGameInvite(r.Context(), userID, CreateGameInviteInput{
		Sport: body.Sport, TeamName: body.TeamName, OpponentName: body.OpponentName,
		ScheduledMs: body.ScheduledMs, Venue: body.Venue, PlayersNeeded: body.PlayersNeeded,
		Recurring: body.Recurring, OrganizerName: body.OrganizerName, Roster: roster,
		SpaceID: body.SpaceID,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidGameInvite):
			writeError(w, http.StatusBadRequest, "invalid_game_invite", "team name is required")
		case errors.Is(err, ErrNotSpaceMember):
			writeError(w, http.StatusForbidden, "not_space_member", "you are not a member of this space")
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to create game invite")
		}
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

// getGameInvite reads an organizer's roster. The opaque token resolver is the
// intentionally narrow anonymous read surface.
func (h *Handler) getGameInvite(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	g, err := h.svc.OrganizerGameInvite(r.Context(), r.PathValue("gameInviteID"), userID)
	if err != nil {
		switch {
		case errors.Is(err, ErrGameInviteNotFound):
			writeError(w, http.StatusNotFound, "not_found", "game invite not found")
		case errors.Is(err, ErrNotAuthorized):
			writeError(w, http.StatusForbidden, "forbidden", "only the organizer can view this roster")
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to read game invite")
		}
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// addRosterPlayer adds one player to an existing game invite's roster.
//
// Organizer-only: opaque-token resolution is the sole public exception; RSVP
// mutation still requires the parent account at submit.
func (h *Handler) addRosterPlayer(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	var body gameInviteRosterPlayerRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid player body")
		return
	}
	g, err := h.svc.AddRosterPlayer(r.Context(), r.PathValue("gameInviteID"), userID, CreateRosterPlayerInput(body))
	if err != nil {
		switch {
		case errors.Is(err, ErrGameInviteNotFound):
			writeError(w, http.StatusNotFound, "not_found", "game invite not found")
		case errors.Is(err, ErrNotAuthorized):
			writeError(w, http.StatusForbidden, "forbidden", "only the organizer can change this roster")
		case errors.Is(err, ErrInvalidGameInvite):
			writeError(w, http.StatusBadRequest, "invalid_player", "player name is required")
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to add player")
		}
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

// ensureRosterPlayerInviteToken mints (or returns) the organizer's opaque link
// capability for one roster player. It exists specifically to repair legacy
// rows without exposing or reconstructing aggregate/player ids in the browser.
func (h *Handler) ensureRosterPlayerInviteToken(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	token, err := h.svc.EnsureRosterPlayerInviteToken(r.Context(), r.PathValue("gameInviteID"), r.PathValue("playerID"), userID)
	if err != nil {
		switch {
		case errors.Is(err, ErrGameInviteNotFound):
			writeError(w, http.StatusNotFound, "not_found", "game invite not found")
		case errors.Is(err, ErrPlayerNotFound):
			writeError(w, http.StatusNotFound, "player_not_found", "player is not on this roster")
		case errors.Is(err, ErrNotAuthorized):
			writeError(w, http.StatusForbidden, "forbidden", "only the organizer can create invite links")
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to create invite link")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"inviteToken": token})
}

// gameInviteByTokenResponse is the wire shape of
// GET /v0/api4gameboard/game-invites/by-token/{token}.
type gameInviteByTokenResponse struct {
	Game           GameInviteRecord `json:"game"`
	TargetPlayerID string           `json:"targetPlayerId,omitempty"`
	FollowGameID   string           `json:"followGameId,omitempty"`
}

// getGameInviteByToken resolves an anonymous invite-link visit. PUBLIC — no
// auth required; this is the anon-first RSVP page's entry read (mirrors
// eventius's links.Resolve(token) pattern, rsvp_handlers.go).
func (h *Handler) getGameInviteByToken(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.GameInviteByToken(r.Context(), r.PathValue("token"))
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidToken):
			writeError(w, http.StatusBadRequest, "invalid_token", "this invite link looks broken")
		case errors.Is(err, ErrGameInviteNotFound):
			writeError(w, http.StatusNotFound, "not_found", "game invite not found")
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to resolve invite")
		}
		return
	}
	writeJSON(w, http.StatusOK, gameInviteByTokenResponse(res))
}

// submitRsvpByTokenRequest is the body of
// POST /v0/api4gameboard/game-invites/by-token/{token}/rsvp.
type submitRsvpByTokenRequest struct {
	PlayerID    string     `json:"playerId"`
	Status      RsvpStatus `json:"status"`
	RespondedBy string     `json:"respondedBy"`
	Note        string     `json:"note,omitempty"`
}

// submitRsvpByToken records a parent-proxy RSVP against a link token.
//
// The token resolves the player, while a verified account records the parent
// actor. The browser may fill the token page anonymously but signs in only on
// this submit mutation, preserving its draft through the return journey.
func (h *Handler) submitRsvpByToken(w http.ResponseWriter, r *http.Request) {
	respondedByUID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	var body submitRsvpByTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid rsvp body")
		return
	}
	g, err := h.svc.SubmitRsvpByToken(r.Context(), r.PathValue("token"), respondedByUID, SubmitRsvpInput(body))
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidToken):
			writeError(w, http.StatusBadRequest, "invalid_token", "this invite link looks broken")
		case errors.Is(err, ErrGameInviteNotFound):
			writeError(w, http.StatusNotFound, "not_found", "game invite not found")
		case errors.Is(err, ErrPlayerNotFound):
			writeError(w, http.StatusBadRequest, "player_not_found", "pick which kid this RSVP is for")
		case errors.Is(err, ErrInvalidGameInvite):
			writeError(w, http.StatusBadRequest, "invalid_rsvp", "invalid RSVP")
		default:
			writeError(w, http.StatusInternalServerError, "internal", "failed to save rsvp")
		}
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

// listMyGameInvites lists the games the caller organizes + has RSVP'd to.
// AUTHENTICATED — an anonymous visitor has no stable identity to list
// "my games" against.
func (h *Handler) listMyGameInvites(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	games, err := h.svc.MyGameInvites(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "failed to list game invites")
		return
	}
	writeJSON(w, http.StatusOK, games)
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]string{"error": errCode, "message": msg})
}
