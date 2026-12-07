package connectors

// Kick: chat is broadcast over Pusher WebSockets (public, read-only).
// We need the channel's numeric chatroom ID, which we look up from the channel
// name. Kick's site sometimes blocks non-browser lookups; if so, the user can
// paste the chatroom ID in settings and we skip the lookup.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// Pusher app key and cluster used by kick.com's own web client. Kick rotates
// these (the old 32cbd69e… key stopped working in late 2026), so each connect
// asks Kick for the current ones and only falls back to these. Overridable in
// config.
const (
	defaultKickPusherKey     = "34bf7a0ff419a2a775b9"
	defaultKickPusherCluster = "us2"
)

type Kick struct {
	Channel    string // slug, e.g. "xqc"
	ChatroomID int64  // optional override
	PusherKey  string // optional override
}

func (k *Kick) Platform() string { return "kick" }

func (k *Kick) Run(ctx context.Context, out chat.Sink) error {
	slug := strings.ToLower(strings.TrimSpace(k.Channel))
	slug = strings.TrimPrefix(strings.TrimPrefix(slug, "https://"), "kick.com/")
	if slug == "" && k.ChatroomID == 0 {
		return fmt.Errorf("no channel set")
	}
	room := k.ChatroomID
	var channelID int64
	if slug != "" {
		var err error
		var lookedUp int64
		channelID, lookedUp, err = kickChannel(ctx, slug)
		if err != nil && room == 0 {
			return fmt.Errorf("couldn't look up chatroom for %q (%v) — paste the chatroom ID in settings", slug, err)
		}
		if room == 0 {
			room = lookedUp
		}
	}
	if slug != "" {
		vctx, stopViewers := context.WithCancel(ctx)
		defer stopViewers()
		pollViewers(vctx, out, kickViewers(slug))
	}
	key, cluster := k.PusherKey, defaultKickPusherCluster
	if key == "" {
		key = defaultKickPusherKey
		if channelID != 0 {
			if k2, c2, err := kickPusherCredentials(ctx, channelID); err == nil {
				key, cluster = k2, c2
			}
		}
	}

	ws, err := wsDial("wss://ws-"+cluster+".pusher.com/app/"+key+"?protocol=7&client=js&version=8.4.0&flash=false",
		http.Header{"Origin": {"https://kick.com"}, "User-Agent": {userAgent}})
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); ws.Close() }()
	defer ws.Close()

	// Pusher drops clients that stay silent past its activity timeout (~120s).
	pingDone := make(chan struct{})
	defer close(pingDone)
	go func() {
		t := time.NewTicker(60 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-pingDone:
				return
			case <-t.C:
				_ = ws.WriteText(`{"event":"pusher:ping","data":{}}`)
			}
		}
	}()

	channel := fmt.Sprintf("chatrooms.%d.v2", room)
	for {
		_ = ws.SetReadDeadline(time.Now().Add(3 * time.Minute))
		raw, err := ws.ReadText()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		var env struct {
			Event   string `json:"event"`
			Channel string `json:"channel"`
			Data    string `json:"data"`
		}
		if json.Unmarshal([]byte(raw), &env) != nil {
			continue
		}
		switch env.Event {
		case "pusher:connection_established":
			sub := fmt.Sprintf(`{"event":"pusher:subscribe","data":{"auth":"","channel":%q}}`, channel)
			if err := ws.WriteText(sub); err != nil {
				return err
			}
		case "pusher_internal:subscription_succeeded":
			label := slug
			if label == "" {
				label = "room " + strconv.FormatInt(room, 10)
			}
			out.Status("live", label)
		case "pusher:ping":
			_ = ws.WriteText(`{"event":"pusher:pong","data":{}}`)
		case "pusher:error":
			return fmt.Errorf("pusher error: %s", env.Data)
		case `App\Events\ChatMessageEvent`:
			if m, ok := kickMessage(env.Data, slug); ok {
				out.Emit(m)
			}
		case `App\Events\StreamHostEvent`:
			if m, ok := kickHostEvent(env.Data, slug); ok {
				out.Emit(m)
			}
		case `App\Events\SubscriptionEvent`, `App\Events\GiftedSubscriptionsEvent`:
			if m, ok := kickSubEvent(env.Event, env.Data, slug); ok {
				out.Emit(m)
			}
		}
	}
}

