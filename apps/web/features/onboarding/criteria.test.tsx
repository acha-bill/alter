import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { IntentionInput } from '@/features/intentions/api'
import { IntentCriteria } from './criteria'
import { ShellContext } from './frame'

vi.mock('./flow', () => ({ useFlow: () => ({ goal: { part: 'review' } }) }))

vi.mock('./agent-stage', () => ({ GuideStage: ({ says }: { says: string }) => <p>{says}</p> }))

function setup(category: string, saving: { busy?: boolean; error?: string } = {}) {
  const next = vi.fn()
  const patch = vi.fn()
  function Screen() {
    const [value, setValue] = useState<IntentionInput>({ category, priority: 3, personality_id: 'quiet_observer' })
    return <IntentCriteria {...saving} value={value} onChange={change => {
      patch(change)
      setValue({ ...value, ...change })
    }} onContinue={next} />
  }
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ShellContext value={{ screen: 'criteria', back: vi.fn() }}><Screen /></ShellContext>
    </QueryClientProvider>,
  )
  return { next, patch, proceed: screen.getByRole('button', { name: saving.busy ? 'Saving' : 'Choose a personality' }) }
}

it('can skip private questions without assigning answers, a personality or a priority', () => {
  const { next, patch, proceed } = setup('dating')
  expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Who would be a good match?')
  expect(screen.getByRole('button', { name: 'What kind of relationship are you looking for?' })).toBeVisible()
  expect(screen.queryByText('Priority for this search')).toBeNull()
  expect(screen.queryByText('Personality for this intention')).toBeNull()
  fireEvent.click(proceed)
  expect(next).toHaveBeenCalledTimes(1)
  expect(patch).not.toHaveBeenCalled()
})

it('supports complementary business roles and keeps the question private unless approved', () => {
  const { patch, proceed } = setup('entrepreneurship')
  expect(screen.queryByText(/kind of relationship/)).toBeNull()
  const question = 'Which part of the business would you lead?'
  fireEvent.click(screen.getByRole('button', { name: question }))
  expect(proceed).toBeDisabled()
  fireEvent.click(screen.getByRole('button', { name: 'Engineering' }))
  fireEvent.click(screen.getByRole('radio', { name: 'Required' }))
  expect(proceed).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: 'Sales' }))
  expect(proceed).toBeEnabled()
  expect(patch).toHaveBeenLastCalledWith({
    match_questions: [{ question, answer: 'Engineering', acceptable: ['Sales'], required: true, ask: false }],
  })
  const ask = screen.getByRole('checkbox', { name: /Let my agent ask/ })
  fireEvent.click(ask)
  fireEvent.click(screen.getByRole('button', { name: 'Edit question' }))
  fireEvent.change(screen.getByRole('textbox', { name: 'Your question' }), { target: { value: 'What role do you prefer?' } })
  expect(ask).not.toBeChecked()
})

it('protects pending saves against extra clicks and edits', () => {
  const { next, proceed } = setup('sports', { busy: true })
  expect(screen.getByRole('button', { name: 'Write a question' })).toBeDisabled()
  fireEvent.click(proceed)
  expect(next).not.toHaveBeenCalled()
})

it('keeps the editor available to retry a failed save', () => {
  const { proceed } = setup('sports', { error: 'Could not save these questions.' })
  expect(screen.getByText('Could not save these questions.')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Write a question' })).toBeEnabled()
  expect(proceed).toBeEnabled()
})
