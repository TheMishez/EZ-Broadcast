package connectors

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

type testSink struct {
	mu     sync.Mutex
	msgs   []chat.Message
	states []string
}

func (s *testSink) Emit(m chat.Message) { s.mu.Lock(); s.msgs = append(s.msgs, m); s.mu.Unlock() }
func (s *testSink) Status(st, d string) { s.mu.Lock(); s.states = append(s.states, st); s.mu.Unlock() }

// A fake Centrifugo: checks connect + subscribe tokens, pings, then pushes a
// chat message and a non-chat event in one frame.
func TestRazoCentrifugoFlow(t *testing.T) {
	got := make(chan map[string]any, 10)
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + wsGUID))
		conn, brw, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			base64.StdEncoding.EncodeToString(h[:]) + "\r\n\r\n")
		brw.Flush()
		rd := bufio.NewReader(conn)
		read := func() map[string]any {
			_, _, p, err := readFrame(rd)
			if err != nil {
				return nil
			}
			var v map[string]any
			json.Unmarshal(p, &v)
			got <- v
			return v
		}
		write := func(s string) { writeFrame(conn, 0x1, []byte(s), false) }

		c := read() // connect
		write(`{"id":` + jsonNum(c["id"]) + `,"connect":{"client":"abc","version":"6","expires":false}}`)
		s := read() // subscribe
		write(`{"id":` + jsonNum(s["id"]) + `,"subscribe":{}}`)
		write(`{}`) // ping
		read()      // pong
		write(`{"push":{"channel":"chat:1","pub":{"data":{"event":"chat.message","payload":{"id":"m1","body":"yo","author":{"username":"a","displayName":"A"},"badges":{}}}}}}` + "\n" +
			`{"push":{"channel":"chat:1","pub":{"data":{"event":"gift.goal","payload":{}}}}}`)
		time.Sleep(300 * time.Millisecond)
	}))
	defer ws.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/lesspainlv/realtime" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"mode": "centrifugo", "url": "wss://placeholder", "token": "T1", "channel": "chat:1", "subscriptionToken": "S1"})
	}))
	defer api.Close()

	old := razoAPIBase
	razoAPIBase = api.URL
	defer func() { razoAPIBase = old }()
	// The access URL must be wss:// in production; point the dial at the test server.
	oldDial := razoDialURL
	razoDialURL = func(string) string { return "ws" + strings.TrimPrefix(ws.URL, "http") }
	defer func() { razoDialURL = oldDial }()

	sink := &testSink{}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	(&Razo{Channel: "razo.tv/watch/LessPainLV"}).Run(ctx, sink)

	c, s, pong := <-got, <-got, <-got
	if c["connect"].(map[string]any)["token"] != "T1" {
		t.Fatalf("connect = %v", c)
	}
	sub := s["subscribe"].(map[string]any)
	if sub["channel"] != "chat:1" || sub["token"] != "S1" {
		t.Fatalf("subscribe = %v", s)
	}
	if len(pong) != 0 {
		t.Fatalf("pong = %v", pong)
	}
	if len(sink.msgs) != 1 || sink.msgs[0].User != "A" || sink.msgs[0].Parts[0].Text != "yo" {
		t.Fatalf("msgs = %+v", sink.msgs)
	}
	if !strings.Contains(strings.Join(sink.states, ","), "live") {
		t.Fatalf("states = %v", sink.states)
	}
}

func jsonNum(v any) string { b, _ := json.Marshal(v); return string(b) }
