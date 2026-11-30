package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"marcador-asistencia/config"
)

func TestClientSendsRequiredHeaders(t *testing.T) {
	var gotClient, gotVersion, gotAccept, gotAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotClient = r.Header.Get("X-App-Client")
		gotVersion = r.Header.Get("X-App-Version")
		gotAccept = r.Header.Get("Accept")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": 1})
	}))
	defer srv.Close()

	settings := config.Load()
	settings.APIBaseURL = srv.URL
	client := NewClient(settings)

	if _, err := client.MisMarcacionesHoy("tok_123"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotClient != "rshco_desktop_v1" {
		t.Fatalf("expected X-App-Client=rshco_desktop_v1, got %q", gotClient)
	}
	if gotVersion != "1.0.0" {
		t.Fatalf("expected X-App-Version=1.0.0, got %q", gotVersion)
	}
	if gotAccept != "application/json" {
		t.Fatalf("expected Accept=application/json, got %q", gotAccept)
	}
	if gotAuth != "Bearer tok_123" {
		t.Fatalf("expected Authorization='Bearer tok_123', got %q", gotAuth)
	}
}
