<p align="center"><img src="docs/ezgg-live-logo.png" alt="EZGG Live" width="420"></p>

<p align="center"><b><a href="https://themishez.github.io/EZ-Broadcast/">Download EZGG Live</a></b> · <a href="https://github.com/TheMishez/EZ-Broadcast/releases/latest">Latest release</a> · Windows 10/11, 64-bit</p>

# EZGG Live

Ready-to-stream setup from EZGGco: official OBS Studio plus a small, hand-picked set of plugins and a sensible default profile, in one installer. No bloat: users tick only the plugins they want.

**What makes it different:** a setup page on first launch (stream keys, multistreaming, encoder and quality picked for your PC), ready-made scenes that are already filled in, and EZ Chat: every platform's chat, viewers, alerts, goals and events in one dock.

## Screenshots

| Setup on first launch | Ready-made scenes |
|---|---|
| <img src="docs/screenshots/setup-wizard.jpg" alt="The EZGG Live setup page: platforms, stream keys, encoder, bitrate and an upload test" width="320"> | <img src="docs/screenshots/scene-gameplay.jpg" alt="The ready-made Gameplay scene with a framed webcam, sub goal, chat and an EZ sub alert" width="480"><br><img src="docs/screenshots/starting-soon.jpg" alt="The EZ Starting Soon screen: EZGGco.com at the top, a countdown, and the streamer's socials at the bottom" width="480"> |

| EZ Chat: every chat in one dock | Alerts on stream |
|---|---|
| <img src="docs/screenshots/ez-chat.jpg" alt="The EZ Chat dock with Twitch, YouTube, Kick, Rumble, Razo and TikTok chat, each with its platform's logo" width="380"> | <img src="docs/screenshots/alert-on-stream.jpg" alt="An EZ Chat alert on stream" width="480"> |

| Alert settings | EZ overlay pack |
|---|---|
| <img src="docs/screenshots/alert-settings.jpg" alt="EZ Chat's alert settings with colors, sizes, image or GIF, text position and a live preview" width="300"> | <img src="docs/screenshots/overlay-pack.jpg" alt="The EZ Stinger and EZ Shatter transitions, and the animated EZ alerts" width="560"> |

| EZ Stinger | EZ Shatter |
|---|---|
| <img src="docs/screenshots/ez-stinger.gif" alt="The EZ Stinger: yellow, grey and black panels wipe across with the EZGG logo" width="420"> | <img src="docs/screenshots/ez-shatter.gif" alt="The EZ Shatter: an EZGG panel rises, cracks and shatters like glass into the next scene" width="420"> |

> EZGG Live is based on OBS Studio and is not affiliated with the OBS Project. We don't use the OBS name or logo in our branding.

## What you get

