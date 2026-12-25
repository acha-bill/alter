import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'
import type { MatchQuestion } from '@/features/intentions/approach'
import type { Me } from '@/lib/me'
import { GoalSetup, WhoToMeet } from './criteria'
import { FlowContext } from './flow'
import { ShellContext } from './frame'
import { parseGoal, saveGoal } from './goal'
import type { Draft } from './intention'

const readyAgent = vi.hoisted(() => vi.fn())
vi.mock('./flow', async importOriginal => ({
  ...await importOriginal<typeof import('./flow')>(),
  useReadyAgent: () => readyAgent,
}))
vi.mock('./goal', () => ({ saveGoal: vi.fn(async goal => goal), parseGoal: vi.fn() }))
vi.mock('./agent-stage', () => ({
  GuideStage: ({ says }: { says: string }) => <p>{says}</p>,
  AgentStage: ({ says }: { says: string }) => <p>My agent · {says}</p>,
}))

const askNotice = /I’ll ask this before I introduce you to anyone, unless I already know their answer. Your answers stay private/
const button = (name: string) => screen.getByRole('button', { name })
const words = () => screen.getByRole('textbox', { name: 'Tell me in your own words' })
const tennis: Draft = { part: 'review', text: 'A tennis partner', draft: { category: 'sports', objective: 'Find a tennis partner' }, understood: true }

beforeEach(() => {
  vi.mocked(saveGoal).mockClear()
  vi.mocked(parseGoal).mockReset()
  readyAgent.mockReset().mockResolvedValue({ onboarding_step: 'privacy' })
})

/** The first goal: the only thing setting up needs to ask. */
function setup(initial?: Draft) {
  const go = vi.fn()
  function Screen() {
    const [goal, update] = useState(initial)
    return <FlowContext value={{ me: { id: 'member', plan: 'free', first_name: 'Sam' } as Me, goal, go, writeGoal: value => update(value ?? undefined) }}><WhoToMeet /></FlowContext>
  }
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ShellContext value={{ screen: 'criteria', back: vi.fn() }}><Screen /></ShellContext>
    </QueryClientProvider>,
  )
  return { go }
}

/** A saved draft, reopened at what matters in a match. */
function questions(category: string, saved?: MatchQuestion[]) {
  const done = vi.fn()
  const patch = vi.fn()
  function Screen() {
    const [goal, update] = useState<Draft>({ part: 'review', text: 'My goal', draft: { category, objective: 'My goal', ...(saved && { match_questions: saved }) } })
    return <GoalSetup mode="questions" revisionKey="member.edit" state={goal} onSaved={done} update={value => {
      patch(value.draft)
      update(value)
    }} />
  }
  render(<QueryClientProvider client={new QueryClient()}><main><Screen /></main></QueryClientProvider>)
  return { done, patch }
}

it('asks one thing and lets a member decide later', async () => {
  const { go } = setup()
  expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Who would you like to meet?')
  expect(screen.getByText(/Nice to meet you, Sam/)).toBeVisible()
  expect(screen.getByText(/Nobody is contacted until you approve the plan/)).toBeVisible()
  expect(button('Next: compatibility')).toBeDisabled()
  fireEvent.click(button('Decide later'))
  await waitFor(() => expect(go).toHaveBeenCalledWith('intention'))
  expect(readyAgent).toHaveBeenCalledWith(false)
  expect(saveGoal).not.toHaveBeenCalled()
})

it('goes from one sentence to what makes a good match', async () => {
  vi.mocked(parseGoal).mockResolvedValueOnce(tennis)
  vi.mocked(saveGoal).mockResolvedValueOnce({ ...tennis, id: 'draft-id' })
  const { go } = setup()
  fireEvent.change(words(), { target: { value: 'A tennis partner' } })
  fireEvent.click(button('Next: compatibility'))
  await waitFor(() => expect(go).toHaveBeenCalledWith('match'))
  expect(saveGoal).toHaveBeenCalledWith(tennis)
  expect(readyAgent).toHaveBeenCalledTimes(1)
  expect(readyAgent).toHaveBeenCalledWith(true)
  expect(screen.queryByText('What matters in a match?')).toBeNull()
})

it('does not read the same words twice when only getting the agent ready failed', async () => {
  vi.mocked(parseGoal).mockResolvedValueOnce(tennis)
  vi.mocked(saveGoal).mockResolvedValue({ ...tennis, id: 'draft-id' })
  readyAgent.mockRejectedValueOnce(new Error())
  const { go } = setup()
  fireEvent.change(words(), { target: { value: 'A tennis partner' } })
  fireEvent.click(button('Next: compatibility'))
  expect(await screen.findByText(/Something went wrong/)).toBeVisible()
  expect(words()).toHaveValue('A tennis partner')
  fireEvent.click(button('Next: compatibility'))
  await waitFor(() => expect(go).toHaveBeenCalledWith('match'))
  expect(parseGoal).toHaveBeenCalledTimes(1)
  // The draft that was already saved is changed, never saved as a second one.
  expect(saveGoal).toHaveBeenLastCalledWith(expect.objectContaining({ id: 'draft-id' }))
})

