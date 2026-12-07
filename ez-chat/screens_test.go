package main

import "testing"

func TestSocials(t *testing.T) {
	var c Config
	c.Twitch.Channel = "https://www.twitch.tv/EZGGco/"
	c.Kick.Channel = "kick.com/ezgg"
	c.YouTube.Channel = "https://www.youtube.com/@EZGG"
	c.TikTok.Channel = "@ezgg.co"
	c.Razo.Channel = "razo.tv/watch/ezgg"
	c.Rumble.Channel = "https://rumble.com/c/EZGGco"
	c.Rumble.APIURL = "https://rumble.com/-livestream-api/get-data?key=secret" // never shown
	got := socials(c)
	want := []Social{{"twitch", "EZGGco"}, {"kick", "ezgg"}, {"youtube", "@EZGG"}, {"rumble", "EZGGco"}, {"tiktok", "@ezgg.co"}, {"razo", "ezgg"}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %v, want %v", i, got[i], want[i])
		}
	}
	// Channel IDs and video links aren't something viewers can type.
	c = Config{}
	c.YouTube.Channel = "UCxxxxxxxxxxxxxxxxxxxxxx"
	if s := socials(c); len(s) != 0 {
		t.Fatalf("channel id: %v", s)
	}
	c.YouTube.Channel = "https://youtu.be/dQw4w9WgXcQ"
	if s := socials(c); len(s) != 0 {
		t.Fatalf("video link: %v", s)
	}
	c.YouTube.Channel = "EZGG"
	if s := socials(c); len(s) != 1 || s[0].Handle != "@EZGG" {
		t.Fatalf("bare handle: %v", s)
	}
	zero := 0
	if m := *screenDefaults(ScreenConfig{Minutes: &zero}, "x", "y", 5, "arena").Minutes; m != 0 {
		t.Fatal("0 minutes should turn the countdown off, got", m)
	}
	if m := *screenDefaults(ScreenConfig{}, "x", "y", 5, "arena").Minutes; m != 5 {
		t.Fatal("default minutes", m)
	}
}

func TestScreenBackgrounds(t *testing.T) {
	if got := screenDefaults(ScreenConfig{}, "x", "y", 5, "aurora").Background; got != "aurora" {
		t.Fatalf("default background: %q", got)
	}
	if got := screenDefaults(ScreenConfig{Background: "hex"}, "x", "y", 5, "aurora").Background; got != "hex" {
		t.Fatalf("chosen background: %q", got)
	}
	if got := screenDefaults(ScreenConfig{Background: "x\" onload"}, "x", "y", 5, "aurora").Background; got != "aurora" {
		t.Fatalf("unknown background must fall back: %q", got)
	}
}
