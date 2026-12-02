package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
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
	settings    config.Settings
	http        *http.Client
	mu          sync.RWMutex
	clockOffset int64 // diferencia en segundos (serverUnix - localUnix)
}

func NewClient(settings config.Settings) *Client {
	return &Client{
		settings: settings,
		http: &http.Client{
			Timeout: settings.HTTPTimeout,
		},
	}
}

func generateNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func signRequest(method, urlPath, timestamp, nonce string, body []byte, secret string) string {
	if urlPath == "" {
		urlPath = "/"
	}
	canonical := strings.ToUpper(method) + "\n" + urlPath + "\n" + timestamp + "\n" + nonce + "\n" + string(body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Client) currentTimestamp() int64 {
	c.mu.RLock()
	offset := c.clockOffset
	c.mu.RUnlock()
	return time.Now().Unix() + offset
}

func (c *Client) syncClockFromResponse(resp *http.Response) (int64, bool) {
	if resp == nil {
		return 0, false
	}
	dateStr := resp.Header.Get("Date")
	if dateStr == "" {
		return 0, false
	}
	t, err := http.ParseTime(dateStr)
	if err != nil {
		return 0, false
	}
	serverUnix := t.Unix()
	c.mu.Lock()
	c.clockOffset = serverUnix - time.Now().Unix()
	c.mu.Unlock()
	return serverUnix, true
}

func (c *Client) doOnce(method, url, token string, bodyBytes []byte) (*http.Response, int64, error) {
	var bodyReader io.Reader
	if bodyBytes != nil {
		bodyReader = bytes.NewReader(bodyBytes)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return nil, 0, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-App-Client", c.settings.AppClient)
	req.Header.Set("X-App-Version", c.settings.AppVersion)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	var sentTS int64
	if c.settings.DesktopAPISecret != "" {
		nonce, err := generateNonce()
		if err != nil {
			return nil, 0, err
		}
		sentTS = c.currentTimestamp()
		tsStr := strconv.FormatInt(sentTS, 10)
		sig := signRequest(req.Method, req.URL.Path, tsStr, nonce, bodyBytes, c.settings.DesktopAPISecret)
		req.Header.Set("X-Timestamp", tsStr)
		req.Header.Set("X-Nonce", nonce)
		req.Header.Set("X-Signature", sig)
	}

	resp, err := c.http.Do(req)
	return resp, sentTS, err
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
	var sentTS int64
	var lastErr error

	// Hasta 3 intentos ante errores de red/timeout (generando nonce y timestamp nuevos por intento)
	delays := []time.Duration{700 * time.Millisecond, 1400 * time.Millisecond}
	for attempt := 0; attempt < 3; attempt++ {
		resp, sentTS, lastErr = c.doOnce(method, url, token, bodyBytes)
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

	// Sincronizar desfase de reloj usando la cabecera Date del servidor.
	// Si el reloj local estaba desfasado (>30s) y el servidor devolvió 401, reintentamos una vez ya sincronizado.
	if serverUnix, ok := c.syncClockFromResponse(resp); ok && resp.StatusCode == http.StatusUnauthorized && c.settings.DesktopAPISecret != "" {
		diff := serverUnix - sentTS
		if diff < 0 {
			diff = -diff
		}
		if diff > 30 {
			_ = resp.Body.Close()
			retryResp, _, retryErr := c.doOnce(method, url, token, bodyBytes)
			if retryErr == nil {
				resp = retryResp
				_, _ = c.syncClockFromResponse(resp)
			} else {
				return nil, fmt.Errorf("error de conexión con el servidor: %w", retryErr)
			}
		}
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
