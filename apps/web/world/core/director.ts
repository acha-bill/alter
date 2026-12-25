import type { AvatarMotion, Point } from '@/lib/art'
import type { Occluder, WorldArt } from './art'
import { companions, publicPlaces, publicWalkers, whereabouts, type AgentLook, type World, type WorldEvent } from './events'
import { along, buildGraph, findPath, nearestNode, smooth, toRoute, type Graph, type Route } from './graph'
import type { Replay } from './replay'

/** One character as it should be drawn right now. `x` and `y` are where its feet touch the ground. */
export type ActorView = Point & {
  id: string
  kind: 'agent' | 'partner' | 'neighbour' | 'walker'
  look: AgentLook
  facing: 1 | -1
  motion: AvatarMotion
  /** Seconds spent in this motion, already scaled so feet and ground agree. */
  time: number
  alpha: number
  /** Only present on a complete, visible group with published conversation. */
  conversation?: string
  speaking?: boolean
}

/** Seconds one pass of the walk frames takes, and the ground it covers as a share of a character's height. */
const WALK_CYCLE = 4 / 6
const STRIDE = 0.79
const REPLAY_PACE = 1.8

export const walkSpeed = (height: number) => height * STRIDE / WALK_CYCLE

type Spot = { node: string; at: Point }
type Walker = NonNullable<World['walkers']>[number]
type Neighbour = World['neighbours'][number]
type Placed = { actor: Actor; destination: Spot; district?: string }
type Step = { do: 'walk'; to: string; pair?: boolean } | { do: 'act'; motion: AvatarMotion; seconds: number }

class Actor {
  x = 0
  y = 0
  facing: 1 | -1 = 1
  motion: AvatarMotion = 'idle'
  time = 0
  alpha = 0
  leaving = false
  conversation?: string
  private route: Route | null = null
  private travelled = 0

  constructor(readonly id: string, readonly kind: ActorView['kind'], public look: AgentLook, private readonly height: number) {}

  get walking() {
    return this.route !== null
  }

  stand(at: Point) {
    this.route = null
    this.x = at.x
    this.y = at.y
    this.play('idle')
  }

  walk(points: readonly Point[]) {
    const route = toRoute(smooth(points))
    if (route.length < 2) return this.stand(points.at(-1) ?? this)
    this.route = route
    this.travelled = 0
    this.play('walk')
  }

  play(motion: AvatarMotion) {
    if (this.motion === motion) return
    this.motion = motion
    this.time = 0
  }

  face(other: Point) {
    if (Math.abs(other.x - this.x) > 1) this.facing = other.x > this.x ? 1 : -1
  }

  step(dt: number, pace: number) {
    this.alpha = this.leaving ? Math.max(0, this.alpha - dt / 0.5) : Math.min(1, this.alpha + dt / 0.35)
    if (!this.route) {
      this.time += dt
      return
    }
    // Keep short walks natural. On trips longer than twelve seconds, pick up
    // the pace without cutting corners or sliding between footfalls.
    const speed = walkSpeed(this.height)
    const brisk = Math.min(1.7, Math.max(1, this.route.length / speed / 12))
    const elapsed = dt * Math.min(2.4, pace * brisk)
    this.time += elapsed
    this.travelled += speed * elapsed
    const at = along(this.route, this.travelled)
    this.x = at.x
    this.y = at.y
    // Looks a little ahead so a winding path does not flip the figure back and forth.
    const ahead = along(this.route, this.travelled + this.height * 0.5).x - at.x
    if (Math.abs(ahead) > this.height * 0.14) this.facing = ahead > 0 ? 1 : -1
    if (this.travelled >= this.route.length) {
      this.route = null
      this.play('idle')
    }
  }

  view(): ActorView {
    const view: ActorView = { id: this.id, kind: this.kind, look: this.look, x: this.x, y: this.y, facing: this.facing, motion: this.motion, time: this.time, alpha: this.alpha }
    if (this.conversation) {
      view.conversation = this.conversation
      view.speaking = this.motion === 'talk'
    }
    return view
  }
}

type Options = {
  /** Reduced motion: characters appear where they are instead of walking there. */
  still?: boolean
  maxNeighbours?: number
}

/**
 * Turns the member's World state and events into characters on the map. The state says
 * where everyone ends up; events only decide what is acted out on the way. Nothing is
 * shown that neither of them contains.
 */
