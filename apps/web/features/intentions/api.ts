'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'

export type IntentionInput = Schemas['IntentionInput']
/** The contract requires both on a stored intention; the generator loses that in `allOf`. */
export type Intention = Schemas['Intention'] & Required<Pick<IntentionInput, 'category' | 'objective'>>
const stored = (request: Promise<Schemas['Intention']>) => request as Promise<Intention>
export type Term = Schemas['Term']
export type Allowance = Schemas['Allowance']
export type Category = Schemas['Catalog']['categories'][number]
export type Slot = Schemas['AvailabilitySlot']
export type Change = 'activate' | 'pause' | 'resume' | 'complete' | 'cancel'

export function useCatalog() {
  return useQuery({ queryKey: keys.catalog, queryFn: ({ signal }) => call(api.GET('/v1/catalog', { signal })), staleTime: Infinity })
}

export function useMyAgentQuery() {
  return useQuery({ queryKey: keys.agent, queryFn: ({ signal }) => call(api.GET('/v1/agent', { signal })) })
}

/** The member's own agent. `name` always reads well in a sentence, also before it has loaded. */
export function useMyAgent() {
  const { data } = useMyAgentQuery()
  return { name: data?.name || 'Your agent', avatar: data?.avatar_id, accent: data?.accent, autonomy: data?.autonomy, paused: data?.paused ?? false }
}
export type MyAgent = ReturnType<typeof useMyAgent>

export function useIntentions() {
  return useQuery({ queryKey: [...keys.intentions, 'list'], queryFn: async ({ signal }) => {
      const { items, capacity } = await call(api.GET('/v1/intentions', { signal }))
      return { items: items as Intention[], capacity }
    } })
}

export function useIntention(id: string) {
  return useQuery({
    queryKey: [...keys.intentions, id],
    queryFn: ({ signal }) => stored(call(api.GET('/v1/intentions/{id}', { params: { path: { id } }, signal }))),
  })
}

export function useIntentionHistory(id: string) {
  return useQuery({
    queryKey: [...keys.intentions, id, 'history'],
    queryFn: ({ signal }) => call(api.GET('/v1/intentions/{id}/history', { params: { path: { id } }, signal })),
  })
}

export function useDisclosurePreview(category: string) {
  return useQuery({
    queryKey: [...keys.disclosure, 'preview', category],
    queryFn: ({ signal }) => call(api.GET('/v1/disclosure/preview', { params: { query: { category } }, signal })),
  })
}

export const changeIntention = (id: string, action: Change) => stored(call(api.POST('/v1/intentions/{id}/{action}', { params: { path: { id, action } } })))

export function useChangeIntention(id: string) {
  const queries = useQueryClient()
  return useMutation({
    mutationFn: (action: Change) => changeIntention(id, action),
    onSuccess: (intention) => queries.setQueryData([...keys.intentions, id], intention),
    onSettled: () => queries.invalidateQueries({ queryKey: keys.intentions }),
  })
}

export const isLimit = (error: unknown) => isApiError(error) && error.status === 402
export const isMissing = (error: unknown) => isApiError(error) && error.status === 404
export const needsDating = (error: unknown) => isApiError(error) && error.code === 'dating_opt_in_required'

type Controls = Schemas['DiscoveryControls']
const controlsKey = [...keys.me, 'discovery-controls']

/** Social behaviour and suggestion frequency share one account-wide resource. */
export function useDiscoveryControls() {
  const queries = useQueryClient()
  const controls = useQuery({ queryKey: controlsKey, queryFn: ({ signal }) => call(api.GET('/v1/discovery-controls', { signal })) })
  const save = useMutation({
    scope: { id: 'discovery-controls' },
    mutationFn: (patch: Partial<Controls>) => call(api.PUT('/v1/discovery-controls', { body: { ...queries.getQueryData<Controls>(controlsKey)!, ...patch } })),
    onSuccess: (saved) => {
      queries.setQueryData(controlsKey, saved)
      void queries.invalidateQueries({ queryKey: keys.world })
    },
  })
  const current = controls.data && save.isPending ? { ...controls.data, ...save.variables } : controls.data
  return { controls, save, current }
}
