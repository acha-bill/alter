'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import type { operations } from '@/lib/api/schema'
import { isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { addEvents, emptyTimeline, type Timeline, type World } from '@/world'
import { historyStart } from './visits'

const PAGE = 100
const MOST_PAGES = 40

/** The member's own state. Realtime `world.event` refetches it. */
export const useWorldState = () =>
  useQuery<World>({
    queryKey: [...keys.world, 'state'],
    queryFn: ({ signal }) => call(api.GET('/v1/world', { signal })),
    gcTime: 0,
    staleTime: 0,
    // React Query suspends polling while the page is hidden.
    refetchInterval: 5_000,
  })

type UpdateQuery = NonNullable<operations['listWorldConversations']['parameters']['query']>
export type UpdateFilter = NonNullable<UpdateQuery['filter']>

export const useWorldConversations = (agentId?: string, query?: UpdateQuery) =>
  useQuery({
    queryKey: [...keys.world, 'conversations', agentId, query],
    enabled: !!agentId,
    queryFn: ({ signal }) => call(api.GET('/v1/world/conversations', { params: { query }, signal })),
    gcTime: 0,
    refetchInterval: 20_000,
    staleTime: 0,
  })

// Mount only for an expanded, finished encounter in Discoveries. A new
// visit must check current permissions even if the previous query still exists.
export function useIslandTranscript(agentId: string, id: string) {
  return useQuery({
    queryKey: [...keys.world, 'transcript', agentId, id],
    queryFn: ({ signal }) => call(api.GET('/v1/world/conversations/{id}/transcript', {
      params: { path: { id } }, signal, cache: 'no-store',
    })),
    gcTime: 0,
    staleTime: 0,
    refetchOnMount: 'always',
    refetchInterval: 20_000,
    retry: false,
  })
}

export function useMatchAnswer(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (answer: string | null) => call(api.POST('/v1/world/conversations/{id}/match-answer', {
      params: { path: { id } }, body: { answer },
    })),
    gcTime: 0,
    onSuccess: () => Promise.all([keys.world, keys.intentions, keys.notifications].map(queryKey => client.invalidateQueries({ queryKey }))),
    onError: error => {
      if (isApiError(error) && [403, 404, 409].includes(error.status)) void client.invalidateQueries({ queryKey: keys.world })
    },
  })
}

export function useWalkDecision(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (decision: NonNullable<Schemas['WorldConversation']['owner_answer']>) =>
      call(api.POST('/v1/world/conversations/{id}/decision', { params: { path: { id } }, body: { decision } })),
    onSuccess: () => Promise.all([keys.world, keys.discoveries, keys.notifications, keys.me].map((queryKey) => client.invalidateQueries({ queryKey }))),
    onError: (error) => {
      // Another device could have answered, or the meeting may no longer be visible.
      if (isApiError(error) && [403, 404, 409].includes(error.status)) void client.invalidateQueries({ queryKey: keys.world })
    },
  })
}

/** Every event of the last week or so, extended with only what is new on each refetch. */
export function useWorldEvents(agentId: string) {
  const client = useQueryClient()
  const queryKey = [...keys.world, 'events', agentId]
  return useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      let timeline: Timeline = client.getQueryData<Timeline>(queryKey) ?? { ...emptyTimeline, lastSeq: historyStart(agentId, Date.now()) }
      for (let page = 0; page < MOST_PAGES; page++) {
        const { items } = await call(api.GET('/v1/world/events', { params: { query: { after: timeline.lastSeq, limit: PAGE } }, signal }))
        const next = addEvents(timeline, items)
        const done = next === timeline || items.length < PAGE
        timeline = next
        if (done) break
      }
      return timeline
    },
  })
}

export const useIntentionList = () =>
  useQuery({ queryKey: [...keys.intentions, 'world'], queryFn: ({ signal }) => call(api.GET('/v1/intentions', { signal })) })

export const usePlaces = () =>
  useQuery({ queryKey: [...keys.catalog, 'districts'], staleTime: Infinity, queryFn: async ({ signal }) => (await call(api.GET('/v1/catalog', { signal }))).districts })

/** Reads everything on this screen again after a change. */
function useRefresh() {
  const client = useQueryClient()
  return () => Promise.all([keys.world, keys.intentions, keys.agent].map((queryKey) => client.invalidateQueries({ queryKey })))
}

export function usePause() {
  const refresh = useRefresh()
  return useMutation({ mutationFn: () => call(api.POST('/v1/agent/pause')), onSuccess: refresh })
}

export function useResume() {
  const refresh = useRefresh()
  return useMutation({ mutationFn: () => call(api.POST('/v1/agent/resume')), onSuccess: refresh })
}

export function useIntentionAction() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: 'pause' | 'resume' }) => call(api.POST('/v1/intentions/{id}/{action}', { params: { path: { id, action } } })),
    onSuccess: refresh,
  })
}

/** Asks in the member's private conversation. The answer comes back at once. */
export function useAskForUpdate() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ intentionId, objective }: { intentionId: string | null; objective?: string }) =>
      call(api.POST('/v1/agent/messages', {
        body: {
          client_id: newId(),
          body: objective ? `How is it going with “${objective}”?` : 'How is it going? What have you found out so far?',
          remember: false,
          ...(intentionId ? { about: { kind: 'intention' as const, id: intentionId } } : {}),
        },
      })),
    onSuccess: () => client.invalidateQueries({ queryKey: keys.agent }),
  })
}

/** `crypto.randomUUID` is missing on plain http, such as a phone testing over the local network. */
function newId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6]! & 0x0f) | 0x40
  bytes[8] = (bytes[8]! & 0x3f) | 0x80
  const hex = [...bytes].map((byte) => byte.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}
