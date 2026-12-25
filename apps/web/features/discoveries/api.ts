'use client'

import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type InfiniteData } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'

export type Summary = Schemas['DiscoverySummary']
export type Discovery = Schemas['Discovery']
export type Person = Schemas['Person']
export type View = 'new' | 'incoming' | 'saved' | 'history'
export type Action = 'save' | 'unsave' | 'pass' | 'undo_pass' | 'accept' | 'withdraw'

const load = (view: View, cursor: string | undefined, signal: AbortSignal) => call(api.GET('/v1/discoveries', { params: { query: { view, cursor } }, signal }))
type Page = Awaited<ReturnType<typeof load>>

/** The best supported people come first on each page. A page never changes when an older one loads. */
export function useDiscoveries(view: View) {
  const queries = useQueryClient()
  const query = useInfiniteQuery({
    queryKey: [...keys.discoveries, 'list', view],
    queryFn: ({ pageParam, signal }) => load(view, pageParam, signal),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  })
  // Every page carries the counts of all tabs, so they stay put while another tab loads.
  const latest =
    query.data?.pages[0] ??
    queries
      .getQueryCache()
      .findAll({ queryKey: [...keys.discoveries, 'list'] })
      .sort((a, b) => b.state.dataUpdatedAt - a.state.dataUpdatedAt)
      .map((entry) => (entry.state.data as InfiniteData<Page> | undefined)?.pages[0])
      .find(Boolean)
  return { ...query, items: query.data?.pages.flatMap((page) => (view === 'new' || view === 'incoming' ? page.items.toSorted(byPromise) : page.items)), counts: latest?.counts }
}

const fitShare = ({ checks }: Summary) => (checks.length ? checks.filter(({ state }) => state === 'met').length / checks.length : 0)

/** People who wait for this member's decision: unread first, then what they asked for, then the best supported. */
export function byPromise(a: Summary, b: Summary): number {
  const rank = (item: Summary) => [item.status === 'new', item.kind === 'intentional', fitShare(item)].map(Number)
  const [x, y] = [rank(a), rank(b)]
  for (let i = 0; i < x.length; i++) if (x[i] !== y[i]) return y[i]! - x[i]!
  return b.created_at.localeCompare(a.created_at)
}

/** Reading a list never marks anyone as seen. Only opening an introduction does. */
export function useWaiting(): { people: Summary[]; more: boolean } {
  const mine = useDiscoveries('new')
  const theirs = useDiscoveries('incoming')
  const people = [...(mine.items ?? []), ...(theirs.items ?? [])].filter(({ status }) => status === 'new' || status === 'seen').sort(byPromise)
  return { people, more: mine.hasNextPage || theirs.hasNextPage }
}

export function useDiscovery(id: string) {
  return useQuery({
    queryKey: [...keys.discoveries, id],
    queryFn: ({ signal }) => call(api.GET('/v1/discoveries/{id}', { params: { path: { id } }, signal })),
  })
}

function useKeep(id: string) {
  const queries = useQueryClient()
  return {
    keep: (discovery: Discovery) => queries.setQueryData([...keys.discoveries, id], discovery),
    refresh: () => {
      void queries.invalidateQueries({ queryKey: keys.me })
      return queries.invalidateQueries({ queryKey: keys.discoveries })
    },
  }
}

export function useAct(id: string) {
  const { keep, refresh } = useKeep(id)
  return useMutation({
    mutationFn: (action: Action) => call(api.POST('/v1/discoveries/{id}/{action}', { params: { path: { id, action } } })),
    onSuccess: keep,
    // A refusal usually means the other side moved on, so read the current state either way.
    onSettled: refresh,
  })
}

export function useAsk(id: string) {
  const { keep, refresh } = useKeep(id)
  const queries = useQueryClient()
  return useMutation({
    mutationFn: (question: string) => call(api.POST('/v1/discoveries/{id}/questions', { params: { path: { id } }, body: { question } })),
    onSuccess: keep,
    onSettled: () => {
      void queries.invalidateQueries({ queryKey: keys.billing })
      return refresh()
    },
  })
}

/** How many questions are left this month. The page works without it. */
export function useQuestionsLeft() {
  const { data } = useQuery({ queryKey: keys.billing, queryFn: ({ signal }) => call(api.GET('/v1/billing', { signal })) })
  return data?.usage.investigations
}
