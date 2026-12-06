package main

import "testing"

func TestScreenDefaults(t *testing.T) {
	zero := 0
	if m := *screenDefaults(ScreenConfig{Minutes: &zero}, "x", "y", 5).Minutes; m != 0 {
		t.Fatal("0 minutes should turn the countdown off, got", m)
	}
	if m := *screenDefaults(ScreenConfig{}, "x", "y", 5).Minutes; m != 5 {
		t.Fatal("default minutes", m)
	}
}
