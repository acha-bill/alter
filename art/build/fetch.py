"""Download any accepted original that is missing from art/originals and store it as
high-quality WebP. Reads art/jobs.json, and the download address from art/source.local.json, which stays out of git
because it contains the Higgsfield account id. Never submits a generation."""
import io, json, urllib.request
from pathlib import Path
from PIL import Image

ART = Path(__file__).resolve().parent.parent
J = json.loads((ART / "jobs.json").read_text())
BASE = json.loads((ART / "source.local.json").read_text())["base_url"]
for j in J["jobs"]:
    if j["status"] != "used" or not j.get("file"):
        continue
    dst = ART / "originals" / f"{j['file']}.webp"
    if dst.exists():
        continue
    req = urllib.request.Request(BASE + j["result"], headers={"User-Agent": "Mozilla/5.0"})
    im = Image.open(io.BytesIO(urllib.request.urlopen(req, timeout=120).read()))
    im.save(dst, "WEBP", quality=95, alpha_quality=100, method=4)
    print(dst.name, im.size, f"{dst.stat().st_size / 1e6:.1f} MB")
