import { describe, expect, it } from 'vitest'
import { parseWorldArt } from './art'
import { clampCamera, coast, glide, isNear, lookingAt, noInsets, openingZoom, toScreen, toWorld, zoomAt, zoomLimits, type View } from './camera'
import { daylightAt, hourIn } from './daylight'
import { addEvents, emptyTimeline, eventsAfter } from './events'
import { art, event } from './fixture'
import { along, buildGraph, findPath, nearestNode, smooth, toRoute } from './graph'
import { layoutLabels, type LabelBox } from './labels'
import { neighbourhoodCamera, neighbourhoods, overviewZoom } from './neighbourhoods'
import { buildReplay, summarise } from './replay'

const phone: View = { width: 390, height: 844, insets: { top: 70, right: 0, bottom: 250, left: 0 } }
const desktop: View = { width: 1336, height: 900, insets: noInsets }

describe('art manifest', () => {
  it('covers all 45 destinations with matching day and night tiles', () => {
    expect(art.districts).toHaveLength(45)
    expect(art.districts.flatMap(d => d.facilities ?? [])).toHaveLength(15)
    expect(art.districts.find(d => d.id === 'gym')?.facilities).toHaveLength(6)
    expect(art.districts.find(d => d.id === 'theatre')?.facilities).toHaveLength(2)
    expect(art.day.tiles.reduce((area, tile) => area + tile.width * tile.height, 0)).toBe(art.width * art.height)
    const bounds = ({ x, y, width, height }: (typeof art.day.tiles)[number]) => [x, y, width, height]
    expect(art.night?.tiles.map(bounds)).toEqual(art.day.tiles.map(bounds))
    expect(art.characterHeight).toBeGreaterThan(100)
    expect(art.districts.every((district) => art.nodes[district.entry])).toBe(true)
  })

  it('has an overview and detailed tiles small enough for a 2048px texture limit', () => {
    for (const plate of [art.day, art.night!]) {
      for (const image of [plate.sizes[0]!, ...plate.tiles]) {
        expect(Math.max(image.width, image.height)).toBeLessThanOrEqual(2048)
      }
    }
  })

  it('survives missing and unknown keys', () => {
    expect(parseWorldArt(undefined)).toBeNull()
    expect(parseWorldArt({ version: 1 })).toBeNull()
    const bare = parseWorldArt({ version: 9, world: { width: 100, height: 80, sizes: [{ src: 'a', width: 50, height: 40 }], districts: { cafe: { x: 0.5, y: 0.5 } }, nodes: { n: { x: 0.4, y: 0.4 } }, paths: [['n', 'gone']] } })!
    expect(bare).toMatchObject({ paths: [], occluders: [], lights: [], night: undefined })
    expect(bare.districts[0]).toMatchObject({ entry: 'n', label: { x: 50, y: 40 } })
    expect(bare.phases.night.night).toBe(1)
  })
})

describe('events', () => {
  it('orders, drops repeats and tolerates holes', () => {
    const one = addEvents(emptyTimeline, [event(9, 'waiting'), event(3, 'search_started'), event(9, 'waiting')])
    expect(one.events.map((item) => item.seq)).toEqual([3, 9])
    expect(one.lastSeq).toBe(9)
    const two = addEvents(one, [event(5, 'candidate_found'), event(3, 'search_started')])
    expect(two.events.map((item) => item.seq)).toEqual([3, 5, 9])
    expect(two.lastSeq).toBe(9)
  })

  it('is unchanged by a replayed page', () => {
    const one = addEvents(emptyTimeline, [event(1, 'resumed'), event(2, 'waiting')])
    expect(addEvents(one, [event(2, 'waiting'), event(1, 'resumed')])).toBe(one)
  })

  it('keeps the newest and never takes trimmed ones back', () => {
    const one = addEvents(emptyTimeline, [1, 2, 3, 4].map((seq) => event(seq, 'waiting')), 3)
    expect(one.events.map((item) => item.seq)).toEqual([2, 3, 4])
    expect(addEvents(one, [event(1, 'waiting')], 3)).toBe(one)
    expect(eventsAfter(one.events, 3).map((item) => item.seq)).toEqual([4])
  })
})

