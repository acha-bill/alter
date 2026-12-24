import { describe, expect, it } from 'vitest'
import { anchor, defaults, newResident, periodAt, population } from './population'

describe('World preview', () => {
  it('applies each automatic scaling threshold without exceeding active residents or the configured limit', () => {
    expect([0, 5, 6, 10, 11, 15, 16, 20, 21].map((n) => population(defaults, 15, n))).toEqual([
      10, 10, 7, 7, 4, 4, 2, 2, 0,
    ])
    expect(population({ ...defaults, enabled: false }, 10, 0)).toBe(0)
    expect(population({ ...defaults, maximum: 0 }, 10, 6)).toBe(0)
    expect(population({ ...defaults, automatic: false }, 3, 25)).toBe(3)
  })
  it('uses UTC boundaries and falls back to a preferred place', () => {
    expect([0, 5, 6, 12, 18, 22, 23].map(periodAt)).toEqual([
      'night',
      'night',
      'morning',
      'afternoon',
      'evening',
      'night',
      'night',
    ])
    const r = newResident({ avatars: ['moss'], accents: [], accessories: [], districts: [] })
    r.districts = ['park']
    r.schedule.evening = 'trail'
    expect(anchor(r, true, 'evening')).toBe('trail')
    expect(anchor(r, false, 'evening')).toBe('park')
    expect(anchor(r, true, 'morning')).toBe('park')
  })
})
