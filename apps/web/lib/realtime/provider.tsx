'use client'

import { useQueryClient } from '@tanstack/react-query'
import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { keys, refreshAfter, type RealtimeType } from '@/lib/api/keys'
import { accessToken, refreshAccessToken } from '@/lib/auth/client'
import { useSession } from '@/lib/auth/session'
import { connectRealtime, type RealtimeEvent, type RealtimeStatus } from './connection'

type Listener = (payload: RealtimeEvent['payload']) => void
type Value = { status: RealtimeStatus; subscribe: (type: RealtimeType, listener: Listener) => () => void }

const RealtimeContext = createContext<Value | null>(null)

/** Keeps one connection open for a signed-in member and refreshes queries as events arrive. */
export function RealtimeProvider({ children }: { children: ReactNode }) {
  const queries = useQueryClient()
  const token = useSession().session?.access_token
  const live = useRef<ReturnType<typeof connectRealtime>>(undefined)
  const listeners = useRef(new Map<RealtimeType, Set<Listener>>())
  const [status, setStatus] = useState<RealtimeStatus>('connecting')

  useEffect(() => {
    const connection = connectRealtime({
      url: `${window.location.protocol === 'https:' ? 'wss' : 'ws'}://${window.location.host}/v1/realtime`,
      token: accessToken,
      refresh: refreshAccessToken,
      onStatus: setStatus,
      onCatchUp: () => void queries.invalidateQueries(),
      // Reading the profile again shows the reason.
      onInactive: () => void queries.resetQueries({ queryKey: keys.me }),
      onEvent: (event) => {
        refreshAfter(queries, event.type)
        listeners.current.get(event.type)?.forEach((listener) => listener(event.payload))
      },
    })
    live.current = connection
    const wake = () => {
      if (document.visibilityState === 'visible') connection.wake()
    }
    window.addEventListener('online', wake)
    document.addEventListener('visibilitychange', wake)
    return () => {
      window.removeEventListener('online', wake)
      document.removeEventListener('visibilitychange', wake)
      connection.close()
    }
  }, [queries])

  useEffect(() => {
    if (token) live.current?.renew(token)
  }, [token])

  const value = useMemo<Value>(
    () => ({
      status,
      subscribe(type, listener) {
        const set = listeners.current.get(type) ?? new Set<Listener>()
        listeners.current.set(type, set.add(listener))
        return () => void set.delete(listener)
      },
    }),
    [status],
  )
  return <RealtimeContext.Provider value={value}>{children}</RealtimeContext.Provider>
}

export function useRealtimeStatus(): RealtimeStatus {
  return useContext(RealtimeContext)?.status ?? 'closed'
}

/**
 * Runs `listener` for one event type. Queries that start with a key from lib/api/keys
 * refetch on their own; use this only for effects such as moving the agent on the map.
 */
export function useRealtimeEvent(type: RealtimeType, listener: Listener) {
  const subscribe = useContext(RealtimeContext)?.subscribe
  const latest = useRef(listener)
  useEffect(() => {
    latest.current = listener
  })
  useEffect(() => subscribe?.(type, (payload) => latest.current(payload)), [subscribe, type])
}
