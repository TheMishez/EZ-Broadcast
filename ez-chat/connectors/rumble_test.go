package connectors

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// rewriteTo sends every request to one fake handler, so Run's rumble.com URL works in tests.
type rewriteTo struct{ h http.HandlerFunc }

func (rt rewriteTo) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := &fakeResp{header: http.Header{}, code: 200}
	rt.h(rec, r)
	return &http.Response{StatusCode: rec.code, Header: rec.header, Body: io.NopCloser(strings.NewReader(rec.body.String())), Request: r}, nil
}

type fakeResp struct {
	header http.Header
	body   strings.Builder
	code   int
}

func (f *fakeResp) Header() http.Header         { return f.header }
func (f *fakeResp) Write(b []byte) (int, error) { return f.body.WriteString(string(b)) }
func (f *fakeResp) WriteHeader(c int)           { f.code = c }

func TestRumbleSubsAndGifts(t *testing.T) {
	// Poll 1 is the baseline (nothing pops up); poll 2 has a new sub and a new
	// gift; poll 3 only hands out a gift (remaining_gifts drops): no new alerts.
	polls := []string{
		`{"type":"channel","channel_name":"Mishez","followers":{"latest_follower":{"username":"oldfan","followed_on":"2026-12-01T10:00:00+00:00"}},
		  "subscribers":{"latest_subscriber":{"username":"oldsub","subscribed_on":"2026-12-01T10:00:00+00:00"}},
		  "gifted_subs":{"num_gifted_subs":1,"latest_gifted_sub":{"purchased_by":"oldgifter","total_gifts":5,"remaining_gifts":0,"video_id":1,"gift_type":"channel"}},"livestreams":[]}`,
		`{"type":"channel","channel_name":"Mishez","followers":{"latest_follower":{"username":"oldfan","followed_on":"2026-12-01T10:00:00+00:00"}},
		  "subscribers":{"latest_subscriber":{"username":"newsub","amount_dollars":5,"subscribed_on":"2026-12-08T10:00:00+00:00"}},
		  "gifted_subs":{"num_gifted_subs":2,"latest_gifted_sub":{"purchased_by":"bigfan","total_gifts":10,"remaining_gifts":10,"video_id":2,"gift_type":"channel"}},"livestreams":[]}`,
		`{"type":"channel","channel_name":"Mishez","followers":{"latest_follower":{"username":"oldfan","followed_on":"2026-12-01T10:00:00+00:00"}},
		  "subscribers":{"latest_subscriber":{"username":"newsub","amount_dollars":5,"subscribed_on":"2026-12-08T10:00:00+00:00"}},
		  "gifted_subs":{"num_gifted_subs":2,"latest_gifted_sub":{"purchased_by":"bigfan","total_gifts":10,"remaining_gifts":4,"video_id":2,"gift_type":"channel"}},"livestreams":[]}`,
	}
	var n atomic.Int32
	old := httpClient
	httpClient = &http.Client{Transport: rewriteTo{func(w http.ResponseWriter, r *http.Request) {
		i := min(int(n.Add(1))-1, len(polls)-1)
		io.WriteString(w, polls[i])
	}}}
	defer func() { httpClient = old }()

	sink := &testSink{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		(&Rumble{APIURL: "https://rumble.com/-livestream-api/get-data?key=x", PollInterval: 2 * time.Second}).Run(ctx, sink)
		close(done)
	}()
	for n.Load() < 4 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	sink.mu.Lock()
	defer sink.mu.Unlock()
	var got []string
	for _, m := range sink.msgs {
		got = append(got, fmt.Sprintf("%s/%s/%s/%d", m.Kind, m.Alert, m.User, m.Count))
	}
	want := "sub//newsub/0 sub/gift/bigfan/10"
	if g := strings.Join(got, " "); g != want && g != "sub/gift/bigfan/10 sub//newsub/0" {
		t.Fatalf("emitted %q, want %q", g, want)
	}
}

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
