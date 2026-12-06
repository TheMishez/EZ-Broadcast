package connectors

// Razo: chat is pushed over Centrifugo (JSON protocol over WebSocket), the same
// way razo.tv's own web player gets it. Not an official API: Razo hasn't
// published one yet, so this follows what their site does and may need
// updating if they change it.
//
//   1. GET https://razo.tv/api/chat/<channel>/realtime
//      -> {"mode":"centrifugo","url":"wss://…","token":"…","channel":"…","subscriptionToken":"…"}
//   2. Connect to url, send connect{token}, then subscribe{channel, subscriptionToken}.
//   3. Publications carry {"event":"chat.message","payload":{…}}.
// Tokens expire; when the server says so we fetch fresh ones and refresh in place.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// Overridden in tests.
var (
	razoAPIBase = "https://razo.tv/api"
	razoDialURL = func(u string) string { return u }
)

type Razo struct {
	Channel string // username from razo.tv/watch/<name>
}

func (r *Razo) Platform() string { return "razo" }

type razoAccess struct {
	Mode              string `json:"mode"`
	URL               string `json:"url"`
	Token             string `json:"token"`
	Channel           string `json:"channel"`
	SubscriptionToken string `json:"subscriptionToken"`
}

func razoChannelName(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"https://", "http://", "www.", "razo.tv/", "watch/", "@"} {
		s = strings.TrimPrefix(s, p)
	}
	return strings.ToLower(strings.Trim(s, "/"))
}

func razoFetchAccess(ctx context.Context, channel string) (razoAccess, error) {
	var a razoAccess
	body, err := httpGet(ctx, razoAPIBase+"/chat/"+url.PathEscape(channel)+"/realtime",
		map[string]string{"Accept": "application/json", "Referer": "https://razo.tv/watch/" + channel})
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return a, fmt.Errorf("no Razo channel called %q", channel)
		}
		return a, err
	}
	if err := json.Unmarshal(body, &a); err != nil {
		return a, fmt.Errorf("unexpected response from Razo")
	}
	if a.Mode != "centrifugo" {
		return a, fmt.Errorf("Razo chat is in %q mode, which EZ Chat doesn't support yet", a.Mode)
	}
	if !strings.HasPrefix(a.URL, "wss://") || a.Channel == "" {
		return a, fmt.Errorf("unexpected response from Razo")
	}
	return a, nil
}

