"""World original -> responsive sizes, full-resolution tiles, occluders, graph."""
import json
from pathlib import Path
import numpy as np
from PIL import Image, ImageDraw, ImageFilter

ART = Path(__file__).resolve().parent.parent
OUT = ART.parent / "apps/web/public/art/world"
TILE = 828


def plate(w, suffix):
    """Write one light version of the World: overview sizes and full-resolution tiles."""
    W, H = w["width"], w["height"]
    south = w["south"]
    src = w["night" if suffix else "source"]
    coast = south["night" if suffix else "day"]
    im = Image.new("RGB", (W, H))
    with Image.open(ART / "originals" / f"{src}.webp") as north, Image.open(ART / "originals" / f"{coast}.webp") as extension:
        if north.width != W or north.height < south["top"] or extension.size != (W, H - south["top"]):
            raise ValueError("World plates do not cover the path grid")
        im.paste(north, (0, 0))
        im.paste(extension, (0, south["top"]))
    a = np.asarray(im).astype(np.float32)
    edge = np.concatenate([a[:6].reshape(-1, 3), a[-6:].reshape(-1, 3), a[:, :6].reshape(-1, 3), a[:, -6:].reshape(-1, 3)])
    water = np.median(edge, 0)
    # The outer 48 px melt into one water colour, so the sea can continue past the image.
    yy, xx = np.ogrid[0:H, 0:W]
    edge_dist = np.minimum(np.minimum(xx, W - 1 - xx), np.minimum(yy, H - 1 - yy))
    t = np.clip(edge_dist.astype(np.float32) / 48, 0, 1)
    t = (t * t * (3 - 2 * t))[..., None]
    im = Image.fromarray((a * t + water * (1 - t)).round().astype(np.uint8))
    sizes, items = [], []
    for n in (828, 1656, 2484):
        h = round(H * n / W)
        im.resize((n, h), Image.LANCZOS).save(OUT / f"world{suffix}-{n}.webp", quality=82, method=4)
        sizes.append({"src": f"/art/world/world{suffix}-{n}.webp", "width": n, "height": h})
    for r in range(-(-H // TILE)):
        for c in range(-(-W // TILE)):
            box = (c * TILE, r * TILE, min(W, (c + 1) * TILE), min(H, (r + 1) * TILE))
            im.crop(box).save(OUT / f"tile{suffix}-{c}-{r}.webp", quality=85, method=4)
            items.append({"src": f"/art/world/tile{suffix}-{c}-{r}.webp", "column": c, "row": r,
                          "x": box[0], "y": box[1], "width": box[2] - box[0], "height": box[3] - box[1]})
    return im, {"sizes": sizes, "tiles": {"size": TILE, "columns": -(-W // TILE), "rows": -(-H // TILE), "items": items},
                "water": "#%02x%02x%02x" % tuple(int(round(v)) for v in water)}


def build():
    w = json.loads((ART / "world.json").read_text())
    OUT.mkdir(parents=True, exist_ok=True)
    im, day = plate(w, "")
    dark, night = plate(w, "-night")
    W, H = im.size
    fx = lambda v: round(v / W, 5)
    fy = lambda v: round(v / H, 5)
    pt = lambda p: {"x": fx(p[0]), "y": fy(p[1])}
    nodes = {k: pt(v) for k, v in w["nodes"].items()}
    paths = []
    for s, e, mid in w["edges"]:
        prev = s
        for i, p in enumerate(mid):
            nid = f"{s}--{e}-{i + 1}"
            nodes[nid] = pt(p)
            paths.append([prev, nid])
            prev = nid
        paths.append([prev, e])
    seen, todo = set(), ["plaza_s"]
    while todo:
        n = todo.pop()
        if n in seen:
            continue
        seen.add(n)
        todo += [b if a == n else a for a, b in paths if n in (a, b)]
    if seen != set(nodes):
        raise SystemExit(f"unreachable path nodes: {set(nodes) - seen}")
    districts = {d["id"]: {**pt(d["anchor"]), "label": pt(d["label"]), "entry": d["node"],
                           "bounds": {"x": fx(d["hit"][0]), "y": fy(d["hit"][1]),
                                      "width": fx(d["hit"][2] - d["hit"][0]), "height": fy(d["hit"][3] - d["hit"][1])}}
                 for d in w["districts"]}
    occ = []
    for o in w["occluders"]:
        m = Image.new("L", (W, H), 0)
        ImageDraw.Draw(m).polygon([tuple(p) for p in o["polygon"]], fill=255)
        m = m.filter(ImageFilter.GaussianBlur(1.5))
        b = m.getbbox()
        for pic, suffix in ((im, ""), (dark, "-night")):
            cut = pic.convert("RGBA")
            cut.putalpha(m)
            cut.crop(b).save(OUT / f"front{suffix}-{o['id']}.webp", quality=88, method=4)
        occ.append({"src": f"/art/world/front-{o['id']}.webp", "night": f"/art/world/front-night-{o['id']}.webp", **pt(b[:2]), "width": fx(b[2] - b[0]),
                    "height": fy(b[3] - b[1]), "sortY": fy(o["sort_y"])})
    return {
        "width": W, "height": H, **day, "night": night,
        "districts": districts, "nodes": nodes, "paths": paths,
        "characterHeight": fy(w["character_height"]),
        "occluders": occ,
        "lights": [{**pt(p), "radius": fx(p[2])} for p in w["lights"]],
        "phases": w["phases"],
    }
