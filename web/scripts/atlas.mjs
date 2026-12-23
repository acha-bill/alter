import { writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import sharp from "sharp";
import { looks, actions, count, size } from "../art/characters.mjs";

// Fixed cells preserve the common foot anchor across all animation changes.
const directory = new URL("../public/sprites/", import.meta.url);
const width = count * size;
const height = looks.length * actions.length * size;
const layers = [];
const frames = {};
const animations = {};
for (const look of looks) {
  for (const action of actions) {
    const key = `${look}-${action}`;
    const top = Object.keys(animations).length * size;
    animations[key] = [];
    for (let index = 0; index < count; index++) {
      const left = index * size;
      const input = fileURLToPath(new URL(`${look}/${action}-${index}.png`, directory));
      const name = `${key}-${index}`;
      layers.push({ input, left, top });
      animations[key].push(name);
      frames[name] = { frame: { x: left, y: top, w: size, h: size }, trimmed: false, rotated: false };
    }
  }
}
const meta = { image: "atlas.png", size: { w: width, h: height }, scale: "1" };
await sharp({ create: { width, height, channels: 4, background: "#00000000" } })
  .composite(layers).png().toFile(fileURLToPath(new URL(meta.image, directory)));
await writeFile(new URL("atlas.json", directory), JSON.stringify({ frames, animations, meta }, null, 2) + "\n");
console.log(`Packed ${layers.length} frames into ${width} × ${height} atlas`);
