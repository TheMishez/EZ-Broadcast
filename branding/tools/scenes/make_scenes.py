#!/usr/bin/env python3
"""Writes the EZGG Live scene collection (config/obs-studio/basic/scenes/EZGG_Live.json):
ready-made scenes with EZ Chat's screens, chat, alerts, goals and highlight already
placed, plus game capture, a webcam and desktop/mic audio.

    python3 branding/tools/scenes/make_scenes.py

Sources talk to EZ Chat on its default port (17770). The installer adds the EZ
stinger transitions to this file after install (see installer/ezgg-live.iss).
"""
import json
import os
import uuid

EZ = "http://127.0.0.1:17770"
OBS_VERSION = (33 << 24) | (0 << 16) | 3  # 33.0.3, so OBS skips old-file conversions
NS = uuid.UUID("6f1b6a52-6d0e-4f1a-9b77-0e2a6c11ee00")  # stable UUIDs: same names, same file

sources = []


def uid(name):
    return str(uuid.uuid5(NS, name))


def source(name, kind, settings, **extra):
    s = {
        "prev_ver": OBS_VERSION, "name": name, "uuid": uid(name), "id": kind, "versioned_id": kind,
        "settings": settings, "mixers": 255, "sync": 0, "flags": 0, "volume": 1.0, "balance": 0.5,
        "enabled": True, "muted": False, "monitoring_type": 0, "private_settings": {},
    }
    s.update(extra)
    return s


def browser(name, path, w, h, *, restart=False, audio=False):
    settings = {"url": EZ + path, "width": w, "height": h, "css": "", "fps_custom": False,
                "restart_when_active": restart, "shutdown": False, "reroute_audio": audio}
    # Alerts play their sound in OBS's mixer, and you hear them too (monitor and output).
    extra = {"monitoring_type": 2} if audio else {}
    sources.append(source(name, "browser_source", settings, **extra))
    return name


game = "Game Capture"
sources.append(source(game, "game_capture", {"capture_mode": "any_fullscreen"}))
cam = "Webcam"
sources.append(source(cam, "dshow_input", {}))

starting = browser("EZ Starting Soon", "/screen?type=starting", 1920, 1080, restart=True)
brb = browser("EZ BRB", "/screen?type=brb", 1920, 1080, restart=True)
ending = browser("EZ Ending", "/screen?type=ending", 1920, 1080, restart=True)
background = browser("EZ Background", "/screen?type=bg", 1920, 1080)
alerts = browser("EZ Alerts", "/alerts", 800, 450, audio=True)
chat = browser("EZ Chat Overlay", "/overlay?fade=30", 420, 600)
highlight = browser("EZ Highlight", "/highlight", 900, 280)
sub_goal = browser("EZ Sub Goal", "/goal?type=subs", 560, 110)
don_goal = browser("EZ Donation Goal", "/goal?type=donations", 560, 110)
frame = browser("EZ Cam Frame", "/frame", 480, 270)
frame_big = browser("EZ Cam Frame (big)", "/frame", 1280, 720)


def scene(name, items):
    """items: (source, x, y, w, h), bottom to top."""
    out = []
    for i, (src, x, y, w, h) in enumerate(items, 1):
        out.append({
            "name": src, "source_uuid": uid(src), "visible": True, "locked": False, "rot": 0.0,
            "pos": {"x": float(x), "y": float(y)}, "scale": {"x": 1.0, "y": 1.0}, "align": 5,
            # Fit inside w x h keeping the aspect ratio, so any webcam or game size fits.
            "bounds_type": 2, "bounds_align": 0, "bounds_crop": False, "bounds": {"x": float(w), "y": float(h)},
            "crop_left": 0, "crop_top": 0, "crop_right": 0, "crop_bottom": 0,
            "id": i, "group_item_backup": False, "scale_filter": "disable", "blend_method": "default",
            "blend_type": "normal", "private_settings": {},
        })
    s = source(name, "scene", {"id_counter": len(items), "custom_size": False, "items": out})
    sources.insert(len([x for x in sources if x["id"] == "scene"]), s)


scene("Starting Soon", [(starting, 0, 0, 1920, 1080), (alerts, 560, 20, 800, 450)])
scene("Gameplay", [
    (game, 0, 0, 1920, 1080),
    (cam, 32, 778, 480, 270), (frame, 32, 778, 480, 270),
    (sub_goal, 32, 24, 560, 110),
    (chat, 1468, 420, 420, 600),
    (highlight, 510, 770, 900, 280),
    (alerts, 560, 20, 800, 450),
])
scene("Just Chatting", [
    (background, 0, 0, 1920, 1080),
    (cam, 64, 150, 1280, 720), (frame_big, 64, 150, 1280, 720),
    (sub_goal, 64, 910, 560, 110), (don_goal, 784, 910, 560, 110),
    (chat, 1436, 150, 420, 720),
    (highlight, 254, 590, 900, 280),
    (alerts, 560, 20, 800, 450),
])
scene("BRB", [(brb, 0, 0, 1920, 1080), (alerts, 560, 20, 800, 450)])
scene("Ending", [(ending, 0, 0, 1920, 1080), (alerts, 560, 20, 800, 450)])

collection = {
    "name": "EZGG Live",
    "current_scene": "Starting Soon",
    "current_program_scene": "Starting Soon",
    "current_transition": "Fade",
    "transition_duration": 300,
    "scene_order": [{"name": n} for n in ["Starting Soon", "Gameplay", "Just Chatting", "BRB", "Ending"]],
    "DesktopAudioDevice1": source("Desktop Audio", "wasapi_output_capture", {"device_id": "default"}),
    "AuxAudioDevice1": source("Mic/Aux", "wasapi_input_capture", {"device_id": "default"}),
    "sources": sources,
    "groups": [],
    "transitions": [],
    "quick_transitions": [],
    "saved_projectors": [],
    "modules": {},
}

root = os.path.join(os.path.dirname(__file__), "..", "..", "..")
out = os.path.join(root, "config", "obs-studio", "basic", "scenes", "EZGG_Live.json")
with open(out, "w", newline="\n") as f:
    json.dump(collection, f, indent=4)
    f.write("\n")
print("wrote", os.path.normpath(out))
