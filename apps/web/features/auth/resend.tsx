'use client'

import { useEffect, useState } from 'react'
import { Button, useToast } from '@/components'
import { authClient } from '@/lib/auth/client'
import { authMessage } from '@/lib/auth/messages'

const WAIT_SECONDS = 60

export const confirmUrl = (flow: 'signup' | 'recovery') => `${window.location.origin}/auth/confirm?flow=${flow}`

export async function sendConfirmation(email: string) {
  const client = await authClient()
  const { error } = await client.auth.resend({ type: 'signup', email, options: { emailRedirectTo: confirmUrl('signup') } })
  if (error) throw new Error(authMessage(error))
}

/** `sent` starts the wait at once because an email has just gone out. */
export function ResendButton({ email, sent = false }: { email: string; sent?: boolean }) {
  const toast = useToast()
  const [left, setLeft] = useState(sent ? WAIT_SECONDS : 0)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!left) return
    const timer = setTimeout(() => setLeft(left - 1), 1000)
    return () => clearTimeout(timer)
  }, [left])

  async function resend() {
    setBusy(true)
    try {
      await sendConfirmation(email)
      toast({ message: 'A new link is on its way. Only the newest one works.' })
      setLeft(WAIT_SECONDS)
    } catch (error) {
      toast({ tone: 'problem', message: error instanceof Error ? error.message : authMessage(new Error()) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <Button variant="secondary" icon="mail" busy={busy} busyLabel="Sending" disabled={left > 0} onClick={() => void resend()}>
      {left ? `Send another in ${left} s` : 'Send a new link'}
    </Button>
  )
}
