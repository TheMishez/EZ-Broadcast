package connectors

// YouTube: reads the same live-chat feed youtube.com's popout chat uses.
// No API key or Google login needed, and no daily quota. It waits for the
// channel to go live, then follows its chat, and the chat of every other
// stream live on the channel at the same time (e.g. a vertical one).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

type YouTube struct {
	Channel string // @handle, channel ID (UC...), channel URL, or a video URL/ID
	// Extra lists more streams to read at the same time, separated by commas
	// or spaces: video links/IDs or other channels. Optional, since every live
	// stream on Channel (e.g. a vertical one next to the normal one) is found
	// by itself.
	Extra string
}

func (y *YouTube) Platform() string { return "youtube" }

var errNotLive = errors.New("not live")

// Skip the EU cookie-consent interstitial.
var ytCookies = map[string]string{"Cookie": "CONSENT=YES+1; SOCS=CAI"}

// How often to look for streams that started or ended (and update viewers),
// and when the first viewer count is asked for (once chat has connected).
var (
	ytScanEvery    = 60 * time.Second
	ytFirstViewers = 5 * time.Second
)

// At most this many YouTube chats at once.
const ytMaxStreams = 4

type ytStream struct {
	n       int // stream number: 1 is the channel's main live stream
	cancel  context.CancelFunc
	version string // YouTube client version, for the viewer count (set once chat connects)
}

// Run follows the chat of every stream that's live on the channel (and any in
// Extra), so a vertical stream's chat shows next to the normal one. Messages
// from the second stream on get a "stream 2" badge.
func (y *YouTube) Run(ctx context.Context, out chat.Sink) error {
	main := strings.TrimSpace(y.Channel)
	extras := strings.FieldsFunc(y.Extra, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })
	if main == "" && len(extras) == 0 {
		return fmt.Errorf("no channel set")
	}
	label := main
	if label == "" {
		label = extras[0]
	}

	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var mu sync.Mutex
	streams := map[string]*ytStream{}
	finished := map[string]bool{} // chats that ended: don't rejoin them
	type exit struct {
		id    string
		ended bool
		err   error
	}
	exits := make(chan exit)
	lastErr := ""

	status := func() {
		mu.Lock()
		n := len(streams)
		mu.Unlock()
		switch {
		case n > 1:
			out.Status("live", fmt.Sprintf("%s (%d streams)", label, n))
		case n == 1:
			out.Status("live", label)
		case lastErr != "":
			out.Status("error", lastErr)
		default:
			out.Status("waiting", "waiting for "+label+" to go live")
		}
	}
	freeNumber := func() int {
		for n := 1; ; n++ {
			taken := false
			for _, st := range streams {
				taken = taken || st.n == n
			}
			if !taken {
				return n
			}
		}
	}
	scan := func() {
		ids, err := ytFindLive(ctx, main, extras)
		if ctx.Err() != nil {
			return
		}
		lastErr = ""
		if err != nil && len(ids) == 0 {
			lastErr = err.Error()
		}
		mu.Lock()
		for _, id := range ids {
			if streams[id] != nil || finished[id] || len(streams) >= ytMaxStreams {
				continue
			}
			sctx, scancel := context.WithCancel(ctx)
			st := &ytStream{n: freeNumber(), cancel: scancel}
			streams[id] = st
			badge := ""
			if st.n > 1 {
				badge = fmt.Sprintf("stream %d", st.n)
			}
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				ended, err := ytFollowChat(sctx, out, id, label, badge, func(v string) {
					mu.Lock()
					st.version = v
					mu.Unlock()
				})
				select {
				case exits <- exit{id, ended, err}:
				case <-ctx.Done():
				}
			}(id)
		}
		mu.Unlock()
		status()
	}
	viewers := func() {
		mu.Lock()
		var ask []func(context.Context) (int, bool, error)
		for id, st := range streams {
			if st.version != "" {
				ask = append(ask, ytViewers(id, st.version))
			}
		}
		mu.Unlock()
		total, known := 0, false
		for _, f := range ask {
			if n, live, err := f(ctx); err == nil && live {
				total, known = total+n, true
			}
		}
		if ctx.Err() != nil {
			return
		}
		if !known {
			total = -1
		}
		reportViewers(out, total)
	}

	scan()
	tick := time.NewTicker(ytScanEvery)
	defer tick.Stop()
	viewersSoon := time.After(ytFirstViewers)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-exits:
			mu.Lock()
			if st := streams[e.id]; st != nil {
				st.cancel()
				delete(streams, e.id)
			}
			if e.ended {
				finished[e.id] = true
			}
			mu.Unlock()
			if e.err != nil {
				log.Printf("[youtube] %s: %v", e.id, e.err)
				lastErr = e.err.Error()
			}
			status()
		case <-viewersSoon:
			viewers()
		case <-tick.C:
			scan()
			viewers()
		}
	}
}

