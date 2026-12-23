'use client'

import { useEffect, type ReactNode } from 'react'
import { ToastProvider } from '@/components/feedback'
import { SessionProvider } from '@/lib/auth/session'
import { QueryProvider } from '@/lib/query'

export function Providers({ children }: { children: ReactNode }) {
  useEffect(() => {
    // Only serves the offline page. Nothing private is ever cached.
    if (process.env.NODE_ENV === 'production') void navigator.serviceWorker?.register('/sw.js').catch(() => undefined)
  }, [])
  return (
    <QueryProvider>
      <SessionProvider>
        <ToastProvider>{children}</ToastProvider>
      </SessionProvider>
    </QueryProvider>
  )
}
