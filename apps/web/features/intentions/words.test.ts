import { describe, expect, it } from 'vitest'
import { conditionsOf, moment, nextLook, report, termsFrom, whoSentence } from './words'

const progress = { considered: 0, investigating: 0, discoveries: 0 }
const now = new Date('2026-03-10T12:00:00Z')

describe('report', () => {
  it('gives real numbers and the reason', () => {
    expect(report({ status: 'active', progress: { considered: 4, investigating: 1, discoveries: 0, note: 'None are free on Saturdays.' } })).toBe(
      'I have compared 4 people with what you asked for. I am asking 1 agent about the details now. None are free on Saturdays.',
    )
  })
  it('leaves out numbers and lines that would confuse', () => {
    expect(report({ status: 'active', last_explored_at: '2026-03-09T00:00:00Z', progress: { considered: 1, investigating: 0, discoveries: 2, note: 'Your agent has looked, and will look again.' } })).toBe('This has led to 2 introductions in your Discoveries.')
  })
  it('does not claim to have looked before it has', () => {
    expect(report({ status: 'active', progress })).toContain('I have not compared anyone yet')
    expect(report({ status: 'active', progress, last_explored_at: '2026-03-09T00:00:00Z' })).toContain('nobody to compare')
  })
  it('says a paused agent is not looking', () => {
    expect(report({ status: 'active', progress }, true)).toBe('You paused me, so I am not looking for anyone right now.')
    expect(nextLook({ status: 'active', next_explore_at: '2026-03-11T12:00:00Z' }, true, now)).toBeNull()
  })
})

it('names the next search once', () => {
  const next_explore_at = '2026-04-01T00:00:00Z'
  expect(nextLook({ status: 'active', next_explore_at, progress: { ...progress, note: 'I’ll look again on 1 April.' } }, false, now)).toBeNull()
  expect(nextLook({ status: 'active', next_explore_at, progress }, false, now)).toMatch(/^I go out again on /)
})

describe('whoSentence', () => {
  it('states each criterion the search uses', () => {
    expect(whoSentence({ topics: ['trail_running'], level: 'advanced', max_distance_km: 10, remote_ok: true, availability: ['sun_morning', 'weekday_evening'], mode: 'group', group_size: 4 })).toBe(
      'I will look for people interested in trail running at advanced level, within 10 km of your city centre, or online from anywhere. They should be free on weekday evenings and Sunday mornings. I will put together a group of 4, counting you.',
    )
  })
  it('does not invent limits', () => {
    expect(whoSentence({ level: 'any', max_distance_km: 20000 })).toBe('I will look for people, at any distance. Any time of the week is fine.')
  })
})

it('conditions survive the round trip and keep their topic', () => {
  const input = { requirements: [{ label: 'Speaks French', topic: 'french' }], preferences: [], exclusions: [{ label: 'Smokes', topic: null }] }
  expect(termsFrom(conditionsOf(input))).toEqual(input)
})

it('names days by the member’s calendar', () => {
  expect(moment('2026-03-10T18:30:00Z', now, 'UTC')).toBe('today at 18:30')
  expect(moment('2026-03-11T01:00:00Z', now, 'America/Toronto')).toBe('today at 21:00')
  expect(moment('2026-03-13T09:00:00Z', now, 'UTC')).toBe('on Friday 13 March')
})
