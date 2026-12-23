# Companion placeholders

Sprout, Fold and Orbit use the approved local sketches. No generation service or credits are required.

From the web directory after installing dependencies, run:

```sh
node scripts/frames.mjs
node scripts/atlas.mjs
npm run dev
```

Open [the PixiJS preview](http://localhost:3000/preview.html) to compare all twelve loops or view [individual frame playback](preview.html) locally. The atlas packs eight frames per row. Each transparent cell is 160 × 160 with a shared foot anchor at (80, 140). Use the same anchor when switching actions.

```js
const sheet = await PIXI.Assets.load("/sprites/atlas.json");
const sprite = new PIXI.AnimatedSprite(sheet.animations["sprout-walk"]);
sprite.anchor.set(0.5, 0.875);
sprite.animationSpeed = 0.14;
sprite.play();
```

Animation names combine a lowercase look and action, for example `orbit-idle`, `fold-talk` or `sprout-greet`. Use 0.075 for a slower idle cycle.
