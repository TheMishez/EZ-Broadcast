# EZ Chat

Twitch, Kick, YouTube and Rumble chat in one place, for EZ Broadcast.

- **Dock:** shows up inside OBS as the "EZ Chat" panel. Click ⚙ to add your channels.
- **Overlay:** add an OBS **Browser** source with `http://127.0.0.1:17770/overlay?fade=30`
  - `fade=N` hides messages after N seconds (`0` = never)
  - `platforms=twitch,kick` shows only those platforms
  - `size=24` sets the font size in px

`ez-chat.exe` is a small local server (it only listens on `127.0.0.1`). The EZ Broadcast shortcut runs `ez-chat.exe --launch-obs`, which starts OBS and quits when OBS closes. If you start `obs64.exe` directly, the dock will be blank until EZ Chat is running.

Settings are stored in `ez-chat.json` next to the exe. The Rumble API URL contains a private key and never leaves this PC.

## Platforms

| Platform | How it connects | What you enter |
|---|---|---|
| Twitch | Anonymous read-only IRC | Channel name |
| Kick | Kick's public Pusher WebSocket | Channel name (or chatroom ID under Advanced if lookup fails) |
| YouTube | The live-chat feed YouTube's own popout chat uses. No API key or quota. Waits until you're live. | `@handle`, channel ID, or video URL |
| Rumble | Official Live Stream API (polled every 3s) | Your API URL from rumble.com/account/livestream-api |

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
