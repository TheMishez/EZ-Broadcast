package main

// Update notifications: EZ Chat knows which EZGG Live version it came with
// (set at build time) and checks GitHub for a newer release.

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// version is set by the build: -ldflags "-X main.version=0.1.4". Dev builds don't check.
var version = "0.0.0-dev"

func releasesAPI() string {
	return "https://api.github.com/repos/" + releasesRepo() + "/releases/latest"
}
func releasesPage() string { return "https://github.com/" + releasesRepo() + "/releases/latest" }

// UpdateInfo is what the dock shows.
type UpdateInfo struct {
	Product string `json:"product"`          // "EZGG Live", "EZGG Multi-Stream Chat", …
	Version string `json:"version"`          // this install
	Latest  string `json:"latest,omitempty"` // newest release, if newer than this one
	Notes   string `json:"notes,omitempty"`  // the release's page
}

type updater struct {
	mu       sync.Mutex
	latest   string
	download string // installer URL (or the release page)
	notes    string
}

// newerVersion reports whether a (like "0.1.10") is newer than b. Anything that
// isn't plain numbers (e.g. "0.0.0-dev") is never newer.
func newerVersion(a, b string) bool {
	pa, oka := parseVersion(a)
	pb, okb := parseVersion(b)
	if !oka || !okb {
		return false
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// check asks GitHub for the latest release.
func (u *updater) check(ctx context.Context, api string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", api, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "EZ-Chat")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var rel struct {
		Tag    string `json:"tag_name"`
		URL    string `json:"html_url"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return err
	}
	download := releasesPage()
	repoURL := "https://github.com/" + releasesRepo() + "/"
	for _, a := range rel.Assets {
		n := strings.ToLower(a.Name)
		if strings.HasPrefix(n, installerPrefix()) && strings.HasSuffix(n, ".exe") &&
			strings.HasPrefix(a.URL, repoURL+"releases/download/") {
			download = a.URL
		}
	}
	u.mu.Lock()
	u.latest = strings.TrimPrefix(rel.Tag, "v")
	u.download = download
	if strings.HasPrefix(rel.URL, repoURL) {
		u.notes = rel.URL
	} else {
		u.notes = releasesPage()
	}
	u.mu.Unlock()
	return nil
}

// loop checks at start and then every 6 hours.
func (u *updater) loop(ctx context.Context) {
	if _, ok := parseVersion(version); !ok {
		return // dev build
	}
	for {
		if err := u.check(ctx, releasesAPI()); err != nil {
			log.Printf("update check: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}

func (u *updater) info() UpdateInfo {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := UpdateInfo{Product: productName(), Version: version}
	if newerVersion(u.latest, version) {
		out.Latest, out.Notes = u.latest, u.notes
	}
	return out
}

func addUpdateRoutes(mux *http.ServeMux, app *App) {
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(app.updates.info())
	})
	// Opens the new installer in the user's browser (the dock itself is inside
	// OBS). Only ever the URL GitHub gave us, never one from the request.
	mux.HandleFunc("POST /api/update/open", func(w http.ResponseWriter, r *http.Request) {
		app.updates.mu.Lock()
		url := app.updates.download
		app.updates.mu.Unlock()
		if url == "" {
			url = releasesPage()
		}
		if err := openBrowser(url); err != nil {
			http.Error(w, "couldn't open the browser", 500)
			return
		}
		w.WriteHeader(204)
	})
}
