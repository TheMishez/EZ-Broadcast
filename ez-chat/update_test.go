package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.1.4", "0.1.3", true},
		{"0.1.10", "0.1.9", true},
		{"v1.0.0", "0.9.9", true},
		{"0.1.3", "0.1.3", false},
		{"0.1.2", "0.1.3", false},
		{"0.1.4", "0.0.0-dev", false}, // dev builds never nag
		{"", "0.1.3", false},
		{"0.2", "0.1.3", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestUpdateCheck(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/TheMishez/EZ-Broadcast/releases/tag/v0.2.0",
		  "assets":[{"name":"EZGG-Live-Setup-0.2.0.exe","browser_download_url":"https://github.com/TheMishez/EZ-Broadcast/releases/download/v0.2.0/EZGG-Live-Setup-0.2.0.exe"},
		            {"name":"evil.exe","browser_download_url":"https://example.com/evil.exe"}]}`))
	}))
	defer gh.Close()
	old := version
	version = "0.1.3"
	defer func() { version = old }()
	var u updater
	if err := u.check(context.Background(), gh.URL); err != nil {
		t.Fatal(err)
	}
	info := u.info()
	if info.Latest != "0.2.0" || info.Version != "0.1.3" {
		t.Fatalf("info: %+v", info)
	}
	if u.download != "https://github.com/TheMishez/EZ-Broadcast/releases/download/v0.2.0/EZGG-Live-Setup-0.2.0.exe" {
		t.Fatalf("download: %s", u.download)
	}
	version = "0.2.0"
	if u.info().Latest != "" {
		t.Fatal("up to date: no notice")
	}
}
