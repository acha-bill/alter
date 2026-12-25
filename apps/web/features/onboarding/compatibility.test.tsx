import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'
import type { Catalog } from '@/features/agent/data'
import type { Me } from '@/lib/me'
import { Compatibility } from './compatibility'
import { finishStep, FlowContext } from './flow'
import { ShellContext } from './frame'
import { parseGoal, saveGoal } from './goal'
import type { Draft } from './intention'

vi.mock('./flow', async importOriginal => ({ ...await importOriginal<typeof import('./flow')>(), finishStep: vi.fn() }))
vi.mock('./goal', async importOriginal => ({ ...await importOriginal<typeof import('./goal')>(), saveGoal: vi.fn(async goal => goal), parseGoal: vi.fn() }))
vi.mock('./agent-stage', () => ({ GuideStage: () => null, AgentStage: ({ says }: { says: string }) => <p>{says}</p> }))

const pace = /^What pace of play do you enjoy\?/
const button = (name: string | RegExp) => screen.getByRole('button', { name })
const title = () => screen.getByRole('heading', { level: 1 })
const pick = (name: string) => fireEvent.click(screen.getByRole('radio', { name }))
const accept = (name: string) => fireEvent.click(screen.getByRole('checkbox', { name }))
const type = (label: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } })
const home = () => waitFor(() => expect(title()).toHaveTextContent('What makes a good match?'))
const save = () => fireEvent.click(button('Save this question'))
const catalog = { categories: [{ id: 'sports', label: 'Sports' }, { id: 'creative_collaboration', label: 'Creative collaboration' }, { id: 'dating', label: 'Relationships' }] } as Catalog
const tennis: Draft = { part: 'review', id: 'draft-id', text: 'A tennis partner', draft: { category: 'sports', objective: 'Find a tennis partner', level: 'any' }, understood: true }
const level: Draft['question'] = { field: 'level', text: 'What level should the other person be?', choices: [{ label: 'Beginner', value: 'Beginner' }, { label: 'Advanced', value: 'Advanced' }] }

beforeEach(() => {
  vi.mocked(saveGoal).mockReset().mockImplementation(async goal => goal)
  vi.mocked(parseGoal).mockReset()
  vi.mocked(finishStep).mockReset().mockResolvedValue({ onboarding_step: 'intention' } as Me)
})

function setup(initial: Draft = tennis) {
  const go = vi.fn()
  const goal = vi.fn()
  function Screen() {
    const [state, update] = useState<Draft | undefined>(initial)
    goal(state)
    return <FlowContext value={{ me: { id: 'member' } as Me, goal: state, go, writeGoal: value => update(value ?? undefined) }}><Compatibility catalog={catalog} /></FlowContext>
  }
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ShellContext value={{ screen: 'match', back: vi.fn() }}><Screen /></ShellContext>
    </QueryClientProvider>,
  )
  return { go, latest: () => goal.mock.lastCall![0] as Draft, checks: () => (goal.mock.lastCall![0] as Draft).draft?.match_questions }
}

it('explains compatibility and shows the goal before any question is asked', async () => {
  const { go } = setup()
  expect(screen.getByText('Compatibility · Step 3 of 4')).toBeVisible()
  expect(title()).toHaveTextContent('What makes a good match?')
  expect(screen.getByText(/goes both ways/)).toBeVisible()
  expect(screen.getByText('Find a tennis partner')).toBeVisible()
  expect(screen.getByText('Sports')).toBeVisible()
  expect(screen.queryByRole('radio')).toBeNull()
  // The member can see what each suggestion asks, and that they can write their own.
  expect(button(pace)).toHaveTextContent('Casual · Competitive · Both')
  expect(button(/^Write your own question/)).toBeVisible()
  fireEvent.click(button('Skip and see my plan'))
  await waitFor(() => expect(go).toHaveBeenCalledWith('intention'))
  expect(finishStep).toHaveBeenCalledWith('privacy')
  expect(saveGoal).not.toHaveBeenCalled()
})

it('takes both sides of a suggested question and returns to the list', async () => {
  const { go, checks } = setup()
  fireEvent.click(button(pace))
  // Nothing is chosen for the member, and their side comes first.
  expect(screen.queryByText(/What would you like them to say/)).toBeNull()
  expect(button('Save this question')).toBeDisabled()
  expect(screen.getByText(/I’ll ask this before I introduce you to anyone/)).toBeVisible()
  pick('Casual')
  expect(button('Save this question')).toBeDisabled()
  accept('Casual')
  accept('Both')
  // The tick decides what a wrong answer means, never whether the question is asked.
  expect(screen.getByText(/I ask either way.*I can still introduce you/)).toBeVisible()
  accept('Their answer must match')
  expect(screen.getByText(/I ask either way.*I won’t introduce you/)).toBeVisible()
  save()
  await home()
  expect(checks()).toEqual([expect.objectContaining({ question: 'What pace of play do you enjoy?', answer: 'Casual', acceptable: ['Casual', 'Both'], required: true, ask: true })])
  expect(button(pace)).toHaveTextContent('You: Casual · Them: Casual or Both · Must match')
  fireEvent.click(button('See my plan'))
  await waitFor(() => expect(go).toHaveBeenCalledWith('intention'))
})

