'use client'

import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useCallback, useState } from 'react'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useRealtimeStatus } from '@/lib/realtime/provider'
import { merge, stillSending, type History, type Outgoing } from './messages'

export type Conversation = Schemas['Conversation']

const PAGE = 40
const CATCH_UP = 100
/** Beyond this many missed pages it is quicker to start again from the newest message. */
const CATCH_UP_PAGES = 5

const listKey = [...keys.chats, 'list'] as const
const chatKey = (id: string) => [...keys.chats, id] as const
const historyKey = (id: string) => [...keys.chats, id, 'messages'] as const
/** Outside `keys.chats`, so realtime events never touch what has not been sent yet. */
const outboxKey = (id: string) => ['outbox', id] as const
const draftKey = (id: string) => ['draft', id] as const

/** Events are the fast path. While they are not arriving, ask now and then. */
const usePolling = () => (useRealtimeStatus() === 'live' ? false : 15_000)

export function useConversations() {
  return useQuery({ queryKey: listKey, refetchInterval: usePolling(), queryFn: async ({ signal }) => (await call(api.GET('/v1/conversations', { signal }))).items })
}

export function useConversation(id: string) {
  const client = useQueryClient()
  return useQuery<Conversation>({
    queryKey: chatKey(id),
    refetchInterval: usePolling(),
    refetchOnMount: 'always',
    placeholderData: () => client.getQueryData<Conversation[]>(listKey)?.find((chat) => chat.id === id),
    queryFn: ({ signal }) => call(api.GET('/v1/conversations/{id}', { params: { path: { id } }, signal })),
  })
}

export function useUpdateConversation(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (body: { last_read_seq?: number; agent_access?: boolean }) => call(api.PATCH('/v1/conversations/{id}', { params: { path: { id } }, body })),
    onSuccess: (chat) => {
      client.setQueryData<Conversation>(chatKey(id), chat)
      client.setQueryData<Conversation[]>(listKey, (chats) => chats?.map((item) => (item.id === id ? chat : item)))
      void client.invalidateQueries({ queryKey: keys.me })
    },
  })
}

const page = (id: string, query: { before?: number; after?: number; limit: number }, signal?: AbortSignal) =>
  call(api.GET('/v1/conversations/{id}/messages', { params: { path: { id }, query }, signal }))

/**
 * Reads the newest messages once. Every later run, whether after an event, a reconnect
 * or coming back to the page, asks only for what came after the last message it read.
 */
async function readHistory(client: QueryClient, id: string, signal: AbortSignal): Promise<History> {
  const known = client.getQueryData<History>(historyKey(id))
  let after = known?.read
  if (known && after) {
    const missed: History['items'] = []
    for (let i = 0; i < CATCH_UP_PAGES; i++) {
      const next = await page(id, { after, limit: CATCH_UP }, signal)
      missed.push(...next.items)
      after = next.items.at(-1)?.seq ?? after
      if (!next.has_more) {
        // Older pages or a sent message may have been added while this was loading.
        const latest = client.getQueryData<History>(historyKey(id)) ?? known
        return { items: merge(latest.items, missed), more: latest.more, read: after }
      }
    }
  }
  const newest = await page(id, { limit: PAGE }, signal)
  return { items: newest.items, more: newest.has_more, read: newest.items.at(-1)?.seq ?? 0 }
}

export function useHistory(id: string) {
  const client = useQueryClient()
  const history = useQuery({
    queryKey: historyKey(id),
    refetchInterval: usePolling(),
    refetchOnMount: 'always',
    queryFn: ({ signal }) => readHistory(client, id, signal),
  })
  const [older, setOlder] = useState<'idle' | 'loading' | 'failed'>('idle')

  const loadOlder = useCallback(async () => {
    const first = client.getQueryData<History>(historyKey(id))?.items[0]?.seq
    if (first === undefined) return
    setOlder('loading')
    try {
      const earlier = await page(id, { before: first, limit: PAGE })
      client.setQueryData<History>(historyKey(id), (now) => now && { ...now, items: merge(earlier.items, now.items), more: earlier.has_more })
      setOlder('idle')
    } catch {
      setOlder('failed')
    }
  }, [client, id])

  return { ...history, older, loadOlder }
}

