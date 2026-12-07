"""Builds EZ Chat's built-in alert sounds (original, synthesized here, so free to ship).

    python branding/tools/sounds/make_sounds.py [outdir]   (default: ez-chat/web/sfx)

Needs numpy and ffmpeg with libvorbis. Each sound is drawn sample by sample,
given a short room reverb, normalized and saved as OGG Vorbis.
Everything is built from band-limited partials (nothing above 14 kHz), so
there's no aliasing fizz, and every sound fades in and out (no clicks).
"""
import os
import subprocess
import sys
import tempfile
import wave

import numpy as np

SR = 48000
rng = np.random.default_rng(7)
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, "..", "..", "..", "ez-chat", "web", "sfx")


def t_axis(sec):
    return np.arange(int(SR * sec)) / SR


def note(midi):
    return 440.0 * 2 ** ((midi - 69) / 12)


def env(n, a=0.005, d=0.4, curve=6.0):
    """Fast attack, exponential decay, over n samples."""
    t = np.arange(n) / SR
    e = np.sin(np.pi / 2 * np.minimum(t / a, 1.0)) ** 2 * np.exp(-curve * np.maximum(t - a, 0) / max(d, 1e-3))
    return e


# Bell partials (ratio to the note, level, how fast it dies relative to the body).
BELL = [(1.0, 1.0, 1.0), (2.0, 0.45, 1.6), (2.76, 0.30, 2.2), (4.07, 0.16, 3.0), (5.43, 0.08, 4.0)]
TOP = 14000.0  # nothing above this: no fizz, no aliasing


def bell(f, sec, bright=1.0, decay=1.2):
    """Additive bell: pure sine partials, each one band-limited and fading on its own."""
    t = t_axis(sec)
    out = np.zeros_like(t)
    for ratio, level, speed in BELL:
        fp = f * ratio
        if fp > TOP:
            continue
        lv = level * (bright if ratio > 1 else 1.0) * (1 - fp / TOP) ** 0.5  # soften partials near the top
        out += lv * np.sin(2 * np.pi * fp * t) * np.exp(-t * 5 * speed / decay)
    return out * np.sin(np.pi / 2 * np.minimum(t / 0.006, 1.0)) ** 2


def pluck(f, sec, decay=0.5):
    t = t_axis(sec)
    w = sum(np.sin(2 * np.pi * f * k * t) / k ** 1.6 * np.exp(-t * 3 * k) for k in range(1, 7) if f * k < TOP)
    return w * env(len(t), 0.005, decay, 6)


def brass(f, sec, swell=0.04):
    """Bright saw with a filter that opens on the attack, like a short horn stab."""
    t = t_axis(sec)
    vib = 1 + 0.0025 * np.sin(2 * np.pi * 5.5 * t) * np.minimum(t / 0.25, 1)
    saw = sum(np.sin(2 * np.pi * f * k * vib * t) / k * np.exp(-k * 0.18 * (1 - np.minimum(t / 0.12, 1)) - k * 0.06)
              for k in range(1, 14) if f * k < TOP)
    e = np.minimum(t / swell, 1.0) * np.exp(-2.2 * t / sec)
    r = 0.35 * sec  # smooth release so the chord fades instead of stopping
    e *= 0.5 * (1 + np.cos(np.pi * np.clip((t - (sec - r)) / r, 0, 1)))
    return saw * e


def lowpass(x, cutoff):
    """Gentle 2-pole low-pass (two one-poles in a row)."""
    a = np.exp(-2 * np.pi * cutoff / SR)
    for _ in range(2):
        y = np.empty_like(x)
        acc = 0.0
        for i, v in enumerate(x):
            acc = (1 - a) * v + a * acc
            y[i] = acc
        x = y
    return x


def soft_square(f, t):
    """Band-limited square (odd harmonics only, rolled off): the coin's chip tone, minus the grit."""
    return sum(np.sin(2 * np.pi * f * k * t) / k * (1 - f * k / TOP) for k in range(1, 40, 2) if f * k < TOP)


def sweep_noise(sec, f0, f1, q=0.25):
    """Noise through a resonant band-pass whose center glides from f0 to f1."""
    n = int(SR * sec)
    x = rng.standard_normal(n)
    fc = np.geomspace(f0, f1, n).clip(20, 7000)  # the filter is only stable well below SR/6
    y = np.zeros(n)
    low = band = 0.0
    for i in range(n):
        f = 2 * np.sin(np.pi * fc[i] / SR)
        high = x[i] - low - q * band
        band += f * high
        low += f * band
        y[i] = band
    return y / (np.abs(y).max() + 1e-9)


def thump(sec, f0=120, f1=42, decay=0.35):
    t = t_axis(sec)
    f = f1 + (f0 - f1) * np.exp(-t * 25)
    phase = 2 * np.pi * np.cumsum(f) / SR
    return np.sin(phase) * env(len(t), 0.005, decay, 5)


def place(buf, x, at, gain=1.0):
    i = int(at * SR)
    j = min(len(buf), i + len(x))
    buf[i:j] += x[: j - i] * gain


def reverb(x, mix=0.16, sec=1.2, predelay=0.012):
    """Convolve with a dark, smooth, exponentially decaying room."""
    n = int(SR * sec)
    t = np.arange(n) / SR
    ir = rng.standard_normal(n) * np.exp(-t * 6.5 / sec)
    ir = lowpass(ir, 3500)
    ir[: int(SR * predelay)] = 0
    size = len(x) + n
    wet = np.fft.irfft(np.fft.rfft(x, size) * np.fft.rfft(ir, size), size)
    dry = np.concatenate([x, np.zeros(n)])
    wet /= np.abs(wet).max() + 1e-9
    return dry * (1 - mix) + wet * mix * np.abs(x).max()


