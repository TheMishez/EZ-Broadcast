package connectors

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func TestTwitchPrivmsgWithEmotes(t *testing.T) {
	line := `@badge-info=subscriber/14;badges=moderator/1,subscriber/12;color=#0000FF;display-name=Aim\sGod;emotes=25:0-4,12-16/1902:6-10;id=abc-123;tmi-sent-ts=1700000000000 :aimgod!aimgod@aimgod.tmi.twitch.tv PRIVMSG #albright55 :Kappa Keepo Kappa gg`
	ev := parseIRC(line)
	if ev.command != "PRIVMSG" {
		t.Fatalf("command = %q", ev.command)
	}
	m, ok := twitchMessage(ev, "albright55")
	if !ok {
		t.Fatal("not ok")
	}
	if m.User != "Aim God" || m.ID != "abc-123" || m.Color != "#0000FF" {
		t.Fatalf("bad fields: %+v", m)
	}
	if strings.Join(m.Badges, ",") != "mod,sub" {
		t.Fatalf("badges = %v", m.Badges)
	}
	want := []string{"emote:Kappa", "text: ", "emote:Keepo", "text: ", "emote:Kappa", "text: gg"}
	var got []string
	for _, p := range m.Parts {
		got = append(got, p.Type+":"+p.Text)
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("parts = %v", got)
	}
	if !strings.Contains(m.Parts[2].URL, "/1902/") {
		t.Fatalf("emote url = %s", m.Parts[2].URL)
	}
}

func TestTwitchEmotesWithUnicode(t *testing.T) {
	// Positions are code points: "héllo " is 6 runes, emote at 6-10.
	ps := twitchParts("héllo Kappa", "25:6-10")
	if len(ps) != 2 || ps[1].Text != "Kappa" || ps[0].Text != "héllo " {
		t.Fatalf("parts = %+v", ps)
	}
}

func TestTwitchSubNotice(t *testing.T) {
	line := `@badges=subscriber/3;display-name=NewSub;id=x1;msg-id=resub;system-msg=NewSub\ssubscribed\sfor\s3\smonths! :tmi.twitch.tv USERNOTICE #chan :love the streams`
	m, ok := twitchMessage(parseIRC(line), "chan")
	if !ok || m.Kind != "sub" {
		t.Fatalf("m=%+v ok=%v", m, ok)
	}
	if m.Parts[0].Text != "NewSub subscribed for 3 months!" || m.Parts[len(m.Parts)-1].Text != "love the streams" {
		t.Fatalf("parts = %+v", m.Parts)
	}
}

func TestKickMessage(t *testing.T) {
	data := `{"id":"k-1","chatroom_id":668,"content":"nice [emote:37226:KEKW] shot","type":"message","created_at":"2026-11-29T20:00:00+00:00","sender":{"id":1,"username":"KickUser","slug":"kickuser","identity":{"color":"#75FD46","badges":[{"type":"moderator","text":"Moderator"},{"type":"subscriber","text":"Subscriber","count":2}]}}}`
	m, ok := kickMessage(data, "xqc")
	if !ok || m.User != "KickUser" || m.Color != "#75FD46" {
		t.Fatalf("m = %+v", m)
	}
	if strings.Join(m.Badges, ",") != "mod,sub" {
		t.Fatalf("badges = %v", m.Badges)
	}
	if len(m.Parts) != 3 || m.Parts[1].Type != "emote" || m.Parts[1].Text != "KEKW" ||
		m.Parts[1].URL != "https://files.kick.com/emotes/37226/fullsize" || m.Parts[2].Text != " shot" {
		t.Fatalf("parts = %+v", m.Parts)
	}
}