export class Director {
  readonly graph: Graph
  private agent: Actor | null = null
  private partners: Actor[] = []
  private neighbours = new Map<string, Placed>()
  private walkers = new Map<string, Placed>()
  private world: World | null = null
  private seen = 0
  private queue: { event: WorldEvent; steps: Step[]; index?: number }[] = []
  private steps: Step[] = []
  private wait = 0
  private jump: Point | null = null
  private clock = 0
  private stroll: { stops: Spot[]; recent: string[]; leaveAt: number | null } | null = null
  private readonly spots = new Map<string, Spot>()
  private readonly neighbourPositions: Point[]
  private replaying: { onStep: (index: number, event: WorldEvent) => void; onEnd: () => void } | null = null

  constructor(private readonly art: WorldArt, private readonly options: Options = {}) {
    this.graph = buildGraph(art.nodes, art.paths)
    this.neighbourPositions = neighbourSpots(art, this.graph, (id) => this.spot(id).at, options.maxNeighbours ?? 12)
  }

  get isReplaying() {
    return this.replaying !== null
  }

  /** Nobody is moving or about to, so the picture only changes with the camera. */
  get settled() {
    return !this.replaying && !this.queue.length && !this.steps.length && !this.wait && !this.jump && !this.actors().some((actor) => actor.walking || (actor.leaving ? actor.alpha > 0 : actor.alpha < 1))
  }

  setWorld(world: World, selectedWalker?: string) {
    const first = !this.world
    const before = this.world?.activity
    const after = world.activity
    if (before?.state !== after.state || before.district !== after.district || before.intention_id !== after.intention_id) {
      this.stopStroll()
      // A walk across the island can take half a minute. A call home or
      // a real search interrupts a casual trip even before the first stop.
      if (!this.replaying && before?.state === 'exploring' && !before.intention_id && this.agent?.walking) this.agent.stand(this.agent)
    }
    if (!this.replaying && after.encounter_id && before?.encounter_id !== after.encounter_id) {
      // The current encounter takes precedence over animating an older search or walk.
      this.steps = []
      this.queue = []
      this.wait = 0
      this.jump = null
      if (this.agent) {
        this.agent.leaving = false
        this.agent.stand(this.agent)
      }
    }
    if (!this.replaying && before?.encounter_id && before.encounter_id !== after.encounter_id) this.dismissPartners()
    this.world = world
    this.setOthers(world, selectedWalker)
    if (!this.agent) this.agent = new Actor('agent', 'agent', lookOfAgent(world.agent), this.art.characterHeight)
    this.agent.look = lookOfAgent(world.agent)
    if (first) {
      this.seen = world.last_seq
      this.agent.stand(this.pose().at)
      this.settle(true)
    }
  }

  /** Acts out events that happened since the last call. Older ones are history. */
  setEvents(events: readonly WorldEvent[]) {
    if (!this.world) return
    const fresh = events.filter((event) => event.seq > this.seen).sort((a, b) => a.seq - b.seq)
    if (!fresh.length) return
    this.seen = fresh.at(-1)!.seq
    if (this.replaying || this.world.activity.encounter_id) return
    this.stopStroll()
    // After a long gap only the latest moments are worth walking through.
    this.queue = [...this.queue, ...fresh.map((event) => ({ event, steps: this.liveSteps(event) }))].slice(-4)
  }

  play(replay: Replay, onStep: (index: number, event: WorldEvent) => void, onEnd: () => void) {
    if (!this.agent || !replay.events.length) return onEnd()
    this.stopStroll()
    this.replaying = { onStep, onEnd }
    this.steps = []
    this.wait = 0
    this.dismissPartners()
    this.queue = replay.events.map((event, index) => ({ event, index, steps: [...stepsFor(event), { do: 'act', motion: 'idle', seconds: reading(event.text) }] }))
    this.jump = this.spot(replay.from).at
  }

  stopReplay() {
    if (!this.replaying) return
    const { onEnd } = this.replaying
    this.replaying = null
    this.queue = []
    this.steps = []
    this.wait = 0
    const { at } = this.pose()
    const near = this.agent && Math.hypot(this.agent.x - at.x, this.agent.y - at.y) < this.art.characterHeight
    if (!near || this.agent?.walking) this.jump = at
    onEnd()
  }

