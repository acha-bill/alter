import 'pixi.js/unsafe-eval'
import 'pixi.js/mesh'
import { Container, Sprite, Ticker, WebGLRenderer, type Texture } from 'pixi.js'
import type { ArtManifest, Point } from '@/lib/art'
import type { Plate, Rect, WorldArt } from '../core/art'
import { clampCamera, coast, glide, isNear, lookingAt, openingZoom, panBy, toScreen, toWorld, visible, zoomAt, zoomLimits, type Camera, type Insets, type View } from '../core/camera'
import { daylightAt, hourIn, type Daylight } from '../core/daylight'
import { Director, type ActorView } from '../core/director'
import type { World, WorldEvent } from '../core/events'
import { layoutLabels, type LabelBox, type Placed } from '../core/labels'
import type { Replay } from '../core/replay'
import { Ambient } from './ambient'
import { Figure } from './figure'
import { listenForGestures } from './gestures'
import { Textures } from './textures'
import { createWater, readWater, type Water } from './water'

export type Target = { kind: 'agent' } | { kind: 'partner' } | { kind: 'neighbour'; id: string } | { kind: 'district'; id: string }

export type StageOptions = {
  host: HTMLElement
  /** Receives the canvas. */
  mount: HTMLElement
  art: WorldArt
  manifest: ArtManifest
  world: World
  insets: Insets
  timezone?: string
  now: () => Date
  /** Reduced motion: no ambient movement, no gliding camera, no walking. */
  still: boolean
  onTap: (target: Target) => void
  onFollowing: (following: boolean) => void
  /** The graphics card gave up; the caller builds a new stage or shows the picture. */
  onLost: () => void
  onReady: () => void
}

type TileState = { sprite?: Sprite; texture?: Texture; loading: boolean; used: number; rect: Rect; src: string }
type Layer = { plate: Plate; root: Container; base: Sprite; level: number; tiles: TileState[]; tileRoot: Container; started: boolean; ready: boolean }

export type StageStats = { frames: number; averageMs: number; worstMs: number; textureMB: number; tiles: number; zoom: number; pixelRatio: number }

/** Sharper pictures load once the ones on screen would be stretched this much. */
const STRETCH = 1.15

export class Stage {
  static async create(options: StageOptions): Promise<Stage> {
    const phone = Math.min(window.innerWidth, window.innerHeight) < 600
    const renderer = new WebGLRenderer()
    const density = Math.min(window.devicePixelRatio || 1, 2)
    await renderer.init({
      width: Math.max(1, options.host.clientWidth),
      height: Math.max(1, options.host.clientHeight),
      resolution: density,
      autoDensity: true,
      antialias: false,
      backgroundColor: options.art.day.water,
      preferWebGLVersion: 2,
      powerPreference: phone ? undefined : 'high-performance',
      // The World has its own input and labels, so Pixi's event and accessibility layers stay out of the download.
      skipExtensionImports: true,
      hello: false,
    })
    // Pixi's housekeeping would run a second loop of its own, even while the page is hidden.
    Ticker.system.autoStart = false
    Ticker.system.stop()
    return new Stage(options, renderer, density, phone)
  }

  private readonly director: Director
  private readonly textures: Textures
  private readonly root = new Container()
  private readonly map = new Container()
  private readonly ground = new Container()
  private readonly sorted = new Container({ sortableChildren: true })
  private readonly people = new Map<string, Figure>()
  private readonly covers: { day: Sprite; night?: Sprite }[] = []
  private readonly shadow: Texture
  private readonly day: Layer
  private readonly night?: Layer
  private readonly ambient?: Ambient
  private water?: Water
  private light: Daylight
  private lightAt = 0

  private district: string | null | undefined
  private view: View
  private camera: Camera
  private goal: Camera | null = null
  private zooming: { at: Point; zoom: number } | null = null
  private velocity = { x: 0, y: 0 }
  private following = true
  private held = false

  private labels = new Map<string, { element: HTMLElement; width: number; height: number; state: string; transform: string }>()
  private placed: Map<string, Placed> = new Map()
  private obstacles: readonly Rect[] = []
  private focused: string | null = null

