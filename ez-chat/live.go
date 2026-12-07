package main

// /live: the same events as /events, over a WebSocket. Browsers allow only 6
// open HTTP connections to one host, shared by OBS's dock and every browser
// source, so a dozen EZ sources each holding an /events stream left none for
// the dock's settings and buttons. WebSockets don't count toward that limit.

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

const wsAcceptGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

func liveHandler(hub *chat.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Sec-WebSocket-Key")
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || key == "" || r.Method != "GET" {
			http.Error(w, "websocket only", 400)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "websocket unsupported", 500)
			return
		}
		conn, brw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		sum := sha1.Sum([]byte(key + wsAcceptGUID))
		_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
		if brw.Flush() != nil {
			return
		}

		var wmu sync.Mutex
		send := func(op byte, payload []byte) bool {
			wmu.Lock()
			defer wmu.Unlock()
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			_, err := conn.Write(wsFrame(op, payload))
			return err == nil
		}

		// Read side: answer pings, stop on close or error.
		done := make(chan struct{})
		go func() {
			defer close(done)
			wsReadLoop(brw.Reader, conn, func(op byte, p []byte) bool {
				switch op {
				case 0x8: // close
					send(0x8, nil)
					return false
				case 0x9: // ping
					return send(0xA, p)
				}
				return true // text from the page isn't used
			})
		}()

		snapshot, live, cancel := hub.Subscribe()
		defer cancel()
		enc := func(e chat.Event) bool {
			b, _ := json.Marshal(e)
			return send(0x1, b)
		}
		for _, e := range snapshot {
			if !enc(e) {
				return
			}
		}
		if !enc(chat.Event{Type: "live"}) { // everything after this is new
			return
		}
		ping := time.NewTicker(25 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-done:
				return
			case e := <-live:
				if !enc(e) {
					return
				}
			case <-ping.C:
				if !send(0x9, nil) {
					return
				}
			}
		}
	}
}

// wsFrame is one unmasked server frame.
func wsFrame(op byte, p []byte) []byte {
	b := []byte{0x80 | op}
	switch n := len(p); {
	case n < 126:
		b = append(b, byte(n))
	case n <= 0xFFFF:
		b = append(b, 126, byte(n>>8), byte(n))
	default:
		b = append(b, 127)
		b = binary.BigEndian.AppendUint64(b, uint64(n))
	}
	return append(b, p...)
}

// wsReadLoop reads client frames (always masked) until handle returns false or
// the connection fails. A page that goes quiet for 90 seconds is dropped: the
// browser answers our pings, so that only happens when it's gone.
func wsReadLoop(r *bufio.Reader, conn net.Conn, handle func(op byte, payload []byte) bool) {
	for {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		var h [2]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return
		}
		op, masked, n := h[0]&0x0F, h[1]&0x80 != 0, uint64(h[1]&0x7F)
		switch n {
		case 126:
			var e [2]byte
			if _, err := io.ReadFull(r, e[:]); err != nil {
				return
			}
			n = uint64(binary.BigEndian.Uint16(e[:]))
		case 127:
			var e [8]byte
			if _, err := io.ReadFull(r, e[:]); err != nil {
				return
			}
			n = binary.BigEndian.Uint64(e[:])
		}
		if n > 64<<10 || !masked {
			return
		}
		var mask [4]byte
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(r, p); err != nil {
			return
		}
		for i := range p {
			p[i] ^= mask[i%4]
		}
		if !handle(op, p) {
			return
		}
	}
}