  step(dt: number) {
    const { agent } = this
    if (!agent || !this.world) return
    this.clock += dt
    const pace = this.replaying ? REPLAY_PACE : 1
    if (this.jump) {
      agent.leaving = true
      agent.step(dt * 2, pace)
      if (agent.alpha <= 0 || this.options.still) {
        agent.stand(this.jump)
        agent.leaving = false
        this.jump = null
      }
    } else {
      agent.step(dt, pace)
      if (!agent.walking) this.direct(dt)
    }
    for (const partner of this.partners) partner.step(dt, 1)
    if (this.partners.some((partner) => partner.leaving && partner.alpha <= 0)) {
      this.partners = this.partners.filter((partner) => !partner.leaving || partner.alpha > 0)
    }
    for (const { actor } of this.others()) actor.step(dt, 1)
  }

  views(): ActorView[] {
    return this.actors().map((actor) => actor.view())
  }

  /** Where the agent's feet are. */
  get position(): Point | null {
    return this.agent && { x: this.agent.x, y: this.agent.y }
  }

  /** Where someone stands when they are in a district. Never behind something painted in front. */
  spot(district: string): Spot {
    const known = this.spots.get(district) ?? this.findSpot(district)
    this.spots.set(district, known)
    return known
  }

  private findSpot(district: string): Spot {
    const place = this.art.districts.find((item) => item.id === district) ?? this.art.districts.find((item) => item.id === 'plaza') ?? this.art.districts[0]
    const start = place?.entry ?? Object.keys(this.graph.nodes)[0] ?? ''
    const queue = [start]
    const visited = new Set(queue)
    while (queue.length) {
      const node = queue.shift()!
      const at = this.graph.nodes[node]
      if (at && !this.art.occluders.some((item) => hides(item, at, this.art.characterHeight))) return { node, at }
      for (const edge of this.graph.edges[node] ?? []) {
        if (visited.has(edge.to)) continue
        visited.add(edge.to)
        queue.push(edge.to)
      }
    }
    return { node: start, at: this.graph.nodes[start] ?? { x: this.art.width / 2, y: this.art.height / 2 } }
  }

  private actors(): Actor[] {
    return [...this.others().map(({ actor }) => actor), ...this.partners, ...(this.agent ? [this.agent] : [])]
  }

  /** Everyone else on the map: connected people's agents, then the public walkers. */
  private others(): Placed[] {
    return [...this.neighbours.values(), ...this.walkers.values()]
  }

  /** With the other agent's look known, both meet and talk for real, so nothing is mimed alone first. */
  private liveSteps(event: WorldEvent): Step[] {
    const steps = stepsFor(event)
    const meeting = event.kind === 'candidate_found' || event.kind === 'investigation_started'
    return meeting && this.pairs ? steps.filter((step) => step.do === 'walk') : steps
  }

  private direct(dt: number) {
    const agent = this.agent!
    if (this.wait > 0) {
      this.wait = Math.max(0, this.wait - dt)
      return
    }
    const step = this.steps.shift()
    if (step?.do === 'walk') return this.send(this.spot(step.to))
    if (step) {
      agent.play(step.motion)
      this.wait = step.seconds
      return
    }
    const next = this.queue.shift()
    if (next) {
      this.steps = next.steps
      if (next.index !== undefined) this.replaying?.onStep(next.index, next.event)
      return
    }
    if (this.replaying) return this.stopReplay()
    this.settle(false)
  }

  /** Where the state itself puts the agent. */
  private pose(): Spot {
    return this.spot(whereabouts(this.world!))
  }

  /** Where a partner stands: next to the agent, on whichever side has more path under it. */
  private beside(at: Point): Point {
    const reach = this.art.characterHeight * 0.86
    const [right, left] = [1, -1].map((side) => ({ x: at.x + side * reach, y: at.y }))
    return this.offPath(left!) < this.offPath(right!) * 0.8 ? left! : right!
  }

  /** Distance to the nearest point of any path. */
  private offPath(point: Point): number {
    let nearest = Infinity
    for (const [a, b] of this.art.paths) {
      const from = this.graph.nodes[a]!
      const to = this.graph.nodes[b]!
      const length = Math.hypot(to.x - from.x, to.y - from.y) || 1
      const t = Math.min(1, Math.max(0, ((point.x - from.x) * (to.x - from.x) + (point.y - from.y) * (to.y - from.y)) / length ** 2))
      nearest = Math.min(nearest, Math.hypot(from.x + (to.x - from.x) * t - point.x, from.y + (to.y - from.y) * t - point.y))
    }
    return nearest
  }