func TestYouTubeChatPage(t *testing.T) {
	page := []byte(`..."INNERTUBE_API_KEY":"AIzaKEY","INNERTUBE_CLIENT_VERSION":"2.20261120.01.00"...` +
		`"continuations":[{"invalidationContinuationData":{"invalidationId":{"objectSource":1056},"timeoutMs":10000,"continuation":"0ofMyAN1"}}]`)
	c, err := ytParseChatPage(page)
	if err != nil || c.apiKey != "AIzaKEY" || c.clientVersion != "2.20261120.01.00" || c.continuation != "0ofMyAN1" {
		t.Fatalf("c=%+v err=%v", c, err)
	}
}

func TestYouTubeResponse(t *testing.T) {
	body := []byte(`{"continuationContents":{"liveChatContinuation":{
	  "continuations":[{"invalidationContinuationData":{"continuation":"NEXT","timeoutMs":4000}}],
	  "actions":[
	    {"addChatItemAction":{"item":{"liveChatTextMessageRenderer":{
	      "id":"yt-1","timestampUsec":"1764446400000000",
	      "authorName":{"simpleText":"@viewer"},
	      "message":{"runs":[{"text":"hello "},{"emoji":{"shortcuts":[":wave:"],"image":{"thumbnails":[{"url":"https://yt3.ggpht.com/a=s24"},{"url":"https://yt3.ggpht.com/a=s48"}]}}}]},
	      "authorBadges":[{"liveChatAuthorBadgeRenderer":{"tooltip":"Moderator"}}]}}}},
	    {"addChatItemAction":{"item":{"liveChatPaidMessageRenderer":{
	      "id":"yt-2","authorName":{"simpleText":"@bigfan"},
	      "purchaseAmountText":{"simpleText":"$10.00"},
	      "message":{"runs":[{"text":"gg"}]}}}}},
	    {"markChatItemAsDeletedAction":{}}
	  ]}}}`)
	msgs, next, wait, ended := ytParseResponse(body, "@ch")
	if ended || next != "NEXT" || wait.Milliseconds() != 4000 {
		t.Fatalf("next=%q wait=%v ended=%v", next, wait, ended)
	}
	if len(msgs) != 2 {
		t.Fatalf("got %d msgs", len(msgs))
	}
	a, b := msgs[0], msgs[1]
	if a.User != "@viewer" || a.Kind != "chat" || len(a.Parts) != 2 || a.Parts[1].URL != "https://yt3.ggpht.com/a=s48" || a.Badges[0] != "mod" {
		t.Fatalf("a = %+v", a)
	}
	if b.Kind != "donation" || b.Amount != "$10.00" {
		t.Fatalf("b = %+v", b)
	}
}

func TestYouTubeEnded(t *testing.T) {
	_, _, _, ended := ytParseResponse([]byte(`{"continuationContents":{"liveChatContinuation":{}}}`), "x")
	if !ended {
		t.Fatal("expected ended")
	}
}

func TestRumbleParseAndDedupe(t *testing.T) {
	body := []byte(`{"username":"mish","channel_name":"EZGG","livestreams":[{"id":"abc","is_live":true,
	  "chat":{
	    "recent_messages":[
	      {"username":"viewer1","badges":["premium"],"text":"yo","created_on":"2026-11-29T20:00:01+00:00"},
	      {"username":"ranter","badges":[],"text":"take my money","created_on":"2026-11-29T20:00:02+00:00"}],
	    "recent_rants":[
	      {"username":"ranter","badges":[],"text":"take my money","created_on":"2026-11-29T20:00:02+00:00","amount_dollars":5,"amount_cents":500}]
	  }}]}`)
	msgs, live, who, err := rumbleParse(body)
	if err != nil || !live || who != "EZGG" {
		t.Fatalf("live=%v who=%q err=%v", live, who, err)
	}
	seen := newSeenSet(10)
	var kept []string
	for _, m := range msgs {
		if seen.add(m.ID) {
			kept = append(kept, m.Kind+":"+m.User+":"+m.Amount)
		}
	}
	if strings.Join(kept, "|") != "donation:ranter:$5.00|chat:viewer1:" {
		t.Fatalf("kept = %v", kept)
	}
	// Second poll with the same data emits nothing new.
	msgs2, _, _, _ := rumbleParse(body)
	for _, m := range msgs2 {
		if seen.add(m.ID) {
			t.Fatalf("duplicate emitted: %+v", m)
		}
	}
}

