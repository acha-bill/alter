import Link from 'next/link'
import type { ReactNode } from 'react'
import { Banner, Brand } from '@/components'

export function LegalPage({ title, summary, other, children }: { title: string; summary: string; other: { href: string; label: string }; children: ReactNode }) {
  return (
    <div className="mx-auto max-w-3xl px-5 pt-3 pb-20 sm:px-8">
      <header className="flex items-center justify-between"><Brand /><Link href={other.href} className="link inline-flex min-h-11 items-center">{other.label}</Link></header>
      <main className="mt-8">
        <Banner tone="warning" title="Draft: needs legal review before public launch">This page describes how Alter is built to work. A lawyer has not checked it yet.</Banner>
        <h1 className="display mt-9 text-[2.75rem] sm:text-[3.75rem]">{title}</h1>
        <p className="mt-4 max-w-xl text-[1.1875rem] text-bark">{summary}</p>
        <div className="mt-10 space-y-9 [&_h2]:font-display [&_h2]:text-[1.625rem] [&_h2]:leading-tight [&_p]:mt-2 [&_ul]:mt-3 [&_ul]:list-disc [&_ul]:space-y-1.5 [&_ul]:pl-5 [&_li]:marker:text-clay-400">{children}</div>
      </main>
    </div>
  )
}

export function Clause({ id, title, children }: { id?: string; title: string; children: ReactNode }) {
  return <section id={id}><h2>{title}</h2>{children}</section>
}
