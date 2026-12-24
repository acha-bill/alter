import { expect, it } from 'vitest'
import { levelOf, LEVELS, timesText, type Memory } from './copy'
import { withException } from './hearing-sheet'
import { interestsOf } from './interests-panel'

it('says times in as few words as they need', () => {
  expect(timesText([])).toBe('Any time')
  expect(timesText(['sat_morning'])).toBe('Saturday mornings')
  expect(timesText(['sat_morning', 'sat_afternoon', 'sat_evening', 'sun_morning', 'sun_afternoon', 'sun_evening', 'weekday_evening'])).toBe('Weekday evenings and weekends')
  expect(timesText(['sat_morning', 'sun_morning'])).toBe('Weekend mornings')
  expect(timesText(['sat_morning', 'sun_evening'])).toBe('Saturday mornings and Sunday evenings')
})

it('never repeats a fact to another agent unless it is shareable', () => {
  for (const level of [...LEVELS, levelOf('restricted')]) expect(level.heard('Lives alone', 'Sam').includes('Lives alone')).toBe(level.value === 'shareable')
})

it('replaces and removes one exception, leaving the others', () => {
  const other = { intention_category: 'sports', memory_category: 'interests' as const, visibility: 'ask' as const }
  const one = withException([other], 'friendship', 'interests', 'private')
  expect(one).toHaveLength(2)
  expect(withException(one, 'friendship', 'interests', 'ask')).toHaveLength(2)
  expect(withException(one, 'friendship', 'interests', null)).toEqual([other])
})

it('shows interests from onboarding and Talk without exposing unrelated context', () => {
  const list = [
    { id: '1', source: 'chat', category: 'background' },
    { id: '2', source: 'onboarding', category: 'interests', visibility: 'restricted' },
    { id: '3', source: 'chat', category: 'interests', visibility: 'private' },
    { id: '4', source: 'onboarding', category: 'availability' },
  ] as Memory[]
  expect(interestsOf(list)).toEqual([list[1], list[2]])
  expect(interestsOf([])).toEqual([])
})