  private frame = 0
  private last = 0
  private drawn = 0
  private time = 0
  private dirty = true
  private onScreen = true
  private closed = false
  private announcedReady = false
  private readonly cleanup: (() => void)[] = []
  private readonly timing = { frames: 0, total: 0, worst: 0 }

  private constructor(private readonly options: StageOptions, private readonly renderer: WebGLRenderer, private readonly density: number, private readonly phone: boolean) {
    const { art, host } = options
    this.textures = new Textures(renderer, options.manifest)
    this.director = new Director(art, { still: options.still, maxNeighbours: phone ? 8 : 14 })
    this.director.setWorld(options.world)
    this.district = options.world.activity.district
    this.light = this.readLight()
    this.view = { width: host.clientWidth || 1, height: host.clientHeight || 1, insets: options.insets }
    this.camera = this.clamp(this.agentCamera(openingZoom(this.view, art, art.characterHeight, density)))

    this.shadow = this.textures.draw(64, 64, (context) => {
      const gradient = context.createRadialGradient(32, 32, 4, 32, 32, 32)
      gradient.addColorStop(0, 'rgba(38,32,14,0.5)')
      gradient.addColorStop(0.55, 'rgba(38,32,14,0.26)')
      gradient.addColorStop(1, 'rgba(38,32,14,0)')
      context.fillStyle = gradient
      context.fillRect(0, 0, 64, 64)
    })
    this.day = this.layer(art.day)
    if (art.night) this.night = this.layer(art.night)
    this.map.addChild(this.ground, this.sorted)
    this.root.addChild(this.map)
    for (const item of art.occluders) {
      const cover = (): Sprite => {
        const sprite = new Sprite({ x: item.x, y: item.y, zIndex: item.sortY, visible: false })
        this.sorted.addChild(sprite)
        return sprite
      }
      const pair: { day: Sprite; night?: Sprite } = { day: cover(), night: item.night && art.night ? cover() : undefined }
      this.covers.push(pair)
      void this.fill(pair.day, item.src, item)
      if (pair.night) void this.fill(pair.night, item.night!, item)
    }
    if (!options.still) {
      this.ambient = new Ambient(art, this.textures, phone ? 7 : 12)
      this.map.addChild(this.ambient.glow, this.ambient.air)
    }
    void readWater(art, this.textures).then((found) => {
      if (!found || this.closed) return
      this.water = createWater(art, found.mask, found.day, found.night)
      this.ground.addChild(this.water.mesh)
      this.dirty = true
    })

    options.mount.append(renderer.canvas)
    renderer.canvas.setAttribute('aria-hidden', 'true')
    this.listen()
    this.frame = requestAnimationFrame(this.tick)
  }

  // State from the member's World

  setWorld(world: World) {
    this.director.setWorld(world)
    this.district = world.activity.district
    this.dirty = true
  }

  setEvents(events: readonly WorldEvent[]) {
    this.director.setEvents(events)
  }

  visibleNeighbours(list: World['neighbours']) {
    return this.director.visibleNeighbours(list)
  }

  play(replay: Replay, onStep: (index: number, event: WorldEvent) => void, onEnd: () => void) {
    this.director.play(replay, onStep, onEnd)
    this.follow()
  }

  stopReplay() {
    this.director.stopReplay()
  }

  // Camera

  follow() {
    this.velocity = { x: 0, y: 0 }
    this.zooming = null
    const { min } = zoomLimits(this.view, this.options.art, this.density)
    const opening = openingZoom(this.view, this.options.art, this.options.art.characterHeight, this.density)
    this.goal = this.agentCamera(this.camera.zoom < min * 1.3 ? opening : Math.max(this.camera.zoom, opening * 0.8))
    this.setFollowing(true)
  }

  /** Brings a district to the middle, close enough to read. */
  lookAt(district: string) {
    const place = this.options.art.districts.find((item) => item.id === district)
    if (!place) return
    this.setFollowing(false)
    const opening = openingZoom(this.view, this.options.art, this.options.art.characterHeight, this.density)
    this.glideTo(lookingAt({ x: place.bounds.x + place.bounds.width / 2, y: place.bounds.y + place.bounds.height / 2 }, Math.max(this.camera.zoom, opening), this.view))
  }

