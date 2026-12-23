import { Container, Sprite, type Texture } from 'pixi.js'
import type { Rect, WorldArt } from '../core/art'
import type { Textures } from './textures'

type Drifter = { sprite: Sprite; age: number; life: number; vx: number; vy: number; spin: number; phase: number }

/**
 * Leaves, gulls, fireflies and lamplight. Scenery only: none of it stands for a person or
 * for anything an agent is doing.
 */
export class Ambient {
  readonly air = new Container()
  readonly glow = new Container()
  private readonly leaves: Drifter[] = []
  private readonly flies: Drifter[] = []
  private readonly gulls: Drifter[] = []
  private readonly lamps: { sprite: Sprite; phase: number }[]
  private time = 0

  constructor(private readonly art: WorldArt, textures: Textures, amount: number) {
    const soft = textures.draw(64, 64, (context) => {
      const gradient = context.createRadialGradient(32, 32, 0, 32, 32, 32)
      gradient.addColorStop(0, 'rgba(255,255,255,1)')
      gradient.addColorStop(0.35, 'rgba(255,255,255,0.42)')
      gradient.addColorStop(1, 'rgba(255,255,255,0)')
      context.fillStyle = gradient
      context.fillRect(0, 0, 64, 64)
    })
    const leaf = textures.draw(32, 32, (context) => {
      context.fillStyle = '#ffffff'
      context.beginPath()
      context.moveTo(3, 16)
      context.quadraticCurveTo(14, 2, 29, 14)
      context.quadraticCurveTo(18, 28, 3, 16)
      context.fill()
    })
    const gull = textures.draw(96, 40, (context) => {
      context.fillStyle = '#ffffff'
      context.beginPath()
      context.moveTo(2, 10)
      context.quadraticCurveTo(26, 2, 48, 22)
      context.quadraticCurveTo(70, 2, 94, 10)
      context.quadraticCurveTo(70, 12, 50, 31)
      context.quadraticCurveTo(47, 34, 45, 31)
      context.quadraticCurveTo(26, 12, 2, 10)
      context.fill()
    })
    const tints = [0xf3b7bf, 0xe9a6ae, 0x9fb35d, 0xd9a24b]
    for (let i = 0; i < amount; i++) {
      this.leaves.push(this.drifter(leaf, tints[i % tints.length]!, 0.5))
      this.flies.push(this.drifter(soft, 0xffe28a, 0.34, true))
    }
    for (let i = 0; i < 3; i++) this.gulls.push(this.drifter(gull, 0xfffaf0, 0.62))
    this.lamps = art.lights.map((light, i) => {
      const sprite = new Sprite({ texture: soft, anchor: 0.5, x: light.x, y: light.y, tint: 0xffc46b, blendMode: 'add' })
      sprite.width = sprite.height = light.radius * 2.4
      this.glow.addChild(sprite)
      return { sprite, phase: i * 2.4 }
    })
  }

  update(dt: number, seen: Rect, night: number) {
    this.time += dt
    const { time } = this
    this.glow.visible = night > 0.05
    if (this.glow.visible) {
      for (const { sprite, phase } of this.lamps) sprite.alpha = night * (0.26 + 0.05 * Math.sin(time * 2.1 + phase) + 0.03 * Math.sin(time * 7.3 + phase * 3))
    }
    for (const leaf of this.leaves) this.drift(leaf, dt, seen, night < 0.7, () => ({ life: 7 + Math.random() * 6, vx: 26 + Math.random() * 26, vy: 16 + Math.random() * 16 }), 0.85)
    for (const fly of this.flies) this.drift(fly, dt, seen, night > 0.6, () => ({ life: 5 + Math.random() * 5, vx: (Math.random() - 0.5) * 26, vy: -4 - Math.random() * 10 }), 0.8)
    for (const gull of this.gulls) this.fly(gull, dt, night < 0.5)
  }

  private drifter(texture: Texture, tint: number, scale: number, glow = false): Drifter {
    const sprite = new Sprite({ texture, anchor: 0.5, tint, scale, visible: false, blendMode: glow ? 'add' : 'normal' })
    this.air.addChild(sprite)
    return { sprite, age: 0, life: 0, vx: 0, vy: 0, spin: 0, phase: Math.random() * 6 }
  }

  private drift(item: Drifter, dt: number, seen: Rect, allowed: boolean, launch: () => { life: number; vx: number; vy: number }, strength: number) {
    const { sprite } = item
    if (item.age >= item.life) {
      sprite.visible = false
      if (!allowed || Math.random() > dt * 0.35) return
      const x = seen.x + Math.random() * seen.width
      const y = seen.y + Math.random() * seen.height
      if (x < this.art.width * 0.07 || x > this.art.width * 0.93 || y < this.art.height * 0.07 || y > this.art.height * 0.9) return
      Object.assign(item, launch(), { age: 0, spin: (Math.random() - 0.5) * 2.4 })
      sprite.position.set(x, y)
      sprite.rotation = Math.random() * 6
      sprite.visible = true
    }
    item.age += dt
    const sway = Math.sin(item.age * 1.9 + item.phase)
    sprite.x += (item.vx + sway * 22) * dt
    sprite.y += (item.vy + Math.cos(item.age * 2.3 + item.phase) * 10) * dt
    sprite.rotation += item.spin * dt
    sprite.alpha = Math.sin(Math.min(1, item.age / item.life) * Math.PI) * strength
  }

  private fly(gull: Drifter, dt: number, allowed: boolean) {
    const { sprite } = gull
    if (!sprite.visible) {
      if (!allowed || Math.random() > dt / 14) return
      const right = Math.random() < 0.5
      gull.vx = (right ? 1 : -1) * (150 + Math.random() * 60)
      gull.vy = -14 + Math.random() * 30
      sprite.position.set(right ? -120 : this.art.width + 120, this.art.height * (0.08 + Math.random() * 0.75))
      sprite.visible = true
      sprite.alpha = 0.92
    }
    gull.age += dt
    sprite.x += gull.vx * dt
    sprite.y += (gull.vy + Math.sin(gull.age * 0.8 + gull.phase) * 14) * dt
    // Three beats, then a glide.
    const beat = gull.age % 3.4 < 1.5 ? Math.sin(gull.age * 12.5) * 0.45 : 0
    sprite.scale.y = 0.62 * (1 - beat)
    sprite.rotation = gull.vx > 0 ? 0.08 : -0.08
    if (sprite.x < -200 || sprite.x > this.art.width + 200) sprite.visible = false
  }
}
