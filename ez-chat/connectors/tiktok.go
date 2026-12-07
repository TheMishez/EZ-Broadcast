package connectors

// TikTok LIVE: TikTok has no official API for reading LIVE chat. Like every
// TikTok chat tool, this reads the same push connection TikTok's own web player
// uses. TikTok only accepts that connection with a signed URL, and the signing
// is done by Euler Stream (eulerstream.com), which needs a free API key. This
// follows the open-source TikTok-Live-Connector library and may need updating
// when TikTok changes its internals.
//
//   1. www.tiktok.com/@user/live           -> room id, and whether they're live
//      (checked once a minute while offline, so the Euler quota isn't used)
//   2. api.eulerstream.com/webcast/rooms/<room>/connect
//      -> protobuf fetch result: recent messages, push server, cursor, cookie
//   3. WebSocket to the push server: binary protobuf frames (often gzipped),
//      heartbeat every 10s, acks when asked.

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// Overridden in tests.
var (
	tiktokWebBase   = "https://www.tiktok.com"
	tiktokEulerBase = "https://api.eulerstream.com"
	tiktokDialURL   = func(u string) string { return u }
	tiktokPingEvery = 10 * time.Second
)

// Euler signs for this exact browser identity, and the push connection must
// then present the same one.
const (
	tiktokUA          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	tiktokClient      = "ez-chat"
	tiktokOfflineWait = 60 * time.Second
)

type TikTok struct {
	Channel string // username from tiktok.com/@<name>
	APIKey  string // Euler Stream API key
}

func (t *TikTok) Platform() string { return "tiktok" }

var errTikTokOffline = errors.New("not live")

func tiktokName(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"https://", "http://", "www.", "tiktok.com/", "@"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimSuffix(strings.Trim(s, "/"), "/live")
	return strings.ToLower(strings.Trim(s, "/"))
}

// tiktokJar keeps the cookies TikTok and Euler hand out; the push server wants them back.
type tiktokJar map[string]string

