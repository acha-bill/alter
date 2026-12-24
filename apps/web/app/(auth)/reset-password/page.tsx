import { redirect } from 'next/navigation'
import type { Metadata } from 'next'
import { ResetPassword } from '@/features/auth/reset-password'

export const metadata: Metadata = { title: 'Choose a new password' }

export default function Page() {
  if (process.env.GOOGLE_ONLY === 'true') redirect('/sign-in')
  return <ResetPassword />
}
