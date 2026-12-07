package connectors

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTikTokName(t *testing.T) {
	for in, want := range map[string]string{
		"@EZGGco": "ezggco", "ezggco": "ezggco", "https://www.tiktok.com/@ezggco/live": "ezggco",
		"tiktok.com/@ezggco": "ezggco", " @ezggco/ ": "ezggco",
	} {
		if got := tiktokName(in); got != want {
			t.Errorf("tiktokName(%q) = %q, want %q", in, got, want)
		}
	}
}

func ttUser(nick, handle string) []byte {
	return (&pbWriter{}).uint(1, 42).str(3, nick).str(38, handle).b
}

func ttChat(id uint64, nick, text string, mod, host bool) []byte {
	common := (&pbWriter{}).str(1, "WebcastChatMessage").uint(2, id).uint(4, 1700000000000).b
	ident := (&pbWriter{})
	if mod {
		ident.uint(5, 1)
	}
	if host {
		ident.uint(6, 1)
	}
	return (&pbWriter{}).bytes(1, common).bytes(2, ttUser(nick, "h_"+nick)).str(3, text).bytes(18, ident.b).b
}

func ttGift(nick, name string, typ, count uint64, end bool) []byte {
	gift := (&pbWriter{}).uint(11, typ).uint(12, 1).str(16, name).b
	w := (&pbWriter{}).uint(5, count).bytes(7, ttUser(nick, "")).bytes(15, gift)
	if end {
		w.uint(9, 1)
	}
	return w.b
}

func ttFetch(msgs map[string][][]byte, ext string, ack bool, push string) []byte {
	w := &pbWriter{}
	id := uint64(100)
	for _, method := range []string{"WebcastChatMessage", "WebcastGiftMessage", "WebcastSocialMessage", "WebcastControlMessage", "WebcastLikeMessage"} {
		for _, p := range msgs[method] {
			id++
			w.bytes(1, (&pbWriter{}).str(1, method).bytes(2, p).uint(3, id).b)
		}
	}
	w.str(2, "cur1").str(5, ext)
	w.bytes(7, (&pbWriter{}).str(1, "imprp").str(2, "XYZ").b)
	if ack {
		w.uint(9, 1)
	}
	w.str(10, push)
	return w.b
}

