package main

// Events: every follow, sub, gift, donation and raid from every platform, for
// the dock's Events tab and the EZ Events tracker (/tracker). They're kept in
// events.json next to ez-chat.json, so closing OBS doesn't lose who subbed,
// and each one stays "new" until you tick it off. Events can be replayed on stream.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

const maxEvents = 1000

// storedEvent is an event plus its place in the log and whether you've seen it.
type storedEvent struct {
	chat.Message
	Seq  int64 `json:"seq"`
	Seen bool  `json:"seen"`
}

type eventFile struct {
	Next   int64         `json:"next"`
	Events []storedEvent `json:"events"` // oldest first
}

func (a *App) eventsPath() string { return filepath.Join(filepath.Dir(a.cfgPath), "events.json") }

func (a *App) loadEvents() {
	a.eventMu.Lock()
	defer a.eventMu.Unlock()
	var f eventFile
	if b, err := os.ReadFile(a.eventsPath()); err == nil {
		if err := json.Unmarshal(b, &f); err != nil {
			log.Printf("events: %v", err)
		}
	}
	a.events, a.eventSeq = f.Events, f.Next
	for _, e := range a.events {
		a.eventSeq = max(a.eventSeq, e.Seq+1)
	}
}

// saveEventsLocked writes the log; eventMu must be held.
func (a *App) saveEventsLocked() {
	b, _ := json.Marshal(eventFile{Next: a.eventSeq, Events: a.events})
	tmp := a.eventsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		err = os.Rename(tmp, a.eventsPath())
		if err != nil {
			log.Printf("events: %v", err)
		}
	} else {
		log.Printf("events: %v", err)
	}
}

// eventsChanged tells the dock and the tracker to reload the list.
func (a *App) eventsChanged() { a.hub.Broadcast(chat.Event{Type: "events"}) }

func (a *App) recordEvent(m chat.Message) {
	if m.Alert == "" || m.Alert == "none" {
		return
	}
	a.eventMu.Lock()
	a.events = append(a.events, storedEvent{Message: m, Seq: a.eventSeq})
	a.eventSeq++
	if len(a.events) > maxEvents {
		a.events = a.events[len(a.events)-maxEvents:]
	}
	a.saveEventsLocked()
	a.eventMu.Unlock()
	a.eventsChanged()
}

// findEventLocked returns the event with this seq, or nil.
func (a *App) findEventLocked(seq int64) *storedEvent {
	for i := range a.events {
		if a.events[i].Seq == seq {
			return &a.events[i]
		}
	}
	return nil
}

func addEventRoutes(mux *http.ServeMux, app *App) {
	// Newest first.
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		app.eventMu.Lock()
		out := make([]storedEvent, len(app.events))
		unseen := 0
		for i, e := range app.events {
			out[len(out)-1-i] = e
			if !e.Seen {
				unseen++
			}
		}
		app.eventMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"events": out, "unseen": unseen, "viewers": app.hub.Viewers()})
	})
	// Show an event's alert again.
	mux.HandleFunc("POST /api/events/{seq}/replay", func(w http.ResponseWriter, r *http.Request) {
		seq, err := strconv.ParseInt(r.PathValue("seq"), 10, 64)
		app.eventMu.Lock()
		var m chat.Message
		e := app.findEventLocked(seq)
		if err == nil && e != nil {
			m = e.Message
		}
		app.eventMu.Unlock()
		if err != nil || e == nil {
			http.Error(w, "no such event", 404)
			return
		}
		m.ID = "" // the alert box skips IDs it has already shown
		app.hub.Broadcast(chat.Event{Type: "test-alert", Message: &m})
		w.WriteHeader(204)
	})
	// Tick events off: {"seq": 12, "seen": true}, or {"all": true, "seen": true}.
	mux.HandleFunc("POST /api/events/seen", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Seq  *int64 `json:"seq"`
			All  bool   `json:"all"`
			Seen bool   `json:"seen"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil || (req.Seq == nil && !req.All) {
			http.Error(w, "bad request", 400)
			return
		}
		app.eventMu.Lock()
		found := req.All
		for i := range app.events {
			if req.All || app.events[i].Seq == *req.Seq {
				app.events[i].Seen = req.Seen
				found = true
			}
		}
		if found {
			app.saveEventsLocked()
		}
		app.eventMu.Unlock()
		if !found {
			http.Error(w, "no such event", 404)
			return
		}
		app.eventsChanged()
		w.WriteHeader(204)
	})
	// Empty the list (the tracker asks first).
	mux.HandleFunc("POST /api/events/clear", func(w http.ResponseWriter, r *http.Request) {
		app.eventMu.Lock()
		app.events = nil
		app.saveEventsLocked()
		app.eventMu.Unlock()
		app.eventsChanged()
		w.WriteHeader(204)
	})
}
