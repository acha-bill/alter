import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { MatchQuestion } from '@/features/intentions/approach'
import type { Me } from '@/lib/me'
import { GoalSetup, IntentCriteria } from './criteria'
import { finishStep, FlowContext } from './flow'
import { ShellContext } from './frame'
import { parseGoal, saveGoal } from './goal'
import type { Draft } from './intention'

vi.mock('./flow', async importOriginal => ({
  ...await importOriginal<typeof import('./flow')>(),
  finishStep: vi.fn().mockResolvedValue({ onboarding_step: 'agent' }),
}))
vi.mock('./goal', () => ({ saveGoal: vi.fn(async goal => goal), parseGoal: vi.fn() }))
vi.mock('./agent-stage', () => ({
  GuideStage: ({ says }: { says: string }) => <p>{says}</p>,
  AgentStage: ({ says }: { says: string }) => <p>My agent · {says}</p>,
}))

const askNotice = 'I may ask their agent this question if needed. Your answers stay private.'
const button = (name: string) => screen.getByRole('button', { name })
function setup(category?: string, saved?: MatchQuestion[]) {
  const next = vi.fn()
  const patch = vi.fn()
  vi.mocked(saveGoal).mockClear()
  function Screen() {
    const [goal, update] = useState<Draft | undefined>(category ? {
      part: 'review', text: 'My goal', draft: { category, objective: 'My goal', ...(saved && { match_questions: saved }) },
    } : undefined)
    return <FlowContext value={{ me: { id: 'member', plan: 'free' } as Me, goal, go: next, writeGoal: value => {
      patch(value?.draft)
      update(value ?? undefined)
    } }}><IntentCriteria /></FlowContext>
  }
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ShellContext value={{ screen: 'criteria', back: vi.fn() }}><Screen /></ShellContext>
    </QueryClientProvider>,
  )
  return { next, patch }
}

it('explains separate matching profiles and lets a member decide later', async () => {
  const { next } = setup()
  expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('What’s your goal?')
  expect(screen.getByText(/You can create several, each with its own matching criteria/)).toBeVisible()
  expect(screen.getByText('Free accounts can run one intent at a time.')).toBeVisible()
  expect(button('Show matching questions')).toBeDisabled()
  fireEvent.click(button('Decide later'))
  await waitFor(() => expect(next).toHaveBeenCalledWith('look'))
  expect(saveGoal).not.toHaveBeenCalled()
})

it('uses the member’s own agent and saves a new draft without changing onboarding', async () => {
  vi.mocked(finishStep).mockClear()
  const review = vi.fn()
  const goal: Draft = { part: 'review', text: 'Find a tennis partner', draft: { category: 'sports', objective: 'Find a tennis partner' } }
  vi.mocked(saveGoal).mockResolvedValueOnce({ ...goal, id: 'draft-id' })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <main><GoalSetup mode="new" revisionKey="member.new-intent.edit" free state={goal}
        update={vi.fn()} onBack={vi.fn()} onSaved={review} /></main>
    </QueryClientProvider>,
  )
  expect(screen.getAllByRole('main')).toHaveLength(1)
  expect(screen.getByText(/My agent · Tell me your answer/)).toBeVisible()
  expect(screen.getByText(/goes both ways/)).toBeVisible()
  expect(button('What pace of play do you enjoy?')).toBeVisible()
  expect(screen.queryByText(/Meet my agent|Decide later|Step 2 of 4/)).toBeNull()
  fireEvent.click(button('Save and review'))
  await waitFor(() => expect(review).toHaveBeenCalledWith({ ...goal, id: 'draft-id' }))
  expect(finishStep).not.toHaveBeenCalled()
})

it('asks for clarification before showing any matching criteria', async () => {
  vi.mocked(parseGoal).mockResolvedValueOnce({
    part: 'review', text: 'Someone to build with', draft: {}, understood: false,
    question: { field: 'category', text: 'What would you like to build?', choices: [{ label: 'A business', value: 'entrepreneurship' }] },
  })
  setup()
  fireEvent.change(screen.getByRole('textbox', { name: 'Tell me in your own words' }), { target: { value: 'Someone to build with' } })
  fireEvent.click(button('Show matching questions'))
  expect(await screen.findByRole('heading', { level: 1, name: 'Let’s clarify your goal' })).toBeVisible()
  expect(button('A business')).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Meet my agent' })).toBeNull()
  expect(saveGoal).not.toHaveBeenCalled()
})

