import { describe, expect, it } from 'vitest'
import type { Memory } from '@/features/memories/copy'
import { questionsLeft } from './check'
import { changesFor, chosenFrom, interestBody } from './facts'
import { fit } from './photo'
import { describePlan } from './plan'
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
