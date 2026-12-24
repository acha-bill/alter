import type { Metadata } from 'next'
import { ConfirmLink } from '@/features/auth/confirm-link'

// The address can hold a one-time token, so it must not leak to another page as a referrer.
export const metadata: Metadata = { title: 'Opening your link', referrer: 'no-referrer', robots: { index: false } }

export default function Page() {
  return <ConfirmLink siteKey={process.env.TURNSTILE_SITE_KEY} />
}
