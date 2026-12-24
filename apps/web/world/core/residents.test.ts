import { expect, it } from 'vitest'
import { Director } from './director'
import type { World } from './events'
import { ambient, art, look, world } from './fixture'
import { findPath } from './graph'
import { population, Residents } from './residents'

type Ambient = NonNullable<World['ambient']>
const { settings, residents: [resident] } = ambient
const origin = Date.parse('2026-01-01T11:59:00Z')
const snapshot = (seconds = 0, options: Partial<Ambient> = {}, count = 0): World => world({}, {
  ambient: { server_time: new Date(origin + seconds * 1000).toISOString(), revision: 1, settings, residents: [resident], ...options },
  walkers: Array.from({ length: count }, (_, i) => ({ id: String(i), district: 'park', look: look('Pip') })),
})
const setup = (still = false) => new Residents(art, new Director(art), still)

it('keeps the same position through polls, reloads and a UTC schedule change, with real walk and idle frames', () => {
  const layer = setup()
  const initial = snapshot()
  const director = new Director(art)
  director.setWorld(initial)
  layer.setWorld(initial, 10)
  const frames = Array.from({ length: 180 }, (_, second) => {
    if (second % 5 === 0) layer.setWorld(snapshot(second), second + 10)
    const view = layer.views(second + 10)[0]!
    expect(view).toMatchObject({ kind: 'scenery', look: { avatar_id: 'fold', name: '' }, alpha: 1 })
    expect(view).not.toHaveProperty('speaking')
    expect(view).not.toHaveProperty('conversation')
    expect(view.x).toBeGreaterThan(0)
    expect(view.y).toBeGreaterThan(0)
    return view
  })
  expect(frames.filter(({ motion }) => motion === 'walk')).toHaveLength(120)
  expect(frames.filter(({ motion }) => motion === 'idle')).toHaveLength(60)
  expect(director.views().map((actor) => actor.kind)).toEqual(['agent'])
  expect(director.walkerPosition(frames[0]!.id)).toBeUndefined()
  expect(initial.walkers).toEqual([])
  const reloaded = setup()
  reloaded.setWorld(snapshot(157), 0)
  expect(reloaded.views(0)[0]).toEqual(frames[157])
  for (let i = 1; i < frames.length; i++) {
    const a = frames[i - 1]!
    const b = frames[i]!
    expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeLessThan(art.characterHeight * 2)
  }
})

it('uses visible visitors only, applies both caps and eases roster changes', () => {
  expect([0, 5, 6, 11, 16, 21].map((n) => population(settings, n))).toEqual([10, 10, 7, 4, 2, 0])
  expect(population({ ...settings, maximum: 2 }, 7)).toBe(2)
  expect(population({ ...settings, maximum: 100, automatic: false }, 80)).toBe(50)
  const layer = setup()
  const residents = Array.from({ length: 10 }, (_, i) => ({ ...resident, id: 'art-' + i }))
  const hidden = snapshot(0, { residents }, 22)
  hidden.walkers!.forEach((visitor) => { visitor.district = 'home' })
  layer.setWorld(hidden, 0)
  expect(layer.views(0)).toHaveLength(10)
  layer.setWorld(snapshot(5, { residents }, 16), 5)
  expect(layer.views(5.5).filter((view) => view.alpha < 1)).toHaveLength(8)
  expect(layer.views(7)).toHaveLength(2)
  layer.setWorld(snapshot(10, { residents }), 10)
  expect(layer.views(10)).toHaveLength(2)
  expect(layer.views(14)).toHaveLength(10)
  layer.setWorld(snapshot(15, { settings: { ...settings, enabled: false } }), 15)
  expect(layer.views(15)).toEqual([])
})

it('keeps reduced motion still at the scheduled district and respects administrative changes', () => {
  const layer = setup(true)
  layer.setWorld(snapshot(), 0)
  const first = layer.views(0)
  expect(first[0]).toMatchObject({ motion: 'idle', time: 0, alpha: 1 })
  expect(layer.views(45)).toEqual(first)
  const door = new Director(art).spot('greenhouse').at
  expect(Math.hypot(first[0]!.x - door.x, first[0]!.y - door.y)).toBeLessThanOrEqual(art.characterHeight * 2.5)
  const market = new Director(art).spot('market').at
  const afternoon = layer.views(60)[0]!
  expect(Math.hypot(afternoon.x - market.x, afternoon.y - market.y)).toBeLessThanOrEqual(art.characterHeight * 2.5)
  layer.setWorld(snapshot(45, { revision: 2, residents: [{ ...resident, avatar_id: 'reed' }] }), 45)
  expect(layer.views(45)[0]?.look.avatar_id).toBe('reed')
  layer.setWorld(snapshot(46, { revision: 3, residents: [] }), 46)
  expect(layer.views(46)).toEqual([])
})

it('does not substitute a private or unknown stop, and tolerates missing configuration', () => {
  const layer = setup()
  layer.setWorld(world(), 0)
  expect(layer.views(0)).toEqual([])
  layer.setWorld(snapshot(0, { settings: { ...settings, schedule: false }, residents: [{ ...resident, districts: ['home', 'garden', 'worship', 'missing'] }] }), 0)
  expect(layer.views(0)).toEqual([])
  layer.setWorld(snapshot(10, { revision: 2, server_time: 'invalid' }), 10)
  expect(layer.views(10)).toEqual([])
})

it('routes the seeded venues over connected paths on the shipped map', () => {
  const director = new Director(art)
  const places = 'cafe bakery park trail plaza district restaurant museum studio theatre library bookshop gym beach workshop greenhouse market community boardwalk harbour pier lighthouse residential'.split(' ')
  for (const id of places) {
    expect(art.districts.some((item) => item.id === id)).toBe(true)
    expect(findPath(director.graph, director.spot('plaza').node, director.spot(id).node)).not.toBeNull()
  }
})