// kickChannel looks up a channel's numeric ID and its chatroom ID.
func kickChannel(ctx context.Context, slug string) (channelID, chatroomID int64, err error) {
	body, err := httpGet(ctx, "https://kick.com/api/v2/channels/"+slug, map[string]string{"Accept": "application/json"})
	if err != nil {
		return 0, 0, err
	}
	var v struct {
		ID       int64 `json:"id"`
		Chatroom struct {
			ID int64 `json:"id"`
		} `json:"chatroom"`
	}
	if err := json.Unmarshal(body, &v); err != nil || v.Chatroom.ID == 0 {
		return 0, 0, fmt.Errorf("unexpected response")
	}
	return v.ID, v.Chatroom.ID, nil
}

// kickPusherCredentials asks Kick which Pusher app key and cluster its chat
// uses right now, the same way kick.com's web client does.
func kickPusherCredentials(ctx context.Context, channelID int64) (key, cluster string, err error) {
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	clientID := fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:])
	body := fmt.Sprintf(`{"client":{"id":%q,"type":"web"},"capabilities":{"accepted_providers":[{"provider":"pusher"}]}}`, clientID)
	b, err := httpPostJSON(ctx, fmt.Sprintf("https://web.kick.com/api/v1/realtime/channels/%d/chat/connection", channelID), body,
		map[string]string{"Accept": "application/json", "Origin": "https://kick.com", "Referer": "https://kick.com/", "X-App-Platform": "web"})
	if err != nil {
		return "", "", err
	}
	return parseKickPusherCredentials(b)
}

var (
	pusherKey     = regexp.MustCompile(`^[a-z0-9]{8,64}$`)
	pusherCluster = regexp.MustCompile(`^[a-z0-9-]{2,16}$`)
)

