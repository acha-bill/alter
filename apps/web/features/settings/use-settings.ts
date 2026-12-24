'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import { loadConfig } from '@/lib/config'

export type Preferences = Schemas['NotificationPreferences']

export function useUpdateMe() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (body: Schemas['MeUpdate']) => call(api.PATCH('/v1/me', { body })),
    onSuccess: (me, sent) => {
      client.setQueryData(keys.me, me)
      if (sent.area_label !== undefined) void client.invalidateQueries({ queryKey: keys.memories })
      // Discoverability changes what the agent may do elsewhere.
      if (sent.discoverable === undefined) return
      for (const queryKey of [keys.intentions, keys.discoveries, keys.world]) void client.invalidateQueries({ queryKey })
    },
  })
}

const preferencesKey = [...keys.notifications, 'preferences'] as const

/** Only offer delivery channels supported by this installation. */
export function useNotificationOptions() {
  const { data } = useQuery({ queryKey: keys.config, queryFn: loadConfig, staleTime: Infinity })
  return { email: data?.email_enabled === true, billing: data?.billing_enabled === true }
}

export function usePreferences() {
  return useQuery({ queryKey: preferencesKey, queryFn: ({ signal }) => call(api.GET('/v1/notifications/preferences', { signal })) })
}

/** The API replaces all preferences at once, so a change is always merged into the newest copy. */
export function useSavePreferences() {
  const client = useQueryClient()
  return useMutation({
    scope: { id: 'notification-preferences' },
    mutationFn: (change: Partial<Preferences>) => call(api.PUT('/v1/notifications/preferences', { body: { ...client.getQueryData<Preferences>(preferencesKey)!, ...change } })),
    onSuccess: (saved) => client.setQueryData(preferencesKey, saved),
  })
}

const blocksKey = ['blocks'] as const

export function useBlocks() {
  return useQuery({ queryKey: blocksKey, queryFn: async ({ signal }) => (await call(api.GET('/v1/blocks', { signal }))).items })
}

export function useUnblock() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => call(api.DELETE('/v1/blocks/{id}', { params: { path: { id } } })),
    onSuccess: () => client.invalidateQueries({ queryKey: blocksKey }),
  })
}
