package main

// The dock's "Log in with Twitch" card.

import (
	"encoding/json"
	"net/http"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/connectors"
)

func addTwitchRoutes(mux *http.ServeMux, app *App) {
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/twitch", func(w http.ResponseWriter, r *http.Request) {
		if app.twitch == nil {
			reply(w, connectors.TwitchAuthStatus{})
			return
		}
		reply(w, app.twitch.Status())
	})
	// Starts a login: returns the code and opens twitch.tv/activate in the browser.
	mux.HandleFunc("POST /api/twitch/login", func(w http.ResponseWriter, r *http.Request) {
		if app.twitch == nil {
			http.Error(w, "not available", 503)
			return
		}
		dc, err := app.twitch.Start()
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		_ = openBrowser(dc.URI)
		reply(w, app.twitch.Status())
	})
	mux.HandleFunc("POST /api/twitch/cancel", func(w http.ResponseWriter, r *http.Request) {
		if app.twitch != nil {
			app.twitch.Cancel()
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /api/twitch/logout", func(w http.ResponseWriter, r *http.Request) {
		if app.twitch != nil {
			app.twitch.Logout()
		}
		w.WriteHeader(204)
	})
}
