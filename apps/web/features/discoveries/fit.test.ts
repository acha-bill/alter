import { describe, expect, it } from 'vitest'
import { fitWords } from '@/components'
import { byPromise, type Summary } from './api'
import { evidence } from './words'

type Check = Summary['checks'][number]
const check = (label: string, state: Check['state']): Check => ({ key: label, label, state })
const reason = (label: string, certainty: 'confirmed' | 'inferred') => ({ label, certainty }) as Summary['reasons'][number]
const summary = (over: Partial<Summary>) => ({ status: 'seen', kind: 'intentional', checks: [], reasons: [], created_at: '2026-01-01T00:00:00Z', ...over }) as Summary

describe('evidence', () => {
  it('says every point once and keeps guesses apart from what is confirmed', () => {
    expect(evidence({
      headline: 'You both play tennis',
      reasons: [reason('You both play tennis.', 'confirmed'), reason('Free on Saturday mornings', 'confirmed'), reason('Likes a relaxed pace', 'inferred')],
      checks: [check('Free on Saturday mornings', 'met'), check('Likes a relaxed pace', 'met'), check('Within 25 km', 'met'), check('Plays doubles', 'unknown'), check('Beginner', 'unmet')],
      mismatches: ['They are not looking for a beginner'],
    })).toEqual({
      fits: ['Free on Saturday mornings', 'Within 25 km'],
      guessed: ['Likes a relaxed pace'],
      misses: ['They are not looking for a beginner'],
      unknown: ['Plays doubles'],
    })
  })

  it('is empty when nothing was compared', () => {
    expect(evidence({ reasons: [], checks: [] })).toEqual({ fits: [], guessed: [], misses: [], unknown: [] })
  })
})

describe('fitWords', () => {
  it('counts checks and never gives a score', () => {
    expect(fitWords([])).toBe('')
    expect(fitWords([check('a', 'met')])).toBe('The one check fits')
    expect(fitWords([check('a', 'met'), check('b', 'met')])).toBe('All 2 checks fit')
    expect(fitWords([check('a', 'met'), check('b', 'met'), check('c', 'unknown'), check('d', 'unmet')])).toBe('2 of 4 checks fit · 1 not known yet · 1 does not fit')
  })
})

describe('byPromise', () => {
  it('puts unread first, then what was asked for, then the best supported, then the newest', () => {
    const half = [check('a', 'met'), check('b', 'unknown')]
    const people = [
      summary({ id: 'older', checks: half }),
      summary({ id: 'newer', checks: half, created_at: '2026-01-02T00:00:00Z' }),
      summary({ id: 'best', checks: [check('a', 'met')] }),
      summary({ id: 'chance', kind: 'serendipitous', checks: [check('a', 'met')] }),
      summary({ id: 'unread', status: 'new' }),
    ]
    expect(people.toSorted(byPromise).map(({ id }) => id)).toEqual(['unread', 'best', 'newer', 'older', 'chance'])
  })
})
