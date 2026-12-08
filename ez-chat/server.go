package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// newServer serves the dock (/), the overlay (/overlay), the alerts box
// (/alerts), the live event stream (/events) and the settings API (/api/…).
func newServer(app *App, web fs.FS, port int) http.Handler {
	mux := http.NewServeMux()
	files := http.FileServer(http.FS(web))

	mux.HandleFunc("/overlay", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/overlay.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/alerts", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/alerts.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/screen", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/screen.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/setup", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/setup.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/frame", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/frame.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/goal", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/goal.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/tracker", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/tracker.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/highlight", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/highlight.html"
		files.ServeHTTP(w, r)
	})
	mux.Handle("/", files)

	mux.HandleFunc("/live", liveHandler(app.hub))
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		snapshot, live, cancel := app.hub.Subscribe()
		defer cancel()
		enc := func(v any) bool {
			b, _ := json.Marshal(v)
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return false
			}
			return true
		}
		for _, e := range snapshot {
			if !enc(e) {
				return
			}
		}
		// Everything after this is new: the alerts page only pops up for those.
		if !enc(chat.Event{Type: "live"}) {
			return
		}
		fl.Flush()
		keepalive := time.NewTicker(25 * time.Second)
		defer keepalive.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case e := <-live:
				if !enc(e) {
					return
				}
				fl.Flush()
			case <-keepalive.C:
				fmt.Fprint(w, ": ping\n\n")
				fl.Flush()
			}
		}
	})

	// The alert box's look, with defaults filled in (no secrets, unlike /api/config).
	mux.HandleFunc("/api/alert-style", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(app.alertStyleReply())
	})

	addSoundRoutes(mux, app)
	addImageRoutes(mux, app)
	addUpdateRoutes(mux, app)
	addGoalRoutes(mux, app)
	addEventRoutes(mux, app)
	addScreenRoutes(mux, app)
	addSetupRoutes(mux, app)
	addTwitchRoutes(mux, app)
	addOverlayRoutes(mux, app)

	// Show a chat message on stream (the dock's click-to-highlight), or hide it.
	mux.HandleFunc("POST /api/highlight", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Message *chat.Message `json:"message"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if m := body.Message; m != nil {
			if !slices.Contains(platforms, m.Platform) {
				http.Error(w, "unknown platform", 400)
				return
			}
			m.Alert = ""
			if m.Time.IsZero() {
				m.Time = time.Now()
			}
		}
		app.hub.SetHighlight(body.Message)
		w.WriteHeader(204)
	})

	// The settings page's "Test" buttons: one fake alert of the given type
	// (?event=sub|gift|donation|raid|follow), not kept in chat history.
	mux.HandleFunc("/api/test-alert", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		m := chat.Message{ID: fmt.Sprintf("test-%d", time.Now().UnixNano()), Platform: "twitch", Kind: "donation",
			Channel: "test", User: "EZGGco", Color: "#fbc50d", Amount: "$5.00", Alert: "donation",
			Parts: chat.TextParts("This is a test alert from EZ Chat!"), Time: time.Now()}
		switch r.URL.Query().Get("event") {
		case "sub":
			m.Platform, m.Kind, m.Amount, m.Alert = "kick", "sub", "", "sub"
			m.Parts = chat.TextParts("subscribed for 3 months! (test)")
		case "gift":
			m.Platform, m.Kind, m.Amount, m.Alert = "tiktok", "sub", "", "gift"
			m.Parts = chat.TextParts("sent Rose ×5 (test)")
		case "raid":
			m.Kind, m.Amount, m.Alert = "system", "42 viewers", "raid"
			m.Parts = chat.TextParts("is raiding the channel! (test)")
		case "follow":
			m.Kind, m.Amount, m.Alert = "system", "", "follow"
			m.Parts = chat.TextParts("just followed! (test)")
		}
		app.hub.Broadcast(chat.Event{Type: "test-alert", Message: &m})
		w.WriteHeader(204)
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(app.config())
		case "POST":
			var cfg Config
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&cfg); err != nil {
				http.Error(w, "bad config", 400)
				return
			}
			cfg.Port = app.config().Port // port changes need a restart; never via the dock
			if err := saveConfig(app.cfgPath, cfg); err != nil {
				log.Printf("save config: %v", err)
				http.Error(w, "couldn't save settings", 500)
				return
			}
			app.apply(cfg)
			// Open alert boxes reload their style (and anything else that reads settings).
			app.hub.Broadcast(chat.Event{Type: "settings"})
			w.WriteHeader(204)
		default:
			http.Error(w, "method not allowed", 405)
		}
	})

	return localOnly(withEdition(mux), port)
}

// localOnly blocks other websites from talking to EZ Chat through the
// viewer's browser (DNS rebinding / cross-site posts). The Rumble API URL in
// the config contains a secret key, so this matters.
func localOnly(next http.Handler, port int) http.Handler {
	p := strconv.Itoa(port)
	okHost := map[string]bool{"127.0.0.1:" + p: true, "localhost:" + p: true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !okHost[r.Host] {
			http.Error(w, "forbidden", 403)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "null" {
			h := strings.TrimPrefix(o, "http://")
			if !okHost[h] {
				http.Error(w, "forbidden", 403)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func loadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

func saveConfig(path string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