  private get pairs() {
    const { state, partner } = this.world!.activity
    return Boolean(partner) && (state === 'investigating' || state === 'waiting')
  }

  private settle(immediately: boolean) {
    const agent = this.agent!
    const { state, encounter_id, speaker, phase } = this.world!.activity
    const pose = this.pose()
    const atPose = Math.hypot(agent.x - pose.at.x, agent.y - pose.at.y) < 2
    const others = companions(this.world!.activity)
    if (this.partners.some((actor, index) => !others[index] || !sameLook(actor.look, others[index]!))) this.dismissPartners()
    if (!atPose && !this.stroll) return this.send(pose)

    if (others.length) {
      if (this.partners.some((actor) => actor.leaving)) return agent.play('idle')
      while (this.partners.length < others.length) {
        const second = this.partners.length === 1
        const beside = this.beside(pose.at)
        if (second) beside.x = pose.at.x * 2 - beside.x
        const actor = new Actor(second ? 'companion' : 'partner', 'partner', others[this.partners.length]!, this.art.characterHeight)
        actor.stand(beside)
        if (!immediately && !this.options.still) {
          const approach = this.approach(pose.node, beside.x > pose.at.x ? 1 : -1)
          actor.stand(approach)
          actor.walk([approach, beside])
        }
        this.partners.push(actor)
      }
      const group = [agent, ...this.partners]
      // Search snapshots have no turn information. Only those use the legacy idle animation.
      const speaking = encounter_id ? speaker : this.clock % 9 < 4.5 ? 0 : 1
      const voice = speaking === undefined ? undefined : group[speaking]
      const approaching = this.partners.find((actor) => actor.walking)
      for (const actor of group) {
        if (actor.walking) continue
        actor.face(actor === agent ? (approaching ?? (voice && voice !== agent ? voice : this.partners[0]!)) : agent)
        if (state === 'waiting') actor.play('idle')
        else if (approaching || phase === 'greeting' || phase === 'goodbye') actor.play('greet')
        else actor.play(actor === voice ? 'talk' : 'idle')
      }
      return
    }

    agent.play(state === 'paused' ? 'rest' : 'idle')
    if (state === 'exploring' && !this.options.still) this.explore(pose)
  }

  private send(spot: Spot) {
    const agent = this.agent!
    if (Math.hypot(agent.x - spot.at.x, agent.y - spot.at.y) < 2) return
    const from = nearestNode(this.graph, agent)
    const path = from && findPath(this.graph, from, spot.node)
    if (this.options.still || !path) {
      this.jump = spot.at
      return
    }
    agent.walk([{ x: agent.x, y: agent.y }, ...path.map((id) => this.graph.nodes[id]!), spot.at])
  }

  /** A point on the path about two steps from `node`, on the side the partner will stand if there is one. */
  private approach(node: string, side: number): Point {
    const at = this.graph.nodes[node]!
    const wanted = this.art.characterHeight * 1.8
    const score = (point: Point) => Math.abs(Math.hypot(point.x - at.x, point.y - at.y) - wanted) + ((point.x - at.x) * side < 0 ? wanted : 0)
    return Object.values(this.graph.nodes).reduce((best, point) => (score(point) < score(best) ? point : best), at)
  }

  /** Only use paths connected to this entrance. A nearby path across the water may be another district. */
  localStops(origin: Spot): Spot[] {
    const { characterHeight: height, districts, occluders } = this.art
    const visited = new Set(districts.map((place) => place.entry))
    visited.add(origin.node)
    const stops = [origin]
    const queue = [origin.node]
    for (const node of queue) {
      for (const { to } of this.graph.edges[node] ?? []) {
        if (visited.has(to)) continue
        visited.add(to)
        const at = this.graph.nodes[to]!
        if (Math.hypot(at.x - origin.at.x, at.y - origin.at.y) > height * 2.5) continue
        // Walk under a canopy if needed, but only pause where the solo agent is visible.
        queue.push(to)
        if (!occluders.some((item) => hides(item, at, height, height * 0.32))) stops.push({ node: to, at })
      }
    }
    return stops
  }