it('explains compatibility in the main panel before the questions and restores it after editing', () => {
  setup('dating')
  const panel = within(screen.getByRole('main'))
  const heading = panel.getByRole('heading', { level: 1, name: 'What matters in a match?' })
  const intro = panel.getByText(/goes both ways/)
  const question = 'What kind of relationship are you looking for?'
  expect(intro).toBeVisible()
  expect(intro).toHaveTextContent('Compatibility goes both ways. Your agent checks whether their answers fit what you want and yours fit what they want.')
  expect(heading).toAppearBefore(intro)
  expect(intro).toAppearBefore(button(question))
  expect(screen.getByText('Tell me your answer and what you’d accept. I’ll check both privately.')).toBeVisible()
  fireEvent.click(button(question))
  expect(panel.queryByText(/goes both ways/)).toBeNull()
  fireEvent.click(button('Long-term'))
  expect(button('Done with this question')).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: 'Long-term' }))
  fireEvent.click(button('Done with this question'))
  expect(panel.getByText(/goes both ways/)).toAppearBefore(button(question))
})

it('can continue with a goal alone without assigning answers or a tone', async () => {
  const { next } = setup('dating')
  expect(screen.queryByRole('heading', { name: 'What matters to you?' })).toBeNull()
  expect(button('What kind of relationship are you looking for?')).toBeVisible()
  expect(screen.queryByText('Choose a personality')).toBeNull()
  fireEvent.click(button('Meet my agent'))
  await waitFor(() => expect(next).toHaveBeenCalledWith('look'))
  expect(vi.mocked(saveGoal).mock.calls[0]?.[0].draft).toEqual({ category: 'dating', objective: 'My goal' })
})

it('allows the agent to clarify a suggested question but keeps edited wording private', () => {
  const { patch } = setup('entrepreneurship')
  const done = () => button('Done with this question')
  expect(screen.queryByText(/kind of relationship/)).toBeNull()
  const question = 'Which part of the business would you lead?'
  fireEvent.click(button(question))
  expect(screen.queryByRole('button', { name: 'Meet my agent' })).toBeNull()
  expect(done()).toBeDisabled()
  expect(screen.queryByText(/If their answer is missing|follow-up|Keep private|Match settings/i)).toBeNull()
  expect(screen.getByRole('checkbox', { name: 'Any answer is fine' })).not.toBeChecked()
  expect(screen.getByText(askNotice)).toBeVisible()
  expect(screen.getByRole('radio', { name: 'Preferred' })).toBeChecked()
  fireEvent.click(button('Engineering'))
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  expect(done()).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: 'Sales' }))
  expect(done()).toBeEnabled()
  expect(screen.queryByRole('button', { name: 'Meet my agent' })).toBeNull()
  expect(patch).toHaveBeenLastCalledWith(expect.objectContaining({
    match_questions: [expect.objectContaining({ question, answer: 'Engineering', acceptable: ['Sales'], required: true, ask: true })],
  }))
  fireEvent.click(button('Edit question'))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'What role do you prefer?' } })
  expect(patch).toHaveBeenLastCalledWith(expect.objectContaining({
    match_questions: [expect.objectContaining({ question: 'What role do you prefer?', ask: false })],
  }))
  expect(screen.queryByText(askNotice)).toBeNull()
  fireEvent.click(done())
  expect(screen.queryByText(/follow-up/i)).toBeNull()
})

