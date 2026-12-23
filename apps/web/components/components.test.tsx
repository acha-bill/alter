import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { parseDate } from './date'
import { Button, ChoiceGroup, ConfirmAction, CountBadge, DateField, Sheet, Tabs, TextField } from '.'

describe('Button', () => {
  it('describes what happens next and ignores taps while busy', async () => {
    const onClick = vi.fn()
    render(<Button busy busyLabel="Sending" next="Sam gets it today." onClick={onClick}>Send</Button>)
    const button = screen.getByRole('button', { name: 'Sending' })
    expect(button).toHaveAccessibleDescription('Sam gets it today.')
    await userEvent.click(button)
    expect(onClick).not.toHaveBeenCalled()
  })
})

describe('ChoiceGroup', () => {
  const options = ['a', 'b', 'c'].map((value) => ({ value, label: value.toUpperCase() }))

  it('moves with the arrow keys', async () => {
    function Example() {
      const [value, setValue] = useState<string | null>('a')
      return <ChoiceGroup legend="Pick" options={options} value={value} onChange={setValue} />
    }
    render(<Example />)
    await userEvent.tab()
    await userEvent.keyboard('{ArrowDown}')
    expect(screen.getByRole('radio', { name: 'B' })).toBeChecked()
  })

  it('stops at the maximum but still lets go of a choice', async () => {
    const onChange = vi.fn()
    render(<ChoiceGroup multiple max={2} legend="Pick" options={options} value={['a', 'b']} onChange={onChange} />)
    expect(screen.getByRole('checkbox', { name: 'C' })).toBeDisabled()
    await userEvent.click(screen.getByRole('checkbox', { name: 'A' }))
    expect(onChange).toHaveBeenCalledWith(['b'])
  })
})

describe('DateField', () => {
  it('reports a real date and explains an impossible one', async () => {
    const onChange = vi.fn()
    render(<><DateField label="Born" value={null} onChange={onChange} /><button>after</button></>)
    await userEvent.type(screen.getByLabelText('Day'), '31')
    await userEvent.type(screen.getByLabelText('Month'), '2')
    await userEvent.type(screen.getByLabelText('Year'), '1990')
    await userEvent.click(screen.getByText('after'))
    expect(onChange).toHaveBeenLastCalledWith(null)
    expect(screen.getByText(/does not exist/)).toBeVisible()
    await userEvent.clear(screen.getByLabelText('Day'))
    await userEvent.type(screen.getByLabelText('Day'), '3')
    expect(onChange).toHaveBeenLastCalledWith('1990-02-03')
  })
  it('knows leap years', () => {
    expect(parseDate({ day: '29', month: '02', year: '2024' })).toBe('2024-02-29')
    expect(parseDate({ day: '29', month: '02', year: '2023' })).toBeNull()
  })
})

describe('TextField', () => {
  it('ties the hint and error to the input', () => {
    render(<TextField label="Email" hint="Work or home" error="Enter it" />)
    expect(screen.getByLabelText('Email')).toHaveAccessibleDescription('Work or home Enter it')
    expect(screen.getByLabelText('Email')).toBeInvalid()
  })
})

describe('Tabs', () => {
  it('moves and selects with the arrow keys', async () => {
    const onChange = vi.fn()
    render(<Tabs label="List" value="new" onChange={onChange} tabs={[{ value: 'new', label: 'New', panel: 'one' }, { value: 'saved', label: 'Saved', panel: 'two' }]} />)
    await userEvent.tab()
    await userEvent.keyboard('{ArrowLeft}')
    expect(onChange).toHaveBeenCalledWith('saved')
    expect(screen.getByRole('tab', { name: 'Saved' })).toHaveFocus()
  })
})

describe('Sheet', () => {
  it('closes on Back and keeps the page', async () => {
    const onClose = vi.fn()
    render(<Sheet open onClose={onClose} title="Library">Hello</Sheet>)
    expect(screen.getByRole('dialog', { name: 'Library' })).toBeVisible()
    window.history.back()
    await waitFor(() => expect(onClose).toHaveBeenCalledOnce())
  })
})

describe('ConfirmAction', () => {
  it('needs the typed word and shows a failure without closing', async () => {
    const onConfirm = vi.fn().mockRejectedValueOnce(new Error('Nothing was deleted.')).mockResolvedValueOnce(undefined)
    render(<ConfirmAction trigger={(open) => <button onClick={open}>Ask</button>} title="Delete?" consequence="Gone for good." confirmLabel="Delete it" typeToConfirm="DELETE" onConfirm={onConfirm} />)
    await userEvent.click(screen.getByText('Ask'))
    expect(screen.getByRole('button', { name: 'Delete it' })).toBeDisabled()
    await userEvent.type(screen.getByLabelText(/Type DELETE/), 'DELETE')
    await userEvent.click(screen.getByRole('button', { name: 'Delete it' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Nothing was deleted.')
    await userEvent.click(screen.getByRole('button', { name: 'Delete it' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })
})

it('hides an empty count', () => {
  const { container } = render(<CountBadge count={0} label="unread" />)
  expect(container).toBeEmptyDOMElement()
})
