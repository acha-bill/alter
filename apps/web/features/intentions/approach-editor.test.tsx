import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { IntentionInput } from './api'
import { approachFor, cleanApproach, needsReview, newQuestion, suggestions } from './approach'
import { ApproachEditor, ApproachSummary } from './approach-editor'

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
  expect(approachFor({ category: 'dating' })).toEqual({ match_questions: [] })
  expect(approachFor({ category: 'sports', personality_id: 'quiet_observer' })).toEqual({ match_questions: [] })
  expect(suggestions('dating')[0]).not.toEqual(suggestions('entrepreneurship')[0])
  expect(suggestions('general').length).toBeGreaterThan(0)
})

it('ignores retired search priority when displaying and saving an existing intent', () => {
  const legacy = { category: 'sports', priority: 3 }
  const { container } = render(<ApproachSummary value={legacy} />)
  expect(container).toBeEmptyDOMElement()
  expect(cleanApproach(legacy)).toEqual({ match_questions: [] })
})

it('asks every question and lets the strict choice decide only whether their answer must match', () => {
  const current = open({ category: 'dating', objective: 'A relationship' })
  expect(screen.queryByText(/Playful Sidekick|See all personalities/)).not.toBeInTheDocument()
  expect(screen.getByText(/use every answer/)).toBeInTheDocument()
  expect(screen.queryByText('Priority for this search')).not.toBeInTheDocument()
  const question = screen.getByRole('button', { name: 'What kind of relationship are you looking for?' })
  expect(question.textContent).toBe('What kind of relationship are you looking for?')
  expect(question).toHaveAccessibleDescription('Casual · Open to either · Long-term')
  fireEvent.click(question)
  fireEvent.click(screen.getByRole('button', { name: 'Long-term' }))
  expect(needsReview(current())).toBe(true)
  expect(screen.getByRole('button', { name: 'Done with this question' })).toBeDisabled()
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  expect(needsReview(current())).toBe(true)
  fireEvent.click(screen.getByRole('checkbox', { name: 'Open to either' }))
  expect(needsReview(current())).toBe(false)
  expect(current()).toMatchObject({ category: 'dating',
    match_questions: [{ answer: 'Long-term', acceptable: ['Open to either'], required: true, ask: true }] })
  expect(screen.queryByText(/Keep private|follow-up/i)).toBeNull()
  expect(screen.getByText(/I’ll ask this before I introduce you/)).toBeVisible()
  expect(screen.getByText(/I ask either way.*I won’t introduce you/)).toBeVisible()
  fireEvent.click(screen.getByRole('radio', { name: 'Preferred' }))
  expect(screen.getByText(/I ask either way.*I can still introduce you/)).toBeVisible()
  expect(current().match_questions?.[0]).toMatchObject({ required: false, ask: true })
  fireEvent.click(screen.getByRole('button', { name: 'Done with this question' }))
  fireEvent.click(screen.getByRole('button', { name: 'What kind of relationship are you looking for?' }))
  fireEvent.click(screen.getByRole('button', { name: 'Edit question' }))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'A different question?' } })
  expect(current().match_questions?.[0]?.ask).toBe(true)
  fireEvent.click(screen.getByRole('button', { name: 'Remove question 1' }))
  expect(current().match_questions).toEqual([])
})

it('accepts a custom answer and independent preferences', () => {
  const current = open({ category: 'entrepreneurship' })
  fireEvent.click(screen.getByRole('button', { name: 'Which part of the business would you lead?' }))
  fireEvent.click(screen.getByRole('button', { name: 'Write my answer' }))
  fireEvent.change(screen.getByRole('textbox', { name: /In your own words/ }), { target: { value: 'Design' } })
  fireEvent.click(screen.getByRole('checkbox', { name: 'Sales' }))
  fireEvent.click(screen.getByRole('checkbox', { name: 'Engineering' }))
  fireEvent.click(screen.getByRole('button', { name: 'Done with this question' }))
  expect(screen.getByText('Your answer · Design')).toBeInTheDocument()
  expect(screen.getByText('Preferred · Sales or Engineering')).toBeInTheDocument()
  expect(current().match_questions?.[0]).toMatchObject({ answer: 'Design', acceptable: ['Sales', 'Engineering'], required: false, ask: true })
})

