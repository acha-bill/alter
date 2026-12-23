'use client'

import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'

const listKey = [...keys.groups, 'list'] as const
const groupKey = (id: string) => [...keys.groups, id] as const

export function useGroups() {
  return useQuery({ queryKey: listKey, queryFn: async ({ signal }) => (await call(api.GET('/v1/groups', { signal }))).items })
}

export function useGroup(id: string) {
  return useQuery({ queryKey: groupKey(id), queryFn: ({ signal }) => call(api.GET('/v1/groups/{id}', { params: { path: { id } }, signal })) })
}

function changed(client: QueryClient, group: Schemas['Group']) {
  client.setQueryData(groupKey(group.id), group)
  for (const queryKey of [listKey, keys.chats, keys.me]) void client.invalidateQueries({ queryKey })
}

export function useCreateGroup() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (body: { name: string; purpose: string; category: string; cadence: Schemas['Group']['cadence']; target_size: number; invite_connection_ids: string[] }) => call(api.POST('/v1/groups', { body })),
    onSuccess: (group) => changed(client, group),
  })
}

export function useInvite(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (connection_ids: string[]) => call(api.POST('/v1/groups/{id}/invitations', { params: { path: { id } }, body: { connection_ids } })),
    onSuccess: (group) => changed(client, group),
  })
}

export function useGroupAction(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (action: 'join' | 'decline' | 'leave' | 'close') => call(api.POST('/v1/groups/{id}/{action}', { params: { path: { id, action } } })),
    onSuccess: (group) => changed(client, group),
    // Somebody else may have closed or filled the group a moment ago.
    onError: () => void client.invalidateQueries({ queryKey: groupKey(id) }),
  })
}
