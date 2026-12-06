package main

// EZ screens: full-screen Starting Soon / Be Right Back / Ending pages (with a
// countdown and EZGGco.com at the bottom) and an animated EZ background, for
// the ready-made scenes.

import (
	"cmp"
	"encoding/json"
	"net/http"
	"strings"
)

// ScreenConfig is one screen's text ("" = the defaults) and countdown.
type ScreenConfig struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Minutes  *int   `json:"minutes"` // countdown from when the scene is shown; 0 = none
}

type ScreensConfig struct {
	Starting ScreenConfig `json:"starting"`
	BRB      ScreenConfig `json:"brb"`
	Ending   ScreenConfig `json:"ending"`
	Extra    string       `json:"extra"` // the line at the bottom ("" = EZGGco.com)
}

func screenDefaults(c ScreenConfig, title, sub string, minutes int) ScreenConfig {
	if strings.TrimSpace(c.Title) == "" {
		c.Title = title
	}
	if strings.TrimSpace(c.Subtitle) == "" {
		c.Subtitle = sub
	}
	if c.Minutes == nil || *c.Minutes < 0 || *c.Minutes > 180 {
		c.Minutes = &minutes
	}
	return c
}

func addScreenRoutes(mux *http.ServeMux, app *App) {
	mux.HandleFunc("GET /api/screens", func(w http.ResponseWriter, r *http.Request) {
		s := app.config().Screens
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"starting": screenDefaults(s.Starting, "Starting Soon", "Grab a drink, we're about to go live", 5),
			"brb":      screenDefaults(s.BRB, "Be Right Back", "Don't go anywhere", 5),
			"ending":   screenDefaults(s.Ending, "Thanks for Watching", "See you next stream", 0),
			"extra":    cmp.Or(strings.TrimSpace(s.Extra), "EZGGco.com"),
		})
	})
}