  private explore(origin: Spot) {
    if (!this.stroll) this.stroll = { stops: this.localStops(origin), recent: [origin.node], leaveAt: null }
    const walk = this.stroll
    // Start the pause on arrival, independent of the length of the previous walk or a data refresh.
    walk.leaveAt ??= this.clock + 2.5 + Math.random() * 4
    if (this.clock < walk.leaveAt) return
    walk.leaveAt = null
    const occupied = this.others().map(({ destination }) => destination.at)
    const free = walk.stops.filter(({ at }) => occupied.every((other) => Math.hypot(other.x - at.x, other.y - at.y) > this.art.characterHeight * 0.8))
    // With just two free stops, wait here instead of pacing back and forth.
    if (free.length < 3) return
    walk.recent = walk.recent.slice(-Math.max(2, Math.min(4, free.length - 2)))
    const next = free.filter(({ node }) => !walk.recent.includes(node))
    const destination = next[Math.floor(Math.random() * next.length)]!
    walk.recent.push(destination.node)
    this.send(destination)
  }

  private stopStroll() {
    if (!this.stroll) return
    this.stroll = null
    if (this.agent?.walking) this.agent.stand(this.agent)
  }

  private dismissPartners() {
    for (const actor of this.partners) {
      if (actor.leaving) continue
      actor.leaving = true
      if (this.options.still) actor.alpha = 0
      else {
        const side = actor.x < this.agent!.x ? -1 : 1
        actor.walk([{ x: actor.x, y: actor.y }, { x: actor.x + side * this.art.characterHeight * 0.7, y: actor.y }])
      }
    }
  }

  walkerPosition(id: string): Point | undefined {
    return (this.neighbours.get(id) ?? this.walkers.get(id))?.actor
  }

  /** Make room for a visitor whose entrance was already full. */
  selectWalker(id: string) {
    if (this.world && !this.walkerPosition(id)) this.setOthers(this.world, id)
    return this.walkerPosition(id)
  }

  // Everyone is anchored to server observations. Reuse a free place on the
  // same path so a refresh never restarts a walk or rearranges a crowd.
  private setOthers(world: World, selectedWalker?: string) {
    const height = this.art.characterHeight
    const origin = this.pose().at
    const occupied: Point[] = [origin]
    if (this.agent) occupied.push(this.agent)
    if (companions(world.activity).length) {
      for (const side of [-1, 1]) occupied.push({ x: origin.x + side * height * 0.86, y: origin.y })
    }
    const stops = new Map<string, Spot[]>()
    const free = ({ at }: Spot) => occupied.every((other) => Math.hypot(at.x - other.x, at.y - other.y) >= height * 0.8)
    const stopsAt = (district: string) => {
      const known = stops.get(district) ?? this.localStops(this.spot(district))
      stops.set(district, known)
      return known
    }
    const visit = (district: string, previous: Placed | undefined, create: () => Actor, order: number): Placed | undefined => {
      const candidates = stopsAt(district)
      const keep = previous && candidates.some((stop) => stop.node === previous.destination.node) && free(previous.destination)
      const destination = keep ? previous.destination : candidates.find(free)
      // If every path to this entrance is occupied, leave the overflow
      // off the canvas instead of inventing another venue.
      if (!destination) return
      const actor = previous?.actor ?? create()
      if (!previous) {
        actor.stand(destination.at)
        actor.time = (order * 1.37) % 3.5
        actor.facing = actor.x > this.art.width / 2 ? -1 : 1
      } else if (!keep) {
        const from = !this.options.still && nearestNode(this.graph, actor)
        const path = from && findPath(this.graph, from, destination.node)
        if (path) actor.walk([{ x: actor.x, y: actor.y }, ...path.map((node) => this.graph.nodes[node]!)])
        else actor.stand(destination.at)
      }
      occupied.push(destination.at)
      return { actor, destination, district }
    }

    // Connected people's agents get their places first. One that is resting or busy with
    // something private stays where it was last seen, which says nothing about why.
    const neighbours = new Map<string, Placed>()
    const places = publicPlaces(this.art)
    const visiting: { neighbour: Neighbour; order: number; district: string }[] = []
    const createNeighbour = ({ connection_id, look }: Neighbour) => new Actor(connection_id, 'neighbour', look, height)
    this.visibleNeighbours(world.neighbours).forEach((neighbour, order) => {
      const previous = this.neighbours.get(neighbour.connection_id)
      const district = neighbour.district && places.has(neighbour.district) ? neighbour.district : previous?.district
      if (district) return visiting.push({ neighbour, order, district })
      const at = previous?.destination.at ?? [...this.neighbourPositions.slice(order), ...this.neighbourPositions].find((at) => free({ node: '', at }))
      if (!at) return
      const actor = previous?.actor ?? createNeighbour(neighbour)
      if (!previous) {
        actor.stand(at)
        actor.time = (order * 1.37) % 3.5
        actor.facing = at.x > this.art.width * 0.47 ? -1 : 1
      }
      occupied.push(at)
      neighbours.set(neighbour.connection_id, { actor, destination: { node: '', at } })
    })
    for (const { neighbour, order, district } of visiting) {
      const placed = visit(district, this.neighbours.get(neighbour.connection_id), () => createNeighbour(neighbour), order)
      if (placed) neighbours.set(neighbour.connection_id, placed)
    }
    for (const { connection_id, look } of world.neighbours) {
      const placed = neighbours.get(connection_id)
      if (placed) placed.actor.look = look
    }
    this.neighbours = neighbours

    const next: typeof this.walkers = new Map()
    for (const visitors of visitingGroups(publicWalkers(world, this.art), selectedWalker)) {
      const { id, district, look } = visitors[0]!
      if (visitors.length > 1) {
        // Reserve the whole group before placing anybody. At a packed stop
        // the finder can bring the selected conversation to the front.
        const row = this.conversationRow(stopsAt(district), visitors.length, free)
        if (!row) continue
        const speaker = visitors.findIndex(visitor => visitor.speaking)
        visitors.forEach((visitor, i) => {
          const destination = row[i]!
          const actor = this.walkers.get(visitor.id)?.actor ?? new Actor(visitor.id, 'walker', visitor.look, height)
          actor.look = visitor.look
          // A published turn supersedes any in-progress stroll, including
          // a long walk from a previous stop. Keep the same sprite and alpha.
          if (actor.walking || actor.x !== destination.at.x || actor.y !== destination.at.y) actor.stand(destination.at)
          actor.conversation = visitor.conversation
          const other = speaker >= 0 && i !== speaker ? speaker : i === 0 ? 1 : i - 1
          actor.face(row[other]!.at)
          actor.play(i === speaker ? 'talk' : 'idle')
          occupied.push(destination.at)
          next.set(visitor.id, { actor, destination })
        })
        continue
      }
      const placed = visit(district, this.walkers.get(id), () => new Actor(id, 'walker', look, height), next.size)
      if (!placed) continue
      placed.actor.look = look
      placed.actor.conversation = undefined
      if (placed.actor.motion === 'talk') placed.actor.play('idle')
      next.set(id, placed)
    }
    this.walkers = next
  }

