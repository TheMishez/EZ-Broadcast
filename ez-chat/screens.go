package main

// EZ screens: full-screen Starting Soon / Be Right Back / Ending pages (with a
// countdown, EZGGco.com at the top and your socials at the bottom) and an
// animated EZ background, for the ready-made scenes. Socials come from the
// chat channels set up in EZ Chat.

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
	// Background is the animated background style ("" = this screen's default).
	Background string `json:"background,omitempty"`
}

// The animated backgrounds a screen can use (web/chat.js draws them).
var screenBackgrounds = map[string]bool{"arena": true, "speed": true, "aurora": true, "hex": true, "eq": true, "plain": true}

func screenBackground(name, def string) string {
	if screenBackgrounds[name] {
		return name
	}
	return def
}

type ScreensConfig struct {
	Starting ScreenConfig `json:"starting"`
	BRB      ScreenConfig `json:"brb"`
	Ending   ScreenConfig `json:"ending"`
	BG       ScreenConfig `json:"bg"`      // the Just Chatting background; only Background is used
	Top      string       `json:"top"`     // the line at the top ("" = EZGGco.com)
	Socials  *bool        `json:"socials"` // show your channels at the bottom (default on)
	Extra    string       `json:"extra"`   // another social, e.g. a Discord invite
	// Reactions bursts sparks on the screens for follows, subs, donations and raids (default on).
	Reactions *bool `json:"reactions"`
}

type Social struct {
	Platform string `json:"platform"`
	Handle   string `json:"handle"`
}

// trimURL strips a channel URL down to the name.
func trimURL(s string, prefixes ...string) string {
	s = strings.TrimSpace(s)
	for _, p := range append([]string{"https://", "http://", "www."}, prefixes...) {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.Trim(s, "/")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return s
}

func socials(cfg Config) []Social {
	var out []Social
	add := func(platform, handle string) {
		if handle != "" && handle != "@" {
			out = append(out, Social{platform, handle})
		}
	}
	add("twitch", trimURL(cfg.Twitch.Channel, "twitch.tv/", "#"))
	add("kick", trimURL(cfg.Kick.Channel, "kick.com/"))
	if yt := trimURL(cfg.YouTube.Channel, "youtube.com/", "m.youtube.com/"); yt != "" {
		// A handle, not a channel ID or video link.
		if strings.HasPrefix(yt, "@") {
			add("youtube", yt)
		} else if !strings.HasPrefix(yt, "UC") && !strings.Contains(yt, "watch") && !strings.Contains(cfg.YouTube.Channel, "/") && len(yt) != 11 {
			add("youtube", "@"+yt)
		}
	}
	add("rumble", trimURL(cfg.Rumble.Channel, "rumble.com/", "c/", "user/"))
	if tt := trimURL(cfg.TikTok.Channel, "tiktok.com/", "@"); tt != "" {
		add("tiktok", "@"+tt)
	}
	add("razo", trimURL(cfg.Razo.Channel, "razo.tv/", "watch/", "@"))
	return out
}

func screenDefaults(c ScreenConfig, title, sub string, minutes int, background string) ScreenConfig {
	c.Background = screenBackground(c.Background, background)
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
		cfg := app.config()
		s := cfg.Screens
		var social []Social
		if s.Socials == nil || *s.Socials {
			social = socials(cfg)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"starting":  screenDefaults(s.Starting, "Starting Soon", "Grab a drink, we're about to go live", 5, "arena"),
			"brb":       screenDefaults(s.BRB, "Be Right Back", "Don't go anywhere", 5, "aurora"),
			"ending":    screenDefaults(s.Ending, "Thanks for Watching", "See you next stream", 0, "speed"),
			"bg":        map[string]string{"background": screenBackground(s.BG.Background, "aurora")},
			"reactions": s.Reactions == nil || *s.Reactions,
			"top":       cmp.Or(strings.TrimSpace(s.Top), "EZGGco.com"),
			"extra":     strings.TrimSpace(s.Extra),
			"socials":   social,
		})
	})
}
