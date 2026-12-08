/* EZ Chat front end — shared by the dock (index.html) and overlay (overlay.html). */
(function () {
  "use strict";

  // Script errors go to ez-chat.log too, so problems inside OBS's browser can be found.
  function reportError(msg) {
    try {
      fetch("/api/client-error", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ page: location.pathname, error: String(msg).slice(0, 2000), agent: navigator.userAgent }) }).catch(() => {});
    } catch (_) { /* nothing else to do */ }
  }
  window.addEventListener("error", (e) => reportError(`${e.message} at ${e.filename}:${e.lineno}:${e.colno}`));
  window.addEventListener("unhandledrejection", (e) => reportError("promise: " + ((e.reason && (e.reason.stack || e.reason.message)) || e.reason)));

  const PLATFORMS = {
    twitch: { letter: "T", name: "Twitch" },
    kick: { letter: "K", name: "Kick" },
    youtube: { letter: "Y", name: "YouTube" },
    rumble: { letter: "R", name: "Rumble" },
    razo: { letter: "Z", name: "Razo" },
    tiktok: { letter: "TT", name: "TikTok" },
  };
  const MAX_MESSAGES = 300;

  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }

  // Twitch's default colors are often unreadable on dark backgrounds; lighten dark ones.
  function readableColor(hex) {
    if (!/^#[0-9a-f]{6}$/i.test(hex || "")) return null;
    const n = parseInt(hex.slice(1), 16);
    const r = n >> 16, g = (n >> 8) & 255, b = n & 255;
    const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
    if (lum >= 90) return hex;
    const k = 90 / Math.max(lum, 1);
    const f = (c) => Math.min(255, Math.round(c * k + 40));
    return `rgb(${f(r)},${f(g)},${f(b)})`;
  }

  function nameColor(m) {
    const c = readableColor(m.color);
    if (c) return c;
    // Stable fallback color per username
    let h = 0;
    for (const ch of m.user || "") h = (h * 31 + ch.charCodeAt(0)) | 0;
    return `hsl(${Math.abs(h) % 360} 70% 68%)`;
  }

  // Emote URLs are only accepted from the platforms' own CDNs.
  const EMOTE_HOSTS = ["static-cdn.jtvnw.net", "files.kick.com", "yt3.ggpht.com", "yt4.ggpht.com",
    "www.youtube.com", "fonts.gstatic.com"];
  function safeEmote(url) {
    try {
      const u = new URL(url);
      return u.protocol === "https:" && EMOTE_HOSTS.some((h) => u.hostname === h || u.hostname.endsWith("." + h));
    } catch { return false; }
  }

  // The event box color (⚙ → Overlay): sets --ev, and black or white text on it.
  function applyEventColor(c) {
    const root = document.documentElement.style;
    if (!/^#[0-9a-f]{6}$/i.test(c || "")) { root.removeProperty("--ev"); root.removeProperty("--ev-text"); return; }
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16) / 255)
      .map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
    const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
    root.setProperty("--ev", c);
    root.setProperty("--ev-text", lum > 0.18 ? "#111" : "#fff");
  }
  // How chat looks (GET /api/overlay): event color, overlay look, which bots
  // and !commands to hide, and what the dock highlights.
  let chatCfg = {};
  let mentionRe = null;
  const loadEventColor = () => fetch("/api/overlay", { cache: "no-store" }).then((r) => r.json())
    .then((o) => {
      chatCfg = o || {};
      applyEventColor(o.eventColor);
      const h = chatCfg.highlights || {};
      const words = [...(h.mentions ? h.names || [] : []), ...(h.words || [])]
        .map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
      mentionRe = words.length ? new RegExp(`(^|[^\\p{L}\\p{N}_])@?(${words.join("|")})(?![\\p{L}\\p{N}_])`, "iu") : null;
      return o;
    }).catch(() => ({}));
  const msgText = (m) => (m.parts || []).map((p) => p.text || "").join("");
  // Hidden by ⚙ → Bots & commands? Events (follows, subs…) always show. In the
  // dock only when set to hide them there too.
  function hiddenMsg(m, inDock) {
    const f = chatCfg.filter;
    if (!f || !f.on || m.kind !== "chat" || (m.alert && m.alert !== "none")) return false;
    if (inDock && f.where !== "both") return false;
    if ((f.bots || []).includes((m.user || "").toLowerCase())) return true;
    return !!f.commands && /^\s*!\S/.test(msgText(m));
  }
  // Dock highlights: first-time chatters and messages that mention you.
  function markChatter(row, m) {
    row.classList.remove("first-chat", "mention");
    row.querySelectorAll(".badge.first-chat, .badge.new-chatter").forEach((b) => b.remove());
    if (m.kind !== "chat") return;
    const h = chatCfg.highlights || {};
    const pill = row.querySelector(".pill");
    if (m.first === "ever" && h.first) {
      row.classList.add("first-chat");
      const b = el("span", "badge first-chat", "first chat");
      b.title = "Their first message in your Twitch chat ever";
      pill.after(b);
    } else if (m.first && h.firstStream) {
      const b = el("span", "badge new-chatter", "new");
      b.title = "Their first message since EZ Chat started";
      pill.after(b);
    }
    const own = (m.badges || []).includes("broadcaster");
    if (mentionRe && !own && mentionRe.test(msgText(m))) row.classList.add("mention");
  }

  // Lite edition (no on-stream alerts): mark the page so .lite rules hide the
  // alert settings and Replay buttons.
  const checkEdition = () => fetch("/api/edition", { cache: "no-store" }).then((r) => r.json())
    .then((e) => {
      document.documentElement.classList.toggle("lite", e.edition === "lite");
      document.documentElement.classList.toggle("plugin", e.product === "plugin");
    }).catch(() => {});

  const EVENT_TAGS = { follow: "Follow", sub: "Sub", gift: "Gift", donation: "Donation", raid: "Raid" };

  function renderMessage(m) {
    const row = el("div", `msg ${m.kind || "chat"} p-${m.platform}`);
    row.dataset.platform = m.platform;
    const p = PLATFORMS[m.platform] || { letter: "?", name: m.platform };
    const pill = el("span", `pill ${m.platform}`, p.letter);
    pill.title = `${p.name}${m.channel ? " · " + m.channel : ""}`;
    row.append(pill);
    // Follows, subs, gifts, donations and raids stand out in chat (and on stream).
    const tag = EVENT_TAGS[m.alert];
    if (tag) {
      row.classList.add("event-line", `a-${m.alert}`);
      row.append(el("span", "badge ev-tag", tag));
    }

    for (const b of m.badges || []) {
      const label = { broadcaster: "host", verified: "✓" }[b] || b;
      const badge = el("span", `badge ${b.replace(/\s+/g, "-")}`, label);
      if (b === "stream 2") badge.title = "From your second YouTube stream (e.g. the vertical one, if you started it second)";
      else if (/^stream \d+$/.test(b)) badge.title = "From another of your YouTube streams";
      row.append(badge);
    }
    if (m.amount) row.append(el("span", "amount", m.amount));

    const user = el("span", "user", m.user || "");
    user.style.color = nameColor(m);
    row.append(user, document.createTextNode(m.kind === "chat" || m.kind === "donation" ? ": " : " "));

    for (const part of m.parts || []) {
      if (part.type === "emote" && part.url && safeEmote(part.url)) {
        const img = el("img", "emote");
        img.src = part.url;
        img.alt = part.text || "";
        img.title = part.text || "";
        img.loading = "lazy";
        row.append(img);
      } else {
        row.append(document.createTextNode(part.text || ""));
      }
    }
    return row;
  }

  // Live events over a WebSocket (/live), reconnecting by itself. Not an
  // EventSource: OBS's browser allows only 6 HTTP connections to EZ Chat, shared
  // by the dock and every browser source, and each EventSource holds one open.
  // Fires "open" on every (re)connect; the server then replays its snapshot.
  function connect(onEvent) {
    const target = new EventTarget();
    let wait = 1000;
    function open() {
      let ws;
      try {
        ws = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/live`);
      } catch (_) {
        setTimeout(open, wait);
        return;
      }
      ws.onopen = () => { wait = 1000; target.dispatchEvent(new Event("open")); };
      ws.onmessage = (e) => {
        try { onEvent(JSON.parse(e.data)); } catch (_) { /* ignore bad event */ }
      };
      ws.onclose = () => {
        setTimeout(open, wait);
        wait = Math.min(wait * 2, 10000);
      };
    }
    open();
    return target;
  }

  // ------------------------------------------------------------------ dock
  function dock() {
    const feed = document.getElementById("feed");
    const jump = document.getElementById("jump");
    const statusBar = document.getElementById("statuses");
    const settings = document.getElementById("settings");
    const events = document.getElementById("events");
    const tabs = document.getElementById("tabs");
    const seen = new Set();
    const statuses = {};
    let anyConfigured = false;

    // Decide "stick to bottom" at the moment a message arrives, not from scroll
    // events (those fire late while a burst of history is being appended).
    function atBottom() { return feed.scrollHeight - feed.scrollTop - feed.clientHeight < 40; }
    feed.addEventListener("scroll", () => { if (atBottom()) jump.hidden = true; });
    jump.onclick = () => { feed.scrollTop = feed.scrollHeight; jump.hidden = true; };

    function showEmpty() {
      if (feed.childElementCount) return;
      const box = el("div", "empty");
      if (anyConfigured) {
        box.append(el("div", "title", "Connected"), el("div", null, "Waiting for chat messages…"));
      } else {
        box.append(el("div", "title", "No chats connected"),
          el("div", null, "Get Twitch, Kick, YouTube, Rumble and Razo chat here in 3 steps:"));
        const steps = el("ol", "steps");
        [
          ["Click ", "Set up chat", " below (or the ⚙ button)."],
          ["Type the channel name for each platform you stream to. Leave the others blank."],
          ["Click ", "Save", ". Each platform's dot turns yellow once its chat is connected."],
        ].forEach((parts) => {
          const li = el("li");
          parts.forEach((t, i) => li.append(i % 2 ? el("b", null, t) : document.createTextNode(t)));
          steps.append(li);
        });
        const actions = el("div", "empty-actions");
        const b = el("button", "btn primary", "Set up chat");
        b.onclick = openSettings;
        const h = el("button", "btn", "Full guide");
        h.onclick = () => showView("help");
        actions.append(b, h);
        box.append(steps, actions);
      }
      feed.append(box);
    }

    function renderStatuses() {
      statusBar.textContent = "";
      for (const key of Object.keys(PLATFORMS)) {
        const s = statuses[key];
        if (!s || s.state === "off") continue;
        const chip = el("span", `status ${s.state} ${key}`);
        chip.append(el("span", "dot"), el("span", "name", PLATFORMS[key].name), el("span", "short", PLATFORMS[key].letter));
        chip.title = `${PLATFORMS[key].name}: ${s.state}${s.detail ? " — " + s.detail : ""} (click for details)`;
        chip.onclick = () => { noteKey = noteKey === key ? null : key; renderNote(); };
        statusBar.append(chip);
      }
      fitStatuses();
      renderNote();
    }

    // The note under the bar says why a chat isn't connected; click a chip to open it.
    const note = document.getElementById("status-note");
    let noteKey = null;
    const STATE_WORDS = { live: "Connected", connecting: "Connecting…", waiting: "Waiting", error: "Not connected" };
    function renderNote() {
      const s = noteKey && statuses[noteKey];
      if (!s || s.state === "off") { noteKey = null; note.hidden = true; return; }
      note.textContent = "";
      const close = el("button", null, "×");
      close.title = "Close";
      close.onclick = () => { noteKey = null; renderNote(); };
      note.append(el("b", null, `${PLATFORMS[noteKey].name}: ${STATE_WORDS[s.state] || s.state}`),
        el("span", null, s.detail || (s.state === "live" ? "Chat is coming in." : "")), close);
      note.hidden = false;
    }

    // Shrink the chips until they fit: full names → letters → dots. Never clip.
    const bar = document.querySelector(".bar");
    function fitStatuses() {
      statusBar.classList.remove("compact", "tiny");
      bar.classList.remove("no-title", "wrap");
      // Sum the chips directly: right-aligned overflow spills left and isn't counted in scrollWidth.
      const overflows = () => {
        const chips = [...statusBar.children];
        const gap = parseFloat(getComputedStyle(statusBar).columnGap) || 0;
        const need = chips.reduce((w, c) => w + c.getBoundingClientRect().width, 0) + gap * Math.max(chips.length - 1, 0);
        return need > statusBar.clientWidth + 0.5;
      };
      if (overflows()) statusBar.classList.add("compact");
      if (overflows()) statusBar.classList.add("tiny");
      if (overflows()) bar.classList.add("no-title"); // logo only
      if (overflows()) bar.classList.add("wrap");     // extremely narrow: dots wrap to a second row
    }
    if (window.ResizeObserver) new ResizeObserver(fitStatuses).observe(bar);
    else window.addEventListener("resize", fitStatuses);

    // ---- click a message to show it on stream (the Highlight browser source) ----
    let highlighted = null;
    const sameMsg = (a, b) => a && b && a.platform === b.platform && (a.id ? a.id === b.id : a.time === b.time && a.user === b.user);
    function markHighlighted() {
      for (const row of feed.querySelectorAll(".msg")) row.classList.toggle("highlighted", !!highlighted && sameMsg(highlighted, row.msg));
    }
    feed.addEventListener("click", (e) => {
      const row = e.target.closest(".msg");
      if (!row || !row.msg || String(window.getSelection())) return; // selecting text isn't a click
      const off = highlighted && sameMsg(highlighted, row.msg);
      fetch("/api/highlight", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify(off ? {} : { message: row.msg }) }).catch(() => {});
    });

    // ---- viewers (all platforms) and the Events tab ----
    const viewersBox = document.getElementById("viewers");
    const viewersTotal = document.getElementById("viewers-total");
    const viewerSplit = document.getElementById("viewer-split");
    const eventList = document.getElementById("event-list");
    const eventsBadge = document.getElementById("events-badge");
    const fmtNum = (n) => n.toLocaleString();
    let viewers = {};
    let eventItems = [];
    let unseenEvents = 0;
    let eventsLoaded = false;
    function renderViewers() {
      const keys = Object.keys(PLATFORMS).filter((k) => viewers[k] != null);
      const total = keys.reduce((t, k) => t + viewers[k], 0);
      viewersBox.hidden = !keys.length;
      viewersTotal.textContent = fmtNum(total);
      viewersBox.title = keys.length
        ? "Watching now: " + keys.map((k) => `${PLATFORMS[k].name} ${fmtNum(viewers[k])}`).join(" · ")
        : "";
      viewerSplit.textContent = "";
      for (const k of keys) {
        const chip = el("span", "vchip");
        chip.append(el("span", `pill ${k}`, PLATFORMS[k].letter), el("b", null, fmtNum(viewers[k])));
        chip.title = PLATFORMS[k].name;
        viewerSplit.append(chip);
      }
      viewerSplit.hidden = !keys.length;
    }
    const EVENT_WORDS = { sub: "Sub", gift: "Gift", donation: "Donation", raid: "Raid", follow: "Follow" };
    function ago(t) {
      const s = Math.max(0, (Date.now() - new Date(t)) / 1000);
      if (s < 60) return "now";
      if (s < 3600) return Math.floor(s / 60) + "m";
      return Math.floor(s / 3600) + "h";
    }
    function renderEvents() {
      eventsBadge.hidden = !unseenEvents;
      eventsBadge.textContent = unseenEvents > 99 ? "99+" : unseenEvents;
      if (events.hidden) return;
      eventList.textContent = "";
      if (!eventItems.length) {
        eventList.append(el("div", "empty small", "Follows, subs, gifts, donations and raids from every platform show up here."));
        return;
      }
      eventItems.forEach((m) => {
        const row = el("div", `event e-${m.alert}${m.seen === false ? " unseen" : ""}`);
        const p = PLATFORMS[m.platform] || { letter: "?", name: m.platform };
        const pill = el("span", `pill ${m.platform}`, p.letter);
        pill.title = p.name;
        const body = el("div", "event-body");
        const top = el("div", "event-top");
        top.append(el("span", "event-kind", EVENT_WORDS[m.alert] || m.alert), el("b", "user", m.user || "Someone"));
        if (m.amount) top.append(el("span", "amount", m.amount));
        body.append(top);
        const text = (m.parts || []).map((x) => x.text || "").join("").trim();
        if (text) body.append(el("div", "event-text", text));
        const when = el("span", "event-time", ago(m.time));
        when.title = new Date(m.time).toLocaleString();
        const replay = el("button", "btn small full-only", "Replay");
        replay.title = "Show this alert on stream again";
        replay.onclick = async () => {
          const ok = await fetch(`/api/events/${m.seq}/replay`, { method: "POST" }).then((r) => r.ok).catch(() => false);
          replay.textContent = ok ? "Sent ✓" : "Failed";
          setTimeout(() => (replay.textContent = "Replay"), 1500);
        };
        row.append(pill, body, when, replay);
        eventList.append(row);
      });
      const tip = el("div", "events-tip", "Want these in their own window? In OBS: Docks → Custom Browser Docks, URL ");
      tip.append(el("code", null, location.origin + "/tracker"));
      eventList.append(tip);
    }
    async function loadEvents() {
      const r = await fetch("/api/events", { cache: "no-store" }).then((x) => x.json()).catch(() => null);
      if (!r) return;
      eventItems = r.events || [];
      eventsLoaded = true;
      renderEvents();
    }
    loadEvents();
    setInterval(() => { if (!events.hidden) renderEvents(); }, 30000); // refresh "5m ago"
    for (const t of tabs.querySelectorAll(".tab")) t.onclick = () => showView(t.dataset.tab);

    // Re-check the messages already in the dock when the settings change.
    const refreshFeed = () => {
      for (const row of feed.querySelectorAll(".msg")) {
        if (!row.msg) continue;
        row.hidden = hiddenMsg(row.msg, true);
        markChatter(row, row.msg);
      }
    };
    loadEventColor().then(refreshFeed);
    checkEdition();
    connect((ev) => {
      if (ev.type === "settings") { loadEventColor().then(refreshFeed); return; }
      if (ev.type === "viewers") { viewers = ev.viewers || {}; renderViewers(); return; }
      if (ev.type === "highlight") { highlighted = ev.message || null; markHighlighted(); return; }
      if (ev.type === "events") { loadEvents(); return; }
      if (ev.type === "status") {
        statuses[ev.status.platform] = ev.status;
        anyConfigured = Object.values(statuses).some((s) => s.state !== "off");
        renderStatuses();
        if (!feed.querySelector(".msg")) { feed.textContent = ""; showEmpty(); }
        return;
      }
      if (ev.type !== "message") return;
      const m = ev.message;
      const key = `${m.platform}:${m.id}`;
      if (m.id && seen.has(key)) return; // history replay after reconnect
      if (m.id) seen.add(key);
      // New alerts reach the Events tab through the "events" reload; count them for the tab badge.
      if (m.alert && m.alert !== "none" && eventsLoaded && events.hidden && !eventItems.some((e) => sameMsg(e, m))) {
        unseenEvents++;
        renderEvents();
      }
      const empty = feed.querySelector(".empty");
      if (empty) empty.remove();
      const stick = atBottom();
      const row = renderMessage(m);
      row.msg = m;
      row.hidden = hiddenMsg(m, true);
      markChatter(row, m);
      row.title = "Click to show this message on stream";
      if (highlighted && sameMsg(highlighted, m)) row.classList.add("highlighted");
      feed.append(row);
      while (feed.childElementCount > MAX_MESSAGES) feed.firstElementChild.remove();
      if (stick) feed.scrollTop = feed.scrollHeight;
      else jump.hidden = false;
    });

    // ---- update notice ----
    const updateBar = document.getElementById("update-bar");
    let product = "EZGG Live";
    function checkVersion() {
      fetch("/api/version", { cache: "no-store" }).then((r) => r.json()).then((v) => {
        updateBar.hidden = !v.latest;
        if (!v.latest) return;
        product = v.product || product;
        updateBar.replaceChildren(el("b", "", `${product} ${v.latest} is out.`),
          document.createTextNode(` You have ${v.version}. Click to download it, then run the installer.`));
      }).catch(() => {});
    }
    updateBar.onclick = () => {
      fetch("/api/update/open", { method: "POST" }).then((r) => {
        if (r.ok) updateBar.textContent = `Opening the download in your browser… Close ${product === "EZGG Live" ? "EZGG Live" : "OBS"} before installing.`;
      });
    };
    checkVersion();
    setInterval(checkVersion, 30 * 60 * 1000);

    // ---- settings ----
    const inputs = settings.querySelectorAll("input[name], select[name]");
    const overlayUrl = document.getElementById("overlay-url");
    overlayUrl.value = `${location.origin}/overlay?fade=30`;
    const alertsUrl = document.getElementById("alerts-url");
    alertsUrl.value = `${location.origin}/alerts`;
    const highlightUrl = document.getElementById("highlight-url");
    highlightUrl.value = `${location.origin}/highlight`;

    function get(obj, path) { return path.split(".").reduce((o, k) => (o ? o[k] : undefined), obj); }
    function set(obj, path, v) {
      const ks = path.split(".");
      let o = obj;
      ks.slice(0, -1).forEach((k) => { o = o[k] = o[k] || {}; });
      o[ks[ks.length - 1]] = v;
    }

    // ---- views: chat feed / events / settings / help ----
    const help = document.getElementById("help");
    const settingsBtn = document.getElementById("settings-btn");
    const helpBtn = document.getElementById("help-btn");
    let view = "feed";

    function showView(name) {
      view = name;
      feed.hidden = name !== "feed";
      events.hidden = name !== "events";
      tabs.hidden = name === "settings" || name === "help";
      for (const t of tabs.querySelectorAll(".tab")) t.classList.toggle("active", t.dataset.tab === name);
      if (name === "events") { unseenEvents = 0; renderEvents(); }
      settings.hidden = name !== "settings";
      help.hidden = name !== "help";
      settingsBtn.classList.toggle("active", name === "settings");
      helpBtn.classList.toggle("active", name === "help");
      jump.hidden = true;
      if (name === "feed") feed.scrollTop = feed.scrollHeight;
      else if (name !== "events") (name === "help" ? help : settings).scrollTop = 0;
    }

    async function openSettings() {
      const cfg = await fetch("/api/config").then((r) => r.json()).catch(() => ({}));
      inputs.forEach((i) => {
        if (i.name.startsWith("alerts.")) return;
        const v = get(cfg, i.name);
        if (i.type === "color" && i.dataset.default) { i.value = v || i.dataset.default; return; }
        if (i.tagName === "SELECT") { i.value = v || i.dataset.default; if (!i.value) i.value = i.dataset.default; return; }
        i.value = v == null || (v === 0 && !/\.minutes$/.test(i.name)) ? "" : v;
      });
      fillAlertForm(cfg.alerts);
      document.getElementById("screen-socials").checked = cfg.screens?.socials !== false;
      document.getElementById("screen-reactions").checked = cfg.screens?.reactions !== false;
      document.getElementById("overlay-keep").checked = !!cfg.overlay?.keep;
      document.querySelector('[name="overlay.fade"]').disabled = !!cfg.overlay?.keep;
      document.getElementById("overlay-icons").checked = !cfg.overlay?.noIcons;
      document.getElementById("overlay-badges").checked = !cfg.overlay?.noBadges;
      const bots = cfg.filter?.bots; // null = all of them
      document.querySelectorAll("[data-bot]").forEach((b) => (b.checked = !bots || bots.includes(b.dataset.bot)));
      filterOn.checked = !cfg.filter?.off;
      filterOpts.classList.toggle("off", !filterOn.checked);
      document.getElementById("filter-commands").checked = !!cfg.filter?.commands;
      document.getElementById("hl-first").checked = !cfg.highlights?.noFirst;
      document.getElementById("hl-first-stream").checked = !!cfg.highlights?.firstStream;
      document.getElementById("hl-mentions").checked = !cfg.highlights?.noMentions;
      const st = await fetch("/api/alert-style", { cache: "no-store" }).then((r) => r.json()).catch(() => ({}));
      fillSounds(cfg.alerts, st.soundFiles);
      showImage(st.backgroundFile);
      showMedia(st.mediaFiles);
      document.getElementById("alert-pack-row").hidden = !st.pack;
      loadGoals();
      loadTwitch();
      markSaved();
      showView("settings");
    }
    // ---- Log in with Twitch (adds follows; chat works without it) ----
    const twitchBox = document.getElementById("twitch-login");
    let twitchPoll = 0, twitchChecks = 0;
    function renderTwitch(st) {
      twitchBox.textContent = "";
      const btn = (label, cls, onclick) => { const b = el("button", `btn small ${cls}`, label); b.type = "button"; b.onclick = onclick; return b; };
      if (st.pending) {
        const code = el("span", "twitch-code", st.pending.userCode);
        twitchBox.append(el("span", "hint small", "Approve this code on twitch.tv/activate (it just opened in your browser):"), code,
          btn("Cancel", "ghost", async () => { await fetch("/api/twitch/cancel", { method: "POST" }); loadTwitch(); }));
      } else if (st.loggedIn) {
        const follows = st.follows === "on" ? "Follow alerts are on." : st.follows || "Connecting follows…";
        twitchBox.append(el("span", "twitch-ok", `✓ Logged in as ${st.login}`), el("span", "hint small", follows),
          btn("Log out", "ghost", async () => { await fetch("/api/twitch/logout", { method: "POST" }); loadTwitch(); }));
      } else {
        twitchBox.append(btn("Log in with Twitch", "", async (e) => {
          e.target.disabled = true;
          const r = await fetch("/api/twitch/login", { method: "POST" }).catch(() => null);
          if (!r || !r.ok) { e.target.disabled = false; twitchBox.append(el("span", "hint small error", "Couldn't reach Twitch. Try again.")); return; }
          renderTwitch(await r.json());
          watchTwitch();
        }), el("span", "hint small", "Optional: adds follow alerts. Chat works without it."));
        if (st.error) twitchBox.append(el("span", "hint small error", st.error));
      }
    }
    async function loadTwitch() {
      const st = await fetch("/api/twitch", { cache: "no-store" }).then((r) => r.json()).catch(() => ({}));
      renderTwitch(st);
      return st;
    }
    // While a code waits for approval, and for a bit after (follows connect), keep checking.
    function watchTwitch() {
      clearInterval(twitchPoll);
      twitchChecks = 0;
      twitchPoll = setInterval(async () => {
        const st = await loadTwitch();
        if (!st.pending && ++twitchChecks > 5) clearInterval(twitchPoll);
      }, 2000);
    }

    // Changes only reach OBS on Save, though the preview updates as you go,
    // so say so whenever something changed.
    const unsavedNotes = document.querySelectorAll("[data-unsaved]");
    // Uploads and the goal count save straight away, so they don't count.
    const markUnsaved = (e) => {
      const t = e.target.closest("input, select, textarea");
      if (t && t.type !== "file" && !t.readOnly && !t.matches("[data-current]")) unsavedNotes.forEach((n) => (n.hidden = false));
    };
    function markSaved() { unsavedNotes.forEach((n) => (n.hidden = true)); }
    const filterOn = document.getElementById("filter-on");
    const filterOpts = document.querySelector(".filter-opts");
    filterOn.addEventListener("change", () => filterOpts.classList.toggle("off", !filterOn.checked));
    document.getElementById("overlay-keep").addEventListener("change", (e) => {
      document.querySelector('[name="overlay.fade"]').disabled = e.target.checked;
    });
    settings.addEventListener("input", markUnsaved);
    const evColor = document.getElementById("ev-color");
    evColor.addEventListener("input", () => applyEventColor(evColor.value));
    document.getElementById("ev-color-reset").onclick = () => {
      evColor.value = evColor.dataset.default; applyEventColor(""); markUnsaved();
    };
    settings.addEventListener("change", markUnsaved);
    function closeSettings() { showView("feed"); loadEventColor().then(refreshFeed); } // drop an unsaved color preview
    settingsBtn.onclick = () => (view === "settings" ? closeSettings() : openSettings());
    helpBtn.onclick = () => showView(view === "help" ? "feed" : "help");
    const runSetup = document.getElementById("run-setup");
    runSetup.onclick = async () => {
      const ok = await fetch("/api/setup/open", { method: "POST" }).then((r) => r.ok).catch(() => false);
      runSetup.textContent = ok ? "Opened in your browser ✓" : "Open http://127.0.0.1:" + location.port + "/setup";
      setTimeout(() => (runSetup.textContent = "Run setup"), 4000);
    };
    help.querySelectorAll("[data-open-settings]").forEach((b) => (b.onclick = openSettings));
    help.querySelectorAll("[data-close-help]").forEach((b) => (b.onclick = () => showView("feed")));
    document.getElementById("cancel").onclick = closeSettings;
    document.getElementById("copy-overlay").onclick = () => {
      overlayUrl.select();
      navigator.clipboard?.writeText(overlayUrl.value).catch(() => document.execCommand("copy"));
    };
    document.getElementById("copy-highlight").onclick = () => {
      highlightUrl.select();
      navigator.clipboard?.writeText(highlightUrl.value).catch(() => document.execCommand("copy"));
    };
    document.getElementById("copy-alerts").onclick = () => {
      alertsUrl.select();
      navigator.clipboard?.writeText(alertsUrl.value).catch(() => document.execCommand("copy"));
    };
    // ---- screens: copy rows ----
    for (const row of document.querySelectorAll("#screens .copy-row")) {
      const url = row.querySelector("[data-url]");
      url.value = location.origin + url.dataset.url;
      row.querySelector("[data-copy]").onclick = () => {
        url.select();
        navigator.clipboard?.writeText(url.value).catch(() => document.execCommand("copy"));
      };
    }

    // ---- goals: progress is set right away; titles/targets save with Save ----
    const goalSets = [...document.querySelectorAll("#goals .goal-set")];
    async function loadGoals() {
      const all = await fetch("/api/goals", { cache: "no-store" }).then((r) => r.json()).catch(() => ({}));
      for (const set of goalSets) {
        const g = all[set.dataset.goal];
        if (g) set.querySelector("[data-current]").value = g.current;
      }
    }
    for (const set of goalSets) {
      const type = set.dataset.goal;
      const url = set.querySelector("[data-url]");
      const cur = set.querySelector("[data-current]");
      url.value = `${location.origin}/goal?type=${type}`;
      set.querySelector("[data-copy]").onclick = () => {
        url.select();
        navigator.clipboard?.writeText(url.value).catch(() => document.execCommand("copy"));
      };
      const put = async (v, btn) => {
        const ok = v >= 0 && await fetch(`/api/goals/${type}`, {
          method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ current: v }),
        }).then((r) => r.ok).catch(() => false);
        const was = btn.textContent;
        btn.textContent = ok ? "✓" : "Failed";
        setTimeout(() => (btn.textContent = was), 1500);
        if (ok) cur.value = v;
      };
      set.querySelector("[data-set]").onclick = (e) => put(parseFloat(cur.value.replace(",", ".")) || 0, e.target);
      set.querySelector("[data-reset]").onclick = (e) => put(0, e.target);
    }

    // ---- alert colors: form <-> live preview ----
    const styleBox = document.getElementById("alert-style");
    const field = (k) => document.querySelector(`[name="alerts.${k}"]`);
    const nameOwn = document.getElementById("alert-name-own");
    const opacityVal = document.getElementById("alert-opacity-val");
    const sizeVal = document.getElementById("alert-size-val");
    const logoVal = document.getElementById("alert-logo-val");
    const widthVal = document.getElementById("alert-width-val");
    const imgFit = document.getElementById("alert-img-fit");
    const imgStatus = document.getElementById("alert-img-status");
    let bgFile = 0;
    let mediaFiles = {};
    const layoutSel = document.getElementById("alert-layout");
    const boxOn = document.getElementById("alert-box");
    const animOn = document.getElementById("alert-anim");
    const mediaSizeVal = document.getElementById("alert-media-size-val");
    const preview = document.getElementById("alert-preview");
    const sample = { platform: "twitch", user: "aimgod_99", color: "#ff4500", amount: "$5.00",
      parts: [{ type: "text", text: "keep the CS2 grind going!" }] };
    function formStyle() {
      return { accent: field("accent").value, background: field("background").value, amount: field("amount").value,
        text: field("text").value, name: nameOwn.checked ? "" : field("name").value,
        opacity: parseInt(field("opacity").value, 10), size: parseInt(field("size").value, 10),
        logo: parseInt(field("logo").value, 10), width: parseInt(field("width").value, 10),
        imageFit: imgFit.value, backgroundFile: bgFile, layout: layoutSel.value, box: boxOn.checked, animate: animOn.checked,
        mediaSize: parseInt(field("mediaSize").value, 10), mediaFiles };
    }
    function updatePreview() {
      const st = applyAlertStyle(preview, formStyle(), PREVIEW_SCALE);
      field("name").disabled = nameOwn.checked;
      opacityVal.textContent = st.opacity + "%";
      sizeVal.textContent = st.size + " px";
      logoVal.textContent = st.logo ? st.logo + "%" : "Hidden";
      widthVal.textContent = st.width ? st.width + " px" : "Fit the source";
      imgFit.disabled = !bgFile;
      document.getElementById("alert-img-remove").disabled = !bgFile;
      mediaSizeVal.textContent = st.mediaSize + " px";
      const card = alertCard(sample, st, "donation");
      card.classList.add("in");
      preview.replaceChildren(card);
    }
    function fillAlertForm(saved) {
      const st = alertStyle(saved);
      for (const k of ["accent", "background", "amount", "text", "opacity", "size", "logo", "width", "mediaSize"]) field(k).value = st[k];
      imgFit.value = st.imageFit;
      layoutSel.value = st.layout;
      boxOn.checked = st.box;
      animOn.checked = st.animate;
      nameOwn.checked = !st.name;
      field("name").value = st.name || "#ffffff";
      updatePreview();
    }
    styleBox.addEventListener("input", updatePreview);
    document.getElementById("alert-media-style").addEventListener("input", updatePreview);
    imgFit.onchange = updatePreview;
    layoutSel.onchange = updatePreview;

    // ---- alert images/GIFs, one per type (saved as soon as they're uploaded) ----
    const mediaRows = [...document.querySelectorAll("#alert-media .sound-row")];
    function showMedia(files) {
      mediaFiles = files || {};
      for (const row of mediaRows) {
        const ev = row.dataset.event, label = row.querySelector("[data-file]");
        label.classList.remove("err");
        label.textContent = mediaFiles[ev] ? (mediaFiles[ev].video ? "Video uploaded ✓" : "Image uploaded ✓")
          : ev === "all" ? "None: just the text" : "Uses the one for every alert";
        row.querySelector("[data-remove]").disabled = !mediaFiles[ev];
      }
      updatePreview();
    }
    const packBtn = document.getElementById("alert-pack");
    packBtn.onclick = async () => {
      const status = document.getElementById("alert-pack-status");
      const res = await fetch("/api/alert-pack", { method: "POST" }).catch(() => null);
      if (!res || !res.ok) {
        status.textContent = res ? (await res.text()).trim() : "Couldn't load the pack";
        return;
      }
      const st = await fetch("/api/alert-style", { cache: "no-store" }).then((r) => r.json()).catch(() => ({}));
      showMedia(st.mediaFiles);
      status.textContent = "EZ overlay pack loaded ✓";
    };
    for (const row of mediaRows) {
      const ev = row.dataset.event;
      const picker = row.querySelector("input[type=file]");
      const label = row.querySelector("[data-file]");
      row.querySelector("[data-upload]").onclick = () => picker.click();
      picker.onchange = async () => {
        const f = picker.files[0];
        picker.value = "";
        if (!f) return;
        label.classList.remove("err");
        label.textContent = "Uploading " + f.name + "…";
        const res = await fetch(`/api/alert-media/${ev}`, { method: "POST", body: f }).catch(() => null);
        if (res && res.ok) {
          showMedia({ ...mediaFiles, [ev]: { mod: Date.now(), video: /^video\//.test(f.type) } });
          label.textContent = f.name + " ✓";
        } else {
          label.classList.add("err");
          label.textContent = res ? (await res.text()).trim() : "Upload failed";
        }
      };
      row.querySelector("[data-remove]").onclick = async () => {
        const res = await fetch(`/api/alert-media/${ev}`, { method: "DELETE" }).catch(() => null);
        if (res && res.ok) {
          const next = { ...mediaFiles };
          delete next[ev];
          showMedia(next);
        }
      };
    }
    // The picture is saved (and shown in OBS) as soon as it's uploaded or removed.
    function showImage(file, msg, err) {
      bgFile = file || 0;
      imgStatus.classList.toggle("err", !!err);
      imgStatus.textContent = msg || (bgFile ? "Picture uploaded ✓" : "No picture: just the background color");
      updatePreview();
    }
    const imgPicker = document.getElementById("alert-img-file");
    document.getElementById("alert-img-upload").onclick = () => imgPicker.click();
    imgPicker.onchange = async () => {
      const f = imgPicker.files[0];
      imgPicker.value = "";
      if (!f) return;
      imgStatus.classList.remove("err");
      imgStatus.textContent = "Uploading " + f.name + "…";
      const res = await fetch("/api/alert-image", { method: "POST", body: f }).catch(() => null);
      if (res && res.ok) showImage(Date.now(), f.name + " ✓");
      else showImage(bgFile, res ? (await res.text()).trim() : "Upload failed", true);
    };
    document.getElementById("alert-img-remove").onclick = async () => {
      const res = await fetch("/api/alert-image", { method: "DELETE" }).catch(() => null);
      if (res && res.ok) showImage(0);
    };
    document.getElementById("alert-reset").onclick = () => fillAlertForm(null);
    fillAlertForm(null);

    // ---- alert sounds ----
    const soundRows = [...document.querySelectorAll("#alert-sounds .sound-row")];
    function soundModes() {
      const out = {};
      for (const row of soundRows) out[row.dataset.event] = row.querySelector("[data-sound]").value;
      return out;
    }
    function fillSounds(saved, files) {
      for (const row of soundRows) {
        const ev = row.dataset.event;
        row.querySelector("[data-sound]").value = (saved && saved.sounds && saved.sounds[ev]) || "chime";
        const label = row.querySelector("[data-file]");
        label.classList.remove("err");
        label.textContent = files && files[ev] ? "Custom sound uploaded ✓" : "No custom sound yet";
      }
    }
    for (const row of soundRows) {
      const ev = row.dataset.event;
      const picker = row.querySelector("input[type=file]");
      const label = row.querySelector("[data-file]");
      row.querySelector("[data-upload]").onclick = () => picker.click();
      picker.onchange = async () => {
        const f = picker.files[0];
        picker.value = "";
        if (!f) return;
        label.classList.remove("err");
        label.textContent = "Uploading " + f.name + "…";
        const res = await fetch(`/api/sounds/${ev}`, { method: "POST", body: f }).catch(() => null);
        if (res && res.ok) {
          row.querySelector("[data-sound]").value = "custom";
          label.textContent = f.name + " ✓ (click Save to keep this choice)";
        } else {
          label.classList.add("err");
          label.textContent = res ? (await res.text()).trim() : "Upload failed";
        }
      };
      const testBtn = row.querySelector("[data-test]");
      testBtn.onclick = async () => {
        const ok = (await saveAll()) &&
          (await fetch(`/api/test-alert?event=${ev}`, { method: "POST" }).then((r) => r.ok).catch(() => false));
        testBtn.textContent = ok ? "Sent ✓" : "Failed";
        setTimeout(() => (testBtn.textContent = "Test"), 2000);
      };
    }

    const testBtn = document.getElementById("test-alert");
    testBtn.onclick = async () => {
      const ok = await fetch("/api/test-alert", { method: "POST" }).then((r) => r.ok).catch(() => false);
      testBtn.textContent = ok ? "Sent ✓" : "Failed";
      setTimeout(() => (testBtn.textContent = "Test alert"), 2000);
    };
    async function saveAll() {
      const cfg = {};
      inputs.forEach((i) => {
        const v = i.value.trim();
        if (/^alerts\.(opacity|size|logo|width|mediaSize)$/.test(i.name)) set(cfg, i.name, parseInt(v, 10));
        else if (i.name === "overlay.eventColor") set(cfg, i.name, v.toLowerCase() === i.dataset.default ? "" : v);
        else if (i.name === "overlay.fade") set(cfg, i.name, v === "" ? null : Math.max(1, parseInt(v, 10) || 30));
        else if (i.name === "overlay.size") set(cfg, i.name, Math.min(96, Math.max(0, parseInt(v, 10) || 0)));
        else if (/^screens\.\w+\.minutes$/.test(i.name)) set(cfg, i.name, v === "" ? null : Math.max(0, parseInt(v, 10) || 0));
        else if (/^goals\.\w+\.target$/.test(i.name)) set(cfg, i.name, Math.max(0, parseFloat(v.replace(",", ".")) || 0));
        else if (i.name === "alerts.name") set(cfg, i.name, nameOwn.checked ? "" : v);
        else set(cfg, i.name, i.name === "kick.chatroomId" ? (parseInt(v, 10) || 0) : v);
      });
      set(cfg, "alerts.sounds", soundModes());
      set(cfg, "alerts.imageFit", imgFit.value);
      set(cfg, "alerts.layout", layoutSel.value);
      set(cfg, "alerts.box", boxOn.checked);
      set(cfg, "alerts.animate", animOn.checked);
      set(cfg, "screens.socials", document.getElementById("screen-socials").checked);
      set(cfg, "screens.reactions", document.getElementById("screen-reactions").checked);
      set(cfg, "overlay.keep", document.getElementById("overlay-keep").checked);
      set(cfg, "overlay.noIcons", !document.getElementById("overlay-icons").checked);
      set(cfg, "overlay.noBadges", !document.getElementById("overlay-badges").checked);
      set(cfg, "filter.off", !filterOn.checked);
      set(cfg, "filter.bots", [...document.querySelectorAll("[data-bot]:checked")].map((b) => b.dataset.bot));
      set(cfg, "filter.commands", document.getElementById("filter-commands").checked);
      set(cfg, "highlights.noFirst", !document.getElementById("hl-first").checked);
      set(cfg, "highlights.firstStream", document.getElementById("hl-first-stream").checked);
      set(cfg, "highlights.noMentions", !document.getElementById("hl-mentions").checked);
      const res = await fetch("/api/config", {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(cfg),
      }).catch(() => null);
      const ok = !!(res && res.ok);
      if (ok) markSaved();
      return ok;
    }
    document.getElementById("save").onclick = async () => {
      if (await saveAll()) closeSettings();
      else alert("Couldn't save settings.");
    };

    setTimeout(showEmpty, 400);
  }

  // ------------------------------------------------------------------ overlay
  function overlay() {
    const q = new URLSearchParams(location.search);
    // Seconds before a message fades (0 = never: chat just scrolls). The dock's
    // setting wins over the URL's ?fade= once it's been saved.
    const urlFade = parseFloat(q.get("fade") ?? "30");
    let fade = urlFade;
    const urlSize = parseInt(q.get("size") || "", 10);
    const feed = document.getElementById("feed");
    // Text size, background, icons and badges (⚙ → Overlay; the dock's text
    // size wins over ?size=), and hide bots and !commands already on screen.
    const loadFade = () => loadEventColor().then((o) => {
      if (!o || o.fade === undefined) return;
      fade = o.fade == null ? urlFade : o.fade;
      const look = o.look || {};
      const size = look.size || urlSize;
      if (size > 0) document.documentElement.style.setProperty("--size", size + "px");
      else document.documentElement.style.removeProperty("--size");
      const b = document.body.classList;
      for (const st of ["faint", "none"]) b.toggle(`style-${st}`, look.style === st);
      b.toggle("no-icons", look.icons === false);
      b.toggle("no-badges", look.badges === false);
      for (const row of feed.children) if (row.msg && hiddenMsg(row.msg, false)) row.remove();
    });
    loadFade();
    const only = (q.get("platforms") || "").split(",").map((s) => s.trim()).filter(Boolean);
    const seen = new Set();
    const startedAt = Date.now();

    // Fade out messages older than the current setting (checked each second, so
    // a change in the dock applies to messages already on screen).
    setInterval(() => {
      if (!(fade > 0)) return;
      const now = Date.now();
      for (const row of feed.children) {
        if (!row.classList.contains("gone") && now - row._born > fade * 1000) {
          row.classList.add("gone");
          setTimeout(() => row.remove(), 800);
        }
      }
    }, 1000);

    connect((ev) => {
      if (ev.type === "settings") { loadFade(); return; }
      if (ev.type !== "message") return;
      const m = ev.message;
      if (only.length && !only.includes(m.platform)) return;
      // Skip replayed history on (re)load so old chat doesn't flash on stream.
      if (Date.now() - startedAt < 1500 && new Date(m.time).getTime() < startedAt - 5000) return;
      const key = `${m.platform}:${m.id}`;
      if (m.id && seen.has(key)) return;
      if (m.id) seen.add(key);
      if (hiddenMsg(m, false)) return;
      const row = renderMessage(m);
      row.msg = m;
      row._born = Date.now();
      feed.append(row);
      while (feed.childElementCount > 40) feed.firstElementChild.remove();
    });
  }


  // EZ Chat's own sounds (web/sfx), besides the chime.
  const BUILTIN_SOUNDS = ["levelup", "coin", "fanfare", "whoosh", "pop", "sparkle"];

  // ------------------------------------------------------------------ alert style
  const ALERT_DEFAULTS = { accent: "#fbc50d", background: "#0e0e0e", opacity: 92, name: "", amount: "#fbc50d", text: "#f4f4f4",
    size: 26, logo: 100, width: 0, imageFit: "cover", backgroundFile: 0,
    layout: "above", mediaSize: 200, box: true, animate: true, mediaFiles: {} };
  const ALERT_RANGES = { opacity: [0, 100], size: [12, 120], logo: [0, 250], width: [0, 3840], mediaSize: [40, 1080] };
  const LAYOUTS = ["above", "beside", "below", "over"];
  const FITS = { cover: "cover", contain: "contain", stretch: "100% 100%" };
  const HEX = /^#[0-9a-f]{6}$/i;
  const PREVIEW_SCALE = 0.55;
  function rgba(hex, a) {
    const n = parseInt(hex.slice(1), 16);
    return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${a})`;
  }
  function alertStyle(st) {
    const out = { ...ALERT_DEFAULTS };
    for (const k of ["accent", "background", "name", "amount", "text"]) if (HEX.test(st?.[k] || "")) out[k] = st[k];
    for (const [k, [lo, hi]] of Object.entries(ALERT_RANGES)) {
      const v = Number(st?.[k]);
      if (st?.[k] != null && st[k] !== "" && v >= lo && v <= hi) out[k] = v;
    }
    if (FITS[st?.imageFit]) out.imageFit = st.imageFit;
    if (LAYOUTS.includes(st?.layout)) out.layout = st.layout;
    if (st?.box === false) out.box = false;
    if (st?.animate === false) out.animate = false;
    if (st?.mediaFiles && typeof st.mediaFiles === "object") out.mediaFiles = st.mediaFiles;
    if (Number(st?.backgroundFile) > 0) out.backgroundFile = Number(st.backgroundFile);
    return out;
  }
  // Puts a style on an element as the CSS variables the .alert rules read.
  // scale shrinks sizes for the small preview in settings.
  function applyAlertStyle(target, st, scale = 1) {
    const s = alertStyle(st);
    target.style.setProperty("--alert-size", s.size * scale + "px");
    target.style.setProperty("--alert-logo", s.logo / 100);
    target.style.setProperty("--alert-maxw", s.width ? s.width * scale + "px" : "100%");
    target.style.setProperty("--alert-img", s.backgroundFile ? `url("/alert-image?v=${s.backgroundFile}")` : "none");
    target.style.setProperty("--alert-fit", FITS[s.imageFit]);
    target.style.setProperty("--alert-media", s.mediaSize * scale + "px");
    target.style.setProperty("--alert-accent", s.accent);
    target.style.setProperty("--alert-glow", rgba(s.accent, 0.15));
    target.style.setProperty("--alert-glow2", rgba(s.accent, 0.35));
    target.style.setProperty("--alert-bg", rgba(s.background, s.opacity / 100));
    target.style.setProperty("--alert-amount", s.amount);
    target.style.setProperty("--alert-text", s.text);
    return s;
  }

  // The image/GIF/video for an alert type: its own, else the "all" one.
  function alertMedia(st, type) {
    const f = (st.mediaFiles || {})[type] ? type : (st.mediaFiles || {}).all ? "all" : "";
    if (!f) return null;
    return { url: `/alert-media/${f}?v=${st.mediaFiles[f].mod}`, video: !!st.mediaFiles[f].video };
  }

  // st is an alertStyle(); type picks the alert's image.
  function alertCard(m, st, type) {
    const p = PLATFORMS[m.platform] || { letter: "?", name: m.platform };
    const media = alertMedia(st, type);
    let cls = `alert p-${m.platform}`;
    if (st.logo === 0) cls += " no-logo";
    if (!st.box) cls += " no-box";
    if (st.animate) cls += " anim";
    if (media) cls += ` has-media layout-${st.layout}`;
    const box = el("div", cls);
    const nameOverride = st.name;
    const logo = el("span", `pill ${m.platform}`, p.letter);
    logo.title = p.name;
    const head = el("div", "alert-head");
    const user = el("span", "user", m.user || "Someone");
    user.style.color = nameOverride || nameColor(m);
    head.append(user);
    if (m.amount) head.append(el("span", "amount", m.amount));
    const body = el("div", "alert-body");
    body.append(head);
    const text = el("div", "alert-text");
    for (const part of m.parts || []) {
      if (part.type === "emote" && part.url && safeEmote(part.url)) {
        const img = el("img", "emote");
        img.src = part.url;
        img.alt = part.text || "";
        text.append(img);
      } else {
        text.append(document.createTextNode(part.text || ""));
      }
    }
    if (text.childNodes.length) body.append(text);
    const main = el("div", "alert-main");
    main.append(logo, body);
    if (media) {
      const wrap = el("div", "alert-media");
      const v = el(media.video ? "video" : "img");
      if (media.video) Object.assign(v, { autoplay: true, muted: true, loop: true, playsInline: true });
      else v.alt = "";
      v.src = media.url;
      wrap.append(v);
      box.append(wrap);
    }
    box.append(main);
    return box;
  }

  // ------------------------------------------------------------------ alerts
  // One pop-up at a time for subs, gifts, bits, Super Chats, rants and other
  // money events from every platform. Only new events: the server sends a
  // "live" marker after replaying history, so reloading OBS doesn't replay alerts.
  function alerts() {
    const q = new URLSearchParams(location.search);
    const seconds = Math.max(2, parseFloat(q.get("duration") ?? "7") || 7);
    const volume = Math.min(1, Math.max(0, parseFloat(q.get("volume") ?? "0.5")));
    const sound = q.get("sound") !== "0" && volume > 0;
    const only = (q.get("platforms") || "").split(",").map((s) => s.trim()).filter(Boolean);
    const stage = document.getElementById("stage");
    const queue = [];
    const seen = new Set();
    let live = false;
    let showing = false;
    let audio = null;
    let style = alertStyle(null);
    function loadStyle() {
      fetch("/api/alert-style", { cache: "no-store" }).then((r) => r.json())
        .then((st) => { style = { ...applyAlertStyle(document.documentElement, st), sounds: st.sounds, soundFiles: st.soundFiles }; })
        .catch(() => {});
    }
    loadStyle();

    function chime() {
      try {
        audio = audio || new (window.AudioContext || window.webkitAudioContext)();
        const t = audio.currentTime;
        [[784, 0], [1047, 0.12], [1319, 0.24]].forEach(([f, d]) => {
          const o = audio.createOscillator(), g = audio.createGain();
          o.type = "triangle";
          o.frequency.value = f;
          g.gain.setValueAtTime(0, t + d);
          g.gain.linearRampToValueAtTime(volume * 0.35, t + d + 0.02);
          g.gain.exponentialRampToValueAtTime(0.0001, t + d + 0.6);
          o.connect(g).connect(audio.destination);
          o.start(t + d);
          o.stop(t + d + 0.65);
        });
      } catch (_) { /* no audio: show the alert anyway */ }
    }

    // Each alert type plays its own sound: the chime, an uploaded file, or nothing.
    function playSound(type) {
      if (!sound) return;
      const mode = (style.sounds && style.sounds[type]) || "chime";
      if (mode === "none") return;
      if (BUILTIN_SOUNDS.includes(mode)) {
        const a = new Audio(`/sfx/${mode}.ogg`);
        a.volume = volume;
        a.play().catch(chime);
        return;
      }
      const file = style.soundFiles && style.soundFiles[type];
      if (mode === "custom" && file) {
        const a = new Audio(`/sounds/${type}?v=${file}`);
        a.volume = volume;
        a.play().catch(chime);
        return;
      }
      chime();
    }

    function next() {
      if (showing || !queue.length) return;
      showing = true;
      const m = queue.shift();
      const type = m.alert || (m.kind === "donation" ? "donation" : "sub");
      const box = alertCard(m, style, type);
      stage.append(box);
      requestAnimationFrame(() => box.classList.add("in"));
      playSound(type);
      setTimeout(() => {
        box.classList.remove("in");
        box.classList.add("out");
        setTimeout(() => { box.remove(); showing = false; next(); }, 600);
      }, seconds * 1000);
    }

    function add(m) {
      if (only.length && !only.includes(m.platform)) return;
      const key = `${m.platform}:${m.id}`;
      if (m.id && seen.has(key)) return;
      if (m.id) seen.add(key);
      queue.push(m);
      next();
    }

    const es = connect((ev) => {
      if (ev.type === "live") { live = true; return; }
      if (ev.type === "settings") { loadStyle(); return; }
      if (ev.type === "test-alert" && ev.message) { add(ev.message); return; }
      if (ev.type !== "message" || !live) return;
      const m = ev.message;
      if (m.alert && m.alert !== "none") add(m);
    });
    // A reconnect replays history again before its own "live" marker.
    es.addEventListener("open", () => { live = false; });
  }

  // ------------------------------------------------------------------ highlight
  // The chat message picked in the dock, shown on stream in the alert style.
  function highlight() {
    const q = new URLSearchParams(location.search);
    const hideAfter = Math.max(0, parseFloat(q.get("hide") ?? "0") || 0);
    const stage = document.getElementById("stage");
    let style = alertStyle(null);
    let current = null, timer = 0;
    function loadStyle() {
      fetch("/api/alert-style", { cache: "no-store" }).then((r) => r.json())
        .then((st) => { style = applyAlertStyle(document.documentElement, { ...st, mediaFiles: {} }); })
        .catch(() => {});
    }
    loadStyle();
    function hide() {
      const box = current;
      current = null;
      if (!box) return;
      box.classList.remove("in");
      box.classList.add("out");
      setTimeout(() => box.remove(), 600);
    }
    function show(m) {
      clearTimeout(timer);
      hide();
      if (!m) return;
      const box = alertCard(m, style, "none");
      box.classList.add("chat-highlight");
      stage.append(box);
      requestAnimationFrame(() => requestAnimationFrame(() => box.classList.add("in")));
      current = box;
      if (hideAfter > 0) timer = setTimeout(hide, hideAfter * 1000);
    }
    connect((ev) => {
      if (ev.type === "settings") loadStyle();
      if (ev.type === "highlight") show(ev.message);
    });
  }

  // ------------------------------------------------------------------ goal
  // A sub or donation goal bar, counted from every platform, in the alert colors.
  function goal() {
    const q = new URLSearchParams(location.search);
    const type = q.get("type") === "donations" ? "donations" : "subs";
    const stage = document.getElementById("stage");
    const bar = el("div", "goal-bar anim");
    const head = el("div", "goal-head");
    const title = el("span", "goal-title");
    const count = el("span", "goal-count");
    head.append(title, count);
    const track = el("div", "goal-track");
    const fill = el("div", "goal-fill");
    track.append(fill);
    bar.append(head, track);
    stage.append(bar);
    const fmt = (v) => type === "donations"
      ? "$" + (Number.isInteger(v) ? v : v.toFixed(2))
      : String(Math.round(v));
    let done = null;
    function load() {
      fetch("/api/goals", { cache: "no-store" }).then((r) => r.json()).then((all) => {
        const g = all[type];
        if (!g) return;
        title.textContent = g.title;
        count.textContent = `${fmt(g.current)} / ${fmt(g.target)}`;
        const pct = Math.min(100, (g.current / g.target) * 100 || 0);
        fill.style.width = pct + "%";
        const reached = g.current >= g.target;
        // Celebrate once when the goal is reached (not when the page loads already full).
        if (reached && done === false) {
          bar.classList.remove("reached");
          void bar.offsetWidth;
          bar.classList.add("reached");
        }
        bar.classList.toggle("full", reached);
        done = reached;
      }).catch(() => {});
    }
    function loadStyle() {
      fetch("/api/alert-style", { cache: "no-store" }).then((r) => r.json())
        .then((st) => {
          const s = applyAlertStyle(document.documentElement, st);
          bar.classList.toggle("anim", s.animate);
        })
        .catch(() => {});
    }
    loadStyle();
    load();
    connect((ev) => {
      if (ev.type === "settings") { loadStyle(); load(); }
      if (ev.type === "goals") load();
    });
  }

  // ------------------------------------------------------------------ screens
  // Full-screen Starting Soon / BRB / Ending pages (and a plain EZ background)
  // for the ready-made scenes. The countdown starts when OBS shows the scene
  // (the browser source restarts when its scene goes live).
  // Fills .screen-bg with one of the animated styles (screens.go lists them).
  function drawBackground(bg, style) {
    if (bg.dataset.style === style) return;
    bg.dataset.style = style;
    bg.textContent = "";
    const r = (a, b) => a + Math.random() * (b - a);
    const add = (cls) => { const d = el("div", cls); bg.append(d); return d; };
    const dots = (parent, n, css) => { for (let i = 0; i < n; i++) { const b = document.createElement("b"); b.style.cssText = css(i); parent.append(b); } };
    const dust = (n) => dots(add("bg-dust"), n, () => {
      const s = r(.15, .45);
      return `left:${r(0, 100)}vw;width:${s}vw;height:${s}vw;animation-duration:${r(9, 20)}s;animation-delay:-${r(0, 20)}s;--dx:${r(-6, 6)}vw`;
    });
    if (style !== "plain") add("bg-glow");
    if (style === "arena") { add("bg-floor").append(el("div")); add("bg-horizon"); dust(28); }
    if (style === "speed") {
      add("bg-hatch"); add("bg-slab");
      dots(add("bg-streaks"), 14, () => `top:${r(5, 95)}%;height:${r(.12, .35)}vw;opacity:${r(.2, .6)};animation-duration:${r(1.6, 4.5)}s;animation-delay:-${r(0, 5)}s`);
    }
    if (style === "aurora") { add("bg-ribbon"); add("bg-ribbon r2"); add("bg-ribbon r3"); dust(40); }
    if (style === "hex") {
      add("bg-hex");
      dots(add("bg-cells"), 26, () => `left:${Math.round(r(0, 28)) * 3.4}vw;top:${Math.round(r(0, 14)) * 3.9}vw;animation-duration:${r(4, 8)}s;animation-delay:-${r(0, 6)}s`);
      add("bg-scan");
    }
    if (style === "eq") {
      dots(add("bg-eq"), 48, (i) => `--h:${(r(.3, 1) * (1 - Math.abs(i - 24) / 30)).toFixed(2)};animation-duration:${r(.35, .9)}s;animation-delay:-${r(0, 1)}s`);
      dust(16);
    }
    add("bg-flash");
    add("bg-vig");
  }

  // A flash and a burst of sparks; bigger for donations and raids.
  function burst(bg, big) {
    const flash = bg.querySelector(".bg-flash");
    if (flash) { flash.classList.remove("go"); void flash.offsetWidth; flash.classList.add("go"); }
    const b = el("div", "bg-burst");
    const n = big ? 70 : 40, reach = big ? 55 : 38;
    for (let i = 0; i < n; i++) {
      const d = document.createElement("b"), a = Math.random() * Math.PI * 2, dist = reach * (.35 + Math.random() * .65), s = .2 + Math.random() * .5;
      d.style.cssText = `width:${s}vw;height:${s}vw;--x:${(Math.cos(a) * dist).toFixed(1)}vw;--y:${(Math.sin(a) * dist * .6).toFixed(1)}vw;--t:${(1.2 + Math.random() * 1.3).toFixed(2)}s`;
      b.append(d);
    }
    bg.insertBefore(b, bg.querySelector(".bg-vig"));
    setTimeout(() => b.remove(), 2800);
  }

  function screen() {
    const q = new URLSearchParams(location.search);
    const type = ["starting", "brb", "ending", "bg"].includes(q.get("type")) ? q.get("type") : "starting";
    document.body.classList.add("screen-" + type);
    const stage = document.getElementById("screen");
    const bg = document.querySelector(".screen-bg");
    const started = Date.now();
    let timer = 0, reactions = true, live = false;
    function render(all) {
      stage.textContent = "";
      // ?style= picks a background just for this source, over the setting.
      drawBackground(bg, q.get("style") || all[type]?.background || "aurora");
      reactions = all.reactions !== false;
      if (type === "bg") return;
      const sc = all[type] || {};
      const box = el("div", "screen-box");
      if (all.top) stage.append(el("div", "screen-site", all.top));
      const mark = el("img", "screen-mark");
      mark.src = "ez-mark.png";
      mark.alt = "EZ";
      box.append(mark, el("h1", "screen-title", sc.title || ""));
      if (sc.subtitle) box.append(el("p", "screen-sub", sc.subtitle));
      const count = el("div", "screen-count");
      box.append(count);
      clearInterval(timer);
      const total = (sc.minutes || 0) * 60;
      const tick = () => {
        if (!total) { count.hidden = true; return; }
        const left = Math.max(0, Math.ceil(total - (Date.now() - started) / 1000));
        const mm = String(Math.floor(left / 60)).padStart(2, "0"), ss = String(left % 60).padStart(2, "0");
        count.textContent = "";
        if (left > 0) count.append(el("span", "screen-count-label", type === "brb" ? "Back in" : "Live in"), el("b", null, `${mm}:${ss}`));
        else count.append(el("b", "soon", type === "brb" ? "Back any second…" : "Starting any second…"));
      };
      tick();
      timer = setInterval(tick, 250);
      if ((all.socials || []).length || all.extra) {
        const row = el("div", "screen-socials");
        for (const s of all.socials || []) {
          const chip = el("span", "screen-social");
          chip.append(el("span", `pill ${s.platform}`), el("span", null, s.handle));
          row.append(chip);
        }
        if (all.extra) row.append(el("span", "screen-social extra", all.extra));
        box.append(row);
      }
      stage.append(box);
    }
    function load() {
      fetch("/api/screens", { cache: "no-store" }).then((r) => r.json()).then(render).catch(() => {});
      fetch("/api/alert-style", { cache: "no-store" }).then((r) => r.json())
        .then((st) => applyAlertStyle(document.documentElement, st)).catch(() => {});
    }
    load();
    const big = (m) => /donation|bits|superchat|rant|gift|raid|host/.test(`${m.alert} ${m.kind}`);
    const es = connect((ev) => {
      if (ev.type === "settings") { load(); return; }
      if (ev.type === "live") { live = true; return; }
      if (!reactions) return;
      if (ev.type === "test-alert" && ev.message) burst(bg, big(ev.message));
      else if (ev.type === "message" && live && ev.message?.alert && ev.message.alert !== "none") burst(bg, big(ev.message));
    });
    // A reconnect replays history before its own "live" marker.
    es.addEventListener("open", () => { live = false; });
  }

  // ------------------------------------------------------------------ frame
  // A webcam border in the alert colors. Put it over the webcam, same size.
  function frame() {
    const load = () => fetch("/api/alert-style", { cache: "no-store" }).then((r) => r.json())
      .then((st) => applyAlertStyle(document.documentElement, st)).catch(() => {});
    load();
    connect((ev) => { if (ev.type === "settings") load(); });
  }

  // ------------------------------------------------------------------ tracker
  // EZ Events (/tracker): every follow, sub, gift, donation and raid, kept
  // across restarts. New ones stay highlighted until you tick them off.
  function tracker() {
    const list = document.getElementById("tr-list");
    const newBadge = document.getElementById("tr-new");
    const onlyNew = document.getElementById("tr-only-new");
    const filters = document.getElementById("tr-filters");
    const viewersBox = document.getElementById("tr-viewers");
    const viewersTotal = document.getElementById("tr-viewers-total");
    checkEdition();
    const WORDS = { sub: "Sub", gift: "Gift", donation: "Donation", raid: "Raid", follow: "Follow" };
    const FILTERS = {
      all: () => true,
      subs: (m) => m.alert === "sub" || m.alert === "gift",
      follows: (m) => m.alert === "follow",
      donations: (m) => m.alert === "donation",
      raids: (m) => m.alert === "raid",
    };
    let items = [];
    let filter = localStorage.getItem("ezEventsFilter") || "all";
    if (!FILTERS[filter]) filter = "all";
    onlyNew.checked = localStorage.getItem("ezEventsOnlyNew") === "1";

    const post = (path, body) => fetch(path, { method: "POST", headers: { "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined }).then((r) => r.ok).catch(() => false);
    const shown = () => items.filter((m) => FILTERS[filter](m) && (!onlyNew.checked || !m.seen));
    function dayLabel(d) {
      const day = (x) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
      const diff = Math.round((day(new Date()) - day(d)) / 86400000);
      if (diff === 0) return "Today";
      if (diff === 1) return "Yesterday";
      return d.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric" });
    }

    function render() {
      for (const b of filters.querySelectorAll("button")) b.classList.toggle("active", b.dataset.f === filter);
      const unseen = items.filter((m) => !m.seen).length;
      newBadge.hidden = !unseen;
      newBadge.textContent = `${unseen} new`;
      document.title = unseen ? `(${unseen}) EZ Events` : "EZ Events";
      const rows = shown();
      list.textContent = "";
      if (!rows.length) {
        list.append(el("div", "empty small", items.length
          ? (onlyNew.checked ? "You're all caught up." : "Nothing of this kind yet.")
          : "Follows, subs, gifts, donations and raids from every platform show up here, and stay until you clear them."));
        return;
      }
      let lastDay = "";
      for (const m of rows) {
        const t = new Date(m.time);
        const label = dayLabel(t);
        if (label !== lastDay) { list.append(el("div", "tr-day", label)); lastDay = label; }
        const row = el("div", `event tr-row e-${m.alert}${m.seen ? "" : " unseen"}`);
        const tick = el("button", "tr-tick", m.seen ? "✓" : "");
        tick.title = m.seen ? "Seen. Click to mark as new" : "Mark as seen";
        tick.onclick = () => { m.seen = !m.seen; render(); post("/api/events/seen", { seq: m.seq, seen: m.seen }); };
        const p = PLATFORMS[m.platform] || { letter: "?", name: m.platform };
        const pill = el("span", `pill ${m.platform}`, p.letter);
        pill.title = p.name;
        const body = el("div", "event-body");
        const top = el("div", "event-top");
        top.append(el("span", "event-kind", WORDS[m.alert] || m.alert), el("b", "user", m.user || "Someone"));
        if (m.amount) top.append(el("span", "amount", m.amount));
        body.append(top);
        const text = (m.parts || []).map((x) => x.text || "").join("").trim();
        if (text) body.append(el("div", "event-text", text));
        const when = el("span", "event-time", t.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" }));
        when.title = t.toLocaleString();
        const replay = el("button", "btn small full-only", "Replay");
        replay.title = "Show this alert on stream again";
        replay.onclick = async () => {
          const ok = await post(`/api/events/${m.seq}/replay`);
          replay.textContent = ok ? "Sent ✓" : "Failed";
          setTimeout(() => (replay.textContent = "Replay"), 1500);
        };
        row.append(tick, pill, body, when, replay);
        list.append(row);
      }
    }

    async function load() {
      const r = await fetch("/api/events", { cache: "no-store" }).then((x) => x.json()).catch(() => null);
      if (!r) return;
      items = r.events || [];
      renderViewers(r.viewers || {});
      render();
    }
    function renderViewers(v) {
      const keys = Object.keys(PLATFORMS).filter((k) => v[k] != null);
      viewersBox.hidden = !keys.length;
      viewersTotal.textContent = keys.reduce((t, k) => t + v[k], 0).toLocaleString();
      viewersBox.title = keys.length ? "Watching now: " + keys.map((k) => `${PLATFORMS[k].name} ${v[k].toLocaleString()}`).join(" · ") : "";
    }

    filters.onclick = (e) => {
      const b = e.target.closest("button");
      if (!b) return;
      filter = b.dataset.f;
      localStorage.setItem("ezEventsFilter", filter);
      render();
    };
    onlyNew.onchange = () => { localStorage.setItem("ezEventsOnlyNew", onlyNew.checked ? "1" : "0"); render(); };
    document.getElementById("tr-seen-all").onclick = () => { items.forEach((m) => (m.seen = true)); render(); post("/api/events/seen", { all: true, seen: true }); };
    document.getElementById("tr-clear").onclick = () => {
      if (confirm("Clear every event from the list? This can't be undone.")) post("/api/events/clear").then(load);
    };
    const copyBtn = document.getElementById("tr-copy");
    copyBtn.onclick = async () => {
      const names = [...new Set(shown().map((m) => m.user).filter(Boolean))].join(", ");
      let ok = false;
      try { await navigator.clipboard.writeText(names); ok = true; } catch (_) {
        // OBS's browser docks may not allow the clipboard API: fall back to a hidden text box.
        const ta = el("textarea");
        ta.value = names;
        document.body.append(ta);
        ta.select();
        ok = document.execCommand("copy");
        ta.remove();
      }
      copyBtn.textContent = !names ? "No names" : ok ? "Copied ✓" : "Couldn't copy";
      setTimeout(() => (copyBtn.textContent = "Copy names"), 1500);
    };

    const conn = connect((ev) => {
      if (ev.type === "events") load();
      else if (ev.type === "viewers") renderViewers(ev.viewers || {});
    });
    conn.addEventListener("open", load); // reconnected: catch up
    load();
    setInterval(render, 60000); // "Today" becomes "Yesterday" at midnight
  }

  window.EZChat = { dock, overlay, alerts, highlight, goal, screen, frame, tracker };
})();
