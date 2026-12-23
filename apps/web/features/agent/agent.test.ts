import { describe, expect, it } from 'vitest'
import { placeContext } from './arrival-context'
import { draftRows, whereText } from './draft-summary'
import type { AgentMessage, Catalog } from './data'
import { nameProblem, splitVoice, tidyName } from './look'
import { opening } from './look-panels'
import { arrived, dayLabel, newId, whenResets, withReply, type Outgoing } from './messages'

const say = (id: string, role: 'human' | 'agent', body: string): AgentMessage => ({ id, role, body, suggestions: [], created_at: '2026-01-05T10:00:00Z' })
const usage = { used: 1, limit: 30, resets_at: null }
const sending: Outgoing = { client_id: 'c', body: 'Hello', remember: true, after: '1' }

describe('a message whose answer was lost', () => {
  it('is recognised once it shows up among newer messages', () => {
    expect(arrived(sending, [say('3', 'agent', 'Hi'), say('2', 'human', 'Hello'), say('1', 'agent', 'Before')])).toBe(true)
  })
  it('is not confused with the same words said earlier', () => {
    expect(arrived(sending, [say('1', 'agent', 'Before'), say('0', 'human', 'Hello')])).toBe(false)
  })
})

it('adds a reply once, whether or not a refetch came first', () => {
  const [mine, reply] = [say('2', 'human', 'Hello'), say('3', 'agent', 'Hi')]
  const before = [{ items: [say('1', 'agent', 'Before')], next_cursor: null, usage }]
  const once = withReply(before, mine, reply, usage)
  expect(once[0]!.items.map(({ id }) => id)).toEqual(['3', '2', '1'])
  expect(withReply(once, mine, reply, usage)[0]!.items).toHaveLength(3)
})

it('names days and resets plainly', () => {
  const now = new Date(2026, 0, 5, 12)
  expect(dayLabel(new Date(2026, 0, 5, 1).toISOString(), now)).toBe('Today')
  expect(dayLabel(new Date(2026, 0, 4, 23).toISOString(), now)).toBe('Yesterday')
  expect(whenResets(new Date(2026, 0, 5, 14, 30).toISOString(), now)).toBe('at 14:30')
  expect(whenResets(new Date(2026, 0, 6, 0, 0).toISOString(), now)).toBe('tomorrow at 00:00')
  expect(whenResets(new Date(2026, 1, 1, 0, 0).toISOString(), now)).toBe('on 1 February at 00:00')
})

it('makes valid ids', () => expect(newId()).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/))

it('shows the defaults nobody mentioned', () => {
  expect(whereText({})).toBe('Within 25 km of your city centre')
  expect(whereText({ remote_ok: true })).toBe('Online, from anywhere')
  expect(Object.fromEntries(draftRows({ objective: 'Play' }, 'Sports'))).toMatchObject({ Kind: 'Sports', 'Who with': 'One person', When: 'Any time', 'How often': 'Once' })
})

it('separates the greeting from the made-up example', () => {
  expect(splitVoice('Hi Sam.\n\nExample: I found someone.')).toEqual({ hello: 'Hi Sam.', example: 'I found someone.' })
  expect(opening('Hi. I found someone for you to meet this week. More text here.')).toBe('Hi. I found someone for you to meet this week.')
})

it('tidies names', () => {
  expect(tidyName('  Pip   the  fox ')).toBe('Pip the fox')
  expect(nameProblem('   ')).toBeTruthy()
})

it('starts from an example for a place, and ignores places without one', () => {
  const catalog = {
    districts: [{ id: 'home', name: 'Home', purpose: '' }, { id: 'arena', name: 'The Arena', purpose: '' }],
    categories: [{ id: 'sports', label: 'Sports', district: 'arena', examples: ['Find a badminton partner'] }, { id: 'fitness', label: 'Fitness', district: 'trail', examples: ['Find a gym partner'] }],
  } as unknown as Catalog
  expect(placeContext('arena', catalog, 'Pip')).toMatchObject({ draft: 'Find a badminton partner', note: expect.stringContaining('the Arena for sports.') })
  for (const id of ['home', 'nowhere', null]) expect(placeContext(id, catalog, 'Pip')).toBeUndefined()
})

it.each([
  ['market', 'The Market', 'community'],
  ['greenhouse', 'The Greenhouse', 'volunteering'],
  ['trail', 'The Trail', 'fitness'],
  ['beach', 'The Beach', 'shared activities'],
])('offers the %s example as an editable draft', (id, name, label) => {
  const catalog = {
    districts: [{ id, name, purpose: label }],
    categories: [
      { id: 'general', district: 'plaza', examples: ['Something else'] },
      { id: label.replace(' ', '_'), district: id, label, examples: [`Find someone for ${label}`] },
    ],
  } as unknown as Catalog
  expect(placeContext(id, catalog, 'Pip')).toEqual({
    key: `district/${id}`,
    note: expect.stringContaining(`${name.slice(4)} for ${label}`),
    draft: `Find someone for ${label}`,
  })
})
