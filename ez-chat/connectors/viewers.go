package connectors

// Live viewer counts, for the combined count in the dock. Each platform reports
// through the sink when it can; -1 means "not known / not live".

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

const viewerPollEvery = 60 * time.Second

func reportViewers(out chat.Sink, n int) {
	if vs, ok := out.(chat.ViewerSink); ok {
		vs.Viewers(n)
	}
}

// pollViewers asks fetch for the count now and then every interval until ctx
// ends. Errors and offline streams clear the count; chat keeps working.
func pollViewers(ctx context.Context, out chat.Sink, fetch func(context.Context) (int, bool, error)) {
	if _, ok := out.(chat.ViewerSink); !ok {
		return
	}
	go func() {
		for {
			n, live, err := fetch(ctx)
			if ctx.Err() != nil {
				return
			}
			if err != nil || !live {
				n = -1
			}
			reportViewers(out, n)
			if !sleepCtx(ctx, viewerPollEvery) {
				return
			}
		}
	}()
}

func httpPostJSON(ctx context.Context, url, body string, header map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("POST %s: HTTP %d", redact(url), resp.StatusCode)
	}
	return b, nil
}

// Twitch's public web client ID (what twitch.tv itself sends for logged-out viewers).
const twitchWebClientID = "kimne78kx3ncx6brgo4mv6wki5h1ko"

func twitchViewers(login string) func(context.Context) (int, bool, error) {
	return func(ctx context.Context) (int, bool, error) {
		q, _ := json.Marshal(map[string]any{
			"query":     "query($l:String!){user(login:$l){stream{viewersCount}}}",
			"variables": map[string]string{"l": login},
		})
		b, err := httpPostJSON(ctx, "https://gql.twitch.tv/gql", string(q), map[string]string{"Client-Id": twitchWebClientID})
		if err != nil {
			return 0, false, err
		}
		return parseTwitchViewers(b)
	}
}

func parseTwitchViewers(b []byte) (int, bool, error) {
	var v struct {
		Data struct {
			User *struct {
				Stream *struct {
					ViewersCount int `json:"viewersCount"`
				} `json:"stream"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return 0, false, err
	}
	if v.Data.User == nil || v.Data.User.Stream == nil {
		return 0, false, nil
	}
	return v.Data.User.Stream.ViewersCount, true, nil
}

func kickViewers(slug string) func(context.Context) (int, bool, error) {
	return func(ctx context.Context) (int, bool, error) {
		b, err := httpGet(ctx, "https://kick.com/api/v2/channels/"+slug, map[string]string{"Accept": "application/json"})
		if err != nil {
			return 0, false, err
		}
		return parseKickViewers(b)
	}
}

func parseKickViewers(b []byte) (int, bool, error) {
	var v struct {
		Livestream *struct {
			IsLive      bool `json:"is_live"`
			ViewerCount int  `json:"viewer_count"`
		} `json:"livestream"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return 0, false, err
	}
	if v.Livestream == nil || !v.Livestream.IsLive {
		return 0, false, nil
	}
	return v.Livestream.ViewerCount, true, nil
}

func ytViewers(videoID, clientVersion string) func(context.Context) (int, bool, error) {
	return func(ctx context.Context) (int, bool, error) {
		body := fmt.Sprintf(`{"context":{"client":{"clientName":"WEB","clientVersion":%q,"hl":"en"}},"videoId":%q}`, clientVersion, videoID)
		b, err := httpPostJSON(ctx, "https://www.youtube.com/youtubei/v1/updated_metadata?prettyPrint=false", body, ytCookies)
		if err != nil {
			return 0, false, err
		}
		return parseYTViewers(b)
	}
}

func parseYTViewers(b []byte) (int, bool, error) {
	var v struct {
		Actions []struct {
			UpdateViewershipAction *struct {
				ViewCount struct {
					Renderer struct {
						IsLive            bool   `json:"isLive"`
						OriginalViewCount string `json:"originalViewCount"`
					} `json:"videoViewCountRenderer"`
				} `json:"viewCount"`
			} `json:"updateViewershipAction"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return 0, false, err
	}
	for _, a := range v.Actions {
		if r := a.UpdateViewershipAction; r != nil {
			n, err := strconv.Atoi(r.ViewCount.Renderer.OriginalViewCount)
			// Not live: the count is total views, not people watching now.
			return n, err == nil && r.ViewCount.Renderer.IsLive, nil
		}
	}
	return 0, false, nil
}
