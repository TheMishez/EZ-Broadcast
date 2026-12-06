package main

import (
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

func TestDonationValue(t *testing.T) {
	for in, want := range map[string]float64{
		"$5.00": 5, "CA$10": 10, "5,00 €": 5, "$1,234.56": 1234.56, "500 bits": 5, "100 Bits": 1, "€2.5": 2.5,
	} {
		if got, ok := donationValue(in); !ok || got != want {
			t.Errorf("donationValue(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "a rose", "$0"} {
		if _, ok := donationValue(in); ok {
			t.Errorf("donationValue(%q) should fail", in)
		}
	}
}

func TestGoals(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	dir := t.TempDir()
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(dir, "ez-chat.json")}
	app.loadGoals()
	app.hub.OnPublish = app.countGoal
	h := newServer(app, web, 17770)

	for _, m := range []chat.Message{
		{Platform: "twitch", ID: "1", Alert: "sub"},
		{Platform: "youtube", ID: "2", Alert: "sub"},
		{Platform: "twitch", ID: "3", Alert: "gift", Count: 5},
		{Platform: "kick", ID: "4", Alert: "gift"},
		{Platform: "tiktok", ID: "5", Alert: "gift", Amount: "Rose"},
		{Platform: "twitch", ID: "6", Alert: "donation", Amount: "250 bits"},
		{Platform: "youtube", ID: "7", Alert: "donation", Amount: "$10.00"},
		{Platform: "kick", ID: "8", Alert: "raid"},
		{Platform: "twitch", ID: "9", Kind: "chat"},
	} {
		app.hub.Publish(m)
	}
	get := func() map[string]Goal {
		req := httptest.NewRequest("GET", "/api/goals", nil)
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]Goal
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(rec.Code, rec.Body.String())
		}
		return out
	}
	g := get()
	if g["subs"].Current != 8 || g["subs"].Target != 10 || g["subs"].Title != "Sub goal" {
		t.Fatalf("subs: %+v", g["subs"])
	}
	if g["donations"].Current != 12.5 || g["donations"].Target != 100 {
		t.Fatalf("donations: %+v", g["donations"])
	}

	// Progress survives a restart.
	app2 := &App{hub: chat.NewHub(), cfgPath: app.cfgPath}
	app2.loadGoals()
	if app2.goals()["subs"].Current != 8 {
		t.Fatal("progress not saved")
	}

	post := func(path, body string) int {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := post("/api/goals/subs", `{"current":0}`); c != 204 {
		t.Fatalf("reset: %d", c)
	}
	if c := post("/api/goals/donations", `{"current":42.5}`); c != 204 {
		t.Fatalf("set: %d", c)
	}
	for _, bad := range [][2]string{{"/api/goals/bits", `{"current":1}`}, {"/api/goals/subs", `{"current":-1}`}, {"/api/goals/subs", `{}`}} {
		if c := post(bad[0], bad[1]); c != 400 {
			t.Fatalf("%s %s: %d", bad[0], bad[1], c)
		}
	}
	if g := get(); g["subs"].Current != 0 || g["donations"].Current != 42.5 {
		t.Fatalf("after set: %+v", g)
	}
}

func TestEvents(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(t.TempDir(), "ez-chat.json")}
	app.hub.OnPublish = app.recordEvent
	h := newServer(app, web, 17770)
	app.hub.Publish(chat.Message{Platform: "twitch", ID: "1", Kind: "chat", User: "a"})
	app.hub.Publish(chat.Message{Platform: "twitch", ID: "2", Alert: "sub", User: "first"})
	app.hub.Publish(chat.Message{Platform: "kick", ID: "3", Alert: "raid", User: "second"})
	app.hub.SetStatus(chat.Status{Platform: "kick", State: "live"})
	app.hub.SetViewers("kick", 12)
	do := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	var got struct {
		Events  []chat.Message `json:"events"`
		Viewers map[string]int `json:"viewers"`
	}
	if err := json.Unmarshal(do("GET", "/api/events").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != 2 || got.Events[0].User != "second" || got.Viewers["kick"] != 12 {
		t.Fatalf("events: %+v", got)
	}
	_, live, cancel := app.hub.Subscribe()
	defer cancel()
	if c := do("POST", "/api/events/1/replay").Code; c != 204 {
		t.Fatalf("replay: %d", c)
	}
	if e := <-live; e.Type != "test-alert" || e.Message.User != "first" || e.Message.ID != "" {
		t.Fatalf("replayed: %+v", e)
	}
	if c := do("POST", "/api/events/5/replay").Code; c != 404 {
		t.Fatalf("missing: %d", c)
	}
}