it('lets the member write a question, and writing it is what has it asked', async () => {
  const { checks } = setup()
  fireEvent.click(button(/^Write your own question/))
  expect(title()).toHaveTextContent('Write your own question')
  // The button always says what it is waiting for.
  expect(screen.getByText('Write your question first.')).toBeVisible()
  expect(screen.queryByRole('radio')).toBeNull()
  type('Your question', 'how monogamous are you?')
  expect(screen.getByText('Next: your answer.')).toBeVisible()
  // A question like this has answers to tap, on both sides.
  expect(screen.queryByRole('textbox', { name: 'Your answer' })).toBeNull()
  pick('Very')
  expect(screen.getByText('Next: what you’d like them to say.')).toBeVisible()
  expect(screen.queryByText(/Another answer|The same as me|A different answer/)).toBeNull()
  expect(within(screen.getByRole('group', { name: /What would you like them to say/ })).getAllByRole('checkbox').map(box => box.closest('label')?.textContent)).toEqual(['Very', 'Somewhat', 'Not at all', 'I don’t mind'])
  accept('Very')
  accept('Somewhat')
  expect(screen.queryByText(/May I ask/)).toBeNull()
  expect(screen.getByText(/I’ll ask this before I introduce you to anyone/)).toBeVisible()
  save()
  await home()
  expect(checks()).toEqual([{ question: 'how monogamous are you?', answer: 'Very', acceptable: ['Very', 'Somewhat'], required: false, ask: true, accept_any: undefined, answer_only: undefined }])
  // An answer that is no longer offered does not count.
  fireEvent.click(button(/^how monogamous are you\?/))
  type('Your question', 'Have you been married before?')
  expect(button('Save this question')).toBeDisabled()
  pick('No')
  accept('Yes')
  save()
  await home()
  expect(checks()).toEqual([expect.objectContaining({ question: 'Have you been married before?', answer: 'No', acceptable: ['Yes'], ask: true })])
})

it('says that an open question only counts the same words, and keeps what was written', async () => {
  const { checks } = setup({ ...tennis, draft: { ...tennis.draft, match_questions: [{ question: 'Where do you play?', answer: 'Park', acceptable: ['Park'], required: false, ask: false }] } })
  fireEvent.click(button(/^Write your own question/))
  type('Your question', 'where do you play?')
  expect(screen.getByText(/You already have this question/)).toBeVisible()
  type('Your question', 'What do you play on?')
  expect(screen.queryByRole('radio')).toBeNull()
  type('Your answer', 'Not sure')
  expect(screen.getByText(/I can’t compare that answer/)).toBeVisible()
  type('Your answer', 'Clay')
  expect(screen.getByText(/I only count the same words/)).toBeVisible()
  accept('The same as me')
  // A field for other words appears only when it is asked for.
  expect(screen.queryByLabelText('The answer you’d like from them')).toBeNull()
  accept('A different answer')
  expect(screen.getByText('Next: write the answer you’d like from them.')).toBeVisible()
  type('The answer you’d like from them', 'Grass or hard court')
  save()
  await home()
  expect(checks()?.[1]).toMatchObject({ question: 'What do you play on?', answer: 'Clay', acceptable: ['Clay', 'Grass', 'hard court'], ask: true })
  fireEvent.click(button(/^What do you play on\?/))
  expect(screen.getByRole('checkbox', { name: 'The same as me' })).toBeChecked()
  expect(screen.getByLabelText('The answer you’d like from them')).toHaveValue('Grass or hard court')
})

it('offers answers saved in words again as taps', () => {
  setup({ ...tennis, draft: { ...tennis.draft, match_questions: [{ question: 'how monogamous are you?', answer: 'very', acceptable: ['very'], required: false, ask: false }] } })
  fireEvent.click(button(/^how monogamous/))
  expect(screen.getByRole('radio', { name: 'Very' })).toBeChecked()
  expect(screen.getByRole('checkbox', { name: 'Very' })).toBeChecked()
})