  /** Stand shoulder to shoulder on an approach to this venue, like the
   * member's own chat. A slight step down the path can clear another group. */
  private conversationRow(stops: Spot[], count: number, free: (spot: Spot) => boolean) {
    const height = this.art.characterHeight
    const entrance = stops[0]!.at
    for (const { node, at } of stops) {
      for (const offset of [0, 0.2]) {
        const row = Array.from({ length: count }, (_, i) => ({
          node, at: { x: at.x + (i - (count - 1) / 2) * height * 0.88, y: at.y + height * offset },
        }))
        if (row.every(spot => free(spot)
          && Math.hypot(spot.at.x - entrance.x, spot.at.y - entrance.y) <= height * 2.5
          && !this.art.occluders.some(item => hides(item, spot.at, height, height * 0.32)))) return row
      }
    }
  }

  /** Both the canvas and keyboard controls use the same bounded, stable selection. */
  visibleNeighbours(list: World['neighbours']) {
    return [...list].sort((a, b) => a.connection_id.localeCompare(b.connection_id)).slice(0, this.neighbourPositions.length)
  }
}

/** Keep a conversation together through roster reordering, turn changes and
 * selection. Incomplete or inconsistent snapshots show no conversation. */
function visitingGroups(visitors: Walker[], selected?: string) {
  const chats = new Map<string, Walker[]>()
  const singles: Walker[][] = []
  for (const visitor of visitors) {
    if (!visitor.conversation) singles.push([visitor])
    else {
      const group = chats.get(visitor.conversation) ?? []
      group.push(visitor)
      chats.set(visitor.conversation, group)
    }
  }
  const groups: Walker[][] = []
  for (const group of chats.values()) {
    if (group.length < 2 || group.length > 3 || group.some(v => v.district !== group[0]!.district)
      || new Set(group.map(v => v.id)).size !== group.length || group.filter(v => v.speaking).length > 1) {
      for (const visitor of group) singles.push([visitor])
      continue
    }
    groups.push(group.sort((a, b) => a.id.localeCompare(b.id)))
  }
  groups.push(...singles)
  const focus = groups.findIndex(group => group.some(visitor => visitor.id === selected))
  if (focus > 0) groups.unshift(...groups.splice(focus, 1))
  return groups
}

