'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call } from '@/lib/api/client'
import { isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { upcoming, type Reminder } from './reminder'

/** Under `notifications`, so a reminder that has just arrived leaves the list by itself. */
const key = [...keys.notifications, 'reminders'] as const

export function useReminders() {
  return useQuery({
    queryKey: key,
    // The agent can add one, and ending contact removes some, while this is not on screen.
    refetchOnMount: 'always',
    queryFn: async ({ signal }) => (await call(api.GET('/v1/reminders', { signal }))).items,
    select: upcoming,
  })
}

export function useAddReminder() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (body: { connection_id: string; body: string; due_at: string }) => call(api.POST('/v1/reminders', { body })),
    onSuccess: (made) => {
      client.setQueryData<Reminder[]>(key, (all) => all && [made, ...all])
      void client.invalidateQueries({ queryKey: key })
    },
  })
}

export function useCancelReminder() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: async (id: string) => {
      try {
        await call(api.DELETE('/v1/reminders/{id}', { params: { path: { id } } }))
      } catch (error) {
        // Already cancelled somewhere else, which is what was asked for.
        if (!isApiError(error) || error.status !== 404) throw error
      }
    },
    onSuccess: (_, id) => {
      client.setQueryData<Reminder[]>(key, (all) => all?.filter((item) => item.id !== id))
      void client.invalidateQueries({ queryKey: key })
    },
  })
}
