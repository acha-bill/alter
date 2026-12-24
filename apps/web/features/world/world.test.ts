import { beforeEach, describe, expect, it } from 'vitest'
import { activityTitle, findPlaces, landmark, isOut, isStrolling, PLACES, whatHappensAt, when } from './copy'
import { historyStart, lastSeen, markSeen } from './visits'
import { whereabouts, type World } from '@/world/core/events'

const DAY = 24 * 3_600_000
const world = (activity: Partial<World['activity']>) =>
  ({ agent: { id: 'a', name: 'Milo' }, activity: { state: 'home', district: 'home', text: '', checks: [], ...activity } }) as unknown as World

describe('what the World says', () => {
  it('names a partner only when the server sent one', () => {
    expect(activityTitle(world({ state: 'investigating', partner: null }))).toBe('Milo is checking a possible match')
    expect(activityTitle(world({ state: 'waiting' }))).toBe('Milo is waiting for an answer')
  })

  it('places a resting or returning agent at home whatever the district says', () => {
    for (const state of ['home', 'paused', 'returning'] as const) expect(whereabouts(world({ state, district: 'gym' }))).toBe('home')
    expect(whereabouts(world({ state: 'exploring', district: 'gym' }))).toBe('gym')
    expect(isOut(world({ state: 'paused' }))).toBe(false)
    expect(isOut(world({ state: 'exploring', district: 'gym' }))).toBe(true)
    for (const state of ['home', 'returning'] as const) {
      const arrived = world({ state, district: 'home', text: 'Milo is at home with a discovery for you.' })
      expect(isOut(arrived)).toBe(false)
      expect(activityTitle(arrived)).toBe('Milo is at home')
    }
    expect(whatHappensAt(landmark('home')!, 'Milo')).not.toMatch(/memor/i)
  })

  it('gives each destination a single label, neighbourhood and purpose', () => {
    expect(new Set(PLACES.map(p => p.id)).size).toBe(45)
    const areas = new Set(PLACES.map(place => place.neighbourhood))
    expect(areas.size).toBe(10)
    expect(PLACES.filter(p => p.neighbourhood === 'Sports & Fitness').map(p => p.name)).toEqual(['Gym'])
    const walking = world({ state: 'exploring', text: 'Milo is watching the waves.', intention_id: null })
    expect(isStrolling(walking)).toBe(true)
    expect(activityTitle(walking)).toBe('Milo is watching the waves')
    for (const place of PLACES) expect(whatHappensAt(place, 'Milo')).toContain('Milo')
  })

  it('finds shared destinations by activity and former name', () => {
    for (const query of ['basketball court', 'football', 'tennis', 'pool', 'yoga', 'sports center']) {
      expect(findPlaces(query)[0]?.name, query).toBe('Gym')
    }
    for (const query of ['cinema', 'concert', 'movie theater', 'live music', 'plays']) {
      expect(findPlaces(query)[0]?.name, query).toBe('Theatre')
    }
    expect(landmark('arena')?.id).toBe('gym')
    expect(landmark('pavilion')?.id).toBe('theatre')
    expect(landmark('nonexistent')).toBeUndefined()
    expect(findPlaces('   ')).toEqual([])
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
