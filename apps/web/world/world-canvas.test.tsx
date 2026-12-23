import { render, screen } from '@testing-library/react'
import { createRef } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { art, look, manifest, world } from './core/fixture'
import { WorldCanvas, type WorldHandle } from './world-canvas'

afterEach(() => vi.unstubAllGlobals())

it('centres the agent and lets the owner inspect all 60 places between the controls when WebGL is unavailable', async () => {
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
  const meeting = world({ state: 'investigating', district: 'beach', encounter_id: 'walk', speaker: 1, partner: look('Pip'), line: 'Hi' })
  rerender(<WorldCanvas {...props} world={meeting} />)
  screen.getByRole('button', { name: /Pip.*Read chat/ }).click()
  expect(props.onPartnerTap).toHaveBeenCalledOnce()
  rerender(<WorldCanvas {...props} world={meeting} showSpeech={false} />)
  expect(screen.queryByRole('button', { name: /Read chat/ })).not.toBeInTheDocument()
})
