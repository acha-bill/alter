'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import type { Answer, Feedback, Plan } from './plan'

const plansKey = (conversation: string) => [...keys.chats, conversation, 'plans'] as const

export function usePlans(conversation: string) {
  return useQuery({
    queryKey: plansKey(conversation),
    queryFn: async ({ signal }) => (await call(api.GET('/v1/conversations/{id}/activities', { params: { path: { id: conversation } }, signal }))).items,
  })
}

function useStore(conversation: string) {
  const client = useQueryClient()
  return (plan: Plan) => {
    client.setQueryData<Plan[]>(plansKey(conversation), (plans) => plans && [plan, ...plans.filter(({ id }) => id !== plan.id)])
    void client.invalidateQueries({ queryKey: plansKey(conversation) })
    void client.invalidateQueries({ queryKey: keys.connections })
  }
}

export function useProposePlan(conversation: string) {
  const store = useStore(conversation)
  return useMutation({
    mutationFn: (body: { title: string; place: string; starts_at: string }) =>
      call(api.POST('/v1/conversations/{id}/activities', { params: { path: { id: conversation } }, body })),
    onSuccess: store,
  })
}

export type Reply = { response: Answer } | { feedback: Feedback } | { cancel: true }

export function useRespond(conversation: string) {
  const store = useStore(conversation)
  return useMutation({
    mutationFn: ({ id, reply }: { id: string; reply: Reply }) => call(api.POST('/v1/activities/{id}', { params: { path: { id } }, body: reply })),
    onSuccess: store,
  })
}
