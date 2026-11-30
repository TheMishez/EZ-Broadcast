# EZ Broadcast

Ready-to-stream setup from EZGGco: official OBS Studio plus a small, hand-picked set of plugins and a sensible default profile, in one installer. No bloat: users tick only the plugins they want.

> EZ Broadcast is based on OBS Studio and is not affiliated with the OBS Project. We don't use the OBS name or logo in our branding.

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

Plus **EZ Chat** (ticked by default): Twitch, Kick, YouTube and Rumble chat merged into one dock inside OBS, and a transparent on-stream overlay. See [Setting up EZ Chat](ez-chat/README.md#setting-up-ez-chat).

Built-in OBS features cover the rest (WebSocket, replay buffer, noise suppression), so we don't ship extra plugins for those.

**Multistreaming:** open the *Multiple output* dock, add one target per platform (Twitch, YouTube, Kick, Rumble, Razo, or any RTMP/RTMPS server URL plus stream key), and tick "Sync start" on each. Then OBS's normal Start Streaming button takes you live everywhere. Each destination is a separate upload, so budget roughly bitrate × number of platforms of upload bandwidth.

**Vertical at the same time:** in Aitum Vertical's settings, add a streaming output per vertical platform and turn on auto-start with the main canvas. Start Streaming then takes both orientations live everywhere. (We don't bundle Aitum Multistream: it takes over Aitum Vertical's outputs and isn't needed alongside Multiple RTMP Outputs.)

**Default setup:** 1080p60 canvas, MKV recording with auto-remux to MP4, a 30-second replay buffer, and scenes for Starting Soon / Gameplay / Just Chatting / BRB / Ending.

**EZ theme:** OBS itself is recolored in EZGGco black, grey and yellow, matching EZ Reticle and EZ Chat (`config/obs-studio/themes/EZ.ovt`). It's a variant of OBS's built-in Yami theme, so it only changes colors and survives OBS updates. Users can switch back under *Settings → Appearance*.

**Portable install:** EZ Broadcast keeps its settings in its own folder, so it never touches an existing OBS install on the same PC.

## How it works

```
plugins.json          what we bundle (repo + asset pattern + default on/off)
plugins.lock.json     exact versions + SHA256 actually shipped (generated, committed)
scripts/fetch.ps1     downloads OBS + plugins, stages them, generates installer components
installer/*.iss       Inno Setup installer (component picker = plugin picker)
config/obs-studio/    default EZ profile, scene collection, UI settings
branding/             logo + icon (and the script that generates them)
ez-chat/              EZ Chat helper app (Go, no dependencies)
```

## Building

Windows + PowerShell 7 + [Inno Setup 6](https://jrsoftware.org/isinfo.php):

```powershell
./scripts/fetch.ps1 -Update        # first time / to bump versions: writes plugins.lock.json
./scripts/fetch.ps1                # normal build: uses the lock, verifies hashes
cd ez-chat; $env:GOOS='windows'; go build -ldflags "-H windowsgui -s -w" -o ../build/ez-chat/ez-chat.exe .; cd ..
iscc /DAppVersion=0.1.0 installer\ez-broadcast.iss
# -> dist\EZ-Broadcast-Setup-0.1.0.exe
```

CI (`.github/workflows/build.yml`) builds the installer on every push. Push a tag like `v0.1.0` to publish a GitHub Release.

To bump OBS or plugins, run the **Update plugin lock** workflow manually. It opens a PR with the new `plugins.lock.json`. Install the build artifact and test it before merging. This needs *Settings → Actions → General → "Allow GitHub Actions to create and approve pull requests"* turned on.

## Adding or removing a plugin

1. Add an entry to `plugins.json`. It must have a Windows `.zip` release; plugins that ship only as an `.exe` installer don't work. `fetch.ps1` converts every zip layout (OBS 33, ProgramData-style `bin/64bit`, legacy `obs-plugins/64bit`) into OBS 33's portable `plugins\<name>\` layout, so plugins keep loading after OBS 34 drops the legacy folder.
2. Run `./scripts/fetch.ps1 -Update`, then test and commit the lock.
3. Add it to `NOTICE.md`. **Only bundle open-source plugins whose license allows redistribution.** Closed plugins like StreamElements' or Streamlabs' can't go in.

## Roadmap

- [x] **EZ Chat:** Twitch + Kick + YouTube + Rumble in one dock + overlay
- [ ] EZ Chat: Razo connector (waiting on chat access from Razo)
- [ ] EZ Chat: send messages / mod actions (currently read-only)
- [ ] First-launch tips screen
- [ ] EZ overlay pack (alerts and stinger matching EZGG branding)
- [x] EZ Live logo + icon (`branding/`, regenerate with `python branding/tools/make_logo.py branding/ezgg-logo-source.png branding`)
- [ ] EZ Live tray / window icon (needs a custom OBS build, see below)

## Branding limits of the bundle approach

The installer, Start menu / desktop shortcuts and uninstaller use the EZ Live icon. The **window and system-tray icon while it's running is still OBS's**, because those icons are compiled into `obs64.exe`. Changing them means building OBS from source with our icon swapped in. That's a small patch rather than a real fork, and the best time to do it is when we decide to ship EZ Chat built in.
