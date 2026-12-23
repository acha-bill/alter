import { describe, expect, it, vi } from 'vitest'
import { Director, stepsFor } from './director'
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

describe('director', () => {
  it('starts everyone where the state says, without a walk', () => {
    const director = new Director(art)
    director.setWorld(world({ state: 'exploring', district: 'studio' }))
    expect(at(director, 'studio')).toBeLessThan(1)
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

  it('shows a partner only while the state names one', () => {
    const director = new Director(art)
    const luna = look('Luna', 'dusk')
    director.setWorld(world({ state: 'investigating', district: 'arena' }))
    run(director, 3)
    expect(partner(director)).toBeUndefined()
    director.setWorld(world({ state: 'investigating', district: 'arena', partner: luna }))
    run(director, 8)
    const both = [agent(director), partner(director)!]
    expect(both[1]!.look).toEqual(luna)
    expect(Math.sign(both[1]!.x - both[0]!.x)).toBe(both[0]!.facing)
    expect(both[1]!.facing).toBe(-both[0]!.facing)
    expect(both.map((view) => view.motion).sort()).toEqual(['idle', 'talk'])
    director.setWorld(world({ state: 'exploring', district: 'arena' }))
    run(director, 2)
    expect(partner(director)).toBeUndefined()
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
