'use client'

import { usePathname, useRouter } from 'next/navigation'
import { useEffect, useRef, type ReactNode } from 'react'
import { ErrorState, Loading } from '@/components'
import { isApiError } from '@/lib/api/errors'
import { useSession, wasSignOutRequested } from '@/lib/auth/session'
import { useMe } from '@/lib/me'
import { SignOutButton } from '@/features/auth/sign-out'
import { redirectFor } from './onboarding-route'

/**
 * Renders its children only for a signed-in member who is on the right side of
 * onboarding. This is for clarity, not security: the API checks every request.
 */
export function MemberGuard({ children }: { children: ReactNode }) {
  const { status, retry } = useSession()
  const router = useRouter()
  const path = usePathname()
  const me = useMe()
  const wasIn = useRef(false)
  const redirect = status === 'signed_in' && me.data ? redirectFor(path, me.data.onboarding_step) : null

  useEffect(() => {
    if (status === 'signed_in') wasIn.current = true
    if (status !== 'signed_out') return
    if (wasIn.current && wasSignOutRequested()) return router.replace('/sign-in?reason=signed-out')
    const query = new URLSearchParams({ next: path + window.location.search })
    if (wasIn.current) query.set('reason', 'ended')
    router.replace(`/sign-in?${query}`)
  }, [status, router, path])

  useEffect(() => {
    if (redirect) router.replace(redirect)
  }, [redirect, router])

  if (status === 'unavailable') return <Centre><ErrorState title="Say Hi For Me did not start" onRetry={retry} /></Centre>
  if (me.isError && !me.data) {
    return (
      <Centre>
        <ErrorState error={me.error} onRetry={() => void me.refetch()} />
        {isApiError(me.error) && !me.error.retryable && <div className="flex justify-center"><SignOutButton /></div>}
      </Centre>
    )
  }
  if (!me.data || redirect || status !== 'signed_in') return <Centre><Loading label="Opening Say Hi For Me" /></Centre>
  return children
}

function Centre({ children }: { children: ReactNode }) {
  return <main className="grid min-h-dvh place-content-center px-5">{children}</main>
}
