package chat

import "testing"

func TestViewers(t *testing.T) {
	h := NewHub()
	h.SetStatus(Status{Platform: "twitch", State: "live"})
	h.SetViewers("twitch", 10)
	h.SetViewers("kick", 5)
	snap, live, cancel := h.Subscribe()
	defer cancel()
	var got map[string]int
	for _, e := range snap {
		if e.Type == "viewers" {
			got = e.Viewers
		}
	}
	if got["twitch"] != 10 || got["kick"] != 5 {
		t.Fatalf("snapshot viewers: %v", got)
	}
	h.SetViewers("twitch", 10) // unchanged: no event
	h.SetStatus(Status{Platform: "kick", State: "error"})
	<-live // status
	if e := <-live; e.Type != "viewers" || len(e.Viewers) != 1 || e.Viewers["twitch"] != 10 {
		t.Fatalf("offline platform should drop out: %+v", e)
	}
	h.SetViewers("twitch", -1)
	if v := h.Viewers(); len(v) != 0 {
		t.Fatalf("cleared: %v", v)
	}
}
