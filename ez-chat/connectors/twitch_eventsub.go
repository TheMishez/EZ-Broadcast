package connectors

// Twitch follows, over EventSub WebSockets. Needs the streamer (or one of the
// channel's mods) logged in to Twitch in EZ Chat; anonymous chat can't see follows.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// errTwitchNotMod: the logged-in account can't read this channel's follows.
var errTwitchNotMod = errors.New("log in as the channel's owner (or one of its mods) to get follows")

// twitchFollows keeps a follows subscription up until ctx ends, reconnecting
// with a growing pause when something goes wrong.
func twitchFollows(ctx context.Context, auth *TwitchAuth, channel string, out chat.Sink) {
	wait := 15 * time.Second
	for ctx.Err() == nil {
		err := twitchFollowsOnce(ctx, auth, channel, out)
		if ctx.Err() != nil {
			return
		}
		switch {
		case errors.Is(err, errTwitchLoggedOut):
			auth.setFollows("Log in with Twitch to get follows.")
			return
		case errors.Is(err, errTwitchNotMod):
			auth.setFollows(err.Error())
			wait = 10 * time.Minute
		case err != nil:
			auth.setFollows("Reconnecting: " + err.Error())
			log.Printf("twitch follows: %v", err)
		}
		if !sleepCtx(ctx, wait) {
			return
		}
		wait = min(wait*2, 10*time.Minute)
	}
}

// twitchHelix calls the Twitch API with the login's token, refreshing it once on a 401.
func twitchHelix(ctx context.Context, auth *TwitchAuth, method, path string, body any) ([]byte, int, error) {
	for try := 0; ; try++ {
		tok, _, err := auth.Token(ctx, try > 0)
		if err != nil {
			return nil, 0, err
		}
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, twitchAPIURL+path, rd)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Client-Id", TwitchClientID)
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, 0, err
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == 401 && try == 0 {
			continue
		}
		return b, resp.StatusCode, err
	}
}

type eventSubMsg struct {
	Metadata struct {
		Type    string `json:"message_type"`
		SubType string `json:"subscription_type"`
	} `json:"metadata"`
	Payload struct {
		Session struct {
			ID           string `json:"id"`
			Keepalive    int    `json:"keepalive_timeout_seconds"`
			ReconnectURL string `json:"reconnect_url"`
		} `json:"session"`
		Event json.RawMessage `json:"event"`
	} `json:"payload"`
}

// eventSubWelcome reads messages until the session welcome.
func eventSubWelcome(ws *wsConn) (eventSubMsg, error) {
	for {
		_ = ws.SetReadDeadline(time.Now().Add(30 * time.Second))
		raw, err := ws.ReadText()
		if err != nil {
			return eventSubMsg{}, err
		}
		var m eventSubMsg
		if json.Unmarshal([]byte(raw), &m) == nil && m.Metadata.Type == "session_welcome" && m.Payload.Session.ID != "" {
			return m, nil
		}
	}
}

// twitchFollowMessage turns a channel.follow event into a follow line.
func twitchFollowMessage(event json.RawMessage, channel string) (chat.Message, bool) {
	var e struct {
		UserID     string `json:"user_id"`
		UserLogin  string `json:"user_login"`
		UserName   string `json:"user_name"`
		FollowedAt string `json:"followed_at"`
	}
	if json.Unmarshal(event, &e) != nil || e.UserID == "" {
		return chat.Message{}, false
	}
	m := chat.Message{ID: "follow:" + e.UserID, Kind: "system", Alert: "follow", Channel: channel,
		User: cmp.Or(e.UserName, e.UserLogin), Parts: chat.TextParts("followed"), Time: time.Now()}
	if t, err := time.Parse(time.RFC3339, e.FollowedAt); err == nil {
		m.Time = t
	}
	return m, true
}

func twitchFollowsOnce(ctx context.Context, auth *TwitchAuth, channel string, out chat.Sink) error {
	b, code, err := twitchHelix(ctx, auth, "GET", "/users?login="+url.QueryEscape(channel), nil)
	if err != nil {
		return err
	}
	var users struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if code != 200 || json.Unmarshal(b, &users) != nil || len(users.Data) == 0 {
		return fmt.Errorf("couldn't find Twitch channel %q (%d)", channel, code)
	}
	broadcaster := users.Data[0].ID

	ws, err := wsDial(twitchEventSubURL, http.Header{"User-Agent": {userAgent}})
	if err != nil {
		return err
	}
	defer func() { ws.Close() }()
	go func() { <-ctx.Done(); ws.Close() }()
	welcome, err := eventSubWelcome(ws)
	if err != nil {
		return err
	}
	_, me, err := auth.Token(ctx, false)
	if err != nil {
		return err
	}
	sub := map[string]any{
		"type": "channel.follow", "version": "2",
		"condition": map[string]string{"broadcaster_user_id": broadcaster, "moderator_user_id": me},
		"transport": map[string]string{"method": "websocket", "session_id": welcome.Payload.Session.ID},
	}
	b, code, err = twitchHelix(ctx, auth, "POST", "/eventsub/subscriptions", sub)
	if err != nil {
		return err
	}
	switch {
	case code == 403:
		return errTwitchNotMod
	case code != 202:
		return fmt.Errorf("Twitch refused the follows subscription (%d %s)", code, twitchErrMessage(b))
	}
	auth.setFollows("on")

	keepalive := time.Duration(max(welcome.Payload.Session.Keepalive, 10)) * time.Second
	for {
		_ = ws.SetReadDeadline(time.Now().Add(keepalive + 15*time.Second))
		raw, err := ws.ReadText()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		var m eventSubMsg
		if json.Unmarshal([]byte(raw), &m) != nil {
			continue
		}
		switch m.Metadata.Type {
		case "notification":
			if m.Metadata.SubType == "channel.follow" {
				if f, ok := twitchFollowMessage(m.Payload.Event, channel); ok {
					out.Emit(f)
				}
			}
		case "session_reconnect":
			// Twitch moves us to another server; the subscription comes along.
			if u, err := url.Parse(m.Payload.Session.ReconnectURL); err != nil || u.Scheme != "wss" && !strings.HasPrefix(twitchEventSubURL, "ws://") {
				return errors.New("bad EventSub reconnect URL")
			}
			next, err := wsDial(m.Payload.Session.ReconnectURL, http.Header{"User-Agent": {userAgent}})
			if err != nil {
				return err
			}
			if _, err := eventSubWelcome(next); err != nil {
				next.Close()
				return err
			}
			old := ws
			ws = next
			old.Close()
			go func(c *wsConn) { <-ctx.Done(); c.Close() }(next)
		case "revocation":
			return errors.New("Twitch ended the follows subscription")
		}
	}
}
