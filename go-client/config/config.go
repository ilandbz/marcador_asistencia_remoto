package config

import (
	"os"
	"strings"
	"time"
)

const (
	DefaultAPIBaseURL = "https://asistencia.macrocompany.net.pe/api"
	DefaultAppClient  = "rshco_desktop_v1"
	DefaultAppVersion = "1.0.0"
	DefaultListenAddr = "127.0.0.1:8765"
)

type Settings struct {
	APIBaseURL  string
	AppClient   string
	AppVersion  string
	ListenAddr  string
	HTTPTimeout time.Duration
}

func Load() Settings {
	apiURL := strings.TrimSpace(os.Getenv("API_BASE_URL"))
	if apiURL == "" {
		apiURL = DefaultAPIBaseURL
	}
	apiURL = strings.TrimRight(apiURL, "/")

	appClient := strings.TrimSpace(os.Getenv("APP_CLIENT"))
	if appClient == "" {
		appClient = DefaultAppClient
	}

	appVersion := strings.TrimSpace(os.Getenv("APP_VERSION"))
	if appVersion == "" {
		appVersion = DefaultAppVersion
	}

	listenAddr := strings.TrimSpace(os.Getenv("LISTEN_ADDR"))
	if listenAddr == "" {
		listenAddr = DefaultListenAddr
	}

	return Settings{
		APIBaseURL:  apiURL,
		AppClient:   appClient,
		AppVersion:  appVersion,
		ListenAddr:  listenAddr,
		HTTPTimeout: 15 * time.Second,
	}
}
