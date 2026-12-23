// One shared map coordinate system. The camera transforms the canvas and the
// accessible DOM controls together, so zoom never changes the hit targets.
(() => {
  let agent, other, sheet, partner = null, action = 'idle';
  let release;
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');

  window.syncIsland = (left, top) => agent?.position.set(left, top);
  window.setMotion = (next) => {
    action = next;
    play(agent, look, action);
  };
  // The agent ours is meeting: { look, x, y, action }, or null when it is alone.
  window.setPartner = (next) => {
    partner = next;
    if (!other) return;
    other.visible = !!partner;
    if (!partner) return other.stop();
    other.position.set(partner.x, partner.y);
    play(other, partner.look, partner.action);
  };

  function play(sprite, lookIndex, name) {
    const frames = sprite && sheet.animations[['sprout', 'fold', 'orbit'][lookIndex] + '-' + name];
    if (!frames) return;
    if (sprite.textures !== frames) sprite.textures = frames;
    if (reduced.matches) sprite.gotoAndStop(0);
    else sprite.play();
  }

  function createSprite() {
    const sprite = new PIXI.AnimatedSprite({
      textures: sheet.animations['sprout-idle'], autoUpdate: false,
    });
    sprite.anchor.set(0.5, 0.875);
    sprite.scale.set(100 / 160);
    sprite.animationSpeed = 0.14;
    return sprite;
  }

  async function rasterize(svg) {
    const source = new XMLSerializer().serializeToString(svg);
    const url = URL.createObjectURL(new Blob([source], { type: 'image/svg+xml' }));
    try {
      const image = new Image();
      image.src = url;
      await image.decode();
      const layer = document.createElement('canvas');
      layer.width = image.naturalWidth;
      layer.height = image.naturalHeight;
      layer.getContext('2d').drawImage(image, 0, 0);
      return PIXI.Texture.from(layer);
    } finally {
      URL.revokeObjectURL(url);
    }
  }

  window.mountIsland = async () => {
    release?.();
    const svg = terrain.querySelector(':scope > svg');
    const traveler = document.getElementById('traveler');
    if (!svg || !traveler || !window.PIXI?.isWebGLSupported()) return;
    const app = new PIXI.Application();
    let texture;
    try {
      await app.init({
        width: 1500, height: 1080, preference: 'webgl',
        backgroundAlpha: 0, autoStart: false,
      });
      texture = await rasterize(svg);
      sheet = await PIXI.Assets.load('/sprites/atlas.json');
      if (!svg.isConnected) {
        texture.destroy(true);
        app.destroy(true);
        return;
      }
      agent = createSprite();
      other = createSprite();
      window.syncIsland(x, y);
      window.setMotion(action);
      window.setPartner(partner);
      app.stage.addChild(new PIXI.Sprite(texture), other, agent);
      app.ticker.maxFPS = 30;
      app.ticker.add((ticker) => {
        for (const sprite of [agent, other]) if (sprite.playing) sprite.update(ticker);
      });
      const canvas = app.canvas;
      canvas.style.cssText = 'display:block;pointer-events:none';
      canvas.setAttribute('aria-hidden', 'true');
      app.render();
      svg.before(canvas);
      svg.style.display = 'none';
      traveler.style.opacity = '0';

      const updateMotion = () => {
        window.setMotion(action);
        window.setPartner(partner);
      };
      const updateVisibility = () => atlas.hidden ? app.stop() : app.start();
      const observer = new MutationObserver(updateVisibility);
      observer.observe(atlas, { attributes: true, attributeFilter: ['hidden'] });
      reduced.addEventListener('change', updateMotion);
      updateVisibility();
      release = () => {
        observer.disconnect();
        reduced.removeEventListener('change', updateMotion);
        svg.style.display = '';
        traveler.style.opacity = '';
        app.destroy(true, { children: true });
        texture.destroy(true);
        agent = other = release = undefined;
      };
    } catch {
      // The original SVG and agent remain usable if GPU or asset loading fails.
      agent = other = undefined;
      if (app.renderer) app.destroy(true, { children: true });
      texture?.destroy(true);
      svg.style.display = '';
      traveler.style.opacity = '';
    }
  };
})();
