'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'

export type Connection = Schemas['Connection']

export function useConnections() {
  return useQuery({ queryKey: [...keys.connections, 'list'], queryFn: ({ signal }) => call(api.GET('/v1/connections', { signal })) })
}

export function useEndContact() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => call(api.DELETE('/v1/connections/{id}', { params: { path: { id } } })),
    onSuccess: () => {
      for (const queryKey of [keys.connections, keys.chats, keys.discoveries, keys.groups, keys.me]) void client.invalidateQueries({ queryKey })
    },
  })
}

/** Names for category ids such as `shared_activities`. */
export function useCategories() {
  const catalog = useQuery({ queryKey: [...keys.catalog], staleTime: Infinity, queryFn: ({ signal }) => call(api.GET('/v1/catalog', { signal })) })
  return {
    ...catalog,
    categories: catalog.data?.categories ?? [],
    label: (id: string) => catalog.data?.categories.find((category) => category.id === id)?.label ?? words(id),
  }
}

/** A readable fallback while the catalog loads. */
export const words = (id: string) => (id.charAt(0).toUpperCase() + id.slice(1)).replaceAll('_', ' ')
