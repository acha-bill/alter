"""Pose sheets + masters -> atlases, stills, portraits and baked palettes."""
import json, math, sys
from pathlib import Path
import numpy as np
from PIL import Image
from frames import clean, cut, place, register
from palette import recolour

ART = Path(__file__).resolve().parent.parent
OUT = ART.parent / "apps/web/public/art/avatars"
CFG = json.loads((ART / "avatars.config.json").read_text())
SIZE, BASE = CFG["canvas"], round(CFG["canvas"] * CFG["baseline"])
KEYS = ["idle-open", "idle-blink", "talk-a", "talk-b", "walk-1", "walk-2", "walk-3", "walk-4",
        "greet-a", "greet-b", "celebrate", "rest"]
STEPS = [f"step-{i}" for i in range(1, 9)]


def keys(cfg):
    """Frames packed for this avatar. An 8-frame walk sheet replaces the 4 walk poses."""
    return KEYS[:4] + STEPS + KEYS[8:] if "walk_sheet" in cfg else KEYS


def load(name, floor=24):
    return clean(np.array(Image.open(ART / "originals" / f"{name}.webp").convert("RGBA")), floor)


def save(arr, path, q=86):
    path.parent.mkdir(parents=True, exist_ok=True)
    Image.fromarray(arr).save(path, "WEBP", quality=q, alpha_quality=95, method=4)


def poses(cfg):
    parts = cut(load(cfg["sheet"]))
    scale = cfg["height"] / parts[0][0].shape[0]
    lift = cfg.get("lift", 0)
    out, report = [], []
    for i, (f, x, b) in enumerate(parts):
        walk = 4 <= i < 8
        ref = 4 if walk else 0
        align = cfg.get("walk_align" if walk else "align", "feet")
        base = BASE - lift - (cfg.get("walk_lift", 0) if walk else 0)
        guess = SIZE / 2 - f.shape[1] * scale / 2
        dx, s, drop, d = 0, 1.0, 0, 0
        if align == "free":
            # Floating figures keep the vertical position they have in their cell.
            drop = (b - parts[ref][2]) * scale
        if i != ref and i != 11:
            d, s, dx = register(out[ref], f, SIZE, BASE, scale, base + drop, guess, cfg.get("match", (0.08, 0.6)),
                                (0.98, 0.99, 1.0, 1.01, 1.02), span=140)
        if i == ref and "shift" in cfg:
            dx = cfg["shift"]
        im, cropped = place(f, SIZE, scale * s, guess + dx, base + drop)
        if cropped:
            print(f"  WARNING {cfg['sheet']} {KEYS[i]} leaves the canvas", file=sys.stderr)
        out.append(im)
        report.append((KEYS[i], round(float(d), 1), s, dx))
    if "walk_sheet" in cfg:
        out[4:8] = steps(cfg, out[4], report)
    return out, report


def steps(cfg, ref, report):
    """Cut the 4x2 walk sheet. The first frame is matched to the pose sheet's walk-1
    so the avatar keeps its size; the others are matched to that first frame."""
    parts = cut(load(cfg["walk_sheet"], cfg.get("walk_floor", 24)), 4, 2)
    b = bbox(ref)
    scale = (b[3] - b[1]) / parts[0][0].shape[0]
    out = []
    for i, (f, _, _) in enumerate(parts):
        k = scale if i == 0 else scale0
        guess = SIZE / 2 - f.shape[1] * k / 2
        spread = [x / 100 for x in (range(90, 111) if i == 0 else range(98, 103))]
        d, s, dx = register(out[0] if i else ref, f, SIZE, BASE, k, BASE, guess,
                            cfg.get("walk_match", (0.08, 0.6)), spread, span=140)
        if i == 0:
            scale0 = k * s
        im, cropped = place(f, SIZE, k * s, guess + dx, BASE)
        if cropped:
            print(f"  WARNING {cfg['walk_sheet']} step {i + 1} leaves the canvas", file=sys.stderr)
        out.append(im)
        report.append((STEPS[i], round(float(d), 1), round(k * s / scale, 3), dx))
    return out


def bbox(a):
    ys, xs = np.where(a[..., 3] > 0)
    return xs.min(), ys.min(), xs.max() + 1, ys.max() + 1


def pack(frames, max_w):
    order = sorted(range(len(frames)), key=lambda i: -(frames[i][1][3] - frames[i][1][1]))
    x = y = row = w = 0
    pos = {}
    for i in order:
        b = frames[i][1]
        fw, fh = b[2] - b[0], b[3] - b[1]
        if x + fw + 2 > max_w:
            x, y, row = 0, y + row + 2, 0
        pos[i] = (x + 1, y + 1)
        x += fw + 2
        row = max(row, fh)
        w = max(w, x)
    return pos, w, y + row + 2


def sequences(cfg):
    """Animation = list of (pose, lift in px). Lifts reuse the same pixels, so they are free."""
    hov = cfg.get("hover", 0)
    if hov:
        idle = [("idle-open", round(hov * math.sin(2 * math.pi * i / 24))) for i in range(24)]
        idle[-2] = ("idle-blink", idle[-2][1])
    else:
        idle = [("idle-open", 0)] * 30
        idle[-1] = idle[18] = ("idle-blink", 0)
    g = [KEYS[i] for i in cfg.get("greet", [8, 9])]
    bob = 0 if cfg.get("walk_align") == "free" else 7
    walk = [("walk-1", 0), ("walk-2", bob), ("walk-3", 0), ("walk-4", bob)]
    if "walk_sheet" in cfg:
        walk = [(s, 0) for s in STEPS]
    if "walk_order" in cfg:
        walk = [walk[i - 1] for i in cfg["walk_order"]]
    if hov:
        walk = [(p, round(hov * math.sin(2 * math.pi * i / len(walk)))) for i, (p, _) in enumerate(walk)]
    hop = [0, 0, 22, 40, 48, 40, 22, 0, 0]
    out = {
        "idle": (idle, 8), "walk": (walk, 10 if "walk_sheet" in cfg else 6),
        "talk": ([(p, 0) for p in ("talk-a", "talk-b", "talk-a", "idle-open", "talk-b", "talk-a", "talk-b", "idle-open")], 6),
        "greet": ([(p, 0) for p in (g[0], g[1]) * 3], 4),
        "celebrate": ([("celebrate", h) for h in hop], 14),
        "rest": ([("rest", 0)], 1),
    }
    return {k: (seq, cfg.get("fps", {}).get(k, fps)) for k, (seq, fps) in out.items()}