// ytFollowChat reads one stream's chat until it ends (ended = true) or fails.
func ytFollowChat(ctx context.Context, out chat.Sink, videoID, label, badge string, connected func(clientVersion string)) (ended bool, err error) {
	page, err := httpGet(ctx, "https://www.youtube.com/live_chat?is_popout=1&v="+videoID, ytCookies)
	if err != nil {
		return false, err
	}
	cfg, err := ytParseChatPage(page)
	if err != nil {
		return false, err
	}
	connected(cfg.clientVersion)
	cont := cfg.continuation
	for {
		resp, err := ytFetch(ctx, cfg, cont)
		if err != nil {
			if ctx.Err() != nil {
				return false, nil
			}
			return false, err
		}
		msgs, next, wait, done := ytParseResponse(resp, label)
		for _, m := range msgs {
			if badge != "" {
				m.Badges = append(m.Badges, badge)
			}
			out.Emit(m)
		}
		if done || next == "" {
			return true, nil
		}
		cont = next
		if !sleepCtx(ctx, wait) {
			return false, nil
		}
	}
}

var (
	ytVideoIDRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	ytWatchURLRe   = regexp.MustCompile(`(?:v=|youtu\.be/|/live/|/shorts/)([A-Za-z0-9_-]{11})`)
	ytCanonicalRe  = regexp.MustCompile(`<link rel="canonical" href="https://www\.youtube\.com/(?:watch\?v=|shorts/|live/)([A-Za-z0-9_-]{11})"`)
	ytAPIKeyRe     = regexp.MustCompile(`"INNERTUBE_API_KEY":"([^"]+)"`)
	ytClientVerRe  = regexp.MustCompile(`"INNERTUBE_CLIENT_VERSION":"([^"]+)"`)
	ytContinuation = regexp.MustCompile(`"(?:invalidationContinuationData|timedContinuationData|reloadContinuationData)":\{(?:[^{}]|\{[^{}]*\})*?"continuation":"([^"]+)"`)
)

// ytVideo returns the video ID when in is a video (ID or link), not a channel.
func ytVideo(in string) (string, bool) {
	if ytVideoIDRe.MatchString(in) && !strings.HasPrefix(in, "@") {
		return in, true
	}
	if m := ytWatchURLRe.FindStringSubmatch(in); m != nil {
		return m[1], true
	}
	return "", false
}

// ytChannelURL turns a handle, channel ID or channel link into the channel's page.
func ytChannelURL(in string) string {
	switch {
	case strings.HasPrefix(in, "@"):
		return "https://www.youtube.com/" + in
	case strings.HasPrefix(in, "UC") && len(in) == 24:
		return "https://www.youtube.com/channel/" + in
	case strings.Contains(in, "youtube.com/"):
		u := strings.TrimRight(in, "/")
		for _, tab := range []string{"/live", "/streams", "/videos", "/shorts", "/featured"} {
			u = strings.TrimSuffix(u, tab)
		}
		if !strings.HasPrefix(u, "http") {
			u = "https://" + u
		}
		return u
	}
	return "https://www.youtube.com/@" + in
}

func ytResolveVideo(ctx context.Context, in string) (string, error) {
	if id, ok := ytVideo(in); ok {
		return id, nil
	}
	page, err := httpGet(ctx, ytChannelURL(in)+"/live", ytCookies)
	if err != nil {
		return "", err
	}
	// When the channel is live, /live's canonical URL is the stream's watch page.
	m := ytCanonicalRe.FindSubmatch(page)
	if m == nil || !bytes.Contains(page, []byte(`"isLive":true`)) {
		return "", errNotLive
	}
	return string(m[1]), nil
}

