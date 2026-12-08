package main

import (
	"encoding/json"
	"io"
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
	if lite {
		t.Skip("goal bars aren't part of EZ Chat Lite (edition_test.go checks they're turned away)")
	}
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
	do := func(method, path string, body ...string) *httptest.ResponseRecorder {
		var rd io.Reader
		if len(body) > 0 {
			rd = strings.NewReader(body[0])
		}
		req := httptest.NewRequest(method, path, rd)
		req.Host = "127.0.0.1:17770"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	type ev struct {
		chat.Message
		Seq  int64 `json:"seq"`
		Seen bool  `json:"seen"`
	}
	var got struct {
		Events  []ev           `json:"events"`
		Unseen  int            `json:"unseen"`
		Viewers map[string]int `json:"viewers"`
	}
	load := func() {
		got.Events = nil
		if err := json.Unmarshal(do("GET", "/api/events").Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
	}
	load()
	if len(got.Events) != 2 || got.Events[0].User != "second" || got.Events[1].Seq != 0 || got.Unseen != 2 || got.Viewers["kick"] != 12 {
		t.Fatalf("events: %+v", got)
	}
	_, live, cancel := app.hub.Subscribe()
	defer cancel()
	if lite {
		if c := do("POST", "/api/events/0/replay").Code; c != 404 {
			t.Fatalf("Lite has no replay: %d", c)
		}
	} else {
		if c := do("POST", "/api/events/0/replay").Code; c != 204 {
			t.Fatalf("replay: %d", c)
		}
		if e := <-live; e.Type != "test-alert" || e.Message.User != "first" || e.Message.ID != "" {
			t.Fatalf("replayed: %+v", e)
		}
		if c := do("POST", "/api/events/5/replay").Code; c != 404 {
			t.Fatalf("missing: %d", c)
		}
	}

	// Tick one off, and it stays ticked after a restart (events.json).
	if c := do("POST", "/api/events/seen", `{"seq":0,"seen":true}`).Code; c != 204 {
		t.Fatalf("seen: %d", c)
	}
	if e := <-live; e.Type != "events" {
		t.Fatalf("seen should tell pages to reload: %+v", e)
	}
	for _, bad := range []string{`{}`, `{"seq":9,"seen":true}`, `nope`} {
		if c := do("POST", "/api/events/seen", bad).Code; c < 400 {
			t.Fatalf("%s: %d", bad, c)
		}
	}
	again := &App{hub: chat.NewHub(), cfgPath: app.cfgPath}
	again.loadEvents()
	if len(again.events) != 2 || !again.events[0].Seen || again.events[1].Seen || again.eventSeq != 2 {
		t.Fatalf("after restart: %+v next=%d", again.events, again.eventSeq)
	}
	app.hub.Publish(chat.Message{Platform: "rumble", ID: "4", Alert: "follow", User: "third"})
	load()
	if got.Events[0].User != "third" || got.Events[0].Seq != 2 || got.Unseen != 2 {
		t.Fatalf("after a new one: %+v", got)
	}
	do("POST", "/api/events/seen", `{"all":true,"seen":true}`)
	if load(); got.Unseen != 0 {
		t.Fatalf("all seen: %+v", got)
	}
	do("POST", "/api/events/clear")
	if load(); len(got.Events) != 0 {
		t.Fatalf("clear: %+v", got)
	}
	app.hub.Publish(chat.Message{Platform: "kick", ID: "5", Alert: "sub", User: "fourth"})
	if load(); got.Events[0].Seq != 3 {
		t.Fatalf("seq keeps counting after a clear: %+v", got)
	}
}
