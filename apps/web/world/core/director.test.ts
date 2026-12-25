import { describe, expect, it, vi } from 'vitest'
import { Director, stepsFor } from './director'
import { publicPlaces } from './events'
import { art, event, look, world } from './fixture'
import { buildReplay } from './replay'

const run = (director: Director, seconds: number, each?: () => void) => {
  for (let i = 0; i < seconds * 30; i++) {
    director.step(1 / 30)
    each?.()
  }
}
const agent = (director: Director) => director.views().find((view) => view.kind === 'agent')!
const partner = (director: Director) => director.views().find((view) => view.kind === 'partner')
const at = (director: Director, district: string) => {
  const spot = director.spot(district).at
  return Math.hypot(agent(director).x - spot.x, agent(director).y - spot.y)
}
const near = art.characterHeight * 2.6

describe('public island walkers', () => {
  const walker = (district: string, id = 'w1') => ({ id, district, look: look('Rue') })
  const snapshot = (district: string) => world({}, { walkers: [walker(district)] })
  const group = (district: string, conversation: string, speaker: number, size = 2) =>
    Array.from({ length: size }, (_, i) => ({ ...walker(district, conversation + i), conversation, speaking: i === speaker }))

  it('keeps the same walkers through live turns and removes the marker as soon as the group ends', () => {
    const director = new Director(art)
    const show = (speaker: number) => world({}, { walkers: group('cafe', 'chat', speaker).reverse() })
    const solo = world({}, { walkers: [walker('cafe', 'chat0'), walker('cafe', 'chat1')] })
    director.setWorld(solo)
    run(director, 1)
    const before = director.walkerPosition('chat0')
    director.setWorld(show(0))
    expect(director.walkerPosition('chat0')).toBe(before)
    const visitors = () => director.views().filter(view => view.kind === 'walker')
    const positions = () => visitors().map(({ x, y }) => [x, y])
    const initial = positions()
    expect(visitors()).toMatchObject([
      { id: 'chat0', alpha: 1, facing: 1, conversation: 'chat', motion: 'talk', speaking: true },
      { id: 'chat1', alpha: 1, facing: -1, conversation: 'chat', motion: 'idle', speaking: false },
    ])
    run(director, 12)
    const turn = visitors()
    director.setWorld(world({}, { walkers: group('cafe', 'chat', 0) }))
    expect(visitors()).toEqual(turn)
    director.setWorld(show(1))
    expect(positions()).toEqual(initial)
    expect(visitors().filter(v => v.motion === 'talk').map(v => v.id)).toEqual(['chat1'])
    director.setWorld(solo)
    expect(visitors()).toHaveLength(2)
    expect(visitors().every(v => v.motion === 'idle' && !v.conversation && !v.speaking)).toBe(true)
  })

  it('interrupts a distant walk for an actual trio and keeps listeners facing the latest speaker', () => {
    const director = new Director(art)
    director.setWorld(snapshot('pier'))
    director.setWorld(snapshot('gym'))
    run(director, 1)
    expect(director.views().find(v => v.id === 'w1')?.motion).toBe('walk')
    for (const speaker of [0, 2, 1]) {
      director.setWorld(world({}, { walkers: group('gym', 'w', speaker, 3) }))
      const trio = director.views().filter(v => v.conversation === 'w')
      expect(trio).toHaveLength(3)
      const voice = trio[speaker]!
      expect(voice).toMatchObject({ speaking: true, motion: 'talk' })
      const door = director.spot('gym').at
      for (const member of trio) {
        expect(Math.hypot(member.x - door.x, member.y - door.y)).toBeLessThan(near)
        if (member !== voice) expect(member.facing).toBe(Math.sign(voice.x - member.x))
      }
    }
  })

  it('makes room for a selected trio at every public stop even alongside the member’s own chat', () => {
    const director = new Director(art, { still: true })
    for (const { id } of art.districts.filter(d => !['home', 'garden', 'worship'].includes(d.id))) {
      const walkers = [...group(id, 'a', 0, 3), ...group(id, 'b', 2, 3), walker(id)]
      const crowd = world({ state: 'investigating', district: id, partner: look('Bea') }, { walkers })
      director.setWorld(crowd, 'b2')
      run(director, 0.5)
      const actors = director.views()
      expect(actors.filter(v => v.conversation === 'b'), id).toHaveLength(3)
      expect([0, 3]).toContain(actors.filter(v => v.conversation === 'a').length)
      for (const actor of actors.filter(v => v.conversation === 'b')) {
        for (const other of actors.filter(v => v !== actor)) {
          expect(Math.hypot(actor.x - other.x, actor.y - other.y), id).toBeGreaterThanOrEqual(art.characterHeight * 0.8)
        }
      }
    }
  })

  it('separates two conversations at the same stop and never splits a selected party to admit a crowd', () => {
    const director = new Director(art)
    const walkers = [...group('cafe', 'left', 0), ...group('cafe', 'right', 1)]
    director.setWorld(world({}, { walkers }))
    const guests = director.views().filter(v => v.kind === 'walker')
    expect(guests.map(v => v.conversation)).toEqual(['left', 'left', 'right', 'right'])
    expect(guests.filter(v => v.motion === 'talk').map(v => v.id)).toEqual(['left0', 'right1'])
    const crowd = world({}, { walkers: Array.from({ length: 12 }, (_, i) => group('cafe', 'table' + i + '-', 0)).flat() })
    director.setWorld(crowd)
    expect(director.walkerPosition('table11-0')).toBeUndefined()
    expect(director.selectWalker('table11-0')).toBeDefined()
    expect(director.walkerPosition('table11-1')).toBeDefined()
    const visible = director.views().filter(v => v.kind === 'walker')
    for (const guest of visible) expect(visible.filter(v => v.conversation === guest.conversation)).toHaveLength(2)
  })

  it('never invents speech for incomplete groups, closed places, or a missing speaker', () => {
    const director = new Director(art, { still: true })
    director.setWorld(world({}, { walkers: [
      group('gym', 'orphan', 0)[0]!, group('plaza', 'different', 0)[0]!, group('cafe', 'different', 0)[1]!,
      ...group('garden', 'private', 0), ...group('pier', 'unknown', -1),
    ] }))
    expect(director.views().every(v => v.motion !== 'talk' && !v.speaking)).toBe(true)
    expect(director.views().filter(v => v.conversation).map(v => v.id)).toEqual(['unknown0', 'unknown1'])
  })

  it('keeps a walker at their reported stop until it changes, then follows the paths without restarting on refresh', () => {
    const director = new Director(art)
    director.setWorld(snapshot('beach'))
    run(director, 5)
    expect(director.walkerPosition('w1')).toMatchObject(director.spot('beach').at)
    director.setWorld(snapshot('market'))
    run(director, 1)
    const walking = director.views().find((item) => item.id === 'w1')!
    expect(walking.motion).toBe('walk')
    director.setWorld(snapshot('market'))
    expect(director.views().find((item) => item.id === 'w1')).toEqual(walking)
    run(director, 60)
    expect(director.walkerPosition('w1')).toMatchObject(director.spot('market').at)
    director.setWorld(world())
    expect(director.walkerPosition('w1')).toBeUndefined()
  })

  it('keeps visitors apart from the owner and speakers, and skips private or unknown locations', () => {
    const director = new Director(art)
    const walkers = ['cafe', 'cafe', 'home', 'worship', 'garden', 'unknown'].map((place, i) => walker(place, `visit-${i}`))
    director.setWorld(world({ state: 'investigating', district: 'cafe', partner: look('Bea') }, { walkers }))
    const actors = director.views()
    expect(actors.map(({ kind }) => kind)).toEqual(['walker', 'walker', 'partner', 'agent'])
    for (const [i, actor] of actors.entries()) {
      for (const other of actors.slice(i + 1)) {
        expect(Math.hypot(actor.x - other.x, actor.y - other.y)).toBeGreaterThanOrEqual(art.characterHeight * 0.8)
      }
    }
  })

  it('makes a place for the selected visitor even at a full entrance and keeps it across updates', () => {
    const director = new Director(art, { still: true })
    const walkers = Array.from({ length: 25 }, (_, i) => walker('cafe', `visit-${i}`))
    const crowd = world({ state: 'investigating', district: 'cafe', partner: look('Bea') }, { walkers })
    director.setWorld(crowd)
    expect(director.walkerPosition('visit-24')).toBeUndefined()
    const at = director.selectWalker('visit-24')
    expect(at).toBeDefined()
    director.setWorld(crowd, 'visit-24')
    expect(director.walkerPosition('visit-24')).toBe(at)
  })

  it('shows up to 80 public walkers independently of the connection budget and honours reduced motion', () => {
    const director = new Director(art, { maxNeighbours: 0, still: true })
    const publicStops = art.districts.filter(({ id }) => !['home', 'garden', 'worship'].includes(id))
    const walkers = Array.from({ length: 100 }, (_, i) => walker(publicStops[i % publicStops.length]!.id, `walk-${i}`))
    director.setWorld(world({}, { walkers }))
    expect(director.views().filter((item) => item.kind === 'walker')).toHaveLength(80)
    director.setWorld(snapshot('beach'))
    director.setWorld(snapshot('market'))
    expect(director.walkerPosition('w1')).toMatchObject(director.spot('market').at)
  })
})

