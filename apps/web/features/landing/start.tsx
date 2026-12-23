'use client'

import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import { ButtonLink } from '@/components'
import { keys } from '@/lib/api/keys'
import { useSession } from '@/lib/auth/session'
import { loadConfig } from '@/lib/config'

/** The one action on this page. Members who are signed in go straight in. */
export function Start({ block }: { block?: boolean }) {
  const { status } = useSession()
  if (status === 'signed_in') return <ButtonLink href="/world" size="lg" block={block} next="You are signed in on this device.">Open your World</ButtonLink>
  return (
    <ButtonLink href="/sign-up" size="lg" block={block} next="Free, no card. Takes an email and a password.">
      Create your account
    </ButtonLink>
  )
}

export function HeaderLink() {
  const { status } = useSession()
  const to = status === 'signed_in' ? { href: '/world', text: 'Your World' } : { href: '/sign-in', text: 'Sign in' }
  return (
    <Link href={to.href} className="inline-flex min-h-12 items-center rounded-full bg-paper/90 px-5 font-bold text-ink shadow-clay transition-colors hover:bg-white">
      {to.text}
    </Link>
  )
}

export function TestNotice() {
  const { data } = useQuery({ queryKey: keys.config, queryFn: loadConfig, staleTime: Infinity })
  if (!data?.test_members) return null
  return (
    <div>
      <dt className="display text-[1.5rem]">Is this version live?</dt>
      <dd className="mt-2 text-bark">No, this is a test copy. Some members here are made up so that you can try everything. They are always marked “Test member”.</dd>
    </div>
  )
}
