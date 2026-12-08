// Package chat holds the platform-neutral message format, the hub that fans
// messages out to the dock/overlay, and the supervisor that keeps connectors running.
package chat

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"
)

// Part is one piece of a message: plain text or an emote image.
type Part struct {
	Type string `json:"type"`          // "text" | "emote"
	Text string `json:"text"`          // text, or emote name / alt text
	URL  string `json:"url,omitempty"` // emote image
}

// Message is what every connector produces, whatever the platform.
type Message struct {
	ID       string   `json:"id"`
	Platform string   `json:"platform"` // twitch | kick | youtube | rumble | razo | tiktok
	Kind     string   `json:"kind"`     // chat | sub | donation | system
	Channel  string   `json:"channel"`
	User     string   `json:"user"`
	Color    string   `json:"color,omitempty"`
	Badges   []string `json:"badges,omitempty"`
	Parts    []Part   `json:"parts"`
	Amount   string   `json:"amount,omitempty"` // donations / super chats / rants
	// Alert says which alert (and sound) this event gets: "sub", "gift",
	// "donation", "raid" or "follow"; "none" for a line that shouldn't pop up. Connectors
	// set "gift", "raid", "follow" and "none"; the rest follows from Kind when published.
	Alert string `json:"alert,omitempty"`
	// Count is how many subs a gift event is worth ("gifted 10 subs" = 10), for goals.
	Count int `json:"count,omitempty"`
	// First marks someone's first chat message: "ever" (the platform says it's
	// their first message in the channel; Twitch) or "stream" (their first since
	// EZ Chat started). Set when published.
	First string    `json:"first,omitempty"`
	Time  time.Time `json:"time"`
}

// AlertType is the alert a message gets ("" = none).
func AlertType(m Message) string {
	switch {
	case m.Alert == "none":
		return ""
	case m.Alert != "":
		return m.Alert
	case m.Kind == "donation":
		return "donation"
	case m.Kind == "sub":
		return "sub"
	}
	return ""
}

// TextParts is a helper for connectors with no emote data.
func TextParts(s string) []Part {
	if s == "" {
		return nil
	}
	return []Part{{Type: "text", Text: s}}
}

// Status of a connector, shown as a coloured dot in the dock.
type Status struct {
	Platform string `json:"platform"`
	State    string `json:"state"` // off | connecting | live | waiting | error
	Detail   string `json:"detail,omitempty"`
}

// Sink is what a connector writes into.
type Sink interface {
	Emit(Message)
	Status(state, detail string)
}

// ViewerSink is a Sink that also takes a live viewer count (-1 = unknown).
type ViewerSink interface {
	Sink
	Viewers(n int)
}

// Connector is implemented once per platform.
// Run blocks until ctx is cancelled or the connection fails; the supervisor reconnects.
type Connector interface {
	Platform() string
	Run(ctx context.Context, out Sink) error
}

// ---------------------------------------------------------------- Hub

const historySize = 200

type Event struct {
	// "message" | "status" | "clear" | "live" | "test-alert" | "settings" |
	// "highlight" (Message = the chat message shown on stream, nil = none) |
	// "viewers" (Viewers = people watching now, per platform)
	Type    string         `json:"type"`
	Message *Message       `json:"message,omitempty"`
	Status  *Status        `json:"status,omitempty"`
	Viewers map[string]int `json:"viewers,omitempty"`
}

type Hub struct {
	// OnPublish, if set, sees every published message (after it's stored).
	OnPublish func(Message)

	mu        sync.Mutex
	history   []Message
	highlight *Message // the chat message picked to show on stream
	statuses  map[string]Status
	viewers   map[string]int
	subs      map[chan Event]struct{}
	chatters  map[string]bool // platform + user: who has chatted since EZ Chat started
}

func NewHub() *Hub {
	return &Hub{statuses: map[string]Status{}, viewers: map[string]int{}, subs: map[chan Event]struct{}{}, chatters: map[string]bool{}}
}

func (h *Hub) Publish(m Message) {
	if m.Time.IsZero() {
		m.Time = time.Now()
	}
	m.Alert = AlertType(m)
	h.mu.Lock()
	if m.Kind == "chat" && m.User != "" {
		key := m.Platform + "\x00" + strings.ToLower(m.User)
		if !h.chatters[key] {
			if len(h.chatters) > 100000 {
				h.chatters = map[string]bool{}
			}
			h.chatters[key] = true
			if m.First == "" {
				m.First = "stream"
			}
		}
	}
	h.history = append(h.history, m)
	if len(h.history) > historySize {
		h.history = h.history[len(h.history)-historySize:]
	}
	h.broadcastLocked(Event{Type: "message", Message: &m})
	h.mu.Unlock()
	if h.OnPublish != nil {
		h.OnPublish(m)
	}
}

