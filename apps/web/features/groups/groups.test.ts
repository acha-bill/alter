import { expect, it } from 'vitest'
import { missing, placesLeft, standing, type Group } from './group'

const group = (over: Partial<Group>): Group => ({ id: 'g', name: 'Runners', purpose: '', category: 'sports', cadence: 'weekly', target_size: 6, state: 'forming', my_state: 'joined', is_owner: true, joined_count: 1, pending_count: 2, members: [], conversation_id: null, ...over })

it('says how many are still needed', () => {
  expect(missing(group({}))).toBe(2)
  expect(standing(group({ joined_count: 2 }))).toBe('Starts when 3 people have joined. 1 person to go.')
  expect(standing(group({ my_state: 'invited', joined_count: 1 }))).toBe('You are invited. 1 person has joined so far.')
  expect(standing(group({ state: 'active', joined_count: 4 }))).toBe('4 people of 6, including you.')
})

it('never offers more places than there are', () => {
  expect(placesLeft(group({}))).toBe(3)
  expect(placesLeft(group({ joined_count: 4, pending_count: 5 }))).toBe(0)
})
