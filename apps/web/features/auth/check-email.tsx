'use client'

import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import { useSyncExternalStore } from 'react'
import { Banner, ButtonLink } from '@/components'
import { keys } from '@/lib/api/keys'
import { loadConfig } from '@/lib/config'
import { pendingEmail, useLeaveWhenSignedIn } from './form'
import { AuthFrame } from './frame'
import { ResendButton } from './resend'

const never = () => () => undefined

export function CheckEmail() {
  // Undefined until the browser takes over, so neither version flashes.
  const email = useSyncExternalStore<string | undefined>(never, pendingEmail.read, () => undefined)
  // The link opened in another tab of this browser: carry on here too.
  useLeaveWhenSignedIn('/world')
  if (email === undefined) return <AuthFrame title="Check your email" says="One moment."><span /></AuthFrame>
  if (!email) {
    return (
      <AuthFrame title="Check your email" says="If you have a link from us, open it. That is all I need.">
        <p>Open the link we sent you to confirm your address. If you have not created an account yet, start there.</p>
        <div className="mt-6 flex flex-wrap gap-3">
          <ButtonLink href="/sign-up">Create an account</ButtonLink>
          <ButtonLink href="/sign-in" variant="secondary">Sign in</ButtonLink>
        </div>
      </AuthFrame>
    )
  }
  return (
    <AuthFrame title="Check your email" says="I will wait right here. Open the link and we can start.">
      <p>
        We sent a link to <strong className="break-all">{email}</strong>. Open it on any device to confirm the address. It works once and expires after an hour.
      </p>
      <DevelopmentInbox />
      <h2 className="mt-8 font-bold">Nothing there?</h2>
      <ul className="mt-2 list-disc space-y-1.5 pl-5 text-bark marker:text-clay-400">
        <li>Look in your spam folder. It can take a minute to arrive.</li>
        <li>Is the address wrong? <Link href="/sign-up" className="link text-ink">Start again with another one</Link>.</li>
        <li>Do you already have an account with this address? Then no link is sent. <Link href="/sign-in" className="link text-ink">Sign in instead</Link>.</li>
      </ul>
      <div className="mt-6"><ResendButton email={email} sent /></div>
    </AuthFrame>
  )
}

/** A local copy cannot send real email, so say where it went. */
export function DevelopmentInbox() {
  const { data } = useQuery({ queryKey: keys.config, queryFn: loadConfig, staleTime: Infinity })
  if (data?.environment !== 'development') return null
  return (
    <Banner className="mt-5" title="This is a local copy of Say Hi For Me">
      Its emails do not leave this computer. Read them at <a className="link font-bold" href="http://127.0.0.1:8026" target="_blank" rel="noreferrer">127.0.0.1:8026</a>.
    </Banner>
  )
}
