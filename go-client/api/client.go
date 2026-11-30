package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"marcador-asistencia/config"
)

type ApiError struct {
	StatusCode int
	Message    string
	Data       map[string]any
}

func (e *ApiError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("HTTP %d", e.StatusCode)
}

type Client struct {
	settings config.Settings
	http     *http.Client
}

func NewClient(settings config.Settings) *Client {
	return &Client{
		settings: settings,
		http: &http.Client{
			Timeout: settings.HTTPTimeout,
		},
	}
}

func (c *Client) request(method, path, token string, payload any) (map[string]any, error) {
	url := c.settings.APIBaseURL + path

	var bodyBytes []byte
	if payload != nil {
		var err error
		bodyBytes, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
	}

	var resp *http.Response
	var lastErr error

	// Hasta 3 intentos ante errores de red/timeout (similar a tenacity en Python)
	delays := []time.Duration{700 * time.Millisecond, 1400 * time.Millisecond}
	for attempt := 0; attempt < 3; attempt++ {
		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequest(method, url, bodyReader)
		if err != nil {
			return nil, err
		}

		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-App-Client", c.settings.AppClient)
		req.Header.Set("X-App-Version", c.settings.AppVersion)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}

		resp, lastErr = c.http.Do(req)
		if lastErr == nil {
			break
		}
		if attempt < len(delays) {
			time.Sleep(delays[attempt])
		}
	}
	if lastErr != nil {
		return nil, fmt.Errorf("error de conexión con el servidor: %w", lastErr)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var data map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &data); err != nil {
			data = map[string]any{"raw": string(raw)}
		}
	} else {
		data = map[string]any{}
	}

	if resp.StatusCode >= 400 {
		msg := ""
		if v, ok := data["mensaje"].(string); ok && v != "" {
			msg = v
		} else if v, ok := data["message"].(string); ok && v != "" {
			msg = v
		} else if v, ok := data["error"].(string); ok && v != "" {
			msg = v
		}
		return nil, &ApiError{
			StatusCode: resp.StatusCode,
			Message:    msg,
			Data:       data,
		}
	}

	return data, nil
}

func (c *Client) Login(dni, password string) (map[string]any, error) {
	return c.request("POST", "/login", "", map[string]string{
		"name":     dni,
		"dni":      dni,
		"password": password,
	})
}

func (c *Client) Logout(token string) (map[string]any, error) {
	return c.request("POST", "/logout", token, nil)
}

func (c *Client) RegistrarMarcacion(token, tipo, codigoDispositivo string) (map[string]any, error) {
	return c.request("POST", "/registrar-marcacion", token, map[string]string{
		"tipo":               tipo,
		"codigo_dispositivo": codigoDispositivo,
	})
}

func (c *Client) MisMarcacionesHoy(token string) (map[string]any, error) {
	return c.request("GET", "/mis-marcaciones-hoy", token, nil)
}
