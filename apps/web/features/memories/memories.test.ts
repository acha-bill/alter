import { expect, it } from 'vitest'
import { levelOf, LEVELS, timesText, type Memory } from './copy'
import { withException } from './hearing-sheet'
import { search } from './memories-panel'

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

it('searches words, groups and privacy without minding accents', () => {
  const list = [{ id: '1', body: 'Café owner', category: 'background', visibility: 'private' }, { id: '2', body: 'Enjoys tennis', category: 'interests', visibility: 'shareable' }] as Memory[]
  const ids = (text: string) => search(list, text).map(({ id }) => id)
  expect(ids('cafe')).toEqual(['1'])
  expect(ids('interests shareable')).toEqual(['2'])
  expect(ids('')).toEqual(['1', '2'])
})
