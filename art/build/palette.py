"""Recolour one material at a time. Each pixel is assigned softly to the nearest
material colour measured in the art; only the primary, secondary and accent
materials move to the new palette. Eyes, mouths and anything listed as "keep"
stay untouched."""
import json
from pathlib import Path
import numpy as np
from scipy import ndimage as ndi

CFG = json.loads((Path(__file__).resolve().parent.parent / "palettes.config.json").read_text())


def hex_rgb(h):
    return np.array([int(h[i:i + 2], 16) for i in (1, 3, 5)], np.float32)


def to_lab(rgb):
    c = rgb.astype(np.float32) / 255
    c = np.where(c <= 0.04045, c / 12.92, ((c + 0.055) / 1.055) ** 2.4)
    m1 = np.array([[0.4122214708, 0.5363325363, 0.0514459929], [0.2119034982, 0.6806995451, 0.1073969566],
                   [0.0883024619, 0.2817188376, 0.6299787005]], np.float32)
    m2 = np.array([[0.2104542553, 0.7936177850, -0.0040720468], [1.9779984951, -2.4285922050, 0.4505937099],
                   [0.0259040371, 0.7827717662, -0.8086757660]], np.float32)
    return np.cbrt(c @ m1.T) @ m2.T


def to_rgb(lab):
    m2 = np.array([[1, 0.3963377774, 0.2158037573], [1, -0.1055613458, -0.0638541728], [1, -0.0894841775, -1.2914855480]], np.float32)
    m1 = np.array([[4.0767416621, -3.3077115913, 0.2309699292], [-1.2684380046, 2.6097574011, -0.3413193965],
                   [-0.0041960863, -0.7034186147, 1.7076147010]], np.float32)
    c = ((lab @ m2.T) ** 3) @ m1.T
    c = np.where(c <= 0.0031308, 12.92 * c, 1.055 * np.maximum(c, 0) ** (1 / 2.4) - 0.055)
    return (c * 255).clip(0, 255)


def eye_mask(lab, height):
    """Soft mask over open eyes: dark areas that hold a small white catchlight.
    Irises and lashes are brown or black, so greenish shadows next to an eye are left out."""
    L, c = lab[..., 0], np.hypot(lab[..., 1], lab[..., 2])
    r = max(1, round(height * 0.012))
    dark = L < 0.30
    glint = ndi.binary_dilation((L > 0.86) & (c < 0.05), iterations=r)
    core = ndi.binary_opening(dark, iterations=max(1, r // 4)) & glint
    iris = ndi.binary_propagation(core, mask=(L < 0.42) & (lab[..., 1] > -0.004) & ndi.binary_dilation(core, iterations=round(height * 0.035)))
    return ndi.gaussian_filter(iris.astype(np.float32), max(0.5, r / 6))[..., None]


def recolour(aid, base, target):
    cfg = CFG.get(aid)
    if not cfg or target["id"] in cfg.get("skip", []):
        return None
    refs, kinds, shift = [], [], []
    for kind, hexes in cfg["materials"].items():
        for h in hexes:
            refs.append(to_lab(hex_rgb(h)))
            kinds.append(kind)
    refs = np.array(refs)
    main = {k: to_lab(hex_rgb(v[0])) for k, v in cfg["materials"].items()}
    to = {k: to_lab(hex_rgb(target[k])) for k in ("primary", "secondary", "accent")}
    kl = cfg.get("lightness_weight", 0.45)
    sharp = cfg.get("sharpness", 900)

    def fn(im, height):
        a = im[..., 3] > 0
        lab = to_lab(im[..., :3][a])
        w = np.array([kl, 1, 1], np.float32)
        d = np.stack([(((lab - r) * w) ** 2).sum(1) for r in refs], 1)
        p = np.exp(-(d - d.min(1, keepdims=True)) * sharp)
        p /= p.sum(1, keepdims=True)
        out = np.zeros_like(lab)
        for i, k in enumerate(kinds):
            if k in to and k in main:
                src, dst = main[k], to[k]
                n = np.empty_like(lab)
                # Lightness: keep shading as a ratio, softened towards white and black.
                r = dst[0] / src[0]
                n[:, 0] = np.where(r <= 1, lab[:, 0] * r, 1 - (1 - lab[:, 0]) * (1 - dst[0]) / (1 - src[0]))
                # Colour: keep the local variation, scaled to the new strength.
                cs, cd = np.hypot(*src[1:]), np.hypot(*dst[1:])
                g = min(1.0, max(0.35, cd / max(cs, 0.02)))
                n[:, 1:] = dst[1:] + (lab[:, 1:] - src[1:]) * g
            else:
                n = lab
            out += p[:, i:i + 1] * n
        res = im.copy()
        full = np.zeros(im.shape[:2] + (3,), np.float32) + 0.6
        full[a] = lab
        e = eye_mask(full, height)[a]
        res[a, :3] = (to_rgb(out) * (1 - e) + im[a, :3] * e).round()
        return res
    return fn
