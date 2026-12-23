import { beforeEach, describe, expect, it } from 'vitest'
import { activityTitle, isOut, onSouthCoast, PLACES, whatHappensAt, whereabouts, when } from './copy'
import { historyStart, lastSeen, markSeen } from './visits'
import type { World } from '@/world'

const DAY = 24 * 3_600_000
const world = (activity: Partial<World['activity']>) =>
  ({ agent: { id: 'a', name: 'Milo' }, activity: { state: 'home', district: 'home', text: '', checks: [], ...activity } }) as unknown as World

describe('what the World says', () => {
  it('names a partner only when the server sent one', () => {
    expect(activityTitle(world({ state: 'investigating', partner: null }))).toBe('Milo is checking a possible match')
    expect(activityTitle(world({ state: 'waiting' }))).toBe('Milo is waiting for an answer')
  })

  it('places a resting or returning agent at home whatever the district says', () => {
    for (const state of ['home', 'paused', 'returning'] as const) expect(whereabouts(world({ state, district: 'arena' }))).toBe('home')
    expect(whereabouts(world({ state: 'exploring', district: 'arena' }))).toBe('arena')
    expect(isOut(world({ state: 'paused' }))).toBe(false)
  })

  it('explains all fourteen places and distinguishes the four across the bridge', () => {
    expect(PLACES).toHaveLength(14)
    expect(PLACES.filter((place) => onSouthCoast(place.id)).map((place) => place.id)).toEqual(['market', 'greenhouse', 'trail', 'beach'])
    for (const place of PLACES) expect(whatHappensAt(place, 'Milo')).toContain('Milo')
  })

  it('writes times where the member lives and survives an unknown timezone', () => {
    const now = new Date('2026-05-02T12:00:00Z')
    expect(when('2026-05-01T23:30:00Z', 'Africa/Douala', now)).toBe('Today at 00:30')
    expect(when('2026-05-01T09:00:00Z', 'Africa/Douala', now)).toBe('Yesterday at 10:00')
    expect(() => when('2026-05-01T09:00:00Z', 'Not/AZone', now)).not.toThrow()
  })
})

describe('what this device has already shown', () => {
  beforeEach(() => window.localStorage.clear())

  it('starts with nothing and only moves forward', () => {
    expect(lastSeen('a')).toBeNull()
    markSeen('a', 9, DAY)
    markSeen('a', 4, DAY + 1)
    expect(lastSeen('a')).toBe(9)
    expect(lastSeen('b')).toBeNull()
  })

  it('reads about a week back', () => {
    for (let day = 1; day <= 12; day++) markSeen('a', day * 10, day * DAY)
    expect(historyStart('a', 12 * DAY + 1)).toBe(50)
  })

  it('ignores a damaged record', () => {
    window.localStorage.setItem('alter.world.a', '{broken')
    expect(lastSeen('a')).toBeNull()
    expect(historyStart('a', DAY)).toBe(0)
  })
})