it('uses the member’s own agent for a new goal and keeps onboarding out of it', async () => {
  const review = vi.fn()
  vi.mocked(saveGoal).mockResolvedValueOnce({ ...tennis, id: 'draft-id' })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <main><GoalSetup mode="new" revisionKey="member.new-intent.edit" free state={tennis} update={vi.fn()} onBack={vi.fn()} onSaved={review} /></main>
    </QueryClientProvider>,
  )
  expect(screen.getAllByRole('main')).toHaveLength(1)
  expect(screen.getByText(/My agent · Tell me who to look for/)).toBeVisible()
  expect(screen.getByText('Free accounts can run one goal at a time.')).toBeVisible()
  expect(screen.queryByText(/Decide later|Step 2 of 4/)).toBeNull()
  fireEvent.click(button('Show me the plan'))
  await waitFor(() => expect(review).toHaveBeenCalledWith({ ...tennis, id: 'draft-id' }))
  expect(readyAgent).not.toHaveBeenCalled()
})

it('asks only when it cannot work out the goal, and saves nothing until then', async () => {
  vi.mocked(parseGoal).mockResolvedValueOnce({
    part: 'review', text: 'Someone to build with', draft: {}, understood: false,
    question: { field: 'category', text: 'What would you like to build?', choices: [{ label: 'A business', value: 'entrepreneurship' }] },
  })
  setup()
  fireEvent.change(words(), { target: { value: 'Someone to build with' } })
  fireEvent.click(button('Next: compatibility'))
  expect(await screen.findByRole('heading', { level: 1, name: 'One quick question' })).toBeVisible()
  expect(button('A business')).toBeVisible()
  expect(saveGoal).not.toHaveBeenCalled()
  expect(readyAgent).not.toHaveBeenCalled()
})

it('explains compatibility in the main panel before the questions and restores it after editing', () => {
  questions('dating')
  const panel = within(screen.getByRole('main'))
  const heading = panel.getByRole('heading', { level: 1, name: 'What matters in a match?' })
  const intro = panel.getByText(/goes both ways/)
  const question = 'What kind of relationship are you looking for?'
  expect(intro).toBeVisible()
  expect(intro).toHaveTextContent('Compatibility goes both ways. Your agent checks whether their answers fit what you want and yours fit what they want.')
  expect(heading).toAppearBefore(intro)
  expect(intro).toAppearBefore(button(question))
  expect(screen.getByText(/Tell me your answer and what you’d accept. I’ll check both privately/)).toBeVisible()
  fireEvent.click(button(question))
  expect(panel.queryByText(/goes both ways/)).toBeNull()
  fireEvent.click(button('Long-term'))
  expect(button('Done with this question')).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: 'Long-term' }))
  fireEvent.click(button('Done with this question'))
  expect(panel.getByText(/goes both ways/)).toAppearBefore(button(question))
})

it('can continue with a goal alone without assigning answers or a tone', async () => {
  const { done: saved } = questions('dating')
  expect(screen.queryByRole('heading', { name: 'What matters to you?' })).toBeNull()
  expect(button('What kind of relationship are you looking for?')).toBeVisible()
  expect(screen.queryByText('Choose a personality')).toBeNull()
  fireEvent.click(button('Save and see the plan'))
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1))
  expect(vi.mocked(saveGoal).mock.calls[0]?.[0].draft).toEqual({ category: 'dating', objective: 'My goal' })
})

it('has the agent ask a suggested question, also when its words are changed', () => {
  const { patch } = questions('entrepreneurship')
  const done = () => button('Done with this question')
  expect(screen.queryByText(/kind of relationship/)).toBeNull()
  const question = 'Which part of the business would you lead?'
  fireEvent.click(button(question))
  expect(screen.queryByRole('button', { name: 'Save and see the plan' })).toBeNull()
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
  expect(screen.queryByRole('button', { name: 'Save and see the plan' })).toBeNull()
  expect(patch).toHaveBeenLastCalledWith(expect.objectContaining({
    match_questions: [expect.objectContaining({ question, answer: 'Engineering', acceptable: ['Sales'], required: true, ask: true })],
  }))
  fireEvent.click(button('Edit question'))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'What role do you prefer?' } })
  expect(patch).toHaveBeenLastCalledWith(expect.objectContaining({
    match_questions: [expect.objectContaining({ question: 'What role do you prefer?', ask: true })],
  }))
  expect(screen.getByText(askNotice)).toBeVisible()
  fireEvent.click(done())
  expect(screen.queryByText(/follow-up/i)).toBeNull()
})

