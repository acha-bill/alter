import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { standing } from '@/features/discoveries/words'
import type { Invite } from './api'
import { handOver, isInsideApp } from './hand-over'
import { forget, remember, remembered } from './remember'
import { answers, startingGoal } from './starting-goal'

const code = 'abcdefghjkmnpqrs'
const invite: Invite = {
  state: 'open', first_name: 'Nadia', agent: { name: 'Fern', avatar_id: 'fold', accent: 'default', accessory: 'none' }, test_member: false, category: 'mentorship', text: 'is looking for a mentor for their startup',
  code, draft: { category: 'mentorship', objective: 'Be a mentor for a startup', topics: ['small_business'], remote_ok: true, preferences: [{ label: 'First-time founder', topic: null }] }, intention_id: null, matching: null, running: [],
}

beforeEach(() => localStorage.clear())
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('keeps a yes for a day, once', () => {
  vi.useFakeTimers({ now: new Date('2026-12-24T10:00:00Z') })
  expect(remembered()).toBeNull()
  remember(code, 'Nadia')
  expect(remembered()).toMatchObject({ code, name: 'Nadia' })
  vi.setSystemTime(new Date('2026-12-25T09:59:00Z'))
  expect(remembered()?.code).toBe(code)
  // The next person on a shared device is not asked about it.
  vi.setSystemTime(new Date('2026-12-25T10:00:01Z'))
  expect(remembered()).toBeNull()
  remember(code, 'Nadia')
  forget()
  expect(remembered()).toBeNull()
})

it.each(['', '{', 'null', '42', '{"code":1}', '{"code":"x"}'])('ignores something unreadable: %s', text => {
  localStorage.setItem('alter.invite', text)
  expect(remembered()).toBeNull()
})

it('starts from the visitor’s side of the goal, without anyone’s questions', () => {
  expect(startingGoal(invite, 'draft-1')).toEqual({ part: 'describe', id: 'draft-1', text: 'Be a mentor for a startup', draft: { ...invite.draft, match_questions: [] } })
  expect(answers(invite, 'mentorship')).toBe(true)
  expect(answers(invite, 'sports')).toBe(false)
  expect(answers(null, 'sports')).toBe(false)
  expect(answers(invite, undefined)).toBe(false)
})

function device({ coarse, share, write }: { coarse: boolean; share?: () => Promise<void>; write: () => Promise<void> }) {
  vi.stubGlobal('navigator', { share, clipboard: { writeText: write } })
  vi.stubGlobal('matchMedia', () => ({ matches: coarse }))
}

it('opens the share menu on a phone and copies elsewhere', async () => {
  const share = vi.fn(async () => {}), write = vi.fn(async () => {})
  device({ coarse: true, share, write })
  expect(await handOver(code)).toBe('shared')
  // The message names nobody and nothing about the goal.
  expect(share).toHaveBeenCalledWith({ title: 'Say Hi For Me', text: 'Let your agent talk to mine on Say Hi For Me.', url: `${location.origin}/meet/${code}` })
  expect(write).not.toHaveBeenCalled()
  device({ coarse: false, share, write })
  expect(await handOver(code)).toBe('copied')
  expect(share).toHaveBeenCalledOnce()
})

it('says when nothing was shared', async () => {
  const write = vi.fn(async () => {})
  device({ coarse: true, share: async () => { throw new DOMException('closed', 'AbortError') }, write })
  expect(await handOver(code)).toBe('cancelled')
  expect(write).not.toHaveBeenCalled()
  // The menu needs a recent tap. Without one the link is copied instead.
  device({ coarse: true, share: async () => { throw new DOMException('late', 'NotAllowedError') }, write })
  expect(await handOver(code)).toBe('copied')
  device({ coarse: false, write: async () => { throw new Error('blocked') } })
  expect(await handOver(code)).toBe('shown')
})

it('knows the small browsers inside other apps', () => {
  expect(isInsideApp('Mozilla/5.0 (iPhone) AppleWebKit/605.1.15 Mobile/15E148 Instagram 350.0')).toBe(true)
  expect(isInsideApp('Mozilla/5.0 (Linux; Android 15; Pixel 9; wv) AppleWebKit/537.36 Chrome/140 Mobile Safari/537.36')).toBe(true)
  expect(isInsideApp('Mozilla/5.0 (iPhone) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1')).toBe(false)
  expect(isInsideApp('Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 Chrome/140 Mobile Safari/537.36')).toBe(false)
})

it('marks an introduction that came through the member’s own link', () => {
  expect(standing({ status: 'new', direction: 'incoming', via_link: true })).toBe('New. Came through your link')
  expect(standing({ status: 'new', direction: 'incoming' })).toBe('New. Their agent found you')
})
