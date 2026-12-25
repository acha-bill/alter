import { expect, it } from 'vitest'
import { placeOf, widerAreas } from './place'

const me = (area_label: string, has_location = false, wide_area = false) => ({ area_label, has_location, wide_area })

it('tells a city from a province or country', () => {
  expect(placeOf(me('Toronto, Ontario, Canada', true))).toEqual({ label: 'Toronto, Ontario, Canada', name: 'Toronto', wide: false })
  expect(placeOf(me('Ontario, Canada', false, true))).toEqual({ label: 'Ontario, Canada', name: 'Ontario', wide: true })
  expect(placeOf(me('Canada', false, true))).toMatchObject({ name: 'Canada', wide: true })
})

it('does not guess which city an old name means', () => {
  expect(placeOf(me('London'))).toBeNull()
  expect(placeOf(me(''))).toBeNull()
})

it('names the larger areas once', () => {
  expect(widerAreas(placeOf(me('Toronto, Ontario, Canada', true))!)).toBe('Ontario or Canada')
  expect(widerAreas(placeOf(me('Singapore, Singapore', true))!)).toBe('')
  expect(widerAreas(placeOf(me('Canada', false, true))!)).toBe('')
})