const nothing: Outgoing[] = []

/** One at a time for each conversation, so messages arrive in the order they were written. */
const queues = new Map<string, Promise<void>>()

/** Messages that are on their way or failed. They outlive the page but not signing out. */
export function useOutbox(id: string) {
  const client = useQueryClient()
  const { data = nothing } = useQuery({ queryKey: outboxKey(id), queryFn: () => nothing, enabled: false, initialData: nothing, staleTime: Infinity, gcTime: Infinity })

  const change = useCallback((next: (all: Outgoing[]) => Outgoing[]) => {
    const history = client.getQueryData<History>(historyKey(id))
    client.setQueryData<Outgoing[]>(outboxKey(id), (all = []) => next(stillSending(all, history?.items ?? [])))
  }, [client, id])

  const deliver = useCallback((message: Outgoing) => {
    const run = async () => {
      try {
        const sent = await call(api.POST('/v1/conversations/{id}/messages', { params: { path: { id } }, body: { client_id: message.client_id, body: message.body } }))
        client.setQueryData<History>(historyKey(id), (history) => history && { ...history, items: merge(history.items, [sent]) })
        change((all) => all.filter(({ client_id }) => client_id !== message.client_id))
        void client.invalidateQueries({ queryKey: listKey })
      } catch (error) {
        const canRetry = !isApiError(error) || error.retryable
        change((all) => all.map((item) => (item.client_id === message.client_id ? { ...item, state: 'failed', canRetry, problem: errorMessage(error) } : item)))
        // Most likely the chat has just closed, so show that too.
        if (!canRetry) void client.invalidateQueries({ queryKey: chatKey(id), exact: true })
      }
    }
    queues.set(id, (queues.get(id) ?? Promise.resolve()).then(run))
  }, [change, client, id])

  const send = useCallback((body: string) => {
    const message: Outgoing = { client_id: crypto.randomUUID(), body, created_at: new Date().toISOString(), state: 'sending' }
    change((all) => [...all, message])
    deliver(message)
  }, [change, deliver])

  /** Uses the same client id, so a message that did arrive after all is not sent twice. */
  const retry = useCallback((message: Outgoing) => {
    change((all) => all.map((item) => (item.client_id === message.client_id ? { ...item, state: 'sending', problem: undefined } : item)))
    deliver(message)
  }, [change, deliver])

  const discard = useCallback((message: Outgoing) => change((all) => all.filter(({ client_id }) => client_id !== message.client_id)), [change])

  return { outgoing: data, send, retry, discard }
}

/** Text being written, kept while moving between pages. Never leaves this tab. */
export function useDraft(id: string) {
  const client = useQueryClient()
  const [held, setHeld] = useState(() => ({ id, text: client.getQueryData<string>(draftKey(id)) ?? '' }))
  if (held.id !== id) setHeld({ id, text: client.getQueryData<string>(draftKey(id)) ?? '' })
  // The field has to change in the same step as the typing. The cache tells its readers a moment
  // later, and by then React has put the old text back and moved the cursor to the end.
  const set = useCallback((text: string) => {
    setHeld({ id, text })
    client.setQueryDefaults(draftKey(id), { gcTime: Infinity })
    client.setQueryData(draftKey(id), text)
  }, [client, id])
  return [held.id === id ? held.text : '', set] as const
}

/** Drops what this device remembers of a conversation the member no longer belongs to. */
export function forgetConversation(client: QueryClient, id: string) {
  client.removeQueries({ queryKey: chatKey(id) })
  client.removeQueries({ queryKey: outboxKey(id) })
  client.removeQueries({ queryKey: draftKey(id) })
}
