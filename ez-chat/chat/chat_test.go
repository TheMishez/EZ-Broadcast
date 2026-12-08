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

func TestFirstChatter(t *testing.T) {
	h := NewHub()
	h.Publish(Message{Platform: "twitch", Kind: "chat", User: "Amy", First: "ever"})
	h.Publish(Message{Platform: "twitch", Kind: "chat", User: "amy"})
	h.Publish(Message{Platform: "kick", Kind: "chat", User: "Amy"})
	h.Publish(Message{Platform: "kick", Kind: "sub", User: "Bob"})
	h.Publish(Message{Platform: "kick", Kind: "chat", User: "Bob"})
	snap, _, cancel := h.Subscribe()
	defer cancel()
	var got []string
	for _, e := range snap {
		if e.Type == "message" {
			got = append(got, e.Message.First)
		}
	}
	want := []string{"ever", "", "stream", "", "stream"}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("message %d: got %q, want %q (all: %q)", i, got[i], want[i], got)
		}
	}
}
