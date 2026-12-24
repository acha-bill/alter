import type { WorldArt } from './art'
import { type ActorView, type Director, walkSpeed } from './director'
import { publicPlaces, publicWalkers, type World } from './events'
import { along, findPath, smooth, toRoute, type Route } from './graph'

type Ambient = NonNullable<World['ambient']>
type Resident = Ambient['residents'][number]
type Settings = Ambient['settings']
type View = Omit<ActorView, 'kind' | 'conversation' | 'speaking'> & { kind: 'scenery' }

export function population(settings: Settings, visible: number) {
  const limit = !settings.automatic || visible <= 5 ? 50 : visible <= 10 ? 7 : visible <= 15 ? 4 : visible <= 20 ? 2 : 0
  return settings.enabled ? Math.max(0, Math.min(settings.maximum, limit)) : 0
}

function hash(id: string) {
  let value = 2166136261
  for (const c of id) value = Math.imul(value ^ c.charCodeAt(0), 16777619)
  return value >>> 0
}

function periodAt(seconds: number) {
  const hour = new Date(seconds * 1000).getUTCHours()
  return hour < 6 || hour >= 22 ? 'night' : hour < 12 ? 'morning' : hour < 18 ? 'afternoon' : 'evening'
}

/** A deterministic walk between two rests. Route endpoints are computed at
 * the exact boundary so even a change of schedule cannot cause a jump. */
class Walk {
  private readonly seed: number
  private readonly moving: number
  private readonly period: number
  private readonly offset: number
  private readonly places: string[]
  private readonly valid: Set<string>
  private resting?: { period: string; node: string }
  private readonly speed: number
  private leg?: { slot: number; route: Route; passes: number }

  constructor(private readonly director: Director, art: WorldArt, private readonly settings: Settings, private readonly config: Resident) {
    this.seed = hash(config.id)
    const between = (key: string, min: number, max: number) => min + hash(config.id + key) % (max - min + 1)
    this.moving = Math.max(1, config.move || between('move', settings.move_min, settings.move_max))
    const idle = config.idle || between('idle', settings.idle_min, settings.idle_max)
    this.period = this.moving + Math.max(1, idle * { low: 1.5, normal: 1, high: 0.65 }[settings.activity])
    this.offset = this.seed % this.period
    this.speed = walkSpeed(art.characterHeight)
    this.valid = publicPlaces(art)
    this.places = config.districts.filter((id) => this.valid.has(id))
  }

  private stop(slot: number, stillAt?: number) {
    const still = stillAt !== undefined
    const period = periodAt(stillAt ?? slot * this.period - this.offset)
    if (still && this.resting?.period === period) return this.resting.node
    const preferred = this.settings.schedule && this.config.schedule[period]
    const anchor = preferred && this.valid.has(preferred) ? preferred : undefined
    const choices = this.places.filter((id) => id !== anchor)
    const index = still ? 0 : anchor ? Math.floor(slot / 2) : slot
    const district = anchor && (still || slot % 2 === 0 || !choices.length) ? anchor : choices[(index + this.seed) % choices.length]
    if (!district) return
    const stops = this.director.localStops(this.director.spot(district))
    // Offset the resting point along the path so entrances remain free.
    const indexOnPath = stops.length === 1 ? 0 : 1 + (this.seed + (still ? 0 : slot)) % (stops.length - 1)
    const node = stops[indexOnPath]!.node
    if (still) this.resting = { period, node }
    return node
  }

  private journey(slot: number): Walk['leg'] {
    const from = this.stop(slot)
    const to = this.stop(slot + 1)
    const graph = this.director.graph
    if (!from || !to) return
    const path = findPath(graph, from, to)
    if (!path) return
    const distance = this.speed * { relaxed: 0.75, normal: 1, brisk: 1.35 }[this.config.pace] * this.moving
    const trace = (nodes: string[]) => toRoute(smooth(nodes.map((node) => graph.nodes[node]!)))
    let route = trace(path)
    // On a long outing, visit another configured venue instead of repeatedly
    // retracing a short stretch of pavement between neighbouring doors.
    if (route.length * 2 < distance && this.places.length > 2) {
      const via = this.places[(this.seed + slot) % this.places.length]!
      const middle = this.director.spot(via).node
      const first = findPath(graph, from, middle)
      const last = findPath(graph, middle, to)
      if (first && last) {
        const detour = trace([...first, ...last.slice(1)])
        if (detour.length <= distance && detour.length > route.length) route = detour
      }
    }
    // Fit complete outward/return walks into the configured duration. An odd
    // number of passes always ends at the next stop, even after a reload.
    const passes = 1 + 2 * Math.floor(distance / Math.max(1, route.length) / 2)
    return { slot, route, passes }
  }

