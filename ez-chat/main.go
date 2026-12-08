// EZ Chat — multi-platform chat for EZGG Live.
//
// Runs a tiny local web server (127.0.0.1 only) that serves the chat dock and
// overlay, and runs one connector per platform. When started with --launch-obs
// it also starts OBS and exits when OBS closes, so streamers just open
// "EZGG Live" and everything comes up together.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
	"github.com/TheMishez/EZ-Broadcast/ez-chat/connectors"
)

//go:embed web
var webFS embed.FS

const defaultPort = 17770

// Config is stored as ez-chat.json next to the executable.
type Config struct {
	Port   int `json:"port"`
	Twitch struct {
		Channel string `json:"channel"`
	} `json:"twitch"`
	Kick struct {
		Channel    string `json:"channel"`
		ChatroomID int64  `json:"chatroomId,omitempty"`
		PusherKey  string `json:"pusherKey,omitempty"`
	} `json:"kick"`
	YouTube struct {
		Channel string `json:"channel"`
		Extra   string `json:"extra,omitempty"` // more streams to read: links or channels (a channel's own live streams are found by themselves)
	} `json:"youtube"`
	Rumble struct {
		APIURL  string `json:"apiUrl"`
		Channel string `json:"channel"` // only shown on the EZ screens; chat comes from APIURL
	} `json:"rumble"`
	Razo struct {
		Channel string `json:"channel"`
	} `json:"razo"`
	TikTok struct {
		Channel string `json:"channel"`
		APIKey  string `json:"apiKey"` // Euler Stream key: TikTok chat needs signing
	} `json:"tiktok"`
	Alerts AlertStyle `json:"alerts"`
	Goals  struct {
		Subs      GoalConfig `json:"subs"`
		Donations GoalConfig `json:"donations"`
	} `json:"goals"`
	Screens    ScreensConfig `json:"screens"`
	Overlay    OverlayConfig `json:"overlay"`
	Filter     ChatFilter    `json:"filter"`
	Highlights Highlights    `json:"highlights"`
}

// AlertStyle is how the alert box looks. Empty fields mean the EZ defaults.
type AlertStyle struct {
	Accent     string `json:"accent"`     // border and glow
	Background string `json:"background"` // card background
	Opacity    *int   `json:"opacity"`    // background opacity, 0-100
	Name       string `json:"name"`       // "" = each chatter's own color
	Amount     string `json:"amount"`
	Text       string `json:"text"`
	Size       *int   `json:"size"`  // text size in px (the logo and spacing follow it)
	Logo       *int   `json:"logo"`  // platform logo size, % of normal; 0 hides it
	Width      *int   `json:"width"` // widest the card gets in px; 0 = as wide as the source
	// How an uploaded background picture fills the card: "cover" (default),
	// "contain" or "stretch". The picture itself is images/alert-background.*.
	ImageFit string `json:"imageFit"`
	// Where the text goes next to the alert's image or GIF: "above" the text
	// (image on top, the default), "beside" (image on the left), "below" or
	// "over" (text on top of the image).
	Layout    string `json:"layout"`
	MediaSize *int   `json:"mediaSize"` // tallest the image gets, in px
	Box       *bool  `json:"box"`       // show the card (background, border, glow); default true
	Animate   *bool  `json:"animate"`   // subtle glow, shine and pop while it's up; default true
	// Sound per alert type (see alertEvents): "chime", one of builtinSounds,
	// "custom" (an uploaded file in sounds/) or "none". Missing = chime.
	Sounds map[string]string `json:"sounds,omitempty"`
	// Only in /api/alert-style replies: which types have an uploaded file, and
	// its modification time (so the alert box reloads it after a change).
	SoundFiles map[string]int64 `json:"soundFiles,omitempty"`
	// Only in replies: the background picture's modification time, if there is one.
	BackgroundFile int64 `json:"backgroundFile,omitempty"`
	// Only in replies: which alert types have their own image/GIF/video ("all" = any type).
	MediaFiles map[string]MediaFile `json:"mediaFiles,omitempty"`
	// Only in replies: whether the EZ overlay pack is installed.
	Pack bool `json:"pack,omitempty"`
}

// EZ Chat's own alert sounds (web/sfx/<name>.ogg, made by
// branding/tools/sounds/make_sounds.py), besides the chime.
var builtinSounds = map[string]bool{"levelup": true, "coin": true, "fanfare": true, "whoosh": true, "pop": true, "sparkle": true}