it('keeps a question private that was saved that way, until the member has it asked', () => {
  const current = open({ category: 'sports', match_questions: [{ question: 'Do you smoke?', answer: 'No', acceptable: ['No'], required: true, ask: false }] })
  expect(screen.getByText('Kept private. I don’t ask this one.')).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Do you smoke?' }))
  expect(cleanApproach(current()).match_questions[0]?.ask).toBe(false)
  fireEvent.click(screen.getByRole('button', { name: 'Ask their agent from now on' }))
  expect(cleanApproach(current()).match_questions[0]?.ask).toBe(true)
  expect(screen.queryByRole('button', { name: 'Ask their agent from now on' })).toBeNull()
})

it('explains a missing required answer on a custom question', () => {
  const current = open({ category: 'sports' })
  fireEvent.click(screen.getByRole('button', { name: 'Write a question' }))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'What position do you play?' } })
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  expect(screen.getByText(/or they skip it, I won’t introduce you/)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Done with this question' })).toBeDisabled()
  fireEvent.change(screen.getByRole('textbox', { name: 'Answers you’d accept' }), { target: { value: 'Goalkeeper' } })
  expect(screen.getByRole('button', { name: 'Done with this question' })).toBeDisabled()
  const own = screen.getByRole('textbox', { name: 'Your answer' })
  expect(own).toBeRequired()
  fireEvent.change(own, { target: { value: 'Forward' } })
  fireEvent.click(screen.getByRole('button', { name: 'Done with this question' }))
  expect(screen.getByText('Required · Goalkeeper')).toBeInTheDocument()
  expect(current().match_questions?.[0]).toMatchObject({ answer: 'Forward', acceptable: ['Goalkeeper'], required: true, ask: true })
})

it('keeps suggested questions optional and passes only category and objective to suggestions', async () => {
  const goal = { category: 'entrepreneurship', objective: 'Find a cofounder' }
  const current = open({ ...goal, match_questions: [{ ...newQuestion('One question?'), answer: 'Private value', acceptable: ['Private preference'] }] })
  post.mockResolvedValue({ items: ['Which role would you prefer?'] })
  fireEvent.click(screen.getByRole('button', { name: 'Suggest questions for my goal' }))
  const suggestion = await screen.findByRole('button', { name: 'Which role would you prefer?' })
  expect(post).toHaveBeenCalledExactlyOnceWith('/v1/intentions/questions', { body: goal })
  expect(current().match_questions).toHaveLength(1)
  fireEvent.click(suggestion)
  expect(current().match_questions?.[1]).toEqual(newQuestion('Which role would you prefer?'))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your answer' }), { target: { value: 'Design' } })
  const field = screen.getByRole('textbox', { name: /Answers you’d accept/ })
  fireEvent.change(field, { target: { value: ' Sales ' } })
  expect(field).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Add another answer' }))
  fireEvent.change(screen.getByRole('textbox', { name: /Accepted answer 2/ }), { target: { value: 'Operations' } })
  expect(cleanApproach(current()).match_questions[1]?.acceptable).toEqual(['Sales', 'Operations'])
})

it('rejects incomplete or duplicate questions even with permission to ask', () => {
  const question = { ...newQuestion('What would you build?'), answer: 'A studio', acceptable: ['An app'], ask: true }
  expect(needsReview({ match_questions: [] })).toBe(false)
  expect(needsReview({ match_questions: [newQuestion()] })).toBe(true)
  expect(needsReview({ match_questions: [{ ...question, answer: '', acceptable: [] }] })).toBe(true)
  expect(needsReview({ match_questions: [{ ...question, acceptable: ['  '] }] })).toBe(true)
  expect(needsReview({ match_questions: [{ ...question, acceptable: ['An app', ' an   APP '] }] })).toBe(true)
  expect(needsReview({ match_questions: [question] })).toBe(false)
  expect(needsReview({ match_questions: [question, { ...question, question: '  what would you build? ' }] })).toBe(true)
})

it.each(['', '  ', 'Unknown', ' Not  sure. ', 'I don’t know', 'Prefer not to say', 'I’d rather not say'])(
  'rejects a missing or indeterminate own answer (%s) for both kinds of preference', answer => {
    const question = { ...newQuestion('How do you travel?'), answer, acceptable: ['Spontaneously'] }
    expect(needsReview({ match_questions: [question] })).toBe(true)
    expect(needsReview({ match_questions: [{ ...question, acceptable: [], accept_any: true }] })).toBe(true)
  },
)

