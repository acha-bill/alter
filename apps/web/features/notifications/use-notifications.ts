'use client'

import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'

export function useNotifications() {
  return useInfiniteQuery({
    queryKey: [...keys.notifications, 'list'],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) => call(api.GET('/v1/notifications', { params: { query: { cursor: pageParam, limit: 30 } }, signal })),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  })
}

export function useMarkRead() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (body: { ids?: string[]; all?: boolean }) => call(api.POST('/v1/notifications/read', { body })),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: [...keys.notifications, 'list'] })
      void client.invalidateQueries({ queryKey: keys.me })
    },
  })
}
