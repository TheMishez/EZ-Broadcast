package connectors

// Twitch: anonymous read-only IRC over TLS. No login or API key needed for
// chat; logging in with Twitch (twitch_auth.go) adds follows.

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

type Twitch struct {
	Channel string // login name, e.g. "albright55"
	// Auth, when logged in, adds follows (which anonymous chat can't see).
	Auth *TwitchAuth
}

func (t *Twitch) Platform() string { return "twitch" }

func (t *Twitch) Run(ctx context.Context, out chat.Sink) error {
	ch := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(t.Channel), "#"))
	ch = strings.TrimPrefix(ch, "https://www.twitch.tv/")
	ch = strings.TrimPrefix(ch, "twitch.tv/")
	if ch == "" {
		return fmt.Errorf("no channel set")
	}

	vctx, stopViewers := context.WithCancel(ctx)
	defer stopViewers()
	pollViewers(vctx, out, twitchViewers(ch))
	if t.Auth.LoggedIn() != "" {
		go twitchFollows(vctx, t.Auth, ch, out)
	}

	d := &net.Dialer{Timeout: 15 * time.Second}
	conn, err := tls.DialWithDialer(d, "tcp", "irc.chat.twitch.tv:6697", &tls.Config{ServerName: "irc.chat.twitch.tv"})
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); conn.Close() }()
	defer conn.Close()

	send := func(s string) error { _, err := conn.Write([]byte(s + "\r\n")); return err }
	nick := fmt.Sprintf("justinfan%d", 10000+time.Now().UnixNano()%80000)
	for _, l := range []string{
		"CAP REQ :twitch.tv/tags twitch.tv/commands",
		"PASS SCHMOOPIIE",
		"NICK " + nick,
		"JOIN #" + ch,
	} {
		if err := send(l); err != nil {
			return err
		}
	}

	r := bufio.NewReaderSize(conn, 64*1024)
	for {
		// Twitch PINGs about every 5 minutes; anything longer means a dead link.
		_ = conn.SetReadDeadline(time.Now().Add(6 * time.Minute))
		line, err := r.ReadString('\n')
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "PING") {
			_ = send("PONG" + strings.TrimPrefix(line, "PING"))
			continue
		}
		ev := parseIRC(line)
		switch ev.command {
		case "JOIN", "ROOMSTATE":
			out.Status("live", "#"+ch)
		case "NOTICE":
			if strings.Contains(ev.trailing, "does not exist") || strings.Contains(ev.trailing, "suspended") {
				return fmt.Errorf("%s", ev.trailing)
			}
		case "RECONNECT":
			return fmt.Errorf("twitch asked to reconnect")
		case "PRIVMSG", "USERNOTICE":
			if m, ok := twitchMessage(ev, ch); ok {
				out.Emit(m)
			}
		}
	}
}

// ---- IRC parsing (exported via tests) ----

type ircEvent struct {
	tags     map[string]string
	prefix   string
	command  string
	params   []string
	trailing string
}

func parseIRC(line string) ircEvent {
	var ev ircEvent
	if strings.HasPrefix(line, "@") {
		sp := strings.IndexByte(line, ' ')
		if sp < 0 {
			return ev
		}
		ev.tags = parseTags(line[1:sp])
		line = line[sp+1:]
	}
	if strings.HasPrefix(line, ":") {
		sp := strings.IndexByte(line, ' ')
		if sp < 0 {
			return ev
		}
		ev.prefix = line[1:sp]
		line = line[sp+1:]
	}
	if i := strings.Index(line, " :"); i >= 0 {
		ev.trailing = line[i+2:]
		line = line[:i]
	}
	f := strings.Fields(line)
	if len(f) > 0 {
		ev.command = f[0]
		ev.params = f[1:]
	}
	return ev
}

func parseTags(s string) map[string]string {
	tags := map[string]string{}
	for _, kv := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(kv, "=")
		tags[k] = unescapeTag(v)
	}
	return tags
}

