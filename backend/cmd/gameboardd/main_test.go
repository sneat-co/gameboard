package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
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
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/unknown-ui-route", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "gameboard app" {
		t.Fatalf("static fallback = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log('gameboard')" {
		t.Fatalf("static file = %d %q", rec.Code, rec.Body.String())
	}
}

func TestDevIdentity(t *testing.T) {
	jwt := func(claims string) string {
		return fmt.Sprintf("x.%s.y", base64.RawURLEncoding.EncodeToString([]byte(claims)))
	}
	if _, ok := (devIdentity{}).UserID(context.Background(), ""); ok {
		t.Fatal("empty bearer must be rejected")
	}
	if id, ok := (devIdentity{}).UserID(context.Background(), jwt(`{"user_id":"coach"}`)); !ok || id != "coach" {
		t.Fatalf("coach identity = %q, %v", id, ok)
	}
	if id, ok := (devIdentity{}).UserID(context.Background(), jwt(`{"sub":"parent"}`)); !ok || id != "parent" {
		t.Fatalf("parent identity = %q, %v", id, ok)
	}
}
