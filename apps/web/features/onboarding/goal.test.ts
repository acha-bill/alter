import { expect, it, vi } from 'vitest'
import type { Draft } from './intention'
import { parseGoal, saveGoal } from './goal'

const { post, patch } = vi.hoisted(() => ({ post: vi.fn(), patch: vi.fn() }))
vi.mock('@/lib/api/client', () => ({ api: { POST: post, PATCH: patch }, call: (request: unknown) => request }))

const legacySettings = { priority: 3, personality_id: 'quiet_observer' }
const saved: Draft = {
  id: 'draft', part: 'review', text: 'Find a tennis partner',
  draft: {
    objective: 'Find a tennis partner', category: 'sports', level: 'advanced', topics: ['tennis'],
    ...legacySettings,
    match_questions: [{ question: 'How often do you play?', answer: 'Weekly', acceptable: ['Weekly'], required: true, ask: true }],
  },
}

it('refines a goal without sending private checks or legacy tone to the parser', async () => {
  post.mockResolvedValueOnce({ draft: { category: 'sports', objective: 'Play tennis after work' } })
  const next = await parseGoal(saved, 'After work', true)
  const prior = JSON.parse(JSON.stringify(post.mock.calls[0]?.[1].body.draft))
  expect(prior).toHaveProperty('category', 'sports')
  expect(prior).not.toHaveProperty('match_questions')
  expect(prior).not.toHaveProperty('personality_id')
  expect(next.draft?.match_questions).toEqual(saved.draft?.match_questions)
  expect(prior).not.toHaveProperty('priority')
  expect(next.draft).not.toHaveProperty('priority')
})

it('drops obsolete priority from older session drafts on save', async () => {
  patch.mockResolvedValueOnce({ id: saved.id })
  const next = await saveGoal(saved)
  expect(patch.mock.lastCall?.[1].body).not.toHaveProperty('priority')
  expect(next.draft).not.toHaveProperty('priority')
  expect(next.draft?.match_questions).toEqual(saved.draft?.match_questions)
})

it('replaces the same draft without carrying old topics, constraints or permission into a different goal', async () => {
  post.mockResolvedValueOnce({ draft: { category: 'mentorship', objective: 'Find a mentor' } })
  patch.mockResolvedValueOnce({ id: saved.id })
  const next = await parseGoal(saved, 'Find a mentor', false)
  await saveGoal(next)
  expect(patch).toHaveBeenCalledWith('/v1/intentions/{id}', {
    params: { path: { id: 'draft' } },
    body: expect.objectContaining({
      category: 'mentorship', match_questions: [], topics: [], level: null,
      preferences: [], requirements: [], exclusions: [], group_size: null,
    }),
  })
})
