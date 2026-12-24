import { expect, it } from 'vitest'
import { safeLink } from '@/features/notifications/notifications-screen'
import { choicesFor } from './moderation-screen'

type Report = Parameters<typeof choicesFor>[0]
const report = (over: Partial<Report>) => ({ id: 'r', reason: 'spam', details: '', state: 'open', subject: { first_name: 'Priya' }, subject_suspended: false, created_at: '', actions: [], ...over }) as Report
const values = (over: Partial<Report>) => choicesFor(report(over)).map(({ value }) => value)

it('offers only what can still be done', () => {
  expect(values({})).toEqual(['review', 'dismiss', 'warn', 'suspend'])
  expect(values({ state: 'reviewing' })).toEqual(['dismiss', 'warn', 'suspend'])
  expect(values({ state: 'actioned', subject_suspended: true })).toEqual(['reinstate'])
  expect(values({ subject: null })).toEqual(['review', 'dismiss'])
})

it('follows notification links only inside Say Hi For Me', () => {
  expect(safeLink('/chats/1')).toBe('/chats/1')
  for (const link of ['https://evil.example', '//evil.example', '/\\evil.example', 'javascript:alert(1)', '']) expect(safeLink(link)).toBeUndefined()
})
