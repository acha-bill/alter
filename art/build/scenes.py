"""Scenes, empty-state spots and app icons."""
from pathlib import Path
import numpy as np
from PIL import Image, ImageFilter
from frames import clean

ART = Path(__file__).resolve().parent.parent
PUB = ART.parent / "apps/web/public/art"
SCENES = {"northShore": ("world-a", (828, 1656, 2484)),
          "home": ("scene-home", (800, 1600, 2336)), "homePortrait": ("scene-home-portrait", (560, 1080, 1520)),
          "onboarding": ("scene-onboarding", (640, 1200, 1792)), "landing": ("scene-landing", (960, 1800, 2688))}
STAGE = {"home": {"x": 0.52, "y": 0.79}, "homePortrait": {"x": 0.5, "y": 0.76}}


def scenes():
    (PUB / "scenes").mkdir(parents=True, exist_ok=True)
    out = {}
    for k, (f, widths) in SCENES.items():
        im = Image.open(ART / "originals" / f"{f}.webp").convert("RGB")
        sizes = []
        for w in widths:
            h = round(im.height * w / im.width)
            im.resize((w, h), Image.LANCZOS).save(PUB / "scenes" / f"{k}-{w}.webp", quality=82, method=4)
            sizes.append({"src": f"/art/scenes/{k}-{w}.webp", "width": w, "height": h})
        out[k] = {**sizes[1], "sizes": sizes}
        if k in STAGE:
            out[k]["stage"] = STAGE[k]
    return out


def spots():
    (PUB / "spots").mkdir(parents=True, exist_ok=True)
    out = {}
    for k in ("no-discoveries", "no-chats", "offline"):
        a = clean(np.array(Image.open(ART / "originals" / f"spot-{k}.webp").convert("RGBA")))
        ys, xs = np.where(a[..., 3] > 0)
        im = Image.fromarray(a[ys.min():ys.max() + 1, xs.min():xs.max() + 1])
        side = round(max(im.size) * 1.04)
        sq = Image.new("RGBA", (side, side), (0, 0, 0, 0))
        sq.paste(im, ((side - im.width) // 2, side - im.height - round(side * 0.02)))
        side = min(side, 960)
        sq.convert("RGBa").resize((side, side), Image.LANCZOS).convert("RGBA").save(
            PUB / "spots" / f"{k}.webp", quality=88, alpha_quality=95, method=4)
        out[k] = {"src": f"/art/spots/{k}.webp", "width": side, "height": side}
    return out


def icons():
    (PUB / "icons").mkdir(parents=True, exist_ok=True)
    im = Image.open(ART / "originals" / "icon.webp").convert("RGB")
    n = im.width
    # Maskable: shrink the artwork into the safe circle and continue its gradient outwards.
    pad = round(n * 0.17)
    big = np.pad(np.asarray(im), ((pad, pad), (pad, pad), (0, 0)), mode="edge")
    soft = np.asarray(Image.fromarray(big).filter(ImageFilter.GaussianBlur(n * 0.05))).astype(np.float32)
    m = Image.new("L", (n + 2 * pad,) * 2, 0)
    e = round(n * 0.04)
    m.paste(255, (pad + e, pad + e, pad + n - e, pad + n - e))
    a = np.asarray(m.filter(ImageFilter.GaussianBlur(e / 2))).astype(np.float32)[..., None] / 255
    mask = Image.fromarray((big * a + soft * (1 - a)).round().astype(np.uint8))
    out = {}
    for key, src, px in (("192", im, 192), ("512", im, 512), ("maskable", mask, 512), ("apple", im, 180), ("favicon", im, 48)):
        src.resize((px, px), Image.LANCZOS).save(PUB / "icons" / f"{key}.png", optimize=True)
        out[key] = f"/art/icons/{key}.png"
    return out
