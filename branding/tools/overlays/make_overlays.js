// Builds the EZ overlay pack: the stinger transition and one animated alert per
// alert type, as transparent WebM (VP9 with alpha) files.
//
//   node branding/tools/overlays/make_overlays.js [outdir]     (default: overlays/)
//
// Needs Playwright with Chromium, ffmpeg with libvpx-vp9 and libopus, and the
// Inter font. The HTML pages next to this script draw each frame.
const { chromium } = require("playwright");
const { execFileSync } = require("child_process");
const fs = require("fs");
const os = require("os");
const path = require("path");

const here = __dirname;
const out = path.resolve(process.argv[2] || path.join(here, "../../../overlays"));

const RATE = 48000;
let seed = 1;
const rnd = () => ((seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x3fffffff) - 1;

// A swept noise "whoosh": noise through a band-pass whose center rises and falls
// over [from, to] seconds. Returns a function of time.
function sweep(from, to, peakHz, gain) {
  let lp = 0, bp = 0;
  return (t) => {
    if (t < from || t > to + 0.6) return 0;
    const k = (t - from) / (to - from);
    const env = k < 0.6 ? Math.pow(k / 0.6, 2) : Math.exp(-(k - 0.6) * (to - from) * 7);
    const f = 2 * Math.sin(Math.PI * (300 + peakHz * Math.sin(Math.PI * Math.min(1, k))) / RATE);
    lp += f * bp; const hp = rnd() - lp - 0.35 * bp; bp += f * hp;
    return bp * env * gain;
  };
}
const thump = (at, hz, gain) => (t) => (t < at ? 0 : gain * Math.sin(2 * Math.PI * hz * (t - at)) * Math.exp(-(t - at) * 9));

// Breaking glass: a bright noise burst plus many short high pings that scatter.
function glass(at) {
  let hpPrev = 0, xPrev = 0;
  const pings = [];
  for (let i = 0; i < 40; i++) pings.push({ t: at + 0.6 * Math.pow((rnd() + 1) / 2, 1.8), hz: 2400 + 5200 * (rnd() + 1) / 2, a: 0.04 + 0.08 * (rnd() + 1) / 2, d: 18 + 30 * (rnd() + 1) / 2 });
  return (t) => {
    let s = 0;
    if (t >= at) {
      const x = rnd(); hpPrev = 0.85 * (hpPrev + x - xPrev); xPrev = x; // high-pass
      s += hpPrev * 0.55 * Math.exp(-(t - at) * 11);
    }
    for (const p of pings) if (t >= p.t && t < p.t + 0.3) s += p.a * Math.sin(2 * Math.PI * p.hz * (t - p.t)) * Math.exp(-(t - p.t) * p.d);
    return s;
  };
}

function writeWav(file, seconds, parts) {
  const n = Math.round(seconds * RATE);
  const pcm = Buffer.alloc(n * 4);
  for (let i = 0; i < n; i++) {
    const t = i / RATE;
    let s = 0;
    for (const p of parts) s += p(t);
    s = Math.tanh(s * 1.2);
    const v = Math.max(-1, Math.min(1, s)) * 32767;
    pcm.writeInt16LE(v | 0, i * 4);
    pcm.writeInt16LE((0.85 * v) | 0, i * 4 + 2); // right a touch quieter, for a little width
  }
  const rate = RATE;
  const hdr = Buffer.alloc(44);
  hdr.write("RIFF", 0); hdr.writeUInt32LE(36 + pcm.length, 4); hdr.write("WAVE", 8);
  hdr.write("fmt ", 12); hdr.writeUInt32LE(16, 16); hdr.writeUInt16LE(1, 20); hdr.writeUInt16LE(2, 22);
  hdr.writeUInt32LE(rate, 24); hdr.writeUInt32LE(rate * 4, 28); hdr.writeUInt16LE(4, 32); hdr.writeUInt16LE(16, 34);
  hdr.write("data", 36); hdr.writeUInt32LE(pcm.length, 40);
  fs.writeFileSync(file, Buffer.concat([hdr, pcm]));
}

async function frames(browser, page, size, fps, dir) {
  const p = await browser.newPage({ viewport: size, deviceScaleFactor: 1 });
  await p.goto("file://" + path.join(here, page));
  await p.evaluate(() => Promise.all([document.fonts.ready, window.ready]));
  await p.waitForTimeout(300);
  const total = Math.round((await p.evaluate(() => window.DURATION)) * fps);
  for (let i = 0; i < total; i++) {
    await p.evaluate((t) => window.render(t), i / fps);
    await p.screenshot({ path: path.join(dir, `f${String(i).padStart(4, "0")}.png`), omitBackground: true });
  }
  await p.close();
  return total;
}

function encode(dir, fps, file, extra = []) {
  execFileSync("ffmpeg", ["-y", "-loglevel", "error", "-framerate", String(fps), "-i", path.join(dir, "f%04d.png"), ...extra,
    "-c:v", "libvpx-vp9", "-pix_fmt", "yuva420p", "-b:v", "0", "-crf", "32", "-row-mt", "1", "-auto-alt-ref", "0",
    "-metadata:s:v:0", "alpha_mode=1", file], { stdio: "inherit" });
}

(async () => {
  fs.mkdirSync(path.join(out, "stinger"), { recursive: true });
  fs.mkdirSync(path.join(out, "alerts"), { recursive: true });
  const browser = await chromium.launch();
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "ez-overlays-"));

  const stingers = [
    // The wipe: one whoosh, and a thump when the screen is covered.
    ["stinger.html", "ez-stinger", [sweep(0, 1.1, 3500, 0.55), thump(0.52, 55, 0.6)]],
    // The shatter: a whoosh as the panel rises, a knock as it cracks, then glass.
    ["shatter.html", "ez-shatter", [sweep(0, 0.45, 2600, 0.45), thump(0.42, 60, 0.45), thump(0.66, 90, 0.35), glass(0.8), thump(0.8, 50, 0.5)]],
  ];
  // ONLY=follow node make_overlays.js  rebuilds just that alert (skips the stingers).
  const only = process.env.ONLY;
  for (const [page, name, sound] of only ? [] : stingers) {
    const d = path.join(tmp, name);
    fs.mkdirSync(d);
    const n = await frames(browser, page, { width: 1920, height: 1080 }, 60, d);
    writeWav(path.join(tmp, name + ".wav"), n / 60, sound);
    encode(d, 60, path.join(out, "stinger", name + ".webm"),
      ["-i", path.join(tmp, name + ".wav"), "-c:a", "libopus", "-b:a", "128k", "-shortest"]);
    console.log(`${name}:`, n, "frames");
  }

  for (const ev of only ? [only] : ["sub", "gift", "donation", "raid", "follow"]) {
    const d = path.join(tmp, ev);
    fs.mkdirSync(d);
    const count = await frames(browser, `alert.html?event=${ev}`, { width: 480, height: 410 }, 30, d);
    encode(d, 30, path.join(out, "alerts", `alert-${ev}.webm`));
    console.log(`alert-${ev}:`, count, "frames");
  }
  await browser.close();
  fs.rmSync(tmp, { recursive: true, force: true });
})();