def finish(x):
    x = reverb(x)
    x -= x.mean()  # no DC offset
    # trim silence at the end, fade in/out so there's never a click, normalize to -1 dBFS
    keep = np.nonzero(np.abs(x) > 1e-3 * np.abs(x).max())[0]
    x = x[: keep[-1] + int(SR * 0.05)] if len(keep) else x
    x[: int(SR * 0.002)] *= np.linspace(0, 1, int(SR * 0.002))
    fade = min(len(x), int(SR * 0.15))
    x[-fade:] *= np.cos(np.linspace(0, np.pi / 2, fade)) ** 2
    return x / (np.abs(x).max() + 1e-9) * 10 ** (-1 / 20)


def level_up():
    buf = np.zeros(int(SR * 2.4))
    for i, m in enumerate([72, 76, 79, 84]):
        place(buf, bell(note(m), 1.6, 0.8, 0.9), i * 0.085, 0.55)
        place(buf, pluck(note(m - 12), 0.6, 0.35), i * 0.085, 0.25)
    for i, m in enumerate([88, 91, 96, 100, 103]):
        place(buf, bell(note(m), 1.0, 1.2, 0.6), 0.36 + i * 0.045, 0.18)
    return finish(lowpass(buf, 10000))


def coin():
    buf = np.zeros(int(SR * 1.4))
    t1, t2 = t_axis(0.11), t_axis(0.9)
    sq = soft_square
    first = sq(note(83), t1) * env(len(t1), 0.005, 0.2, 2)
    first[-int(SR * 0.025):] *= np.cos(np.linspace(0, np.pi / 2, int(SR * 0.025))) ** 2  # hand over, no click
    place(buf, first, 0, 0.35)
    place(buf, sq(note(88), t2) * env(len(t2), 0.005, 0.55, 6), 0.08, 0.35)
    place(buf, bell(note(100), 0.9, 1.0, 0.5), 0.08, 0.2)
    return finish(lowpass(buf, 8000))


def fanfare():
    buf = np.zeros(int(SR * 2.6))
    chord1, chord2 = [67, 71, 74], [72, 76, 79, 84]
    for m in chord1:
        place(buf, brass(note(m), 0.16, 0.012), 0.0, 0.3)
        place(buf, brass(note(m), 0.16, 0.012), 0.17, 0.3)
    for m in chord2:
        place(buf, brass(note(m), 1.5, 0.03), 0.36, 0.3)
    place(buf, thump(0.5, 110, 55, 0.3), 0.36, 0.5)
    for i, m in enumerate([96, 100, 103]):
        place(buf, bell(note(m), 1.0, 0.9, 0.7), 0.4 + i * 0.06, 0.12)
    return finish(lowpass(buf, 7000))


def whoosh_hit():
    buf = np.zeros(int(SR * 2.4))
    w = sweep_noise(0.55, 300, 5000, 0.35) * np.linspace(0, 1, int(SR * 0.55)) ** 2
    place(buf, w, 0.0, 0.5)
    place(buf, thump(1.0, 140, 38, 0.6), 0.52, 1.0)
    place(buf, sweep_noise(0.25, 6500, 1500, 0.6) * env(int(SR * 0.25), 0.005, 0.15, 5), 0.52, 0.35)
    for m in [60, 67, 72]:
        place(buf, brass(note(m), 1.2, 0.01), 0.52, 0.16)
    place(buf, bell(note(91), 1.2, 1.0, 0.9), 0.55, 0.15)
    return finish(lowpass(buf, 6000))


def pop():
    buf = np.zeros(int(SR * 1.2))
    for i, m in enumerate([76, 81, 88]):
        t = t_axis(0.16)
        f = note(m) * (1 + 0.9 * np.exp(-t * 60))
        p = np.sin(2 * np.pi * np.cumsum(f) / SR) * env(len(t), 0.005, 0.09, 5)
        place(buf, p, i * 0.075, 0.6)
    place(buf, bell(note(93), 0.8, 0.6, 0.5), 0.2, 0.18)
    return finish(buf)


def sparkle():
    buf = np.zeros(int(SR * 2.4))
    notes = [79, 84, 88, 91, 89, 93, 96, 98, 100]
    for i, m in enumerate(notes):
        place(buf, bell(note(m), 1.4, 1.1, 0.9), i * 0.05 + rng.uniform(0, 0.012), 0.22 * (1 - i * 0.05))
    return finish(lowpass(buf, 9000))


SOUNDS = {"levelup": level_up, "coin": coin, "fanfare": fanfare, "whoosh": whoosh_hit, "pop": pop, "sparkle": sparkle}

if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    for name, make in SOUNDS.items():
        x = make()
        pcm = (np.clip(x, -1, 1) * 32767).astype("<i2")
        with tempfile.TemporaryDirectory() as tmp:
            wav = os.path.join(tmp, name + ".wav")
            with wave.open(wav, "wb") as w:
                w.setnchannels(1)
                w.setsampwidth(2)
                w.setframerate(SR)
                w.writeframes(pcm.tobytes())
            out = os.path.join(OUT, name + ".ogg")
            subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-i", wav, "-c:a", "libvorbis", "-q:a", "8", out], check=True)
        print(f"{name}: {len(x) / SR:.2f}s -> {out}")
