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