it.each([false, true])('keeps an existing question’s saved permission (%s) when editing its criteria', async ask => {
  const question = 'What kind of relationship are you looking for?'
  const { next } = setup('dating', [{ question, answer: 'Long-term', acceptable: ['Long-term'], required: false, ask }])
  expect(screen.queryByText(/follow-up/i)).toBeNull()
  fireEvent.click(button(question))
  expect(!!screen.queryByText(askNotice)).toBe(ask)
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  fireEvent.click(button('Done with this question'))
  fireEvent.click(button('Meet my agent'))
  await waitFor(() => expect(next).toHaveBeenCalledWith('look'))
  expect(vi.mocked(saveGoal).mock.calls[0]?.[0].draft?.match_questions).toEqual([
    { question, answer: 'Long-term', acceptable: ['Long-term'], required: true, ask },
  ])
})

it('restores the next action when a question is closed, removed or completed', () => {
  setup('dating')
  const question = 'What kind of relationship are you looking for?'
  fireEvent.click(button(question))
  fireEvent.click(button(question))
  expect(button('Meet my agent')).toBeDisabled()
  fireEvent.click(button(question))
  fireEvent.click(button('Remove question 1'))
  expect(button('Meet my agent')).toBeEnabled()
  fireEvent.click(button(question))
  fireEvent.click(button('Long-term'))
  fireEvent.click(button(question))
  expect(button('Meet my agent')).toBeDisabled()
  expect(screen.queryByText('Any answer is fine')).toBeNull()
  fireEvent.click(button(question))
  fireEvent.click(screen.getByRole('checkbox', { name: 'Long-term' }))
  fireEvent.click(button('Done with this question'))
  expect(button('Meet my agent')).toBeEnabled()
})

it('requires a personal answer even when the member explicitly welcomes any answer', async () => {
  const { next } = setup('sports')
  fireEvent.click(button('What pace of play do you enjoy?'))
  fireEvent.click(screen.getByRole('checkbox', { name: 'Any answer is fine' }))
  expect(button('Done with this question')).toBeDisabled()
  expect(screen.queryByRole('radio', { name: 'Required' })).toBeNull()
  expect(screen.queryByText(askNotice)).toBeNull()
  fireEvent.click(button('Casual'))
  fireEvent.click(button('Done with this question'))
  expect(screen.getByText('Any answer is fine')).toBeVisible()
  fireEvent.click(button('Meet my agent'))
  await waitFor(() => expect(next).toHaveBeenCalledWith('look'))
  expect(vi.mocked(saveGoal).mock.calls[0]?.[0].draft?.match_questions?.[0]).toMatchObject({
    answer: 'Casual', acceptable: [], accept_any: true, required: false,
  })
})

it('keeps an old answer without a preference incomplete until the member chooses one', () => {
  const question = 'How often would you like to meet?'
  setup('friendship', [{ question, answer: 'Weekly', acceptable: [], required: false, ask: false }])
  expect(button('Meet my agent')).toBeDisabled()
  expect(screen.queryByText(/^(?:Preferred · )?Any answer(?: is fine)?$/i)).toBeNull()
  fireEvent.click(button(question))
  expect(screen.getByRole('checkbox', { name: 'Any answer is fine' })).not.toBeChecked()
  expect(button('Done with this question')).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: 'Monthly' }))
  fireEvent.click(button('Done with this question'))
  expect(button('Meet my agent')).toBeEnabled()
})

it('protects pending saves against extra clicks and edits', async () => {
  vi.mocked(saveGoal).mockImplementationOnce(() => new Promise(() => {}))
  const { next } = setup('sports')
  fireEvent.click(button('Meet my agent'))
  await waitFor(() => expect(button('Write a question')).toBeDisabled())
  expect(button('Saving')).toHaveAttribute('aria-disabled', 'true')
  fireEvent.click(button('Saving'))
  expect(saveGoal).toHaveBeenCalledTimes(1)
  expect(next).not.toHaveBeenCalled()
})

it('keeps the editor available to retry a failed save', async () => {
  vi.mocked(saveGoal).mockRejectedValueOnce(new Error())
  setup('sports')
  fireEvent.click(button('Meet my agent'))
  expect(await screen.findByText(/Something went wrong/)).toBeVisible()
  expect(button('Write a question')).toBeEnabled()
  expect(button('Meet my agent')).toBeEnabled()
})