func TestRumbleNotLive(t *testing.T) {
	msgs, live, _, err := rumbleParse([]byte(`{"username":"mish","livestreams":[]}`))
	if err != nil || live || len(msgs) != 0 {
		t.Fatalf("msgs=%v live=%v err=%v", msgs, live, err)
	}
}

func TestWebSocketFrames(t *testing.T) {
	for _, size := range []int{5, 200, 70000} {
		payload := bytes.Repeat([]byte("x"), size)
		var buf bytes.Buffer
		if err := writeFrame(&buf, 0x1, payload, true); err != nil {
			t.Fatal(err)
		}
		fin, op, got, err := readFrame(bufio.NewReader(&buf))
		if err != nil || !fin || op != 0x1 || !bytes.Equal(got, payload) {
			t.Fatalf("size %d: fin=%v op=%d len=%d err=%v", size, fin, op, len(got), err)
		}
	}
}

func TestRazoChatMessage(t *testing.T) {
	data := []byte(`{"event":"chat.message","payload":{"id":"m1","body":"hello razo","createdAt":"2026-12-06T10:00:00.000Z","author":{"id":"u1","username":"kikithelion","displayName":"KikiTheLion","nameColor":"#53FC18"},"badges":{"owner":false,"moderator":true,"subscriber":true,"vip":false,"founder":false}}}`)
	m, ok, known := razoMessage(data, "lesspainlv")
	if !ok || !known {
		t.Fatalf("ok=%v known=%v", ok, known)
	}
	if m.User != "KikiTheLion" || m.Color != "#53FC18" || m.ID != "m1" || m.Channel != "lesspainlv" || m.Kind != "chat" {
		t.Fatalf("bad fields: %+v", m)
	}
	if strings.Join(m.Badges, ",") != "mod,sub" || m.Parts[0].Text != "hello razo" || m.Time.Year() != 2026 {
		t.Fatalf("bad badges/parts/time: %+v", m)
	}
}

func TestRazoBotAndOtherEvents(t *testing.T) {
	bot := []byte(`{"event":"chat.message","payload":{"id":"b1","body":"beesbhive checked in! Streak: 1 day +10 Points","system":"razo-bot","createdAt":1765015200000,"badges":{"bot":true}}}`)
	m, ok, _ := razoMessage(bot, "x")
	if !ok || m.Kind != "system" || m.User != "RAZO" || m.Time.Year() != 2025 {
		t.Fatalf("bot: ok=%v %+v", ok, m)
	}
	if _, ok, known := razoMessage([]byte(`{"event":"chat.deleted","payload":{"messageId":"m1"}}`), "x"); ok || !known {
		t.Fatalf("deleted: ok=%v known=%v", ok, known)
	}
	if _, ok, known := razoMessage([]byte(`{"something":"else"}`), "x"); ok || known {
		t.Fatalf("unknown: ok=%v known=%v", ok, known)
	}
}

