import { CanvasSource, ImageSource, Rectangle, Texture, type WebGLRenderer } from 'pixi.js'
import type { AvatarLook, AvatarMotion, ArtManifest } from '@/lib/art'
import { lookOf } from '@/lib/art'
import type { AgentLook } from '../core/events'

type Frame = { frame: Size4; spriteSourceSize: Size4; sourceSize: { w: number; h: number } }
type Size4 = { x: number; y: number; w: number; h: number }
type AtlasFile = { frames: Record<string, Frame>; animations?: Record<string, string[]> }

export type Atlas = {
  motions: Partial<Record<AvatarMotion, { frames: Texture[]; fps: number; loop: boolean }>>
  silhouettes: Map<Texture, Texture>
  anchor: { x: number; y: number }
  /** Share of a frame's height between the feet and the top of the head. */
  height: number
  width: number
}

/**
 * Loads pictures for one stage and gives all of them back when it closes. Nothing goes
 * into Pixi's global cache, so opening the World again cannot find a destroyed texture.
 */
export class Textures {
  private readonly aborter = new AbortController()
  private readonly live = new Set<Texture>()
  private readonly atlases = new Map<string, Promise<Atlas | null>>()
  private readonly masks = new Map<string, Texture>()

  constructor(private readonly renderer: WebGLRenderer, private readonly manifest: ArtManifest) {}

  get closed() {
    return this.aborter.signal.aborted
  }

  /** Memory held on the graphics card, in bytes. */
  get bytes() {
    let total = 0
    for (const { source } of this.live) total += source.pixelWidth * source.pixelHeight * 4 * (source.autoGenerateMipmaps ? 4 / 3 : 1)
    return total
  }

  /** `mipmaps` for pictures that are also shown much smaller than they are. */
  async load(src: string, mipmaps = false, beforeClose?: (bitmap: ImageBitmap) => void): Promise<Texture | null> {
    try {
      const response = await fetch(src, { signal: this.aborter.signal })
      if (!response.ok) return null
      const bitmap = await createImageBitmap(await response.blob(), { premultiplyAlpha: 'premultiply' })
      if (this.closed) {
        bitmap.close()
        return null
      }
      const source = new ImageSource({ resource: bitmap, alphaMode: 'premultiplied-alpha', autoGenerateMipmaps: mipmaps, scaleMode: 'linear', autoGarbageCollect: false })
      // Hand the pixels to the graphics card now and drop the copy in memory.
      try {
        this.renderer.texture.initSource(source)
        beforeClose?.(bitmap)
      } finally {
        bitmap.close()
      }
      return this.keep(new Texture({ source }))
    } catch {
      return null
    }
  }

  draw(width: number, height: number, paint: (context: CanvasRenderingContext2D) => void): Texture {
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const context = canvas.getContext('2d')
    if (context) paint(context)
    return this.keep(new Texture({ source: new CanvasSource({ resource: canvas, autoGarbageCollect: false }) }))
  }

  /** Frames for one agent. The small atlas is sharp at every zoom the World allows. */
  atlas(look: AgentLook): Promise<Atlas | null> {
    const files = lookOf(this.manifest, look.avatar_id, look.accent)
    const atlas = files.atlasSmall ?? files.atlas
    if (!atlas) {
      // An avatar newer than this build still gets a body rather than an empty shadow.
      const other = Object.keys(this.manifest.avatars ?? {})[0]
      return other && other !== look.avatar_id ? this.atlas({ ...look, avatar_id: other }) : Promise.resolve(null)
    }
    let loading = this.atlases.get(atlas.image)
    if (!loading) this.atlases.set(atlas.image, (loading = this.readAtlas(atlas, look.avatar_id)))
    return loading
  }

  private async readAtlas(files: NonNullable<AvatarLook['atlas']>, avatar: string): Promise<Atlas | null> {
    const [data, sheet] = await Promise.all([
      fetch(files.data, { signal: this.aborter.signal }).then((response) => (response.ok ? (response.json() as Promise<AtlasFile>) : null)).catch(() => null),
      this.load(files.image, true, (bitmap) => {
        // All accent palettes share the same frame geometry. Keep one
        // half-size alpha mask per character, without reading pixels back.
        if (this.masks.has(files.data)) return
        this.masks.set(files.data, this.draw(Math.ceil(bitmap.width / 2), Math.ceil(bitmap.height / 2), (ctx) => {
          ctx.drawImage(bitmap, 0, 0, bitmap.width / 2, bitmap.height / 2)
          ctx.globalCompositeOperation = 'source-in'
          ctx.fillStyle = '#fff'
          ctx.fillRect(0, 0, ctx.canvas.width, ctx.canvas.height)
        }))
      }),
    ])
    const mask = this.masks.get(files.data)
    if (!data?.frames || !sheet || !mask || this.closed) return null
    const cut = new Map<string, Texture>()
    const silhouettes = new Map<Texture, Texture>()
    for (const [name, { frame, spriteSourceSize: trim, sourceSize }] of Object.entries(data.frames)) {
      const body = new Texture({
        source: sheet.source,
        frame: new Rectangle(frame.x, frame.y, frame.w, frame.h),
        orig: new Rectangle(0, 0, sourceSize.w, sourceSize.h),
        trim: new Rectangle(trim.x, trim.y, trim.w, trim.h),
      })
      cut.set(name, body)
      silhouettes.set(body, new Texture({
        source: mask.source,
        frame: new Rectangle(frame.x / 2, frame.y / 2, frame.w / 2, frame.h / 2),
        orig: body.orig,
        trim: body.trim,
      }))
    }
    const art = this.manifest.avatars?.[avatar]
    const motions: Atlas['motions'] = {}
    for (const [name, motion] of Object.entries(art?.animations ?? {})) {
      const frames = (motion?.frames ?? []).flatMap((id) => cut.get(id) ?? [])
      if (motion && frames.length) motions[name as AvatarMotion] = { frames, fps: motion.fps, loop: motion.loop }
    }
    if (!motions.idle) {
      const first = cut.values().next().value
      if (!first) return null
      motions.idle = { frames: [first], fps: 1, loop: true }
    }
    const anchor = art?.anchor ?? { x: 0.5, y: 0.96 }
    const body = motions.idle.frames[0]!
    const trim = body.trim ?? body.orig
    return { motions, silhouettes, anchor, height: anchor.y - trim.y / body.orig.height, width: trim.width / body.orig.width }
  }

  release(texture: Texture) {
    if (!this.live.delete(texture)) return
    texture.destroy(true)
  }

  close() {
    this.aborter.abort()
    for (const texture of this.live) texture.destroy(true)
    this.live.clear()
    this.atlases.clear()
    this.masks.clear()
  }

  private keep(texture: Texture) {
    this.live.add(texture)
    return texture
  }
}
