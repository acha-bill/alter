'use client'

import { useInfiniteQuery, useMutation, useQueryClient, type InfiniteData } from '@tanstack/react-query'
import { useState } from 'react'
import { api, call } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import type { AgentMessagePage } from './data'
import { useDraft } from './draft'
import { arrived, newId, withReply, type About, type Outgoing } from './messages'

const queryKey = [...keys.agent, 'messages']
type Pages = InfiniteData<AgentMessagePage, string | undefined>

/** The private conversation: what is saved, and the one message that may be on its way. */
export function useConversation(agentId: string) {
  const client = useQueryClient()
  const history = useInfiniteQuery({
    queryKey,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) => call(api.GET('/v1/agent/messages', { params: { query: { cursor: pageParam, limit: 30 } }, signal })),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  })
  const [held, setHeld] = useDraft<Outgoing>(`${agentId}.sending`)
  const [text, setText] = useDraft<string>(`${agentId}.message`)
  const [offRecord, setOffRecord] = useDraft<boolean>(`${agentId}.offRecord`)
  /** The reply that has just come in, so it can appear as if spoken. */
  const [fresh, setFresh] = useState<string>()
  const newest = history.data?.pages.flatMap(({ items }) => items) ?? []

  const post = useMutation({
    mutationFn: ({ client_id, body, remember, about }: Outgoing) => call(api.POST('/v1/agent/messages', { body: { client_id, body, remember, ...(about && { about }) } })),
    onSuccess: ({ message, reply, usage }) => {
      setFresh(reply.id)
      client.setQueryData<Pages>(queryKey, (data) => data && { ...data, pages: withReply(data.pages, message, reply, usage) })
      setHeld(null)
      // The agent may have saved a memory, drafted a search or paused itself.
      for (const key of [keys.memories, keys.intentions, keys.world, keys.disclosure]) void client.invalidateQueries({ queryKey: key })
      void client.invalidateQueries({ queryKey: keys.agent, exact: true })
    },
    onError: (error, sent) => {
      if (isApiError(error) && error.status === 402) {
        // Nothing was sent. The words go back to the field, and the page shows when more are allowed.
        setHeld(null)
        setText(sent.body)
        setOffRecord(!sent.remember || null)
        void client.invalidateQueries({ queryKey })
      } else setHeld({ ...sent, problem: errorMessage(error) })
    },
  })

  const outgoing = held && !arrived(held, newest) ? held : null
  const deliver = (message: Outgoing) => {
    const clean = { ...message, problem: undefined }
    setHeld(clean)
    post.mutate(clean)
  }
  return {
    history,
    /** Oldest first. */
    messages: newest.toReversed(),
    usage: history.data?.pages[0]?.usage,
    outgoing,
    waiting: post.isPending,
    fresh,
    text: text ?? '',
    setText: (value: string) => setText(value || null),
    offRecord: offRecord ?? false,
    setOffRecord,
    send: (body: string, about?: About) => {
      deliver({ client_id: newId(), body, remember: !offRecord, about, after: newest[0]?.id ?? null })
      setOffRecord(null)
    },
    retry: () => outgoing && deliver(outgoing),
    /** Puts an undelivered message back in the field. */
    takeBack: () => {
      if (outgoing) {
        setText(outgoing.body)
        setOffRecord(!outgoing.remember || null)
      }
      setHeld(null)
      post.reset()
    },
    clear: async () => {
      await call(api.DELETE('/v1/agent/messages'))
      setHeld(null)
      await client.invalidateQueries({ queryKey })
    },
  }
}
export type Conversation = ReturnType<typeof useConversation>
