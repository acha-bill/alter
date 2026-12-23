"""Rebuild every shipped art file from art/originals. No network, no generation.
   python art/build/build.py [part ...]   parts: avatar ids, world, scenes, spots, icons (default: all)"""
import json, sys
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path
import avatars, world
try:
    import scenes
except ImportError:
    scenes = None

ART = Path(__file__).resolve().parent.parent
PUB = ART.parent / "apps/web/public/art"
MAN = PUB / "manifest.json"


def main():
    want = set(sys.argv[1:])
    PUB.mkdir(parents=True, exist_ok=True)
    man = json.loads(MAN.read_text()) if MAN.exists() and want else {}
    man["version"] = 1
    cat = json.loads((ART.parent / "apps/api/catalog/avatars.json").read_text())["avatars"]
    man.setdefault("avatars", {})
    todo = []
    for a in cat:
        cfg = avatars.CFG["avatars"].get(a["id"])
        if want and a["id"] not in want:
            continue
        if not cfg or not (ART / "originals" / f"{cfg['sheet']}.webp").exists():
            print("skip", a["id"], "(no art yet)")
            continue
        todo.append((a["id"], a["palettes"], a["default_palette"]))
    with ProcessPoolExecutor(4) as pool:
        for (aid, *_), (entry, rep) in zip(todo, pool.map(avatars.build, *zip(*todo)) if todo else []):
            man["avatars"][aid] = entry
            print(aid, "worst match", max(rep, key=lambda r: r[1]), "scales", sorted({r[2] for r in rep}), flush=True)
    if not want or "world" in want:
        man["world"] = world.build()
    if scenes and (ART / "originals").exists():
        for k, fn in (("scenes", scenes.scenes), ("spots", scenes.spots), ("icons", scenes.icons)):
            if not want or k in want:
                v = fn()
                if v:
                    man[k] = v
    MAN.write_text(json.dumps(man, indent=1) + "\n")
    size = sum(f.stat().st_size for f in PUB.rglob("*") if f.is_file())
    orig = sum(f.stat().st_size for f in (ART / "originals").rglob("*") if f.is_file())
    print(f"shipped {size / 1e6:.1f} MB, originals {orig / 1e6:.1f} MB")
    if orig > 60e6:
        print("WARNING originals exceed 60 MB")


if __name__ == "__main__":
    main()
