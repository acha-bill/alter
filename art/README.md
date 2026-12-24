# Say Hi For Me art

Everything the app shows as artwork is made here and shipped from `apps/web/public/art`.

## Rebuild

```
npm ci --prefix art/build
python3 -m venv .venv && .venv/bin/pip install -r art/build/requirements.txt
.venv/bin/python art/build/fetch.py            # downloads originals that are missing
.venv/bin/python art/build/build.py            # rebuilds everything, about 80 seconds
.venv/bin/python art/build/build.py moss world # rebuilds only these parts
.venv/bin/python art/build/serve.py            # then open http://localhost:8099/art/preview.html
```

Parts are the avatar ids, `world`, `scenes`, `spots` and `icons`. A build never generates an image or spends credits.

| Path | Contents |
|---|---|
| `originals/` | Generated images as WebP, quality 95. The build warns above 60 MB. |
| `prompts/`, `ledger.md`, `jobs.json` | The prompt, model, job id and credits of every generation. |
| `avatars.config.json` | Size, portrait crop, walk sheet and timing per avatar. |
| `palettes.config.json` | The colours measured for each material of each avatar. |
| `world.json` | Landmark coordinates, island dimensions and times of day. |
| `preview.html` | Every loop on light, on dark and at 48 px, and the World with walkers and paths. |
| `previews/` | Saved pictures for review. |

## Manifest

`/art/manifest.json`. All `x`, `y`, `width` and `height` positions on the World are fractions from 0 to 1. Every key except `version` is optional. `avatars.<id>`:

| Key | Meaning |
|---|---|
| `portrait`, `still` | `{src, width, height}`. Head crop, and full figure for static screens. |
| `atlas`, `atlasSmall` | `{image, data}`. PixiJS spritesheets with 640 px and 320 px frames. |
| `animations` | `idle`, `walk`, `talk`, `greet`, `celebrate`, `rest`: `{frames, fps, loop}`. |
| `anchor` | The point between the feet. Place it on the ground position. |
| `accents.<palette id>` | The same `portrait`, `still`, `atlas` and `atlasSmall` in that palette. Frame data is shared. |

Accents are separate images. A single hue shift would also change eyes, bellies and beaks, so each material is recoloured on its own during the build.

Characters are drawn facing right. Mirror them to walk left. `celebrate` and `rest` are one drawing each. The hop is part of `celebrate`. Add a slow breathing scale to `idle` and `rest` in code, as `preview.html` does. For reduced motion, show the first frame of `idle`.

`world`:

| Key | Meaning |
|---|---|
| `width`, `height`, `sizes` | Full size, and the whole map at three widths. |
| `tiles` | `{size, items: [{src, x, y, width, height}]}` for close zoom. |
| `night` | `sizes`, `tiles` and `water` for the night picture. It lines up with the day picture. |
| `phases` | `day`, `dawn`, `dusk`, `night`: opacity of the night picture over the day picture, and tints for the map and characters. |
| `districts.<id>` | Centre, `label` position, `entry` node and tap `bounds`. |
| `nodes`, `paths` | The walkable graph. Every node can be reached. |
| `occluders` | Pieces to draw over characters whose `y` is less than `sortY`. |
| `lights`, `water`, `characterHeight` | Lamp positions, the sea colour beyond the edge, and character height as a fraction of the map height. |

`scenes` holds `home`, `homePortrait`, `onboarding` and `landing`, each with `sizes`. The home scenes have a `stage` point where the avatar stands. `spots` holds `no-discoveries`, `no-chats` and `offline`. `icons` holds `192`, `512`, `maskable`, `apple` and `favicon`.

## Island

Run `npm ci --prefix art/build` once, then `python art/build/build.py world scenes` with the Python requirements installed. The six transparent WebP atlases in `originals/island-*.webp` hold five sheets of twelve landmarks and one scenery sheet. The earlier island paintings are retained as source history.

The 5796 × 6624 street plan in `world.json` positions each landmark once. The build uses the same paths for painting and walking. The day and night plates each have three overviews and 56 zoom tiles. The compiler also regenerates `apps/api/internal/world/coordinates.json` and `apps/web/features/world/places.json` from that plan and `apps/api/catalog/districts.json`. Rebuild the artwork after moving a building. For venue names, activities and shared destinations, run `node art/build/streets.mjs` to refresh the coordinates, redirects, manifest and place search data without repainting the island. Onboarding uses a closer crop of the same town centre.

## Add an avatar

1. Generate a master from `prompts/moss-master.txt`, then a 4 × 3 pose sheet and a 4 × 2 walk sheet that use the master as reference.
2. Save them in `originals/` and add them to `jobs.json` and `ledger.md`.
3. Add the avatar to both config files, build it, and check it in the preview.
