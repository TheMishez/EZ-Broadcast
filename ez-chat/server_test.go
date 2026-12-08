package main

import (
	"bufio"
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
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
		if lite && path == "/alerts" { // edition_test.go checks Lite turns it away
			continue
		}
		if rec.Code != 200 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}

// The event stream marks where history ends ("live"), and a test alert reaches
// connected pages without going into the chat history.
func TestEventsLiveMarkerAndTestAlert(t *testing.T) {
	if lite {
		t.Skip("alerts aren't part of EZ Chat Lite (edition_test.go checks they're turned away)")
	}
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

func TestAlertStyleDefaultsAndValidation(t *testing.T) {
	d := AlertStyle{}.withDefaults()
	if d.Accent != "#fbc50d" || d.Background != "#0e0e0e" || d.Name != "" || *d.Opacity != 92 {
		t.Fatalf("defaults: %+v", d)
	}
	op, bad := 40, 150
	s := AlertStyle{Accent: "#FF0000", Background: "red;}body{x", Name: "#00ff00", Opacity: &op}.withDefaults()
	if s.Accent != "#ff0000" || s.Background != "#0e0e0e" || s.Name != "#00ff00" || *s.Opacity != 40 {
		t.Fatalf("custom: %+v", s)
	}
	if v := (AlertStyle{Opacity: &bad}).withDefaults(); *v.Opacity != 92 {
		t.Fatalf("opacity out of range should fall back: %d", *v.Opacity)
	}
	if *d.Size != 26 || *d.Logo != 100 || *d.Width != 0 || d.ImageFit != "cover" {
		t.Fatalf("size defaults: %+v", d)
	}
	zero, big, narrow, huge := 0, 40, 50, 500
	v := AlertStyle{Size: &big, Logo: &zero, Width: &narrow, ImageFit: "url(x)"}.withDefaults()
	if *v.Size != 40 || *v.Logo != 0 || *v.Width != 200 || v.ImageFit != "cover" {
		t.Fatalf("sizes: size %d logo %d width %d fit %q", *v.Size, *v.Logo, *v.Width, v.ImageFit)
	}
	if v := (AlertStyle{Size: &huge, ImageFit: "contain"}).withDefaults(); *v.Size != 26 || v.ImageFit != "contain" {
		t.Fatalf("size out of range should fall back: %d %q", *v.Size, v.ImageFit)
	}

	h := testServer(t)
	post := httptest.NewRequest("POST", "/api/config", strings.NewReader(`{"alerts":{"accent":"#123456","opacity":0}}`))
	post.Host = "127.0.0.1:17770"
	h.ServeHTTP(httptest.NewRecorder(), post)
	get := httptest.NewRequest("GET", "/api/alert-style", nil)
	get.Host = "127.0.0.1:17770"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	body := rec.Body.String()
	if !strings.Contains(body, `"accent":"#123456"`) || !strings.Contains(body, `"opacity":0`) || !strings.Contains(body, `"text":"#f4f4f4"`) {
		t.Fatalf("alert-style: %s", body)
	}
}

func TestAlertSoundsUploadServeAndTest(t *testing.T) {
	if lite {
		t.Skip("alerts aren't part of EZ Chat Lite (edition_test.go checks they're turned away)")
	}
	h := testServer(t)
	do := func(method, path string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	wav := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 32)...)
	if rec := do("POST", "/api/sounds/gift", []byte("<html>not audio")); rec.Code != 415 {
		t.Fatalf("non-audio upload: %d", rec.Code)
	}
	if rec := do("POST", "/api/sounds/../../x", wav); rec.Code == 204 {
		t.Fatal("bad event name accepted")
	}
	if rec := do("POST", "/api/sounds/gift", wav); rec.Code != 204 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	rec := do("GET", "/sounds/gift", nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "audio/wav" || !bytes.Equal(rec.Body.Bytes(), wav) {
		t.Fatalf("serve: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	// Replacing with an MP3 removes the WAV.
	if rec := do("POST", "/api/sounds/gift", append([]byte("ID3"), make([]byte, 20)...)); rec.Code != 204 {
		t.Fatalf("mp3 upload: %d", rec.Code)
	}
	if rec := do("GET", "/sounds/gift", nil); rec.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("after replace: %q", rec.Header().Get("Content-Type"))
	}
	do("POST", "/api/config", []byte(`{"alerts":{"sounds":{"gift":"custom","sub":"none","donation":"bogus","follow":"pop"}}}`))
	body := do("GET", "/api/alert-style", nil).Body.String()
	for _, want := range []string{`"gift":"custom"`, `"sub":"none"`, `"donation":"chime"`, `"raid":"chime"`, `"follow":"pop"`, `"soundFiles":{"gift":`} {
		if !strings.Contains(body, want) {
			t.Fatalf("alert-style missing %s: %s", want, body)
		}
	}
	if rec := do("DELETE", "/api/sounds/gift", nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do("GET", "/sounds/gift", nil); rec.Code != 404 {
		t.Fatalf("after delete: %d", rec.Code)
	}
}

func TestSaveOnlyRestartsChatsWhenSourcesChange(t *testing.T) {
	var a, b Config
	a.Twitch.Channel, b.Twitch.Channel = "x", "x"
	b.Alerts.Accent = "#ff0000"
	if !sameSources(a, b) {
		t.Fatal("an alert color change shouldn't reconnect chats")
	}
	b.Kick.Channel = "y"
	if sameSources(a, b) {
		t.Fatal("a new channel should reconnect")
	}
}

func TestAlertImageUploadServeAndRemove(t *testing.T) {
	if lite {
		t.Skip("alerts aren't part of EZ Chat Lite (edition_test.go checks they're turned away)")
	}
	h := testServer(t)
	do := func(method, path string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := do("POST", "/api/alert-image", []byte("<svg onload=alert(1)>")); rec.Code != 415 {
		t.Fatalf("non-image upload: %d", rec.Code)
	}
	if rec := do("GET", "/alert-image", nil); rec.Code != 404 {
		t.Fatalf("no picture yet: %d", rec.Code)
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	if rec := do("POST", "/api/alert-image", png); rec.Code != 204 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	rec := do("GET", "/alert-image", nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), png) {
		t.Fatalf("serve: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if body := do("GET", "/api/alert-style", nil).Body.String(); !strings.Contains(body, `"backgroundFile":`) {
		t.Fatalf("alert-style should mention the picture: %s", body)
	}
	gif := append([]byte("GIF89a"), make([]byte, 32)...)
	do("POST", "/api/alert-image", gif)
	if ct := do("GET", "/alert-image", nil).Header().Get("Content-Type"); ct != "image/gif" {
		t.Fatalf("replacing the picture: %q", ct)
	}
	if rec := do("DELETE", "/api/alert-image", nil); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	if rec := do("GET", "/alert-image", nil); rec.Code != 404 {
		t.Fatalf("after remove: %d", rec.Code)
	}
}

func TestAlertMediaPerEvent(t *testing.T) {
	if lite {
		t.Skip("alerts aren't part of EZ Chat Lite (edition_test.go checks they're turned away)")
	}
	h := testServer(t)
	do := func(method, path string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	gif := append([]byte("GIF89a"), make([]byte, 32)...)
	webm := append([]byte{0x1A, 0x45, 0xDF, 0xA3}, make([]byte, 32)...)
	if rec := do("POST", "/api/alert-media/nope", gif); rec.Code != 404 {
		t.Fatalf("unknown event: %d", rec.Code)
	}
	if rec := do("POST", "/api/alert-media/all", []byte("<html>")); rec.Code != 415 {
		t.Fatalf("non-media upload: %d", rec.Code)
	}
	if rec := do("POST", "/api/alert-image", webm); rec.Code != 415 {
		t.Fatalf("a video as the background picture: %d", rec.Code)
	}
	if rec := do("POST", "/api/alert-media/all", gif); rec.Code != 204 {
		t.Fatalf("upload gif: %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/alert-media/raid", webm); rec.Code != 204 {
		t.Fatalf("upload webm: %d %s", rec.Code, rec.Body)
	}
	if ct := do("GET", "/alert-media/raid", nil).Header().Get("Content-Type"); ct != "video/webm" {
		t.Fatalf("raid media type: %q", ct)
	}
	body := do("GET", "/api/alert-style", nil).Body.String()
	if !strings.Contains(body, `"all":{"mod":`) || !strings.Contains(body, `"video":true`) || strings.Contains(body, `"sub":{"mod"`) {
		t.Fatalf("mediaFiles: %s", body)
	}
	do("DELETE", "/api/alert-media/raid", nil)
	if rec := do("GET", "/alert-media/raid", nil); rec.Code != 404 {
		t.Fatalf("after remove: %d", rec.Code)
	}
	if d := (AlertStyle{}).withDefaults(); d.Layout != "above" || *d.MediaSize != 200 || !*d.Box || !*d.Animate {
		t.Fatalf("media defaults: %+v", d)
	}
	off, tiny := false, 5
	if v := (AlertStyle{Layout: "over", Box: &off, Animate: &off, MediaSize: &tiny}).withDefaults(); v.Layout != "over" || *v.Box || *v.Animate || *v.MediaSize != 200 {
		t.Fatalf("media settings: %+v", v)
	}
}

func TestAlertPack(t *testing.T) {
	if lite {
		t.Skip("alerts aren't part of EZ Chat Lite (edition_test.go checks they're turned away)")
	}
	web, _ := fs.Sub(webFS, "web")
	install := t.TempDir()
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(install, "ez-chat", "ez-chat.json")}
	app.cfg.Port = 17770
	h := newServer(app, web, 17770)
	do := func(method, path string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := do("POST", "/api/alert-pack", nil); rec.Code != 404 {
		t.Fatalf("no pack installed: %d", rec.Code)
	}
	if body := do("GET", "/api/alert-style", nil).Body.String(); strings.Contains(body, `"pack":true`) {
		t.Fatalf("pack shouldn't be offered: %s", body)
	}
	webm := append([]byte{0x1A, 0x45, 0xDF, 0xA3}, make([]byte, 32)...)
	pack := filepath.Join(install, "overlays", "alerts")
	if err := os.MkdirAll(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, ev := range alertEvents {
		if err := os.WriteFile(filepath.Join(pack, "alert-"+ev+".webm"), webm, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	do("POST", "/api/alert-media/sub", png) // replaced by the pack
	do("POST", "/api/alert-media/all", png) // kept
	if body := do("GET", "/api/alert-style", nil).Body.String(); !strings.Contains(body, `"pack":true`) {
		t.Fatalf("pack should be offered: %s", body)
	}
	if rec := do("POST", "/api/alert-pack", nil); rec.Code != 204 {
		t.Fatalf("use pack: %d %s", rec.Code, rec.Body)
	}
	for _, ev := range alertEvents {
		if ct := do("GET", "/alert-media/"+ev, nil).Header().Get("Content-Type"); ct != "video/webm" {
			t.Fatalf("%s after the pack: %q", ev, ct)
		}
	}
	if ct := do("GET", "/alert-media/all", nil).Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("the every-alert image should stay: %q", ct)
	}
}

func TestHighlight(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(t.TempDir(), "ez-chat.json")}
	h := newServer(app, web, 17770)
	post := func(body string) int {
		req := httptest.NewRequest("POST", "/api/highlight", strings.NewReader(body))
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := post(`{"message":{"platform":"nope","user":"x"}}`); c != 400 {
		t.Fatalf("unknown platform: %d", c)
	}
	if c := post(`{"message":{"platform":"twitch","id":"1","user":"bob","kind":"chat","alert":"gift","parts":[{"type":"text","text":"hi"}]}}`); c != 204 {
		t.Fatalf("highlight: %d", c)
	}
	snap, _, cancel := app.hub.Subscribe()
	cancel()
	last := snap[len(snap)-1]
	if last.Type != "highlight" || last.Message == nil || last.Message.User != "bob" || last.Message.Alert != "" {
		t.Fatalf("snapshot should end with the highlight (and no alert): %+v", last)
	}
	if c := post(`{}`); c != 204 {
		t.Fatalf("clear: %d", c)
	}
	snap, _, cancel = app.hub.Subscribe()
	cancel()
	for _, e := range snap {
		if e.Type == "highlight" {
			t.Fatal("cleared highlight still in the snapshot")
		}
	}
}
