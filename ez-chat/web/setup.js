// The setup wizard. Chat channels go to EZ Chat's settings; stream keys,
// encoder and quality go to /api/setup, which writes them into OBS's profile.
(() => {
  "use strict";
  const PLATFORMS = [
    { id: "twitch", name: "Twitch", chat: "twitch.channel", chatLabel: "Channel name",
      keyUrl: "https://dashboard.twitch.tv/settings/stream" },
    { id: "youtube", name: "YouTube", chat: "youtube.channel", chatLabel: "Channel @handle",
      keyUrl: "https://studio.youtube.com/channel/UC/livestreaming" },
    { id: "kick", name: "Kick", chat: "kick.channel", chatLabel: "Channel name", server: true,
      keyUrl: "https://kick.com/dashboard/settings/stream" },
    { id: "tiktok", name: "TikTok", chat: "tiktok.channel", chatLabel: "@username", server: true,
      keyUrl: "https://livecenter.tiktok.com/producer", note: "TikTok gives a server URL and key to accounts with LIVE Producer access." },
    { id: "rumble", name: "Rumble", chat: "rumble.apiUrl", chatLabel: "Live Stream API URL (for chat)", server: true,
      note: "Your server URL and stream key are on Rumble's Go Live page. The API URL for chat is at rumble.com/account/livestream-api." },
    { id: "custom", name: "Other (RTMP)", server: true },
  ];
  const $ = (id) => document.getElementById(id);
  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }
  function get(obj, path) { return path.split(".").reduce((o, k) => (o ? o[k] : undefined), obj); }
  function set(obj, path, v) {
    const ks = path.split(".");
    let o = obj;
    ks.slice(0, -1).forEach((k) => { o = o[k] = o[k] || {}; });
    o[ks[ks.length - 1]] = v;
  }

  let cfg = {};
  const rows = {};
  const list = $("platforms");
  for (const p of PLATFORMS) {
    const row = el("div", "setup-platform");
    const head = el("label", "setup-check");
    const on = el("input");
    on.type = "checkbox";
    const pill = el("span", `pill ${p.id}`, p.id === "custom" ? "⇪" : p.name[0]);
    head.append(on, pill, el("b", null, p.name));
    const main = el("label", "setup-main");
    const radio = el("input");
    radio.type = "radio";
    radio.name = "main";
    main.append(radio, document.createTextNode(" Main stream"));
    main.title = "OBS's Start Streaming button goes here; the others start along with it";
    head.append(main);
    const body = el("div", "setup-fields");
    const fields = {};
    const field = (key, label, placeholder, type) => {
      const f = el("label", "field");
      const input = el("input");
      input.placeholder = placeholder || "";
      input.autocomplete = "off";
      input.spellcheck = false;
      if (type) input.type = type;
      f.append(el("span", null, label), input);
      body.append(f);
      fields[key] = input;
      return input;
    };
    if (p.chat) field("chat", p.chatLabel, p.id === "rumble" ? "https://rumble.com/-livestream-api/get-data?key=…" : "");
    if (p.server) field("server", "Server URL", "rtmp://… or rtmps://…");
    const key = field("key", "Stream key", "Paste your stream key", "password");
    const keyRow = key.parentElement;
    const show = el("button", "btn small ghost", "Show");
    show.type = "button";
    show.onclick = () => { key.type = key.type === "password" ? "text" : "password"; show.textContent = key.type === "password" ? "Show" : "Hide"; };
    keyRow.append(show);
    keyRow.classList.add("key-row");
    if (p.keyUrl) {
      const a = el("a", "hint small", `Where's my ${p.name} stream key? ↗`);
      a.href = p.keyUrl;
      a.target = "_blank";
      a.rel = "noopener";
      body.append(a);
    }
    if (p.note) body.append(el("p", "hint small", p.note));
    body.hidden = true;
    on.onchange = () => {
      body.hidden = !on.checked;
      row.classList.toggle("on", on.checked);
      const checked = Object.values(rows).filter((r) => r.on.checked);
      if (on.checked && !Object.values(rows).some((r) => r.on.checked && r.radio.checked)) radio.checked = true;
      if (!on.checked && radio.checked && checked.length) checked[0].radio.checked = true;
      if (!on.checked) radio.checked = false;
    };
    radio.onchange = () => { if (!on.checked) { on.checked = true; on.onchange(); radio.checked = true; } };
    row.append(head, body);
    list.append(row);
    rows[p.id] = { p, on, radio, fields };
  }

  // Fill in what's known: chat channels already set up in EZ Chat.
  fetch("/api/config").then((r) => r.json()).then((c) => {
    cfg = c || {};
    for (const { p, on, fields } of Object.values(rows)) {
      const v = p.chat && get(cfg, p.chat);
      if (v) { fields.chat.value = v; on.checked = true; on.onchange(); }
    }
  }).catch(() => {});
  fetch("/api/setup").then((r) => r.json()).then((s) => {
    $("encoder").value = s.encoder || "x264";
    $("gpu").textContent = (s.gpus && s.gpus.length)
      ? `Your graphics: ${s.gpus.join(", ")}. We picked the best encoder for it.`
      : "Pick your graphics card's encoder (CPU works on any PC but is heavier).";
    if (s.first) $("skip").hidden = false;
    if (s.pending) showDone("Your last setup is saved and goes into OBS when you close EZGG Live.");
  }).catch(() => { $("gpu").textContent = "Pick your encoder."; });

  function chosen() {
    const picked = Object.values(rows).filter((r) => r.on.checked);
    picked.sort((a, b) => b.radio.checked - a.radio.checked); // main first
    return picked;
  }
  function showError(msg) { $("error").textContent = msg; $("error").hidden = !msg; }
  function showDone(msg) { $("done").textContent = msg; $("done").hidden = false; }

  $("speed").onclick = async () => {
    const btn = $("speed");
    btn.disabled = true;
    $("speed-result").textContent = "Testing your upload…";
    const res = await fetch("/api/setup/speed", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ platforms: chosen().map((r) => r.p.id), encoder: $("encoder").value }),
    }).catch(() => null);
    btn.disabled = false;
    if (!res || !res.ok) {
      $("speed-result").textContent = res ? (await res.text()).trim() : "Couldn't test your upload speed.";
      return;
    }
    const s = await res.json();
    $("bitrate").value = s.bitrate;
    $("height").value = String(s.height);
    $("fps").value = String(s.fps);
    const n = Math.max(1, chosen().length);
    $("speed-result").textContent = `Upload: ${(s.uploadKbps / 1000).toFixed(1)} Mbps → ${s.bitrate} kbps, ${s.height}p${s.fps}` +
      (n > 1 ? ` (for each of your ${n} streams)` : "");
  };

  $("skip").onclick = async () => {
    await fetch("/api/setup/skip", { method: "POST" }).catch(() => {});
    showDone("Opening EZGG Live… You can close this tab. Run setup again any time from EZ Chat's ? help.");
    $("finish").disabled = $("skip").disabled = true;
  };

  $("finish").onclick = async () => {
    showError("");
    const picked = chosen();
    if (!picked.length) return showError("Tick at least one platform.");
    // Chat channels → EZ Chat settings (no stream keys here).
    const next = JSON.parse(JSON.stringify(cfg));
    for (const r of picked) if (r.p.chat) set(next, r.p.chat, r.fields.chat.value.trim());
    const req = {
      targets: picked.map((r) => ({ platform: r.p.id, server: r.fields.server ? r.fields.server.value.trim() : "", key: r.fields.key.value.trim() })),
      encoder: $("encoder").value,
      bitrate: parseInt($("bitrate").value, 10) || 0,
      height: parseInt($("height").value, 10),
      fps: parseInt($("fps").value, 10),
    };
    $("finish").disabled = true;
    const res = await fetch("/api/setup", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(req),
    }).catch(() => null);
    if (!res || !res.ok) {
      $("finish").disabled = false;
      return showError(res ? (await res.text()).trim() : "Couldn't reach EZ Chat. Is EZGG Live running?");
    }
    await fetch("/api/config", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(next) }).catch(() => {});
    const out = await res.json();
    $("skip").disabled = true;
    showDone(out.pending
      ? "Saved ✓ Close EZGG Live and open it again: your new stream settings go into OBS when it closes."
      : "All set ✓ " + (picked.length > 1 ? `Start Streaming sends you live on ${picked.map((r) => r.p.name).join(", ")}. ` : "") +
        "You can close this tab.");
  };
})();