describe('director', () => {
  it('starts everyone where the state says, without a walk', () => {
    const director = new Director(art)
    director.setWorld(world({ state: 'exploring', district: 'studio' }))
    expect(at(director, 'studio')).toBeLessThan(1)
  })

  it('keeps exploring the café across refreshes without retracing the last stop or inventing meetings', () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const director = new Director(art)
    const snapshot = () => world({ state: 'exploring', district: 'cafe' })
    director.setWorld(snapshot())
    const stops: string[] = []
    const motions = new Set<string>()
    let tick = 0
    let furthest = 0
    run(director, 90, () => {
      if (++tick % 30 === 0) director.setWorld(snapshot())
      const view = agent(director)
      motions.add(view.motion)
      furthest = Math.max(furthest, at(director, 'cafe'))
      if (view.motion === 'idle') {
        const spot = `${Math.round(view.x)},${Math.round(view.y)}`
        if (spot !== stops.at(-1)) stops.push(spot)
      }
    })
    expect(new Set(stops).size).toBeGreaterThanOrEqual(4)
    expect(stops.length).toBeGreaterThan(7)
    expect(stops.some((stop, i) => stops[i + 2] === stop)).toBe(false)
    expect(furthest).toBeLessThan(near)
    expect(motions).toEqual(new Set(['idle', 'walk']))
    expect(partner(director)).toBeUndefined()
  })

  it('interrupts a stroll when a real conversation starts, then stays with that partner', () => {
    const director = new Director(art)
    director.setWorld(world({ state: 'exploring', district: 'cafe' }))
    for (let i = 0; i < 240 && agent(director).motion !== 'walk'; i++) director.step(1 / 30)
    expect(agent(director).motion).toBe('walk')
    director.setWorld(world({ state: 'investigating', district: 'cafe', partner: look('Luna') }))
    run(director, 10)
    expect(at(director, 'cafe')).toBeLessThan(1)
    expect(partner(director)?.look.name).toBe('Luna')
    run(director, 30)
    expect(at(director, 'cafe')).toBeLessThan(1)
  })

  it('walks to a new district along the paths, facing where it goes', () => {
    const director = new Director(art)
    director.setWorld(world())
    run(director, 1)
    director.setWorld(world({ state: 'exploring', district: 'harbour' }))
    let faced = 0
    let furthest = 0
    run(director, 25, () => {
      const view = agent(director)
      if (view.motion !== 'walk') return
      faced += view.facing
      furthest = Math.max(furthest, Math.min(...Object.values(director.graph.nodes).map((node) => Math.hypot(node.x - view.x, node.y - view.y))))
    })
    expect(at(director, 'harbour')).toBeLessThan(near)
    expect(faced).toBeGreaterThan(0)
    expect(furthest).toBeLessThan(110)
  })

  it('walks to a casual destination and back on pause without jumping or staging a meeting', () => {
    const director = new Director(art)
    director.setWorld(world())
    for (const destination of ['beach', 'home']) {
      director.setWorld(world(destination === 'beach' ? { state: 'exploring', district: destination, intention_id: null } : { state: 'paused' }))
      let previous = agent(director)
      let arrived = false
      let maxStep = 0
      run(director, 32, () => {
        const view = agent(director)
        maxStep = Math.max(maxStep, Math.hypot(view.x - previous.x, view.y - previous.y))
        if (at(director, destination) < 1) arrived = true
        previous = view
      })
      expect(arrived).toBe(true)
      expect(partner(director)).toBeUndefined()
      expect(maxStep).toBeLessThan(12)
      expect(at(director, destination)).toBeLessThan(destination === 'home' ? 1 : near)
    }
  })

  it('turns back immediately when recalled during a long walk', () => {
    const director = new Director(art)
    director.setWorld(world())
    director.setWorld(world({ state: 'exploring', district: 'pier', intention_id: null }))
    run(director, 2)
    expect(at(director, 'home')).toBeGreaterThan(art.characterHeight)
    expect(agent(director).motion).toBe('walk')
    director.setWorld(world({ state: 'paused' }))
    run(director, 6)
    expect(at(director, 'home')).toBeLessThan(1)
    expect(agent(director).motion).toBe('rest')
  })

  it('shows a partner only while the state names one', () => {
    const director = new Director(art)
    const luna = look('Luna', 'dusk')
    director.setWorld(world({ state: 'investigating', district: 'gym' }))
    run(director, 3)
    expect(partner(director)).toBeUndefined()
    director.setWorld(world({ state: 'investigating', district: 'gym', partner: luna }))
    run(director, 8)
    const both = [agent(director), partner(director)!]
    expect(both[1]!.look).toEqual(luna)
    expect(Math.sign(both[1]!.x - both[0]!.x)).toBe(both[0]!.facing)
    expect(both[1]!.facing).toBe(-both[0]!.facing)
    expect(both.map((view) => view.motion).sort()).toEqual(['idle', 'talk'])
    director.setWorld(world({ state: 'exploring', district: 'gym' }))
    run(director, 2)
    expect(partner(director)).toBeUndefined()
  })

  it('stops to greet two agents, faces the real speaker, then parts ways', () => {
    const director = new Director(art)
    const luna = look('Luna')
    const pip = { ...look('Pip'), test_member: true }
    const scene = { state: 'investigating', district: 'plaza', encounter_id: 'walk', partner: luna } as const
    const snapshot = (speaker: number, phase: 'greeting' | 'talking' | 'goodbye') =>
      world({ ...scene, companions: [luna, pip], speaker, phase })
    director.setWorld(world({ state: 'exploring', district: 'plaza' }))
    director.setWorld(snapshot(1, 'greeting'))
    run(director, 0.2)
    expect(director.views().some((view) => view.motion === 'walk')).toBe(true)
    run(director, 4)
    expect(director.views().map((view) => view.motion)).toEqual(['greet', 'greet', 'greet'])
    expect(new Set(director.views().map((view) => view.x)).size).toBe(3)
    for (const [i, id] of ['agent', 'partner', 'companion'].entries()) {
      director.setWorld(snapshot(i, 'talking'))
      run(director, 10)
      const speaker = director.views().filter((view) => view.motion === 'talk')
      expect(speaker.map((view) => view.id)).toEqual([id])
      if (i) expect(agent(director).facing).toBe(Math.sign(speaker[0]!.x - agent(director).x))
    }
    director.setWorld(snapshot(1, 'goodbye'))
    run(director, 0.2)
    expect(agent(director).motion).toBe('greet')
    director.setWorld(world({ state: 'exploring', district: 'plaza' }))
    run(director, 0.1)
    expect(partner(director)?.motion).toBe('walk')
    run(director, 1)
    expect(director.views()).toHaveLength(1)
  })

  it('never guesses a speaker for an incomplete encounter', () => {
    const scene = { state: 'investigating', encounter_id: 'walk', partner: look('Luna') } as const
    const director = new Director(art, { still: true })
    director.setWorld(world(scene))
    run(director, 8)
    expect(director.views().every((view) => view.motion === 'idle')).toBe(true)
  })

  it('keeps the agent at home when a legacy discovery refreshes to the current home state', () => {
    const director = new Director(art)
    director.setWorld(world({ state: 'returning', district: 'cafe' }))
    expect(at(director, 'home')).toBeLessThan(1)
    director.setWorld(world({ state: 'home', district: 'home' }))
    run(director, 2)
    expect(at(director, 'home')).toBeLessThan(1)
  })

  it('rests at home when paused', () => {
    const director = new Director(art)
    director.setWorld(world({ state: 'exploring', district: 'cafe' }))
    director.setWorld(world({ state: 'paused' }))
    run(director, 20)
    expect(at(director, 'home')).toBeLessThan(1)
    expect(agent(director).motion).toBe('rest')
  })

  it('acts out only events newer than the state it opened with, once each', () => {
    const director = new Director(art)
    director.setWorld(world({}, { last_seq: 5 }))
    const old = event(4, 'introduction_accepted')
    const fresh = event(6, 'introduction_accepted')
    director.setEvents([old])
    run(director, 1)
    expect(agent(director).motion).toBe('idle')
    director.setEvents([old, fresh])
    run(director, 1)
    expect(agent(director).motion).toBe('celebrate')
    run(director, 4)
    director.setEvents([old, fresh])
    run(director, 1)
    expect(agent(director).motion).toBe('idle')
  })

  it('replays real events in order, can be skipped and ends where the agent really is', () => {
    const events = [event(1, 'search_started', { district: 'cafe' }), event(2, 'discovery_ready', { district: 'cafe' })]
    const director = new Director(art)
    director.setWorld(world({ state: 'exploring', district: 'studio' }, { last_seq: 2 }))
    const steps: number[] = []
    const end = vi.fn()
    director.play(buildReplay(events)!, (_, item) => steps.push(item.seq), end)
    run(director, 60)
    expect(steps).toEqual([1, 2])
    expect(end).toHaveBeenCalledOnce()
    expect(at(director, 'studio')).toBeLessThan(near)
    director.play(buildReplay(events)!, () => undefined, end)
    run(director, 1)
    director.stopReplay()
    director.stopReplay()
    expect(end).toHaveBeenCalledTimes(2)
    run(director, 1)
    expect(at(director, 'studio')).toBeLessThan(near)
  })

  it('never walks with reduced motion', () => {
    const director = new Director(art, { still: true })
    director.setWorld(world())
    director.setWorld(world({ state: 'exploring', district: 'library' }))
    run(director, 3, () => expect(agent(director).motion).not.toBe('walk'))
    expect(at(director, 'library')).toBeLessThan(1)
  })

  it('places connected agents apart and never at the Garden or Home', () => {
    const director = new Director(art)
    const neighbours = Array.from({ length: 12 }, (_, i) => ({ connection_id: `c${i}`, look: look(`N${i}`) }))
    director.setWorld(world({}, { neighbours }))
    const views = director.views().filter((view) => view.kind === 'neighbour')
    expect(views).toHaveLength(12)
    const boxes = art.districts.filter((district) => ['garden', 'home'].includes(district.id)).map((district) => district.bounds)
    for (const view of views) {
      expect(boxes.some((box) => view.x > box.x && view.x < box.x + box.width && view.y > box.y && view.y < box.y + box.height)).toBe(false)
      expect(view.motion).toBe('idle')
    }
    for (const a of views) for (const b of views) if (a.id < b.id) expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThan(art.characterHeight)
    const before = views.find((view) => view.id === 'c3')!
    director.setWorld(world({}, { neighbours }))
    expect(director.views().find((view) => view.id === 'c3')).toMatchObject({ x: before.x, y: before.y })
  })

  it('finds room for a connected agent at every stop, however crowded', () => {
    const stops = [...publicPlaces(art)]
    const walkers = stops.flatMap((district) => ['a', 'b'].map((id) => ({ id: district + id, district, look: look('Rue') })))
    const missing = stops.filter((district) => {
      const director = new Director(art)
      director.setWorld(world({ state: 'exploring', district }, { neighbours: [{ connection_id: 'n1', look: look('Fai'), district }], walkers }))
      return !director.walkerPosition('n1')
    })
    expect(missing).toEqual([])
  })

  it('walks a connected agent between its stops, and keeps it there while it is busy', () => {
    const director = new Director(art)
    const fai = (district?: string) => ({ connection_id: 'fai', look: look('Fai'), district })
    const view = () => director.views().find((item) => item.id === 'fai')!
    const away = (id: string) => Math.hypot(view().x - director.spot(id).at.x, view().y - director.spot(id).at.y)
    director.setWorld(world({}, { neighbours: [fai('cafe')] }))
    expect(view().kind).toBe('neighbour')
    expect(away('cafe')).toBeLessThan(art.characterHeight * 4)
    const before = view()
    // The same answer again changes nothing.
    director.setWorld(world({}, { neighbours: [fai('cafe')] }))
    expect(view()).toMatchObject({ x: before.x, y: before.y, motion: 'idle' })
    director.setWorld(world({}, { neighbours: [fai('library')] }))
    expect(view().motion).toBe('walk')
    run(director, 90)
    expect(view().motion).toBe('idle')
    expect(away('library')).toBeLessThan(art.characterHeight * 4)
    const there = view()
    // Resting, private and unknown places all look the same.
    for (const district of [undefined, 'garden', 'nowhere']) {
      director.setWorld(world({}, { neighbours: [fai(district)] }))
      run(director, 1)
      expect(view()).toMatchObject({ x: there.x, y: there.y, motion: 'idle' })
    }
    expect(director.walkerPosition('fai')).toMatchObject({ x: there.x, y: there.y })
  })

  it.each([8, 14])('limits 200 connections to %i stable actors and matching keyboard targets', (maxNeighbours) => {
    const director = new Director(art, { maxNeighbours })
    const neighbours = Array.from({ length: 200 }, (_, i) => ({ connection_id: `c${i}`, look: look(`N${i}`) }))
    director.setWorld(world({}, { neighbours }))
    const visible = () => director.views().filter((view) => view.kind === 'neighbour').map(({ id, x, y }) => ({ id, x, y }))
    const before = visible()
    expect(before.length).toBeGreaterThanOrEqual(Math.min(maxNeighbours, 12))
    expect(before.length).toBeLessThanOrEqual(maxNeighbours)
    expect(before.some(({ y }) => y < art.height / 2)).toBe(true)
    expect(before.some(({ y }) => y > art.height / 2)).toBe(true)
    expect(before.map(({ id }) => id)).toEqual(director.visibleNeighbours(neighbours).map((item) => item.connection_id))
    director.setWorld(world({}, { neighbours: [...neighbours].reverse() }))
    expect(visible()).toEqual(before)
    expect(neighbours[0]?.connection_id).toBe('c0')
  })

  it('leaves room to explore every public district with 200 connections', () => {
    vi.spyOn(Math, 'random').mockReturnValue(0.999)
    const neighbours = Array.from({ length: 200 }, (_, i) => ({ connection_id: `c${i}`, look: look(`N${i}`) }))
    for (const { id } of art.districts) {
      if (id === 'home') continue
      const director = new Director(art, { maxNeighbours: 14 })
      director.setWorld(world({ state: 'exploring', district: id }, { neighbours }))
      const stops = new Set<string>()
      run(director, 30, () => {
        const view = agent(director)
        if (view.motion === 'idle') stops.add(`${Math.round(view.x)},${Math.round(view.y)}`)
      })
      expect(stops.size, id).toBeGreaterThanOrEqual(3)
    }
  })

  it('stands clear of everything painted in front', () => {
    const director = new Director(art)
    for (const district of art.districts) {
      const { at: feet } = director.spot(district.id)
      for (const item of art.occluders) {
        const covered = feet.y < item.sortY && feet.x > item.x && feet.x < item.x + item.width && feet.y > item.y && feet.y - art.characterHeight < item.y + item.height
        expect(covered, district.id).toBe(false)
      }
    }
  })

  it('has something to show for every kind of event', () => {
    const kinds = ['intention_activated', 'search_started', 'candidate_found', 'investigation_started', 'waiting', 'discovery_ready', 'introduction_accepted', 'search_finished', 'paused', 'resumed', 'returned_home', 'group_forming'] as const
    for (const kind of kinds) expect(stepsFor(event(1, kind, { district: 'cafe' })).length).toBeGreaterThan(0)
  })
})