func parseKickPusherCredentials(b []byte) (key, cluster string, err error) {
	var v struct {
		Data struct {
			Connections []struct {
				Provider    string `json:"provider"`
				Credentials struct {
					AppKey  string `json:"app_key"`
					Cluster string `json:"cluster"`
				} `json:"credentials"`
			} `json:"connections"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return "", "", err
	}
	for _, c := range v.Data.Connections {
		if c.Provider == "pusher" && pusherKey.MatchString(c.Credentials.AppKey) && pusherCluster.MatchString(c.Credentials.Cluster) {
			return c.Credentials.AppKey, c.Credentials.Cluster, nil
		}
	}
	return "", "", fmt.Errorf("no pusher connection offered")
}

type kickChatEvent struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`
	Sender    struct {
		Username string `json:"username"`
		Identity struct {
			Color  string `json:"color"`
			Badges []struct {
				Type string `json:"type"`
			} `json:"badges"`
		} `json:"identity"`
	} `json:"sender"`
}

// The event's data field is a JSON string containing JSON.
func kickMessage(data, channel string) (chat.Message, bool) {
	var e kickChatEvent
	if err := json.Unmarshal([]byte(data), &e); err != nil || e.Sender.Username == "" {
		return chat.Message{}, false
	}
	m := chat.Message{
		ID:      e.ID,
		Kind:    "chat",
		Channel: channel,
		User:    e.Sender.Username,
		Color:   e.Sender.Identity.Color,
		Parts:   kickParts(e.Content),
	}
	if t, err := time.Parse(time.RFC3339, e.CreatedAt); err == nil {
		m.Time = t
	}
	for _, b := range e.Sender.Identity.Badges {
		switch b.Type {
		case "broadcaster":
			m.Badges = append(m.Badges, "broadcaster")
		case "moderator":
			m.Badges = append(m.Badges, "mod")
		case "vip", "og":
			m.Badges = append(m.Badges, "vip")
		case "subscriber", "founder", "sub_gifter":
			m.Badges = append(m.Badges, "sub")
		case "verified":
			m.Badges = append(m.Badges, "verified")
		}
	}
	return m, true
}

// kickSubEvent turns Kick's subscription events into a "sub" line (and an alert).
func kickSubEvent(event, data, channel string) (chat.Message, bool) {
	var e struct {
		Username        string   `json:"username"`
		Months          int      `json:"months"`
		GifterUsername  string   `json:"gifter_username"`
		GiftedUsernames []string `json:"gifted_usernames"`
	}
	if json.Unmarshal([]byte(data), &e) != nil {
		return chat.Message{}, false
	}
	m := chat.Message{Kind: "sub", Channel: channel, Time: time.Now()}
	if strings.HasSuffix(event, "GiftedSubscriptionsEvent") {
		n := len(e.GiftedUsernames)
		if n == 0 {
			return m, false
		}
		m.User = e.GifterUsername
		if m.User == "" {
			m.User = "Anonymous"
		}
		text := "gifted a sub to " + e.GiftedUsernames[0] + "!"
		if n > 1 {
			text = fmt.Sprintf("gifted %d subs!", n)
		}
		m.Parts = chat.TextParts(text)
		m.Alert = "gift"
		m.Count = n
		m.ID = fmt.Sprintf("gift-%s-%d-%d", m.User, n, m.Time.UnixNano())
		return m, true
	}
	if e.Username == "" {
		return m, false
	}
	m.User = e.Username
	text := "subscribed!"
	if e.Months > 1 {
		text = fmt.Sprintf("subscribed for %d months!", e.Months)
	}
	m.Parts = chat.TextParts(text)
	m.ID = fmt.Sprintf("sub-%s-%d", m.User, m.Time.UnixNano())
	return m, true
}

// kickHostEvent is Kick's raid: another channel sending its viewers over.
func kickHostEvent(data, channel string) (chat.Message, bool) {
	var e struct {
		HostUsername    string `json:"host_username"`
		NumberViewers   int    `json:"number_viewers"`
		OptionalMessage string `json:"optional_message"`
	}
	if json.Unmarshal([]byte(data), &e) != nil || e.HostUsername == "" {
		return chat.Message{}, false
	}
	m := chat.Message{Kind: "system", Alert: "raid", Channel: channel, User: e.HostUsername, Time: time.Now(),
		Parts: chat.TextParts("is raiding the channel!")}
	if e.NumberViewers > 0 {
		m.Amount = fmt.Sprintf("%d viewers", e.NumberViewers)
	}
	if msg := strings.TrimSpace(e.OptionalMessage); msg != "" {
		m.Parts = chat.TextParts("is raiding the channel! " + msg)
	}
	m.ID = fmt.Sprintf("raid-%s-%d", m.User, m.Time.UnixNano())
	return m, true
}

var kickEmoteRe = regexp.MustCompile(`\[emote:(\d+):([^\]]*)\]`)

func kickParts(s string) []chat.Part {
	var parts []chat.Part
	pos := 0
	for _, loc := range kickEmoteRe.FindAllStringSubmatchIndex(s, -1) {
		if loc[0] > pos {
			parts = append(parts, chat.Part{Type: "text", Text: s[pos:loc[0]]})
		}
		parts = append(parts, chat.Part{
			Type: "emote",
			Text: s[loc[4]:loc[5]],
			URL:  "https://files.kick.com/emotes/" + s[loc[2]:loc[3]] + "/fullsize",
		})
		pos = loc[1]
	}
	if pos < len(s) {
		parts = append(parts, chat.Part{Type: "text", Text: s[pos:]})
	}
	return parts
}
