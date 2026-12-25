'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useSession } from '@/lib/auth/session'
import { forget, remembered, type Remembered } from './remember'

export type LinkPage = Schemas['LinkPage']
export type Invite = Schemas['Invite']
export type Sharing = Schemas['GoalSharing']

// Under the goals, so whatever refreshes a goal refreshes these too.
const inviteKey = [...keys.intentions, 'invite']
const sharingKey = (id: string) => [...keys.intentions, id, 'link']

/** What anyone with the link may read. */
export const useLinkPage = (code: string) => useQuery({
  queryKey: ['links', code],
  queryFn: ({ signal }) => call(api.GET('/v1/links/{code}', { params: { path: { code } }, signal })),
})

/** Where a signed-in member stands with the person behind the link. */
export function useRelation(code: string) {
  const { status } = useSession()
  return useQuery({
    queryKey: [...keys.intentions, 'relation', code],
    enabled: status === 'signed_in',
    queryFn: ({ signal }) => call(api.GET('/v1/links/{code}/you', { params: { path: { code } }, signal })),
  })
}

type Saved = {
  invite: Invite | null
  /** They said yes before signing in, and there was nothing left to set up. The link's own page says why. */
  missed?: Remembered
}

/**
 * The shared goal this member said yes to and has not acted on. A yes given before signing in
 * was kept on this device, and moves to the account the first time this is read.
 */
export function useInvite(enabled = true) {
  const client = useQueryClient()
  return useQuery<Saved>({
    queryKey: inviteKey,
    enabled,
    queryFn: async () => {
      const kept = remembered()
      if (!kept) return { invite: (await call(api.GET('/v1/me/invite'))).invite, missed: client.getQueryData<Saved>(inviteKey)?.missed }
      const { invite } = await call(api.PUT('/v1/me/invite', { body: { code: kept.code } })).catch((error: unknown) => {
        if (isApiError(error) && error.status === 404) return { invite: null }
        throw error
      })
      forget()
      return invite ? { invite } : { invite, missed: kept }
    },
  })
}

/** Says yes to a link while signed in. Without an invite, `you` says what is already there. */
export function useAccept() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (code: string) => call(api.PUT('/v1/me/invite', { body: { code } })),
    onSuccess: ({ invite }) => {
      client.setQueryData<Saved>(inviteKey, { invite })
      return client.invalidateQueries({ queryKey: [...keys.intentions, 'relation'] })
    },
  })
}

/** Keeps the draft and the invitation together, so it can still be sent later. */
export function usePrepare() {
  const client = useQueryClient()
  return async (intention_id: string) => {
    const { invite } = await call(api.PATCH('/v1/me/invite', { body: { intention_id } }))
    client.setQueryData<Saved>(inviteKey, { invite })
  }
}

export function useDropInvite() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: async () => {
      forget()
      await call(api.DELETE('/v1/me/invite'))
    },
    onSuccess: () => {
      client.setQueryData<Saved>(inviteKey, { invite: null })
      void client.invalidateQueries({ queryKey: keys.intentions })
    },
  })
}

/** Starts the goal and has the two agents talk. Repeating it after a lost answer is harmless. */
export const sendInvite = (intention_id: string, pause: string[] = []) =>
  call(api.POST('/v1/me/invite/send', { body: { intention_id, pause } }))

export function useSendInvite() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ id, pause }: { id: string; pause?: string[] }) => sendInvite(id, pause),
    onSuccess: (intention, { id }) => {
      client.setQueryData([...keys.intentions, id], intention)
      client.setQueryData<Saved>(inviteKey, { invite: null })
    },
    // Also after a refusal: the plan may be full by now, or the other goal may have ended.
    onSettled: () => client.invalidateQueries({ queryKey: keys.intentions }),
  })
}

export const useSharing = (id: string) => useQuery({
  queryKey: sharingKey(id),
  queryFn: ({ signal }) => call(api.GET('/v1/intentions/{id}/link', { params: { path: { id } }, signal })),
})

export function useShareGoal(id: string) {
  const client = useQueryClient()
  const keep = (sharing: Sharing) => {
    client.setQueryData(sharingKey(id), sharing)
    void client.invalidateQueries({ queryKey: keys.intentions })
  }
  const params = { path: { id } }
  return {
    save: useMutation({
      mutationFn: (body: { text: string; confirm_dating?: boolean }) => call(api.PUT('/v1/intentions/{id}/link', { params, body })),
      onSuccess: keep,
    }),
    off: useMutation({ mutationFn: () => call(api.DELETE('/v1/intentions/{id}/link', { params })), onSuccess: keep }),
  }
}
