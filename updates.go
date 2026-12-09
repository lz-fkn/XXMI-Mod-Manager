//go:build windows && amd64

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed wails.json
var wailsConfig []byte

const updateRepo = "lz-fkn/XXMI-Mod-Manager"

const (
	updateStatusIdle        int64 = -999
	updateStatusFetching    int64 = -1
	updateStatusDownloading int64 = -2
	updateStatusPreparing   int64 = 999
)

var (
	currentAppVersion = readAppVersion()
	latestReleaseURL  = fmt.Sprintf(
		"https://api.github.com/repos/%s/releases/latest",
		updateRepo,
	)
	updateInstallStatus int64 = updateStatusIdle
)

type UpdateInfo struct {
	UpdateAvailable bool   `json:"update_available"`
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	Name            string `json:"name"`
	Body            string `json:"body"`
	URL             string `json:"url"`
	DownloadURL     string `json:"download_url"`
	PublishedAt     string `json:"published_at"`
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func readAppVersion() string {
	var config struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}

	if err := json.Unmarshal(wailsConfig, &config); err == nil {
		if version := normalizeVersion(config.Info.ProductVersion); version != "" {
			return version
		}
	}

	return "0.0.0"
}

func normalizeVersion(version string) string {
	version = strings.TrimSpace(version)
	version = strings.TrimPrefix(version, "v")
	version = strings.TrimPrefix(version, "V")

	if idx := strings.IndexAny(version, "-+"); idx >= 0 {
		version = version[:idx]
	}

	for _, part := range strings.Split(version, ".") {
		if _, err := strconv.Atoi(part); err != nil {
			return ""
		}
	}

	return version
}

func compareVersions(a, b string) int {
	partsA := strings.Split(normalizeVersion(a), ".")
	partsB := strings.Split(normalizeVersion(b), ".")

	for i := 0; i < 3; i++ {
		var left, right int
		if i < len(partsA) {
			left, _ = strconv.Atoi(partsA[i])
		}
		if i < len(partsB) {
			right, _ = strconv.Atoi(partsB[i])
		}

		if left > right {
			return 1
		}
		if left < right {
			return -1
		}
	}

	return 0
}

func fetchLatestRelease() (UpdateInfo, error) {
	client := &http.Client{Timeout: 15 * time.Second}

	req, err := http.NewRequest(http.MethodGet, latestReleaseURL, nil)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("could not build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "XXMI-Mod-Manager/"+currentAppVersion)

	resp, err := client.Do(req)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("github returned %s", resp.Status)
	}

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return UpdateInfo{}, fmt.Errorf("could not decode response: %w", err)
	}

	latestVersion := normalizeVersion(release.TagName)
	if latestVersion == "" {
		return UpdateInfo{}, fmt.Errorf("release has no usable version tag")
	}

	name := strings.TrimSpace(release.Name)
	if name == "" {
		name = release.TagName
	}

	downloadURL := ""
	for _, asset := range release.Assets {
		if strings.HasSuffix(strings.ToLower(asset.Name), ".exe") {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}
	if downloadURL == "" && len(release.Assets) > 0 {
		downloadURL = release.Assets[0].BrowserDownloadURL
	}

	return UpdateInfo{
		UpdateAvailable: compareVersions(latestVersion, currentAppVersion) > 0,
		CurrentVersion:  currentAppVersion,
		LatestVersion:   latestVersion,
		Name:            name,
		Body:            release.Body,
		URL:             release.HTMLURL,
		DownloadURL:     downloadURL,
		PublishedAt:     release.PublishedAt,
	}, nil
}

func (a *App) GetAppVersion() string {
	return currentAppVersion
}

func (a *App) CheckForUpdate() string {
	info, err := fetchLatestRelease()
	if err != nil {
		return fmt.Sprintf("[update] %v", err)
	}

	payload, err := json.Marshal(info)
	if err != nil {
		return fmt.Sprintf("[update] could not encode result: %v", err)
	}

	return string(payload)
}

func (a *App) UpdateInstallStatus() int {
	return int(atomic.LoadInt64(&updateInstallStatus))
}

