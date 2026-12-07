package main

// The on-stream chat overlay's settings: messages fade after a while, or stay
// and scroll like a normal chat.

import (
	"encoding/json"
	"net/http"
)

type OverlayConfig struct {
	Keep bool `json:"keep"` // keep messages on screen (chat scrolls instead of fading)
	Fade *int `json:"fade"` // seconds before a message fades (nil = the source's ?fade=, else 30)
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
		_ = json.NewEncoder(w).Encode(map[string]any{"fade": overlayFade(app.config().Overlay)})
	})
}
