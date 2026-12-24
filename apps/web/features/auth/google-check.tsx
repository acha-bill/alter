'use client'

import Script from 'next/script'
import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState } from 'react'
import { ButtonLink, Loading } from '@/components'
import { finishGoogleSignIn } from '@/lib/auth/google'
import { AuthFrame } from './frame'

type Turnstile = {
  render(container: HTMLElement, options: {
    sitekey: string
    action: string
    callback(token: string): void
    'error-callback'(): void
    'expired-callback'(): void
    'timeout-callback'(): void
  }): string
  remove(id: string): void
}

declare global {
  interface Window { turnstile?: Turnstile }
}

// Load Cloudflare only after removing the one-use authorization code from the URL.
export function GoogleCheck({ siteKey, url }: { siteKey: string; url: URL }) {
  const router = useRouter()
  const box = useRef<HTMLDivElement>(null)
  const started = useRef(false)
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (loading || failed) return
    const turnstile = window.turnstile
    const fail = () => setFailed(true)
    if (!box.current || !turnstile) { fail(); return }
    let active = true
    try {
      const id = turnstile.render(box.current, {
        sitekey: siteKey,
        action: 'google_login',
        callback: async token => {
          if (!active || started.current || !token) return
          started.current = true
          const next = await finishGoogleSignIn(url, token).catch(() => null)
          if (!active) return
          if (next) router.replace(next)
          else fail()
        },
        'error-callback': fail,
        'expired-callback': fail,
        'timeout-callback': fail,
      })
      return () => { active = false; turnstile.remove(id) }
    } catch { fail() }
  }, [loading, failed, siteKey, url, router])

  if (failed) {
    return (
      <AuthFrame title="Sign-in didn’t finish" says="We couldn’t verify this sign-in. Try again in the same browser.">
        <ButtonLink block href="/sign-in">Back to sign in</ButtonLink>
      </AuthFrame>
    )
  }
  return (
    <AuthFrame title="Finishing sign-in" says="Once this security check is complete, we’ll take you to your account.">
      <Script src="https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit" onReady={() => setLoading(false)} onError={() => setFailed(true)} />
      {loading && <Loading label="Loading security check" />}
      <div className="flex justify-center" ref={box} />
    </AuthFrame>
  )
}
