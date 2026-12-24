import { redirect } from 'next/navigation'
import type { Metadata } from 'next'
import { ForgotPassword } from '@/features/auth/forgot-password'

export const metadata: Metadata = { title: 'Reset your password' }

export default function Page() {
  if (process.env.GOOGLE_ONLY === 'true') redirect('/sign-in')
  return <ForgotPassword />
}
