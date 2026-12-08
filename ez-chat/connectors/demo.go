package connectors

// Demo connector: fake chat from every platform, for trying the dock/overlay
// without going live. Run: ez-chat.exe --demo

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

type Demo struct{ Name string }

func (d *Demo) Platform() string { return d.Name }

var demoLines = []struct {
	user, color string
	badges      []string
	parts       []chat.Part
	kind, amt   string
	alert       string
	first       string
}{
	{"Albright55", "#1E90FF", []string{"broadcaster"}, chat.TextParts("we are so back"), "chat", "", "", ""},
	{"aimgod_99", "#FF4500", []string{"sub"}, []chat.Part{{Type: "text", Text: "that flick was insane "}, {Type: "emote", Text: "Kappa", URL: "https://static-cdn.jtvnw.net/emoticons/v2/25/default/dark/2.0"}}, "chat", "", "", ""},
	{"modsquad", "#00FF7F", []string{"mod"}, chat.TextParts("reminder: be nice in chat"), "chat", "", "", ""},
	{"lurker42", "", nil, chat.TextParts("first time catching a stream, hi!"), "chat", "", "", "ever"},
	{"Nightbot", "#7C7C7C", []string{"mod"}, chat.TextParts("Join the Discord: discord.gg/example"), "chat", "", "", ""},
	{"clipper", "", nil, chat.TextParts("!discord"), "chat", "", "", ""},
	{"hypeguy", "#3CB371", nil, chat.TextParts("@Albright55 that was clean"), "chat", "", "", ""},
	{"rantking", "", nil, chat.TextParts("keep the CS2 grind going"), "donation", "$5.00", "", ""},
	{"newsub", "#DAA520", []string{"sub"}, chat.TextParts("subscribed for 3 months!"), "sub", "", "", ""},
	{"ezgg_fan", "#8A2BE2", []string{"vip"}, chat.TextParts("EZ pads on sale yet?"), "chat", "", "", ""},
	{"newfan", "#FF69B4", nil, chat.TextParts("followed"), "system", "", "follow", ""},
	{"raidleader", "#00BFFF", nil, chat.TextParts("is raiding the channel!"), "system", "25 viewers", "raid", ""},
}

func (d *Demo) Run(ctx context.Context, out chat.Sink) error {
	out.Status("live", "demo")
	r := rand.New(rand.NewSource(time.Now().UnixNano() + int64(len(d.Name))))
	n := 0
	viewers := 20 + r.Intn(400)
	reportViewers(out, viewers)
	for {
		if !sleepCtx(ctx, time.Duration(1200+r.Intn(2500))*time.Millisecond) {
			return nil
		}
		if r.Intn(4) == 0 {
			viewers = max(1, viewers+r.Intn(21)-8)
			reportViewers(out, viewers)
		}
		l := demoLines[r.Intn(len(demoLines))]
		n++
		out.Emit(chat.Message{
			ID: fmt.Sprintf("demo-%s-%d", d.Name, n), Kind: l.kind, Channel: "demo",
			User: l.user, Color: l.color, Badges: l.badges, Parts: l.parts, Amount: l.amt, Alert: l.alert, First: l.first,
		})
	}
}
