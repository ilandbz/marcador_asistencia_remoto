package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"marcador-asistencia/config"
)

func verifyLikeLaravel(t *testing.T, r *http.Request, body []byte, secret string) {
	t.Helper()
	ts := r.Header.Get("X-Timestamp")
	nonce := r.Header.Get("X-Nonce")
	sig := r.Header.Get("X-Signature")
	if ts == "" || nonce == "" || sig == "" {
		t.Fatalf("missing signature headers: ts=%q nonce=%q sig=%q", ts, nonce, sig)
	}

	path := "/" + strings.TrimLeft(r.URL.Path, "/")
	canonical := strings.ToUpper(r.Method) + "\n" + path + "\n" + ts + "\n" + nonce + "\n" + string(body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(sig)) {
		t.Fatalf("signature mismatch: expected %s, got %s (canonical=%q)", expected, sig, canonical)
	}
}

func TestClientSendsRequiredHeadersAndValidHMAC(t *testing.T) {
	const secret = "rshco_teletrabajo_secret_sign_2026_key"
	var seenPaths []string
	var seenNonces = map[string]bool{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-App-Client") != "rshco_desktop_v1" {
			t.Fatalf("unexpected X-App-Client: %q", r.Header.Get("X-App-Client"))
		}
		if r.Header.Get("X-App-Version") != "1.0.0" {
			t.Fatalf("unexpected X-App-Version: %q", r.Header.Get("X-App-Version"))
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Fatalf("unexpected Accept: %q", r.Header.Get("Accept"))
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		verifyLikeLaravel(t, r, body, secret)

		nonce := r.Header.Get("X-Nonce")
		if seenNonces[nonce] {
			t.Fatalf("duplicate nonce: %q", nonce)
		}
		seenNonces[nonce] = true
		seenPaths = append(seenPaths, r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": 1, "token": "tok_abc"})
	}))
	defer srv.Close()

	settings := config.Load()
	settings.APIBaseURL = srv.URL + "/api"
	client := NewClient(settings)

	if _, err := client.Login("12345678", "secret"); err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if _, err := client.MisMarcacionesHoy("tok_abc"); err != nil {
		t.Fatalf("hoy failed: %v", err)
	}
	if _, err := client.RegistrarMarcacion("tok_abc", "ENTRADA", "HOST|GUID|hash"); err != nil {
		t.Fatalf("marcar failed: %v", err)
	}

	if len(seenPaths) != 3 {
		t.Fatalf("expected 3 requests, got %d", len(seenPaths))
	}
	if seenPaths[0] != "/api/login" || seenPaths[1] != "/api/mis-marcaciones-hoy" || seenPaths[2] != "/api/registrar-marcacion" {
		t.Fatalf("unexpected paths: %v", seenPaths)
	}
}

func TestClientAutoSyncsClockOffsetFromServerDate(t *testing.T) {
	const secret = "rshco_teletrabajo_secret_sign_2026_key"
	// Simula que el servidor tiene una hora 2 horas adelantada respecto al reloj local
	simulatedServerNow := time.Now().UTC().Add(2 * time.Hour)
	attempts := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		verifyLikeLaravel(t, r, body, secret)

		w.Header().Set("Date", simulatedServerNow.Format(http.TimeFormat))
		w.Header().Set("Content-Type", "application/json")

		ts, _ := strconv.ParseInt(r.Header.Get("X-Timestamp"), 10, 64)
		diff := simulatedServerNow.Unix() - ts
		if diff < 0 {
			diff = -diff
		}
		if diff > 300 {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"message": "Firma digital de escritorio inválida o petición caducada"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": 1, "token": "tok_synced"})
	}))
	defer srv.Close()

	settings := config.Load()
	settings.APIBaseURL = srv.URL + "/api"
	client := NewClient(settings)

	data, err := client.Login("12345678", "secret")
	if err != nil {
		t.Fatalf("expected auto-resync login to succeed, got %v", err)
	}
	if data["token"] != "tok_synced" {
		t.Fatalf("expected tok_synced, got %v", data["token"])
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts (initial + synced retry), got %d", attempts)
	}
}
