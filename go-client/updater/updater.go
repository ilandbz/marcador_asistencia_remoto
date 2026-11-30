package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type UpdateInfo struct {
	Available      bool   `json:"available"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	DownloadURL    string `json:"download_url,omitempty"`
	ReleaseURL     string `json:"release_url,omitempty"`
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CleanupOldBinary removes leftover .old executable created during a self-update.
func CleanupOldBinary() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exePath + ".old")
	_ = os.Remove(exePath + ".new")
}

// IsNewerVersion returns true when latest > current using numeric semver parts.
func IsNewerVersion(latest, current string) bool {
	lParts := parseVersion(latest)
	cParts := parseVersion(current)
	maxLen := len(lParts)
	if len(cParts) > maxLen {
		maxLen = len(cParts)
	}
	for i := 0; i < maxLen; i++ {
		var l, c int
		if i < len(lParts) {
			l = lParts[i]
		}
		if i < len(cParts) {
			c = cParts[i]
		}
		if l > c {
			return true
		}
		if l < c {
			return false
		}
	}
	return false
}

func parseVersion(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.ToLower(v), "v")
	if idx := strings.IndexAny(v, "+-"); idx >= 0 {
		v = v[:idx]
	}
	if v == "" {
		return []int{0}
	}
	raw := strings.Split(v, ".")
	parts := make([]int, 0, len(raw))
	for _, p := range raw {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			n = 0
		}
		parts = append(parts, n)
	}
	return parts
}

// CheckLatest queries GitHub Releases for a newer version without failing loudly.
func CheckLatest(currentVersion, repo string) UpdateInfo {
	info := UpdateInfo{
		Available:      false,
		CurrentVersion: currentVersion,
		LatestVersion:  currentVersion,
	}
	if strings.TrimSpace(repo) == "" {
		return info
	}

	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return info
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MarcadorAsistencia/"+currentVersion)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return info
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return info
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return info
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if latest == "" || !IsNewerVersion(latest, currentVersion) {
		return info
	}

	var exeURL string
	for _, a := range rel.Assets {
		lower := strings.ToLower(a.Name)
		if lower == "marcadorasistencia.exe" {
			exeURL = a.BrowserDownloadURL
			break
		}
		if exeURL == "" && strings.HasSuffix(lower, ".exe") {
			exeURL = a.BrowserDownloadURL
		}
	}

	info.Available = true
	info.LatestVersion = latest
	info.DownloadURL = exeURL
	info.ReleaseURL = rel.HTMLURL
	return info
}

// ApplyUpdate downloads the new .exe, swaps it in place on Windows, and restarts.
func ApplyUpdate(downloadURL string, onShutdown func()) error {
	if strings.TrimSpace(downloadURL) == "" {
		return errors.New("no hay enlace de descarga directa del ejecutable")
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return err
	}

	if strings.Contains(strings.ToLower(exePath), "go-build") {
		return errors.New("estás ejecutando en modo desarrollo (go run); descarga la actualización manualmente o usa MarcadorAsistencia.exe")
	}

	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MarcadorAsistencia-Updater")

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("error descargando actualización: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("el servidor respondió HTTP %d al descargar", resp.StatusCode)
	}

	newPath := exePath + ".new"
	oldPath := exePath + ".old"

	f, err := os.OpenFile(newPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("no se pudo escribir archivo temporal: %w", err)
	}

	written, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("error guardando actualización: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(newPath)
		return closeErr
	}

	if written < 100*1024 || !hasPEHeader(newPath) {
		_ = os.Remove(newPath)
		return errors.New("el archivo descargado no es un ejecutable Windows válido")
	}

	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("no se pudo reemplazar el ejecutable actual: %w", err)
	}

	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		return fmt.Errorf("no se pudo activar la nueva versión: %w", err)
	}

	cmd := exec.Command(exePath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("actualizado, pero no se pudo reiniciar automáticamente: %w", err)
	}

	if onShutdown != nil {
		go onShutdown()
	}
	return nil
}

func hasPEHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return false
	}
	return magic[0] == 'M' && magic[1] == 'Z'
}
