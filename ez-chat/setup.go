package main

// The setup wizard (/setup): where you stream, your stream keys, and encoder,
// bitrate and resolution picked for your PC and upload speed. It writes OBS's
// own profile files (basic.ini, service.json, obs-multi-rtmp.json), which OBS
// only reads at start and overwrites when it closes, so changes made while OBS
// is open wait in setup-pending.json and are written once OBS has closed.
// Stream keys go only into those OBS files, never into ez-chat.json.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SetupTarget is one place to stream to.
type SetupTarget struct {
	Platform string `json:"platform"` // twitch | youtube | kick | tiktok | rumble | custom
	Server   string `json:"server"`   // RTMP(S) URL; Twitch and YouTube don't need one
	Key      string `json:"key"`
}

// SetupRequest is what the wizard sends. Targets[0] is the main stream (OBS's
// Start Streaming); the rest are added to Multiple RTMP Outputs and start with it.
type SetupRequest struct {
	Targets []SetupTarget `json:"targets"`
	Encoder string        `json:"encoder"` // nvenc | amd | qsv | x264
	Bitrate int           `json:"bitrate"` // video kbps
	Height  int           `json:"height"`  // 1080 | 720
	FPS     int           `json:"fps"`     // 60 | 30
}

var setupPlatforms = map[string]string{"twitch": "Twitch", "youtube": "YouTube", "kick": "Kick",
	"tiktok": "TikTok", "rumble": "Rumble", "custom": "Custom"}

func (r *SetupRequest) validate() error {
	if len(r.Targets) == 0 || len(r.Targets) > 8 {
		return errors.New("pick where you stream")
	}
	for i := range r.Targets {
		t := &r.Targets[i]
		t.Server, t.Key = strings.TrimSpace(t.Server), strings.TrimSpace(t.Key)
		name, ok := setupPlatforms[t.Platform]
		if !ok {
			return errors.New("unknown platform")
		}
		if t.Key == "" || strings.ContainsAny(t.Key, "\r\n\"") {
			return fmt.Errorf("%s: paste your stream key", name)
		}
		if t.Server == "" {
			t.Server = defaultServer(t.Platform)
		}
		if !strings.HasPrefix(t.Server, "rtmp://") && !strings.HasPrefix(t.Server, "rtmps://") || strings.ContainsAny(t.Server, " \r\n\"") {
			return fmt.Errorf("%s: paste the server URL (starts with rtmp:// or rtmps://)", name)
		}
	}
	switch r.Encoder {
	case "nvenc", "amd", "qsv", "x264":
	default:
		return errors.New("unknown encoder")
	}
	if r.Bitrate < 500 || r.Bitrate > 50000 {
		return errors.New("bitrate should be 500-50000 kbps")
	}
	if r.Height != 720 && r.Height != 1080 {
		return errors.New("resolution should be 720 or 1080")
	}
	if r.FPS != 30 && r.FPS != 60 {
		return errors.New("FPS should be 30 or 60")
	}
	return nil
}

func defaultServer(platform string) string {
	switch platform {
	case "twitch":
		return "rtmp://live.twitch.tv/app"
	case "youtube":
		return "rtmps://a.rtmps.youtube.com:443/live2"
	}
	return ""
}

// ---- OBS files ----

