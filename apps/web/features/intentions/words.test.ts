import { describe, expect, it } from 'vitest'
import { conditionsOf, moment, report, termsFrom, whoSentence } from './words'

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
    expect(report({ status: 'active', progress })).toContain('even when you’re away')
    expect(report({ status: 'active', progress, last_explored_at: '2026-03-09T00:00:00Z' })).toContain('I haven’t found a fit yet.')
  })
  it('says a paused agent is not looking', () => {
    expect(report({ status: 'active', progress }, true)).toBe('You paused me, so I am not looking for anyone right now.')
  })
  it('ignores old monthly introduction limits without losing real counts', () => {
    const note = "I've brought you the 3 introductions your plan includes this month. I'll look again on 1 April."
    expect(report({ status: 'active', progress: { ...progress, discoveries: 5, note } })).toBe('This has led to 5 introductions in your Discoveries.')
    expect(report({ status: 'active', progress: { ...progress, note } })).toContain('as I explore the island')
  })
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