  zoomBy(factor: number) {
    if (this.following && this.goal) {
      this.goal = { ...this.goal, zoom: this.limit(this.goal.zoom * factor) }
      return
    }
    const { insets } = this.view
    const at = { x: (this.view.width + insets.left - insets.right) / 2, y: (this.view.height + insets.top - insets.bottom) / 2 }
    const from = this.goal ?? this.camera
    this.glideTo(zoomAt(from, this.view, at, this.limit(from.zoom * factor)))
  }

  moveBy(dx: number, dy: number) {
    this.setFollowing(false)
    this.glideTo(panBy(this.goal ?? this.camera, dx, dy))
  }

  showAll() {
    this.setFollowing(false)
    this.glideTo({ x: this.options.art.width / 2, y: this.options.art.height / 2, zoom: 0 })
  }

  /** Controls floating over the map, in its own pixels. Labels keep clear of them. */
  setObstacles(obstacles: readonly Rect[]) {
    this.obstacles = obstacles
    this.dirty = true
  }

  setInsets(insets: Insets) {
    const { insets: old } = this.view
    if (old.top === insets.top && old.right === insets.right && old.bottom === insets.bottom && old.left === insets.left) return
    this.updateView({ ...this.view, insets })
  }

  /** Keep the overview fitted if a card changes height or the phone rotates. */
  private updateView(view: View) {
    const target = this.goal ?? this.camera
    const fitted = target.zoom <= zoomLimits(this.view, this.options.art, this.density).min * 1.001
    this.view = view
    if (!this.following) this.goal = this.clamp(fitted ? { ...target, zoom: 0 } : target)
    this.dirty = true
  }

  // Labels are HTML buttons placed over the canvas

  setLabels(elements: ReadonlyMap<string, HTMLElement>) {
    const next: typeof this.labels = new Map()
    for (const [id, element] of elements) next.set(id, { element, width: element.offsetWidth, height: element.offsetHeight, state: '', transform: '' })
    this.labels = next
    this.dirty = true
  }

  setFocus(id: string | null) {
    this.focused = id
    if (id) {
      const neighbour = this.director.views().find((actor) => actor.kind === 'neighbour' && actor.id === id)
      if (neighbour) {
        this.setFollowing(false)
        const zoom = openingZoom(this.view, this.options.art, this.options.art.characterHeight, this.density)
        this.glideTo(lookingAt(neighbour, Math.max(this.camera.zoom, zoom), this.view))
      }
    }
    this.dirty = true
  }

  stats(): StageStats {
    const { frames, total, worst } = this.timing
    this.timing.frames = this.timing.total = this.timing.worst = 0
    const tiles = [this.day, this.night].reduce((sum, layer) => sum + (layer?.tiles.filter((tile) => tile.texture).length ?? 0), 0)
    return { frames, averageMs: frames ? total / frames : 0, worstMs: worst, textureMB: this.textures.bytes / 1_048_576, tiles, zoom: this.camera.zoom, pixelRatio: this.density }
  }

  destroy() {
    if (this.closed) return
    this.closed = true
    cancelAnimationFrame(this.frame)
    for (const stop of this.cleanup) stop()
    this.water?.destroy()
    this.renderer.canvas.remove()
    this.root.destroy({ children: true })
    this.textures.close()
    // Also gives the graphics context back, so opening the World many times never runs out.
    this.renderer.destroy({ removeView: true, releaseGlobalResources: true })
  }

  // Setup

