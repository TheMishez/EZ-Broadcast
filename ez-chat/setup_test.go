package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIniSet(t *testing.T) {
	in := "\ufeff[General]\r\nName=EZGG Live\r\n\r\n[Video]\r\nBaseCX=1920\r\nOutputCX=1920\r\n\r\n[SimpleOutput]\r\nVBitrate=6000\r\nABitrate=160\r\n"
	out := string(iniSet([]byte(in), map[string]map[string]string{
		"Video":        {"OutputCX": "1280", "FPSCommon": "60"},
		"SimpleOutput": {"VBitrate": "4500"},
		"Output":       {"Mode": "Simple"},
	}))
	for _, want := range []string{"Name=EZGG Live", "BaseCX=1920", "OutputCX=1280", "FPSCommon=60", "VBitrate=4500", "ABitrate=160", "[Output]\nMode=Simple"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "OutputCX") != 1 || strings.Contains(out, "\r") || strings.HasPrefix(out, "\ufeff") {
		t.Errorf("bad output:\n%q", out)
	}
	if iniGet([]byte(out), "Video", "FPSCommon") != "60" {
		t.Error("FPSCommon should be in [Video]")
	}
}

func TestApplySetup(t *testing.T) {
	obs := t.TempDir()
	prof := filepath.Join(obs, "basic", "profiles", "EZGG_Live")
	os.MkdirAll(prof, 0o755)
	os.WriteFile(filepath.Join(obs, "user.ini"), []byte("[Basic]\nProfileDir=EZGG_Live\n"), 0o644)
	os.WriteFile(filepath.Join(prof, "basic.ini"), []byte("[Video]\nBaseCX=1920\n"), 0o644)
	// A target the user added by hand stays; an old wizard target is replaced.
	os.WriteFile(filepath.Join(prof, "obs-multi-rtmp.json"),
		[]byte(`{"targets":[{"id":"123","name":"Mine"},{"id":"ezgg-kick-1","name":"Kick"}],"video_configs":[],"audio_configs":[]}`), 0o644)

	req := SetupRequest{
		Targets: []SetupTarget{
			{Platform: "twitch", Key: "live_abc"},
			{Platform: "youtube", Key: "yt-key"},
			{Platform: "kick", Server: "rtmps://x.live-video.net/app", Key: "sk_kick"},
		},
		Encoder: "nvenc", Bitrate: 6000, Height: 1080, FPS: 60,
	}
	if err := req.validate(); err != nil {
		t.Fatal(err)
	}
	if err := applySetup(obs, req); err != nil {
		t.Fatal(err)
	}
	ini, _ := os.ReadFile(filepath.Join(prof, "basic.ini"))
	for k, v := range map[[2]string]string{{"SimpleOutput", "StreamEncoder"}: "nvenc", {"SimpleOutput", "VBitrate"}: "6000",
		{"Video", "OutputCY"}: "1080", {"Video", "BaseCX"}: "1920", {"Output", "Mode"}: "Simple"} {
		if got := iniGet(ini, k[0], k[1]); got != v {
			t.Errorf("%v = %q, want %q", k, got, v)
		}
	}
	var svc struct {
		Type     string            `json:"type"`
		Settings map[string]string `json:"settings"`
	}
	b, _ := os.ReadFile(filepath.Join(prof, "service.json"))
	json.Unmarshal(b, &svc)
	if svc.Type != "rtmp_common" || svc.Settings["service"] != "Twitch" || svc.Settings["key"] != "live_abc" {
		t.Errorf("service.json: %s", b)
	}
	var mr struct {
		Targets []map[string]any `json:"targets"`
	}
	b, _ = os.ReadFile(filepath.Join(prof, "obs-multi-rtmp.json"))
	json.Unmarshal(b, &mr)
	if len(mr.Targets) != 3 || mr.Targets[0]["name"] != "Mine" || mr.Targets[1]["name"] != "YouTube" || mr.Targets[2]["name"] != "Kick" {
		t.Fatalf("multi-rtmp: %s", b)
	}
	sp := mr.Targets[2]["service-param"].(map[string]any)
	if sp["server"] != "rtmps://x.live-video.net/app" || sp["key"] != "sk_kick" || mr.Targets[2]["sync-start"] != true {
		t.Fatalf("kick target: %v", mr.Targets[2])
	}
	if mr.Targets[1]["service-param"].(map[string]any)["server"] != "rtmps://a.rtmps.youtube.com:443/live2" {
		t.Fatal("youtube default server")
	}
}

func TestSetupValidate(t *testing.T) {
	ok := SetupRequest{Targets: []SetupTarget{{Platform: "twitch", Key: "k"}}, Encoder: "x264", Bitrate: 3000, Height: 720, FPS: 30}
	for name, mod := range map[string]func(*SetupRequest){
		"no targets":   func(r *SetupRequest) { r.Targets = nil },
		"no key":       func(r *SetupRequest) { r.Targets[0].Key = " " },
		"kick no url":  func(r *SetupRequest) { r.Targets[0].Platform = "kick" },
		"bad url":      func(r *SetupRequest) { r.Targets[0] = SetupTarget{Platform: "custom", Server: "http://x", Key: "k"} },
		"bad encoder":  func(r *SetupRequest) { r.Encoder = "magic" },
		"bad height":   func(r *SetupRequest) { r.Height = 1440 },
		"key newlines": func(r *SetupRequest) { r.Targets[0].Key = "a\nb" },
	} {
		r := ok
		r.Targets = append([]SetupTarget(nil), ok.Targets...)
		mod(&r)
		if r.validate() == nil {
			t.Errorf("%s: should fail", name)
		}
	}
	if err := ok.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSuggestions(t *testing.T) {
	if e := pickEncoder([]string{"Intel(R) UHD Graphics 770", "NVIDIA GeForce RTX 4070"}); e != "nvenc" {
		t.Error("nvidia", e)
	}
	if e := pickEncoder([]string{"AMD Radeon RX 7800 XT"}); e != "amd" {
		t.Error("amd", e)
	}
	if e := pickEncoder(nil); e != "x264" {
		t.Error("none", e)
	}
	if br, h, fps := suggestQuality(40000, []string{"twitch"}, "nvenc"); br != 6000 || h != 1080 || fps != 60 {
		t.Error("fast twitch", br, h, fps)
	}
	// 3 streams on 15 Mbps: 3500 each, 720p60.
	if br, h, _ := suggestQuality(15000, []string{"youtube", "kick", "custom"}, "nvenc"); br != 3500 || h != 720 {
		t.Error("multistream", br, h)
	}
	if br, h, fps := suggestQuality(2000, []string{"youtube"}, "nvenc"); br != 1000 || h != 720 || fps != 30 {
		t.Error("slow", br, h, fps)
	}
}
