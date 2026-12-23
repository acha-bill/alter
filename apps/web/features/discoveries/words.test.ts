import { expect, it } from 'vitest'
import type { Exchange } from './words'
import { allowanceSentence, questionFrom, standing, tellApart, unanswered } from './words'

const line = (from: 'mine' | 'theirs', kind: Exchange[number]['kind']) => ({ from, kind, body: '', certainty: 'confirmed' as const, created_at: '' })

it('counts only my questions that have no reply', () => {
  expect(unanswered([line('mine', 'statement'), line('theirs', 'question'), line('mine', 'answer')])).toBe(0)
  expect(unanswered([line('mine', 'question'), line('theirs', 'answer'), line('mine', 'question')])).toBe(1)
  expect(unanswered([line('mine', 'question'), line('theirs', 'declined')])).toBe(0)
})

it('turns what is unknown into a question', () => {
  expect(questionFrom('Whether Sam plays singles')).toBe('Can you tell me whether Sam plays singles?')
  expect(questionFrom('Plays every week.')).toBe('Can you tell me about this: Plays every week?')
  expect(questionFrom('Is Sam free?')).toBe('Is Sam free?')
})

it('never says who ended an introduction', () => {
  expect(standing({ status: 'closed', direction: 'outgoing' })).toBe('Not going ahead')
})

it('explains the allowance with the day it starts again', () => {
  expect(allowanceSentence({ used: 3, limit: 3, resets_at: '2027-01-01T00:00:00Z' }, 'Milo')).toContain('all 3 people your plan includes this month. The count starts again on 1 January.')
  expect(allowanceSentence({ used: 1, limit: null, resets_at: null }, 'Milo')).toBe('Milo has brought you 1 person this month. Your plan has no fixed limit.')
})

it('tells two agents with the same name apart', () => {
  const discovery = { person: { first_name: 'Ana', agent: { name: 'Pip' } } }
  expect(tellApart(discovery, 'pip').person.agent.name).toBe('Ana’s agent')
  expect(tellApart(discovery, 'Milo')).toBe(discovery)
})
