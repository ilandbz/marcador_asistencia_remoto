package config

import (
	"os"
	"strings"
	"time"
)

const (
	DefaultAPIBaseURL       = "https://asistencia.macrocompany.net.pe/api"
	DefaultAppClient        = "rshco_desktop_v1"
	DefaultAppVersion       = "1.0.0"
	DefaultDesktopAPISecret = "rshco_teletrabajo_secret_sign_2026_key"
	DefaultGitHubRepo       = "ilandbz/marcador_asistencia_remoto"
	DefaultListenAddr       = "127.0.0.1:8765"
)

type Settings struct {
	APIBaseURL       string
	AppClient        string
	AppVersion       string
	DesktopAPISecret string
	GitHubRepo       string
	ListenAddr       string
	HTTPTimeout      time.Duration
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

	desktopSecret := strings.TrimSpace(os.Getenv("DESKTOP_API_SECRET"))
	if desktopSecret == "" {
		desktopSecret = DefaultDesktopAPISecret
	}

	githubRepo := strings.TrimSpace(os.Getenv("GITHUB_REPO"))
	if githubRepo == "" {
		githubRepo = DefaultGitHubRepo
	}

	listenAddr := strings.TrimSpace(os.Getenv("LISTEN_ADDR"))
	if listenAddr == "" {
		listenAddr = DefaultListenAddr
	}

	return Settings{
		APIBaseURL:       apiURL,
		AppClient:        appClient,
		AppVersion:       appVersion,
		DesktopAPISecret: desktopSecret,
		GitHubRepo:       githubRepo,
		ListenAddr:       listenAddr,
		HTTPTimeout:      15 * time.Second,
	}
}
