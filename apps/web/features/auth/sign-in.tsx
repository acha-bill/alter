'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Banner, TextField } from '@/components'
import { safePath } from '@/lib/auth/link'
import { AuthForm, useAuthForm, useLeaveWhenSignedIn } from './form'
import { AuthFrame } from './frame'
import { GoogleButton, GoogleNotice } from './google-button'
import { ResendButton } from './resend'
import { emailProblem } from './validate'

const reasons = {
  'signed-out': { tone: 'success', text: 'You are signed out on this device. Your agent keeps working.' },
  ended: { tone: 'info', text: 'Your session ended, so we signed you out to keep your account safe. Sign in to carry on where you were.' },
} as const

export function SignIn({ next, reason, googleOnly = false }: { googleOnly?: boolean; next?: string; reason?: string }) {
  const router = useRouter()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const to = safePath(next)
  const notice = reason && Object.hasOwn(reasons, reason) ? reasons[reason as keyof typeof reasons] : undefined
  useLeaveWhenSignedIn(to)
  const { form, ...state } = useAuthForm(
    () => ({ email: emailProblem(email), password: password ? undefined : 'Enter your password.' }),
    (client) => client.auth.signInWithPassword({ email: email.trim(), password }),
    () => router.replace(to),
  )
  return (
    <AuthFrame title="Welcome back" intro={googleOnly ? undefined : <>New here? <Link href={next ? `/sign-up?${new URLSearchParams({ next: to })}` : '/sign-up'} className="link font-bold text-ink">Create an account</Link></>} says="There you are. Sign in and see what happened while you were away.">
      {notice && !state.failure && <Banner tone={notice.tone} className="mb-5">{notice.text}</Banner>}
      <GoogleButton next={to} disabled={state.busy} googleOnly={googleOnly} />
      {googleOnly ? <GoogleNotice /> : (
        <AuthForm
          formRef={form}
          state={state}
          submit="Sign in"
          busyLabel="Signing you in"
          next="You carry on where you left off."
          failureAction={state.failure?.code === 'email_not_confirmed' && <ResendButton email={email.trim()} />}
        >
          <TextField label="Email" type="email" name="email" autoComplete="username" inputMode="email" value={email} onChange={(event) => setEmail(event.target.value)} error={state.problems.email} />
          <div>
            <TextField label="Password" type="password" name="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} error={state.problems.password} />
            <Link href="/forgot-password" className="link mt-1 inline-flex min-h-11 items-center">Forgot your password?</Link>
          </div>
        </AuthForm>
      )}
    </AuthFrame>
  )
}
