package connectors

import "testing"

func TestParseKickPusherCredentials(t *testing.T) {
	key, cluster, err := parseKickPusherCredentials([]byte(`{"data":{"connections":[{"credentials":{"url":"wss://x"},"provider":"centrifugo"},{"credentials":{"app_key":"34bf7a0ff419a2a775b9","cluster":"us2"},"provider":"pusher"}],"mode":"websocket"},"message":"success"}`))
	if err != nil || key != "34bf7a0ff419a2a775b9" || cluster != "us2" {
		t.Fatalf("got %q %q %v", key, cluster, err)
	}
	for _, bad := range []string{
		`{"data":{"connections":[{"credentials":{"url":"wss://x"},"provider":"centrifugo"}]}}`,
		`{"data":{"connections":[{"credentials":{"app_key":"a/../b?x","cluster":"us2"},"provider":"pusher"}]}}`,
		`{"data":{"connections":[{"credentials":{"app_key":"34bf7a0ff419a2a775b9","cluster":"evil.com/x"},"provider":"pusher"}]}}`,
		`not json`,
	} {
		if _, _, err := parseKickPusherCredentials([]byte(bad)); err == nil {
			t.Fatalf("should reject %s", bad)
		}
	}
}
