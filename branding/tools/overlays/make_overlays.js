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

// A whoosh for the stinger: noise swept up then down through a resonant filter,
// with a low thump when the screen is covered.
function whoosh(file, seconds, rate = 48000) {
  const n = Math.round(seconds * rate);
  const pcm = Buffer.alloc(n * 4);
  let seed = 1, lp = 0, bp = 0;
  const rnd = () => ((seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x3fffffff) - 1;
  for (let i = 0; i < n; i++) {
    const t = i / rate;
    const env = t < 0.5 ? Math.pow(t / 0.5, 2) : Math.exp(-(t - 0.5) * 5.5);
    const cutoff = 300 + 3500 * Math.sin(Math.PI * Math.min(1, t / 1.1));
    const f = 2 * Math.sin(Math.PI * cutoff / rate);
    const x = rnd();
    // state-variable filter (band-pass)
    lp += f * bp; const hp = x - lp - 0.35 * bp; bp += f * hp;
    let s = bp * env * 0.55;
    const tk = t - 0.52;
    if (tk > 0) s += 0.6 * Math.sin(2 * Math.PI * 55 * tk) * Math.exp(-tk * 9);
    s = Math.tanh(s * 1.2);
    // right channel a touch quieter for a little width
    const v = Math.max(-1, Math.min(1, s)) * 32767;
    pcm.writeInt16LE(v | 0, i * 4);
    pcm.writeInt16LE((0.85 * v) | 0, i * 4 + 2);
  }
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
  await p.evaluate(() => document.fonts.ready);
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

  const sd = path.join(tmp, "stinger");
  fs.mkdirSync(sd);
  const n = await frames(browser, "stinger.html", { width: 1920, height: 1080 }, 60, sd);
  whoosh(path.join(tmp, "whoosh.wav"), n / 60);
  encode(sd, 60, path.join(out, "stinger", "ez-stinger.webm"),
    ["-i", path.join(tmp, "whoosh.wav"), "-c:a", "libopus", "-b:a", "128k", "-shortest"]);
  console.log("stinger:", n, "frames");

  for (const ev of ["sub", "gift", "donation", "raid"]) {
    const d = path.join(tmp, ev);
    fs.mkdirSync(d);
    const count = await frames(browser, `alert.html?event=${ev}`, { width: 480, height: 410 }, 30, d);
    encode(d, 30, path.join(out, "alerts", `alert-${ev}.webm`));
    console.log(`alert-${ev}:`, count, "frames");
  }
  await browser.close();
  fs.rmSync(tmp, { recursive: true, force: true });
})();