// obsProfileDir is the folder of the profile OBS opens (EZGG_Live unless changed).
func obsProfileDir(obsDir string) string {
	name := "EZGG_Live"
	for _, f := range []string{"user.ini", "global.ini"} {
		if b, err := os.ReadFile(filepath.Join(obsDir, f)); err == nil {
			if v := iniGet(b, "Basic", "ProfileDir"); v != "" && !strings.ContainsAny(v, `/\`) && v != ".." {
				name = v
				break
			}
		}
	}
	return filepath.Join(obsDir, "basic", "profiles", name)
}

func iniGet(b []byte, section, key string) string {
	in := false
	for _, l := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			in = l[1:len(l)-1] == section
			continue
		}
		if k, v, ok := strings.Cut(l, "="); in && ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// iniSet sets keys in sections of an ini file's text, keeping everything else.
func iniSet(b []byte, values map[string]map[string]string) []byte {
	text := strings.ReplaceAll(strings.TrimPrefix(string(b), "\ufeff"), "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	done := map[string]map[string]bool{}
	for s := range values {
		done[s] = map[string]bool{}
	}
	var out []string
	section := ""
	flush := func() { // add keys the section didn't have yet, at its end
		for _, k := range sortedKeys(values[section]) {
			if !done[section][k] {
				out = append(out, k+"="+values[section][k])
				done[section][k] = true
			}
		}
	}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			if _, ok := values[section]; ok {
				// drop blank lines before the next section, re-add one after the new keys
				n := len(out)
				for n > 0 && strings.TrimSpace(out[n-1]) == "" {
					n--
				}
				out = out[:n]
				flush()
				out = append(out, "")
			}
			section = t[1 : len(t)-1]
			out = append(out, l)
			continue
		}
		if k, _, ok := strings.Cut(t, "="); ok {
			if v, ok := values[section][strings.TrimSpace(k)]; ok {
				out = append(out, strings.TrimSpace(k)+"="+v)
				done[section][strings.TrimSpace(k)] = true
				continue
			}
		}
		out = append(out, l)
	}
	if _, ok := values[section]; ok {
		flush()
	}
	for _, s := range sortedKeys(values) {
		if len(done[s]) == 0 {
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			out = append(out, "["+s+"]")
			section = s
			flush()
		}
	}
	return []byte(strings.Join(out, "\n") + "\n")
}

func writeFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// applySetup writes the wizard's choices into OBS's profile.
func applySetup(obsDir string, r SetupRequest) error {
	prof := obsProfileDir(obsDir)

	// Encoder, bitrate, resolution (Simple output mode).
	ini, _ := os.ReadFile(filepath.Join(prof, "basic.ini"))
	w := map[int]int{1080: 1920, 720: 1280}[r.Height]
	ini = iniSet(ini, map[string]map[string]string{
		"Output":       {"Mode": "Simple"},
		"SimpleOutput": {"StreamEncoder": r.Encoder, "RecEncoder": r.Encoder, "VBitrate": strconv.Itoa(r.Bitrate)},
		"Video":        {"OutputCX": strconv.Itoa(w), "OutputCY": strconv.Itoa(r.Height), "FPSType": "0", "FPSCommon": strconv.Itoa(r.FPS)},
	})
	if err := writeFileAtomic(filepath.Join(prof, "basic.ini"), ini); err != nil {
		return err
	}

	// The main stream.
	main := r.Targets[0]
	var svc any
	switch main.Platform {
	case "twitch":
		svc = map[string]any{"type": "rtmp_common", "settings": map[string]any{"service": "Twitch", "server": "auto", "key": main.Key}}
	case "youtube":
		svc = map[string]any{"type": "rtmp_common", "settings": map[string]any{"service": "YouTube - RTMPS", "server": main.Server, "key": main.Key}}
	default:
		svc = map[string]any{"type": "rtmp_custom", "settings": map[string]any{"server": main.Server, "key": main.Key, "use_auth": false}}
	}
	b, _ := json.MarshalIndent(svc, "", "    ")
	if err := writeFileAtomic(filepath.Join(prof, "service.json"), b); err != nil {
		return err
	}

	// Everything else: Multiple RTMP Outputs targets that start and stop with the
	// main stream and share its encoder. Targets the user added themselves stay.
	mrPath := filepath.Join(prof, "obs-multi-rtmp.json")
	mr := map[string]any{}
	if old, err := os.ReadFile(mrPath); err == nil {
		_ = json.Unmarshal(old, &mr)
	}
	var targets []any
	if old, ok := mr["targets"].([]any); ok {
		for _, t := range old {
			if m, ok := t.(map[string]any); ok && !strings.HasPrefix(fmt.Sprint(m["id"]), "ezgg-") {
				targets = append(targets, t)
			}
		}
	}
	for i, t := range r.Targets[1:] {
		targets = append(targets, map[string]any{
			"id": fmt.Sprintf("ezgg-%s-%d", t.Platform, i+1), "name": setupPlatforms[t.Platform], "protocol": "RTMP",
			"service-param": map[string]any{"server": t.Server, "key": t.Key},
			"output-param":  map[string]any{},
			"sync-start":    true, "sync-stop": true, "enabled": true,
		})
	}
	if targets == nil {
		targets = []any{}
	}
	mr["targets"] = targets
	for _, k := range []string{"video_configs", "audio_configs"} {
		if _, ok := mr[k]; !ok {
			mr[k] = []any{}
		}
	}
	b, _ = json.Marshal(mr)
	return writeFileAtomic(mrPath, b)
}

// ---- encoder and bitrate suggestions ----

func pickEncoder(gpus []string) string {
	has := func(words ...string) bool {
		for _, g := range gpus {
			for _, w := range words {
				if strings.Contains(strings.ToLower(g), w) {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("nvidia", "geforce", "rtx", "gtx", "quadro"):
		return "nvenc"
	case has("radeon", "amd"):
		return "amd"
	case has("intel"):
		return "qsv"
	}
	return "x264"
}

// suggestQuality picks a bitrate and resolution from the upload speed: about
// 70% of it, split across every stream sent at once, capped per platform.
func suggestQuality(uploadKbps float64, platforms []string, encoder string) (bitrate, height, fps int) {
	n := max(1, len(platforms))
	limit := 8000
	for _, p := range platforms {
		if p == "twitch" || p == "tiktok" {
			limit = 6000
		}
	}
	bitrate = min(limit, int(uploadKbps*0.7/float64(n))/500*500)
	switch {
	case bitrate >= 4500:
		height, fps = 1080, 60
	case bitrate >= 2500:
		height, fps = 720, 60
	default:
		height, fps = 720, 30
	}
	if encoder == "x264" && height == 1080 {
		height = 720 // software encoding 1080p60 is too heavy for most PCs while gaming
	}
	return max(bitrate, 1000), height, fps
}

// measureUpload times uploads to Cloudflare's speed test for a few seconds.
func measureUpload(ctx context.Context) (kbps float64, err error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	chunk := make([]byte, 4<<20)
	_, _ = rand.Read(chunk)
	var sent int64
	var spent time.Duration
	for i := 0; i < 6 && spent < 8*time.Second; i++ {
		req, err := http.NewRequestWithContext(ctx, "POST", "https://speed.cloudflare.com/__up", bytes.NewReader(chunk))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		start := time.Now()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			if sent > 0 {
				break
			}
			return 0, err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if i > 0 { // the first upload warms up the connection
			sent += int64(len(chunk))
			spent += time.Since(start)
		}
	}
	if spent == 0 {
		return 0, errors.New("upload test failed")
	}
	return float64(sent*8) / 1000 / spent.Seconds(), nil
}

// ---- routes ----

type setupState struct {
	mu      sync.Mutex
	dir     string        // ez-chat's folder: setup-done and setup-pending.json live here
	obsDir  string        // OBS's config\obs-studio
	first   bool          // first launch: OBS waits for the wizard
	done    chan struct{} // closed when the first-launch wizard is finished or skipped
	closeMu sync.Once
}

func (s *setupState) finish() { s.closeMu.Do(func() { close(s.done) }) }

func (s *setupState) pendingPath() string { return filepath.Join(s.dir, "setup-pending.json") }
func (s *setupState) donePath() string    { return filepath.Join(s.dir, "setup-done") }

func (s *setupState) markDone() {
	_ = os.WriteFile(s.donePath(), []byte(time.Now().Format(time.RFC3339)), 0o644)
}

// needsFirstSetup: never set up, and OBS has no stream configured yet.
func (s *setupState) needsFirstSetup() bool {
	if _, err := os.Stat(s.donePath()); err == nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(obsProfileDir(s.obsDir), "service.json")); err == nil {
		return false
	}
	_, err := os.Stat(s.obsDir)
	return err == nil
}

func addSetupRoutes(mux *http.ServeMux, app *App) {
	s := app.setup
	mux.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		gpus := gpuNames()
		pending := false
		if s != nil {
			_, err := os.Stat(s.pendingPath())
			pending = err == nil
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"gpus": gpus, "encoder": pickEncoder(gpus), "first": s != nil && s.first, "pending": pending,
		})
	})
	mux.HandleFunc("POST /api/setup/speed", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Platforms []string `json:"platforms"`
			Encoder   string   `json:"encoder"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body)
		kbps, err := measureUpload(r.Context())
		if err != nil {
			log.Printf("setup: upload test: %v", err)
			http.Error(w, "Couldn't test your upload speed. Pick a bitrate yourself (6000 is a good start).", 502)
			return
		}
		br, h, fps := suggestQuality(kbps, body.Platforms, body.Encoder)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"uploadKbps": int(kbps), "bitrate": br, "height": h, "fps": fps})
	})
	mux.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		var req SetupRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if err := req.validate(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if s == nil {
			http.Error(w, "setup isn't available here", 404)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.first && obsRunning() {
			// OBS would overwrite the files when it closes: write them after that.
			b, _ := json.Marshal(req)
			if err := writeFileAtomic(s.pendingPath(), b); err != nil {
				http.Error(w, "couldn't save the setup", 500)
				return
			}
			writeJSON(w, map[string]any{"pending": true})
			return
		}
		if err := applySetup(s.obsDir, req); err != nil {
			log.Printf("setup: %v", err)
			http.Error(w, "couldn't write the OBS settings", 500)
			return
		}
		_ = os.Remove(s.pendingPath())
		s.markDone()
		writeJSON(w, map[string]any{"applied": true})
		s.finish()
	})
	// Skip (first launch): open OBS without changing anything.
	// Script errors from the dock and overlays (see reportError in chat.js).
	mux.HandleFunc("POST /api/client-error", func(w http.ResponseWriter, r *http.Request) {
		var e struct{ Page, Error, Agent string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&e) == nil {
			log.Printf("page error (%s): %s [%s]", e.Page, e.Error, e.Agent)
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /api/setup/skip", func(w http.ResponseWriter, r *http.Request) {
		if s != nil {
			s.markDone()
			s.finish()
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /api/setup/open", func(w http.ResponseWriter, r *http.Request) {
		if err := openBrowser("http://" + r.Host + "/setup"); err != nil {
			http.Error(w, "couldn't open your browser", 500)
			return
		}
		w.WriteHeader(204)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// applyPendingSetup writes setup saved while OBS was open (call once OBS has closed).
func applyPendingSetup(s *setupState) {
	b, err := os.ReadFile(s.pendingPath())
	if err != nil {
		return
	}
	var req SetupRequest
	if json.Unmarshal(b, &req) == nil && req.validate() == nil {
		if err := applySetup(s.obsDir, req); err != nil {
			log.Printf("setup: %v", err)
			return
		}
		s.markDone()
		log.Printf("setup: applied the saved setup")
	}
	_ = os.Remove(s.pendingPath())
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
