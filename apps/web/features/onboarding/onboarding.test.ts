import { describe, expect, it } from 'vitest'
import type { Memory } from '@/features/memories/copy'
import { changesFor, chosenFrom, interestBody } from './facts'
import { fit } from './photo'
import { describePlan } from './plan'
import { currentScreen, previousScreen, resolveScreen } from './steps'

const memory = (id: string, category: Memory['category'], body: string) => ({ id, category, body }) as Memory

describe('intent-first onboarding', () => {
  it('takes new and returning members to the right step', () => {
    expect(currentScreen('eligibility')).toBe('welcome')
    expect(currentScreen('about')).toBe('about')
    expect(currentScreen('criteria')).toBe('criteria')
    expect(currentScreen('voice')).toBe('voice')
    expect(currentScreen('agent')).toBe('look')
    expect(currentScreen('intention')).toBe('intention')
  })
  it('resolves stale quiz links without reopening an assessment', () => {
    for (const url of ['check', 'result', 'personality', 'nonsense', '__proto__', null]) {
      expect(resolveScreen(url, 'about', false)).toBe('about')
    }
  })
  it('cannot skip the current checkpoint by changing the URL', () => {
    expect(resolveScreen('voice', 'criteria', false)).toBe('criteria')
    expect(resolveScreen('privacy', 'agent', true)).toBe('look')
    expect(resolveScreen('intention', 'eligibility', false)).toBe('welcome')
  })
  it('allows edits and skips goal-specific screens for people who chose to decide later', () => {
    expect(resolveScreen('voice', 'intention', false)).toBe('voice')
    expect(previousScreen('look', false, 'agent')).toBe('voice')
    expect(previousScreen('look', true, 'agent')).toBe('about')
    expect(previousScreen('place', false, 'about')).toBe('about')
    expect(previousScreen('welcome', false, 'eligibility')).toBeNull()
  })
})

describe('interests and free times', () => {
  const saved = [memory('a', 'interests', 'Enjoys music'), memory('b', 'interests', 'Enjoys Chess'), memory('c', 'availability', 'Free on Saturday mornings'), memory('d', 'availability', 'Works shifts')]
  it('reads its own memories back', () => {
    expect(chosenFrom(saved)).toEqual({ interests: ['Music', 'Chess'], times: ['Saturday mornings'] })
    expect(interestBody('Live music')).toBe('Enjoys live music')
  })
  it('passes a dislike to the notebook without calling it something the member enjoys', () => {
    expect(interestBody('I don’t like hot chocolate')).toBe('I don’t like hot chocolate')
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

it('retells the plan without repeating requirements or switching the speaker', () => {
  const plan = describePlan({
    objective: 'Find a mentor who can give me feedback on my portfolio', remote_ok: true,
    requirements: [{ label: 'Can give me feedback on my portfolio' }], preferences: [{ label: 'Willing to mentor' }],
  }, '')
  expect(plan).toBe('I’ll look for a mentor who can give you feedback on your portfolio. I’ll ask around to see who can meet online.')
})

it('includes the chosen radius, meeting time, group size and level', () => {
  const plan = describePlan({ objective: 'Meet other musicians', group_size: 5, mode: 'group', level: 'beginner',
    max_distance_km: 10, availability: ['sat_morning'] }, 'Toronto, Ontario, Canada')
  expect(plan).toContain('a group of 5, including you')
  expect(plan).toContain('Saturday mornings within 10 km of central Toronto')
  expect(plan).toContain('beginner level')
  expect(plan).not.toContain('online')
})