func (j tiktokJar) addSetCookie(h string) {
	kv := strings.SplitN(strings.SplitN(h, ";", 2)[0], "=", 2)
	if len(kv) == 2 && strings.TrimSpace(kv[0]) != "" {
		j[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
	}
}

func (j tiktokJar) header() string {
	var parts []string
	for k, v := range j {
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "; ")
}

var tiktokSigiRe = regexp.MustCompile(`(?s)<script id="SIGI_STATE" type="application/json">(.*?)</script>`)

type tiktokRoomUser struct {
	User struct {
		RoomID string `json:"roomId"`
	} `json:"user"`
	LiveRoom struct {
		Status int `json:"status"`
	} `json:"liveRoom"`
}

// tiktokRoom finds the user's current room id; errTikTokOffline when they aren't live.
func tiktokRoom(ctx context.Context, name string, jar tiktokJar) (string, error) {
	get := func(u string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", tiktokUA)
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.Header.Set("Referer", tiktokWebBase+"/")
		if c := jar.header(); c != "" {
			req.Header.Set("Cookie", c)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		for _, c := range resp.Header.Values("Set-Cookie") {
			jar.addSetCookie(c)
		}
		if resp.StatusCode == 404 {
			return nil, fmt.Errorf("no TikTok account called @%s", name)
		}
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("TikTok: HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	}
	check := func(info tiktokRoomUser) (string, error) {
		// status 2 = live, 4 = ended; a room id alone can be a stale one.
		if info.User.RoomID == "" || info.User.RoomID == "0" || info.LiveRoom.Status == 4 {
			return "", errTikTokOffline
		}
		return info.User.RoomID, nil
	}

	// The live page embeds the room as JSON...
	page, err := get(tiktokWebBase + "/@" + url.PathEscape(name) + "/live")
	if err == nil {
		if m := tiktokSigiRe.FindSubmatch(page); m != nil {
			var sigi struct {
				LiveRoom struct {
					LiveRoomUserInfo *tiktokRoomUser `json:"liveRoomUserInfo"`
				} `json:"LiveRoom"`
			}
			if json.Unmarshal(m[1], &sigi) == nil && sigi.LiveRoom.LiveRoomUserInfo != nil {
				return check(*sigi.LiveRoom.LiveRoomUserInfo)
			}
		}
	} else if strings.HasPrefix(err.Error(), "no TikTok account") {
		return "", err
	}
	// ...and TikTok's web API has it too, for when the page markup changes.
	q := url.Values{"aid": {"1988"}, "app_name": {"tiktok_web"}, "device_platform": {"web_pc"},
		"uniqueId": {name}, "sourceType": {"54"}}
	body, err := get(tiktokWebBase + "/api-live/user/room/?" + q.Encode())
	if err != nil {
		return "", err
	}
	var api struct {
		StatusCode int            `json:"statusCode"`
		Message    string         `json:"message"`
		Data       tiktokRoomUser `json:"data"`
	}
	if err := json.Unmarshal(body, &api); err != nil {
		return "", fmt.Errorf("unexpected response from TikTok (blocked or captcha?)")
	}
	if api.StatusCode != 0 {
		if api.StatusCode == 19881007 { // "user not found"
			return "", fmt.Errorf("no TikTok account called @%s", name)
		}
		return "", fmt.Errorf("TikTok: %s (%d)", api.Message, api.StatusCode)
	}
	return check(api.Data)
}

// tiktokFetch is one decoded ProtoMessageFetchResult.
type tiktokFetch struct {
	messages    []tiktokRaw
	cursor      string
	internalExt string
	routeParams map[string]string
	needAck     bool
	pushServer  string
}

type tiktokRaw struct {
	method  string
	payload []byte
	id      uint64
}

func tiktokParseFetch(b []byte) (tiktokFetch, error) {
	f, err := pbParse(b)
	if err != nil {
		return tiktokFetch{}, err
	}
	r := tiktokFetch{cursor: f.str(2), internalExt: f.str(5), needAck: f.bool(9), pushServer: f.str(10),
		routeParams: map[string]string{}}
	for _, m := range f.all(1) {
		mf, err := pbParse(m)
		if err != nil {
			continue
		}
		r.messages = append(r.messages, tiktokRaw{method: mf.str(1), payload: mf.bytes(2), id: mf.uint(3)})
	}
	for _, e := range f.all(7) {
		if ef, err := pbParse(e); err == nil && ef.str(1) != "" {
			r.routeParams[ef.str(1)] = ef.str(2)
		}
	}
	return r, nil
}

// tiktokConnect asks Euler Stream for a signed push-server connection.
func tiktokConnect(ctx context.Context, roomID, key string, jar tiktokJar) (tiktokFetch, string, error) {
	q := url.Values{"client": {tiktokClient}, "user_agent": {tiktokUA}, "client_enter": {"true"},
		"platform": {"web"}, "apiKey": {key}}
	req, err := http.NewRequestWithContext(ctx, "GET",
		tiktokEulerBase+"/webcast/rooms/"+url.PathEscape(roomID)+"/connect?"+q.Encode(), nil)
	if err != nil {
		return tiktokFetch{}, "", err
	}
	req.Header.Set("x-api-key", key)
	req.Header.Set("Accept", "application/protobuf,application/json")
	req.Header.Set("User-Agent", "EZChat/1.0")
	resp, err := httpClient.Do(req)
	if err != nil {
		return tiktokFetch{}, "", fmt.Errorf("couldn't reach Euler Stream (TikTok signing): %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != 200 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &e)
		switch resp.StatusCode {
		case 401, 403:
			return tiktokFetch{}, "", fmt.Errorf("Euler Stream rejected the API key; check it in EZ Chat settings")
		case 402:
			return tiktokFetch{}, "", fmt.Errorf("Euler Stream: this needs a paid plan (%s)", e.Message)
		case 429:
			return tiktokFetch{}, "", fmt.Errorf("Euler Stream: too many TikTok connections for your plan, try again later")
		}
		if e.Message != "" {
			return tiktokFetch{}, "", fmt.Errorf("Euler Stream: %s (HTTP %d)", e.Message, resp.StatusCode)
		}
		return tiktokFetch{}, "", fmt.Errorf("Euler Stream: HTTP %d", resp.StatusCode)
	}
	if c := resp.Header.Get("x-set-tt-cookie"); c != "" {
		jar.addSetCookie(c)
	}
	if id := resp.Header.Get("x-room-id"); id != "" {
		roomID = id
	}
	fr, err := tiktokParseFetch(body)
	if err != nil || fr.pushServer == "" || fr.cursor == "" {
		return tiktokFetch{}, "", fmt.Errorf("unexpected response from Euler Stream")
	}
	return fr, roomID, nil
}

func tiktokWSURL(fr tiktokFetch, roomID string) string {
	q := url.Values{
		"version_code": {"180800"}, "aid": {"1988"}, "app_language": {"en"}, "app_name": {"tiktok_web"},
		"browser_platform": {"Win32"}, "browser_language": {"en-US"}, "browser_name": {"Mozilla"},
		"browser_version": {strings.TrimPrefix(tiktokUA, "Mozilla/")}, "browser_online": {"true"},
		"cookie_enabled": {"true"}, "tz_name": {"Etc/UTC"}, "device_platform": {"web"},
		"identity": {"audience"}, "live_id": {"12"}, "webcast_language": {"en"}, "ws_direct": {"0"},
		"sup_ws_ds_opt": {"1"}, "update_version_code": {"2.0.0"}, "did_rule": {"3"},
		"screen_height": {"1080"}, "screen_width": {"1920"}, "heartbeat_duration": {"0"},
		"resp_content_type": {"protobuf"}, "history_comment_count": {"6"}, "client_enter": {"1"},
		"last_rtt": {"150"}, "compress": {"gzip"}, "room_id": {roomID},
		"internal_ext": {fr.internalExt}, "cursor": {fr.cursor},
	}
	for k, v := range fr.routeParams {
		if v != "" {
			q.Set(k, v)
		}
	}
	sep := "?"
	if strings.Contains(fr.pushServer, "?") {
		sep = "&"
	}
	return fr.pushServer + sep + q.Encode() + "&version_code=270000"
}

// tiktokFrame wraps a payload in a WebcastPushFrame.
func tiktokFrame(payloadType string, payload []byte, logID uint64) []byte {
	w := &pbWriter{}
	w.uint(2, logID).str(6, "pb").str(7, payloadType).bytes(8, payload)
	return w.b
}

func tiktokRandomID() uint64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return binary.LittleEndian.Uint64(b[:]) >> 1
}

func (t *TikTok) Run(ctx context.Context, out chat.Sink) error {
	name := tiktokName(t.Channel)
	if name == "" {
		return fmt.Errorf("no channel set")
	}
	key := strings.TrimSpace(t.APIKey)
	if key == "" {
		return fmt.Errorf("add your free Euler Stream API key in EZ Chat settings (TikTok needs it)")
	}

	jar := tiktokJar{}
	var roomID string
	for {
		var err error
		roomID, err = tiktokRoom(ctx, name, jar)
		if err == nil {
			break
		}
		if !errors.Is(err, errTikTokOffline) {
			return err
		}
		out.Status("waiting", "waiting for @"+name+" to go live")
		if !sleepCtx(ctx, tiktokOfflineWait) {
			return nil
		}
	}

	fr, roomID, err := tiktokConnect(ctx, roomID, key, jar)
	if err != nil {
		return err
	}
	ended := false
	handle := func(fr tiktokFetch) {
		for _, raw := range fr.messages {
			if raw.method == "WebcastRoomUserSeqMessage" {
				if f, err := pbParse(raw.payload); err == nil {
					reportViewers(out, int(f.uint(3)))
				}
				continue
			}
			m, ok, end := tiktokMessage(raw, name)
			if ok {
				out.Emit(m)
			}
			ended = ended || end
		}
	}
	handle(fr) // recent chat from before we joined

	ws, err := wsDial(tiktokDialURL(tiktokWSURL(fr, roomID)), http.Header{
		"User-Agent": {tiktokUA}, "Cookie": {jar.header()}, "Origin": {tiktokWebBase}})
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); ws.Close() }()
	defer ws.Close()

	room, _ := strconv.ParseUint(roomID, 10, 64)
	enter := (&pbWriter{}).uint(1, room).uint(4, 12).str(5, "audience").
		uint(8, tiktokRandomID()).str(9, "0").b
	if err := ws.WriteBinary(tiktokFrame("im_enter_room", enter, 0)); err != nil {
		return err
	}
	out.Status("live", "@"+name)

	// Heartbeats beside the reader; a failed write closes the socket to unblock it.
	var once sync.Once
	stop := make(chan struct{})
	defer once.Do(func() { close(stop) })
	go func() {
		tick := time.NewTicker(tiktokPingEvery)
		defer tick.Stop()
		for seq := uint64(1); ; seq++ {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
			hb := (&pbWriter{}).uint(1, room).uint(2, seq).b
			if ws.WriteBinary(tiktokFrame("hb", hb, 0)) != nil {
				ws.Close()
				return
			}
		}
	}()

	unknownLogged := false
	for {
		_ = ws.SetReadDeadline(time.Now().Add(60 * time.Second))
		raw, err := ws.ReadText()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		frame, err := pbParse([]byte(raw))
		if err != nil {
			continue
		}
		if frame.str(7) != "msg" {
			continue // hb / im_enter_room_resp
		}
		payload := frame.bytes(8)
		if len(payload) > 2 && payload[0] == 0x1f && payload[1] == 0x8b {
			zr, err := gzip.NewReader(bytes.NewReader(payload))
			if err != nil {
				continue
			}
			payload, err = io.ReadAll(io.LimitReader(zr, 16<<20))
			if err != nil {
				continue
			}
		}
		fr, err := tiktokParseFetch(payload)
		if err != nil {
			if !unknownLogged {
				unknownLogged = true
				log.Printf("[tiktok] couldn't read a push frame (%d bytes)", len(payload))
			}
			continue
		}
		if fr.needAck && fr.internalExt != "" {
			if logID := frame.uint(2); logID != 0 {
				_ = ws.WriteBinary(tiktokFrame("ack", []byte(fr.internalExt), logID))
			}
		}
		handle(fr)
		if ended {
			return fmt.Errorf("@%s ended the LIVE", name)
		}
	}
}

// tiktokMessage turns one pushed message into a chat line. end reports that the
// stream finished (a control message).
func tiktokMessage(raw tiktokRaw, channel string) (m chat.Message, ok, end bool) {
	f, err := pbParse(raw.payload)
	if err != nil {
		return m, false, false
	}
	common := f.msg(1)
	id := raw.id
	if id == 0 {
		id = common.uint(2)
	}
	m = chat.Message{ID: strconv.FormatUint(id, 10), Channel: channel, Time: time.Now()}
	if ms := common.uint(4); ms > 0 {
		m.Time = time.UnixMilli(int64(ms))
	}
	user := func(u pbFields) string {
		if n := strings.TrimSpace(u.str(3)); n != "" {
			return n
		}
		return u.str(38) // @handle
	}

	switch raw.method {
	case "WebcastChatMessage":
		text := strings.TrimSpace(f.str(3))
		if text == "" {
			return m, false, false
		}
		m.Kind = "chat"
		m.User = user(f.msg(2))
		m.Parts = chat.TextParts(text)
		ident := f.msg(18)
		if ident.bool(6) {
			m.Badges = append(m.Badges, "broadcaster")
		}
		if ident.bool(5) {
			m.Badges = append(m.Badges, "mod")
		}
		if ident.bool(2) {
			m.Badges = append(m.Badges, "sub")
		}
		return m, m.User != "", false
	case "WebcastGiftMessage":
		gift := f.msg(15)
		// Streakable gifts (type 1) arrive once per tap; show only the final count.
		if gift.uint(11) == 1 && !f.bool(9) {
			return m, false, false
		}
		name := gift.str(16)
		if name == "" {
			name = "a gift"
		}
		count := f.uint(5)
		if count == 0 {
			count = 1
		}
		m.Kind = "sub" // highlighted card, like subs and super chats
		m.Alert = "gift"
		m.User = user(f.msg(7))
		text := "sent " + name
		if count > 1 {
			text += fmt.Sprintf(" ×%d", count)
		}
		m.Parts = chat.TextParts(text)
		return m, m.User != "", false
	case "WebcastSocialMessage":
		// action 1 = followed the host (3 = shared the live). The ID is the
		// follower's, so the alert box shows each follow once.
		if f.uint(4) != 1 {
			return m, false, false
		}
		u := f.msg(2)
		m.Kind, m.Alert = "system", "follow"
		m.User = user(u)
		if h := cmp.Or(u.str(38), m.User); h != "" {
			m.ID = "follow:" + h
		}
		m.Parts = chat.TextParts("followed")
		return m, m.User != "", false
	case "WebcastControlMessage":
		action := f.uint(2)
		return m, false, action == 3 || action == 4 // ended / suspended
	}
	return m, false, false
}