def atlas(ims, cfg, folder, name, k):
    size = round(SIZE * k)
    small = [np.array(Image.fromarray(a)) for a in ims] if k == 1 else [
        place(a, size, k, 0, size)[0] for a in ims]
    fr = [(a, bbox(a)) for a in small]
    pos, w, h = pack(fr, 2040 * k)
    sheet = np.zeros((h, w, 4), np.uint8)
    for i, (a, b) in enumerate(fr):
        x, y = pos[i]
        sheet[y:y + b[3] - b[1], x:x + b[2] - b[0]] = a[b[1]:b[3], b[0]:b[2]]
    frames, anims = {}, {}
    for anim, (seq, fps) in sequences(cfg).items():
        names = []
        for pose, up in seq:
            i = keys(cfg).index(pose)
            b, (x, y) = fr[i][1], pos[i]
            fname = pose if not up else f"{pose}@{up}"
            names.append(fname)
            r = lambda x, y, w, h: {"x": int(x), "y": int(y), "w": int(w), "h": int(h)}
            frames[fname] = {
                "frame": r(x, y, b[2] - b[0], b[3] - b[1]), "rotated": False, "trimmed": True,
                "spriteSourceSize": r(b[0], b[1] - round(up * k), b[2] - b[0], b[3] - b[1]),
                "sourceSize": {"w": int(size), "h": int(size)}, "anchor": {"x": 0.5, "y": CFG["baseline"]}}
        anims[anim] = (names, fps)
    data = {"frames": frames, "animations": {a: n for a, (n, _) in anims.items()},
            "meta": {"image": f"{name}.webp", "format": "RGBA8888", "size": {"w": int(w), "h": int(h)}, "scale": str(k)}}
    (OUT / folder).mkdir(parents=True, exist_ok=True)
    (OUT / folder / f"{name}.json").write_text(json.dumps(data, separators=(",", ":")))
    return sheet, anims


def stills(aid, cfg):
    m = load(f"{aid}-master")
    x0, y0, x1, y1 = bbox(m)
    crop = Image.fromarray(m[y0:y1, x0:x1])
    k = min(1, 1024 / max(crop.size))
    still = place(np.array(crop), 1100, k, (1100 - crop.width * k) / 2, 1062)[0]
    bx = bbox(still)
    still = still[max(0, bx[1] - 12):bx[3] + 12, max(0, bx[0] - 12):bx[2] + 12]
    cx, cy, side = cfg["portrait"]
    w, h = x1 - x0, y1 - y0
    s = round(side * max(w, h))
    px, py = round(x0 + cx * w - s / 2), round(y0 + cy * h - s / 2)
    pad = np.zeros((s, s, 4), np.uint8)
    H, W = m.shape[:2]
    a, b, c, d = max(0, px), max(0, py), min(W, px + s), min(H, py + s)
    pad[b - py:d - py, a - px:c - px] = m[b:d, a:c]
    portrait = place(pad, 512, 512 / s, 0, 512)[0]
    return still, portrait


def build(aid, palettes, default):
    cfg = CFG["avatars"][aid]
    ims, report = poses(cfg)
    still, portrait = stills(aid, cfg)
    big, anims = atlas(ims, cfg, aid, "atlas", 1)
    small, _ = atlas(ims, cfg, aid, "atlas-small", 0.5)
    url = f"/art/avatars/{aid}"

    def write(folder, base_url, fn, data):
        dims = {}
        for n, im, q, tall in (("atlas", big, 84, cfg["height"]), ("atlas-small", small, 82, cfg["height"] / 2),
                               ("still", still, 86, still.shape[0]),
                               ("portrait", portrait, 86, 512 / cfg["portrait"][2])):
            save(fn(im, tall), OUT / folder / f"{n}.webp", q)
            dims[n] = {"src": f"{base_url}/{n}.webp", "width": im.shape[1], "height": im.shape[0]}
        return {
            "portrait": dims["portrait"], "still": dims["still"],
            "atlas": {"image": dims["atlas"]["src"], "data": f"{url}/atlas.json"},
            "atlasSmall": {"image": dims["atlas-small"]["src"], "data": f"{url}/atlas-small.json"}}

    entry = write(aid, url, lambda a, _: a, True)
    entry["animations"] = {a: {"frames": n, "fps": f, "loop": True} for a, (n, f) in anims.items()}
    entry["anchor"] = {"x": 0.5, "y": CFG["baseline"]}
    entry["accents"] = {}
    for p in palettes:
        if p["id"] == default:
            entry["accents"][p["id"]] = {k: entry[k] for k in ("portrait", "still", "atlas", "atlasSmall")}
        else:
            fn = recolour(aid, next(q for q in palettes if q["id"] == default), p)
            if fn:
                entry["accents"][p["id"]] = write(f"{aid}/{p['id']}", f"{url}/{p['id']}", fn, False)
    return entry, report
