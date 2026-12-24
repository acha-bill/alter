import { redirect } from 'next/navigation'
import type { Metadata } from 'next'
import { CheckEmail } from '@/features/auth/check-email'

export const metadata: Metadata = { title: 'Check your email' }

export default function Page() {
  if (process.env.GOOGLE_ONLY === 'true') redirect('/sign-in')
  return <CheckEmail />
}
