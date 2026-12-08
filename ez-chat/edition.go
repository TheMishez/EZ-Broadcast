package main

// EZ Chat comes in two editions. The full one is what EZGG Live ships; Lite
// (go build -tags lite) keeps chat, the overlay, EZ Events and the event box
// colors but has no on-stream alert box: no alerts page, test alerts, replays,
// alert pictures or sounds. The dock asks GET /api/edition and hides what Lite
// doesn't have.

import (
	"encoding/json"
	"net/http"
	"strings"
)

func editionName() string {
	if lite {
		return "lite"
	}
	return "full"
}

// fullOnly reports whether a path belongs to the on-stream alerts. The alert
// colors (GET /api/alert-style) stay: goal bars and screens use them too.
func fullOnly(path string) bool {
	switch path {
	case "/alerts", "/alerts.html", "/api/test-alert", "/api/alert-pack":
		return true
	}
	for _, p := range []string{"/api/sounds/", "/sounds/", "/sfx/", "/api/alert-media/", "/alert-media/", "/api/alert-image", "/alert-image"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return strings.HasPrefix(path, "/api/events/") && strings.HasSuffix(path, "/replay")
}

// withEdition answers GET /api/edition and, in Lite, turns away the alert
// pages and APIs.
func withEdition(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/edition" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(map[string]string{"edition": editionName(), "product": product})
			return
		}
		if pluginBuild() && (r.URL.Path == "/setup" || r.URL.Path == "/setup.html" || strings.HasPrefix(r.URL.Path, "/api/setup")) {
			http.Error(w, "The stream setup wizard is part of EZGG Live.", http.StatusNotFound)
			return
		}
		if lite && fullOnly(r.URL.Path) {
			http.Error(w, "On-stream alerts aren't part of EZ Chat Lite.", http.StatusNotFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}