  private listen() {
    const { options } = this
    const { host } = options
    const { canvas } = this.renderer
    const lost = (event: Event) => {
      event.preventDefault()
      if (!this.closed) options.onLost()
    }
    canvas.addEventListener('webglcontextlost', lost)
    const resize = new ResizeObserver(() => this.resize())
    resize.observe(host)
    const seen = new IntersectionObserver((entries) => {
      this.onScreen = entries.at(-1)?.isIntersecting ?? true
      this.wake()
    })
    seen.observe(host)
    const wake = () => this.wake()
    document.addEventListener('visibilitychange', wake)
    this.cleanup.push(
      () => canvas.removeEventListener('webglcontextlost', lost),
      () => resize.disconnect(),
      () => seen.disconnect(),
      () => document.removeEventListener('visibilitychange', wake),
      listenForGestures(host, {
        onHold: () => {
          this.held = true
          this.velocity = { x: 0, y: 0 }
          this.zooming = null
          if (!this.following) this.goal = null
        },
        onDrag: (dx, dy) => {
          this.takeOver()
          this.velocity = { x: 0, y: 0 }
          this.zooming = null
          this.setCamera(panBy(this.camera, dx, dy))
        },
        onRelease: (x, y) => {
          this.held = false
          if (!this.options.still && Math.hypot(x, y) > 120) this.velocity = { x: Math.max(-3600, Math.min(3600, x)), y: Math.max(-3600, Math.min(3600, y)) }
        },
        onPinch: (at, dx, dy, factor) => {
          this.takeOver()
          this.setCamera(zoomAt(panBy(this.camera, dx, dy), this.view, at, this.limit(this.camera.zoom * factor)))
        },
        onZoom: (at, factor) => {
          this.held = false
          this.takeOver()
          this.zooming = { at, zoom: this.limit((this.zooming?.zoom ?? this.camera.zoom) * factor) }
        },
        onTap: (at) => {
          const target = this.hit(at)
          if (target) options.onTap(target)
        },
        onDoubleTap: (at) => {
          this.takeOver()
          const { max } = zoomLimits(this.view, this.options.art, this.density)
          const zoom = this.camera.zoom > max * 0.95 ? openingZoom(this.view, this.options.art, this.options.art.characterHeight, this.density) : this.limit(this.camera.zoom * 1.9)
          this.glideTo(zoomAt(this.camera, this.view, at, zoom))
        },
      }),
    )
  }

  private layer(source: Plate): Layer {
    // A 1656px-wide overview now exceeds 2048px vertically. Small GPUs
    // can still draw the whole coast from the preview and nearby tiles.
    const { gl } = this.renderer
    const limit = gl.getParameter(gl.MAX_TEXTURE_SIZE) as number
    const plate = { ...source, sizes: source.sizes.filter(({ width, height }) => Math.max(width, height) <= limit) }
    const root = new Container({ visible: false })
    const base = new Sprite({ visible: false })
    const tileRoot = new Container()
    root.addChild(base, tileRoot)
    this.ground.addChild(root)
    return { plate, root, base, level: -1, tileRoot, started: false, ready: false, tiles: plate.tiles.map((tile) => ({ loading: false, used: 0, rect: tile, src: tile.src })) }
  }

  private async fill(sprite: Sprite, src: string, size: { width: number; height: number }) {
    const texture = await this.textures.load(src, true)
    if (!texture || this.closed) return false
    const old = sprite.texture
    sprite.texture = texture
    sprite.width = size.width
    sprite.height = size.height
    sprite.visible = true
    this.dirty = true
    this.textures.release(old)
    return true
  }

  /** The smallest picture first so the island appears at once, then the one that suits the screen. */
  private async start(layer: Layer) {
    if (layer.started) return
    layer.started = true
    const { sizes } = layer.plate
    const sharp = Math.max(0, sizes.findIndex((size) => size.width >= 1500))
    for (const level of new Set([0, sharp])) {
      if (!(await this.fill(layer.base, sizes[level]!.src, this.options.art))) continue
      layer.level = level
      layer.ready = true
      if (!this.announcedReady) {
        this.announcedReady = true
        this.options.onReady()
      }
    }
  }

  // Every frame

  private wake() {
    this.last = 0
    if (!this.closed && !this.frame && this.running) this.frame = requestAnimationFrame(this.tick)
  }

  private get running() {
    return this.onScreen && document.visibilityState === 'visible'
  }

