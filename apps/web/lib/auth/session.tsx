'use client'

import { disablePush, pushAccountChanged } from '@/lib/push'
import type { Session } from '@supabase/supabase-js'
import { useQueryClient } from '@tanstack/react-query'
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { authClient, clearStoredSession } from './client'

type State =
  | { status: 'loading'; session: null }
  | { status: 'signed_out'; session: null }
  | { status: 'signed_in'; session: Session }
  /** /config.json could not be read, so nobody can sign in yet. */
  | { status: 'unavailable'; session: null }

type Value = State & { retry: () => void; signOut: () => Promise<void> }

let signOutRequested = false

/** True after the member pressed Sign out, false when the session ended by itself. */
export const wasSignOutRequested = () => signOutRequested

const SessionContext = createContext<Value | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  const queries = useQueryClient()
  const [state, setState] = useState<State>({ status: 'loading', session: null })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let active = true
    let stop: (() => void) | undefined
    let member: string | undefined
    authClient()
      .then((client) => {
        if (!active) return
        // Fires at once with the stored session, then on every change in any tab.
        const { data } = client.auth.onAuthStateChange((_event, session) => {
          // One member's data must never be shown to the next one on a shared device.
          if (member && member !== session?.user.id) queries.clear()
          member = session?.user.id
          pushAccountChanged(member)
          if (session) signOutRequested = false
          setState(session ? { status: 'signed_in', session } : { status: 'signed_out', session: null })
        })
        stop = () => data.subscription.unsubscribe()
      })
      .catch(() => {
        if (active) setState({ status: 'unavailable', session: null })
      })
    return () => {
      active = false
      stop?.()
    }
  }, [attempt, queries])

  const retry = useCallback(() => {
    setState({ status: 'loading', session: null })
    setAttempt((n) => n + 1)
  }, [])

  const signOut = useCallback(async () => {
    signOutRequested = true
    await disablePush().catch(() => undefined)
    const client = await authClient()
    const { error } = await client.auth.signOut({ scope: 'local' })
    // With no connection the server cannot be told, but this device must still forget the session.
    if (error) {
      await clearStoredSession()
      setState({ status: 'signed_out', session: null })
    }
    queries.clear()
  }, [queries])

  const value = useMemo<Value>(() => ({ ...state, retry, signOut }), [state, retry, signOut])
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

export function useSession(): Value {
  const value = useContext(SessionContext)
  if (!value) throw new Error('useSession needs SessionProvider')
  return value
}
