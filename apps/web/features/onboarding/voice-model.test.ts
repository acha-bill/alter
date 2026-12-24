import { describe, expect, it } from 'vitest'
import { recommendVoice, voiceScenario } from './voice-model'

describe('personality for an intention', () => {
  it('offers a distinct pair of scenarios in every supported category', () => {
    const categories = ['dating', 'friendship', 'entrepreneurship', 'professional_networking', 'mentorship', 'sports', 'fitness',
      'community', 'parenthood', 'learning', 'shared_activities', 'travel', 'creative_collaboration', 'volunteering', 'entertainment']
    const scenarios = categories.map(voiceScenario)
    expect(new Set(scenarios.map(x => x.opening.legend)).size).toBe(categories.length)
    for (const scene of scenarios) {
      for (const group of [scene.opening, scene.followup]) {
        expect(new Set(group.options.map(x => x.label)).size).toBe(3)
      }
    }
    expect(voiceScenario('unknown')).toEqual(voiceScenario('general'))
  })

  it('never invents a preference when the member skips either question', () => {
    expect(recommendVoice({})).toBeUndefined()
    expect(recommendVoice({ tone: 'playful' })).toEqual({ id: 'playful_sidekick', reason: 'You chose a playful start.' })
    expect(recommendVoice({ aim: 'plan' })).toEqual({ id: 'practical_planner', reason: 'You chose a concrete next step.' })
  })

  it('changes the proposed voice when either answer changes', () => {
    expect(recommendVoice({ tone: 'gentle', aim: 'listen' })?.id).toBe('warm_encourager')
    expect(recommendVoice({ tone: 'direct', aim: 'check' })?.id).toBe('careful_researcher')
    expect(recommendVoice({ tone: 'direct', aim: 'plan' })?.id).toBe('practical_planner')
    expect(recommendVoice({ tone: 'playful', aim: 'plan' })?.id).toBe('bold_starter')
    const { opening, followup } = voiceScenario('dating')
    const ids = new Set(opening.options.flatMap(({ value: tone }) => [
      recommendVoice({ tone })?.id,
      ...followup.options.map(({ value: aim }) => recommendVoice({ tone, aim })?.id),
    ]))
    expect(ids.has(undefined)).toBe(false)
    expect(ids.size).toBe(12)
  })
})