func (h *Hub) SetStatus(s Status) {
	h.mu.Lock()
	h.statuses[s.Platform] = s
	h.broadcastLocked(Event{Type: "status", Status: &s})
	if _, ok := h.viewers[s.Platform]; ok && s.State != "live" {
		delete(h.viewers, s.Platform) // offline: its count no longer adds up
		h.broadcastLocked(h.viewersEventLocked())
	}
	h.mu.Unlock()
}

// SetViewers records how many people watch on a platform (n < 0 = unknown).
func (h *Hub) SetViewers(platform string, n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	old, had := h.viewers[platform]
	if n < 0 {
		if !had {
			return
		}
		delete(h.viewers, platform)
	} else {
		if had && old == n {
			return
		}
		h.viewers[platform] = n
	}
	h.broadcastLocked(h.viewersEventLocked())
}

// Viewers returns a copy of the current per-platform viewer counts.
func (h *Hub) Viewers() map[string]int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.viewersEventLocked().Viewers
}

func (h *Hub) viewersEventLocked() Event {
	v := make(map[string]int, len(h.viewers))
	for k, n := range h.viewers {
		v[k] = n
	}
	return Event{Type: "viewers", Viewers: v}
}

// Broadcast sends an event to everyone connected without keeping it in the
// history (e.g. a test alert from the settings page).
func (h *Hub) Broadcast(e Event) {
	h.mu.Lock()
	h.broadcastLocked(e)
	h.mu.Unlock()
}

func (h *Hub) broadcastLocked(e Event) {
	for c := range h.subs {
		select {
		case c <- e:
		default: // slow client: drop rather than block every platform
		}
	}
}

// SetHighlight shows a chat message on stream (nil hides it).
func (h *Hub) SetHighlight(m *Message) {
	h.mu.Lock()
	h.highlight = m
	h.broadcastLocked(Event{Type: "highlight", Message: m})
	h.mu.Unlock()
}

// Subscribe returns a snapshot (statuses, history, the highlighted message) and a live channel.
func (h *Hub) Subscribe() (snapshot []Event, live chan Event, cancel func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.statuses {
		s := s
		snapshot = append(snapshot, Event{Type: "status", Status: &s})
	}
	for i := range h.history {
		m := h.history[i]
		snapshot = append(snapshot, Event{Type: "message", Message: &m})
	}
	if len(h.viewers) > 0 {
		snapshot = append(snapshot, h.viewersEventLocked())
	}
	if h.highlight != nil {
		hl := *h.highlight
		snapshot = append(snapshot, Event{Type: "highlight", Message: &hl})
	}
	live = make(chan Event, 256)
	h.subs[live] = struct{}{}
	return snapshot, live, func() {
		h.mu.Lock()
		delete(h.subs, live)
		h.mu.Unlock()
	}
}

// ---------------------------------------------------------------- Supervisor

type sink struct {
	hub      *Hub
	platform string
}

func (s sink) Emit(m Message) { m.Platform = s.platform; s.hub.Publish(m) }
func (s sink) Status(state, detail string) {
	s.hub.SetStatus(Status{Platform: s.platform, State: state, Detail: detail})
}
func (s sink) Viewers(n int) { s.hub.SetViewers(s.platform, n) }

// Supervise runs a connector forever, reconnecting with backoff, until ctx ends.
func Supervise(ctx context.Context, hub *Hub, c Connector) {
	out := sink{hub: hub, platform: c.Platform()}
	backoff := 2 * time.Second
	for {
		out.Status("connecting", "")
		start := time.Now()
		err := c.Run(ctx, out)
		if ctx.Err() != nil {
			out.Status("off", "")
			return
		}
		if time.Since(start) > time.Minute {
			backoff = 2 * time.Second // it was healthy for a while; retry fast
		}
		msg := "disconnected"
		if err != nil {
			msg = err.Error()
		}
		log.Printf("[%s] %s (retry in %s)", c.Platform(), msg, backoff)
		out.Status("error", msg)
		select {
		case <-ctx.Done():
			out.Status("off", "")
			return
		case <-time.After(backoff):
		}
		if backoff < time.Minute {
			backoff *= 2
		}
	}
}