func TestRazoChannelName(t *testing.T) {
	for in, want := range map[string]string{
		"lesspainlv": "lesspainlv", "https://razo.tv/watch/LessPainLV": "lesspainlv", "@lesspainlv": "lesspainlv", " razo.tv/lesspainlv/ ": "lesspainlv",
	} {
		if got := razoChannelName(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestKickSubEvents(t *testing.T) {
	m, ok := kickSubEvent(`App\Events\SubscriptionEvent`, `{"chatroom_id":1,"username":"ana","months":3}`, "ez")
	if !ok || m.Kind != "sub" || m.User != "ana" || m.Parts[0].Text != "subscribed for 3 months!" {
		t.Fatalf("sub: %+v %v", m, ok)
	}
	m, ok = kickSubEvent(`App\Events\GiftedSubscriptionsEvent`, `{"chatroom_id":1,"gifted_usernames":["a","b","c"],"gifter_username":"bo"}`, "ez")
	if !ok || m.User != "bo" || m.Parts[0].Text != "gifted 3 subs!" {
		t.Fatalf("gift: %+v %v", m, ok)
	}
	m, ok = kickSubEvent(`App\Events\GiftedSubscriptionsEvent`, `{"gifted_usernames":["a"],"gifter_username":"bo"}`, "ez")
	if !ok || m.Parts[0].Text != "gifted a sub to a!" {
		t.Fatalf("single gift: %+v", m)
	}
	if _, ok := kickSubEvent(`App\Events\SubscriptionEvent`, `{}`, "ez"); ok {
		t.Fatal("empty sub event should be ignored")
	}
}

func TestTwitchGiftAlerts(t *testing.T) {
	mystery := parseIRC(`@msg-id=submysterygift;system-msg=bo\sis\sgifting\s5\ssubs!;display-name=bo :tmi.twitch.tv USERNOTICE #ez`)
	m, ok := twitchMessage(mystery, "ez")
	if !ok || m.Alert != "gift" {
		t.Fatalf("mystery gift: %+v", m)
	}
	one := parseIRC(`@msg-id=subgift;msg-param-community-gift-id=123;system-msg=bo\sgifted\sa\ssub\sto\sa!;display-name=bo :tmi.twitch.tv USERNOTICE #ez`)
	if m, _ := twitchMessage(one, "ez"); m.Alert != "none" {
		t.Fatalf("each recipient of a mystery gift shouldn't alert again: %q", m.Alert)
	}
	single := parseIRC(`@msg-id=subgift;system-msg=bo\sgifted\sa\ssub\sto\sa!;display-name=bo :tmi.twitch.tv USERNOTICE #ez`)
	if m, _ := twitchMessage(single, "ez"); m.Alert != "gift" {
		t.Fatalf("single gift: %q", m.Alert)
	}
}

func TestRaidAlerts(t *testing.T) {
	raid := parseIRC(`@msg-id=raid;msg-param-viewerCount=42;system-msg=42\sraiders\sfrom\sbo\shave\sjoined!;display-name=bo :tmi.twitch.tv USERNOTICE #ez`)
	m, ok := twitchMessage(raid, "ez")
	if !ok || m.Alert != "raid" || m.Amount != "42 viewers" || m.User != "bo" {
		t.Fatalf("twitch raid: %+v", m)
	}
	m, ok = kickHostEvent(`{"chatroom_id":1,"optional_message":"gg","number_viewers":17,"host_username":"cy"}`, "ez")
	if !ok || m.Alert != "raid" || m.User != "cy" || m.Amount != "17 viewers" || m.Parts[0].Text != "is raiding the channel! gg" {
		t.Fatalf("kick host: %+v", m)
	}
	if _, ok := kickHostEvent(`{}`, "ez"); ok {
		t.Fatal("empty host event should be ignored")
	}
}

func TestRumbleLatestFollower(t *testing.T) {
	m, ok := rumbleLatestFollower([]byte(`{"followers":{"num_followers":10,"latest_follower":{"username":"newfan","followed_on":"2026-12-07T15:00:00+00:00"}}}`), "ezggco")
	if !ok || m.User != "newfan" || m.Alert != "follow" || m.ID != "follow:newfan:2026-12-07T15:00:00+00:00" {
		t.Fatalf("got %+v %v", m, ok)
	}
	for _, body := range []string{`{}`, `{"followers":{"num_followers":3}}`, `{"followers":{"latest_follower":{"username":""}}}`, `nope`} {
		if _, ok := rumbleLatestFollower([]byte(body), "x"); ok {
			t.Fatalf("no follower expected for %s", body)
		}
	}
}
