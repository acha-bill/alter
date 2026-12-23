import { render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { art, manifest, world } from './core/fixture'
import { WorldCanvas } from './world-canvas'

afterEach(() => vi.unstubAllGlobals())

it('centres the southern agent between the controls when WebGL is unavailable', async () => {
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
  const onDistrictTap = vi.fn()
  const props = {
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
  screen.getByRole('button', { name: 'beach' }).click()
  expect(onDistrictTap).toHaveBeenCalledWith('beach')
})
