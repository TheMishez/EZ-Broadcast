package connectors

// Rumble: official Live Stream API (beta). The streamer creates a private API
// URL at https://rumble.com/account/livestream-api and pastes it in settings.
// The API is polled, so Rumble chat lags the others by a few seconds.

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

type Rumble struct {
	APIURL       string
	PollInterval time.Duration // default 3s
}

func (r *Rumble) Platform() string { return "rumble" }

func (r *Rumble) Run(ctx context.Context, out chat.Sink) error {
	url := strings.TrimSpace(r.APIURL)
	if !strings.HasPrefix(url, "https://rumble.com/") {
		return fmt.Errorf("paste your Live Stream API URL from rumble.com/account/livestream-api")
	}
	every := r.PollInterval
	if every < 2*time.Second {
		every = 3 * time.Second
	}
	seen := newSeenSet(2000)
	last, first := map[string]string{}, true
	for {
		body, err := httpGet(ctx, url, map[string]string{"Accept": "application/json"})
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return rumbleError(body, err)
		}
		msgs, live, who, err := rumbleParse(body)
		if err != nil {
			return err
		}
		reportViewers(out, rumbleViewers(body))
		if live {
			out.Status("live", who)
		} else {
			out.Status("waiting", rumbleWaiting(body, who))
		}
		for _, m := range msgs {
			if seen.add(m.ID) {
				out.Emit(m)
			}
		}
		// The API names only the latest follower, subscriber and gift: a new one
		// is an event. The first poll just notes who they are, so old ones don't
		// pop up when EZ Chat starts.
		for kind, read := range rumbleLatest {
			if m, ok := read(body, who); ok {
				if !first && m.ID != last[kind] {
					out.Emit(m)
				}
				last[kind] = m.ID
			}
		}
		first = false
		if !sleepCtx(ctx, every) {
			return nil
		}
	}
}

