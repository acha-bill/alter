import { act, render, screen } from '@testing-library/react'
import { createRef } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { ambient, art, look, manifest, world } from './core/fixture'
import { WorldCanvas, type WorldHandle } from './world-canvas'

afterEach(() => vi.unstubAllGlobals())

it('centres the agent and lets the owner inspect all 45 destinations between the controls when WebGL is unavailable', async () => {
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
  const onDistrictTap = vi.fn()
  const props = {
    ref: createRef<WorldHandle>(), now: () => new Date('2026-01-01T23:00:00Z'), timezone: 'UTC',
    art: manifest, events: [], places: art.districts.map(({ id }) => ({ id, name: id })),
    onAgentTap: vi.fn(), onPartnerTap: vi.fn(), onNeighbourTap: vi.fn(), onDistrictTap,
    insets: { top: 120, bottom: 250, left: 0, right: 0 },
  }
  const { rerender } = render(<WorldCanvas {...props} world={world()} />)
  const frame = await screen.findByRole('group', { name: 'Picture of the World' })
  Object.defineProperties(frame, { clientWidth: { value: 390 }, clientHeight: { value: 844 } })
  Object.defineProperties(frame.firstElementChild!, { clientWidth: { value: art.width }, clientHeight: { value: art.height } })
  rerender(<WorldCanvas {...props} world={world({ state: 'exploring', district: 'beach' })} />)
  const beach = art.districts.find(({ id }) => id === 'beach')!
  expect(frame.scrollLeft).toBeCloseTo(beach.x - 390 / 2)
  expect(frame.scrollTop).toBeCloseTo(beach.bounds.y + beach.bounds.height - (844 - 120 - 250) / 2)
  expect(frame.querySelector('img')).toHaveAttribute('src', art.night!.sizes.at(-1)!.src)
  for (const place of art.districts) {
    props.ref.current!.lookAt(place.id)
    expect(frame.scrollLeft).toBeCloseTo(place.x - 390 / 2)
    expect(frame.scrollTop).toBeCloseTo(place.label.y - (844 - 120 - 250) / 2)
  }
  props.ref.current!.follow()
  expect(frame.scrollLeft).toBeCloseTo(beach.x - 390 / 2)
  screen.getByRole('button', { name: 'beach' }).click()
  expect(onDistrictTap).toHaveBeenCalledWith('beach')
  const controls = screen.getAllByRole('button').length
  rerender(<WorldCanvas {...props} world={world({}, { ambient })} />)
  expect(frame.querySelector('img[aria-hidden="true"]')).toHaveAttribute('src', manifest.avatars!.fold!.still!.src)
  expect(screen.getAllByRole('button')).toHaveLength(controls)
  expect(frame.querySelector('[data-chat-marker], [data-kind="walker"]')).toBeNull()
  const walkers = [{ id: 'visitor-1', district: 'cafe', look: { ...look('Rue'), test_member: true } }]
  rerender(<WorldCanvas {...props} world={world({}, { walkers })} />)
  const visitor = screen.getByRole('button', { name: 'Rue (Test member)' })
  act(() => props.ref.current!.lookAtWalker('visitor-1', 'cafe'))
  expect(frame.scrollLeft).toBeCloseTo(art.width * parseFloat(visitor.style.left) / 100 - 390 / 2)
  visitor.click()
  expect(props.onNeighbourTap).toHaveBeenCalledWith('visitor-1')
  const pair = [
    { ...walkers[0]!, conversation: 'private-content', speaking: true },
    { id: 'visitor-2', district: 'cafe', look: look('Pip'), conversation: 'private-content' },
  ]
  rerender(<WorldCanvas {...props} world={world({}, { walkers: pair })} />)
  const marker = screen.getByRole('button', { name: 'Rue (Test member), chatting' }).querySelector('[data-chat-marker]')
  expect(marker).toBeVisible()
  expect(marker?.textContent).toBe('')
  expect(frame.querySelectorAll('[data-chat-marker]')).toHaveLength(1)
  const crowd = Array.from({ length: 25 }, (_, i) => ({ id: `v-${i}`, district: 'cafe', look: look(`Agent ${i}`) }))
  rerender(<WorldCanvas {...props} world={world({}, { walkers: crowd })} />)
  expect(screen.queryByRole('button', { name: 'Agent 24' })).not.toBeInTheDocument()
  act(() => props.ref.current!.lookAtWalker('v-24', 'cafe'))
  screen.getByRole('button', { name: 'Agent 24' }).click()
  expect(props.onNeighbourTap).toHaveBeenLastCalledWith('v-24')
  const activity = { state: 'investigating', district: 'beach', encounter_id: 'walk', speaker: 1, partner: look('Pip'), line: 'Hi' } as const
  rerender(<WorldCanvas {...props} world={world(activity)} />)
  expect(frame.querySelector('[data-chat-marker]')).toBeVisible()
  expect(frame.querySelector('[data-chat-marker]')?.textContent).toBe('')
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /Read chat/ })).not.toBeInTheDocument()
  rerender(<WorldCanvas {...props} world={world()} />)
  expect(frame.querySelector('[data-chat-marker]')).toBeNull()
})