  private readonly tick = (now: number) => {
    this.frame = 0
    if (this.closed || !this.running) return
    this.frame = requestAnimationFrame(this.tick)
    const calm = this.director.settled && !this.goal && !this.zooming && !this.held && !this.velocity.x && !this.velocity.y
    if (calm && !this.dirty) {
      // Only water and leaves are moving, so half the frames look the same and save the battery.
      if (this.options.still ? now - this.drawn < 500 : now - this.drawn < 30) return
    }
    const began = performance.now()
    const dt = this.last ? Math.min((now - this.last) / 1000, 0.066) : 1 / 60
    this.last = now
    this.drawn = now
    this.time += dt
    this.dirty = false
    try {
      this.director.step(dt)
      this.moveCamera(dt)
      this.paint(dt)
      this.renderer.render({ container: this.root })
      Ticker.system.update()
    } catch {
      // A frozen map would look like an agent that stopped. Start again, or show the picture.
      cancelAnimationFrame(this.frame)
      this.frame = 0
      return this.options.onLost()
    }
    const spent = performance.now() - began
    this.timing.frames++
    this.timing.total += spent
    this.timing.worst = Math.max(this.timing.worst, spent)
  }

  private moveCamera(dt: number) {
    if (this.following) this.goal = this.clamp(this.agentCamera((this.goal ?? this.camera).zoom))
    if (this.zooming) {
      const { at, zoom } = this.zooming
      const next = this.options.still ? zoom : this.camera.zoom * Math.pow(zoom / this.camera.zoom, 1 - Math.exp(-dt / 0.07))
      this.setCamera(zoomAt(this.camera, this.view, at, next))
      if (Math.abs(next / zoom - 1) < 0.002) this.zooming = null
    } else if (this.goal && !(this.held && !this.following)) {
      this.camera = this.options.still ? this.goal : glide(this.camera, this.goal, dt, this.following ? 0.3 : 0.2)
      if (!this.following && isNear(this.camera, this.goal)) this.goal = null
    } else if (this.velocity.x || this.velocity.y) {
      const before = this.camera
      this.setCamera(panBy(this.camera, this.velocity.x * dt, this.velocity.y * dt))
      this.velocity.x = this.camera.x === before.x ? 0 : coast(this.velocity.x, dt)
      this.velocity.y = this.camera.y === before.y ? 0 : coast(this.velocity.y, dt)
    }
  }

  private paint(dt: number) {
    const { art } = this.options
    if (this.time - this.lightAt > 20) {
      this.lightAt = this.time
      this.light = this.readLight()
    }
    const { night, tint, character } = this.light
    const { camera, view } = this
    this.map.scale.set(camera.zoom)
    this.map.position.set(view.width / 2 - camera.x * camera.zoom, view.height / 2 - camera.y * camera.zoom)
    const seen = visible(camera, view)

    const mix = this.night ? night : 0
    this.renderer.background.color = blend(art.day.water, art.night?.water ?? art.day.water, mix, tint)
    this.ground.tint = tint
    // Day stays underneath until the night picture has arrived.
    this.show(this.day, mix < 1 || !this.night?.ready, 1, seen)
    if (this.night) this.show(this.night, mix > 0, mix, seen)
    for (const cover of this.covers) {
      cover.day.tint = tint
      cover.day.visible = cover.day.texture.width > 1 && (mix < 1 || !cover.night)
      if (!cover.night) continue
      cover.night.tint = tint
      cover.night.alpha = mix
      cover.night.visible = cover.night.texture.width > 1 && mix > 0
    }

    const actors = this.director.views()
    const present = new Set<string>()
    for (const actor of actors) {
      present.add(actor.id)
      let figure = this.people.get(actor.id)
      if (!figure) {
        figure = new Figure(this.shadow, this.textures, art.characterHeight, () => (this.dirty = true))
        this.people.set(actor.id, figure)
        this.sorted.addChild(figure.container)
      }
      figure.update(actor, this.options.still)
      figure.container.tint = character
    }
    for (const [id, figure] of this.people) {
      if (present.has(id)) continue
      figure.destroy()
      this.people.delete(id)
    }

    this.water?.update(this.options.still ? 0 : this.time % 1000, mix, tint)
    this.ambient?.update(dt, seen, mix)
    this.placeLabels(actors)
  }

