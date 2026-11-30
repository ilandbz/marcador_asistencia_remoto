package server

import (
	"embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"marcador-asistencia/api"
	"marcador-asistencia/config"
	"marcador-asistencia/storage"
)

//go:embed testdata_dummy
var dummyFS embed.FS

func TestStatusEndpoint(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	settings := config.Load()
	srv := New(settings, api.NewClient(settings), storage.NewTokenStore(), dummyFS, nil)

	req := httptest.NewRequest(http.MethodGet, "/local/status", nil)
	rec := httptest.NewRecorder()
	srv.handleStatus(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["authenticated"] != false {
		t.Fatalf("expected authenticated=false, got %v", body["authenticated"])
	}
	code, _ := body["device_code"].(string)
	if !strings.Contains(code, "|") {
		t.Fatalf("expected device_code with |, got %q", code)
	}
}
