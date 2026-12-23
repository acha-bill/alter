import { describe, expect, it } from 'vitest'
import { openPlans, stageOf, type Plan } from './plan'
import { placeText } from './propose-plan'
import { daysFrom, momentOf, shortLabel, whenLabel } from './when'

const now = new Date(2026, 2, 2, 12)
const plan = (over: Partial<Plan>): Plan => ({ id: 'p', conversation_id: 'c', proposed_by: 'ana', title: 'Coffee', place: '', starts_at: new Date(2026, 2, 3, 10).toISOString(), state: 'proposed', responses: [], my_feedback: null, ...over }) as Plan
const yes = [{ profile_id: 'me', response: 'yes' as const }]
const past = new Date(2026, 2, 1, 10).toISOString()

describe('stageOf', () => {
  it.each([
    ['answer', plan({})],
    ['waiting', plan({ responses: yes })],
    ['confirmed', plan({ responses: yes, state: 'confirmed' })],
    ['review', plan({ responses: yes, state: 'done', starts_at: past })],
    ['over', plan({ responses: yes, state: 'done', starts_at: past, my_feedback: 'great' })],
    ['over', plan({ responses: [{ profile_id: 'me', response: 'no' }], state: 'done', starts_at: past })],
    ['over', plan({ responses: yes, starts_at: past })],
    ['cancelled', plan({ state: 'cancelled' })],
  ])('is %s', (stage, value) => expect(stageOf(value, 'me', now)).toBe(stage))

  it('puts what needs an answer first and leaves out what is finished', () => {
    const found = openPlans([plan({ id: 'on', state: 'confirmed', responses: yes }), plan({ id: 'off', state: 'cancelled' }), plan({ id: 'ask' })], 'me', now)
    expect(found.map(({ plan: { id } }) => id)).toEqual(['ask', 'on'])
  })
})

describe('dates', () => {
  it('counts calendar days, not hours', () => expect(daysFrom(new Date(2026, 2, 2, 23, 59), new Date(2026, 2, 3, 0, 1))).toBe(1))
  it('reads naturally', () => {
    expect(whenLabel(new Date(2026, 2, 3, 10), now, false)).toBe('tomorrow at 10:00')
    expect(whenLabel(new Date(2026, 2, 14, 10), now, false)).toBe('Saturday 14 March at 10:00')
    expect(shortLabel(new Date(2026, 1, 27, 10), now, false)).toBe('Friday')
  })
  it('joins a day and a time on this device', () => expect(momentOf('2026-03-03', '10:30')).toEqual(new Date(2026, 2, 3, 10, 30)))
})

it('writes a place the other person can understand', () => {
  expect(placeText('cafe', ' Blue Door ')).toBe('A café: Blue Door')
  expect(placeText('park', '')).toBe('A park')
  expect(placeText('later', 'ignored')).toBe('')
})
