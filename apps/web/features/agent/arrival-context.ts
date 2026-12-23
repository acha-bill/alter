'use client'

import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { landmark } from '@/features/world/copy'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import { orNull, useCatalog, type Catalog } from './data'
import type { About } from './messages'

/** What the member came here about, and words to start from. */
export type Context = { key: string; note: string; draft: string }

/** A place on the island, with an example of what is looked for there. Home and unknown places have none. */
export function placeContext(id: string | null, catalog: Catalog, agent: string): Context | undefined {
  const place = catalog.districts.find((district) => district.id === id)
  if (!place || !id || id === 'home') return undefined
  const site = landmark(id)
  if (!site?.example) return undefined
  return { key: `district/${id}`, note: `You picked ${site.name}. Edit this example or tell ${agent} who you’d like to meet.`, draft: site.example }
}

/**
 * Reads `?intention=` and `?district=`, used by links from the World and the searches.
 * Puts a draft in the field unless something is already written there. Never sends
 * anything. Ids that are unknown, or somebody else's, are ignored.
 */
export function useArrivalContext(params: URLSearchParams, agent: string, text: string, setText: (text: string) => void): { context?: Context; about?: About } {
  const { data: catalog } = useCatalog()
  const id = params.get('intention')
  const valid = id !== null && /^[0-9a-f-]{36}$/i.test(id)
  const { data: intention, isPending } = useQuery({
    queryKey: [...keys.intentions, id],
    enabled: valid,
    queryFn: ({ signal }) => orNull(call(api.GET('/v1/intentions/{id}', { params: { path: { id: id! } }, signal }))),
  })
  const context: Context | undefined = id !== null
    ? intention ? { key: `intention/${id}`, note: `Your next message is about “${intention.objective}”.`, draft: `How is it going with “${intention.objective}”?` } : undefined
    : catalog && placeContext(params.get('district'), catalog, agent)

  const offered = useRef<string>(undefined)
  useEffect(() => {
    if (!context || offered.current === context.key) return
    offered.current = context.key
    if (!text.trim()) setText(context.draft)
  })
  // Someone may write and send before the search has loaded. It is still about that search.
  return { context, about: valid && (intention || isPending) ? { kind: 'intention', id } : undefined }
}
