package main

import (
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
	for _, path := range []string{"/", "/overlay", "/chat.js", "/chat.css"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}