describe('paths', () => {
  const graph = buildGraph(art.nodes, art.paths)

  it('connects every pair of districts', () => {
    for (const from of art.districts) for (const to of art.districts) expect(findPath(graph, from.entry, to.entry), `${from.id} to ${to.id}`).not.toBeNull()
  })

  it('has a distinct, walkable entrance for every place', () => {
    expect(new Set(art.districts.map((place) => place.entry)).size).toBe(45)
    for (const place of art.districts) {
      const at = art.nodes[place.entry]!
      expect(Math.hypot(at.x - place.x, at.y - place.y), place.id).toBeLessThan(art.characterHeight * 2)
    }
  })

  it('finds the shortest way and reports none', () => {
    const small = buildGraph({ a: { x: 0, y: 0 }, b: { x: 10, y: 0 }, c: { x: 5, y: 50 }, d: { x: 20, y: 0 }, z: { x: 99, y: 99 } }, [['a', 'c'], ['c', 'd'], ['a', 'b'], ['b', 'd']])
    expect(findPath(small, 'a', 'd')).toEqual(['a', 'b', 'd'])
    expect(findPath(small, 'a', 'a')).toEqual(['a'])
    expect(findPath(small, 'a', 'z')).toBeNull()
    expect(findPath(small, 'a', 'nowhere')).toBeNull()
    expect(nearestNode(small, { x: 11, y: 2 })).toBe('b')
  })

  it('stays on the painted line when corners are rounded', () => {
    const entry = (id: string) => art.districts.find((district) => district.id === id)!.entry
    const line = findPath(graph, entry('home'), entry('harbour'))!.map((id) => graph.nodes[id]!)
    const route = toRoute(line)
    for (const point of smooth(line)) {
      let nearest = Infinity
      for (let d = 0; d <= route.length; d += 4) nearest = Math.min(nearest, Math.hypot(along(route, d).x - point.x, along(route, d).y - point.y))
      expect(nearest).toBeLessThan(20)
    }
  })
})

