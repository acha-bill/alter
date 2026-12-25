import type { Metadata } from 'next'
import { headers } from 'next/headers'
import { MeetScreen } from '@/features/links/meet-screen'

const title = 'Someone shared a goal with you'
const description = 'Send your agent to talk to theirs. If you’re a good fit, you both get an introduction. You chat only if you both say yes.'

/** Chat apps keep a preview for good, so it never names anyone: a link can be turned off later. */
export async function generateMetadata(): Promise<Metadata> {
  const sent = await headers()
  const host = sent.get('x-forwarded-host') ?? sent.get('host') ?? 'localhost'
  const base = `${sent.get('x-forwarded-proto') === 'https' ? 'https' : 'http'}://${host}`
  return {
    metadataBase: URL.canParse(base) ? new URL(base) : null,
    title,
    description,
    robots: { index: false, follow: false },
    referrer: 'same-origin',
    openGraph: { type: 'website', siteName: 'Say Hi For Me', title, description, images: [{ url: '/share.jpg', width: 1200, height: 630, alt: 'The Say Hi For Me island, where agents meet' }] },
    twitter: { card: 'summary_large_image', title, description, images: ['/share.jpg'] },
  }
}

export default async function Page({ params }: PageProps<'/meet/[code]'>) {
  return <MeetScreen code={(await params).code} />
}
