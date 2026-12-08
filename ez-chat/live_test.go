package main

import (
	"bufio"
	"encoding/binary"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// readWSText reads one unmasked server frame and returns its payload.
func readWSText(t *testing.T, rd *bufio.Reader) string {
	t.Helper()
	for {
		var h [2]byte
		if _, err := io.ReadFull(rd, h[:]); err != nil {
			t.Fatal(err)
		}
		n := int(h[1] & 0x7f)
		switch n {
		case 126:
			var b [2]byte
			io.ReadFull(rd, b[:])
			n = int(binary.BigEndian.Uint16(b[:]))
		case 127:
			var b [8]byte
			io.ReadFull(rd, b[:])
			n = int(binary.BigEndian.Uint64(b[:]))
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(rd, p); err != nil {
			t.Fatal(err)
		}
		if h[0]&0x0f == 1 {
			return string(p)
		}
	}
}

func TestLiveWebSocket(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	app := &App{hub: chat.NewHub(), cfgPath: filepath.Join(t.TempDir(), "ez-chat.json")}
	app.cfg.Port = 17770
	app.hub.Publish(chat.Message{ID: "old", Platform: "twitch", Kind: "sub", User: "a"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "127.0.0.1:17770"
		newServer(app, web, 17770).ServeHTTP(w, r)
	}))
	defer srv.Close()

	c, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(c, "GET /live HTTP/1.1\r\nHost: 127.0.0.1:17770\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n")
	rd := bufio.NewReader(c)
	resp, err := http.ReadResponse(rd, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 101 || resp.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("handshake: %d %q", resp.StatusCode, resp.Header.Get("Sec-WebSocket-Accept"))
	}
	if e := readWSText(t, rd); !strings.Contains(e, `"id":"old"`) {
		t.Fatalf("first event should be history: %s", e)
	}
	if e := readWSText(t, rd); !strings.Contains(e, `"type":"live"`) {
		t.Fatalf("history should end with a live marker: %s", e)
	}
	if !lite { // Lite has no alerts to test
		post, _ := http.Post(srv.URL+"/api/test-alert", "", nil)
		if post.StatusCode != 204 {
			t.Fatalf("test alert: %d", post.StatusCode)
		}
		if e := readWSText(t, rd); !strings.Contains(e, `"type":"test-alert"`) {
			t.Fatalf("test alert event: %s", e)
		}
	}

	// Another site's page must not open the stream.
	req, _ := http.NewRequest("GET", srv.URL+"/live", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	bad, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if bad.StatusCode != 403 {
		t.Fatalf("cross-site /live: %d", bad.StatusCode)
	}
}