it('makes any answer an explicit alternative to specific answers and removes obsolete settings', () => {
  const current = open({ category: 'sports' })
  const any = () => screen.getByRole('checkbox', { name: 'Any answer is fine' })
  const done = () => screen.getByRole('button', { name: 'Done with this question' })
  fireEvent.click(screen.getByRole('button', { name: 'What pace of play do you enjoy?' }))
  expect(any()).not.toBeChecked()
  fireEvent.click(screen.getByRole('button', { name: 'Competitive' }))
  fireEvent.click(screen.getByRole('checkbox', { name: 'Casual' }))
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  fireEvent.click(any())
  expect(any()).toBeChecked()
  expect(screen.queryByRole('radio', { name: 'Required' })).toBeNull()
  expect(screen.getByText('I still ask. Their answer won’t rule anyone out.')).toBeVisible()
  expect(screen.getByRole('checkbox', { name: 'Casual' })).not.toBeChecked()
  expect(cleanApproach(current()).match_questions[0]).toMatchObject({
    answer: 'Competitive', acceptable: [], accept_any: true, required: false, ask: true,
  })
  expect(done()).toBeEnabled()
  fireEvent.click(any())
  expect(done()).toBeDisabled()
  fireEvent.click(any())
  fireEvent.click(screen.getByRole('checkbox', { name: 'Both' }))
  expect(any()).not.toBeChecked()
  expect(current().match_questions?.[0]?.acceptable).toEqual(['Both'])
  expect(screen.getByRole('radio', { name: 'Preferred' })).toBeChecked()
  expect(done()).toBeEnabled()
})

it('does not confuse one private response with a choice to accept everyone', () => {
  const question = {
    ...newQuestion('What pace of play do you enjoy?'), answer: 'Casual', ask: false, answer_only: true,
  }
  const current = open({ category: 'sports', match_questions: [question] })
  expect(needsReview(current())).toBe(false)
  expect(cleanApproach(current()).match_questions[0]).toEqual(question)
  expect(needsReview({ match_questions: [{ ...question, answer: 'Prefer not to say' }] })).toBe(false)
  expect(screen.getByText('Private answer from Agent updates')).toBeVisible()
  expect(screen.getByText('Your answer · Casual')).toBeVisible()
  expect(screen.queryByText(/Any answer/)).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Set match preferences' }))
  expect(current().match_questions?.[0]?.answer_only).toBeFalsy()
  expect(needsReview(current())).toBe(true)
  fireEvent.click(screen.getByRole('checkbox', { name: 'Casual' }))
  expect(needsReview(current())).toBe(false)
})

it('lets a custom question move between explicit flexibility and typed preferences', () => {
  const current = open({ category: 'friendship' })
  fireEvent.click(screen.getByRole('button', { name: 'Write a question' }))
  fireEvent.change(screen.getByLabelText('Your question'), { target: { value: 'Where would you meet?' } })
  fireEvent.change(screen.getByLabelText('Your answer'), { target: { value: 'A park' } })
  const any = screen.getByRole('checkbox', { name: 'Any answer is fine' })
  const field = screen.getByRole('textbox', { name: 'Answers you’d accept' })
  expect(field).toBeRequired()
  fireEvent.click(any)
  expect(field).not.toBeRequired()
  expect(needsReview(current())).toBe(false)
  fireEvent.change(field, { target: { value: 'A café' } })
  expect(any).not.toBeChecked()
  expect(cleanApproach(current()).match_questions[0]?.acceptable).toEqual(['A café'])
  fireEvent.click(any)
  expect(field).toHaveValue('')
  expect(cleanApproach(current()).match_questions[0]).toMatchObject({ answer: 'A park', acceptable: [], accept_any: true })
})

it('summarizes explicit flexibility without a required, preferred or follow-up label', () => {
  const question = { ...newQuestion('Where would you meet?'), answer: 'Café', accept_any: true }
  expect(needsReview({ match_questions: [question] })).toBe(false)
  expect(needsReview({ match_questions: [{ ...question, required: true }] })).toBe(true)
  expect(needsReview({ match_questions: [{ ...question, acceptable: ['Park'] }] })).toBe(true)
  render(<ApproachSummary value={{ match_questions: [question] }} />)
  expect(screen.getByText('Your answer · Café')).toBeVisible()
  expect(screen.getByText('Any answer is fine')).toBeVisible()
  expect(screen.queryByText(/Preferred|Required|follow-up/i)).toBeNull()
})
