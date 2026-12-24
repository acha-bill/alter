import { Texture, type Sprite } from 'pixi.js'
import { expect, it, vi } from 'vitest'
import type { ActorView } from '../core/director'
import { look } from '../core/fixture'
import { Figure, figureScale } from './figure'
import type { Atlas, Textures } from './textures'

it('keeps short and tall characters visible at island zoom and life-size up close', () => {
  for (const height of [95, 138]) {
    const zoom = 0.045
    expect(figureScale(height, zoom, false) * height * zoom).toBeCloseTo(26)
    expect(figureScale(height, zoom, true) * height * zoom).toBeCloseTo(35)
    expect(figureScale(height, 0.6, true)).toBe(1)
    expect(figureScale(height, 1.2, false)).toBe(1)
  }
})

it('matches the rim to each frame and facing direction, including reduced motion', async () => {
  const frames = [new Texture(), new Texture()]
  const masks = [new Texture(), new Texture()]
  const atlas: Atlas = {
    motions: { walk: { frames, loop: true, fps: 2 } },
    anchor: { x: 0.5, y: 0.96 }, height: 0.84, width: 0.6,
    silhouettes: new Map(frames.map((frame, i) => [frame, masks[i]!])),
  }
  const textures = { atlas: async () => atlas } as unknown as Textures
  const ready = vi.fn()
  const figure = new Figure(textures, 138, ready)
  const actor: ActorView = { id: 'test', kind: 'walker', x: 50, y: 65, look: look('Pip'), facing: -1, motion: 'walk', time: 0.5, alpha: 1 }
  const ring = new Texture()
  const draw = (still: boolean) => figure.update(actor, still, 0.5, ring, true, 0xa9b6d6)
  draw(false)
  await Promise.resolve()
  expect(ready).toHaveBeenCalledOnce()
  draw(false)
  const sprites = figure.container.children as Sprite[]
  const body = sprites.at(-1)!
  const edges = sprites.slice(1, -1)
  expect(sprites[0]!.texture).toBe(ring)
  expect(new Set(edges.map(edge => edge.tint))).toEqual(new Set([0x102f39, 0xffffff]))
  expect(edges.filter(edge => edge.tint === 0xffffff).every(edge => Math.hypot(edge.x, edge.y) * 0.5 >= 2)).toBe(true)
  expect(body.texture).toBe(frames[1])
  expect(body.scale.x).toBeLessThan(0)
  expect(edges.every(sprite => sprite.texture === masks[1] && sprite.scale.x === body.scale.x && sprite.tint !== body.tint)).toBe(true)
  actor.facing = 1
  draw(true)
  expect(body.texture).toBe(frames[0])
  expect(body.scale.x).toBeGreaterThan(0)
  expect(edges.every(sprite => sprite.texture === masks[0] && sprite.scale.x === body.scale.x)).toBe(true)
  figure.destroy()
})
