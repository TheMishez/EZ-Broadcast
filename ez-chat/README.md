# EZ Chat

Twitch, Kick, YouTube, Rumble, Razo and TikTok chat in one place, for EZGG Live.

## Setting up EZ Chat

1. **Install EZGG Live** with **EZ Chat** ticked (it is by default).
2. **Open EZGG Live from its shortcut** (Start menu or desktop). The shortcut starts EZ Chat and then OBS. If you open `obs64.exe` directly, the chat panel stays blank.
3. **Show the panel:** in OBS, open the **Docks** menu and tick **EZ Chat**. Drag it wherever you like.
   - Not listed? Go to **Docks → Custom Browser Docks**, add one named `EZ Chat` with URL `http://127.0.0.1:17770/`, and click Apply.
4. **Add your channels:** click **⚙** in the panel and fill in the platforms you stream to (leave the rest blank):
   - **Twitch:** your channel name. Optional: **Log in with Twitch** under it adds follow alerts. EZ Chat shows a code, your browser opens twitch.tv/activate, and you approve it there (no password goes through EZ Chat). Log in as the channel's owner or one of its mods. The login is kept in `ez-chat\twitch-login.json` and **Log out** removes it.
   - **Kick:** your channel name (from your Kick URL)
   - **YouTube:** your `@handle`. Streaming a normal and a vertical (Shorts) stream at the same time? Both chats come in by themselves; messages from the second stream are tagged **stream 2**, and the viewer count adds both. If a stream's chat is ever missing, paste its link in **Other YouTube streams**.
   - **Rumble:** your private API link from [rumble.com/account/livestream-api](https://rumble.com/account/livestream-api). Create a key there and copy the whole URL.
   - **Razo:** your channel name (from your Razo URL, `razo.tv/watch/yourname`)
   - **TikTok:** your `@username`, plus a free API key from [eulerstream.com](https://www.eulerstream.com) (sign up, then copy the key from your dashboard). TikTok has no official chat API; Euler Stream opens TikTok's chat connection for EZ Chat, so your username goes through their service.
5. **Click Save.** A status chip appears per platform: **yellow** = connected, **pulsing** = connecting or waiting for you to go live, **red** = problem (hover it for details).
6. **Optional, chat on stream:** in ⚙, copy the overlay URL, then in OBS add a **Browser** source with that URL (e.g. 400 × 600). Messages fade after 30 seconds; under the URL, tick **Keep messages on screen** so chat stays and scrolls instead, or set your own number of seconds (this overrides `?fade=` in the URL). Follows, subs, gifts, donations and raids show as a highlighted box in chat; pick its color under **Event box color** (it applies to the dock and the overlay; **Reset** goes back to EZ yellow). Below that, set the overlay's **Text size** (overrides `?size=`), its **Message background** (dark box, faint box, or none for text only), and whether it shows platform icons and badges.
   - **Bots & commands:** bot messages (Nightbot, StreamElements, Streamlabs, Moobot, Fossabot, Wizebot, BotRix, Sery_Bot) show like any other chat by default. Tick **Hide bot messages** to hide them on stream, untick single bots, add your own bot names, also hide `!commands`, and choose to hide them on stream only or in the dock too. Follows, subs and other events always show.
   - **Highlights** (dock only): first-time chatters get a **first chat** tag (Twitch tells EZ Chat who they are), messages that mention your channel names are highlighted, and you can add your own words. Optionally tag everyone's first message since EZ Chat started with **new** (all platforms).
7. **Optional, alerts on stream:** in ⚙, copy the alerts URL and add it as another **Browser** source (e.g. 800 × 450, tick *Control audio via OBS*). One box pops up for follows (TikTok, Rumble, and Twitch when you log in; Kick doesn't share follows with apps like EZ Chat), subs and gifted subs (Twitch, Kick and Rumble), bits, Super Chats and memberships, Rumble rants, TikTok gifts, and raids (Twitch raids, Kick hosts) from every platform, with a short chime. **Test alert** in ⚙ shows one. Change the alert's colors (border and glow, background and its opacity, name, amount, message text), the text size, the platform logo's size (or hide it) and a max width in ⚙ → Alerts, with a live preview; Save updates the box in OBS straight away. Long names and big donation messages wrap onto more lines inside the max width. You can also upload a background picture (PNG, JPG, GIF or WebP, up to 10 MB, kept in `ez-chat\images`) set to Fill, Fit or Stretch; it sits under the background color, so lower the opacity to show more of it. Under **Image or GIF**, upload an image, GIF or WebM/MP4 video (played muted, up to 25 MB) for every alert and/or one per event type, choose where the text goes (below, beside, above or on top of the image), set the image size, and untick *Show the box* for just the image and text like a classic alert. With the EZ overlay pack installed, **Use the EZ overlay pack** puts the pack's animated EZ alerts back for follows, subs, gifts, donations and raids (a fresh install starts with them). **Subtle animation** (on by default) makes the box's glow breathe, sends one shine across it and pops the amount; untick it for a still alert. Under **Sounds**, each event type (new subs and memberships; gifted subs and TikTok gifts; bits, Super Chats and rants; raids; follows) can play the EZ chime, one of EZ Chat's built-in sounds (Level up, Coin, Fanfare, Whoosh + hit, Pop, Sparkle), your own MP3/WAV/OGG (up to 5 MB, kept in `ez-chat\sounds`), or nothing, and has its own **Test** button. URL options: `?duration=10` (seconds on screen), `?sound=0` (no chime), `?volume=0.3`, `?platforms=twitch,tiktok`.

8. **More on stream** (the ready-made EZGG Live scenes already have these; the URLs are in ⚙):
   - **Show a chat message:** add `http://127.0.0.1:17770/highlight` (e.g. 900 × 280), then click any message in the panel. Click it again to hide it. `?hide=20` hides it after 20 seconds.
   - **Goal bars:** `/goal?type=subs` and `/goal?type=donations` (e.g. 560 × 110). Set the title and target in ⚙ → Goals, plus **Set** / **Reset** for the progress. New subs, memberships and each gifted sub count toward the sub goal; donations, bits (100 bits = $1), Super Chats and rants toward the donation goal (amounts aren't converted between currencies). Progress is kept in `goals.json`.
   - **Screens:** `/screen?type=starting`, `brb` and `ending` (1920 × 1080, tick *Refresh browser when scene becomes active* so the countdown restarts), and `/screen?type=bg` for just the animated background. Text, countdown minutes (0 = none), the top line (EZGGco.com by default) and your socials at the bottom (your channels from the chats you set up, plus one more such as a Discord invite; can be turned off. Rumble chat uses a private API link, so fill in **Rumble channel name** under Chat sources to show your Rumble channel) are in ⚙ → Screens. Each screen and the Just Chatting background has its own **Background**: Arena (a grid floor rushing toward you), Speed (slanted light streaks), Aurora (flowing light), Hex tech, Equalizer or Plain, in your alert accent color; `&style=hex` on a source's URL overrides it for that source. With **React to follows, subs, donations and raids** on (the default), the screens flash and burst with sparks for each alert, and for **Test alert**.
   - **Webcam frame:** `/frame`, the same size as your webcam, on top of it.
9. **Viewers and events:** the bar under the header shows people watching on every platform added up (Twitch, Kick, YouTube, Rumble and TikTok report it). The **Events** tab lists follows, subs, gifts, donations and raids from every platform, with **Replay** to show an alert again.
10. **EZ Events dock (`/tracker`):** the same events in their own OBS dock, so you never miss who subbed. The installer adds it (or add it under *Docks → Custom Browser Docks* with `http://127.0.0.1:17770/tracker`). New events stay highlighted until you tick them off (or **Mark all seen**), the list is saved in `ez-chat\events.json` so it's still there after you close OBS (the last 1,000), and you can filter it (Subs, Follows, Donations, Raids, Only new), **Copy names** for shout-outs, or **Clear** it.

**Stream setup:** **?** → **Run setup** opens the setup page (`/setup`) in your browser: where you stream, stream keys, encoder, bitrate and resolution. It also opens by itself the first time EZGG Live starts. **Updates:** when a new EZGG Live is out, a bar at the top of the panel opens the download.

The **?** button in the panel shows this guide inside OBS too.

### Troubleshooting

| Problem | Fix |
|---|---|
| Panel is blank / "can't connect" | Close EZGG Live and reopen it from its shortcut. |
| Panel is white or garbled (but works in a web browser) | Windows *Settings → System → Display → Graphics* → EZGG Live → turn **Optimizations for windowed games** off, then restart EZGG Live. The installer does this for you unless you'd already set a graphics preference for EZGG Live. |
| YouTube says "waiting" | Normal. It connects once your stream is live. |
| Kick won't connect | ⚙ → Advanced → enter your Kick chatroom ID. |
| Rumble is a few seconds behind | Normal. Rumble's API is checked every 3 seconds. |
| TikTok says "waiting" | Normal. It checks once a minute and connects once you're LIVE (Euler Stream is only used then, to save your free quota). |
| TikTok shows red | Hover the chip. Common causes: the Euler Stream key is missing or wrong, or the free plan's connection limit was hit (it retries by itself). TikTok can also change its systems and break every TikTok chat tool for a while; the error is in `ez-chat.log`. |
| Razo shows red | Razo has no official chat API yet. EZ Chat reads the same live feed razo.tv's own player uses, so a change on Razo's side can break it until EZ Chat is updated. The error is in `ez-chat.log`. |

## How it works

- **Dock:** shows up inside OBS as the "EZ Chat" panel. Click ⚙ to add your channels.
- **Overlay:** add an OBS **Browser** source with `http://127.0.0.1:17770/overlay?fade=30`
  - `fade=N` hides messages after N seconds (`0` = never)
  - `platforms=twitch,kick` shows only those platforms
  - `size=24` sets the font size in px
- **Alerts:** add an OBS **Browser** source with `http://127.0.0.1:17770/alerts`. Shows one pop-up at a time for subs, gifts, bits, Super Chats, rants and raids (only new ones: reloading the source doesn't replay old alerts).
  - `duration=N` seconds each alert stays up (default 7)
  - `sound=0` no chime, `volume=0.3` quieter chime
  - `platforms=twitch,kick` only those platforms

`ez-chat.exe` is a small local server (it only listens on `127.0.0.1`). The EZGG Live shortcut runs `ez-chat.exe --launch-obs`, which starts OBS and quits when OBS closes. If you start `obs64.exe` directly, the dock will be blank until EZ Chat is running.

Settings are stored in `ez-chat.json` next to the exe. The Rumble API URL contains a private key and never leaves this PC.

## Platforms

| Platform | How it connects | What you enter |
|---|---|---|
| Twitch | Anonymous read-only IRC; follows over EventSub once you **Log in with Twitch** | Channel name (login optional) |
| Kick | Kick's public Pusher WebSocket | Channel name (or chatroom ID under Advanced if lookup fails) |
| YouTube | The live-chat feed YouTube's own popout chat uses. No API key or quota. Waits until you're live, then follows every stream live on the channel at once (e.g. normal + vertical), found from the channel's Live tab. | `@handle`, channel ID, or video/Shorts URL; more streams in **Other YouTube streams** |
| Rumble | Official Live Stream API (polled every 3s) | Your API URL from rumble.com/account/livestream-api |

Follows: TikTok's live connection includes them, Rumble's API names your latest follower, and Twitch needs the login. Kick and YouTube don't share follows without a login, and Kick's official API only sends them to a web server, so they aren't supported yet.

Kick and YouTube don't offer an official read-only chat feed that works without app registration, so those two connectors use the same public endpoints as the platforms' own web chat. If either platform changes its site, that connector may need an update. The other platforms keep working regardless.

## Adding a platform (e.g. Razo)

Each platform is one file in `connectors/` that implements:

```go
type Connector interface {
    Platform() string                        // "razo"
    Run(ctx context.Context, out chat.Sink) error
}
```

`Run` connects, calls `out.Status("live", ...)` once connected, calls `out.Emit(chat.Message{...})` for every message, and returns an error when the connection drops. The supervisor reconnects with backoff. Then:
1. Add a config field and a line in `Config.connectors()` in `main.go`.
2. Add an input in `web/index.html` and a letter and color in `web/chat.js` / `chat.css`.

## Development

```sh
go test ./...
go run . --demo        # fake chat from all four platforms → http://127.0.0.1:17770
```

### Lite edition

`-tags lite` builds **EZ Chat Lite**: only chat and events, for streamers who have their own alerts. That's the chat dock, the chat overlay (with its look, bot and highlight settings), showing one message on stream, EZ Events and the event box colors. No alerts, goal bars or screens.

Lite is allow-only: `liteAllowed` in `edition.go` lists what it serves, and in the dock only settings and help cards marked `data-lite` show. Anything added to EZ Chat later stays out of Lite unless it's added there on purpose (chat and events only, never alerts).

```sh
go test -tags lite ./...
go run -tags lite . --demo
```

### Standalone OBS plugin build

The [EZGG Multi-Stream Chat plugin](https://github.com/TheMishez/EZGG-Multi-Stream-Chat-Plugin) bundles this same program, built with `-ldflags "-X main.product=plugin"` (add `-tags lite` for its Lite version). That build keeps settings in `%APPDATA%\EZGG Multi-Stream Chat`, gets updates from the plugin's releases, and leaves out the EZGG Live setup wizard.
