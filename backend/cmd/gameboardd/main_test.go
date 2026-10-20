package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"
)

func TestNewStoreUsesMemoryWithoutEmulator(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	store, cleanup, err := newStore(context.Background())
	if err != nil {
		t.Fatalf("newStore: %v", err)
	}
	if store == nil {
		t.Fatal("store is nil")
	}
	if cleanup == nil {
		t.Fatal("cleanup is nil")
	}
	cleanup()
}

func TestNewStoreUsesFirestoreEmulator(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:8080")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "demo-gameboard")
	store, cleanup, err := newStore(context.Background())
	if err != nil {
		t.Fatalf("newStore with emulator: %v", err)
	}
	if store == nil {
		t.Fatal("store is nil")
	}
	if cleanup == nil {
		t.Fatal("cleanup is nil")
	}
	cleanup()
}

func TestNewStoreFirestoreError(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:8080")
	oldClient := firestoreNewClient
	firestoreNewClient = func(_ context.Context, _ string, _ ...option.ClientOption) (*firestore.Client, error) {
		return nil, errors.New("firestore client init failed")
	}
	defer func() { firestoreNewClient = oldClient }()

	_, _, err := newStore(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestEmulatorProjectID(t *testing.T) {
	for _, tc := range []struct {
		name, googleProject, gcloudProject, want string
	}{
		{name: "google cloud project", googleProject: "google-project", gcloudProject: "gcloud-project", want: "google-project"},
		{name: "legacy gcloud project", gcloudProject: "gcloud-project", want: "gcloud-project"},
		{name: "default", want: defaultEmulatorProject},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOOGLE_CLOUD_PROJECT", tc.googleProject)
			t.Setenv("GCLOUD_PROJECT", tc.gcloudProject)
			if got := emulatorProjectID(); got != tc.want {
				t.Errorf("emulatorProjectID() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNewServerHealthAndGameboardRoutes(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	mux, cleanup, err := newServer(context.Background(), "")
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(cleanup)

	for _, path := range []string{"/health", "/v0/api4gameboard/games/missing/state"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200 (%s)", path, rec.Code, rec.Body.String())
		}
	}
}

func TestNewServerError(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:8080")
	oldClient := firestoreNewClient
	firestoreNewClient = func(_ context.Context, _ string, _ ...option.ClientOption) (*firestore.Client, error) {
		return nil, errors.New("firestore init err")
	}
	defer func() { firestoreNewClient = oldClient }()

	_, _, err := newServer(context.Background(), "")
	if err == nil {
		t.Fatal("expected newServer error, got nil")
	}
}

func TestNewServerStaticFallback(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("gameboard app"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("console.log('gameboard')"), 0o600); err != nil {
		t.Fatal(err)
	}
	mux, cleanup, err := newServer(context.Background(), dir)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(cleanup)

	// Route that falls back to index.html
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/unknown-ui-route", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "gameboard app" {
		t.Fatalf("static fallback = %d %q", rec.Code, rec.Body.String())
	}

	// Static file
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log('gameboard')" {
		t.Fatalf("static file = %d %q", rec.Code, rec.Body.String())
	}

	// Root path /
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "gameboard app" {
		t.Fatalf("static root = %d %q", rec.Code, rec.Body.String())
	}
}

func TestDevIdentity(t *testing.T) {
	jwt := func(claims string) string {
		return fmt.Sprintf("x.%s.y", base64.RawURLEncoding.EncodeToString([]byte(claims)))
	}
	if _, ok := (devIdentity{}).UserID(context.Background(), ""); ok {
		t.Fatal("empty bearer must be rejected")
	}
	if _, ok := (devIdentity{}).UserID(context.Background(), "part1.part2"); ok {
		t.Fatal("two parts bearer must be rejected")
	}
	if _, ok := (devIdentity{}).UserID(context.Background(), "a.not-base64!.c"); ok {
		t.Fatal("invalid base64 must be rejected")
	}
	if _, ok := (devIdentity{}).UserID(context.Background(), "a."+base64.RawURLEncoding.EncodeToString([]byte("invalid json"))+".c"); ok {
		t.Fatal("invalid json must be rejected")
	}
	if _, ok := (devIdentity{}).UserID(context.Background(), jwt(`{}`)); ok {
		t.Fatal("claims with no user_id/sub must be rejected")
	}
	if id, ok := (devIdentity{}).UserID(context.Background(), jwt(`{"user_id":"coach"}`)); !ok || id != "coach" {
		t.Fatalf("coach identity = %q, %v", id, ok)
	}
	if id, ok := (devIdentity{}).UserID(context.Background(), jwt(`{"sub":"parent"}`)); !ok || id != "parent" {
		t.Fatalf("parent identity = %q, %v", id, ok)
	}
}

func TestMain_SuccessDefaultAddr(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	t.Setenv("GAMEBOARD_ADDR", "")
	t.Setenv("GAMEBOARD_STATIC_DIR", "")

	oldListen := listenAndServe
	var listenedAddr string
	listenAndServe = func(addr string, _ http.Handler) error {
		listenedAddr = addr
		return nil
	}
	defer func() { listenAndServe = oldListen }()

	main()

	if listenedAddr != ":8080" {
		t.Errorf("expected :8080, got %q", listenedAddr)
	}
}

func TestMain_SuccessCustomAddr(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	t.Setenv("GAMEBOARD_ADDR", ":9999")
	t.Setenv("GAMEBOARD_STATIC_DIR", "")

	oldListen := listenAndServe
	var listenedAddr string
	listenAndServe = func(addr string, _ http.Handler) error {
		listenedAddr = addr
		return nil
	}
	defer func() { listenAndServe = oldListen }()

	main()

	if listenedAddr != ":9999" {
		t.Errorf("expected :9999, got %q", listenedAddr)
	}
}

func TestMain_NewServerErr(t *testing.T) {
	oldNewServer := newServerFunc
	oldLogFatalf := logFatalf
	newServerFunc = func(_ context.Context, _ string) (*http.ServeMux, func(), error) {
		return nil, func() {}, errors.New("server init failure")
	}
	var fatalMsg string
	logFatalf = func(format string, v ...any) {
		fatalMsg = fmt.Sprintf(format, v...)
	}
	defer func() {
		newServerFunc = oldNewServer
		logFatalf = oldLogFatalf
	}()

	main()

	if fatalMsg == "" {
		t.Fatal("expected log.Fatalf on newServer failure")
	}
}

func TestMain_ListenAndServeErr(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	t.Setenv("GAMEBOARD_ADDR", ":8080")

	oldListen := listenAndServe
	oldLogFatalf := logFatalf
	listenAndServe = func(_ string, _ http.Handler) error {
		return errors.New("listen failure")
	}
	var fatalMsg string
	logFatalf = func(format string, v ...any) {
		fatalMsg = fmt.Sprintf(format, v...)
	}
	defer func() {
		listenAndServe = oldListen
		logFatalf = oldLogFatalf
	}()

	main()

	if fatalMsg == "" {
		t.Fatal("expected log.Fatalf on listen failure")
	}
}
