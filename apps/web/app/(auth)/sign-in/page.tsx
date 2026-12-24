import type { Metadata } from 'next'
import { SignIn } from '@/features/auth/sign-in'

export const metadata: Metadata = { title: 'Sign in' }

export default async function Page({ searchParams }: PageProps<'/sign-in'>) {
  const { next, reason } = await searchParams
  return <SignIn googleOnly={process.env.GOOGLE_ONLY === 'true'} next={typeof next === 'string' ? next : undefined} reason={typeof reason === 'string' ? reason : undefined} />
}
