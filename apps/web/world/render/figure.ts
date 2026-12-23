import { Container, Sprite, type Texture } from 'pixi.js'
import type { ActorView } from '../core/director'
import type { Atlas, Textures } from './textures'

/** One character with its shadow. The container sits where the feet touch the ground. */
export class Figure {
  readonly container = new Container()
  private readonly shadow: Sprite
  private readonly body = new Sprite({ visible: false })
  private atlas: Atlas | null = null
  private wanted = ''

  constructor(shadow: Texture, private readonly textures: Textures, private readonly characterHeight: number, private readonly onReady: () => void) {
    this.shadow = new Sprite({ texture: shadow, anchor: 0.5, visible: false })
    this.container.addChild(this.shadow, this.body)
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

  update(view: ActorView, still: boolean) {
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
    if (!atlas || !motion) return
    const { frames, fps, loop } = motion
    const index = still ? 0 : Math.floor(view.time * fps)
    this.body.texture = frames[loop ? index % frames.length : Math.min(index, frames.length - 1)]!
    this.body.anchor.set(atlas.anchor.x, atlas.anchor.y)
    const scale = this.frame / this.body.texture.orig.height
    this.body.scale.set(scale * view.facing, scale)
    // Breathing: barely visible, but a standing figure without it looks like a sticker.
    if (!still && (view.motion === 'idle' || view.motion === 'rest')) this.body.scale.y *= 1 + Math.sin(view.time * 1.9) * 0.008
    this.shadow.width = this.width * 1.05
    this.shadow.height = this.width * 0.34
  }

  destroy() {
    this.container.destroy({ children: true })
  }
}
