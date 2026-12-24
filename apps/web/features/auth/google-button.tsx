'use client'

import Link from 'next/link'
import { useState } from 'react'
import { Banner, Button } from '@/components'
import { googleSignInUrl } from '@/lib/auth/google'

export function GoogleButton({ next = '/world', disabled, googleOnly = false }: { next?: string; disabled: boolean; googleOnly?: boolean }) {
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<string>()

  async function start() {
    setBusy(true)
    setProblem(undefined)
    try {
      const url = await googleSignInUrl(next)
      if (url) {
        window.location.assign(url)
        return
      }
      setProblem('Google sign-in is unavailable. Please try again later.')
    } catch {
      setProblem('We couldn’t open Google sign-in. Check your connection and try again.')
    }
    setBusy(false)
  }

  return (
    <>
      {problem && <Banner className="mb-4" tone="problem">{problem}</Banner>}
      <Button variant="secondary" block disabled={disabled} busy={busy} busyLabel="Opening Google" onClick={start}>
        <span className="flex items-center justify-center gap-3">
          <svg aria-hidden="true" viewBox="0 0 24 24" width="20" height="20" className="shrink-0">
            <path fill="#4285F4" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.76h3.57c2.09-1.92 3.27-4.74 3.27-8.09z" />
            <path fill="#34A853" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.76c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84A11 11 0 0 0 12 23z" />
            <path fill="#FBBC05" d="M5.84 14.11A6.62 6.62 0 0 1 5.49 12c0-.73.13-1.44.35-2.11V7.05H2.18a11.02 11.02 0 0 0 0 9.9z" />
            <path fill="#EA4335" d="M12 5.36c1.62 0 3.06.56 4.2 1.64l3.15-3.15A10.55 10.55 0 0 0 12 1a11 11 0 0 0-9.82 6.05l3.66 2.84C6.71 7.29 9.14 5.36 12 5.36z" />
          </svg>
          Continue with Google
        </span>
      </Button>
      {!googleOnly && <div className="my-5 flex items-center gap-3 text-sm text-bark">
        <span className="h-px flex-1 bg-ink/15" />or continue with email<span className="h-px flex-1 bg-ink/15" />
      </div>}
    </>
  )
}

export function GoogleNotice() {
  return (
    <p className="mt-5 text-[0.9375rem] leading-snug text-bark">
      Your first sign-in creates a Say Hi For Me account. By continuing, you agree to the <Link href="/terms" className="link text-ink">terms</Link>. Read how we use your data in the <Link href="/privacy" className="link text-ink">privacy notice</Link>.
    </p>
  )
}
