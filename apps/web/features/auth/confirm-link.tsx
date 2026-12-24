'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState } from 'react'
import { Button, ButtonLink, Loading, TextField, useToast } from '@/components'
import { authClient } from '@/lib/auth/client'
import { finishGoogleSignIn } from '@/lib/auth/google'
import { openEmailLink, parseEmailLink, type LinkKind } from '@/lib/auth/link'
import { useSession } from '@/lib/auth/session'
import { pendingEmail } from './form'
import { GoogleCheck } from './google-check'
import { AuthFrame } from './frame'
import { sendConfirmation } from './resend'
import { emailProblem } from './validate'

type Outcome = { state: 'google-check'; url: URL; siteKey: string } | { state: 'working' } | { state: 'google-failed' } | { state: 'missing' } | { state: 'unreachable' } | { state: 'expired'; kind: LinkKind }

/** Email links and Google callbacks share the allowlisted confirmation route. */
export function ConfirmLink({ siteKey }: { siteKey?: string }) {
  const router = useRouter()
  const toast = useToast()
  const { status } = useSession()
  const [outcome, setOutcome] = useState<Outcome>({ state: 'working' })
  const started = useRef(false)

  useEffect(() => {
    // A link works once, so a repeated effect must not spend it twice.
    if (started.current) return
    started.current = true
    const url = new URL(window.location.href)
    // Take tokens and errors out of the address bar and this history entry.
    const clean = () => window.history.replaceState(window.history.state, '', '/auth/confirm')

    async function run(): Promise<Outcome | null> {
      if (url.searchParams.get('flow') === 'google') {
        clean()
        if (siteKey && url.searchParams.has('code')) return { state: 'google-check', url, siteKey }
        const next = await finishGoogleSignIn(url).catch(() => null)
        if (!next) return { state: 'google-failed' }
        router.replace(next)
        return null
      }
      const link = parseEmailLink(url)
      if (link.type === 'none') return { state: 'missing' }
      if (link.type === 'failed') {
        clean()
        return { state: 'expired', kind: link.kind }
      }
      try {
        const error = await openEmailLink(await authClient(), link)
        // Keep the link in place so that trying again can still use it.
        if (error?.name === 'AuthRetryableFetchError') return { state: 'unreachable' }
        clean()
        if (error) return { state: 'expired', kind: link.kind }
      } catch {
        return { state: 'unreachable' }
      }
      if (link.kind === 'recovery') router.replace('/reset-password')
      else {
        toast({ message: link.kind === 'email_change' ? 'Your new email address is confirmed.' : 'Your email is confirmed.' })
        router.replace('/world')
      }
      return null
    }
    void run().then((result) => result && setOutcome(result))
  }, [router, toast, siteKey])

  if (outcome.state === 'google-check') return <GoogleCheck url={outcome.url} siteKey={outcome.siteKey} />
  if (outcome.state === 'working') {
    return <AuthFrame title="Opening your link" says="Just checking it is really you."><Loading label="Checking your link" /></AuthFrame>
  }
  if (outcome.state === 'google-failed') {
    return (
      <AuthFrame title="Google sign-in didn’t finish" says="Try signing in with Google again in this tab.">
        <ButtonLink block href="/sign-in">Back to sign in</ButtonLink>
      </AuthFrame>
    )
  }
  if (outcome.state === 'unreachable') {
    return (
      <AuthFrame title="We could not check your link" says="The link is still good. We just need a connection.">
        <p>We could not reach Say Hi For Me. Check your connection and try again.</p>
        <div className="mt-6"><Button onClick={() => window.location.reload()}>Try again</Button></div>
      </AuthFrame>
    )
  }
  if (status === 'signed_in') {
    return (
      <AuthFrame title="You are already signed in" says="No link needed. Come in.">
        <p>This link has been used or has expired, but you do not need it: you are signed in on this device.</p>
        <div className="mt-6"><ButtonLink href="/world">Open your World</ButtonLink></div>
      </AuthFrame>
    )
  }
  if (outcome.state === 'missing') {
    return (
      <AuthFrame title="There is no link here" says="Open the whole link from the email. Part of it may have been cut off.">
        <p>This page opens the links we email you. Tap the button in the email, or sign in if your address is already confirmed.</p>
        <div className="mt-6"><ButtonLink href="/sign-in">Sign in</ButtonLink></div>
      </AuthFrame>
    )
  }
  if (outcome.kind === 'recovery') {
    return (
      <AuthFrame title="This link no longer works" says="Your old password still works. Nothing has changed.">
        <p>Reset links work once and expire after an hour. Ask for a new one and use the newest email.</p>
        <div className="mt-6"><ButtonLink href="/forgot-password">Get a new link</ButtonLink></div>
      </AuthFrame>
    )
  }
  return <ExpiredConfirmation />
}

function ExpiredConfirmation() {
  const router = useRouter()
  const [email, setEmail] = useState(pendingEmail.read)
  const [problem, setProblem] = useState<string>()
  const [busy, setBusy] = useState(false)

  async function send() {
    const found = emailProblem(email)
    setProblem(found)
    if (found) return
    setBusy(true)
    try {
      await sendConfirmation(email.trim())
      pendingEmail.save(email.trim())
      router.push('/check-email')
    } catch (error) {
      setProblem(error instanceof Error ? error.message : undefined)
      setBusy(false)
    }
  }

  return (
    <AuthFrame title="This link no longer works" says="Easily fixed. Try signing in, or ask for a new link.">
      <p>Links work once and expire after an hour. If you opened it before, your address may already be confirmed, so try signing in first.</p>
      <div className="mt-6"><ButtonLink href="/sign-in">Sign in</ButtonLink></div>
      <form
        method="post"
        noValidate
        className="mt-9 space-y-5 border-t-2 border-ink/10 pt-7"
        onSubmit={(event) => {
          event.preventDefault()
          void send()
        }}
      >
        <TextField label="Or get a new confirmation link" type="email" name="email" autoComplete="email" inputMode="email" placeholder="name@example.com" value={email} onChange={(event) => setEmail(event.target.value)} error={problem} />
        <Button type="submit" variant="secondary" icon="mail" busy={busy} busyLabel="Sending">Email me a new link</Button>
      </form>
    </AuthFrame>
  )
}