  private show(layer: Layer, on: boolean, alpha: number, seen: Rect) {
    layer.root.visible = on
    layer.root.alpha = alpha
    if (!on) {
      this.trim(layer, 0)
      return
    }
    void this.start(layer)
    const base = layer.plate.sizes[layer.level]
    const sharp = this.camera.zoom * this.density
    const needed = !!base && (layer.level > 0 || layer.plate.sizes.length === 1) && sharp > (base.width / this.options.art.width) * STRETCH
    layer.tileRoot.visible = needed
    if (!needed) return
    let loading = layer.tiles.filter((tile) => tile.loading).length
    for (const tile of layer.tiles) {
      const { rect } = tile
      const inside = rect.x < seen.x + seen.width && rect.x + rect.width > seen.x && rect.y < seen.y + seen.height && rect.y + rect.height > seen.y
      if (!inside) continue
      tile.used = this.time
      if (tile.sprite && tile.sprite.alpha < 1) {
        tile.sprite.alpha = Math.min(1, tile.sprite.alpha + (this.options.still ? 1 : 0.08))
        this.dirty = true
      }
      if (tile.texture || tile.loading || loading >= 3) continue
      loading++
      tile.loading = true
      void this.textures.load(tile.src).then((texture) => {
        if (this.closed) return
        // Try again in a while; the softer picture underneath is still there.
        if (!texture) return void setTimeout(() => (tile.loading = false), 5000)
        tile.loading = false
        tile.texture = texture
        tile.sprite = new Sprite({ texture, x: rect.x, y: rect.y, width: rect.width, height: rect.height, alpha: 0 })
        layer.tileRoot.addChild(tile.sprite)
        this.dirty = true
      })
    }
    this.trim(layer, this.phone ? 6 : 12)
  }

  /** Lets go of the tiles not seen for longest, keeping `spare` at most. Tiles on screen always stay. */
  private trim(layer: Layer, spare: number) {
    const loaded = layer.tiles.filter((tile) => tile.texture)
    if (loaded.length <= spare) return
    for (const tile of loaded.sort((a, b) => a.used - b.used).slice(0, loaded.length - spare)) {
      if (tile.used === this.time) continue
      tile.sprite?.destroy()
      this.textures.release(tile.texture!)
      tile.sprite = tile.texture = undefined
    }
  }

  private placeLabels(actors: readonly ActorView[]) {
    if (!this.labels.size) return
    const { art } = this.options
    const { camera, view } = this
    const { insets } = view
    const area = { x: insets.left, y: insets.top, width: view.width - insets.left - insets.right, height: view.height - insets.top - insets.bottom }
    const boxes: LabelBox[] = []
    const bodies: Rect[] = []
    for (const actor of actors) {
      const figure = this.people.get(actor.id)!
      const feet = toScreen(camera, view, actor)
      const height = figure.height * camera.zoom
      const width = figure.width * camera.zoom
      const lead = actor.kind !== 'neighbour'
      if (lead) bodies.push({ x: feet.x - width / 2, y: feet.y - height * 0.9, width, height: height * 0.9 })
      const label = this.labels.get(actor.id)
      if (label) boxes.push({ id: actor.id, x: feet.x, y: feet.y - height - 3, width: label.width, height: label.height, priority: actor.kind === 'agent' ? 90 : lead ? 80 : 5 })
    }
    for (const district of art.districts) {
      const label = this.labels.get(district.id)
      if (!label) continue
      const at = toScreen(camera, view, district.label)
      const middle = toScreen(camera, view, { x: district.bounds.x + district.bounds.width / 2, y: district.bounds.y + district.bounds.height / 2 })
      // While most of the building is in view its name stays on screen too, sliding along the edge.
      if (middle.x > area.x && middle.x < area.x + area.width && middle.y > area.y && middle.y < area.y + area.height) {
        at.x = Math.max(area.x + label.width / 2 + 8, Math.min(area.x + area.width - label.width / 2 - 8, at.x))
        at.y = Math.max(area.y + label.height + 8, at.y)
      }
      boxes.push({ id: district.id, ...at, width: label.width, height: label.height, priority: district.id === this.district ? 40 : 20 })
    }
    for (const box of boxes) if (box.id === this.focused) box.priority = 100
    this.placed = layoutLabels(boxes, [...bodies, ...this.obstacles], area, this.placed)
    const grid = this.density
    for (const box of boxes) {
      const label = this.labels.get(box.id)!
      const spot = this.placed.get(box.id)!
      const actor = box.priority === 5 || box.priority >= 80 ? actors.find((item) => item.id === box.id) : undefined
      const state = spot.shown ? (actor && actor.alpha < 0.5 ? 'hidden' : 'shown') : actor || !spot.clear ? 'hidden' : 'dot'
      if (state !== label.state) label.element.dataset.state = label.state = state
      const transform = `translate3d(${Math.round((spot.x - box.width / 2) * grid) / grid}px,${Math.round((spot.y - box.height) * grid) / grid}px,0)`
      if (transform !== label.transform) label.element.style.transform = label.transform = transform
    }
  }