const lookOfAgent = ({ name, avatar_id, accent = '', accessory = '' }: World['agent']): AgentLook => ({ name, avatar_id, accent, accessory })

/** What each real event looks like. See the event table in docs/technical.md. */
export function stepsFor(event: WorldEvent): Step[] {
  const there: Step[] = event.district ? [{ do: 'walk', to: event.district }] : []
  const act = (motion: AvatarMotion, seconds: number): Step => ({ do: 'act', motion, seconds })
  switch (event.kind) {
    case 'intention_activated':
      return [act('greet', 1.5)]
    case 'search_started':
      return [...there, act('idle', 0.8)]
    case 'candidate_found':
      return [...there, act('greet', 2)]
    case 'investigation_started':
      return [...there, act('talk', 2.7)]
    case 'waiting':
      return [...there, act('idle', 1.5)]
    case 'discovery_ready':
      return [...there, act('celebrate', 2), { do: 'walk', to: 'home' }, act('greet', 1.5)]
    case 'introduction_accepted':
      return [act('celebrate', 2.6)]
    case 'group_forming':
      return [...there, act('greet', 2)]
    case 'paused':
      return [{ do: 'walk', to: 'home' }, act('rest', 1.5)]
    case 'returned_home':
      return [{ do: 'walk', to: 'home' }, act('idle', 0.6)]
    case 'resumed':
      return [act('greet', 1.5)]
    default:
      return [act('idle', 0.5)]
  }
}

/** Seconds to leave a caption up after the action, on top of the action itself. */
const reading = (text: string) => Math.min(4, 1 + text.length / 40)

const sameLook = (a: AgentLook, b: AgentLook) => a.name === b.name && a.avatar_id === b.avatar_id && a.accent === b.accent

/** Leave room for a companion on either side unless the walker is alone. */
function hides(item: Occluder, feet: Point, height: number, reach = height) {
  return feet.y < item.sortY && feet.x + reach > item.x && feet.x - reach < item.x + item.width && feet.y > item.y && feet.y - height < item.y + item.height
}

/**
 * Where a connected person's agent stands until it is first seen walking. The places are spread
 * along the paths, clear of every district entrance, and never at the Garden or the member's
 * Home, so a place never hints at what somebody is looking for.
 */
function neighbourSpots(art: WorldArt, graph: Graph, spotOf: (district: string) => Point, limit: number): Point[] {
  const height = art.characterHeight
  const doors = art.districts.map((district) => spotOf(district.id))
  const privatePlaces = art.districts.filter(({ id }) => id === 'garden' || id === 'home')
  const centre = art.districts.find((district) => district.id === 'plaza') ?? { x: art.width / 2, y: art.height / 2 }
  const far = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)
  const candidates = Object.entries(graph.nodes)
    .filter(([id]) => !id.startsWith('garden') && !id.includes('--garden') && !id.includes('bridge'))
    // Leave the middle of the path clear and check the actual standing point.
    .map(([, at], i) => ({ x: at.x + (i % 2 ? -1 : 1) * height * 0.22, y: at.y - height * 0.08 }))
    .filter((at) => {
      for (const { bounds: box } of privatePlaces) {
        if (at.x > box.x - height && at.x < box.x + box.width + height && at.y > box.y - height && at.y < box.y + box.height + height) return false
      }
      // Reserve the short walks by each door for the owner and their partner.
      return doors.every((door) => far(door, at) > height * 2.1) && !art.occluders.some((item) => hides(item, at, height))
    })
    .sort((a, b) => far(a, centre) - far(b, centre))
    .map((side) => ({ side, gap: Infinity }))
  // Start near the Plaza, then use the largest remaining gap. Even the
  // smaller phone selection can cover the island without crowding a path.
  const spots: Point[] = []
  while (spots.length < limit && candidates.length) {
    const next = candidates.reduce((a, b) => a.gap >= b.gap ? a : b)
    if (next.gap < height * 1.35) break
    spots.push(next.side)
    for (const option of candidates) option.gap = Math.min(option.gap, far(option.side, next.side))
  }
  return spots
}