func TestTikTokMessages(t *testing.T) {
	fr, err := tiktokParseFetch(ttFetch(map[string][][]byte{
		"WebcastChatMessage": {ttChat(7, "Ana", "hi chat", true, false), ttChat(8, "", "", false, false)},
		"WebcastGiftMessage": {ttGift("Bo", "Rose", 1, 3, false), ttGift("Bo", "Rose", 1, 5, true), ttGift("Cy", "Galaxy", 2, 1, false)},
		"WebcastSocialMessage": {
			(&pbWriter{}).bytes(2, ttUser("Dee", "dee_h")).uint(4, 1).b, // follow
			(&pbWriter{}).bytes(2, ttUser("Eve", "eve_h")).uint(4, 3).b, // share: skipped
		},
		"WebcastLikeMessage": {{0x08, 0x01}},
	}, "ext", true, "wss://push"))
	if err != nil {
		t.Fatal(err)
	}
	if fr.cursor != "cur1" || fr.internalExt != "ext" || !fr.needAck || fr.pushServer != "wss://push" || fr.routeParams["imprp"] != "XYZ" {
		t.Fatalf("fetch fields: %+v", fr)
	}
	var lines []string
	for _, raw := range fr.messages {
		m, ok, _ := tiktokMessage(raw, "ezggco")
		if ok {
			lines = append(lines, m.Kind+"|"+m.User+"|"+m.Parts[0].Text+"|"+strings.Join(m.Badges, ","))
		}
	}
	want := []string{"chat|Ana|hi chat|mod", "sub|Bo|sent Rose ×5|", "sub|Cy|sent Galaxy|", "system|Dee|followed|"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	_, _, end := tiktokMessage(tiktokRaw{method: "WebcastControlMessage", payload: (&pbWriter{}).uint(2, 3).b}, "x")
	if !end {
		t.Fatal("control action 3 should end the stream")
	}
}

// Fake TikTok page, Euler sign server and push server: checks the room lookup,
// the signed connect, the enter-room frame, a heartbeat, gzip frames and acks.
func TestTikTokFlow(t *testing.T) {
	type frame struct {
		typ     string
		payload []byte
		logID   uint64
	}
	got := make(chan frame, 20)
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("room_id") != "777" || q.Get("cursor") != "cur1" || q.Get("internal_ext") != "ext0" || q.Get("imprp") != "XYZ" ||
			!strings.Contains(r.Header.Get("Cookie"), "ttwid=abc") || !strings.Contains(r.Header.Get("Cookie"), "signed=1") {
			t.Errorf("push server got url %s cookie %q", r.URL, r.Header.Get("Cookie"))
		}
		h := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + wsGUID))
		conn, brw, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			base64.StdEncoding.EncodeToString(h[:]) + "\r\n\r\n")
		brw.Flush()
		rd := bufio.NewReader(conn)
		go func() {
			for {
				_, op, p, err := readFrame(rd)
				if err != nil {
					return
				}
				f, _ := pbParse(p)
				if op == 0x2 {
					got <- frame{f.str(7), f.bytes(8), f.uint(2)}
				}
			}
		}()
		var gz bytes.Buffer
		zw := gzip.NewWriter(&gz)
		zw.Write(ttFetch(map[string][][]byte{"WebcastChatMessage": {ttChat(9, "Dee", "live now", false, true)}}, "ext2", true, ""))
		zw.Close()
		writeFrame(conn, 0x2, (&pbWriter{}).uint(2, 55).str(6, "pb").str(7, "msg").bytes(8, gz.Bytes()).b, false)
		time.Sleep(350 * time.Millisecond) // long enough for a few heartbeats
		writeFrame(conn, 0x2, (&pbWriter{}).str(6, "pb").str(7, "msg").bytes(8,
			ttFetch(map[string][][]byte{"WebcastControlMessage": {(&pbWriter{}).uint(2, 3).b}}, "", false, "")).b, false)
		time.Sleep(500 * time.Millisecond)
	}))
	defer ws.Close()
	push := "ws" + strings.TrimPrefix(ws.URL, "http") + "/webcast/im/ws_proxy"

	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/@ezggco/live" {
			http.NotFound(w, r)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "ttwid", Value: "abc"})
		w.Write([]byte(`<html><script id="SIGI_STATE" type="application/json">{"LiveRoom":{"liveRoomUserInfo":{"user":{"roomId":"777"},"liveRoom":{"status":2}}}}</script></html>`))
	}))
	defer web.Close()
	euler := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/webcast/rooms/777/connect" || r.Header.Get("x-api-key") != "KEY" || r.URL.Query().Get("client") != "ez-chat" {
			http.Error(w, `{"message":"bad"}`, 401)
			return
		}
		w.Header().Set("x-set-tt-cookie", "signed=1; Path=/")
		w.Write(ttFetch(map[string][][]byte{"WebcastChatMessage": {ttChat(1, "Old", "earlier msg", false, false)}}, "ext0", false, push))
	}))
	defer euler.Close()

	defer func(a, b string, c func(string) string, d time.Duration) {
		tiktokWebBase, tiktokEulerBase, tiktokDialURL, tiktokPingEvery = a, b, c, d
	}(tiktokWebBase, tiktokEulerBase, tiktokDialURL, tiktokPingEvery)
	tiktokWebBase, tiktokEulerBase, tiktokPingEvery = web.URL, euler.URL, 100*time.Millisecond

	sink := &testSink{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := (&TikTok{Channel: "@EZGGco", APIKey: "KEY"}).Run(ctx, sink)
	if err == nil || !strings.Contains(err.Error(), "ended the LIVE") {
		t.Fatalf("Run: %v", err)
	}
	var msgs []string
	for _, m := range sink.msgs {
		msgs = append(msgs, m.User+": "+m.Parts[0].Text)
	}
	if strings.Join(msgs, " / ") != "Old: earlier msg / Dee: live now" {
		t.Fatalf("messages: %v", msgs)
	}
	seen := map[string]bool{}
	deadline := time.After(2 * time.Second)
	for !(seen["im_enter_room"] && seen["ack"] && seen["hb"]) {
		select {
		case f := <-got:
			seen[f.typ] = true
			if f.typ == "ack" && (string(f.payload) != "ext2" || f.logID != 55) {
				t.Errorf("ack: %q log %d", f.payload, f.logID)
			}
			if f.typ == "hb" {
				hb, _ := pbParse(f.payload)
				if hb.uint(1) != 777 || hb.uint(2) == 0 {
					t.Errorf("heartbeat: room %d seq %d", hb.uint(1), hb.uint(2))
				}
			}
		case <-deadline:
			t.Fatalf("frames seen: %v", seen)
		}
	}

	// Offline: waits instead of using the Euler quota; a bad key is reported.
	off := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<script id="SIGI_STATE" type="application/json">{"LiveRoom":{"liveRoomUserInfo":{"user":{"roomId":"777"},"liveRoom":{"status":4}}}}</script>`))
	}))
	defer off.Close()
	tiktokWebBase = off.URL
	if _, err := tiktokRoom(context.Background(), "x", tiktokJar{}); err != errTikTokOffline {
		t.Fatalf("offline: %v", err)
	}
	tiktokWebBase = web.URL
	if err := (&TikTok{Channel: "ezggco", APIKey: "WRONG"}).Run(context.Background(), &testSink{}); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("bad key: %v", err)
	}
}