it('treats any answer as a choice that replaces the others, is never strict and is still asked', async () => {
  const { checks } = setup()
  fireEvent.click(button(pace))
  pick('Casual')
  accept('Competitive')
  accept('Their answer must match')
  accept('I don’t mind')
  expect(screen.getByRole('checkbox', { name: 'Competitive' })).not.toBeChecked()
  expect(screen.queryByRole('checkbox', { name: 'Their answer must match' })).toBeNull()
  expect(screen.getByText('I still ask. Their answer won’t rule anyone out.')).toBeVisible()
  save()
  await home()
  expect(checks()).toEqual([expect.objectContaining({ answer: 'Casual', acceptable: [], accept_any: true, required: false, ask: true })])
})

it('shows a saved answer again and can remove it', async () => {
  const { checks } = setup()
  fireEvent.click(button(pace))
  pick('Casual')
  accept('Casual')
  save()
  await home()
  fireEvent.click(button(pace))
  expect(screen.getByRole('radio', { name: 'Casual' })).toBeChecked()
  expect(screen.getByRole('checkbox', { name: 'Casual' })).toBeChecked()
  fireEvent.click(button('Remove this question'))
  await home()
  expect(checks()).toEqual([])
  expect(button('Skip and see my plan')).toBeVisible()
})

it('offers the one thing the goal left open, and a changed answer replaces the first', async () => {
  vi.mocked(parseGoal).mockImplementation(async (state, text) => ({ ...state, question: { field: 'availability', text: 'When are you usually free?', choices: [] }, draft: { ...state.draft, level: text.toLowerCase() } }) as Draft)
  const { latest } = setup({ ...tennis, draft: { ...tennis.draft, level: undefined }, question: level })
  fireEvent.click(button(/^What level should the other person be\?/))
  pick('Beginner')
  save()
  await home()
  expect(latest().draft?.level).toBe('beginner')
  // Setting up never asks when someone is free.
  expect(screen.queryByText(/usually free/)).toBeNull()
  expect(button(/^What level/)).toHaveTextContent('Your answer: Beginner')
  fireEvent.click(button(/^What level/))
  pick('Advanced')
  save()
  await waitFor(() => expect(latest().draft?.level).toBe('advanced'))
  expect(vi.mocked(parseGoal).mock.lastCall![0].draft?.level).toBeUndefined()
  await home()
  expect(screen.getAllByRole('button', { name: /^What level/ })).toHaveLength(1)
})

it('changes a wrong category, with questions that fit the new one', async () => {
  vi.mocked(parseGoal).mockImplementation(async state => ({ ...state, draft: { ...state.draft, category: 'creative_collaboration', match_questions: [] } }))
  const { latest } = setup({ ...tennis, draft: { ...tennis.draft, objective: 'Find someone to work on an app with me' } })
  fireEvent.click(button('Change category'))
  expect(title()).toHaveTextContent('What is this mainly for?')
  expect(button('Sports')).toHaveAttribute('aria-pressed', 'true')
  fireEvent.click(button('Creative collaboration'))
  await home()
  // The member's words stay. Only what they are for is answered again.
  expect(vi.mocked(parseGoal).mock.lastCall).toEqual([expect.objectContaining({ draft: expect.objectContaining({ category: undefined, objective: 'Find someone to work on an app with me' }) }), 'It\'s for creative collaboration', true])
  expect(latest().draft?.category).toBe('creative_collaboration')
  expect(screen.queryByRole('button', { name: pace })).toBeNull()
  expect(button(/^What would you like to work on\?/)).toBeVisible()
})

it('does not ask about a relationship twice', () => {
  setup({ ...tennis, draft: { category: 'dating', objective: 'Find a relationship' }, question: { field: 'preferences', text: 'What are you looking for?', choices: [] } })
  expect(button(/^What kind of relationship are you looking for\?/)).toBeVisible()
  expect(screen.queryByText('What are you looking for?')).toBeNull()
})

it('stops at eight questions and says how to add another', () => {
  setup({ ...tennis, draft: { ...tennis.draft, match_questions: Array.from({ length: 8 }, (_, i) => ({ question: `Question ${i}?`, answer: 'Yes', acceptable: ['Yes'], required: false, ask: false })) } })
  expect(screen.getByText(/That’s all eight questions/)).toBeVisible()
  expect(screen.queryByRole('button', { name: /^Write your own/ })).toBeNull()
  expect(within(screen.getByRole('main')).getAllByText(/^You: Yes/)).toHaveLength(8)
})

it('keeps the answers and stays put when a save fails', async () => {
  vi.mocked(saveGoal).mockRejectedValueOnce(new Error())
  const { checks } = setup()
  fireEvent.click(button(pace))
  pick('Casual')
  accept('Casual')
  save()
  expect(await screen.findByText(/Something went wrong/)).toBeVisible()
  expect(screen.getByRole('radio', { name: 'Casual' })).toBeChecked()
  expect(checks()).toBeUndefined()
  save()
  await home()
  expect(checks()).toHaveLength(1)
})
