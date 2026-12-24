'use client'

import type { AuthError, SupabaseClient } from '@supabase/supabase-js'
import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Banner, Button } from '@/components'
import { authClient } from '@/lib/auth/client'
import { authMessage } from '@/lib/auth/messages'
import { useSession } from '@/lib/auth/session'

type Problems = Record<string, string | undefined>

/** Shared submit handling: check, call Supabase, and put focus on the first thing to fix. */
export function useAuthForm(check: () => Problems, send: (client: SupabaseClient) => Promise<{ error: AuthError | null }>, onDone: () => void) {
  const [problems, setProblems] = useState<Problems>({})
  const [failure, setFailure] = useState<{ code?: string; message: string }>()
  const [busy, setBusy] = useState(false)
  const form = useRef<HTMLFormElement>(null)

  useEffect(() => {
    if (Object.values(problems).some(Boolean)) form.current?.querySelector<HTMLElement>('[aria-invalid=true]')?.focus()
  }, [problems])

  async function onSubmit(event: FormEvent) {
    event.preventDefault()
    if (busy) return
    const found = check()
    setProblems(found)
    setFailure(undefined)
    if (Object.values(found).some(Boolean)) return
    setBusy(true)
    try {
      const { error } = await send(await authClient())
      if (!error) return onDone()
      setFailure({ code: error.code, message: authMessage(error) })
    } catch {
      setFailure({ message: 'We could not reach Say Hi For Me. Check your connection and try again.' })
    } finally {
      setBusy(false)
    }
  }
  return { form, problems, failure, busy, onSubmit }
}

type AuthFormProps = {
  state: Omit<ReturnType<typeof useAuthForm>, 'form'>
  formRef: ReturnType<typeof useAuthForm>['form']
  submit: string
  busyLabel: string
  /** What happens after the tap. */
  next: ReactNode
  failureAction?: ReactNode
  children: ReactNode
}

export function AuthForm({ state, formRef, submit, busyLabel, next, failureAction, children }: AuthFormProps) {
  return (
    // POST, so a submit before scripts load can never put a password in the address bar.
    <form ref={formRef} method="post" noValidate onSubmit={(event) => void state.onSubmit(event)} className="space-y-5">
      {state.failure && <Banner tone="problem" action={failureAction}>{state.failure.message}</Banner>}
      {children}
      <Button type="submit" size="lg" block busy={state.busy} busyLabel={busyLabel} next={next}>{submit}</Button>
    </form>
  )
}

/** Someone who is already signed in has no use for a sign-in form. */
export function useLeaveWhenSignedIn(to: string) {
  const { status } = useSession()
  const router = useRouter()
  useEffect(() => {
    if (status === 'signed_in') router.replace(to)
  }, [status, router, to])
}

const EMAIL_KEY = 'alter.pending-email'

/** Carries the address to the next page without putting it in the URL. */
export const pendingEmail = {
  save: (email: string) => window.sessionStorage.setItem(EMAIL_KEY, email),
  read: () => window.sessionStorage.getItem(EMAIL_KEY) ?? '',
}
