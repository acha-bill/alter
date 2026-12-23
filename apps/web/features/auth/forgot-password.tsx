'use client'

import Link from 'next/link'
import { useState } from 'react'
import { Button, TextField } from '@/components'
import { DevelopmentInbox } from './check-email'
import { AuthForm, useAuthForm } from './form'
import { AuthFrame } from './frame'
import { confirmUrl } from './resend'
import { emailProblem } from './validate'

export function ForgotPassword() {
  const [email, setEmail] = useState('')
  const [sentTo, setSentTo] = useState('')
  const { form, ...state } = useAuthForm(
    () => ({ email: emailProblem(email) }),
    (client) => client.auth.resetPasswordForEmail(email.trim(), { redirectTo: confirmUrl('recovery') }),
    () => setSentTo(email.trim()),
  )
  if (sentTo) {
    return (
      <AuthFrame title="Check your email" says="Open the link and choose a new password. Nothing has changed until you do.">
        <p role="status">If <strong className="break-all">{sentTo}</strong> has an account, a reset link is on its way. It works once and expires after an hour.</p>
        <DevelopmentInbox />
        <div className="mt-6 flex flex-wrap items-center gap-x-5 gap-y-2">
          <Button variant="secondary" onClick={() => setSentTo('')}>Use another address</Button>
          <Link href="/sign-in" className="link inline-flex min-h-11 items-center">Back to sign in</Link>
        </div>
      </AuthFrame>
    )
  }
  return (
    <AuthFrame title="Reset your password" intro="Enter the email you signed up with." says="It happens. An email link gets you back in.">
      <AuthForm formRef={form} state={state} submit="Email me a link" busyLabel="Sending" next="Your current password keeps working until you choose a new one.">
        <TextField label="Email" type="email" name="email" autoComplete="username" inputMode="email" value={email} onChange={(event) => setEmail(event.target.value)} error={state.problems.email} />
      </AuthForm>
      <Link href="/sign-in" className="link mt-5 inline-flex min-h-11 items-center">Back to sign in</Link>
    </AuthFrame>
  )
}
