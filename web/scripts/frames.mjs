import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import sharp from "sharp";
import { looks, actions, count, frame, size } from "../art/characters.mjs";

for (const look of looks) {
  const folder = new URL(`../public/sprites/${look}/`, import.meta.url);
  await mkdir(folder, { recursive: true });
  for (const action of actions) {
    const seen = new Set();
    for (let i = 0; i < count; i++) {
      const png = await sharp(Buffer.from(frame(look, action, i))).png().toBuffer();
      const { data, info } = await sharp(png).extractChannel("alpha").raw().toBuffer({ resolveWithObject: true });
      assert.equal(info.width, size);
      assert.equal(info.height, size);
      const bounds = [size, size, 0, 0];
      data.forEach((alpha, pixel) => {
        if (!alpha) return;
        const x = pixel % size;
        const y = Math.floor(pixel / size);
        bounds[0] = Math.min(bounds[0], x);
        bounds[1] = Math.min(bounds[1], y);
        bounds[2] = Math.max(bounds[2], x);
        bounds[3] = Math.max(bounds[3], y);
      });
      assert.ok(bounds[0] > 0 && bounds[1] > 0 && bounds[2] < size - 1 && bounds[3] < size - 1,
        `${look} ${action} frame ${i} clipped at ${bounds}`);
      if (look !== "orbit") assert.ok(Math.abs(bounds[3] - 140) <= 2, `Foot alignment: ${bounds}`);
      seen.add(png.toString("base64"));
      await sharp(png).toFile(fileURLToPath(new URL(`${action}-${i}.png`, folder)));
    }
    assert.ok(seen.size >= 4, `${look} ${action} has too little motion`);
    console.log(look, action, count, "frames verified");
  }
}
