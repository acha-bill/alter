'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { TextField } from '@/components'
import { useRemembered } from '@/features/links/remember'
import { safePath } from '@/lib/auth/link'
import { AuthForm, pendingEmail, useAuthForm, useLeaveWhenSignedIn } from './form'
import { AuthFrame } from './frame'
import { GoogleButton, GoogleNotice } from './google-button'
import { confirmUrl } from './resend'
import { emailProblem, PASSWORD_LENGTH, passwordProblem } from './validate'

export function SignUp({ googleOnly = false, next }: { googleOnly?: boolean; next?: string }) {
  const to = safePath(next)
  const invite = useRemembered()
  const router = useRouter()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  useLeaveWhenSignedIn(to)
  const { form, ...state } = useAuthForm(
    () => ({ email: emailProblem(email), password: passwordProblem(password) }),
    (client) => client.auth.signUp({ email: email.trim(), password, options: { emailRedirectTo: confirmUrl('signup') } }),
    () => {
      pendingEmail.save(email.trim())
      router.push('/check-email')
    },
  )
  return (
    <AuthFrame
      title="Create your account"
      intro={googleOnly ? undefined : <>Already have one? <Link href={next ? `/sign-in?${new URLSearchParams({ next: to })}` : '/sign-in'} className="link font-bold text-ink">Sign in</Link></>}
      says={invite ? `Hi, I’m Pip. Create your account, and your own agent can go and talk to ${invite.name}’s.` : 'Hi, I’m Pip. Create your account and we’ll plan who to meet.'}
    >
      <GoogleButton next={to} disabled={state.busy} googleOnly={googleOnly} />
      {googleOnly ? <GoogleNotice /> : (
        <AuthForm formRef={form} state={state} submit="Create account" busyLabel="Creating your account" next="We will email you a link. Open it to confirm the address is yours.">
          <TextField label="Email" type="email" name="email" autoComplete="email" inputMode="email" value={email} onChange={(event) => setEmail(event.target.value)} error={state.problems.email} />
          <TextField label="Password" type="password" name="password" autoComplete="new-password" hint={`At least ${PASSWORD_LENGTH} characters. A few unrelated words work well.`} value={password} onChange={(event) => setPassword(event.target.value)} error={state.problems.password} />
          <p className="text-[0.9375rem] leading-snug text-bark">
            By creating an account you agree to the <Link href="/terms" className="link text-ink">terms</Link> and <Link href="/privacy" className="link text-ink">privacy notice</Link>.
          </p>
        </AuthForm>
      )}
    </AuthFrame>
  )
}