  view(seconds: number, still: boolean, alpha: number): View | undefined {
    const { id, avatar_id, accent, accessory } = this.config
    const slot = Math.floor((seconds + this.offset) / this.period)
    const base = { id: 'scenery:' + id, kind: 'scenery', look: { name: '', avatar_id, accent, accessory }, alpha } as const
    if (still) {
      const stop = this.stop(slot, seconds)
      if (!stop) return
      return { ...base, ...this.director.graph.nodes[stop]!, motion: 'idle', facing: 1, time: 0 }
    }
    if (this.leg?.slot !== slot) this.leg = this.journey(slot)
    if (!this.leg) return
    const { route, passes } = this.leg
    const elapsed = seconds + this.offset - slot * this.period
    if (elapsed >= this.moving || !route.length) {
      return { ...base, ...route.points.at(-1)!, motion: 'idle', facing: 1, time: Math.max(0, elapsed - this.moving) }
    }
    const progress = elapsed / this.moving * passes
    const backwards = Math.floor(progress) % 2 === 1
    const fraction = progress % 1
    const at = along(route, (backwards ? 1 - fraction : fraction) * route.length)
    return { ...base, x: at.x, y: at.y, facing: (backwards ? -at.dx : at.dx) < 0 ? -1 : 1, motion: 'walk', time: progress * route.length / this.speed }
  }
}

type Entry = { walk: Walk; revision: number; appeared: number; leaving?: number }

/** Render-only layer. Never becomes a Director actor, interaction target,
 * activity, conversation, or an input to the visible member count. */
export class Residents {
  private readonly entries = new Map<string, Entry>()
  private origin?: number

  constructor(private readonly art: WorldArt, private readonly director: Director, private readonly still: boolean) {}

  setWorld(world: World, now: number) {
    const ambient = world.ambient
    const server = Date.parse(ambient?.server_time ?? '') / 1000
    if (!ambient?.settings.enabled || !Number.isFinite(server)) {
      this.entries.clear()
      this.origin = undefined
      return
    }
    // A monotonic browser clock between polls avoids device clock skew.
    const first = this.origin === undefined
    if (this.origin === undefined || Math.abs(server - now - this.origin) > 1) this.origin = server - now
    const limit = population(ambient.settings, publicWalkers(world, this.art).length)
    const wanted = ambient.residents.slice(0, limit)
    const ids = new Set(wanted.map(({ id }) => id))
    for (const [id, entry] of this.entries) {
      if (ids.has(id)) continue
      if (this.still) this.entries.delete(id)
      else entry.leaving ??= now
    }
    for (const resident of wanted) {
      const entry = this.entries.get(resident.id)
      if (entry?.revision === ambient.revision) {
        entry.leaving = undefined
        continue
      }
      const walk = new Walk(this.director, this.art, ambient.settings, resident)
      const appeared = entry?.appeared ?? (first || this.still ? now - 1 : now + hash(resident.id) % 2000 / 1000)
      this.entries.set(resident.id, { walk, revision: ambient.revision, appeared })
    }
  }

  views(now: number): View[] {
    if (this.origin === undefined) return []
    const views: View[] = []
    for (const [id, entry] of this.entries) {
      const alpha = Math.min(1, now - entry.appeared, entry.leaving === undefined ? 1 : 1 - (now - entry.leaving))
      if (alpha <= 0) {
        if (entry.leaving !== undefined) this.entries.delete(id)
        continue
      }
      const view = entry.walk.view(this.origin + now, this.still, alpha)
      if (view) views.push(view)
    }
    return views
  }
}
