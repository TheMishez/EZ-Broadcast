package main

import (
	"bufio"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

func testServer(t *testing.T) http.Handler {
	web, _ := fs.Sub(webFS, "web")
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(t.TempDir(), "ez-chat.json")}
	app.cfg.Port = 17770
	return newServer(app, web, 17770)
}

func TestLocalOnlyBlocksOtherHostsAndOrigins(t *testing.T) {
	h := testServer(t)
	cases := []struct {
		host, origin string
		want         int
	}{
		{"127.0.0.1:17770", "", 200},
		{"localhost:17770", "http://localhost:17770", 200},
		{"evil.example:17770", "", 403},                  // DNS rebinding
		{"127.0.0.1:17770", "https://evil.example", 403}, // cross-site request
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/api/config", nil)
		req.Host = c.host
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("host=%s origin=%s: got %d want %d", c.host, c.origin, rec.Code, c.want)
		}
	}
}

func TestConfigRoundTripAndPages(t *testing.T) {
	h := testServer(t)
	post := httptest.NewRequest("POST", "/api/config", strings.NewReader(`{"port":1,"twitch":{"channel":""},"rumble":{"apiUrl":""}}`))
	post.Host = "127.0.0.1:17770"
	post.Header.Set("Origin", "http://127.0.0.1:17770")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, post)
	if rec.Code != 204 {
		t.Fatalf("POST config: %d %s", rec.Code, rec.Body)
	}
	get := httptest.NewRequest("GET", "/api/config", nil)
	get.Host = "127.0.0.1:17770"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	if !strings.Contains(rec.Body.String(), `"port":17770`) {
		t.Fatalf("port should not change via the dock: %s", rec.Body)
	}
	for _, path := range []string{"/", "/overlay", "/alerts", "/chat.js", "/chat.css", "/icons/tiktok.svg"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}

// The event stream marks where history ends ("live"), and a test alert reaches
// connected pages without going into the chat history.
func TestEventsLiveMarkerAndTestAlert(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(t.TempDir(), "ez-chat.json")}
	app.cfg.Port = 17770
	app.hub.Publish(chat.Message{ID: "old", Platform: "twitch", Kind: "sub", User: "a"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "127.0.0.1:17770"
		newServer(app, web, 17770).ServeHTTP(w, r)
	}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	readEvent := func() string {
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(line, "data: ") {
				return line
			}
		}
	}
	if e := readEvent(); !strings.Contains(e, `"id":"old"`) {
		t.Fatalf("first event should be history: %s", e)
	}
	if e := readEvent(); !strings.Contains(e, `"type":"live"`) {
		t.Fatalf("history should end with a live marker: %s", e)
	}
	post, _ := http.Post(srv.URL+"/api/test-alert", "", nil)
	if post.StatusCode != 204 {
		t.Fatalf("test alert: %d", post.StatusCode)
	}
	if e := readEvent(); !strings.Contains(e, `"type":"test-alert"`) || !strings.Contains(e, `"amount":"$5.00"`) {
		t.Fatalf("test alert event: %s", e)
	}
	snap, _, cancel := app.hub.Subscribe()
	cancel()
	if len(snap) != 1 {
		t.Fatalf("test alert must not be kept in history: %d events", len(snap))
	}
}