// The alert types that can each have their own sound.
var alertEvents = []string{"sub", "gift", "donation", "raid", "follow"}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// withDefaults fills in the EZ look and drops anything that isn't a plain #rrggbb
// color, so the alerts page never gets CSS it didn't expect.
func (a AlertStyle) withDefaults() AlertStyle {
	pick := func(v, def string) string {
		if hexColor.MatchString(v) {
			return strings.ToLower(v)
		}
		return def
	}
	out := AlertStyle{
		Accent:     pick(a.Accent, "#fbc50d"),
		Background: pick(a.Background, "#0e0e0e"),
		Name:       pick(a.Name, ""),
		Amount:     pick(a.Amount, "#fbc50d"),
		Text:       pick(a.Text, "#f4f4f4"),
	}
	between := func(p *int, lo, hi, def int) *int {
		v := def
		if p != nil && *p >= lo && *p <= hi {
			v = *p
		}
		return &v
	}
	out.Opacity = between(a.Opacity, 0, 100, 92)
	out.Size = between(a.Size, 12, 120, 26)
	out.Logo = between(a.Logo, 0, 250, 100)
	out.Width = between(a.Width, 0, 3840, 0)
	if out.Width != nil && *out.Width > 0 && *out.Width < 200 {
		*out.Width = 200
	}
	out.MediaSize = between(a.MediaSize, 40, 1080, 200)
	switch a.Layout {
	case "beside", "below", "over":
		out.Layout = a.Layout
	default:
		out.Layout = "above"
	}
	box := a.Box == nil || *a.Box
	out.Box = &box
	anim := a.Animate == nil || *a.Animate
	out.Animate = &anim
	switch a.ImageFit {
	case "contain", "stretch":
		out.ImageFit = a.ImageFit
	default:
		out.ImageFit = "cover"
	}
	out.Sounds = map[string]string{}
	for _, ev := range alertEvents {
		switch mode := a.Sounds[ev]; {
		case mode == "custom", mode == "none", builtinSounds[mode]:
			out.Sounds[ev] = mode
		default:
			out.Sounds[ev] = "chime"
		}
	}
	return out
}

// Every platform EZ Chat knows, in the order the dock lists them.
var platforms = []string{"twitch", "kick", "youtube", "rumble", "razo", "tiktok"}

func (c *Config) connectors(twitch *connectors.TwitchAuth) []chat.Connector {
	var list []chat.Connector
	if c.Twitch.Channel != "" {
		list = append(list, &connectors.Twitch{Channel: c.Twitch.Channel, Auth: twitch})
	}
	if c.Kick.Channel != "" || c.Kick.ChatroomID != 0 {
		list = append(list, &connectors.Kick{Channel: c.Kick.Channel, ChatroomID: c.Kick.ChatroomID, PusherKey: c.Kick.PusherKey})
	}
	if c.YouTube.Channel != "" || c.YouTube.Extra != "" {
		list = append(list, &connectors.YouTube{Channel: c.YouTube.Channel, Extra: c.YouTube.Extra})
	}
	if c.Rumble.APIURL != "" {
		list = append(list, &connectors.Rumble{APIURL: c.Rumble.APIURL})
	}
	if c.Razo.Channel != "" {
		list = append(list, &connectors.Razo{Channel: c.Razo.Channel})
	}
	if c.TikTok.Channel != "" {
		list = append(list, &connectors.TikTok{Channel: c.TikTok.Channel, APIKey: c.TikTok.APIKey})
	}
	return list
}

// App owns the running connectors and restarts them when settings change.
type App struct {
	hub     *chat.Hub
	cfgPath string
	updates updater
	exeDir  string // where ez-chat.exe is (the overlay pack is next to it)

	goalMu   sync.Mutex
	progress map[string]float64 // goal type -> amount so far (saved in goals.json)

	setup *setupState // the setup wizard; nil in tests that don't need it

	twitch *connectors.TwitchAuth // Log in with Twitch (follows); nil in tests

	eventMu  sync.Mutex
	events   []storedEvent // follows, subs, gifts, donations and raids, oldest first (events.json)
	eventSeq int64

	mu     sync.Mutex
	cfg    Config
	cancel context.CancelFunc
}

// sameSources reports whether two configs connect to the same chats, so a
// save that only changes the alert look doesn't drop every connection.
func sameSources(a, b Config) bool {
	a.Alerts, b.Alerts = AlertStyle{}, AlertStyle{}
	a.Goals = b.Goals // goals and screens don't change which chats to connect to
	a.Screens = b.Screens
	a.Overlay = b.Overlay
	a.Filter = b.Filter // how chat looks, not which chats to connect to
	a.Highlights = b.Highlights
	a.Rumble.Channel = b.Rumble.Channel
	a.Port, b.Port = 0, 0
	return reflect.DeepEqual(a, b)
}

