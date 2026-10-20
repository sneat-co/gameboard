// Command gameboardd is the GameBoard.live backend service.
//
// It exposes the api4gameboard event-timeline endpoints (append / list / state)
// at the root extension path /ext/gameboard/... Persistence currently uses
// dalgo's in-memory database; the Firestore-backed dalgo DB and the bearer-token
// identity → per-game role (sneat-team/roles) adapter are the next bootstrap
// steps (same Service, swapped adapters).
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo2firestore"

	"github.com/sneat-co/gameboard/backend/gameboard"
)

// defaultEmulatorProject is the demo Firestore project used for the local /
// CI Firestore emulator (matches firebase.json / .firebaserc at the repo root).
const defaultEmulatorProject = "demo-gameboard"

var firestoreNewClient = firestore.NewClient

// newStore selects the persistence adapter. When FIRESTORE_EMULATOR_HOST is set
// (local dev / Playwright E2E / CI via `firebase emulators:exec`), it wires a
// Firestore-backed dalgo DB — the firestore client auto-detects the emulator
// from that env var. Otherwise it keeps the in-memory default. The Service and
// store logic are identical regardless of adapter (config swap, same store).
//
// The returned cleanup func must be deferred by the caller; for the in-memory
// adapter it is a no-op, for Firestore it closes the client.
func newStore(ctx context.Context) (gameboard.EventStore, func(), error) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		log.Printf("gameboardd store=memory (in-process)")
		return gameboard.NewDalgoStore(dalgo2memory.New(dalgo2memory.FirestoreProfile())), func() {}, nil
	}
	log.Printf("gameboardd store=firestore-emulator (FIRESTORE_EMULATOR_HOST=%s)", os.Getenv("FIRESTORE_EMULATOR_HOST"))
	projectID := emulatorProjectID()
	client, err := firestoreNewClient(ctx, projectID)
	if err != nil {
		return nil, func() {}, err
	}
	return gameboard.NewDalgoStore(dalgo2firestore.NewDatabase(projectID, client)), func() { _ = client.Close() }, nil
}

func emulatorProjectID() string {
	if projectID := os.Getenv("GOOGLE_CLOUD_PROJECT"); projectID != "" {
		return projectID
	}
	if projectID := os.Getenv("GCLOUD_PROJECT"); projectID != "" {
		return projectID
	}
	return defaultEmulatorProject
}

// devIdentity is a DEV-ONLY UserIdentity for gameboardd's Auth-emulator E2E.
// It requires a bearer JWT and extracts its Firebase user_id/sub. Production
// instead uses Sneat-Go's verified Firebase-token adapter; decoding without
// signature verification is safe only because this command is never deployed.
type devIdentity struct{}

func (devIdentity) UserID(_ context.Context, bearer string) (string, bool) {
	parts := strings.Split(bearer, ".")
	if len(parts) != 3 {
		return "", false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	var claims struct {
		UserID string `json:"user_id"`
		Sub    string `json:"sub"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return "", false
	}
	if claims.UserID != "" {
		return claims.UserID, true
	}
	return claims.Sub, claims.Sub != ""
}

// newServer owns the standalone delivery composition. It is intentionally
// separate from main so the same HTTP setup is covered without opening a port.
func newServer(ctx context.Context, staticDir string) (*http.ServeMux, func(), error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	store, cleanup, err := newStore(ctx)
	if err != nil {
		return nil, cleanup, err
	}
	api := gameboard.NewHTTPHandler(gameboard.NewService(store), devIdentity{})
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		mux.Handle(method+" /v0/api4gameboard/", api)
	}

	// Optionally serve a built SPA (used by the Playwright E2E for same-origin —
	// the app and API share an origin, so no CORS is needed). Unknown non-API
	// paths fall back to index.html.
	if staticDir != "" {
		fs := http.FileServer(http.Dir(staticDir))
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			if _, err := os.Stat(staticDir + r.URL.Path); os.IsNotExist(err) && r.URL.Path != "/" {
				http.ServeFile(w, r, staticDir+"/index.html")
				return
			}
			fs.ServeHTTP(w, r)
		})
	}
	return mux, cleanup, nil
}

var (
	newServerFunc  = newServer
	listenAndServe = http.ListenAndServe
	logFatalf      = log.Fatalf
)

func main() {
	addr := os.Getenv("GAMEBOARD_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	mux, cleanup, err := newServerFunc(context.Background(), os.Getenv("GAMEBOARD_STATIC_DIR"))
	if err != nil {
		logFatalf("gameboardd: failed to init store: %v", err)
		return
	}
	defer cleanup()

	log.Printf("gameboardd listening on %s", addr)
	if err := listenAndServe(addr, mux); err != nil {
		logFatalf("gameboardd failed: %v", err)
	}
}