func unescapeTag(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			i++
			switch v[i] {
			case 's':
				b.WriteByte(' ')
			case ':':
				b.WriteByte(';')
			case 'r':
				b.WriteByte('\r')
			case 'n':
				b.WriteByte('\n')
			default:
				b.WriteByte(v[i])
			}
			continue
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

func twitchMessage(ev ircEvent, channel string) (chat.Message, bool) {
	user := ev.tags["display-name"]
	if user == "" {
		user, _, _ = strings.Cut(ev.prefix, "!")
	}
	m := chat.Message{
		ID:      ev.tags["id"],
		Kind:    "chat",
		Channel: channel,
		User:    user,
		Color:   ev.tags["color"],
		Parts:   twitchParts(ev.trailing, ev.tags["emotes"]),
	}
	if ts, err := strconv.ParseInt(ev.tags["tmi-sent-ts"], 10, 64); err == nil {
		m.Time = time.UnixMilli(ts)
	}
	if ev.tags["first-msg"] == "1" {
		m.First = "ever" // their first message in this channel
	}
	for _, b := range strings.Split(ev.tags["badges"], ",") {
		if name, _, ok := strings.Cut(b, "/"); ok {
			m.Badges = append(m.Badges, twitchBadge(name))
		}
	}
	if bits := ev.tags["bits"]; bits != "" {
		m.Kind = "donation"
		m.Amount = bits + " bits"
	}
	if ev.command == "USERNOTICE" {
		// subs, resubs, gift subs, raids...
		m.Kind = "sub"
		sys := ev.tags["system-msg"]
		switch ev.tags["msg-id"] {
		case "raid":
			m.Kind = "system"
			m.Alert = "raid"
			if n := ev.tags["msg-param-viewerCount"]; n != "" && n != "0" {
				m.Amount = n + " viewers"
			}
		case "submysterygift", "anonsubmysterygift":
			m.Alert = "gift" // "X is gifting 10 subs": one alert for the lot
			m.Count, _ = strconv.Atoi(ev.tags["msg-param-mass-gift-count"])
		case "subgift", "anonsubgift":
			m.Alert = "gift"
			m.Count = 1
			if ev.tags["msg-param-community-gift-id"] != "" {
				m.Alert = "none" // one recipient of a mystery gift already alerted above
			}
		}
		if sys == "" && ev.trailing == "" {
			return m, false
		}
		parts := chat.TextParts(sys)
		if ev.trailing != "" {
			if len(parts) > 0 {
				parts = append(parts, chat.Part{Type: "text", Text: " — "})
			}
			parts = append(parts, m.Parts...)
		}
		m.Parts = parts
	}
	return m, true
}

func twitchBadge(name string) string {
	switch name {
	case "broadcaster":
		return "broadcaster"
	case "moderator":
		return "mod"
	case "vip":
		return "vip"
	case "subscriber", "founder":
		return "sub"
	case "verified", "partner":
		return "verified"
	}
	return name
}

// twitchParts splits text using the emotes tag: "25:0-4,12-16/1902:6-10".
// Positions are code-point indexes.
func twitchParts(text, emotes string) []chat.Part {
	if emotes == "" {
		return chat.TextParts(text)
	}
	type span struct {
		start, end int
		id         string
	}
	var spans []span
	for _, e := range strings.Split(emotes, "/") {
		id, ranges, ok := strings.Cut(e, ":")
		if !ok {
			continue
		}
		for _, r := range strings.Split(ranges, ",") {
			a, b, ok := strings.Cut(r, "-")
			if !ok {
				continue
			}
			s, err1 := strconv.Atoi(a)
			en, err2 := strconv.Atoi(b)
			if err1 == nil && err2 == nil && s <= en {
				spans = append(spans, span{s, en, id})
			}
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	runes := []rune(text)
	var parts []chat.Part
	pos := 0
	for _, s := range spans {
		if s.start < pos || s.end >= len(runes) {
			continue
		}
		if s.start > pos {
			parts = append(parts, chat.Part{Type: "text", Text: string(runes[pos:s.start])})
		}
		parts = append(parts, chat.Part{
			Type: "emote",
			Text: string(runes[s.start : s.end+1]),
			URL:  "https://static-cdn.jtvnw.net/emoticons/v2/" + s.id + "/default/dark/2.0",
		})
		pos = s.end + 1
	}
	if pos < len(runes) {
		parts = append(parts, chat.Part{Type: "text", Text: string(runes[pos:])})
	}
	return parts
}
