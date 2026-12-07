package connectors

import (
	"errors"
	"strings"
	"testing"
)

func TestRumbleMessages(t *testing.T) {
	err := rumbleError([]byte(`{"user":{"logged_in":false},"errors":[{"code":"403","message":"Forbidden"}]}`), errors.New("HTTP 403"))
	if !strings.Contains(err.Error(), "livestream-api") {
		t.Fatalf("403: %v", err)
	}
	if err := rumbleError([]byte("<html>"), errors.New("HTTP 502")); err.Error() != "HTTP 502" {
		t.Fatalf("other errors pass through: %v", err)
	}
	if w := rumbleWaiting([]byte(`{"type":"user","username":"Mishez","livestreams":[]}`), "Mishez"); !strings.Contains(w, "user account") {
		t.Fatalf("user link: %s", w)
	}
}