// rumbleError turns Rumble's "Forbidden" and friends into something to act on.
func rumbleError(body []byte, err error) error {
	var v struct {
		Errors []struct {
			Code string `json:"code"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &v) == nil && len(v.Errors) > 0 {
		switch v.Errors[0].Code {
		case "401", "403", "404":
			return fmt.Errorf("Rumble didn't accept your Live Stream API URL. Make a new one at rumble.com/account/livestream-api and paste it in ⚙")
		}
	}
	return err
}

// rumbleWaiting explains a link that works but shows nothing live. Rumble
// makes each API link for your user account or for one of your channels, and
// it only sees streams on that one.
func rumbleWaiting(body []byte, who string) string {
	var v struct {
		Type string `json:"type"`
	}
	json.Unmarshal(body, &v)
	msg := "Waiting for " + who + " to go live on Rumble."
	switch v.Type {
	case "user":
		msg += " This API link is for your user account (" + who + "), so it only sees streams there. If you stream on a channel, make a link for that channel at rumble.com/account/livestream-api."
	case "channel":
		msg += " This API link is for the channel " + who + ", so it only sees streams on that channel."
	}
	return msg + " Chat shows up a few seconds after Rumble marks the stream live."
}

type rumbleChatItem struct {
	Username      string   `json:"username"`
	Badges        []string `json:"badges"`
	Text          string   `json:"text"`
	CreatedOn     string   `json:"created_on"`
	AmountDollars *float64 `json:"amount_dollars"`
}

type rumbleAPI struct {
	Username    string `json:"username"`
	ChannelName string `json:"channel_name"`
	Livestreams []struct {
		ID     string `json:"id"`
		IsLive bool   `json:"is_live"`
		Chat   struct {
			RecentMessages []rumbleChatItem `json:"recent_messages"`
			RecentRants    []rumbleChatItem `json:"recent_rants"`
		} `json:"chat"`
	} `json:"livestreams"`
}

// rumbleLatest reads the newest follower, subscriber and gifted subs.
var rumbleLatest = map[string]func([]byte, string) (chat.Message, bool){
	"follow": rumbleLatestFollower,
	"sub":    rumbleLatestSub,
	"gift":   rumbleLatestGift,
}

// rumbleLatestSub reads subscribers.latest_subscriber: a new sub (or resub).
func rumbleLatestSub(body []byte, channel string) (chat.Message, bool) {
	var v struct {
		Subscribers struct {
			Latest *struct {
				Username     string `json:"username"`
				User         string `json:"user"` // older name for username
				SubscribedOn string `json:"subscribed_on"`
			} `json:"latest_subscriber"`
		} `json:"subscribers"`
	}
	if json.Unmarshal(body, &v) != nil || v.Subscribers.Latest == nil {
		return chat.Message{}, false
	}
	l := v.Subscribers.Latest
	name := l.Username
	if name == "" {
		name = l.User
	}
	if name == "" {
		return chat.Message{}, false
	}
	m := chat.Message{ID: "sub:" + name + ":" + l.SubscribedOn, Kind: "sub", Channel: channel, User: name,
		Parts: chat.TextParts("subscribed!"), Time: time.Now()}
	if t, err := time.Parse(time.RFC3339, l.SubscribedOn); err == nil {
		m.Time = t
	}
	return m, true
}

// rumbleLatestGift reads gifted_subs.latest_gifted_sub. It has no time, so the
// ID is who bought how many, for which stream (remaining_gifts goes down as
// they're handed out, so it's left out).
func rumbleLatestGift(body []byte, channel string) (chat.Message, bool) {
	var v struct {
		Gifted struct {
			Latest *struct {
				PurchasedBy string          `json:"purchased_by"`
				TotalGifts  int             `json:"total_gifts"`
				GiftType    json.RawMessage `json:"gift_type"`
				VideoID     json.RawMessage `json:"video_id"`
			} `json:"latest_gifted_sub"`
		} `json:"gifted_subs"`
	}
	if json.Unmarshal(body, &v) != nil || v.Gifted.Latest == nil || v.Gifted.Latest.PurchasedBy == "" {
		return chat.Message{}, false
	}
	l := v.Gifted.Latest
	n := max(l.TotalGifts, 1)
	text := "gifted a sub!"
	if n > 1 {
		text = fmt.Sprintf("gifted %d subs!", n)
	}
	return chat.Message{ID: fmt.Sprintf("gift:%s:%d:%s:%s", l.PurchasedBy, n, l.GiftType, l.VideoID),
		Kind: "sub", Alert: "gift", Count: n, Channel: channel, User: l.PurchasedBy,
		Parts: chat.TextParts(text), Time: time.Now()}, true
}

// rumbleLatestFollower reads followers.latest_follower, if the API sends it.
func rumbleLatestFollower(body []byte, channel string) (chat.Message, bool) {
	var v struct {
		Followers struct {
			Latest *struct {
				Username   string `json:"username"`
				FollowedOn string `json:"followed_on"`
			} `json:"latest_follower"`
		} `json:"followers"`
	}
	if json.Unmarshal(body, &v) != nil || v.Followers.Latest == nil || v.Followers.Latest.Username == "" {
		return chat.Message{}, false
	}
	l := v.Followers.Latest
	m := chat.Message{ID: "follow:" + l.Username + ":" + l.FollowedOn, Kind: "system", Alert: "follow",
		Channel: channel, User: l.Username, Parts: chat.TextParts("followed"), Time: time.Now()}
	if t, err := time.Parse(time.RFC3339, l.FollowedOn); err == nil {
		m.Time = t
	}
	return m, true
}

func rumbleParse(body []byte) (msgs []chat.Message, live bool, who string, err error) {
	var api rumbleAPI
	if err = json.Unmarshal(body, &api); err != nil {
		return nil, false, "", fmt.Errorf("unexpected Rumble API response")
	}
	who = api.ChannelName
	if who == "" {
		who = api.Username
	}
	if who == "" {
		who = "channel"
	}
	for _, ls := range api.Livestreams {
		if !ls.IsLive {
			continue
		}
		live = true
		add := func(it rumbleChatItem, kind string) {
			m := chat.Message{
				ID:      rumbleID(ls.ID, it),
				Kind:    kind,
				Channel: who,
				User:    it.Username,
				Parts:   chat.TextParts(it.Text),
			}
			if t, e := time.Parse(time.RFC3339, it.CreatedOn); e == nil {
				m.Time = t
			}
			if it.AmountDollars != nil {
				m.Amount = fmt.Sprintf("$%.2f", *it.AmountDollars)
			}
			for _, b := range it.Badges {
				switch b {
				case "admin", "moderator":
					m.Badges = append(m.Badges, "mod")
				case "verified":
					m.Badges = append(m.Badges, "verified")
				case "premium", "recurring_subscription", "locals_supporter", "locals":
					m.Badges = append(m.Badges, "sub")
				}
			}
			msgs = append(msgs, m)
		}
		// Rants first: a rant can also appear in recent_messages, and the
		// de-dup keeps whichever comes first, so it stays marked as a donation.
		for _, it := range ls.Chat.RecentRants {
			add(it, "donation")
		}
		for _, it := range ls.Chat.RecentMessages {
			add(it, "chat")
		}
	}
	return msgs, live, who, nil
}

// Rumble messages have no IDs, so derive a stable one for de-duplication.
func rumbleID(stream string, it rumbleChatItem) string {
	h := sha1.Sum([]byte(stream + "\x00" + it.Username + "\x00" + it.CreatedOn + "\x00" + it.Text))
	return "rumble-" + hex.EncodeToString(h[:8])
}

// seenSet remembers the last N IDs.
type seenSet struct {
	max   int
	order []string
	set   map[string]struct{}
}

func newSeenSet(max int) *seenSet { return &seenSet{max: max, set: map[string]struct{}{}} }

func (s *seenSet) add(id string) bool {
	if _, ok := s.set[id]; ok {
		return false
	}
	s.set[id] = struct{}{}
	s.order = append(s.order, id)
	if len(s.order) > s.max {
		delete(s.set, s.order[0])
		s.order = s.order[1:]
	}
	return true
}

// rumbleViewers is "watching now" on the live stream (-1 when not live).
func rumbleViewers(body []byte) int {
	var v struct {
		Livestreams []struct {
			IsLive      bool `json:"is_live"`
			WatchingNow *int `json:"watching_now"`
		} `json:"livestreams"`
	}
	if json.Unmarshal(body, &v) != nil {
		return -1
	}
	for _, l := range v.Livestreams {
		if l.IsLive && l.WatchingNow != nil {
			return *l.WatchingNow
		}
	}
	return -1
}
