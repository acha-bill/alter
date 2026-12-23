'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import type { Memory, MemoryCategory, Visibility } from './copy'

type List = { items: Memory[] }

export const useMemories = () => useQuery({ queryKey: keys.memories, queryFn: ({ signal }) => call(api.GET('/v1/memories', { signal })) })

export type MemoryChange = { body?: string; visibility?: Visibility; confirm?: boolean }

export const changeMemory = (id: string, change: MemoryChange) => call(api.PATCH('/v1/memories/{id}', { params: { path: { id } }, body: change }))
export const addMemory = (category: MemoryCategory, body: string, visibility?: Visibility) =>
  call(api.POST('/v1/memories', { body: { category, body, ...(visibility && { visibility }) } }))
export const removeMemory = (id: string) => call(api.DELETE('/v1/memories/{id}', { params: { path: { id } } }))

/** Changes show at once from the saved answer; everything that depends on memories is read again. */
export function useMemoryActions() {
  const client = useQueryClient()
  // Not waited for: the saved answer is already on the screen.
  const after = () => {
    for (const queryKey of [keys.memories, keys.disclosure]) void client.invalidateQueries({ queryKey })
  }
  const put = (memory: Memory) => client.setQueryData<List>(keys.memories, (list) => list && { items: list.items.map((item) => (item.id === memory.id ? memory : item)) })
  return {
    change: useMutation({
      mutationFn: ({ id, ...change }: MemoryChange & { id: string }) => changeMemory(id, change),
      onSuccess: (memory) => {
        put(memory)
        after()
      },
    }),
    add: useMutation({
      mutationFn: ({ category, body, visibility }: { category: MemoryCategory; body: string; visibility?: Visibility }) => addMemory(category, body, visibility),
      onSuccess: (memory) => {
        client.setQueryData<List>(keys.memories, (list) => list && { items: [memory, ...list.items.filter(({ id }) => id !== memory.id)] })
        after()
      },
    }),
    remove: useMutation({
      mutationFn: (id: string) => removeMemory(id),
      onSuccess: (_, id) => {
        client.setQueryData<List>(keys.memories, (list) => list && { items: list.items.filter((item) => item.id !== id) })
        after()
      },
    }),
  }
}
