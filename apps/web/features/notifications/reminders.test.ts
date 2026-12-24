import { describe, expect, it } from 'vitest'
import { languageNames } from '@/features/onboarding/places'
import { arrival, dayFor, dueAt, upcoming, type Reminder } from './reminder'

const now = new Date(2026, 0, 31, 12)

describe('when a reminder is due', () => {
  it('counts calendar days and never skips a short month', () => {
    expect(dayFor('tomorrow', now)).toEqual(new Date(2026, 1, 1))
    expect(dayFor('week', now)).toEqual(new Date(2026, 1, 7))
    expect(dayFor('month', now)).toEqual(new Date(2026, 1, 28))
    expect(dayFor('month', new Date(2026, 11, 23))).toEqual(new Date(2027, 0, 23))
  })
  it('gives the moment, or says what is missing', () => {
    expect(dueAt('tomorrow', null, '09:00', now)).toEqual({ at: new Date(2026, 1, 1, 9) })
    expect(dueAt('pick', '2026-01-31', '14:00', now)).toEqual({ at: new Date(2026, 0, 31, 14) })
    expect(dueAt(null, null, '09:00', now)).toEqual({ problem: 'Choose when.' })
    expect(dueAt('pick', null, '09:00', now)).toHaveProperty('problem')
    expect(dueAt('pick', '2026-01-31', '09:00', now)).toHaveProperty('problem')
    expect(dueAt('pick', '2028-02-01', '09:00', now)).toHaveProperty('problem')
  })
})

it('lists only what has not arrived, soonest first', () => {
  const item = (id: string, due_at: string, sent = false): Reminder => ({ id, due_at, sent, body: 'x', connection_id: null })
  expect(upcoming([item('b', '2026-03-01T09:00:00Z'), item('done', '2026-01-01T09:00:00Z', true), item('a', '2026-02-01T09:00:00Z')]).map(({ id }) => id)).toEqual(['a', 'b'])
})

it('explains reminder timing and muted alerts without asking about delivery methods', () => {
  const choices = { email_enabled: true, email_mode: 'immediate' as const, muted_kinds: [], quiet_start: null, quiet_end: null, hide_content: true }
  expect(arrival(choices)).toBe('Your reminder appears in Notifications at the time you chose.')
  expect(arrival({ ...choices, email_enabled: false })).toBe(arrival(choices))
  expect(arrival({ ...choices, quiet_start: '22:00', quiet_end: '08:00' })).toContain('quiet hours end at 08:00')
  expect(arrival({ ...choices, muted_kinds: ['follow_up'] })).toContain('Alerts for reminders are off')
})

it('names languages whichever form is stored', () => {
  expect(languageNames(['en', 'English', 'en-GB', 'fr', 'zh', 'tl', 'pa'])).toEqual(['English', 'French', 'Mandarin', 'Tagalog', 'Punjabi'])
  expect(languageNames(['Ga', 'Twi', 'Sign language'])).toEqual(['Ga', 'Twi', 'Sign language'])
})
