package connectors

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// wsServerText writes one unmasked text frame (server to client).
func wsServerText(w io.Writer, s string) {
	p := []byte(s)
	h := []byte{0x81}
	switch {
	case len(p) < 126:
		h = append(h, byte(len(p)))
	default:
		h = append(h, 126, byte(len(p)>>8), byte(len(p)))
	}
	w.Write(append(h, p...))
}

type followSink struct {
	mu   sync.Mutex
	msgs []chat.Message
}

func (s *followSink) Emit(m chat.Message)   { s.mu.Lock(); s.msgs = append(s.msgs, m); s.mu.Unlock() }
func (s *followSink) Status(string, string) {}
func (s *followSink) got() []chat.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]chat.Message(nil), s.msgs...)
}

func TestTwitchLoginAndFollows(t *testing.T) {
	var polls, refreshed, revoked atomic.Int32
	var subscribed atomic.Value
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2/device", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_id") != TwitchClientID || r.Form.Get("scopes") != twitchScopes {
			http.Error(w, `{"message":"bad"}`, 400)
			return
		}
		io.WriteString(w, `{"device_code":"dev1","user_code":"ABCD1234","verification_uri":"https://www.twitch.tv/activate?device-code=ABCD1234","expires_in":1800,"interval":1}`)
	})
	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.Form.Get("grant_type") {
		case "refresh_token":
			refreshed.Add(1)
			if r.Form.Get("refresh_token") != "ref1" {
				http.Error(w, `{"message":"Invalid refresh token"}`, 400)
				return
			}
			io.WriteString(w, `{"access_token":"acc2","refresh_token":"ref2","expires_in":14000}`)
		default:
			if polls.Add(1) < 2 {
				http.Error(w, `{"status":400,"message":"authorization_pending"}`, 400)
				return
			}
			io.WriteString(w, `{"access_token":"acc1","refresh_token":"ref1","expires_in":14000}`)
		}
	})
	mux.HandleFunc("/oauth2/validate", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"login":"ezggco","user_id":"111"}`)
	})
	mux.HandleFunc("/oauth2/revoke", func(w http.ResponseWriter, r *http.Request) { revoked.Add(1) })
	mux.HandleFunc("/helix/users", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Client-Id") != TwitchClientID || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer acc") {
			http.Error(w, "", 401)
			return
		}
		io.WriteString(w, `{"data":[{"id":"999"}]}`)
	})
	mux.HandleFunc("/helix/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		subscribed.Store(string(b))
		w.WriteHeader(202)
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		conn, rw, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
		rw.Flush()
		wsServerText(conn, `{"metadata":{"message_type":"session_welcome"},"payload":{"session":{"id":"sess1","keepalive_timeout_seconds":10}}}`)
		for i := 0; i < 100 && subscribed.Load() == nil; i++ {
			time.Sleep(20 * time.Millisecond)
		}
		wsServerText(conn, `{"metadata":{"message_type":"notification","subscription_type":"channel.follow"},"payload":{"event":{"user_id":"5","user_login":"newfan","user_name":"NewFan","followed_at":"2026-12-07T15:00:00Z"}}}`)
		time.Sleep(time.Second)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	twitchIDURL, twitchAPIURL, twitchEventSubURL = srv.URL, srv.URL+"/helix", "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws"
	defer func() {
		twitchIDURL, twitchAPIURL, twitchEventSubURL = "https://id.twitch.tv", "https://api.twitch.tv/helix", "wss://eventsub.wss.twitch.tv/ws"
	}()

	path := filepath.Join(t.TempDir(), "twitch-login.json")
	a := NewTwitchAuth(path)
	changed := make(chan struct{}, 4)
	a.OnChange = func() { changed <- struct{}{} }
	dc, err := a.Start()
	if err != nil || dc.UserCode != "ABCD1234" || a.Status().Pending == nil {
		t.Fatalf("start: %+v %v", dc, err)
	}
	select {
	case <-changed:
	case <-time.After(10 * time.Second):
		t.Fatal("login never finished")
	}
	if st := a.Status(); !st.LoggedIn || st.Login != "ezggco" || st.Pending != nil {
		t.Fatalf("status after login: %+v", st)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("token file: %v %v", fi, err)
	}
	if NewTwitchAuth(path).LoggedIn() != "ezggco" {
		t.Fatal("login should be loaded from disk")
	}

	// Follows: subscribes for the channel with the logged-in user as moderator, then emits.
	sink := &followSink{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go twitchFollows(ctx, a, "ezggco", sink)
	for len(sink.got()) == 0 && ctx.Err() == nil {
		time.Sleep(20 * time.Millisecond)
	}
	got := sink.got()
	if len(got) != 1 || got[0].User != "NewFan" || got[0].Alert != "follow" || got[0].ID != "follow:5" {
		t.Fatalf("follows: %+v", got)
	}
	var sub struct {
		Type      string            `json:"type"`
		Condition map[string]string `json:"condition"`
		Transport map[string]string `json:"transport"`
	}
	json.Unmarshal([]byte(subscribed.Load().(string)), &sub)
	if sub.Type != "channel.follow" || sub.Condition["broadcaster_user_id"] != "999" || sub.Condition["moderator_user_id"] != "111" || sub.Transport["session_id"] != "sess1" {
		t.Fatalf("subscription: %+v", sub)
	}
	if a.Status().Follows != "on" {
		t.Fatalf("follows status: %q", a.Status().Follows)
	}

	// Refresh, then logout revokes and forgets.
	if tok, _, err := a.Token(context.Background(), true); err != nil || tok != "acc2" || refreshed.Load() != 1 {
		t.Fatalf("refresh: %q %v", tok, err)
	}
	a.Logout()
	if a.LoggedIn() != "" || revoked.Load() != 1 {
		t.Fatal("logout should forget and revoke")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("logout should delete the token file")
	}
}

func TestTwitchFollowMessage(t *testing.T) {
	if _, ok := twitchFollowMessage([]byte(`{"user_login":"x"}`), "c"); ok {
		t.Fatal("a follow needs a user id")
	}
	m, ok := twitchFollowMessage([]byte(`{"user_id":"7","user_login":"lower"}`), "c")
	if !ok || m.User != "lower" {
		t.Fatalf("falls back to the login: %+v", m)
	}
}
