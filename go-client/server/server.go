package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"marcador-asistencia/api"
	"marcador-asistencia/config"
	"marcador-asistencia/device"
	"marcador-asistencia/storage"
	"marcador-asistencia/updater"
)

type Server struct {
	settings   config.Settings
	api        *api.Client
	store      *storage.TokenStore
	deviceCode string
	webFS      embed.FS
	onShutdown func()
}

func New(settings config.Settings, apiClient *api.Client, store *storage.TokenStore, webFS embed.FS, onShutdown func()) *Server {
	return &Server{
		settings:   settings,
		api:        apiClient,
		store:      store,
		deviceCode: device.BuildDeviceCode(),
		webFS:      webFS,
		onShutdown: onShutdown,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/local/status", s.handleStatus)
	mux.HandleFunc("/local/login", s.handleLogin)
	mux.HandleFunc("/local/logout", s.handleLogout)
	mux.HandleFunc("/local/hoy", s.handleHoy)
	mux.HandleFunc("/local/marcar", s.handleMarcar)
	mux.HandleFunc("/local/shutdown", s.handleShutdown)
	mux.HandleFunc("/local/update/check", s.handleUpdateCheck)
	mux.HandleFunc("/local/update/apply", s.handleUpdateApply)

	sub, err := fs.Sub(s.webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))

	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}

	tok, _ := s.store.Load()
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": tok != nil && tok.Token != "",
		"device_code":   s.deviceCode,
		"api_base_url":  s.settings.APIBaseURL,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}

	var body struct {
		DNI      string `json:"dni"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"mensaje": "JSON inválido"})
		return
	}
	if body.DNI == "" || body.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"mensaje": "Ingrese DNI y contraseña"})
		return
	}

	data, err := s.api.Login(body.DNI, body.Password)
	if err != nil {
		s.writeUpstreamError(w, err)
		return
	}

	token, _ := data["token"].(string)
	if token == "" {
		writeJSON(w, http.StatusBadGateway, map[string]any{"mensaje": "El servidor no devolvió un token válido"})
		return
	}

	userRaw, _ := json.Marshal(data["user"])
	if err := s.store.Save(storage.TokenData{
		Token: token,
		User:  userRaw,
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"mensaje": "No se pudo guardar el token local"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   1,
		"user": data["user"],
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}

	tok, _ := s.store.Load()
	if tok != nil && tok.Token != "" {
		_, _ = s.api.Logout(tok.Token)
	}
	_ = s.store.Clear()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      1,
		"mensaje": "Sesión cerrada correctamente",
	})
}

func (s *Server) handleHoy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}

	tok, _ := s.store.Load()
	if tok == nil || tok.Token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"mensaje": "No hay sesión activa"})
		return
	}

	data, err := s.api.MisMarcacionesHoy(tok.Token)
	if err != nil {
		s.writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleMarcar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}

	tok, _ := s.store.Load()
	if tok == nil || tok.Token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"mensaje": "No hay sesión activa"})
		return
	}

	var body struct {
		Tipo string `json:"tipo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Tipo != "ENTRADA" && body.Tipo != "SALIDA") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"mensaje": "Tipo de marcación inválido (ENTRADA o SALIDA)"})
		return
	}

	data, err := s.api.RegistrarMarcacion(tok.Token, body.Tipo, s.deviceCode)
	if err != nil {
		s.writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      1,
		"mensaje": "Programa cerrado. Tu sesión permanece guardada.",
	})
	if s.onShutdown != nil {
		go s.onShutdown()
	}
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}
	info := updater.CheckLatest(s.settings.AppVersion, s.settings.GitHubRepo)
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Método no permitido"})
		return
	}

	var body struct {
		DownloadURL string `json:"download_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	dlURL := body.DownloadURL
	releaseURL := ""
	if dlURL == "" {
		info := updater.CheckLatest(s.settings.AppVersion, s.settings.GitHubRepo)
		dlURL = info.DownloadURL
		releaseURL = info.ReleaseURL
	}

	if err := updater.ApplyUpdate(dlURL, s.onShutdown); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":          0,
			"mensaje":     err.Error(),
			"release_url": releaseURL,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      1,
		"mensaje": "Actualización instalada. Reiniciando aplicación...",
	})
}

func (s *Server) writeUpstreamError(w http.ResponseWriter, err error) {
	var apiErr *api.ApiError
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == http.StatusUnauthorized {
			_ = s.store.Clear()
		}
		payload := map[string]any{
			"mensaje":     apiErr.Message,
			"device_code": s.deviceCode,
		}
		if payload["mensaje"] == "" {
			payload["mensaje"] = apiErr.Error()
		}
		if apiErr.Data != nil {
			payload["detalle"] = apiErr.Data
		}
		writeJSON(w, apiErr.StatusCode, payload)
		return
	}

	writeJSON(w, http.StatusBadGateway, map[string]any{
		"mensaje": err.Error(),
	})
}