func (a *App) apply(cfg Config) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil && sameSources(a.cfg, cfg) {
		a.cfg = cfg
		return
	}
	if a.cancel != nil {
		a.cancel()
	}
	a.cfg = cfg
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	active := map[string]bool{}
	for _, c := range cfg.connectors(a.twitch) {
		active[c.Platform()] = true
		go chat.Supervise(ctx, a.hub, c)
	}
	for _, p := range platforms {
		if !active[p] {
			a.hub.SetStatus(chat.Status{Platform: p, State: "off"})
		}
	}
}

// restartChats reconnects every chat with the current settings (after
// logging in or out of Twitch).
func (a *App) restartChats() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	cfg := a.cfg
	a.mu.Unlock()
	a.apply(cfg)
	a.hub.Broadcast(chat.Event{Type: "settings"})
}

func (a *App) config() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func main() {
	launchOBS := flag.Bool("launch-obs", false, "start OBS too, and exit when it closes")
	obsPath := flag.String("obs", "", "path to obs64.exe (default: ..\\bin\\64bit\\obs64.exe)")
	demo := flag.Bool("demo", false, "show fake chat from every platform (for testing the dock/overlay)")
	flag.Parse()

	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)
	dir := dataDir(exeDir) // settings, events, uploads (= exeDir in EZGG Live)
	if f, err := os.OpenFile(filepath.Join(dir, "ez-chat.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log.SetOutput(f)
	}

	cfgPath := filepath.Join(dir, "ez-chat.json")
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		log.Printf("config: %v (using defaults)", err)
	}
	if cfg.Port == 0 {
		cfg.Port = defaultPort
	}

	// One server per machine: if the port is taken, another EZ Chat is already
	// running and serving the dock, so only launch OBS.
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(cfg.Port))
	// In the OBS plugin, OBS may be restarting itself: give the old EZ Chat a
	// few seconds to close before deciding another one is running.
	for i := 0; err != nil && pluginBuild() && i < 16; i++ {
		time.Sleep(500 * time.Millisecond)
		ln, err = net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(cfg.Port))
	}
	if err != nil {
		log.Printf("listen: %v — assuming EZ Chat is already running", err)
		if *launchOBS {
			runOBS(exeDir, *obsPath)
		}
		return
	}

	app := &App{hub: chat.NewHub(), cfgPath: cfgPath, exeDir: exeDir}
	app.twitch = connectors.NewTwitchAuth(filepath.Join(dir, "twitch-login.json"))
	app.twitch.OnChange = app.restartChats
	app.setup = &setupState{dir: dir, obsDir: filepath.Join(exeDir, "..", "config", "obs-studio"), done: make(chan struct{})}
	// First launch with nothing set up yet: the setup wizard opens before OBS.
	app.setup.first = *launchOBS && !pluginBuild() && app.setup.needsFirstSetup()
	app.loadGoals()
	app.loadEvents()
	app.hub.OnPublish = func(m chat.Message) {
		app.countGoal(m)
		app.recordEvent(m)
	}
	if *demo {
		for _, p := range platforms {
			go chat.Supervise(context.Background(), app.hub, &connectors.Demo{Name: p})
		}
	} else {
		app.apply(cfg)
	}

	go app.updates.loop(context.Background())

	web, _ := fs.Sub(webFS, "web")
	srv := &http.Server{Handler: newServer(app, web, cfg.Port), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	log.Printf("EZ Chat on http://127.0.0.1:%d", cfg.Port)

	if *launchOBS {
		if app.setup.first {
			if err := openBrowser(fmt.Sprintf("http://127.0.0.1:%d/setup", cfg.Port)); err == nil {
				select { // finished or skipped; don't hold OBS back forever
				case <-app.setup.done:
				case <-time.After(20 * time.Minute):
				}
			}
			app.setup.mu.Lock()
			app.setup.first = false
			app.setup.mu.Unlock()
		}
		if !obsRunning() {
			runOBS(exeDir, *obsPath)
		} else {
			waitForOBSGone()
		}
		applyPendingSetup(app.setup) // setup saved while OBS was open
		return                       // OBS closed: shut down with it
	}
	select {}
}

func runOBS(dir, path string) {
	if path == "" {
		path = filepath.Join(dir, "..", "bin", "64bit", "obs64.exe")
	}
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path) // OBS must run from bin\64bit
	if err := cmd.Run(); err != nil {
		log.Printf("obs: %v", err)
		return
	}
	time.Sleep(3 * time.Second) // give a self-restarting OBS time to come back
	waitForOBSGone()
}
