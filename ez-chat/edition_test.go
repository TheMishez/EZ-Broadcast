package main

import (
	"io/fs"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// Runs in both editions: go test ./... and go test -tags lite ./...
func TestEdition(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(t.TempDir(), "ez-chat.json")}
	h := newServer(app, web, 17770)
	code := func(method, path string) (int, string) {
		req := httptest.NewRequest(method, path, nil)
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	c, body := code("GET", "/api/edition")
	if c != 200 || !strings.Contains(body, `"edition":"`+editionName()+`"`) {
		t.Fatalf("/api/edition: %d %s", c, body)
	}
	// Chat, the overlay, EZ Events and the alert colors work in both.
	for _, p := range []string{"/", "/overlay", "/tracker", "/api/events", "/api/overlay", "/api/alert-style"} {
		if c, _ := code("GET", p); c != 200 {
			t.Errorf("GET %s = %d, want 200", p, c)
		}
	}
	// Alerts, and everything else that isn't chat or events, are Full only.
	notLite := [][2]string{
		{"GET", "/alerts"}, {"GET", "/alerts.html"}, {"POST", "/api/test-alert"}, {"GET", "/sfx/coin.ogg"},
		{"POST", "/api/alert-style"}, {"GET", "/goal"}, {"GET", "/api/goals"},
		{"GET", "/screen"}, {"GET", "/api/screens"}, {"GET", "/frame"},
	}
	for _, p := range notLite {
		c, _ := code(p[0], p[1])
		if lite && c != 404 {
			t.Errorf("Lite: %s %s = %d, want 404", p[0], p[1], c)
		}
		if !lite && c == 404 {
			t.Errorf("full: %s %s = 404", p[0], p[1])
		}
	}
	// Lite is allow-only: something new is out until it's added on purpose.
	if liteAllowed("GET", "/brand-new-alert-thing") || liteAllowed("POST", "/api/events/12/replay") ||
		!liteAllowed("POST", "/api/events/seen") || !liteAllowed("GET", "/icons/kick.svg") {
		t.Error("liteAllowed picks the wrong paths")
	}
}

// The plugin build has no EZGG Live setup wizard.
func TestPluginHasNoSetupWizard(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(t.TempDir(), "ez-chat.json")}
	h := newServer(app, web, 17770)
	get := func(path string) int {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := get("/setup"); c != 200 {
		t.Fatalf("EZGG Live /setup: %d", c)
	}
	old := product
	product = "plugin"
	defer func() { product = old }()
	for _, p := range []string{"/setup", "/api/setup"} {
		if c := get(p); c != 404 {
			t.Errorf("plugin %s: %d, want 404", p, c)
		}
	}
	if get("/") != 200 || get("/tracker") != 200 {
		t.Error("plugin: dock and tracker should work")
	}
}
