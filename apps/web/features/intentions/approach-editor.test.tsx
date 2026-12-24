import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { keys } from '@/lib/api/keys'
import type { IntentionInput } from './api'
import { approachFor, cleanApproach, needsReview, newQuestion, suggestions } from './approach'
import { ApproachEditor } from './approach-editor'

const { post } = vi.hoisted(() => ({ post: vi.fn() }))
vi.mock('@/lib/api/client', () => ({ api: { POST: post }, call: (request: unknown) => request }))

function open(initial: IntentionInput) {
  const client = new QueryClient()
  client.setQueryData(keys.catalog, { personalities: [
    { id: 'playful_sidekick', name: 'Playful Sidekick' },
    { id: 'straight_shooter', name: 'Straight Shooter' },
    { id: 'curious_explorer', name: 'Curious Explorer' },
    { id: 'quiet_observer', name: 'Quiet Observer' },
  ] })
  let current = initial
  function Form() {
    const [value, setValue] = useState(initial)
    return <ApproachEditor value={value} onChange={changes => {
      current = { ...value, ...changes }
      setValue(current)
    }} />
  }
  render(<QueryClientProvider client={client}><Form /></QueryClientProvider>)
  return () => current
}

it('starts with a distinct suggested personality for each purpose without inventing answers', () => {
  expect(approachFor({ category: 'dating' })).toEqual({ personality_id: 'playful_sidekick', match_questions: [], priority: 2 })
  expect(approachFor({ category: 'entrepreneurship' }).personality_id).toBe('straight_shooter')
  expect(approachFor({ category: 'sports', personality_id: 'quiet_observer' }).personality_id).toBe('quiet_observer')
  expect(suggestions('dating')[0]).not.toEqual(suggestions('entrepreneurship')[0])
  expect(suggestions('general').length).toBeGreaterThan(0)
})

it('edits the style, importance and bilateral answers independently and never shares answers', () => {
  const current = open({ category: 'dating', objective: 'A relationship' })
  expect(screen.getByRole('radio', { name: 'Playful Sidekick' })).toBeChecked()
  fireEvent.click(screen.getByRole('button', { name: 'See all personalities' }))
  fireEvent.click(screen.getByRole('radio', { name: 'Quiet Observer' }))
  fireEvent.click(screen.getByRole('radio', { name: 'High' }))
  fireEvent.click(screen.getByRole('button', { name: 'What kind of relationship are you looking for?' }))
  fireEvent.click(screen.getByRole('button', { name: 'Long-term' }))
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  expect(needsReview(current())).toBe(true)
  fireEvent.click(screen.getByRole('checkbox', { name: 'Open to either' }))
  expect(needsReview(current())).toBe(false)
  expect(current()).toMatchObject({ category: 'dating', personality_id: 'quiet_observer', priority: 3,
    match_questions: [{ answer: 'Long-term', acceptable: ['Open to either'], required: true, ask: false }] })
  fireEvent.click(screen.getByRole('checkbox', { name: /Let my agent ask/ }))
  expect(current().match_questions?.[0]?.ask).toBe(true)
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'A different question?' } })
  expect(current().match_questions?.[0]?.ask).toBe(false)
  fireEvent.click(screen.getByRole('button', { name: 'Remove question 1' }))
  expect(current().match_questions).toEqual([])
})

it('keeps suggested questions optional and passes only category and objective to suggestions', async () => {
  const goal = { category: 'entrepreneurship', objective: 'Find a cofounder' }
  const current = open({ ...goal, match_questions: [{ ...newQuestion('One question?'), answer: 'Private value' }] })
  post.mockResolvedValue({ items: ['Which role would you prefer?'] })
  fireEvent.click(screen.getByRole('button', { name: 'Suggest questions for my goal' }))
  const suggestion = await screen.findByRole('button', { name: 'Which role would you prefer?' })
  expect(post).toHaveBeenCalledExactlyOnceWith('/v1/intentions/questions', { body: goal })
  expect(current().match_questions).toHaveLength(1)
  fireEvent.click(suggestion)
  expect(current().match_questions?.[1]).toEqual(newQuestion('Which role would you prefer?'))
  const field = screen.getByRole('textbox', { name: /Answers you’d accept/ })
  fireEvent.change(field, { target: { value: ' Sales ' } })
  expect(field).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Add another answer' }))
  fireEvent.change(screen.getByRole('textbox', { name: /Accepted answer 2/ }), { target: { value: 'Operations' } })
  expect(cleanApproach(current()).match_questions[1]?.acceptable).toEqual(['Sales', 'Operations'])
})

it('rejects empty and duplicate questions and supports a question-only conversation prompt', () => {
  const question = { ...newQuestion('What would you build?'), ask: true }
  expect(needsReview({ match_questions: [newQuestion()] })).toBe(true)
  expect(needsReview({ match_questions: [question] })).toBe(false)
  expect(needsReview({ match_questions: [question, { ...question, question: '  what would you build? ' }] })).toBe(true)
})
