package connectors

// YouTube: reads the same live-chat feed youtube.com's popout chat uses.
// No API key or Google login needed, and no daily quota. It waits for the
// channel to go live, then follows its chat.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

type YouTube struct {
	Channel string // @handle, channel ID (UC...), channel URL, or a video URL/ID
}

func (y *YouTube) Platform() string { return "youtube" }

var errNotLive = errors.New("not live")

// Skip the EU cookie-consent interstitial.
var ytCookies = map[string]string{"Cookie": "CONSENT=YES+1; SOCS=CAI"}

func (y *YouTube) Run(ctx context.Context, out chat.Sink) error {
	in := strings.TrimSpace(y.Channel)
	if in == "" {
		return fmt.Errorf("no channel set")
	}
	var videoID string
	for {
		var err error
		videoID, err = ytResolveVideo(ctx, in)
		if err == nil {
			break
		}
		if !errors.Is(err, errNotLive) {
			return err
		}
		out.Status("waiting", "waiting for "+in+" to go live")
		if !sleepCtx(ctx, 60*time.Second) {
			return nil
		}
	}

	page, err := httpGet(ctx, "https://www.youtube.com/live_chat?is_popout=1&v="+videoID, ytCookies)
	if err != nil {
		return err
	}
	cfg, err := ytParseChatPage(page)
	if err != nil {
		return err
	}
	out.Status("live", in)
	vctx, stopViewers := context.WithCancel(ctx)
	defer stopViewers()
	pollViewers(vctx, out, ytViewers(videoID, cfg.clientVersion))

	cont := cfg.continuation
	for {
		resp, err := ytFetch(ctx, cfg, cont)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		msgs, next, wait, ended := ytParseResponse(resp, in)
		for _, m := range msgs {
			out.Emit(m)
		}
		if ended || next == "" {
			return fmt.Errorf("stream chat ended")
		}
		cont = next
		if !sleepCtx(ctx, wait) {
			return nil
		}
	}
}

var (
	ytVideoIDRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	ytWatchURLRe   = regexp.MustCompile(`(?:v=|youtu\.be/|/live/)([A-Za-z0-9_-]{11})`)
	ytCanonicalRe  = regexp.MustCompile(`<link rel="canonical" href="https://www\.youtube\.com/watch\?v=([A-Za-z0-9_-]{11})"`)
	ytAPIKeyRe     = regexp.MustCompile(`"INNERTUBE_API_KEY":"([^"]+)"`)
	ytClientVerRe  = regexp.MustCompile(`"INNERTUBE_CLIENT_VERSION":"([^"]+)"`)
	ytContinuation = regexp.MustCompile(`"(?:invalidationContinuationData|timedContinuationData|reloadContinuationData)":\{(?:[^{}]|\{[^{}]*\})*?"continuation":"([^"]+)"`)
)

func ytResolveVideo(ctx context.Context, in string) (string, error) {
	if ytVideoIDRe.MatchString(in) && !strings.HasPrefix(in, "@") {
		return in, nil
	}
	if m := ytWatchURLRe.FindStringSubmatch(in); m != nil {
		return m[1], nil
	}
	var url string
	switch {
	case strings.HasPrefix(in, "@"):
		url = "https://www.youtube.com/" + in + "/live"
	case strings.HasPrefix(in, "UC") && len(in) == 24:
		url = "https://www.youtube.com/channel/" + in + "/live"
	case strings.Contains(in, "youtube.com/"):
		url = strings.TrimRight(in, "/") + "/live"
	default:
		url = "https://www.youtube.com/@" + in + "/live"
	}
	page, err := httpGet(ctx, url, ytCookies)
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
