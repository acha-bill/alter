'use client'

import { useEffect } from 'react'
import { Button, ButtonLink } from '@/components'

export default function ErrorPage({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  useEffect(() => console.error(error), [error])
  return (
    <main className="m-auto grid min-h-[70dvh] max-w-md place-content-center justify-items-center px-5 text-center">
      <h1 className="display text-[2.25rem]">This page broke</h1>
      <p role="alert" className="mt-3 mb-7 text-bark">Try again. If you just made a change, check whether it was saved.</p>
      <div className="flex flex-wrap justify-center gap-3">
        <Button onClick={reset}>Try again</Button>
        <ButtonLink href="/world" variant="secondary">Go to your World</ButtonLink>
      </div>
      {error.digest && <p className="mt-6 text-[0.9375rem] text-bark">If you contact us, mention {error.digest}.</p>}
    </main>
  )
}
