"""Cut a pose sheet into registered frames with clean edges."""
import numpy as np
from PIL import Image
from scipy import ndimage as ndi


def clean(rgba, floor=24):
    """Remove the faint glow the model leaves under the alpha channel, and stop
    background colour from bleeding into the edge (halo). Raise floor for a sheet with a strong glow."""
    a = rgba[..., 3].astype(np.float32)
    a = np.clip((a - floor) / (246 - floor), 0, 1)
    lab, n = ndi.label(a > 0.15)
    if n > 1:
        sizes = ndi.sum(np.ones_like(a), lab, range(1, n + 1))
        drop = [i + 1 for i, s in enumerate(sizes) if s < 60]
        a[np.isin(lab, drop)] = 0
    a[ndi.binary_dilation(a > 0.15, iterations=2) == 0] = 0
    # Edge pixels take the colour of the nearest solid pixel.
    solid = a > 0.97
    idx = ndi.distance_transform_edt(~solid, return_distances=False, return_indices=True)
    rgb = rgba[..., :3].astype(np.float32)
    near = rgb[idx[0], idx[1]]
    k = np.where(solid, 1.0, a * 0.5)[..., None]
    rgb = rgb * k + near * (1 - k)
    return np.dstack([rgb, a * 255]).round().clip(0, 255).astype(np.uint8)


def cut(sheet, COLS=4, ROWS=3):
    """Return one RGBA array per cell. Parts are assigned to the cell that holds their centre,
    so an arm that crosses a cell edge is not cropped."""
    h, w = sheet.shape[:2]
    lab, n = ndi.label(sheet[..., 3] > 8, structure=np.ones((3, 3)))
    centres = ndi.center_of_mass(sheet[..., 3] > 8, lab, range(1, n + 1))
    owner = np.zeros(n + 1, int) - 1
    for i, (cy, cx) in enumerate(centres):
        owner[i + 1] = min(int(cy * ROWS / h), ROWS - 1) * COLS + min(int(cx * COLS / w), COLS - 1)
    cell = owner[lab]
    out = []
    for c in range(COLS * ROWS):
        m = cell == c
        if not m.any():
            raise SystemExit(f"cell {c} is empty")
        ys, xs = np.where(m)
        f = sheet[ys.min():ys.max() + 1, xs.min():xs.max() + 1].copy()
        f[~m[ys.min():ys.max() + 1, xs.min():xs.max() + 1]] = 0
        out.append((f, xs.min() - (c % COLS) * w / COLS, ys.max() + 1 - (c // COLS) * h / ROWS))
    return out


def place(f, size, scale, x, bottom):
    """Draw f on a size x size canvas: x = left edge, bottom = baseline row."""
    im = Image.fromarray(f)
    pm = np.asarray(im).astype(np.float32)
    pm[..., :3] *= pm[..., 3:] / 255
    w, h = max(1, round(f.shape[1] * scale)), max(1, round(f.shape[0] * scale))
    chans = [Image.fromarray(pm[..., i]).resize((w, h), Image.LANCZOS) for i in range(4)]
    s = np.dstack([np.asarray(c) for c in chans]).clip(0, 255)
    s[..., :3] = np.where(s[..., 3:] > 0, s[..., :3] * 255 / np.maximum(s[..., 3:], 1), 0)
    s = s.clip(0, 255).round().astype(np.uint8)
    out = np.zeros((size, size, 4), np.uint8)
    x0, y0 = round(x), round(bottom) - h
    sx, sy = max(0, -x0), max(0, -y0)
    ex, ey = min(w, size - x0), min(h, size - y0)
    out[y0 + sy:y0 + ey, x0 + sx:x0 + ex] = s[sy:ey, sx:ex]
    return out, (x0 < 0 or y0 < 0 or x0 + w > size or y0 + h > size)


def small(a, k=4):
    h, w = a.shape[0] // k * k, a.shape[1] // k * k
    f = a[:h, :w].astype(np.float32)
    p = np.dstack([f[..., :3] * f[..., 3:] / 255, f[..., 3]])
    return p.reshape(h // k, k, w // k, k, 4).mean((1, 3))


def register(ref, f, size, base, scale, bottom, x_guess, region, scales, span=36):
    """Find the scale and x offset that best overlay f on ref inside region (y0,y1 fractions)."""
    r = small(ref)
    y0, y1 = int(region[0] * r.shape[0]), int(region[1] * r.shape[0])
    best = None
    for s in scales:
        im, _ = place(f, size, scale * s, x_guess, bottom)
        m = small(im)
        for dx in range(-span // 4, span // 4 + 1):
            d = np.abs(np.roll(m, dx, 1)[y0:y1] - r[y0:y1]).mean()
            if best is None or d < best[0]:
                best = (d, s, dx * 4)
    return best