// ytFindLive lists the streams to read: the main channel's live stream first
// (what its /live page shows), then its other live streams (from its Live tab,
// e.g. a vertical stream), then anything in extras.
func ytFindLive(ctx context.Context, main string, extras []string) ([]string, error) {
	var ids []string
	var firstErr error
	add := func(id string) {
		for _, x := range ids {
			if x == id {
				return
			}
		}
		ids = append(ids, id)
	}
	look := func(in string) {
		if id, ok := ytVideo(in); ok {
			add(id)
			return
		}
		id, err := ytResolveVideo(ctx, in)
		if err == nil {
			add(id)
		} else if !errors.Is(err, errNotLive) && firstErr == nil {
			firstErr = err
		}
		// Other live streams on the channel. Best effort: the main one above
		// works even if YouTube changes this page.
		if page, err := httpGet(ctx, ytChannelURL(in)+"/streams", ytCookies); err == nil {
			for _, id := range ytLiveOnPage(page) {
				add(id)
			}
		}
	}
	if main != "" {
		look(main)
	}
	for _, in := range extras {
		look(in)
	}
	return ids, firstErr
}

var ytInitialDataRe = regexp.MustCompile(`(?:var ytInitialData|window\["ytInitialData"\])\s*=\s*`)

// ytLiveOnPage finds the videos a channel page marks as live now.
func ytLiveOnPage(page []byte) []string {
	loc := ytInitialDataRe.FindIndex(page)
	if loc == nil {
		return nil
	}
	var data any
	if err := json.NewDecoder(bytes.NewReader(page[loc[1]:])).Decode(&data); err != nil {
		return nil
	}
	var ids []string
	seen := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			id, _ := x["videoId"].(string)
			if id == "" {
				id, _ = x["contentId"].(string)
			}
			if ytVideoIDRe.MatchString(id) && !seen[id] && ytMarkedLive(x) {
				seen[id] = true
				ids = append(ids, id)
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(data)
	return ids
}

// ytMarkedLive reports whether a video's tile carries YouTube's LIVE badge.
func ytMarkedLive(tile map[string]any) bool {
	b, err := json.Marshal(tile)
	if err != nil {
		return false
	}
	for _, mark := range []string{`"style":"LIVE"`, `BADGE_STYLE_TYPE_LIVE_NOW`, `THUMBNAIL_OVERLAY_BADGE_STYLE_LIVE`} {
		if bytes.Contains(b, []byte(mark)) {
			return true
		}
	}
	return false
}

type ytChatConfig struct {
	apiKey, clientVersion, continuation string
}

func ytParseChatPage(page []byte) (ytChatConfig, error) {
	var c ytChatConfig
	if m := ytAPIKeyRe.FindSubmatch(page); m != nil {
		c.apiKey = string(m[1])
	}
	if m := ytClientVerRe.FindSubmatch(page); m != nil {
		c.clientVersion = string(m[1])
	}
	if m := ytContinuation.FindSubmatch(page); m != nil {
		c.continuation = string(m[1])
	}
	if c.clientVersion == "" || c.continuation == "" {
		return c, fmt.Errorf("couldn't read YouTube live chat (chat may be disabled for this stream)")
	}
	return c, nil
}

func ytFetch(ctx context.Context, c ytChatConfig, cont string) ([]byte, error) {
	body := fmt.Sprintf(`{"context":{"client":{"clientName":"WEB","clientVersion":%q,"hl":"en"}},"continuation":%q}`, c.clientVersion, cont)
	url := "https://www.youtube.com/youtubei/v1/live_chat/get_live_chat?prettyPrint=false"
	if c.apiKey != "" {
		url += "&key=" + c.apiKey
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Cookie", ytCookies["Cookie"])
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("youtube chat: HTTP %d", resp.StatusCode)
	}
	return b, nil
}

// ---- response parsing ----

type ytRuns struct {
	SimpleText string `json:"simpleText"`
	Runs       []struct {
		Text  string `json:"text"`
		Emoji *struct {
			Shortcuts []string `json:"shortcuts"`
			Image     struct {
				Thumbnails []struct {
					URL string `json:"url"`
				} `json:"thumbnails"`
			} `json:"image"`
		} `json:"emoji"`
	} `json:"runs"`
}

func (r ytRuns) parts() []chat.Part {
	if r.SimpleText != "" {
		return chat.TextParts(r.SimpleText)
	}
	var parts []chat.Part
	for _, run := range r.Runs {
		if run.Emoji != nil && len(run.Emoji.Image.Thumbnails) > 0 {
			alt := ""
			if len(run.Emoji.Shortcuts) > 0 {
				alt = run.Emoji.Shortcuts[0]
			}
			thumbs := run.Emoji.Image.Thumbnails
			parts = append(parts, chat.Part{Type: "emote", Text: alt, URL: thumbs[len(thumbs)-1].URL})
			continue
		}
		parts = append(parts, chat.Part{Type: "text", Text: run.Text})
	}
	return parts
}

func (r ytRuns) text() string {
	var b strings.Builder
	for _, p := range r.parts() {
		b.WriteString(p.Text)
	}
	return b.String()
}

type ytRenderer struct {
	ID            string `json:"id"`
	TimestampUsec string `json:"timestampUsec"`
	AuthorName    ytRuns `json:"authorName"`
	Message       ytRuns `json:"message"`
	AuthorBadges  []struct {
		Renderer struct {
			Tooltip string `json:"tooltip"`
		} `json:"liveChatAuthorBadgeRenderer"`
	} `json:"authorBadges"`
	PurchaseAmountText ytRuns `json:"purchaseAmountText"`
	HeaderSubtext      ytRuns `json:"headerSubtext"`
}

type ytResponse struct {
	ContinuationContents struct {
		LiveChatContinuation struct {
			Continuations []map[string]struct {
				Continuation string `json:"continuation"`
				TimeoutMs    int    `json:"timeoutMs"`
			} `json:"continuations"`
			Actions []struct {
				AddChatItemAction *struct {
					Item map[string]ytRenderer `json:"item"`
				} `json:"addChatItemAction"`
			} `json:"actions"`
		} `json:"liveChatContinuation"`
	} `json:"continuationContents"`
}

func ytParseResponse(body []byte, channel string) (msgs []chat.Message, next string, wait time.Duration, ended bool) {
	wait = 3 * time.Second
	var r ytResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, "", wait, false
	}
	lc := r.ContinuationContents.LiveChatContinuation
	if len(lc.Continuations) == 0 {
		return nil, "", wait, true
	}
	for _, c := range lc.Continuations[0] {
		next = c.Continuation
		if c.TimeoutMs > 0 {
			wait = time.Duration(c.TimeoutMs) * time.Millisecond
		}
	}
	if wait < time.Second {
		wait = time.Second
	} else if wait > 10*time.Second {
		wait = 10 * time.Second
	}
	for _, a := range lc.Actions {
		if a.AddChatItemAction == nil {
			continue
		}
		for kind, it := range a.AddChatItemAction.Item {
			m := chat.Message{ID: it.ID, Channel: channel, User: it.AuthorName.text()}
			switch kind {
			case "liveChatTextMessageRenderer":
				m.Kind = "chat"
				m.Parts = it.Message.parts()
			case "liveChatPaidMessageRenderer":
				m.Kind = "donation"
				m.Amount = it.PurchaseAmountText.text()
				m.Parts = it.Message.parts()
			case "liveChatMembershipItemRenderer":
				m.Kind = "sub"
				m.Parts = it.HeaderSubtext.parts()
				if len(it.Message.Runs) > 0 {
					m.Parts = append(append(m.Parts, chat.Part{Type: "text", Text: " — "}), it.Message.parts()...)
				}
			default:
				continue
			}
			if usec, err := strconv.ParseInt(it.TimestampUsec, 10, 64); err == nil {
				m.Time = time.UnixMicro(usec)
			}
			for _, b := range it.AuthorBadges {
				switch t := strings.ToLower(b.Renderer.Tooltip); {
				case t == "owner":
					m.Badges = append(m.Badges, "broadcaster")
				case t == "moderator":
					m.Badges = append(m.Badges, "mod")
				case t == "verified":
					m.Badges = append(m.Badges, "verified")
				case strings.HasPrefix(t, "member"):
					m.Badges = append(m.Badges, "sub")
				}
			}
			msgs = append(msgs, m)
		}
	}
	return msgs, next, wait, false
}