it.each([false, true])('keeps an existing question’s saved permission (%s) when editing its criteria', async ask => {
  const question = 'What kind of relationship are you looking for?'
  const { done: saved } = questions('dating', [{ question, answer: 'Long-term', acceptable: ['Long-term'], required: false, ask }])
  expect(screen.queryByText(/follow-up/i)).toBeNull()
  fireEvent.click(button(question))
  expect(!!screen.queryByText(askNotice)).toBe(ask)
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  fireEvent.click(button('Done with this question'))
  fireEvent.click(button('Save and see the plan'))
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1))
  expect(vi.mocked(saveGoal).mock.calls[0]?.[0].draft?.match_questions).toEqual([
    { question, answer: 'Long-term', acceptable: ['Long-term'], required: true, ask },
  ])
})

it('restores the next action when a question is closed, removed or completed', () => {
  questions('dating')
  const question = 'What kind of relationship are you looking for?'
  fireEvent.click(button(question))
  fireEvent.click(button(question))
  expect(button('Save and see the plan')).toBeDisabled()
  fireEvent.click(button(question))
  fireEvent.click(button('Remove question 1'))
  expect(button('Save and see the plan')).toBeEnabled()
  fireEvent.click(button(question))
  fireEvent.click(button('Long-term'))
  fireEvent.click(button(question))
  expect(button('Save and see the plan')).toBeDisabled()
  expect(screen.queryByText('Any answer is fine')).toBeNull()
  fireEvent.click(button(question))
  fireEvent.click(screen.getByRole('checkbox', { name: 'Long-term' }))
  fireEvent.click(button('Done with this question'))
  expect(button('Save and see the plan')).toBeEnabled()
})

it('requires a personal answer even when the member explicitly welcomes any answer', async () => {
  const { done: saved } = questions('sports')
  fireEvent.click(button('What pace of play do you enjoy?'))
  fireEvent.click(screen.getByRole('checkbox', { name: 'Any answer is fine' }))
  expect(button('Done with this question')).toBeDisabled()
  expect(screen.queryByRole('radio', { name: 'Required' })).toBeNull()
  expect(screen.getByText(askNotice)).toBeVisible()
  fireEvent.click(button('Casual'))
  fireEvent.click(button('Done with this question'))
  expect(screen.getByText('Any answer is fine')).toBeVisible()
  fireEvent.click(button('Save and see the plan'))
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1))
  expect(vi.mocked(saveGoal).mock.calls[0]?.[0].draft?.match_questions?.[0]).toMatchObject({
    answer: 'Casual', acceptable: [], accept_any: true, required: false,
  })
})

it('keeps an old answer without a preference incomplete until the member chooses one', () => {
  const question = 'How often would you like to meet?'
  questions('friendship', [{ question, answer: 'Weekly', acceptable: [], required: false, ask: false }])
  expect(button('Save and see the plan')).toBeDisabled()
  expect(screen.queryByText(/^(?:Preferred · )?Any answer(?: is fine)?$/i)).toBeNull()
  fireEvent.click(button(question))
  expect(screen.getByRole('checkbox', { name: 'Any answer is fine' })).not.toBeChecked()
  expect(button('Done with this question')).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: 'Monthly' }))
  fireEvent.click(button('Done with this question'))
  expect(button('Save and see the plan')).toBeEnabled()
})

it('protects pending saves against extra clicks and edits', async () => {
  vi.mocked(saveGoal).mockImplementationOnce(() => new Promise(() => {}))
  const { done: saved } = questions('sports')
  fireEvent.click(button('Save and see the plan'))
  await waitFor(() => expect(button('Write a question')).toBeDisabled())
  expect(button('Saving')).toHaveAttribute('aria-disabled', 'true')
  fireEvent.click(button('Saving'))
  expect(saveGoal).toHaveBeenCalledTimes(1)
  expect(saved).not.toHaveBeenCalled()
})

it('keeps the editor available to retry a failed save', async () => {
  vi.mocked(saveGoal).mockRejectedValueOnce(new Error())
  questions('sports')
  fireEvent.click(button('Save and see the plan'))
  expect(await screen.findByText(/Something went wrong/)).toBeVisible()
  expect(button('Write a question')).toBeEnabled()
  expect(button('Save and see the plan')).toBeEnabled()
})
