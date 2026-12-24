import { describe, expect, it } from 'vitest'
import { daysFrom, momentOf, shortLabel, whenLabel } from './when'

const now = new Date(2026, 2, 2, 12)

describe('dates', () => {
  it('counts calendar days, not hours', () => expect(daysFrom(new Date(2026, 2, 2, 23, 59), new Date(2026, 2, 3, 0, 1))).toBe(1))
  it('reads naturally', () => {
    expect(whenLabel(new Date(2026, 2, 3, 10), now, false)).toBe('tomorrow at 10:00')
    expect(whenLabel(new Date(2026, 2, 14, 10), now, false)).toBe('Saturday 14 March at 10:00')
    expect(shortLabel(new Date(2026, 1, 27, 10), now, false)).toBe('Friday')
  })
  it('joins a day and a time on this device', () => expect(momentOf('2026-03-03', '10:30')).toEqual(new Date(2026, 2, 3, 10, 30)))
})
