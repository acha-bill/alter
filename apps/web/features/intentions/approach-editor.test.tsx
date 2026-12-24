import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { IntentionInput } from './api'
import { approachFor, cleanApproach, needsReview, newQuestion, suggestions } from './approach'
import { ApproachEditor } from './approach-editor'

const { post } = vi.hoisted(() => ({ post: vi.fn() }))
vi.mock('@/lib/api/client', () => ({ api: { POST: post }, call: (request: unknown) => request }))

function open(initial: IntentionInput) {
  const client = new QueryClient()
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

it('suggests questions for each goal without inventing answers or selecting a voice', () => {
  expect(approachFor({ category: 'dating' })).toEqual({ match_questions: [], priority: 2 })
  expect(approachFor({ category: 'sports', personality_id: 'quiet_observer' })).toEqual({ match_questions: [], priority: 2 })
  expect(suggestions('dating')[0]).not.toEqual(suggestions('entrepreneurship')[0])
  expect(suggestions('general').length).toBeGreaterThan(0)
})

it('uses every answer and keeps follow-up permission independent from the matching criteria', () => {
  const current = open({ category: 'dating', objective: 'A relationship' })
  expect(screen.queryByText(/Playful Sidekick|See all personalities/)).not.toBeInTheDocument()
  expect(screen.getByText(/use every answer/)).toBeInTheDocument()
  fireEvent.click(screen.getByRole('radio', { name: 'High' }))
  const question = screen.getByRole('button', { name: 'What kind of relationship are you looking for?' })
  expect(question.textContent).toBe('What kind of relationship are you looking for?')
  expect(question).toHaveAccessibleDescription('Casual · Open to either · Long-term')
  fireEvent.click(question)
  fireEvent.click(screen.getByRole('button', { name: 'Long-term' }))
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  expect(needsReview(current())).toBe(true)
  fireEvent.click(screen.getByRole('checkbox', { name: 'Open to either' }))
  expect(needsReview(current())).toBe(false)
  expect(current()).toMatchObject({ category: 'dating', priority: 3,
    match_questions: [{ answer: 'Long-term', acceptable: ['Open to either'], required: true, ask: false }] })
  expect(screen.getByRole('radio', { name: 'Keep private' })).toBeChecked()
  const original = current().match_questions?.[0]
  fireEvent.click(screen.getByRole('radio', { name: 'Allow follow-up' }))
  expect(current().match_questions?.[0]).toEqual({ ...original, ask: true })
  fireEvent.click(screen.getByRole('button', { name: 'Done with this question' }))
  expect(screen.getByText('Follow-up allowed')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'What kind of relationship are you looking for?' }))
  fireEvent.click(screen.getByRole('button', { name: 'Edit question' }))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'A different question?' } })
  expect(current().match_questions?.[0]?.ask).toBe(false)
  fireEvent.click(screen.getByRole('button', { name: 'Remove question 1' }))
  expect(current().match_questions).toEqual([])
})

it('accepts a custom answer and independent preferences without opting into follow-ups', () => {
  const current = open({ category: 'entrepreneurship' })
  fireEvent.click(screen.getByRole('button', { name: 'Which part of the business would you lead?' }))
  fireEvent.click(screen.getByRole('button', { name: 'Write my answer' }))
  fireEvent.change(screen.getByRole('textbox', { name: /In your own words/ }), { target: { value: 'Design' } })
  fireEvent.click(screen.getByRole('checkbox', { name: 'Sales' }))
  fireEvent.click(screen.getByRole('checkbox', { name: 'Engineering' }))
  fireEvent.click(screen.getByRole('button', { name: 'Done with this question' }))
  expect(screen.getByText('Your answer · Design')).toBeInTheDocument()
  expect(screen.getByText('Preferred · Sales or Engineering')).toBeInTheDocument()
  expect(screen.getByText('No follow-up')).toBeInTheDocument()
  expect(current().match_questions?.[0]).toMatchObject({ answer: 'Design', acceptable: ['Sales', 'Engineering'], required: false, ask: false })
})

it('explains a missing required answer on a private custom question', () => {
  const current = open({ category: 'sports' })
  fireEvent.click(screen.getByRole('button', { name: 'Write a question' }))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'What position do you play?' } })
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  expect(screen.getByText(/Without an answer that fits/)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Done with this question' })).toBeDisabled()
  fireEvent.change(screen.getByRole('textbox', { name: 'Answers you’d accept' }), { target: { value: 'Goalkeeper' } })
  fireEvent.click(screen.getByRole('button', { name: 'Done with this question' }))
  expect(screen.getByText('Required · Goalkeeper')).toBeInTheDocument()
  expect(current().match_questions?.[0]).toMatchObject({ answer: '', acceptable: ['Goalkeeper'], required: true, ask: false })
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
