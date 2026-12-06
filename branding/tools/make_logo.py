import sys
from PIL import Image, ImageDraw, ImageFont
import numpy as np

src, outdir = sys.argv[1], sys.argv[2]
# Optional 3rd arg: the brand plugin's icon folder (ezgg-live-brand/data/icons)
icondir = sys.argv[3] if len(sys.argv) > 3 else None
a = np.array(Image.open(src).convert("RGBA"))
op = a[..., 3] > 0
yel = op & (a[..., 0] > 200) & (a[..., 2] < 100)
# Keep the E (grey, left) and the Z (yellow); drop the "GG"
keep = yel.copy()
keep[:, :2000] |= op[:, :2000]
ez = a.copy(); ez[~keep] = 0
ez_img = Image.fromarray(ez)
ez_img = ez_img.crop(ez_img.getbbox())           # EZ mark only
GREY = (174, 174, 174, 255)

def live_text(cap_h):
    f = ImageFont.truetype("/usr/share/fonts/opentype/inter/Inter-BlackItalic.otf", 100)
    b = f.getbbox("LIVE")
    size = int(100 * cap_h / (b[3] - b[1]))
    f = ImageFont.truetype("/usr/share/fonts/opentype/inter/Inter-BlackItalic.otf", size)
    b = f.getbbox("LIVE")
    t = Image.new("RGBA", (b[2] - b[0] + 20, b[3] - b[1] + 20), (0, 0, 0, 0))
    ImageDraw.Draw(t).text((10 - b[0], 10 - b[1]), "LIVE", font=f, fill=GREY)
    return t.crop(t.getbbox())

# --- Wide logo: EZ + LIVE placed where GG sat (bottom-aligned, ~53% of mark height)
W, H = ez_img.size
live = live_text(int(H * 0.53))
gap = int(H * 0.06)
overlap = int(W * 0.12)                           # tuck under the Z's slant like GG does
wide = Image.new("RGBA", (W + live.width + gap - overlap, H), (0, 0, 0, 0))
wide.alpha_composite(ez_img, (0, 0))
wide.alpha_composite(live, (W + gap - overlap, H - live.height - int(H * 0.005)))
wide = wide.crop(wide.getbbox())
wide.save(f"{outdir}/ezgg-live-logo.png")

# --- Square icon frames
def frame(size, with_live):
    c = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    pad = max(1, round(size * 0.04))
    if with_live:
        mark_h = int(size * 0.58)
        m = ez_img.resize((min(size - 2 * pad, int(W * mark_h / H)), mark_h), Image.LANCZOS)
        lv = live_text(400)
        lw = size - 2 * pad
        lv = lv.resize((lw, int(lv.height * lw / lv.width)), Image.LANCZOS)
        total = m.height + int(size * 0.06) + lv.height
        y = (size - total) // 2
        c.alpha_composite(m, ((size - m.width) // 2, y))
        c.alpha_composite(lv, ((size - lv.width) // 2, y + m.height + int(size * 0.06)))
    else:
        # Small sizes: dark rounded tile so the mark reads on light and dark taskbars
        ss = size * 8
        t = Image.new("RGBA", (ss, ss), (0, 0, 0, 0))
        ImageDraw.Draw(t).rounded_rectangle([0, 0, ss - 1, ss - 1], radius=int(ss * 0.22), fill=(20, 20, 24, 255))
        w = int(ss * 0.96)
        m = ez_img.resize((w, int(H * w / W)), Image.LANCZOS)
        t.alpha_composite(m, ((ss - w) // 2, (ss - m.height) // 2))
        c = t.resize((size, size), Image.LANCZOS)
    return c

sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
frames = [frame(s, s >= 48) for s in sizes]
frames[-1].save(f"{outdir}/ezgg-live.ico", format="ICO",
                sizes=[(s, s) for s in sizes], append_images=frames[:-1])
frames[-1].save(f"{outdir}/ezgg-live-icon-256.png")

# --- Tray icons for the brand plugin: the dark tile at every size (no LIVE text,
# it's too small to read in the tray), plus a status badge like OBS's own tray icons.
def badge(img, kind):
    s = img.width * 8
    big = img.resize((s, s), Image.LANCZOS)
    d = ImageDraw.Draw(big)
    r = int(s * 0.19)
    cx, cy = s - r - int(s * 0.04), s - r - int(s * 0.04)
    ring = int(s * 0.05)
    d.ellipse([cx - r - ring, cy - r - ring, cx + r + ring, cy + r + ring], fill=(20, 20, 24, 255))
    if kind == "live":
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(232, 52, 44, 255))
    else:
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(253, 206, 20, 255))
        bw, bh = int(r * 0.42), int(r * 1.1)
        for dx in (-int(r * 0.33), int(r * 0.33)):
            d.rectangle([cx + dx - bw // 2, cy - bh // 2, cx + dx + bw // 2, cy + bh // 2], fill=(20, 20, 24, 255))
    return big.resize((img.width, img.width), Image.LANCZOS)

if icondir:
    import os
    os.makedirs(icondir, exist_ok=True)
    for s, fr in zip(sizes, frames):
        fr.save(f"{icondir}/app-{s}.png")
        tile = frame(s, False)
        tile.save(f"{icondir}/tray-{s}.png")
        badge(tile, "live").save(f"{icondir}/tray-live-{s}.png")
        badge(tile, "paused").save(f"{icondir}/tray-paused-{s}.png")

# preview sheet (dark + light background)
sheet = Image.new("RGBA", (900, 420), (0, 0, 0, 0))
preview = sys.argv[4] if len(sys.argv) > 4 else "/tmp/preview.png"
for i, bg in enumerate([(32, 32, 32, 255), (243, 243, 243, 255)]):
    row = Image.new("RGBA", (900, 210), bg)
    x = 10
    for s, fr in zip(sizes, frames):
        if s > 128: continue
        row.alpha_composite(fr, (x, (210 - s) // 2)); x += s + 14
    lw = wide.resize((900 - x - 10, int(wide.height * (900 - x - 10) / wide.width)), Image.LANCZOS)
    row.alpha_composite(lw, (x, (210 - lw.height) // 2))
    sheet.alpha_composite(row, (0, i * 210))
sheet.save(preview)
