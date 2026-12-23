import { expect, it } from 'vitest'
import { price, share, usageLine } from './money'

it('writes the price with its currency', () => {
  expect(price(999, 'CAD')).toBe('CAD 9.99')
  expect(price(1000, 'cad')).toBe('CAD 10')
})

it('describes use with and without a limit', () => {
  expect(usageLine({ used: 2, limit: 3, resets_at: null })).toBe('2 of 3 used')
  expect(usageLine({ used: 12, limit: null, resets_at: null })).toBe('12 used. No fixed limit')
  expect(share({ used: 5, limit: 3, resets_at: null })).toBe(1)
})
