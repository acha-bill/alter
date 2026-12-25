import { describe, expect, it } from 'vitest'
import type { Memory } from '@/features/memories/copy'
import { changesFor, chosenFrom, interestBody } from './facts'
import { fit } from './photo'
import { describePlan, districtName } from './plan'
import { currentScreen, previousScreen, resolveScreen } from './steps'

const memory = (id: string, category: Memory['category'], body: string) => ({ id, category, body }) as Memory

describe('onboarding in four screens', () => {
  it('covers every server checkpoint with a name, a goal, compatibility and a plan', () => {
    expect(currentScreen('eligibility')).toBe('you')
    expect(currentScreen('about')).toBe('you')
    expect(currentScreen('criteria')).toBe('criteria')
    expect(currentScreen('agent')).toBe('criteria')
    expect(currentScreen('privacy')).toBe('match')
    expect(currentScreen('intention')).toBe('intention')
  })
  it('resolves stale quiz links without reopening an assessment', () => {
    for (const url of ['welcome', 'check', 'result', 'personality', 'nonsense', '__proto__', null]) {
      expect(resolveScreen(url, 'about')).toBe('you')
    }
  })
  it('cannot skip the current checkpoint by changing the URL', () => {
    expect(resolveScreen('voice', 'criteria')).toBe('criteria')
    expect(resolveScreen('intention', 'eligibility')).toBe('you')
    for (const detour of ['match', 'privacy', 'look', 'name', 'about', 'place']) expect(resolveScreen(detour, 'agent')).toBe('criteria')
  })
  it('opens optional details from the plan and returns to it', () => {
    expect(resolveScreen('voice', 'intention')).toBe('criteria')
    expect(resolveScreen('name', 'intention')).toBe('look')
    for (const detour of ['look', 'about', 'place', 'privacy'] as const) {
      expect(resolveScreen(detour, 'intention')).toBe(detour)
      expect(previousScreen(detour)).toBe('intention')
    }
    expect(previousScreen('intention')).toBe('match')
    expect(previousScreen('match')).toBe('criteria')
    expect(previousScreen('criteria')).toBe('you')
    expect(previousScreen('you')).toBeNull()
  })
})

describe('interests', () => {
  const saved = [memory('a', 'interests', 'Enjoys music'), memory('b', 'interests', 'Enjoys Chess'), memory('c', 'availability', 'Free on Saturday mornings'), memory('d', 'availability', 'Works shifts')]
  it('reads its own memories back', () => {
    expect(chosenFrom(saved)).toEqual({ interests: ['Music', 'Chess'] })
    expect(interestBody('Live music')).toBe('Enjoys live music')
  })
  it('passes a dislike to the notebook without calling it something the member enjoys', () => {
    expect(interestBody('I don’t like hot chocolate')).toBe('I don’t like hot chocolate')
  })
  it('changes only what differs, and never touches free times saved earlier', () => {
    expect(changesFor(saved, { interests: ['Music', 'Yoga'] })).toEqual({ add: [{ category: 'interests', body: 'Enjoys yoga' }], remove: ['b'] })
    expect(changesFor(saved, chosenFrom(saved))).toEqual({ add: [], remove: [] })
  })
})

it('shrinks photos but never enlarges them', () => {
  expect(fit(4000, 3000)).toEqual({ width: 1600, height: 1200 })
  expect(fit(300, 200)).toEqual({ width: 300, height: 200 })
})

it('retells the plan without repeating requirements or switching the speaker', () => {
  const plan = describePlan({
    objective: 'Find a mentor who can give me feedback on my portfolio', remote_ok: true,
    requirements: [{ label: 'Can give me feedback on my portfolio' }], preferences: [{ label: 'Willing to mentor' }],
  }, null)
  expect(plan).toBe('I’ll look for a mentor who can give you feedback on your portfolio. I’ll ask around to see who can meet online.')
})

const toronto = { label: 'Toronto, Ontario, Canada', name: 'Toronto', wide: false }
const ontario = { label: 'Ontario, Canada', name: 'Ontario', wide: true }

it('includes the chosen radius, meeting time, group size and level', () => {
  const plan = describePlan({ objective: 'Meet other musicians', group_size: 5, mode: 'group', level: 'beginner',
    max_distance_km: 10, availability: ['sat_morning'] }, toronto)
  expect(plan).toContain('a group of 5, including you')
  expect(plan).toContain('Saturday mornings within 10 km of central Toronto')
  expect(plan).toContain('beginner level')
  expect(plan).not.toContain('online')
})

it('says where it looks: near the city, across a province, online, or both', () => {
  const search = (remote_ok: boolean, place: typeof toronto | null) => describePlan({ objective: 'Meet other musicians', recurrence: 'recurring', remote_ok }, place)
  expect(search(false, toronto)).toContain('regularly within 25 km of central Toronto.')
  expect(search(true, toronto)).toContain('regularly within 25 km of central Toronto or online.')
  expect(search(false, ontario)).toContain('regularly anywhere in Ontario.')
  expect(search(true, ontario)).toContain('regularly anywhere in Ontario or online.')
  expect(search(true, null)).toContain('regularly online.')
})

it('names places the way people say them', () => {
  expect(districtName('Gym')).toBe('the Gym')
  expect(districtName('The Library')).toBe('the Library')
  expect(districtName('Central Park')).toBe('Central Park')
  expect(districtName()).toBe('the island')
})
