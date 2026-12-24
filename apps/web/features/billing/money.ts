import type { Schemas } from '@/lib/api/client'

type Allowance = Schemas['Allowance']

export const price = (amount: number, currency: string) =>
  new Intl.NumberFormat('en-CA', { style: 'currency', currency, currencyDisplay: 'code', minimumFractionDigits: amount % 100 ? 2 : 0 }).format(amount / 100).replace(/\u00a0/g, ' ')

export const share = ({ used, limit }: Allowance) => (limit ? Math.min(1, used / limit) : 0)

/** "2 of 3 used" or, without a fixed limit, "12 used". */
export const usageLine = ({ used, limit }: Allowance) => (limit === null ? `${used} used. No fixed limit` : `${used} of ${limit} used`)

/** Every difference between the plans, and nothing that is not built. The numbers match the API's limits. */
export const comparison = [
  { what: 'Active intentions', free: '1', premium: '10' },
  { what: 'Messages to your agent, a month', free: '100', premium: '3,000' },
  { what: 'Introductions', free: 'No limit', premium: 'No limit' },
  { what: 'Follow-up questions your agent asks for you, a month', free: '10', premium: '300' },
  { what: 'Looking while you’re away', free: 'Ongoing', premium: 'Ongoing' },
  { what: 'Chance conversations on the island per 24 hours', free: 'Up to 6', premium: 'Up to 12' },
  { what: 'Writing to people you have met', free: 'Always free', premium: 'Always free' },
  { what: 'Answering introductions, plans and groups', free: 'Always free', premium: 'Always free' },
  { what: 'Privacy, blocking and reporting', free: 'The same', premium: 'The same' },
] as const