| Plugin | Default | Why |
|---|---|---|
| Multiple RTMP Outputs | ✅ | Stream to every platform at once. Each destination can start with OBS's own Start Streaming button |
| Aitum Vertical | ✅ | 9:16 canvas for TikTok / Shorts / Instagram, with its own multi-destination streaming |
| Move Transition | ✅ | Clean animated transitions |
| Advanced Scene Switcher | ✅ | Automatic scene changes |
| Source Record | optional | Record gameplay separately from the full stream |
| Audio Monitor | optional | Per-source audio monitoring |
| Background Removal | optional | Webcam background removal without a green screen |
| Stroke Glow Shadow | ✅ | Outlines, glows and drop shadows on webcams, images and text |
| Composite Blur | ✅ | Good-looking blurs, like a blurred gameplay background behind your camera |
| Advanced Masks | ✅ | Rounded-corner or circle webcams and shaped crops, no mask images |
| Shaderfilter | optional | Big library of shader effects (CRT, glitch, color looks) |
| Replay Source | optional | Instant replays of the last few seconds, shown in a scene |
| Downstream Keyer | ✅ | Keeps a webcam, logo or overlay on top of every scene, so you set it up once |
| Waveform | optional | Audio visualizer for just chatting and music scenes |
| Input Overlay | optional | Shows your keyboard and mouse presses on stream (FPS games). Presets (the key/mouse images) are on its [releases page](https://github.com/univrsal/input-overlay/releases) |

Plus **EZ Chat** (ticked by default): Twitch, Kick, YouTube, Rumble, Razo and TikTok chat merged into one dock inside OBS, a transparent on-stream overlay (messages fade after the time you pick, or stay and scroll like a normal chat), and one alert box for every platform (follows, subs, bits, Super Chats, rants, TikTok gifts, raids; log in with Twitch for Twitch follows) with your own image or GIF per event, text layout, colors, sizes and sounds (the EZ chime, six built-in sounds, or your own). Also:
- **Viewers and events:** people watching on every platform added up at the top of the dock, an Events tab with every follow, sub, gift, donation and raid (Replay shows an alert again), and an **EZ Events** dock that keeps the list after OBS closes, with new ones highlighted until you tick them off, so you never miss who subbed.
- **Show a message on stream:** click a chat message in the dock and the `/highlight` Browser source shows it in your alert style.
- **Chat your way:** pick the overlay's text size, background (dark box, faint box or text only), platform icons and badges; hide bots (Nightbot, StreamElements, BotRix and others, or your own list) and `!commands` on stream, or in the dock too (off until you turn it on); and spot first-time chatters and messages that mention you, highlighted in the dock.
- **Two YouTube streams:** horizontal and vertical YouTube streams at the same time both show in chat (the second tagged *stream 2*), with their viewers added up.
- **Goal bars:** `/goal?type=subs` and `/goal?type=donations` count every platform at once (title, target and progress in settings).
- **EZ screens:** `/screen?type=starting|brb|ending` full-screen pages with a countdown, EZGGco.com at the top and your socials at the bottom, `/screen?type=bg` an animated EZ background, and `/frame` a webcam border. Each screen has its own animated background (Arena, Speed, Aurora, Hex tech, Equalizer or Plain), and they burst with sparks when someone follows, subs, donates or raids.
- **Setup page** (`/setup`) and **update alerts** (below).

See [Setting up EZ Chat](ez-chat/README.md#setting-up-ez-chat).

Plus the **EZ overlay pack** (ticked by default), in EZGGco black, grey and yellow:
- **EZ Stinger:** a 1080p60 transparent wipe with the EZGG logo and a whoosh.
- **EZ Shatter:** a black EZGG panel rises up, cracks from the middle and shatters like glass into the next scene, with a glass-break sound.
- The installer adds both to the EZGG Live scene collection as *EZ Stinger* and *EZ Shatter* transitions, and makes EZ Stinger the current one (if you were still on the default Fade).
- **Animated alerts:** one for follows, subs, gifted subs, donations and raids. On a fresh install EZ Chat's alerts start with them; **Use the EZ overlay pack** in EZ Chat's settings brings them back any time.

The files go in the `overlays` folder of the install. They're made by `branding/tools/overlays/make_overlays.js` (see [Overlay pack](#overlay-pack)).

Built-in OBS features cover the rest (WebSocket, replay buffer, noise suppression), so we don't ship extra plugins for those.

**Setup on first launch:** the first time EZGG Live opens, a setup page opens in your browser before OBS. Tick where you stream (Twitch, YouTube, Kick, TikTok, Rumble or any RTMP server), paste each stream key and pick the main one. EZGG Live writes OBS's stream settings, adds the others as *Multiple output* targets that start with Start Streaming, picks the encoder from your graphics card (NVENC, AMD, Quick Sync or x264) and the bitrate and resolution from an upload test. Run it again any time from EZ Chat's **?** help; changes made while OBS is open are written once it closes. Stream keys only go into OBS's own profile files.

**Multistreaming by hand:** open the *Multiple output* dock, add one target per platform (Twitch, YouTube, Kick, Rumble, Razo, or any RTMP/RTMPS server URL plus stream key), and tick "Sync start" on each. Then OBS's normal Start Streaming button takes you live everywhere. Each destination is a separate upload, so budget roughly bitrate × number of platforms of upload bandwidth.

**Vertical at the same time:** in Aitum Vertical's settings, add a streaming output per vertical platform and turn on auto-start with the main canvas. Start Streaming then takes both orientations live everywhere. (We don't bundle Aitum Multistream: it takes over Aitum Vertical's outputs and isn't needed alongside Multiple RTMP Outputs.)

**Default setup:** 1080p60 canvas, MKV recording with auto-remux to MP4, a 30-second replay buffer, and ready-made scenes:
- **Starting Soon / BRB / Ending:** EZ screens with a countdown (it restarts each time you switch to the scene). Text and countdowns are in EZ Chat's settings (Screens).
- **Gameplay:** game capture, webcam with an EZ frame, sub goal, chat overlay, chat highlight and alerts.
- **Just Chatting:** an animated EZ background, a big framed webcam, both goal bars, chat, highlight and alerts.
- Desktop audio and your mic are already in the mixer. Double-click **Webcam** once to pick your camera.
- **Webcam goes black after you close its Properties?** Some cameras (the Elgato Facecam, for one) don't restart cleanly on *Device Default*. In the Webcam's Properties set **Resolution/FPS Type** to *Custom*, **Resolution** to your camera's size (e.g. 1920x1080), **FPS** to 60 or 30, **Video Format** to *NV12* (or *Any*) and **Buffering** to *Disable*, then click OK. Also check that no other app (Discord, Camera Hub, a browser tab) is using the camera.

Existing installs keep their own scenes and get the ready-made ones as a second scene collection, *EZGG Live Ready* (Scene Collection menu). The collection is generated by `branding/tools/scenes/make_scenes.py`.

**Update alerts:** EZ Chat checks GitHub releases every few hours and shows a bar in the dock when a new EZGG Live is out; clicking it opens the installer download.

**Updating:** run the new installer, even with EZGG Live open. It asks once, closes OBS normally (so it saves its settings) and EZ Chat, then updates. Your settings, scenes, EZ Chat setup and Twitch login are kept.

**EZGG Live look:** the running app carries the EZ icon (title bar, taskbar, Alt+Tab, tray, Task Manager, the .exe itself) and the window title reads *EZGG Live - Profile: … - Scenes: …*. The tray icon gets a red dot while you're live or recording and a pause badge while a recording is paused. See [Branding](#branding).

**EZ theme:** OBS itself is recolored in EZGGco black, grey and yellow, matching EZ Reticle and EZ Chat (`config/obs-studio/themes/EZ.ovt`). It's a variant of OBS's built-in Yami theme, so it only changes colors and survives OBS updates. Users can switch back under *Settings → Appearance*.

**Portable install:** EZGG Live keeps its settings in its own folder, so it never touches an existing OBS install on the same PC.

## How it works

```
plugins.json          what we bundle (repo + asset pattern + default on/off)
plugins.lock.json     exact versions + SHA256 actually shipped (generated, committed)
scripts/fetch.ps1     downloads OBS + plugins, stages them, generates installer components
scripts/brand.ps1     builds the brand plugin, puts the EZ icon + name on obs64.exe and ez-chat.exe
installer/*.iss       Inno Setup installer (component picker = plugin picker)
config/obs-studio/    default EZ profile, scene collection, UI settings
branding/             logo + icons (and the script that generates them)
overlays/             EZ overlay pack: stinger + animated alerts (generated, committed)
ezgg-live-brand/      brand plugin (C++/Qt): EZ icon on every window + tray, EZGG Live title
ez-chat/              EZ Chat helper app (Go, no dependencies)
```

## Overlay pack

The stingers and alert animations are HTML pages (`branding/tools/overlays/stinger.html`, `shatter.html`, `alert.html`) drawn frame by frame in headless Chromium and encoded to WebM (VP9 with alpha) by ffmpeg. To change them, edit the pages and run:

```
node branding/tools/overlays/make_overlays.js
```

It needs Node with Playwright (Chromium), ffmpeg with libvpx-vp9 and libopus, and the Inter font. It rewrites the files in `overlays/`; commit them.

## Building

Windows + PowerShell 7 + Visual Studio 2022 or newer (C++ workload) + CMake + Go + [Inno Setup 6](https://jrsoftware.org/isinfo.php). Run from a *Developer PowerShell for VS* (x64):

```powershell
./scripts/fetch.ps1 -Update        # first time / to bump versions: writes plugins.lock.json
./scripts/fetch.ps1                # normal build: uses the lock, verifies hashes
./scripts/brand.ps1 -AppVersion 0.1.0
cd ez-chat; $env:GOOS='windows'; go build -ldflags "-H windowsgui -s -w" -o ../build/ez-chat/ez-chat.exe .; cd ..
iscc /DAppVersion=0.1.0 installer\ezgg-live.iss
# -> dist\EZGG-Live-Setup-0.1.0.exe
```

CI (`.github/workflows/build.yml`) builds the installer on every push. Push a tag like `v0.1.0` to publish a GitHub Release.

To bump OBS or plugins, run the **Update plugin lock** workflow manually. It opens a PR with the new `plugins.lock.json`. Install the build artifact and test it before merging. This needs *Settings → Actions → General → "Allow GitHub Actions to create and approve pull requests"* turned on.

## Adding or removing a plugin

1. Add an entry to `plugins.json`. It must have a Windows `.zip` release; plugins that ship only as an `.exe` installer don't work. `fetch.ps1` converts every zip layout (OBS 33, ProgramData-style `bin/64bit`, legacy `obs-plugins/64bit`) into OBS 33's portable `plugins\<name>\` layout, so plugins keep loading after OBS 34 drops the legacy folder.
2. Run `./scripts/fetch.ps1 -Update`, then test and commit the lock.
3. Add it to `NOTICE.md`. **Only bundle open-source plugins whose license allows redistribution.** Closed plugins like StreamElements' or Streamlabs' can't go in.

## Roadmap

- [x] **EZ Chat:** Twitch + Kick + YouTube + Rumble + Razo + TikTok in one dock + overlay
- [x] EZ Chat: Log in with Twitch for follow alerts (TikTok and Rumble follows need no login)
- [ ] EZ Chat: Kick and YouTube follows (need an EZGG relay server / Google app review)
- [ ] EZ Chat: send messages / mod actions (currently read-only)
- [x] EZ Chat: combined viewer count, Events tab, goal bars, show a chat message on stream
- [x] EZ Chat: hide bots and !commands, first-chat and mention highlights, overlay look options, two YouTube streams at once
- [x] Setup page on first launch (stream keys, multistreaming, encoder and quality)
- [x] Ready-made scenes (Starting Soon, Gameplay, Just Chatting, BRB, Ending) with EZ screens and a webcam frame
- [x] EZ overlay pack (alerts and stinger matching EZGG branding)
- [x] Update alerts in EZ Chat
- [x] EZ Live logo + icon (`branding/`, regenerate with `python branding/tools/make_logo.py branding/ezgg-logo-source.png branding ezgg-live-brand/data/icons`)
- [x] EZ icon on the window, tray, taskbar and Task Manager; EZGG Live window title

## Branding

We don't fork OBS. The official OBS release is shipped as-is apart from these changes, so features that rely on OBS's own build (like *Connect Account* for Twitch and YouTube) keep working:

| Where | What does it |
|---|---|
| Title bar icon, taskbar, Alt+Tab, every dialog and projector | `ezgg-live-brand` plugin sets the EZ icon on each window as it opens |
| System tray (idle / live / paused) | `ezgg-live-brand` plugin, following OBS's own tray states |
| Window title: *EZGG Live - Profile: … - Scenes: …* | `ezgg-live-brand` plugin rewrites OBS's title whenever OBS updates it |
| `obs64.exe` icon (Explorer, pinned taskbar) and its name in Task Manager | `scripts/brand.ps1` edits the exe's resources at build time |
| `ez-chat.exe` icon and name in Task Manager | `scripts/brand.ps1` builds a Windows resource Go links in |

The plugin is built against the exact OBS version in `plugins.lock.json` (OBS's headers at that tag, and the Qt build OBS pins for it), so bumping OBS rebuilds it automatically.

Not covered: the process is still named `obs64.exe` in Task Manager's *Details* tab (renaming the exe would break OBS's own restart and EZ Chat's tracking), and the *About* dialog still shows OBS, which it should since EZGG Live is built on it. Editing `obs64.exe` removes the OBS Project's code signature, so SmartScreen may warn on first launch until we sign our builds.
