package gameboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// PermanentIdentity is an additional capability of the host identity adapter.
// Resolve a verified, non-anonymous, permanent Sneat account from the bearer.
// A Firebase UID alone, Telegram ID or caller-provided user ID is insufficient.
type PermanentIdentity interface {
	PermanentUserID(ctx context.Context, bearer string) (string, bool)
}

// SpaceAccess is the subset of Spaceus ReadSessionAccessAuthority used here.
// The host supplies the authority. Always check the current actor, enabled
// module and active shared Space through the caller's own transaction.
type SpaceAccess interface {
	VerifyCurrentMemberInSession(context.Context, dal.ReadSession, coretypes.SpaceID, string, string) error
	AuthorizeCurrentRolesInSession(context.Context, dal.ReadSession, coretypes.SpaceID, string, string, []string) error
}

func WithSpaceAccess(a SpaceAccess) ServiceOption {
	return func(s *Service) { s.spaceAccess = a }
}

// HextlersDefaults contains setup preferences. In-progress games never read it.
type HextlersDefaults struct {
	Mode                 string `json:"mode" firestore:"mode"`
	StandardGoal         int    `json:"standardGoal" firestore:"standardGoal"`
	CitiesAndKnightsGoal int    `json:"citiesAndKnightsGoal" firestore:"citiesAndKnightsGoal"`
}

var errBadDefaults = errors.New("invalid Hextlers defaults")

func validGoal(n int) bool { return n >= 4 && n <= 30 }

// Read an exact, complete object. In particular, encoding/json's ordinary
// case-insensitive struct keys and last-wins duplicate semantics are unsafe
// here because clients may disagree on the actual setting they just saved.
func parseDefaults(data []byte) (v HextlersDefaults, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if first, _ := dec.Token(); first != json.Delim('{') {
		return v, errBadDefaults
	}
	fields := map[string]any{"mode": &v.Mode, "standardGoal": &v.StandardGoal, "citiesAndKnightsGoal": &v.CitiesAndKnightsGoal}
	for dec.More() {
		key, _ := dec.Token()
		name, _ := key.(string)
		dst := fields[name]
		if dst == nil || dec.Decode(dst) != nil {
			return v, errBadDefaults
		}
		delete(fields, name)
	}
	end, _ := dec.Token()
	if end != json.Delim('}') || len(fields) != 0 || dec.Decode(new(any)) != io.EOF ||
		(v.Mode != "standard" && v.Mode != "cities-and-knights") || !validGoal(v.StandardGoal) || !validGoal(v.CitiesAndKnightsGoal) {
		return v, errBadDefaults
	}
	return v, nil
}

type defaultsStore interface {
	defaults(ctx context.Context, a SpaceAccess, space coretypes.SpaceID, uid string, save *HextlersDefaults) (HextlersDefaults, error)
}

// specscore:implements feature/hextlers-space-defaults#req:access
func (h *Handler) hextlers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	identity, hasID := h.identity.(PermanentIdentity)
	store, hasStore := h.svc.store.(defaultsStore)
	if !hasID || !hasStore || h.svc.spaceAccess == nil {
		writeError(w, 503, "unavailable", "Space defaults are unavailable")
		return
	}
	token := bearerToken(r)
	uid, ok := identity.PermanentUserID(r.Context(), token)
	if token == "" || uid == "" || !ok {
		writeError(w, 401, "unauthenticated", "Sign in to a Sneat account")
		return
	}
	id := coretypes.SpaceID(r.PathValue("spaceID"))
	if coretypes.ValidateSpaceID(id) != nil {
		writeError(w, 400, "bad_space", "Invalid Space")
		return
	}
	var save *HextlersDefaults
	if r.Method == http.MethodPut {
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		data, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
		v, err := parseDefaults(data)
		if media != "application/json" || readErr != nil || err != nil {
			writeError(w, 400, "invalid_defaults", "Provide a mode and two whole targets from 4 to 30")
			return
		}
		save = &v
	}
	v, err := store.defaults(r.Context(), h.svc.spaceAccess, id, uid, save)
	switch {
	case errors.Is(err, ErrNotAuthorized):
		writeError(w, 403, "forbidden", "Space access denied")
	case err != nil:
		writeError(w, 500, "unavailable", "Space defaults are unavailable")
	default:
		writeJSON(w, 200, v)
	}
}

// specscore:implements feature/hextlers-space-defaults#req:storage
func (s *dalgoStore) defaults(ctx context.Context, a SpaceAccess, space coretypes.SpaceID, uid string, save *HextlersDefaults) (HextlersDefaults, error) {
	key := coretypes.NewSpaceModuleKey(space, moduleID)
	var result HextlersDefaults
	if save == nil {
		err := s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			if a.VerifyCurrentMemberInSession(ctx, tx, space, moduleID, uid) != nil {
				return ErrNotAuthorized
			}
			doc := map[string]any{}
			if err := tx.Get(ctx, record.NewRecordWithData(key, &doc)); err != nil && !record.IsNotFound(err) {
				return err
			}
			raw, present := doc["hextlers"]
			if !present {
				result = HextlersDefaults{Mode: "standard", StandardGoal: 10, CitiesAndKnightsGoal: 13}
				return nil
			}
			var err error
			result, err = decodeSettings(raw)
			return err
		})
		return result, err
	}
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if a.AuthorizeCurrentRolesInSession(ctx, tx, space, moduleID, uid, []string{"admin"}) != nil {
			return ErrNotAuthorized
		}
		doc := map[string]any{}
		rec := record.NewRecordWithData(key, &doc)
		err := tx.Get(ctx, rec)
		if record.IsNotFound(err) {
			doc["hextlers"] = *save
			rec.SetError(nil)
			return tx.Set(ctx, rec)
		}
		if err != nil {
			return err
		}
		return tx.Update(ctx, key, []update.Update{update.ByFieldName("hextlers", *save)})
	})
	return *save, err
}

func decodeSettings(raw any) (HextlersDefaults, error) {
	data, err := json.Marshal(raw)
	if err != nil {
		return HextlersDefaults{}, errBadDefaults
	}
	return parseDefaults(data)
}
