package main

import "testing"

func TestOverlayFade(t *testing.T) {
	n := func(v int) *int { return &v }
	cases := []struct {
		c    OverlayConfig
		want *int
	}{
		{OverlayConfig{}, nil},
		{OverlayConfig{Keep: true, Fade: n(10)}, n(0)},
		{OverlayConfig{Fade: n(10)}, n(10)},
		{OverlayConfig{Fade: n(0)}, nil},
		{OverlayConfig{Fade: n(99999)}, n(3600)},
	}
	for _, c := range cases {
		got := overlayFade(c.c)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Fatalf("%+v: got %v want %v", c.c, got, c.want)
		}
	}
}

func TestEventColor(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"#FF00AA":  "#ff00aa",
		"#12ab34":  "#12ab34",
		"red":      "",
		"#fff":     "",
		"#12ab34;": "",
		"url(x)":   "",
	}
	for in, want := range cases {
		if got := eventColor(OverlayConfig{EventColor: in}); got != want {
			t.Errorf("eventColor(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestChatLook(t *testing.T) {
	var cfg Config
	cfg.Twitch.Channel = "https://twitch.tv/TheMishez"
	cfg.Highlights.Words = "Giveaway, @question  x"
	l := chatLook(cfg)
	f := l["filter"].(map[string]any)
	if f["on"] != false || f["where"] != "stream" || f["commands"] != false || len(f["bots"].([]string)) != len(knownBots) || f["bots"].([]string)[0] != "nightbot" {
		t.Fatalf("default filter: %v", f)
	}
	h := l["highlights"].(map[string]any)
	if h["first"] != true || h["firstStream"] != false || h["mentions"] != true {
		t.Fatalf("default highlights: %v", h)
	}
	if n := h["names"].([]string); len(n) != 1 || n[0] != "themishez" {
		t.Fatalf("names: %v", n)
	}
	if w := h["words"].([]string); len(w) != 3 || w[0] != "giveaway" || w[1] != "question" {
		t.Fatalf("words: %v", w)
	}
	look := l["look"].(map[string]any)
	if look["size"] != 0 || look["style"] != "box" || look["icons"] != true || look["badges"] != true {
		t.Fatalf("default look: %v", look)
	}

	cfg.Filter = ChatFilter{On: true, Bots: []string{}, OtherBots: "MyBot,, other_bot", Commands: true, Where: "both"}
	cfg.Overlay = OverlayConfig{Size: 300, Style: "<b>", NoIcons: true}
	l = chatLook(cfg)
	f = l["filter"].(map[string]any)
	if b := f["bots"].([]string); len(b) != 2 || f["on"] != true || b[0] != "mybot" || b[1] != "other_bot" || f["where"] != "both" || f["commands"] != true {
		t.Fatalf("custom filter: %v", f)
	}
	look = l["look"].(map[string]any)
	if look["size"] != 0 || look["style"] != "box" || look["icons"] != false {
		t.Fatalf("bad look values should fall back: %v", look)
	}
	cfg.Overlay = OverlayConfig{Size: 32, Style: "none"}
	if look = chatLook(cfg)["look"].(map[string]any); look["size"] != 32 || look["style"] != "none" {
		t.Fatalf("look: %v", look)
	}
}