  // Helpers

  private hit(at: Point): Target | null {
    const point = toWorld(this.camera, this.view, at)
    // A finger needs at least 44 pixels to aim at, however far out the map is.
    const reach = 22 / this.camera.zoom
    const order = { agent: 0, partner: 1, neighbour: 2 }
    for (const actor of [...this.director.views()].sort((a, b) => order[a.kind] - order[b.kind])) {
      const figure = this.people.get(actor.id)
      if (!figure) continue
      const halfWidth = Math.max(figure.width / 2, reach)
      const halfHeight = Math.max(figure.height / 2, reach)
      if (Math.abs(point.x - actor.x) <= halfWidth && Math.abs(point.y - (actor.y - figure.height / 2)) <= halfHeight) {
        return actor.kind === 'neighbour' ? { kind: 'neighbour', id: actor.id } : { kind: actor.kind }
      }
    }
    const inside = this.options.art.districts
      .filter(({ bounds }) => point.x >= bounds.x && point.x <= bounds.x + bounds.width && point.y >= bounds.y && point.y <= bounds.y + bounds.height)
      .sort((a, b) => Math.hypot(a.x - point.x, a.y - point.y) - Math.hypot(b.x - point.x, b.y - point.y))
    return inside[0] ? { kind: 'district', id: inside[0].id } : null
  }

  private agentCamera(zoom: number): Camera {
    const at = this.director.position ?? { x: this.options.art.width / 2, y: this.options.art.height / 2 }
    return lookingAt({ x: at.x, y: at.y - this.options.art.characterHeight * 0.7 }, zoom, this.view)
  }

  private clamp(camera: Camera) {
    return clampCamera(camera, this.view, this.options.art, this.density)
  }

  private limit(zoom: number) {
    const { min, max } = zoomLimits(this.view, this.options.art, this.density)
    return Math.min(max, Math.max(min, zoom))
  }

  private setCamera(camera: Camera) {
    this.camera = this.clamp(camera)
    this.dirty = true
  }

  private glideTo(camera: Camera) {
    this.velocity = { x: 0, y: 0 }
    this.zooming = null
    this.goal = this.clamp(camera)
    this.dirty = true
  }

  /** The member moved the map themselves, so stop following. */
  private takeOver() {
    this.setFollowing(false)
    this.goal = null
  }

  private setFollowing(following: boolean) {
    if (this.following === following) return
    this.following = following
    if (!following) this.goal = null
    this.options.onFollowing(following)
  }

  private resize() {
    const { clientWidth: width, clientHeight: height } = this.options.host
    if (!width || !height || this.closed) return
    this.renderer.resize(width, height, this.density)
    this.updateView({ ...this.view, width, height })
    this.setCamera(this.camera)
    this.wake()
  }

  private readLight() {
    return daylightAt(hourIn(this.options.timezone, this.options.now()), this.options.art.phases)
  }
}

function blend(a: string, b: string, t: number, tint: number): number {
  const from = Number.parseInt(a.slice(1), 16)
  const to = Number.parseInt(b.slice(1), 16)
  return [16, 8, 0].reduce((color, shift) => {
    const x = (from >> shift) & 255
    const y = (to >> shift) & 255
    return (color << 8) | Math.round(((x + (y - x) * t) * ((tint >> shift) & 255)) / 255)
  }, 0)
}
