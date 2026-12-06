package main

// The dock's Events tab: recent subs, gifts, donations and raids from every
// platform, plus the combined viewer count. Events can be replayed on stream.

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

const maxEvents = 100

func (a *App) recordEvent(m chat.Message) {
	if m.Alert == "" || m.Alert == "none" {
		return
	}
	a.eventMu.Lock()
	a.events = append(a.events, m)
	if len(a.events) > maxEvents {
		a.events = a.events[len(a.events)-maxEvents:]
	}
	a.eventMu.Unlock()
}

func addEventRoutes(mux *http.ServeMux, app *App) {
	// Newest first.
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		app.eventMu.Lock()
		out := make([]chat.Message, len(app.events))
		for i, m := range app.events {
			out[len(out)-1-i] = m
		}
		app.eventMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"events": out, "viewers": app.hub.Viewers()})
	})
	// Show an event's alert again (index into GET /api/events, 0 = newest).
	mux.HandleFunc("POST /api/events/{n}/replay", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.PathValue("n"))
		app.eventMu.Lock()
		var m chat.Message
		ok := err == nil && n >= 0 && n < len(app.events)
		if ok {
			m = app.events[len(app.events)-1-n]
		}
		app.eventMu.Unlock()
		if !ok {
			http.Error(w, "no such event", 404)
			return
		}
		m.ID = "" // the alert box skips IDs it has already shown
		app.hub.Broadcast(chat.Event{Type: "test-alert", Message: &m})
		w.WriteHeader(204)
	})
}
