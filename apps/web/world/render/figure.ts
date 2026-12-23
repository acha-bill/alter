import { Container, Sprite, type Texture } from 'pixi.js'
import type { ActorView } from '../core/director'
import type { Atlas, Textures } from './textures'

// Keep the shortest characters readable on the whole island. At street
// level all figures retain their drawn proportions and natural stride.
export function figureScale(height: number, zoom: number, highlighted: boolean) {
  return Math.max(1, (highlighted ? 31 : 23) / (height * zoom))
}

// These sprites share their source and batch together. A constant-width
// rim stays crisp at different zooms without a filter pass per character.
const rim = Array.from({ length: 8 }, (_, i) => {
  const angle = i * Math.PI / 4
  return { x: Math.cos(angle), y: Math.sin(angle), tint: 0xfffdf0 }
})
const offsets = [
  { x: -1.08, y: 0.88, tint: 0x123e40 },
  { x: 0, y: 1.66, tint: 0x123e40 },
  { x: 1.08, y: 0.88, tint: 0x123e40 },
  ...rim,
]

/** One character with its shadow. The container sits where the feet touch the ground. */
export class Figure {
  readonly container = new Container()
  private readonly shadow: Sprite
  private readonly outline = offsets.map(({ tint }) => new Sprite({ tint, visible: false }))
  private readonly body = new Sprite({ visible: false })
  private atlas: Atlas | null = null
  private wanted = ''

  constructor(private readonly textures: Textures, private readonly characterHeight: number, private readonly onReady: () => void) {
    this.shadow = new Sprite({ anchor: 0.5, visible: false })
    this.container.addChild(this.shadow, ...this.outline, this.body)
  }

  /** Top of the head above the feet, in world pixels. */
  get height() {
    return (this.atlas?.height ?? 0.84) * this.frame
  }

  get width() {
    return (this.atlas?.width ?? 0.54) * this.frame
  }

  /** Side of a full atlas frame. The tallest character fills about 84% of it. */
  private get frame() {
    return this.characterHeight / 0.84
  }

  update(view: ActorView, still: boolean, zoom: number, ground: Texture, highlighted: boolean, tint: number) {
    const key = `${view.look.avatar_id}/${view.look.accent}`
    if (key !== this.wanted) {
      this.wanted = key
      void this.textures.atlas(view.look).then((atlas) => {
        if (this.wanted !== key || this.container.destroyed) return
        this.atlas = atlas
        this.onReady()
      })
    }
    this.container.position.set(view.x, view.y)
    this.container.zIndex = view.y
    this.container.alpha = view.alpha
    const atlas = this.atlas
    const motion = atlas?.motions[view.motion] ?? atlas?.motions.idle
    this.body.visible = this.shadow.visible = Boolean(motion)
    if (!atlas || !motion) {
      for (const sprite of this.outline) sprite.visible = false
      return
    }
    const { frames, fps, loop } = motion
    const index = still ? 0 : Math.floor(view.time * fps)
    this.body.texture = frames[loop ? index % frames.length : Math.min(index, frames.length - 1)]!
    this.body.anchor.set(atlas.anchor.x, atlas.anchor.y)
    this.body.tint = tint
    const scale = this.frame / this.body.texture.orig.height
    this.body.scale.set(scale * view.facing, scale)
    // Breathing: barely visible, but a standing figure without it looks like a sticker.
    if (!still && (view.motion === 'idle' || view.motion === 'rest')) this.body.scale.y *= 1 + Math.sin(view.time * 1.9) * 0.008
    const mask = atlas.silhouettes.get(this.body.texture)!
    const screenScale = zoom * this.container.scale.x
    const radius = Math.max(1.35, Math.min(3.25, this.height * screenScale * 0.028)) / screenScale
    for (let i = 0; i < this.outline.length; i++) {
      const sprite = this.outline[i]!
      const offset = offsets[i]!
      sprite.visible = true
      sprite.texture = mask
      sprite.anchor.copyFrom(this.body.anchor)
      sprite.scale.copyFrom(this.body.scale)
      sprite.position.set(offset.x * radius, offset.y * radius)
    }
    this.shadow.texture = ground
    this.shadow.width = highlighted ? Math.max(this.width * 1.24, this.height * 0.94) : this.width * 1.12
    this.shadow.height = this.shadow.width * 0.34
  }

  destroy() {
    this.container.destroy({ children: true })
  }
}
