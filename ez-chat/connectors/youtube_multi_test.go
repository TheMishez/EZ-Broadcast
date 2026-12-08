package connectors

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

type ytTestSink struct {
	mu      sync.Mutex
	msgs    []chat.Message
	details []string
	viewers []int
}

func (s *ytTestSink) Emit(m chat.Message) { s.mu.Lock(); s.msgs = append(s.msgs, m); s.mu.Unlock() }
func (s *ytTestSink) Status(st, d string) {
	s.mu.Lock()
	s.details = append(s.details, st+": "+d)
	s.mu.Unlock()
}
func (s *ytTestSink) Viewers(n int) { s.mu.Lock(); s.viewers = append(s.viewers, n); s.mu.Unlock() }

// A channel live with two streams at once (e.g. normal + vertical): EZ Chat
// reads both chats, tags the second one, and adds the viewers up.
func TestYouTubeTwoStreams(t *testing.T) {
	// The Live tab: AAAAAAAAAAA (old layout) and BBBBBBBBBBB (newer layout)
	// are live, CCCCCCCCCCC is an old stream.
	streamsTab := `<script>var ytInitialData = {"contents":{"tabs":[{"tabRenderer":{"content":{"richGridRenderer":{"contents":[
	  {"richItemRenderer":{"content":{"videoRenderer":{"videoId":"AAAAAAAAAAA",
	    "thumbnailOverlays":[{"thumbnailOverlayTimeStatusRenderer":{"text":{"runs":[{"text":"LIVE"}]},"style":"LIVE"}}]}}}},
	  {"richItemRenderer":{"content":{"lockupViewModel":{"contentId":"BBBBBBBBBBB","contentType":"LOCKUP_CONTENT_TYPE_VIDEO",
	    "contentImage":{"thumbnailViewModel":{"overlays":[{"thumbnailOverlayBadgeViewModel":{"thumbnailBadges":[{"thumbnailBadgeViewModel":{"text":"LIVE","badgeStyle":"THUMBNAIL_OVERLAY_BADGE_STYLE_LIVE"}}]}}]}}}}}},
	  {"richItemRenderer":{"content":{"videoRenderer":{"videoId":"CCCCCCCCCCC",
	    "thumbnailOverlays":[{"thumbnailOverlayTimeStatusRenderer":{"text":{"simpleText":"1:02:03"},"style":"DEFAULT"}}]}}}}
	]}}}}]}};</script>`
	chatMsg := func(id, text, next string) string {
		return fmt.Sprintf(`{"continuationContents":{"liveChatContinuation":{
		  "continuations":[{"timedContinuationData":{"continuation":%q,"timeoutMs":1000}}],
		  "actions":[{"addChatItemAction":{"item":{"liveChatTextMessageRenderer":{
		    "id":%q,"authorName":{"simpleText":"@fan"},"message":{"runs":[{"text":%q}]}}}}}]}}}`, next, id, text)
	}
	var mu sync.Mutex
	sent := map[string]bool{}
	old := httpClient
	httpClient = &http.Client{Transport: rewriteTo{func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}
		switch {
		case r.URL.Path == "/@me/live":
			io.WriteString(w, `<link rel="canonical" href="https://www.youtube.com/watch?v=AAAAAAAAAAA">"isLive":true`)
		case r.URL.Path == "/@me/streams":
			io.WriteString(w, streamsTab)
		case r.URL.Path == "/live_chat":
			v := r.URL.Query().Get("v")
			fmt.Fprintf(w, `"INNERTUBE_CLIENT_VERSION":"2.1","continuations":[{"invalidationContinuationData":{"continuation":"c-%s"}}]`, v)
		case strings.HasSuffix(r.URL.Path, "/get_live_chat"):
			mu.Lock()
			defer mu.Unlock()
			for _, v := range []string{"AAAAAAAAAAA", "BBBBBBBBBBB", "CCCCCCCCCCC"} {
				if strings.Contains(string(body), `"c-`+v+`"`) && !sent[v] {
					sent[v] = true
					io.WriteString(w, chatMsg("m-"+v, "hi from "+v, "c-"+v))
					return
				}
			}
			io.WriteString(w, `{"continuationContents":{"liveChatContinuation":{"continuations":[{"timedContinuationData":{"continuation":"again","timeoutMs":1000}}]}}}`)
		case strings.HasSuffix(r.URL.Path, "/updated_metadata"):
			n := 10
			if strings.Contains(string(body), "BBBBBBBBBBB") {
				n = 5
			}
			fmt.Fprintf(w, `{"actions":[{"updateViewershipAction":{"viewCount":{"videoViewCountRenderer":{"isLive":true,"originalViewCount":"%d"}}}}]}`, n)
		default:
			w.WriteHeader(404)
		}
	}}}
	oldFirst := ytFirstViewers
	ytFirstViewers = 300 * time.Millisecond
	defer func() { httpClient, ytFirstViewers = old, oldFirst }()

	sink := &ytTestSink{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		(&YouTube{Channel: "@me"}).Run(ctx, sink)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		sink.mu.Lock()
		ok := len(sink.msgs) >= 2 && len(sink.viewers) > 0
		sink.mu.Unlock()
		if ok || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.msgs) != 2 {
		t.Fatalf("messages: %+v", sink.msgs)
	}
	for _, m := range sink.msgs {
		switch m.ID {
		case "m-AAAAAAAAAAA":
			if len(m.Badges) != 0 {
				t.Errorf("main stream shouldn't be tagged: %v", m.Badges)
			}
		case "m-BBBBBBBBBBB":
			if len(m.Badges) != 1 || m.Badges[0] != "stream 2" {
				t.Errorf("second stream should say stream 2: %v", m.Badges)
			}
		default:
			t.Errorf("unexpected message %+v (the old stream must not be joined)", m)
		}
	}
	if v := sink.viewers[len(sink.viewers)-1]; v != 15 {
		t.Errorf("viewers = %d, want 10 + 5", v)
	}
	if !strings.Contains(strings.Join(sink.details, "\n"), "live: @me (2 streams)") {
		t.Errorf("status: %v", sink.details)
	}
}

func TestYouTubeLinks(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.youtube.com/shorts/AbCdEfGhIjK":      "AbCdEfGhIjK",
		"https://youtube.com/live/AbCdEfGhIjK?si=x":       "AbCdEfGhIjK",
		"https://www.youtube.com/watch?v=AbCdEfGhIjK&t=1": "AbCdEfGhIjK",
		"AbCdEfGhIjK": "AbCdEfGhIjK",
	} {
		if got, ok := ytVideo(in); !ok || got != want {
			t.Errorf("ytVideo(%q) = %q, %v", in, got, ok)
		}
	}
	for in, want := range map[string]string{
		"@me":                                 "https://www.youtube.com/@me",
		"https://www.youtube.com/@me/streams": "https://www.youtube.com/@me",
		"youtube.com/@me/live":                "https://youtube.com/@me",
		"UCabcdefghijklmnopqrstuv":            "https://www.youtube.com/channel/UCabcdefghijklmnopqrstuv",
	} {
		if got := ytChannelURL(in); got != want {
			t.Errorf("ytChannelURL(%q) = %q, want %q", in, got, want)
		}
	}
}
