package main

// The on-stream chat overlay's settings: messages fade after a while, or stay
// and scroll like a normal chat.

import (
	"encoding/json"
	"net/http"
	"strings"
)

type OverlayConfig struct {
	Keep bool `json:"keep"` // keep messages on screen (chat scrolls instead of fading)
	Fade *int `json:"fade"` // seconds before a message fades (nil = the source's ?fade=, else 30)
	// The box color for follows, subs, gifts, donations and raids in chat and on
	// stream (#rrggbb; empty = the EZ yellow).
	EventColor string `json:"eventColor,omitempty"`
}

// eventColor is the saved event box color, or "" (the EZ yellow) when it's
// unset or not a plain #rrggbb.
func eventColor(c OverlayConfig) string {
	if hexColor.MatchString(c.EventColor) {
		return strings.ToLower(c.EventColor)
	}
	return ""
}

// overlayFade is the setting in seconds (0 = never fade), or nil when nothing
// is set and the source URL's ?fade= decides.
func overlayFade(c OverlayConfig) *int {
	switch {
	case c.Keep:
		zero := 0
		return &zero
	case c.Fade != nil && *c.Fade > 0:
		f := min(*c.Fade, 3600)
		return &f
	}
	return nil
}

func addOverlayRoutes(mux *http.ServeMux, app *App) {
	mux.HandleFunc("GET /api/overlay", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"fade":       overlayFade(app.config().Overlay),
			"eventColor": eventColor(app.config().Overlay),
		})
	})
}