// Centrifugo reply / push envelope (JSON protocol, one or more per frame, newline separated).
type razoReply struct {
	ID    uint32 `json:"id"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Connect *struct {
		Expires bool `json:"expires"`
		TTL     int  `json:"ttl"`
	} `json:"connect"`
	Subscribe *struct {
		Expires bool `json:"expires"`
		TTL     int  `json:"ttl"`
	} `json:"subscribe"`
	Refresh *struct {
		Expires bool `json:"expires"`
		TTL     int  `json:"ttl"`
	} `json:"refresh"`
	SubRefresh *struct {
		Expires bool `json:"expires"`
		TTL     int  `json:"ttl"`
	} `json:"sub_refresh"`
	Push *struct {
		Channel string `json:"channel"`
		Pub     *struct {
			Data json.RawMessage `json:"data"`
		} `json:"pub"`
		Disconnect *struct {
			Code   int    `json:"code"`
			Reason string `json:"reason"`
		} `json:"disconnect"`
	} `json:"push"`
}

func (r *Razo) Run(ctx context.Context, out chat.Sink) error {
	name := razoChannelName(r.Channel)
	if name == "" {
		return fmt.Errorf("no channel set")
	}
	acc, err := razoFetchAccess(ctx, name)
	if err != nil {
		return err
	}

	ws, err := wsDial(razoDialURL(acc.URL), http.Header{"Origin": {"https://razo.tv"}, "User-Agent": {userAgent}})
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); ws.Close() }()
	defer ws.Close()

	var sendMu sync.Mutex
	nextID := uint32(0)
	send := func(method string, params any) (uint32, error) {
		sendMu.Lock()
		defer sendMu.Unlock()
		nextID++
		b, _ := json.Marshal(map[string]any{"id": nextID, method: params})
		return nextID, ws.WriteText(string(b))
	}
	connectID, err := send("connect", map[string]any{"token": acc.Token, "name": "js"})
	if err != nil {
		return err
	}
	subID := uint32(0)

	// Tokens expire: Centrifugo tells us the TTL in its replies. Shortly before
	// that, fetch fresh tokens over HTTP and send them as refresh / sub_refresh.
	// Runs beside the reader so reads never need to time out for it.
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	refreshErr := make(chan error, 1)
	schedule := func(subscription bool, expires bool, ttl int) {
		if !expires || ttl <= 0 {
			return
		}
		lead := ttl / 5
		if lead > 60 {
			lead = 60
		}
		go func() {
			select {
			case <-runCtx.Done():
				return
			case <-time.After(time.Duration(ttl-lead) * time.Second):
			}
			fresh, err := razoFetchAccess(runCtx, name)
			if err == nil && fresh.Channel != acc.Channel {
				err = fmt.Errorf("Razo chat channel changed, reconnecting")
			}
			if err == nil {
				if subscription {
					_, err = send("sub_refresh", map[string]any{"channel": acc.Channel, "token": fresh.SubscriptionToken})
				} else {
					_, err = send("refresh", map[string]any{"token": fresh.Token})
				}
			}
			if err != nil {
				select {
				case refreshErr <- err:
				default:
				}
				ws.Close() // unblock the reader
			}
		}()
	}
	unknownLogged := false

	for {
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second)) // Centrifugo pings every ~25s
		raw, err := ws.ReadText()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			select {
			case rerr := <-refreshErr:
				return rerr
			default:
			}
			return err
		}

		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if line == "{}" { // server ping
				if err := ws.WriteText("{}"); err != nil {
					return err
				}
				continue
			}
			var rep razoReply
			if json.Unmarshal([]byte(line), &rep) != nil {
				continue
			}
			if rep.Error != nil {
				return fmt.Errorf("Razo chat error %d: %s", rep.Error.Code, rep.Error.Message)
			}
			switch {
			case rep.ID != 0 && rep.ID == connectID && rep.Connect != nil:
				schedule(false, rep.Connect.Expires, rep.Connect.TTL)
				params := map[string]any{"channel": acc.Channel}
				if acc.SubscriptionToken != "" {
					params["token"] = acc.SubscriptionToken
				}
				if subID, err = send("subscribe", params); err != nil {
					return err
				}
			case rep.ID != 0 && rep.ID == subID && rep.Subscribe != nil:
				schedule(true, rep.Subscribe.Expires, rep.Subscribe.TTL)
				out.Status("live", name)
			case rep.Refresh != nil:
				schedule(false, rep.Refresh.Expires, rep.Refresh.TTL)
			case rep.SubRefresh != nil:
				schedule(true, rep.SubRefresh.Expires, rep.SubRefresh.TTL)
			case rep.Push != nil && rep.Push.Disconnect != nil:
				return fmt.Errorf("Razo closed the chat connection: %s", rep.Push.Disconnect.Reason)
			case rep.Push != nil && rep.Push.Pub != nil:
				m, ok, known := razoMessage(rep.Push.Pub.Data, name)
				if ok {
					out.Emit(m)
				} else if !known && !unknownLogged {
					// First message we couldn't read: log it so a format change is easy to spot.
					unknownLogged = true
					log.Printf("[razo] unrecognised chat message: %.300s", string(rep.Push.Pub.Data))
				}
			}
		}
	}
}

type razoPayload struct {
	ID        string          `json:"id"`
	Body      string          `json:"body"`
	CreatedAt json.RawMessage `json:"createdAt"`
	Deleted   bool            `json:"deleted"`
	System    string          `json:"system"`
	Official  bool            `json:"official"`
	Author    *struct {
		Username    string  `json:"username"`
		DisplayName string  `json:"displayName"`
		NameColor   *string `json:"nameColor"`
	} `json:"author"`
	// Some messages carry the author at the top level instead
	Username    string  `json:"username"`
	DisplayName string  `json:"displayName"`
	NameColor   *string `json:"nameColor"`
	Badges      struct {
		Owner      bool `json:"owner"`
		Moderator  bool `json:"moderator"`
		Subscriber bool `json:"subscriber"`
		VIP        bool `json:"vip"`
		Founder    bool `json:"founder"`
		Bot        bool `json:"bot"`
	} `json:"badges"`
}

// razoMessage turns a publication into a chat message.
// known is false when the data isn't in the shape we expect (worth logging).
func razoMessage(data json.RawMessage, channel string) (m chat.Message, ok, known bool) {
	var env struct {
		Event   string      `json:"event"`
		Payload razoPayload `json:"payload"`
	}
	if err := json.Unmarshal(data, &env); err != nil || env.Event == "" {
		return m, false, false
	}
	if env.Event != "chat.message" {
		return m, false, true // other events (deletes, gifts, raids…) aren't shown
	}
	p := env.Payload
	if p.Deleted || strings.TrimSpace(p.Body) == "" {
		return m, false, true
	}
	user, color := p.DisplayName, p.NameColor
	if p.Author != nil {
		user, color = p.Author.DisplayName, p.Author.NameColor
		if user == "" {
			user = p.Author.Username
		}
	}
	if user == "" {
		user = p.Username
	}
	if user == "" && p.System == "" && !p.Official {
		return m, false, false
	}
	m = chat.Message{
		ID:      p.ID,
		Kind:    "chat",
		Channel: channel,
		User:    user,
		Parts:   chat.TextParts(p.Body),
		Time:    razoTime(p.CreatedAt),
	}
	if color != nil {
		m.Color = *color
	}
	if p.System != "" || p.Official {
		// Razo's own bot / announcements ("X checked in! Streak: 3 days")
		m.Kind = "system"
		if m.User == "" {
			m.User = "RAZO"
		}
	}
	b := p.Badges
	if b.Owner {
		m.Badges = append(m.Badges, "broadcaster")
	}
	if b.Moderator {
		m.Badges = append(m.Badges, "mod")
	}
	if b.VIP {
		m.Badges = append(m.Badges, "vip")
	}
	if b.Subscriber || b.Founder {
		m.Badges = append(m.Badges, "sub")
	}
	return m, true, true
}

// createdAt may be an ISO timestamp or epoch milliseconds.
func razoTime(raw json.RawMessage) time.Time {
	s := strings.Trim(string(raw), `"`)
	if s == "" || s == "null" {
		return time.Now()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.UnixMilli(ms)
	}
	return time.Now()
}