func (a *App) InstallUpdate() string {
	atomic.StoreInt64(&updateInstallStatus, updateStatusFetching)
	defer atomic.StoreInt64(&updateInstallStatus, updateStatusIdle)

	info, err := fetchLatestRelease()
	if err != nil {
		return fmt.Sprintf("[update] %v", err)
	}
	if !info.UpdateAvailable {
		return "[update] already running the latest version"
	}
	if info.DownloadURL == "" {
		return "[update] release has no downloadable file"
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Sprintf("[update] could not locate executable: %v", err)
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return fmt.Sprintf("[update] could not resolve executable path: %v", err)
	}

	updatePath := exePath + ".update.exe"
	_ = os.Remove(updatePath)

	atomic.StoreInt64(&updateInstallStatus, updateStatusDownloading)
	if err := downloadUpdateFile(info.DownloadURL, updatePath); err != nil {
		_ = os.Remove(updatePath)
		return fmt.Sprintf("[update] %v", err)
	}

	if err := validateExecutable(updatePath); err != nil {
		_ = os.Remove(updatePath)
		return fmt.Sprintf("[update] %v", err)
	}

	atomic.StoreInt64(&updateInstallStatus, updateStatusPreparing)
	return "ok"
}

func (a *App) RestartAndApplyUpdate() string {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Sprintf("[update] could not locate executable: %v", err)
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return fmt.Sprintf("[update] could not resolve executable path: %v", err)
	}

	updatePath := exePath + ".update.exe"
	if _, err := os.Stat(updatePath); err != nil {
		return "[update] no downloaded update is ready"
	}

	oldPath := exePath + ".old"
	_ = removeWithRetry(oldPath)

	if err := renameWithRetry(exePath, oldPath); err != nil {
		return fmt.Sprintf("[update] could not move the current executable: %v", err)
	}

	if err := renameWithRetry(updatePath, exePath); err != nil {
		_ = renameWithRetry(oldPath, exePath)
		return fmt.Sprintf("[update] could not install the new executable: %v", err)
	}

	cmd := exec.Command(exePath, os.Args[1:]...)
	if wd, err := os.Getwd(); err == nil {
		cmd.Dir = wd
	}

	if err := cmd.Start(); err != nil {
		_ = removeWithRetry(exePath)
		_ = renameWithRetry(oldPath, exePath)
		return fmt.Sprintf("[update] could not restart the app: %v", err)
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		runtime.Quit(a.ctx)
	}()

	return "ok"
}

func downloadUpdateFile(url, dest string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("could not build download request: %w", err)
	}
	req.Header.Set("User-Agent", "XXMI-Mod-Manager/"+currentAppVersion)

	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned %s", resp.Status)
	}

	file, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("could not create update file: %w", err)
	}

	ok := false
	defer func() {
		if !ok {
			file.Close()
			os.Remove(dest)
		}
	}()

	total := resp.ContentLength
	buffer := make([]byte, 64*1024)
	var written int64

	for {
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			if _, writeErr := file.Write(buffer[:n]); writeErr != nil {
				return fmt.Errorf("could not write update file: %w", writeErr)
			}
			written += int64(n)

			if total > 0 {
				progress := written * 100 / total
				if progress > 100 {
					progress = 100
				}
				atomic.StoreInt64(&updateInstallStatus, progress)
			} else {
				atomic.StoreInt64(&updateInstallStatus, updateStatusDownloading)
			}
		}

		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("download interrupted: %w", readErr)
		}
	}

	if err := file.Sync(); err != nil {
		return fmt.Errorf("could not flush update file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("could not close update file: %w", err)
	}
	ok = true

	if written == 0 {
		return fmt.Errorf("downloaded update is empty")
	}

	return nil
}

func validateExecutable(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("could not read downloaded update: %w", err)
	}
	defer file.Close()

	header := make([]byte, 2)
	if _, err := io.ReadFull(file, header); err != nil {
		return fmt.Errorf("downloaded update is too small")
	}
	if header[0] != 'M' || header[1] != 'Z' {
		return fmt.Errorf("downloaded update is not a Windows executable")
	}

	return nil
}

func renameWithRetry(src, dst string) error {
	var lastErr error
	for attempt := 0; attempt < 30; attempt++ {
		if err := os.Rename(src, dst); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(150 * time.Millisecond)
	}
	return lastErr
}

func removeWithRetry(path string) error {
	var lastErr error
	for attempt := 0; attempt < 10; attempt++ {
		err := os.Remove(path)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		lastErr = err
		time.Sleep(150 * time.Millisecond)
	}
	return lastErr
}

func cleanupUpdateArtifacts() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return
	}

	artifacts := []string{exePath + ".old", exePath + ".update.exe"}

	go func() {
		for attempt := 0; attempt < 30; attempt++ {
			pending := false
			for _, path := range artifacts {
				if _, err := os.Stat(path); err != nil {
					continue
				}
				if err := os.Remove(path); err != nil {
					pending = true
				}
			}
			if !pending {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	}()
}
