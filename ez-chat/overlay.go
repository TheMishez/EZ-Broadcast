package main

// How chat looks: the on-stream overlay's settings (messages fade after a
// while or stay and scroll, text size, background, icons, badges), which
// messages are hidden (bots, !commands), and what the dock highlights
// (first-time chatters, mentions). GET /api/overlay gives the pages all of it.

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
	Size       int    `json:"size,omitempty"`     // text size in px (0 = the source's ?size=, else 20)
	Style      string `json:"style,omitempty"`    // message background: "box" (default), "faint" or "none"
	NoIcons    bool   `json:"noIcons,omitempty"`  // hide the platform icons
	NoBadges   bool   `json:"noBadges,omitempty"` // hide sub/mod/VIP badges
}

// ChatFilter hides bots and !commands. Off until turned on; then it hides
// the usual bots, on stream only.
type ChatFilter struct {
	On        bool     `json:"on,omitempty"`        // hide bots (off = show everything)
	Bots      []string `json:"bots"`                // bots to hide (nil = all of knownBots)
	OtherBots string   `json:"otherBots,omitempty"` // more names to hide, separated by commas
	Commands  bool     `json:"commands,omitempty"`  // hide messages starting with !
	Where     string   `json:"where,omitempty"`     // "stream" (overlay only, default) or "both" (dock too)
}

// Highlights in the dock, so you don't miss someone.
type Highlights struct {
	NoFirst     bool   `json:"noFirst,omitempty"`     // don't mark first-time chatters (Twitch says who)
	FirstStream bool   `json:"firstStream,omitempty"` // mark everyone's first message this stream
	NoMentions  bool   `json:"noMentions,omitempty"`  // don't highlight messages that mention you
	Words       string `json:"words,omitempty"`       // more words to highlight, separated by commas
}

// The chat bots most streamers use, as the settings list them.
var knownBots = []string{"Nightbot", "StreamElements", "Streamlabs", "Moobot", "Fossabot", "Wizebot", "BotRix", "Sery_Bot"}

// splitNames turns "a, b c" into ["a", "b", "c"] (lowercase).
func splitNames(s string) []string {
	out := []string{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		if f = strings.ToLower(strings.TrimPrefix(f, "@")); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// chatLook is what the dock and overlay need to show chat the way it's set up.
func chatLook(cfg Config) map[string]any {
	o, f, h := cfg.Overlay, cfg.Filter, cfg.Highlights
	size := 0
	if o.Size >= 10 && o.Size <= 96 {
		size = o.Size
	}
	style := "box"
	if o.Style == "faint" || o.Style == "none" {
		style = o.Style
	}
	bots := f.Bots
	if bots == nil {
		bots = knownBots
	}
	hide := []string{}
	for _, b := range bots {
		hide = append(hide, strings.ToLower(b))
	}
	hide = append(hide, splitNames(f.OtherBots)...)
	where := "stream"
	if f.Where == "both" {
		where = "both"
	}
	// You: your channel names, to spot messages that mention you.
	names := []string{}
	for _, s := range socials(cfg) {
		if n := strings.ToLower(strings.TrimPrefix(s.Handle, "@")); len(n) >= 3 {
			names = append(names, n)
		}
	}
	return map[string]any{
		"fade":       overlayFade(o),
		"eventColor": eventColor(o),
		"look":       map[string]any{"size": size, "style": style, "icons": !o.NoIcons, "badges": !o.NoBadges},
		"filter":     map[string]any{"on": f.On, "bots": hide, "commands": f.Commands, "where": where},
		"highlights": map[string]any{"first": !h.NoFirst, "firstStream": h.FirstStream, "mentions": !h.NoMentions,
			"names": names, "words": splitNames(h.Words)},
		"knownBots": knownBots,
	}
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
		_ = json.NewEncoder(w).Encode(chatLook(app.config()))
	})
}
