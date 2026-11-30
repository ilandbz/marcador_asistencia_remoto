package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"time"

	"marcador-asistencia/api"
	"marcador-asistencia/config"
	"marcador-asistencia/server"
	"marcador-asistencia/storage"
	"marcador-asistencia/updater"
)

//go:embed web/*
var webFS embed.FS

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func isAlreadyRunning(addr string) bool {
	client := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://%s/local/status", addr))
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func main() {
	updater.CleanupOldBinary()

	settings := config.Load()
	url := fmt.Sprintf("http://%s", settings.ListenAddr)

	if isAlreadyRunning(settings.ListenAddr) {
		openBrowser(url)
		return
	}

	ln, err := net.Listen("tcp", settings.ListenAddr)
	if err != nil {
		log.Fatalf("No se pudo iniciar en %s: %v", settings.ListenAddr, err)
	}

	var httpServer *http.Server
	onShutdown := func() {
		time.Sleep(150 * time.Millisecond)
		if httpServer != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = httpServer.Shutdown(ctx)
		}
	}

	store := storage.NewTokenStore()
	apiClient := api.NewClient(settings)
	srv := server.New(settings, apiClient, store, webFS, onShutdown)

	httpServer = &http.Server{
		Handler:      srv.Handler(),
		ReadTimeout:  20 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		time.Sleep(250 * time.Millisecond)
		openBrowser(url)
	}()

	if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Error del servidor local: %v", err)
	}
}
