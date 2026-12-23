'use client'

import { useQuery } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'

export type Agent = Schemas['Agent']
export type AgentInput = Schemas['AgentInput']
export type Personality = Schemas['Personality']
export type Catalog = Schemas['Catalog']
export type AgentMessage = Schemas['AgentMessage']
export type AgentMessagePage = Schemas['AgentMessagePage']
export type Allowance = Schemas['Allowance']

/** A 404 means "not made yet", which is an ordinary state during onboarding. */
export async function orNull<T>(request: Promise<T>): Promise<T | null> {
  try {
    return await request
  } catch (error) {
    if (isApiError(error) && error.status === 404) return null
    throw error
  }
}

export const useCatalog = () =>
  useQuery({ queryKey: keys.catalog, queryFn: ({ signal }) => call(api.GET('/v1/catalog', { signal })), staleTime: Infinity })

/** The member's agent, or null before they have made one. */
export const useAgent = () => useQuery({ queryKey: keys.agent, queryFn: ({ signal }) => orNull(call(api.GET('/v1/agent', { signal }))) })

/** The member's result, or null before they have finished the check. */
export const usePersonality = () =>
  useQuery({ queryKey: keys.personality, queryFn: ({ signal }) => orNull(call(api.GET('/v1/personality', { signal }))) })
