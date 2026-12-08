package main

// EZ Chat comes in two editions. The full one is what EZGG Live ships. Lite
// (go build -tags lite) is only chat and events, for streamers who have their
// own alerts: the chat dock, the chat overlay, showing one message on stream,
// EZ Events and the event box colors. No alerts, goals or screens.
//
// Lite is allow-only: liteAllowed lists what it serves and everything else is
// turned away, so anything added to EZ Chat later stays out of Lite until it's
// put on that list on purpose. The dock asks GET /api/edition and, in Lite,
// shows only the settings cards marked data-lite.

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

// liteAllowed reports whether EZ Chat Lite serves this request. Add to it
// only chat and events features, never alerts.
func liteAllowed(method, path string) bool {
	switch path {
	// pages: chat dock, chat overlay, one message on stream, EZ Events
	case "/", "/index.html", "/overlay", "/overlay.html", "/highlight", "/highlight.html",
		"/tracker", "/tracker.html", "/chat.js", "/chat.css", "/ez-mark.png",
		// live chat and events to the pages
		"/live", "/events",
		// settings, platform logins, update notice, error reports
		"/api/config", "/api/version", "/api/update/open", "/api/client-error",
		// overlay settings (fade, event box color) and the highlighted message
		"/api/overlay", "/api/highlight",
		// EZ Events: list, tick off, clear (no replays: they show alerts)
		"/api/events", "/api/events/seen", "/api/events/clear",
		// EZGG Live's setup wizard (the plugin build turns it away anyway)
		"/setup", "/setup.html", "/setup.js":
		return true
	case "/api/alert-style":
		return method == http.MethodGet // colors for the highlighted message
	}
	for _, p := range []string{"/icons/", "/api/twitch", "/api/setup"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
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
		if lite && !liteAllowed(r.Method, r.URL.Path) {
			http.Error(w, "Not part of EZ Chat Lite (chat and events only).", http.StatusNotFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}
