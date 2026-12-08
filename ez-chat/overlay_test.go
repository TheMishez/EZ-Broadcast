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