describe('camera', () => {
  const start = { x: 1500, y: 1200, zoom: 0.5 }

  it('converts both ways', () => {
    const there = toWorld(start, phone, { x: 12, y: 700 })
    expect(toScreen(start, phone, there).x).toBeCloseTo(12)
    expect(toScreen(start, phone, there).y).toBeCloseTo(700)
  })

  it('keeps the point under the fingers while zooming', () => {
    const at = { x: 300, y: 200 }
    const before = toWorld(start, phone, at)
    const after = toWorld(zoomAt(start, phone, at, 0.8), phone, at)
    expect(after.x).toBeCloseTo(before.x)
    expect(after.y).toBeCloseTo(before.y)
  })

  it('never shows more than a strip of sea past the edge', () => {
    for (const view of [phone, desktop]) {
      const camera = clampCamera({ x: -9999, y: 99999, zoom: 0.5 }, view, art)
      expect(toScreen(camera, view, { x: 0, y: 0 }).x).toBeLessThanOrEqual(view.insets.left + 48.01)
      expect(toScreen(camera, view, { x: 0, y: art.height }).y).toBeGreaterThanOrEqual(view.height - view.insets.bottom - 48.01)
    }
  })

  it('can centre every district clear of the controls', () => {
    for (const view of [phone, desktop, { ...phone, width: 320, height: 568 }]) {
      const zoom = openingZoom(view, art, art.characterHeight, 2)
      for (const district of art.districts) {
        const at = toScreen(clampCamera(lookingAt(district, zoom, view), view, art, 2), view, district)
        expect(at.x).toBeGreaterThan(0)
        expect(at.x).toBeLessThan(view.width)
        expect(at.y).toBeGreaterThan(view.insets.top)
        expect(at.y).toBeLessThan(view.height - view.insets.bottom)
      }
    }
  })

  it('fits the island between the controls when zoomed out', () => {
    for (const view of [phone, desktop, { ...phone, width: 375, height: 916 }]) {
      const camera = clampCamera({ x: 0, y: 0, zoom: 0 }, view, art)
      expect(camera.zoom).toBe(zoomLimits(view, art).min)
      const top = toScreen(camera, view, { x: 0, y: 0 })
      const bottom = toScreen(camera, view, { x: art.width, y: art.height })
      expect(top.x).toBeGreaterThanOrEqual(-0.01)
      expect(top.y).toBeGreaterThanOrEqual(view.insets.top - 0.01)
      expect(bottom.x).toBeLessThanOrEqual(view.width + 0.01)
      expect(bottom.y).toBeLessThanOrEqual(view.height - view.insets.bottom + 0.01)
      expect(view.width - bottom.x).toBeCloseTo(top.x)
      expect(view.height - view.insets.bottom - bottom.y).toBeCloseTo(top.y - view.insets.top)
    }
  })

  it('zooms from ten neighbourhoods to their individual destinations at phone and desktop sizes', () => {
    const areas = neighbourhoods(art)
    expect(areas).toHaveLength(10)
    for (const view of [phone, desktop, { ...phone, width: 320, height: 568 }]) {
      const overview = overviewZoom(view, art)
      expect(zoomLimits(view, art).min).toBeLessThan(overview)
      for (const group of areas) {
        expect(group.places.length).toBeGreaterThan(0)
        const camera = clampCamera(neighbourhoodCamera(view, art, group), view, art)
        expect(camera.zoom).toBeGreaterThan(overview)
        for (const place of group.places) {
          const at = toScreen(camera, view, place)
          expect(at.x, place.id).toBeGreaterThan(view.insets.left)
          expect(at.x, place.id).toBeLessThan(view.width - view.insets.right)
          expect(at.y, place.id).toBeGreaterThan(view.insets.top)
          expect(at.y, place.id).toBeLessThan(view.height - view.insets.bottom)
        }
      }
    }
  })

  it('keeps agents readable on a phone and leaves room for the district on wide displays', () => {
    for (const view of [phone, desktop, { ...desktop, width: 3440, height: 1440 }]) {
      const height = openingZoom(view, art, art.characterHeight) * art.characterHeight
      expect(height).toBeGreaterThanOrEqual(83.99)
      expect(height).toBeLessThanOrEqual(108.01)
    }
  })

  it('fits the island above the card on a short phone and can zoom in to see the agent up close', () => {
    const view = { ...phone, width: 375, height: 540 }
    const camera = clampCamera({ x: 0, y: 0, zoom: 0 }, view, art, 2)
    expect(toScreen(camera, view, { x: 0, y: 0 }).y).toBeCloseTo(view.insets.top)
    expect(toScreen(camera, view, { x: 0, y: art.height }).y).toBeCloseTo(view.height - view.insets.bottom)
    const opening = openingZoom(view, art, art.characterHeight, 2)
    expect(opening * art.characterHeight).toBeGreaterThanOrEqual(80)
    expect(zoomLimits(view, art, 2).max * art.characterHeight).toBeGreaterThan(150)
  })

  it('glides to rest at any frame rate and coasts to a stop', () => {
    const target = { x: 2000, y: 900, zoom: 0.7 }
    let slow = start
    let fast = start
    for (let i = 0; i < 30; i++) slow = glide(slow, target, 1 / 30)
    for (let i = 0; i < 120; i++) fast = glide(fast, target, 1 / 120)
    expect(slow.x).toBeCloseTo(fast.x, 3)
    for (let i = 0; i < 300; i++) slow = glide(slow, target, 1 / 60)
    expect(isNear(slow, target)).toBe(true)
    let speed = 2000
    for (let i = 0; i < 240; i++) speed = coast(speed, 1 / 60)
    expect(speed).toBe(0)
  })
})

describe('daylight', () => {
  it('uses the member’s own clock', () => {
    const noon = new Date('2026-06-01T12:00:00Z')
    expect(hourIn('Asia/Tokyo', noon)).toBe(21)
    expect(hourIn('America/New_York', noon)).toBe(8)
    expect(hourIn('Asia/Kolkata', noon)).toBe(17.5)
    expect(hourIn('Not/AZone', noon)).toBeGreaterThanOrEqual(0)
  })

  it('is bright by day, dark by night and gradual between', () => {
    expect(daylightAt(12, art.phases)).toMatchObject({ night: 0, tint: 0xffffff, name: 'day' })
    expect(daylightAt(23, art.phases)).toMatchObject({ night: 1, name: 'night' })
    expect(daylightAt(24, art.phases).night).toBe(1)
    let last = daylightAt(0, art.phases).night
    for (let hour = 0; hour < 24; hour += 0.05) {
      const { night } = daylightAt(hour, art.phases)
      expect(Math.abs(night - last)).toBeLessThan(0.05)
      last = night
    }
  })
})

