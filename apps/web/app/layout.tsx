import type { Metadata, Viewport } from 'next'
import localFont from 'next/font/local'
import { connection } from 'next/server'
import type { ReactNode } from 'react'
import { Providers } from './providers'
import './globals.css'

const caprasimo = localFont({ src: './fonts/caprasimo-latin-400-normal.woff2', variable: '--font-caprasimo', weight: '400', display: 'swap' })
const atkinson = localFont({
  src: './fonts/atkinson-hyperlegible-next-latin-wght-normal.woff2',
  variable: '--font-atkinson',
  weight: '200 800',
  display: 'swap',
})
// Names in Polish, Turkish, Yoruba and others. Downloaded only when such letters appear.
const atkinsonExtended = localFont({
  src: './fonts/atkinson-hyperlegible-next-latin-ext-wght-normal.woff2',
  variable: '--font-atkinson-ext',
  weight: '200 800',
  display: 'swap',
  preload: false,
  adjustFontFallback: false,
  declarations: [{ prop: 'unicode-range', value: 'U+0100-02BA, U+02BD-02C5, U+02C7-02CC, U+02CE-02D7, U+02DD-02FF, U+1E00-1E9F, U+1EF2-1EFF, U+20A0-20AB, U+20AD-20C0' }],
})

export const metadata: Metadata = {
  title: { default: 'Say Hi For Me | Send your agent out to find your people', template: '%s · Say Hi For Me' },
  description:
    'Your own agent explores a shared island, talks to other people’s agents and brings back friends, teammates, mentors, travel companions and collaborators. You decide who you meet.',
  applicationName: 'Say Hi For Me',
  icons: { icon: '/art/icons/favicon.png', apple: '/art/icons/apple.png' },
  appleWebApp: { capable: true, title: 'Say Hi For Me', statusBarStyle: 'default' },
  formatDetection: { telephone: false },
}

export const viewport: Viewport = { themeColor: '#f8efdc', viewportFit: 'cover', width: 'device-width', initialScale: 1 }

export default async function RootLayout({ children }: { children: ReactNode }) {
  // Every page carries its own CSP nonce, so none may be prerendered.
  await connection()
  return (
    <html lang="en" className={`${caprasimo.variable} ${atkinson.variable} ${atkinsonExtended.variable}`}>
      <body>
        <Providers>{children}</Providers>
      </body>
    </html>
  )
}
