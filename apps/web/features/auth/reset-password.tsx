'use client'

import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { ButtonLink, Loading, TextField, useToast } from '@/components'
import { useSession } from '@/lib/auth/session'
import { AuthForm, useAuthForm } from './form'
import { AuthFrame } from './frame'
import { PASSWORD_LENGTH, passwordProblem } from './validate'

/** Reached from the email link, which signs the member in first. */
export function ResetPassword() {
  const router = useRouter()
  const toast = useToast()
  const { status, session } = useSession()
  const [password, setPassword] = useState('')
  const { form, ...state } = useAuthForm(
    () => ({ password: passwordProblem(password) }),
    async (client) => {
      const result = await client.auth.updateUser({ password })
      // Whoever else knew the old password should not stay signed in.
      if (!result.error) await client.auth.signOut({ scope: 'others' })
      return result
    },
    () => {
      toast({ message: 'Your new password is saved.' })
      router.replace('/world')
    },
  )
  if (status === 'loading') return <AuthFrame title="Choose a new password" says="One moment."><Loading /></AuthFrame>
  if (status !== 'signed_in') {
    return (
      <AuthFrame title="You need a fresh link" says="I can only change a password after you open the link from your email.">
        <p>Reset links work once and expire after an hour. Ask for a new one and open it on this device.</p>
        <div className="mt-6"><ButtonLink href="/forgot-password">Get a new link</ButtonLink></div>
      </AuthFrame>
    )
  }
  return (
    <AuthFrame title="Choose a new password" intro={<>For <strong className="break-all text-ink">{session.user.email}</strong></>} says="Pick something you do not use anywhere else.">
      <AuthForm formRef={form} state={state} submit="Save new password" busyLabel="Saving" next="You stay signed in here. Every other device is signed out.">
        <input type="text" name="username" autoComplete="username" value={session.user.email ?? ''} readOnly hidden />
        <TextField label="New password" type="password" name="password" autoComplete="new-password" hint={`At least ${PASSWORD_LENGTH} characters.`} value={password} onChange={(event) => setPassword(event.target.value)} error={state.problems.password} />
      </AuthForm>
    </AuthFrame>
  )
}