describe('labels', () => {
  const box = (id: string, x: number, y: number, priority = 0): LabelBox => ({ id, x, y, width: 90, height: 30, priority })
  const bounds = { x: 0, y: 0, width: 390, height: 700 }

  it('keeps partial names out of the navigation and off the edges', () => {
    const area = { ...bounds, y: 120, height: 420 }
    const layout = layoutLabels([box('top', 125, 110), box('left', -5, 220), box('right', 380, 525)], [], area)
    expect(layout.get('top')).toMatchObject({ shown: false, clear: false })
    expect(layout.get('left')).toMatchObject({ shown: false, clear: false })
    expect(layout.get('right')).toMatchObject({ shown: true, x: 341 })
  })

  it('never lets two shown labels touch', () => {
    const labels = Array.from({ length: 10 }, (_, i) => box(`l${i}`, 60 + (i * 53) % 280, 200 + (i * 37) % 160, i))
    const shown = [...layoutLabels(labels, [], bounds).values()].filter((label) => label.shown)
    expect(shown.length).toBeGreaterThan(5)
    for (const a of shown) for (const b of shown) if (a.id < b.id) expect(Math.abs(a.x - b.x) >= 90 || Math.abs(a.y - b.y) >= 30).toBe(true)
  })

  it('keeps a neighbourhood visible and moves its label off a nearby face when possible', () => {
    const group = box('arts', 200, 300)
    const face = { x: 237, y: 280, width: 8, height: 7 }
    const placed = layoutLabels([group], [], bounds, undefined, [face]).get('arts')!
    expect(placed.shown).toBe(true)
    expect(placed.x + group.width / 2).toBeLessThan(face.x)
    expect(layoutLabels([group], [], bounds, undefined, [bounds]).get('arts')?.shown).toBe(true)
  })

  it('gives way to priority and to the agent', () => {
    const crowd = Array.from({ length: 30 }, (_, i) => box(`l${i}`, 200, 300))
    const placed = layoutLabels([...crowd, box('home', 200, 300, 9)], [], bounds)
    expect(placed.get('home')).toMatchObject({ shown: true, slot: 0 })
    expect([...placed.values()].some((label) => !label.shown)).toBe(true)
    expect(layoutLabels([box('a', 200, 300)], [{ x: 180, y: 270, width: 40, height: 60 }], bounds).get('a')!.slot).not.toBe(0)
  })

  it('stays put while its spot is still free', () => {
    const first = layoutLabels([box('a', 200, 300, 1), box('b', 210, 300)], [], bounds)
    const slot = first.get('b')!.slot
    expect(slot).toBeGreaterThan(0)
    expect(layoutLabels([box('b', 214, 300)], [], bounds, first).get('b')!.slot).toBe(slot)
  })
})

describe('replay', () => {
  const day = [
    event(1, 'intention_activated'), event(2, 'search_started', { district: 'gym' }),
    event(3, 'investigation_started', { district: 'gym', refs: { investigation: 'i1' } }), event(4, 'waiting'), event(5, 'waiting', { text: 'waiting 4' }),
    event(6, 'search_started', { district: 'cafe' }), event(7, 'discovery_ready', { refs: { discovery: 'd1' } }),
  ]

  it('contains only real events in their real order', () => {
    const replay = buildReplay(day, day, 4)!
    expect(replay.events.every((item) => day.includes(item))).toBe(true)
    expect(replay.events.map((item) => item.seq)).toEqual([2, 3, 6, 7])
    expect(replay.omitted).toBe(3)
    expect(buildReplay([])).toBeNull()
  })

  it('starts where the agent was', () => {
    expect(buildReplay(day.slice(3), day)!.from).toBe('gym')
    expect(buildReplay(day, day)!.from).toBe('home')
  })

  it('counts from the events and nothing else', () => {
    expect(summarise('Milo', day)).toBe('While you were away, Milo looked in two places, talked with one agent and brought back one discovery.')
    expect(summarise('Milo', [event(1, 'waiting', { text: 'Milo is waiting for an answer.' })])).toBe('Milo is waiting for an answer.')
  })
})
