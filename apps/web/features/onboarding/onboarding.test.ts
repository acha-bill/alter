import { describe, expect, it } from 'vitest'
import type { Memory } from '@/features/memories/copy'
import { nearbyCities } from './city'
import { questionsLeft } from './check'
import { changesFor, chosenFrom, interestBody } from './facts'
import { fit } from './photo'
import { matchZones } from './places'
import { currentScreen, previousScreen, resolveScreen } from './steps'

const at = (onboarding_step: 'eligibility' | 'personality' | 'agent' | 'about' | 'privacy' | 'intention', area_label = '') => ({ me: { onboarding_step, area_label, has_location: false }, hasResult: false })
const memory = (id: string, category: Memory['category'], body: string) => ({ id, category, body }) as Memory

describe('which screen someone is on', () => {
  it('follows what the server has saved', () => {
    expect(currentScreen(at('eligibility'))).toBe('welcome')
    expect(currentScreen(at('personality'))).toBe('check')
    expect(currentScreen(at('personality', 'Port Credit'))).toBe('check')
    expect(previousScreen('place', 'about')).toBe('about')
    expect(currentScreen({ ...at('personality', 'Port Credit'), hasResult: true })).toBe('result')
    expect(currentScreen(at('intention'))).toBe('intention')
  })
  it('never lets the address run ahead, and ignores nonsense', () => {
    expect(resolveScreen('privacy', at('agent'))).toBe('personality')
    expect(resolveScreen('nonsense', at('about'))).toBe('about')
    expect(resolveScreen(null, at('about'))).toBe('about')
  })
  it('allows going back to correct something', () => {
    expect(resolveScreen('about', at('privacy'))).toBe('about')
    expect(previousScreen('privacy', 'privacy')).toBe('about')
    expect(previousScreen('welcome', 'eligibility')).toBeNull()
  })
})

describe('questions left', () => {
  it('is honest about being an estimate', () => {
    expect(questionsLeft(0, 8)).toMatch(/^About 8/)
    expect(questionsLeft(7, 8)).toBe('Last question')
    expect(questionsLeft(9, 8)).toBe('Last question')
  })
})

describe('interests and free times', () => {
  const saved = [memory('a', 'interests', 'Enjoys music'), memory('b', 'interests', 'Enjoys Chess'), memory('c', 'availability', 'Free on Saturday mornings'), memory('d', 'availability', 'Works shifts')]
  it('reads its own memories back', () => {
    expect(chosenFrom(saved)).toEqual({ interests: ['Music', 'Chess'], times: ['Saturday mornings'] })
    expect(interestBody('Live music')).toBe('Enjoys live music')
  })
  it('changes only what differs, and leaves times said in other words alone', () => {
    expect(changesFor(saved, { interests: ['Music', 'Yoga'], times: [] })).toEqual({ add: [{ category: 'interests', body: 'Enjoys yoga' }], remove: ['b', 'c'] })
    expect(changesFor(saved, chosenFrom(saved))).toEqual({ add: [], remove: [] })
  })
})

it('shrinks photos but never enlarges them', () => {
  expect(fit(4000, 3000)).toEqual({ width: 1600, height: 1200 })
  expect(fit(300, 200)).toEqual({ width: 300, height: 200 })
})

it('finds a time zone by its city', () => {
  expect(matchZones('toronto', ['America/Toronto', 'Europe/Paris'])).toEqual(['America/Toronto'])
})

it('offers nearby city centres only, ignoring regions and distant places', () => {
  const places = { Canada: [], Ontario: [], Toronto: [43.653, -79.384], Mississauga: [43.579, -79.658] }
  expect(nearbyCities(places, 43.57, -79.65)).toEqual(['Mississauga', 'Toronto'])
  expect(nearbyCities(places, 0, 0)).toEqual([])
})
